package pdf

import (
	"bytes"
	"errors"
	"image/color"
	"math"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/core"
	"github.com/carlos7ags/folio/reader"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/typography/fontresource"
	"golang.org/x/image/font/sfnt"
)

func neutralFont(t *testing.T, data []byte, origin string, em, scale float64) print.FontRef {
	t.Helper()
	r, err := fontresource.Read(bytes.NewReader(data), fontresource.Origin{Location: origin})
	if err != nil {
		t.Fatal(err)
	}
	f, err := print.NewFontRef(r, em, scale)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func neutralFixture(t *testing.T, name string, em float64) print.FontRef {
	t.Helper()
	data, err := os.ReadFile("../../opentype/testdata/fonts/" + name)
	if err != nil {
		t.Fatal(err)
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return neutralFont(t, data, "absent/"+name, em, em/float64(face.UnitsPerEm()))
}

func fillOp(t *testing.T, r print.Rect, ink color.NRGBA, role print.PaintRole) print.Op {
	t.Helper()
	op, err := print.NewFillRect(r, ink, role)
	if err != nil {
		t.Fatal(err)
	}
	return op
}

func runOp(t *testing.T, font print.FontRef, glyphs []print.Glyph, ink color.NRGBA) print.Op {
	t.Helper()
	op, err := print.NewGlyphRun(font, glyphs, ink)
	if err != nil {
		t.Fatal(err)
	}
	return op
}

func batchOf(t *testing.T, ops ...print.Op) print.Batch {
	t.Helper()
	b, err := print.NewBatch(ops...)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSubmitMixedOrderPositionsAndSharedPrograms(t *testing.T) {
	face, original := fixture(t)
	f12 := neutralFixture(t, "GentiumPlus-R.ttf", 12)
	f24 := neutralFont(t, original, "other/provenance.ttf", 24, f12.UnitsToBP()*2)
	red := color.NRGBA{R: 255, A: 255}
	fill := fillOp(t, print.Rect{X: -4, Y: 20, W: 30, H: 40}, red, print.RoleBoxBackground)
	first := []print.Glyph{{ID: 1, X: 42.125, Y: 63.5}, {ID: 1, X: 42.125, Y: 63.5}, {ID: 2, X: 12, Y: 73.75}}
	last := []print.Glyph{{ID: 0, X: 17.5, Y: 31.25}}
	batch := batchOf(t, fill, runOp(t, f12, first, black), fill, runOp(t, f24, last, red))
	var d Document
	p1, p2 := page(t, &d, 600, 800), page(t, &d, 600, 400)
	for _, p := range []*Page{p1, p2} {
		var target print.Target = p
		if err := target.Submit(batch); err != nil {
			t.Fatal(err)
		}
	}
	// Direct bindings and neutral references share the same document-owned program.
	direct := bind(t, &d, face, 18*dimen.BP)
	if len(d.fonts) != 1 || direct.program != d.fonts[0] {
		t.Fatal("same bytes did not share across references, sizes, pages and direct API")
	}
	r := parsed(t, encoded(t, &d))
	for i := 0; i < 2; i++ {
		p, err := r.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		stream, err := p.ContentStream()
		if err != nil {
			t.Fatal(err)
		}
		var marks []string
		for _, op := range reader.ParseContentStream(stream) {
			if op.Operator == "re" {
				marks = append(marks, "fill")
				if number(t, op.Operands[0]) != -4 || number(t, op.Operands[1]) != p.Height-60 {
					t.Fatal("rectangle translated or flipped twice", op)
				}
			}
			if op.Operator == "Tj" {
				marks = append(marks, "glyph")
			}
		}
		if !reflect.DeepEqual(marks, []string{"fill", "glyph", "glyph", "glyph", "fill", "glyph"}) {
			t.Fatal("operations regrouped", marks)
		}
		var want []Glyph
		for _, g := range first {
			want = append(want, Glyph{Font: Font{owner: &d, program: direct.program, size: 12}, ID: g.ID, X: g.X, Y: g.Y, Color: black})
		}
		want = append(want, Glyph{Font: Font{owner: &d, program: direct.program, size: 24}, ID: 0, X: 17.5, Y: 31.25, Color: red})
		assertGlyphOps(t, stream, p.Height, want)
	}
	data := encoded(t, &d)
	if bytes.Contains(data, []byte("/ToUnicode")) || bytes.Contains(data, []byte("/ActualText")) || !bytes.Equal(data, encoded(t, &d)) {
		t.Fatal("semantic data added or repeated serialization changed")
	}
	// Sharing never crosses document ownership, even for the same source batch.
	var other Document
	if err := page(t, &other, 100, 100).Submit(batch); err != nil {
		t.Fatal(err)
	}
	if other.fonts[0].embedded == d.fonts[0].embedded {
		t.Fatal("mutable font state shared between documents")
	}
}

func TestSubmitFailurePreservesStreamsBindingsAndGlyphUsage(t *testing.T) {
	face, data := fixture(t)
	f := neutralFixture(t, "GentiumPlus-R.ttf", 12)
	second := neutralFixture(t, "NotoSansHebrew-Regular.ttf", 16)
	cff := neutralFixture(t, "Go-Regular.otf", 12) // A real, valid CFF program.
	wrongScale := neutralFont(t, data, "wrong-scale.ttf", 12, f.UnitsToBP()*2)
	malformed := neutralFont(t, []byte("truncated"), "broken.ttf", 12, .01)
	tooSmall := neutralFont(t, data, "small.ttf", 1e-8, f.UnitsToBP()*1e-8/12)
	goodGlyphs := []print.Glyph{{ID: 2, X: 30, Y: 40}}
	bg := fillOp(t, print.Rect{W: 20, H: 30}, black, print.RolePageBackground)
	for _, tc := range []struct {
		name string
		op   print.Op
		want error
	}{
		{"CFF", runOp(t, cff, goodGlyphs, black), print.ErrUnsupported},
		{"glyph-alpha", runOp(t, f, goodGlyphs, color.NRGBA{A: 128}), print.ErrUnsupported},
		{"rectangle-alpha", fillOp(t, print.Rect{W: 10, H: 20}, color.NRGBA{A: 128}, print.RoleBorder), print.ErrUnsupported},
		{"wide-GID", runOp(t, f, []print.Glyph{{ID: 1 << 16}}, black), print.ErrInvalidInput},
		{"outside-font-GID", runOp(t, f, []print.Glyph{{ID: math.MaxUint16}}, black), print.ErrInvalidInput},
		{"cached-program-scale", runOp(t, wrongScale, goodGlyphs, black), print.ErrInvalidInput},
		{"truncated-font", runOp(t, malformed, goodGlyphs, black), print.ErrInvalidInput},
		{"subprecision-size", runOp(t, tooSmall, goodGlyphs, black), print.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d Document
			p1, p2 := page(t, &d, 100, 100), page(t, &d, 100, 100)
			existing := bind(t, &d, face, 12*dimen.BP)
			if err := p1.PaintGlyphs([]Glyph{{Font: existing, ID: 1, Color: black}}); err != nil {
				t.Fatal(err)
			}
			prefix := []print.Op{bg, runOp(t, f, goodGlyphs, black), runOp(t, second, []print.Glyph{{ID: 1}}, black)}
			before := encoded(t, &d)
			batch := batchOf(t, append(prefix, tc.op)...)
			err := p2.Submit(batch)
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), "operation 3") {
				t.Fatal("missing neutral cause or operation index", err)
			}
			if tc.want == print.ErrUnsupported && !errors.Is(err, ErrUnsupported) {
				t.Fatal("backend cause lost", err)
			}
			if strings.Contains(tc.name, "GID") && !strings.Contains(err.Error(), "glyph 0") {
				t.Fatal("missing run-local glyph index", err)
			}
			if len(d.fonts) != 1 || d.fonts[0] != existing.program || len(p2.fonts) != 0 || len(p2.stream.Bytes()) != 0 || !bytes.Equal(before, encoded(t, &d)) {
				t.Fatal("failed batch changed stream, bindings, names, or used-glyph sets")
			}
			// The source batch can be inspected after rejection; a valid prefix
			// can then be submitted explicitly, with no burned resource names.
			if batch.Len() != 4 {
				t.Fatal("input changed")
			}
			if err := p2.Submit(batchOf(t, prefix...)); err != nil {
				t.Fatal(err)
			}
			if len(d.fonts) != 2 || d.fonts[1].name != "F2" || len(p2.fonts) != 2 {
				t.Fatal("retry did not publish the staged bindings correctly")
			}
		})
	}
}

func TestSubmitInitialFailureAndNoInk(t *testing.T) {
	f := neutralFixture(t, "GentiumPlus-R.ttf", 12)
	cff := neutralFixture(t, "Go-Regular.otf", 12)
	badBytes := neutralFont(t, []byte("unparsed"), "unused.ttf", 12, .01)
	good := runOp(t, f, []print.Glyph{{ID: 1}}, black)
	bad := runOp(t, cff, []print.Glyph{{ID: 1}}, black)
	var d Document
	p := page(t, &d, 100, 100)
	before := encoded(t, &d)
	if err := p.Submit(batchOf(t, good, bad)); !errors.Is(err, print.ErrUnsupported) || len(d.fonts) != 0 || !bytes.Equal(before, encoded(t, &d)) {
		t.Fatal("initial failure left bindings or output", err)
	}
	noInk := batchOf(t,
		fillOp(t, print.Rect{W: 10, H: 20}, color.NRGBA{R: 10}, print.RoleBoxBackground),
		fillOp(t, print.Rect{H: 20}, black, print.RoleBorder),
		runOp(t, badBytes, []print.Glyph{{ID: math.MaxUint32}}, color.NRGBA{}),
		runOp(t, cff, nil, black),
	)
	for _, b := range []print.Batch{{}, noInk} {
		if err := p.Submit(b); err != nil || len(d.fonts) != 0 || len(p.fonts) != 0 || !bytes.Equal(before, encoded(t, &d)) {
			t.Fatal("no-ink data registered fonts or changed output", err)
		}
	}
	// Unsupported paint still fails on no-area/empty records.
	for _, op := range []print.Op{
		fillOp(t, print.Rect{}, color.NRGBA{A: 128}, print.RoleUnknown),
		runOp(t, cff, nil, color.NRGBA{A: 128}),
	} {
		if err := p.Submit(batchOf(t, op)); !errors.Is(err, print.ErrUnsupported) || len(d.fonts) != 0 {
			t.Fatal("partial alpha silently skipped", err)
		}
	}
	for _, invalid := range []*Page{nil, {}} {
		if err := invalid.Submit(print.Batch{}); !errors.Is(err, print.ErrInvalidInput) || !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid page accepted empty batch", err)
		}
	}
	if err := p.Submit(batchOf(t, good)); err != nil || len(d.fonts) != 1 || d.fonts[0].name != "F1" {
		t.Fatal("valid retry after no-ink output", err)
	}
}

func TestSubmitOwnsResourcesAndKeepsPrintInputReusable(t *testing.T) {
	_, data := fixture(t)
	f := neutralFixture(t, "GentiumPlus-R.ttf", 12)
	resource, err := fontresource.Read(bytes.NewReader(data), fontresource.Origin{Location: "never/reopen.ttf"})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := print.NewFontRef(resource, 12, f.UnitsToBP())
	if err != nil {
		t.Fatal(err)
	}
	glyphs := []print.Glyph{{ID: 1, X: 20, Y: 30}}
	op := runOp(t, ref, glyphs, black)
	batch := batchOf(t, op)
	*resource = fontresource.Resource{}
	glyphs[0].ID = math.MaxUint32
	var d Document
	p := page(t, &d, 100, 100)
	if err := p.Submit(batch); err != nil {
		t.Fatal(err)
	}
	recolored, err := op.WithColor(color.NRGBA{R: 255, A: 255})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(batchOf(t, recolored)); err != nil {
		t.Fatal(err)
	}
	if op.Color() != black {
		t.Fatal("submission or recoloring mutated original")
	}
	resource, ref, op, batch = nil, print.FontRef{}, print.Op{}, print.Batch{}
	runtime.GC()
	if len(d.fonts) != 1 || !bytes.Equal(d.fonts[0].embedded.Face().RawData(), data) {
		t.Fatal("document lost exact retained bytes")
	}
	r := parsed(t, encoded(t, &d))
	pg, err := r.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := pg.Resources()
	if err != nil {
		t.Fatal(err)
	}
	fonts := resolve(t, r, res.Get("Font")).(*core.PdfDictionary)
	if fonts.Len() != 1 {
		t.Fatal("lost resource after releasing neutral input")
	}
}

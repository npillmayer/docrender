package pagelayoutpdf_test

import (
	"bytes"
	"errors"
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
	"github.com/npillmayer/css-box-layout/layout"
	pgpdf "github.com/npillmayer/docrender/adapter/pagelayoutpdf"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

var black = color.NRGBA{A: 255}
var red = color.NRGBA{R: 255, A: 255}
var blue = color.NRGBA{B: 255, A: 255}

func newPage(t *testing.T, d *pdf.Document, w, h float64) *pdf.Page {
	t.Helper()
	p, err := d.AddPage(w, h)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func serialize(t *testing.T, d *pdf.Document) []byte {
	t.Helper()
	var out bytes.Buffer
	n, err := d.WriteTo(&out)
	if err != nil || n != int64(out.Len()) {
		t.Fatal(n, err)
	}
	return out.Bytes()
}

func parsed(t *testing.T, d *pdf.Document) *reader.PdfReader {
	t.Helper()
	r, err := reader.ParseWithOptions(serialize(t, d), reader.ReadOptions{Strictness: reader.StrictnessStrict})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func stream(t *testing.T, r *reader.PdfReader, page int) []byte {
	t.Helper()
	p, err := r.Page(page)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.ContentStream()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type rectangle struct {
	x, y, w, h float64
	rgb        color.NRGBA
}

func number(t *testing.T, v reader.Token) float64 {
	t.Helper()
	n, err := strconv.ParseFloat(v.Value, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Compare actual serialized bottom-left PDF coordinates, colors and draw order.
// Each rectangle must be an isolated fill, with no clip or implicit transform.
func assertRectangles(t *testing.T, s []byte, want []rectangle) {
	t.Helper()
	ops := reader.ParseContentStream(s)
	if len(ops) != 5*len(want) {
		t.Fatalf("got %d operations, want %d: %s", len(ops), 5*len(want), s)
	}
	for i, r := range want {
		for j, operator := range []string{"q", "rg", "re", "f", "Q"} {
			if ops[i*5+j].Operator != operator {
				t.Fatalf("decoration %d operation %d: %s", i, j, ops[i*5+j].Operator)
			}
		}
		for j, v := range []float64{r.x, r.y, r.w, r.h} {
			if got := number(t, ops[i*5+2].Operands[j]); math.Abs(got-v) > 1e-6 {
				t.Fatalf("rectangle %d coordinate %d: %g, want %g", i, j, got, v)
			}
		}
		for j, v := range []uint8{r.rgb.R, r.rgb.G, r.rgb.B} {
			if got := number(t, ops[i*5+1].Operands[j]); math.Abs(got-float64(v)/255) > 1e-6 {
				t.Fatal("fill color", i, j, got, v)
			}
		}
	}
}

func borders(c color.NRGBA) [4]content.BorderPaint {
	b := content.BorderPaint{Style: "solid", Color: c}
	return [4]content.BorderPaint{b, b, b, b}
}

func TestPageFrameAndBoxMapping(t *testing.T) {
	var d pdf.Document
	p := newPage(t, &d, 300, 600)
	before := serialize(t, &d)
	a := pgpdf.Decorations(p)
	if a.Page == nil || a.Frame == nil || a.Box == nil || a.Marker == nil || a.Image != nil {
		t.Fatal("expected page, frame, box and marker callbacks only")
	}
	if !bytes.Equal(before, serialize(t, &d)) {
		t.Fatal("binding changed the page")
	}
	if err := a.Page(template.PageInfo{Width: 400, Height: 800, Paint: template.Paint{Background: blue}}); err != nil {
		t.Fatal(err)
	}
	b := template.BorderPaint{Style: template.BorderSolid, Color: black}
	f := template.FrameInfo{ID: 3, BorderBox: layout.Rect{X: 12, Y: 20, W: 80, H: 60}, ContentBox: layout.Rect{X: 999, Y: 999},
		Margin: layout.Edges{Top: 99}, Padding: layout.Edges{Left: 50}, Border: layout.Edges{Top: 2, Right: 4, Bottom: 6, Left: 8},
		Paint: template.Paint{Background: red, Borders: template.BorderPaints{Top: b, Right: b, Bottom: b, Left: b}}}
	if err := a.Frame(f); err != nil {
		t.Fatal(err)
	}
	c := content.FitContainer{First: false, Last: false, Geometry: layout.LayoutGeometry{RelativeTo: 999, Frame: layout.Rect{X: 999, Y: 999}},
		Edges: layout.BoxEdges{Border: layout.Edges{Top: 2, Right: 4, Bottom: 6, Left: 8}}, Paint: content.Paint{Background: red, Borders: borders(black)}}
	// Neither the original geometry nor First/Last may replace effective edges.
	if err := a.Box(c, layout.Rect{X: 12, Y: 20, W: 80, H: 60}); err != nil {
		t.Fatal(err)
	}
	frame := []rectangle{{9, 540, 60, 45, red}, {9, 583.5, 60, 1.5, black}, {9, 540, 60, 4.5, black}, {9, 544.5, 6, 39, black}, {66, 544.5, 3, 39, black}}
	want := []rectangle{{0, 0, 300, 600, blue}}
	want = append(want, frame...)
	want = append(want, frame...)
	assertRectangles(t, stream(t, parsed(t, &d), 0), want)
}

func TestContinuationEdgesAndNegativeOrigins(t *testing.T) {
	var d pdf.Document
	first, last := newPage(t, &d, 100, 200), newPage(t, &d, 100, 100)
	c := content.FitContainer{First: true, Paint: content.Paint{Borders: borders(black)}, Edges: layout.BoxEdges{Border: layout.Edges{Top: 2, Right: 1, Left: 3}}}
	if err := pgpdf.Decorations(first).Box(c, layout.Rect{X: -4, Y: 10, W: 40, H: 30}); err != nil {
		t.Fatal(err)
	}
	c.First, c.Last = false, true
	c.Edges.Border.Top = 0
	c.Edges.Border.Bottom = 4
	if err := pgpdf.Decorations(last).Box(c, layout.Rect{X: 8, Y: -2, W: 40, H: 30}); err != nil {
		t.Fatal(err)
	}
	r := parsed(t, &d)
	assertRectangles(t, stream(t, r, 0), []rectangle{{-3, 191, 30, 1.5, black}, {-3, 170, 2.25, 21, black}, {26.25, 170, .75, 21, black}})
	assertRectangles(t, stream(t, r, 1), []rectangle{{6, 79, 30, 3, black}, {6, 82, 2.25, 19.5, black}, {35.25, 82, .75, 19.5, black}})
}

func TestTransparentAndDegenerateDecorations(t *testing.T) {
	var d pdf.Document
	p := newPage(t, &d, 100, 100)
	a := pgpdf.Decorations(p)
	c := content.FitContainer{Edges: layout.BoxEdges{Border: layout.Edges{Top: 2, Right: 3, Bottom: 2, Left: 3}}, Paint: content.Paint{Borders: borders(color.NRGBA{R: 100})}}
	c.Paint.Borders[2].Color = color.NRGBA{G: 80} // Invisible RGB channels need not match.
	if err := a.Box(c, layout.Rect{W: 20, H: 20}); err != nil {
		t.Fatal(err)
	}
	if err := a.Page(template.PageInfo{Width: 100, Height: 100}); err != nil {
		t.Fatal(err)
	}
	if err := a.Frame(template.FrameInfo{BorderBox: layout.Rect{W: 50, H: 50}}); err != nil {
		t.Fatal(err)
	}
	// A zero-area rectangle is still geometrically valid and draws no background.
	c = content.FitContainer{Paint: content.Paint{Background: red}}
	for _, rect := range []layout.Rect{{W: 0, H: 20}, {W: 20, H: 0}, {}} {
		if err := a.Box(c, rect); err != nil {
			t.Fatal(err)
		}
	}
	assertRectangles(t, stream(t, parsed(t, &d), 0), nil)
	// Zero-width sides ignore retained source styles/colors, even when omitted
	// edges would otherwise have unsupported paint. Only the effective top draws.
	c.Paint.Borders = borders(color.NRGBA{A: 128})
	c.Paint.Borders[1].Style = "dashed"
	c.Paint.Borders[0] = content.BorderPaint{Style: "solid", Color: black}
	c.Edges.Border.Top = 2
	if err := a.Box(c, layout.Rect{W: 20, H: 2}); err != nil {
		t.Fatal(err)
	}
	assertRectangles(t, stream(t, parsed(t, &d), 0), []rectangle{{0, 98.5, 15, 1.5, red}, {0, 98.5, 15, 1.5, black}})
}

func TestFractionalBordersUsePublishedPrecision(t *testing.T) {
	var d pdf.Document
	p := newPage(t, &d, 100, 100)
	c := content.FitContainer{Edges: layout.BoxEdges{Border: layout.Edges{Top: .1, Right: .2, Bottom: .4, Left: .3}}, Paint: content.Paint{Borders: borders(black)}}
	if err := pgpdf.Decorations(p).Box(c, layout.Rect{W: .5, H: .5}); err != nil {
		t.Fatal(err)
	}
	assertRectangles(t, stream(t, parsed(t, &d), 0), []rectangle{{0, 99.925, .375, .075, black}, {0, 99.625, .375, .3, black}})
}

func TestValidationBeforeBackground(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*content.FitContainer, *layout.Rect)
		want   error
	}{
		{"nan-x", func(_ *content.FitContainer, r *layout.Rect) { r.X = float32(math.NaN()) }, pdf.ErrInvalidInput},
		{"infinite-y", func(_ *content.FitContainer, r *layout.Rect) { r.Y = float32(math.Inf(1)) }, pdf.ErrInvalidInput},
		{"negative-width", func(_ *content.FitContainer, r *layout.Rect) { r.W = -1 }, pdf.ErrInvalidInput},
		{"negative-height", func(_ *content.FitContainer, r *layout.Rect) { r.H = -1 }, pdf.ErrInvalidInput},
		{"nan-border", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Left = float32(math.NaN()) }, pdf.ErrInvalidInput},
		{"negative-border", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Bottom = -1 }, pdf.ErrInvalidInput},
		{"wide-borders", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Left = 19 }, pdf.ErrInvalidInput},
		{"tall-borders", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Bottom = 19 }, pdf.ErrInvalidInput},
		{"background-alpha", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Background.A = 128 }, pdf.ErrUnsupported},
		{"border-alpha", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[3].Color.A = 128 }, pdf.ErrUnsupported},
		{"mixed-colors", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[3].Color = blue }, pdf.ErrUnsupported},
		{"mixed-transparency", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Color.A = 0 }, pdf.ErrUnsupported},
		{"dashed", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "dashed" }, pdf.ErrUnsupported},
		{"missing-style", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "" }, pdf.ErrUnsupported},
		{"none-with-width", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "none" }, pdf.ErrInvalidInput},
		{"hidden-with-width", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "hidden" }, pdf.ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d pdf.Document
			p := newPage(t, &d, 100, 100)
			if err := p.FillRect(1, 2, 3, 4, blue); err != nil {
				t.Fatal(err)
			}
			before := serialize(t, &d)
			c := content.FitContainer{Edges: layout.BoxEdges{Border: layout.Edges{Top: 2, Right: 2, Bottom: 2, Left: 2}}, Paint: content.Paint{Background: red, Borders: borders(black)}}
			r := layout.Rect{W: 20, H: 20}
			tc.change(&c, &r)
			err := pgpdf.Decorations(p).Box(c, r)
			wantPrint := print.ErrInvalidInput
			if tc.want == pdf.ErrUnsupported {
				wantPrint = print.ErrUnsupported
			}
			if !errors.Is(err, tc.want) || !errors.Is(err, wantPrint) || !strings.Contains(err.Error(), "decoration box") {
				t.Fatalf("want %v and %v with box context, got %v", tc.want, wantPrint, err)
			}
			if !bytes.Equal(before, serialize(t, &d)) {
				t.Fatal("invalid border left a painted background")
			}
		})
	}
}

func TestPageAndFrameFailures(t *testing.T) {
	var d pdf.Document
	p := newPage(t, &d, 100, 100)
	a := pgpdf.Decorations(p)
	before := serialize(t, &d)
	err := a.Page(template.PageInfo{Width: 100, Height: 100, Paint: template.Paint{Background: color.NRGBA{A: 1}}})
	if !errors.Is(err, pdf.ErrUnsupported) || !errors.Is(err, print.ErrUnsupported) ||
		!strings.Contains(err.Error(), "decoration page") || !strings.Contains(err.Error(), "batch operation 0") {
		t.Fatal(err)
	}
	f := template.FrameInfo{ID: 7, BorderBox: layout.Rect{W: 20, H: 20}, Border: layout.Edges{Right: 2}, Paint: template.Paint{Background: red}}
	f.Paint.Borders.Right = template.BorderPaint{Style: "dotted", Color: black}
	if err := a.Frame(f); !errors.Is(err, pdf.ErrUnsupported) || !errors.Is(err, print.ErrUnsupported) || !strings.Contains(err.Error(), "frame 7") {
		t.Fatal(err)
	}
	if !bytes.Equal(before, serialize(t, &d)) {
		t.Fatal("failed decoration changed page")
	}
	for _, invalid := range []*pdf.Page{nil, {}} {
		callbacks := pgpdf.Decorations(invalid) // Invalid binding is reported on use.
		unit := layout.Rect{W: 1, H: 1}
		marker := content.PlacedMarker{Marker: content.MarkerInfo{ID: 7, Type: layout.ListMarkerSquare, Ink: unit, Color: black}}
		for context, err := range map[string]error{
			"decoration page": callbacks.Page(template.PageInfo{Width: 1, Height: 1}),
			"frame 5":         callbacks.Frame(template.FrameInfo{ID: 5, BorderBox: unit}),
			"decoration box":  callbacks.Box(content.FitContainer{}, unit),
			"marker 7":        callbacks.Marker(marker, unit),
		} {
			if !errors.Is(err, pdf.ErrInvalidInput) || !errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), context) {
				t.Errorf("invalid PDF target lost categories or %s: %v", context, err)
			}
		}
	}
}

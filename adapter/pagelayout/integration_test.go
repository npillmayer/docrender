package pagelayout_test

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlos7ags/folio/reader"
	"github.com/npillmayer/css-box-layout/layout"
	pgpdf "github.com/npillmayer/docrender/adapter/pagelayout"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

func selectedPages(t *testing.T) (*content.Document, []*pagelayout.Page) {
	t.Helper()
	fontService := glyphot.Services{}
	face, err := fontService.Load(t.Context(), "../../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if err != nil {
		t.Fatal(err)
	}
	if face.Resource.SHA256() != "fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8" {
		t.Fatal("font fixture changed")
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{Default: face.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{face}}, fontService)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper, NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(32) }})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := content.Load(strings.NewReader(`<body id="root" style="font-size:20px;hyphens:none;padding:4px;border:2px solid #112233;background-color:#eeeeee"><div>A<span id="empty" style="display:inline-block;width:4px;border:1px solid #445566"></span><span id="atomic" style="display:inline-block;width:22px;padding:1px;border:1px solid #778899;background-color:#aabbcc"><p style="margin:0">B</p></span></div><p style="margin:0">C</p></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := template.Load(strings.NewReader(`<style>.page{width:300px;height:160px;background-color:#ffeedd}.frame{position:fixed;top:10px;width:120px;height:55px;padding:2px;border:1px solid #223344;background-color:#ddeeff}.main{left:10px;flow-from:main}.unused{left:180px;width:60px;flow-from:unused}</style><body><template id="test" data-type="page"><div class="page"><div class="frame main"></div><div class="frame unused"></div></div></template></body>`), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: prep.FittingAdapter(), Policy: &pagelayout.LossPolicy{Page: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var pages []*pagelayout.Page
	state := run.InitialState()
	for !state.SpanComplete() && len(pages) < 4 {
		a, err := run.PageAttempt(t.Context(), state, "test")
		if err != nil || a.Outcome() != pagelayout.Constructed {
			t.Fatalf("page attempt: %v, %v", a.Outcome(), err)
		}
		pages = append(pages, a.Candidate().Page())
		state = a.Candidate().Successor()
	}
	if !state.SpanComplete() || len(pages) != 2 {
		for i, p := range pages {
			for _, f := range p.Frames() {
				for _, part := range f.Fragments() {
					t.Logf("page %d extent %+v", i+1, part.Extent())
					for _, para := range part.Paragraphs() {
						t.Logf("paragraph extent %+v at %g,%g atomic=%v", para.Extent, para.X, para.Y, para.ParentAtomic.Valid())
					}
				}
			}
		}
		t.Fatalf("fixture must produce two pages: %d", len(pages))
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	return doc, pages
}

func sourceID(doc *content.Document, box content.Box) string {
	info, _ := box.Info()
	s, _ := doc.NodeSource(info.Source.NodeID)
	for _, a := range s.Attributes {
		if a.Key == "id" {
			return a.Val
		}
	}
	return ""
}

func TestTwoFrozenPagesWithTypographyBridge(t *testing.T) {
	source, pages := selectedPages(t)
	var document pdf.Document
	var order []string
	var roots []content.FitContainer
	var rootRects []layout.Rect
	for i, selected := range pages {
		info := selected.Info()
		target := newPage(t, &document, .75*float64(info.Width), .75*float64(info.Height))
		adapter := pgpdf.PDFDecorations(target)
		decorations := paint.Decorations{
			Page: func(p template.PageInfo) error {
				order = append(order, fmt.Sprint("page", i+1))
				return adapter.Page(p)
			},
			Frame: func(f template.FrameInfo) error {
				order = append(order, fmt.Sprint("frame", f.ID))
				return adapter.Frame(f)
			},
			Box: func(c content.FitContainer, r layout.Rect) error {
				if id := sourceID(source, c.Box); id != "" {
					order = append(order, id)
				}
				if c.Box == source.Residual().Root {
					roots = append(roots, c)
					rootRects = append(rootRects, r)
				}
				return adapter.Box(c, r)
			},
		}
		err := paintty.WalkPage(t.Context(), selected, renderot.New(), decorations, func(r *render.FragmentResult, s render.IndexRange, x, y float64) error {
			order = append(order, "glyphs")
			return target.PaintFragmentGlyphs(r, s, x, y)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(order, []string{"page1", "frame1", "root", "glyphs", "empty", "atomic", "glyphs", "frame2", "page2", "frame1", "root", "glyphs", "frame2"}) {
		t.Fatal("callback composition order", order)
	}
	if len(roots) != 2 || !roots[0].First || roots[0].Last || roots[1].First || !roots[1].Last || roots[0].Edges.Border.Bottom != 0 || roots[1].Edges.Border.Top != 0 {
		t.Fatal("continuation fixture", roots)
	}
	r := parsed(t, &document)
	if r.PageCount() != 2 {
		t.Fatal("PDF page count", r.PageCount())
	}
	for i := 0; i < 2; i++ {
		p, err := r.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		if p.Width != 225 || p.Height != 120 {
			t.Fatal("page dimensions", p.Width, p.Height)
		}
		ops := reader.ParseContentStream(stream(t, r, i))
		glyphs, rectangles := 0, 0
		var rgb [3]float64
		var rootBands [][4]float64
		for _, op := range ops {
			switch op.Operator {
			case "rg":
				for j := range rgb {
					rgb[j] = number(t, op.Operands[j])
				}
			case "Tj":
				glyphs++
			case "re":
				rectangles++
				if math.Abs(rgb[0]-float64(0x11)/255) < 1e-6 && math.Abs(rgb[1]-float64(0x22)/255) < 1e-6 {
					rootBands = append(rootBands, [4]float64{number(t, op.Operands[0]), number(t, op.Operands[1]), number(t, op.Operands[2]), number(t, op.Operands[3])})
				}
			case "W", "W*", "cm":
				t.Fatal("unexpected clipping or transform", op.Operator)
			}
		}
		// Page + both frames + root decoration; first page additionally has the
		// empty atomic's two border bands and the full interior decoration.
		if rectangles != []int{22, 15}[i] || glyphs != []int{2, 1}[i] || len(rootBands) != 3 {
			t.Fatal("PDF drawing coverage", i, rectangles, glyphs, rootBands)
		}
		box := rootRects[i]
		x, y, w, h := .75*float64(box.X), .75*float64(box.Y), .75*float64(box.W), .75*float64(box.H)
		yPDF := p.Height - y - 1.5
		if i == 1 {
			yPDF = p.Height - y - h
		}
		want := [4]float64{x, yPDF, w, 1.5}
		for j, v := range want {
			if math.Abs(rootBands[0][j]-v) > 1e-6 {
				t.Fatal("continued horizontal edge", i, rootBands[0], want)
			}
		}
	}
}

func TestDependencyBoundaries(t *testing.T) {
	for _, tc := range []struct {
		pkg       string
		forbidden []string
	}{
		{"github.com/npillmayer/docrender/pdf", []string{"github.com/npillmayer/pagelayout", "github.com/npillmayer/css-box-layout", "github.com/npillmayer/w3c-dom"}},
		{"github.com/npillmayer/docrender/adapter/pagelayout", []string{"github.com/npillmayer/pagelayout/paint/typography", "github.com/npillmayer/pagelayout/preparation/typography", "github.com/npillmayer/typography/glyphing/adapter", "github.com/npillmayer/typography/render/adapter", "github.com/npillmayer/opentype", "github.com/npillmayer/fontfind", "github.com/npillmayer/tytui"}},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		out, err := exec.CommandContext(ctx, "go", "list", "-deps", tc.pkg).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("dependencies: %v: %s", err, out)
		}
		for _, pkg := range strings.Fields(string(out)) {
			for _, prefix := range tc.forbidden {
				if pkg == prefix || strings.HasPrefix(pkg, prefix+"/") {
					t.Fatalf("%s imports %s", tc.pkg, pkg)
				}
			}
		}
	}
}

package pagelayoutpdf_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
	typrint "github.com/npillmayer/docrender/adapter/typography"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

// batchRecorder keeps each submission separate so traversal order and
// the boundaries between decorations and glyphs can be checked before capture.
type batchRecorder struct {
	calls   int
	batches []print.Batch
}

func (r *batchRecorder) Submit(batch print.Batch) error {
	r.calls++
	r.batches = append(r.batches, batch)
	return nil
}

func TestNeutralTwoPagesWithTypographyAndAtomics(t *testing.T) {
	source, pages := selectedPages(t)
	var target batchRecorder
	var order []string
	var roots []content.FitContainer
	var rootBatches []print.Batch
	for i, selected := range pages {
		adapter := pgprint.Decorations(&target)
		glyphs := typrint.FragmentGlyphs(&target)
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
				if err := adapter.Box(c, r); err != nil {
					return err
				}
				if c.Box == source.Residual().Root {
					roots = append(roots, c)
					rootBatches = append(rootBatches, target.batches[len(target.batches)-1])
				}
				return nil
			},
		}
		err := paintty.WalkPage(t.Context(), selected, renderot.New(), decorations, func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
			order = append(order, "glyphs")
			return glyphs(r, span, x, y)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(order, []string{"page1", "frame1", "root", "glyphs", "empty", "atomic", "glyphs", "frame2", "page2", "frame1", "root", "glyphs", "frame2"}) {
		t.Fatal("paragraph/atomic interleaving changed", order)
	}
	if len(roots) != 2 || roots[0].Edges.Border.Bottom != 0 || roots[1].Edges.Border.Top != 0 {
		t.Fatal("fixture needs a continued root", roots)
	}
	for i, batch := range rootBatches {
		if batch.Len() != 4 {
			t.Fatal("continued root needs background and three effective edges", batch.Len())
		}
		bg, _ := batch.Op(0)
		full, _ := bg.Rect()
		edge, _ := batch.Op(1)
		r, _ := edge.Rect()
		wantY := full.Y
		if i == 1 {
			wantY += full.H - r.H
		}
		if bg.Role() != print.RoleBoxBackground || edge.Role() != print.RoleBorder || r.Y != wantY || r.W != full.W {
			t.Fatal("wrong continuation border", i, full, r)
		}
	}
	// Inspect actual submission order, including otherwise unlabelled boxes.
	pageCount, frameCount, glyphCount := 0, 0, 0
	for _, batch := range target.batches {
		first, _ := batch.Op(0)
		switch first.Role() {
		case print.RolePageBackground:
			pageCount++
		case print.RoleFrameBackground:
			frameCount++
		case print.RoleText:
			for i := range batch.Len() {
				op, _ := batch.Op(i)
				run, _ := op.GlyphRun()
				glyphCount += run.GlyphCount()
			}
		}
	}
	if pageCount != 2 || frameCount != 4 || glyphCount != 3 || target.calls != len(target.batches) {
		t.Fatal("selected coverage", pageCount, frameCount, glyphCount)
	}
}

func TestCapturedTwoPagesMatchNeutralTraversal(t *testing.T) {
	_, pages := selectedPages(t) // Continued container, atomics and unused frames; preparation is closed.
	var captured []print.Page
	var expected [][]print.Op
	for _, selected := range pages {
		var direct batchRecorder
		if err := paintty.WalkPage(t.Context(), selected, renderot.New(),
			pgprint.Decorations(&direct), typrint.FragmentGlyphs(&direct)); err != nil {
			t.Fatal(err)
		}
		var want []print.Op
		for _, batch := range direct.batches {
			for i := range batch.Len() {
				op, _ := batch.Op(i)
				want = append(want, op)
			}
		}
		info := selected.Info()
		page, err := print.CapturePage(t.Context(), .75*float64(info.Width), .75*float64(info.Height),
			func(target print.Target) error {
				return paintty.WalkPage(t.Context(), selected, renderot.New(),
					pgprint.Decorations(target), typrint.FragmentGlyphs(target))
			})
		if err != nil {
			t.Fatal(err)
		}
		captured = append(captured, page)
		expected = append(expected, want)
	}
	pages = nil
	pageCount, frameCount, glyphCount := 0, 0, 0
	for i, page := range captured {
		w, h := page.Size()
		if !page.Valid() || w != 225 || h != 120 {
			t.Fatal("captured page dimensions changed", w, h)
		}
		var got []print.Op
		if err := page.Walk(func(op print.Op) error {
			got = append(got, op)
			switch op.Role() {
			case print.RolePageBackground:
				pageCount++
			case print.RoleFrameBackground:
				frameCount++
			case print.RoleText:
				run, _ := op.GlyphRun()
				glyphCount += run.GlyphCount()
				res := run.Font().Resource()
				if res.SHA256() != "fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8" {
					t.Fatal("font resource was not retained")
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, expected[i]) {
			t.Fatalf("page %d changed painting order, effective edges, glyphs, fonts or coordinates", i+1)
		}
	}
	if pageCount != 2 || frameCount != 4 || glyphCount != 3 {
		t.Fatal("capture omitted selected material", pageCount, frameCount, glyphCount)
	}
}

func TestCaptureRejectsLateTraversalFailure(t *testing.T) {
	source, pages := selectedPages(t)
	want := errors.New("stop inside atomic interior")
	glyphCalls := 0
	page, err := print.CapturePage(t.Context(), 225, 120, func(target print.Target) error {
		decorations := pgprint.Decorations(target)
		box := decorations.Box
		decorations.Box = func(c content.FitContainer, rect layout.Rect) error {
			if err := box(c, rect); err != nil {
				return err
			}
			if sourceID(source, c.Box) == "atomic" {
				return want
			}
			return nil
		}
		glyphs := typrint.FragmentGlyphs(target)
		return paintty.WalkPage(t.Context(), pages[0], renderot.New(), decorations,
			func(result *render.FragmentResult, span render.IndexRange, x, y float64) error {
				glyphCalls++
				return glyphs(result, span, x, y)
			})
	})
	var traversal *paint.Error
	if page.Valid() || !errors.Is(err, want) || !errors.As(err, &traversal) || glyphCalls != 1 {
		t.Fatal("late traversal failure published a page or lost its cause", err, glyphCalls)
	}
}

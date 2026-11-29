package pagelayout_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/carlos7ags/folio/reader"
	pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
	typrint "github.com/npillmayer/docrender/adapter/typography"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

// Compare emitted drawing instructions rather than q/BT grouping, which may
// differ when a glyph callback contains several neutral font/color runs.
func drawingInstructions(data []byte) []string {
	var instructions []string
	for _, op := range reader.ParseContentStream(data) {
		switch op.Operator {
		case "q", "Q", "BT", "ET":
			continue
		}
		instructions = append(instructions, fmt.Sprintf("%s %v", op.Operator, op.Operands))
	}
	return instructions
}

func TestPDFTargetMatchesDirectTwoPageTraversal(t *testing.T) {
	_, pages := selectedPages(t) // Actual layout; preparation is already closed.
	var direct, neutral, replayed pdf.Document
	for _, selected := range pages {
		info := selected.Info()
		p1 := newPage(t, &direct, .75*float64(info.Width), .75*float64(info.Height))
		p2 := newPage(t, &neutral, .75*float64(info.Width), .75*float64(info.Height))
		if err := paintty.WalkPage(t.Context(), selected, renderot.New(),
			pgprint.PDFDecorations(p1), p1.PaintFragmentGlyphs); err != nil {
			t.Fatal(err)
		}
		if err := paintty.WalkPage(t.Context(), selected, renderot.New(),
			pgprint.Decorations(p2), typrint.FragmentGlyphs(p2)); err != nil {
			t.Fatal(err)
		}
		captured, err := print.CapturePage(t.Context(), .75*float64(info.Width), .75*float64(info.Height),
			func(target print.Target) error {
				return paintty.WalkPage(t.Context(), selected, renderot.New(),
					pgprint.Decorations(target), typrint.FragmentGlyphs(target))
			})
		if err != nil {
			t.Fatal(err)
		}
		w, h := captured.Size()
		if err := print.ReplayPage(t.Context(), captured, newPage(t, &replayed, w, h)); err != nil {
			t.Fatal(err)
		}
	}
	a, b, c := parsed(t, &direct), parsed(t, &neutral), parsed(t, &replayed)
	if a.PageCount() != 2 || b.PageCount() != 2 || c.PageCount() != 2 {
		t.Fatal("fixture must produce two pages")
	}
	for i := range 2 {
		want, got := drawingInstructions(stream(t, a, i)), drawingInstructions(stream(t, b, i))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("page %d changed decoration, continuation edges, atomic interleaving or glyph placement\ngot: %v\nwant: %v", i+1, got, want)
		}
		if replay := drawingInstructions(stream(t, c, i)); !reflect.DeepEqual(replay, want) {
			t.Fatalf("replayed page %d changed resolved drawing\ngot: %v\nwant: %v", i+1, replay, want)
		}
	}
}

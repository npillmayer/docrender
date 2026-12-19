package pagelayoutpdf_test

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/reader"
	"github.com/npillmayer/css-box-layout/layout"
	pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
	pgpdf "github.com/npillmayer/docrender/adapter/pagelayoutpdf"
	typrint "github.com/npillmayer/docrender/adapter/typography"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

// Both bindings target the same page. Only the direct binding classifies
// conversion errors as PDF errors. Submit supplies both categories itself.
func TestPDFTargetDecorationErrors(t *testing.T) {
	source, err := content.Load(strings.NewReader(`<body><p>Test</p></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	box := content.FitContainer{
		Box:   source.Residual().Root,
		Edges: layout.BoxEdges{Border: layout.Edges{Top: 1, Left: 1}},
		Paint: content.Paint{Background: red, Borders: borders(black)},
	}
	info, _ := box.Box.Info()
	boxContext := fmt.Sprintf("decoration box %d:%d", info.Tree, info.ID)
	oversized, mixed, background, border := box, box, box, box
	oversized.Edges.Border.Top = 21
	mixed.Paint.Borders[3].Color = blue
	background.Paint.Background.A = 128
	// All visible sides agree, so the first border fails only after the
	// opaque background has passed PDF validation in the same batch.
	border.Paint.Borders = borders(color.NRGBA{A: 128})

	for _, tc := range []struct {
		name       string
		box        content.FitContainer
		printCause error
		pdfCause   error
		operation  string // Empty when conversion fails before submission.
	}{
		{"oversized border", oversized, print.ErrInvalidInput, pdf.ErrInvalidInput, ""},
		{"mixed colors", mixed, print.ErrUnsupported, pdf.ErrUnsupported, ""},
		{"background alpha", background, print.ErrUnsupported, pdf.ErrUnsupported, "batch operation 0"},
		{"border alpha", border, print.ErrUnsupported, pdf.ErrUnsupported, "batch operation 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var doc pdf.Document
			page := newPage(t, &doc, 100, 100)
			if err := page.FillRect(1, 2, 3, 4, blue); err != nil {
				t.Fatal(err)
			}
			before := serialize(t, &doc)
			rect := layout.Rect{W: 20, H: 20}
			check := func(binding string, err error, wantPDF bool) {
				t.Helper()
				if !errors.Is(err, tc.printCause) || !strings.Contains(err.Error(), boxContext) {
					t.Fatalf("%s lost print cause or box identity: %v", binding, err)
				}
				if wantPDF && !errors.Is(err, tc.pdfCause) {
					t.Errorf("%s lost %v: %v", binding, tc.pdfCause, err)
				}
				if !wantPDF && (errors.Is(err, pdf.ErrInvalidInput) || errors.Is(err, pdf.ErrUnsupported)) {
					t.Errorf("%s added a PDF category before submission: %v", binding, err)
				}
				if tc.operation != "" && !strings.Contains(err.Error(), tc.operation) {
					t.Errorf("%s lost %s: %v", binding, tc.operation, err)
				}
				if !bytes.Equal(before, serialize(t, &doc)) {
					t.Fatalf("%s changed the page after rejection", binding)
				}
			}
			check("neutral", pgprint.Decorations(page).Box(tc.box, rect), tc.operation != "")
			check("direct", pgpdf.Decorations(page).Box(tc.box, rect), true)
		})
	}
}

func TestNilPDFTargetErrorPrecedence(t *testing.T) {
	// A typed nil target and an unsupported shape give distinguishable errors.
	var page *pdf.Page
	m := content.PlacedMarker{Marker: content.MarkerInfo{ID: 7, Type: layout.ListMarkerNone}}
	err := pgprint.Decorations(page).Marker(m, layout.Rect{})
	if !errors.Is(err, print.ErrInvalidInput) || errors.Is(err, print.ErrUnsupported) || errors.Is(err, pdf.ErrInvalidInput) ||
		!strings.Contains(err.Error(), "marker 7") {
		t.Fatalf("neutral binding should report the missing target first: %v", err)
	}
	err = pgpdf.Decorations(page).Marker(m, layout.Rect{})
	if !errors.Is(err, print.ErrUnsupported) || !errors.Is(err, pdf.ErrUnsupported) ||
		errors.Is(err, pdf.ErrInvalidInput) || errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), "marker 7") {
		t.Fatalf("direct binding should report conversion failure first: %v", err)
	}
}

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
			pgpdf.Decorations(p1), p1.PaintFragmentGlyphs); err != nil {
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

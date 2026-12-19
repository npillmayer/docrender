package pagelayoutpdf_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	pgpdf "github.com/npillmayer/docrender/adapter/pagelayoutpdf"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
)

func TestMarkerDrawingOnPDFPage(t *testing.T) {
	var direct, reference pdf.Document
	draw := pgpdf.Decorations(newPage(t, &direct, 120, 90))
	for i, kind := range []layout.ListMarkerType{layout.ListMarkerDisc, layout.ListMarkerCircle, layout.ListMarkerSquare} {
		marker := content.PlacedMarker{Marker: content.MarkerInfo{
			Type: kind, Ink: layout.Rect{X: 1, Y: 2, W: 6, H: 6}, Stroke: 1, Color: blue,
		}}
		placed := layout.Rect{X: float32(10 + 12*i), Y: 20, W: 10, H: 10}
		if err := draw.Marker(marker, placed); err != nil {
			t.Fatal(kind, err)
		}
	}

	// Reference geometry is in big points. The circle's ink rectangle
	// already follows its centerline, so its stroke needs no second inset.
	op := func(value print.Op, err error) print.Op {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	batch, err := print.NewBatch(
		op(print.NewFillEllipse(print.Rect{X: 8.25, Y: 16.5, W: 4.5, H: 4.5}, blue, print.RoleMarker)),
		op(print.NewStrokeEllipse(print.Rect{X: 17.25, Y: 16.5, W: 4.5, H: 4.5}, .75, blue, print.RoleMarker)),
		op(print.NewFillRect(print.Rect{X: 26.25, Y: 16.5, W: 4.5, H: 4.5}, blue, print.RoleMarker)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := newPage(t, &reference, 120, 90).Submit(batch); err != nil {
		t.Fatal(err)
	}
	got := drawingInstructions(stream(t, parsed(t, &direct), 0))
	want := drawingInstructions(stream(t, parsed(t, &reference), 0))
	if len(got) == 0 || !slices.Equal(got, want) {
		t.Fatalf("marker drawing: got %v, want %v", got, want)
	}
}

func TestMarkerRejectionKeepsContextAndPage(t *testing.T) {
	var doc pdf.Document
	page := newPage(t, &doc, 120, 90)
	before := serialize(t, &doc)
	direct := pgpdf.Decorations(page)
	m := content.PlacedMarker{Marker: content.MarkerInfo{
		ID: 7, Type: layout.ListMarkerCircle, Ink: layout.Rect{W: 6, H: 6}, Color: black,
	}}
	if err := direct.Marker(m, layout.Rect{}); !errors.Is(err, pdf.ErrInvalidInput) || !errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), "marker 7") {
		t.Fatal("invalid circle lost its error categories or identity", err)
	}
	m.Marker.Type = layout.ListMarkerNone
	if err := direct.Marker(m, layout.Rect{}); !errors.Is(err, pdf.ErrUnsupported) || !errors.Is(err, print.ErrUnsupported) || !strings.Contains(err.Error(), "marker 7") {
		t.Fatal("unknown shape lost its error categories or identity", err)
	}
	m.Marker.Color.A = 127
	m.Marker.Stroke = 1
	for _, kind := range []layout.ListMarkerType{layout.ListMarkerDisc, layout.ListMarkerCircle, layout.ListMarkerSquare} {
		m.Marker.Type = kind
		err := direct.Marker(m, layout.Rect{})
		if !errors.Is(err, pdf.ErrUnsupported) || !errors.Is(err, print.ErrUnsupported) ||
			!strings.Contains(err.Error(), "marker 7") || !strings.Contains(err.Error(), "batch operation 0") {
			t.Fatalf("PDF rejection for %v lost marker or submission context: %v", kind, err)
		}
	}
	if !bytes.Equal(before, serialize(t, &doc)) {
		t.Fatal("rejected marker changed the PDF")
	}
}

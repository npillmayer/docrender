package pagelayout_test

import (
	"image/color"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
)

func TestMarkerDrawingUsesRetainedValues(t *testing.T) {
	for _, kind := range []layout.ListMarkerType{layout.ListMarkerDisc, layout.ListMarkerCircle, layout.ListMarkerSquare} {
		target := &captureTarget{}
		record := content.PlacedMarker{Marker: content.MarkerInfo{Type: kind, Ink: layout.Rect{X: 1, Y: 2, W: 6, H: 6}, Stroke: 1, Color: color.NRGBA{B: 80, A: 255}}}
		err := pgprint.Decorations(target).Marker(record, layout.Rect{X: 10, Y: 20, W: 999, H: 999})
		if err != nil {
			t.Fatal(err)
		}
		if target.calls != 1 || target.batches[0].Len() != 1 {
			t.Fatal("marker split")
		}
		op, _ := target.batches[0].Op(0)
		r, stroke, ok := op.Ellipse()
		if kind == layout.ListMarkerSquare {
			r, ok = op.Rect()
		}
		if !ok || r != (print.Rect{X: 8.25, Y: 16.5, W: 4.5, H: 4.5}) || op.Role() != print.RoleMarker || op.Color() != record.Marker.Color {
			t.Fatal("sizing recomputed", op)
		}
		if kind == layout.ListMarkerCircle && stroke != .75 {
			t.Fatal(stroke)
		}
	}
}

package pagelayout

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
)

// markerBatch translates local ink by the metric box origin. Its dimensions
// include layout spacing, so only the retained ink determines the shape.
// Circle bounds already describe the centerline, including the stroke inset.
func markerBatch(m content.MarkerInfo, placed layout.Rect) (print.Batch, error) {
	r := rectBP(
		float64(placed.X)+float64(m.Ink.X), float64(placed.Y)+float64(m.Ink.Y),
		float64(m.Ink.W), float64(m.Ink.H),
	)
	var op print.Op
	var err error
	switch m.Type {
	case layout.ListMarkerDisc:
		op, err = print.NewFillEllipse(r, m.Color, print.RoleMarker)
	case layout.ListMarkerCircle:
		op, err = print.NewStrokeEllipse(r, bpPerPixel*float64(m.Stroke), m.Color, print.RoleMarker)
	case layout.ListMarkerSquare:
		op, err = print.NewFillRect(r, m.Color, print.RoleMarker)
	default:
		return print.Batch{}, fmt.Errorf("%w: marker type %v", print.ErrUnsupported, m.Type)
	}
	if err != nil {
		return print.Batch{}, err
	}
	return print.NewBatch(op)
}

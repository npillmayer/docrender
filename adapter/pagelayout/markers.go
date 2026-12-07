package pagelayout

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
)

func submitMarker(target print.Target, m content.PlacedMarker, placed layout.Rect) error {
	if nilTarget(target) {
		return fmt.Errorf("%w: marker target required", print.ErrInvalidInput)
	}
	ink := m.Marker.Ink
	r := print.Rect{X: .75 * (float64(placed.X) + float64(ink.X)), Y: .75 * (float64(placed.Y) + float64(ink.Y)), W: .75 * float64(ink.W), H: .75 * float64(ink.H)}
	var op print.Op
	var err error
	switch m.Marker.Type {
	case layout.ListMarkerDisc:
		op, err = print.NewFillEllipse(r, m.Marker.Color, print.RoleMarker)
	case layout.ListMarkerCircle:
		op, err = print.NewStrokeEllipse(r, .75*float64(m.Marker.Stroke), m.Marker.Color, print.RoleMarker)
	case layout.ListMarkerSquare:
		op, err = print.NewFillRect(r, m.Marker.Color, print.RoleMarker)
	default:
		err = fmt.Errorf("%w: marker type", print.ErrUnsupported)
	}
	if err != nil {
		return fmt.Errorf("print marker %d: %w", m.Marker.ID, err)
	}
	batch, err := print.NewBatch(op)
	if err != nil {
		return err
	}
	return target.Submit(batch)
}

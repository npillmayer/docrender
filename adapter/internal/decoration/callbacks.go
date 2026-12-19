// Package decoration converts resolved page layout geometry and paint into
// drawing batches shared by the output adapters.
package decoration

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

// Callbacks binds page, frame, box and marker drawing. Image remains unset.
// Each callback invokes submit once with a complete batch or a conversion
// error. On conversion failure, submit must return an error without drawing
// and may add a target-specific error category. The callback wraps any
// returned error with the identity of the decoration that failed.
func Callbacks(submit func(print.Batch, error) error) paint.Decorations {
	return paint.Decorations{
		Page: func(p template.PageInfo) error {
			rect := layout.Rect{W: p.Width, H: p.Height}
			err := submit(decorationBatch(rect, layout.Edges{}, p.Paint.Background,
				[4]content.BorderPaint{}, print.RolePageBackground))
			if err != nil {
				return fmt.Errorf("decoration page: %w", err)
			}
			return nil
		},
		Frame: func(f template.FrameInfo) error {
			b := f.Paint.Borders
			borders := [4]content.BorderPaint{
				{Style: string(b.Top.Style), Color: b.Top.Color},
				{Style: string(b.Right.Style), Color: b.Right.Color},
				{Style: string(b.Bottom.Style), Color: b.Bottom.Color},
				{Style: string(b.Left.Style), Color: b.Left.Color},
			}
			err := submit(decorationBatch(f.BorderBox, f.Border, f.Paint.Background, borders, print.RoleFrameBackground))
			if err != nil {
				return fmt.Errorf("decoration frame %d: %w", f.ID, err)
			}
			return nil
		},
		Box: func(c content.FitContainer, pageBorder layout.Rect) error {
			err := submit(decorationBatch(pageBorder, c.Edges.Border, c.Paint.Background, c.Paint.Borders, print.RoleBoxBackground))
			if err != nil {
				if info, ok := c.Box.Info(); ok {
					return fmt.Errorf("decoration box %d:%d: %w", info.Tree, info.ID, err)
				}
				return fmt.Errorf("decoration box: %w", err)
			}
			return nil
		},
		Marker: func(m content.PlacedMarker, placed layout.Rect) error {
			if err := submit(markerBatch(m.Marker, placed)); err != nil {
				return fmt.Errorf("decoration marker %d: %w", m.Marker.ID, err)
			}
			return nil
		},
	}
}

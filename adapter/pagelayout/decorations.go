package pagelayout

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

// PDFDecorations binds the callbacks described by [Decorations] to a page
// created by [pdf.Document.AddPage]. Each callback validates the complete
// decoration before drawing. Earlier successful callbacks remain visible.
//
// PDF accepts opaque and fully transparent colors. Partial alpha and
// unsupported styles wrap [pdf.ErrUnsupported]. Invalid geometry or pages
// wrap [pdf.ErrInvalidInput]. Errors are reported when the callback runs.
func PDFDecorations(target *pdf.Page) paint.Decorations {
	return callbacks(func(batch print.Batch, err error) error {
		// Submit already reports PDF errors. Conversion failures occur before
		// Submit, so give them the same PDF classification at this boundary.
		if err == nil {
			return target.Submit(batch)
		}
		if errors.Is(err, print.ErrUnsupported) {
			return fmt.Errorf("%w: %w", pdf.ErrUnsupported, err)
		}
		return fmt.Errorf("%w: %w", pdf.ErrInvalidInput, err)
	})
}

// Decorations binds page, frame, box and marker callbacks to target. Each
// callback calls [print.Target.Submit] once after the whole decoration is
// valid. A nil target, including a typed nil, fails on use. Target errors
// retain their causes and stop the callback without retry.
//
// Page covers the page dimensions. Frame uses BorderBox and Border. Box uses
// the supplied border rectangle and effective continuation edges. Backgrounds
// precede border bands in top, bottom, left, right order. Zero-width sides
// are omitted. Transparent and zero-area fills retain their colors and roles.
//
// Positive-width sides must be solid and share one color or all be transparent.
// Mixed colors and unsupported styles wrap [print.ErrUnsupported]. Negative
// extents, nonfinite geometry, oversized borders and positive widths with
// none or hidden styles wrap [print.ErrInvalidInput].
//
// Marker draws one [print.RoleMarker] operation at the supplied placement.
// Discs are filled ellipses, circles are stroked ellipses and squares are
// filled rectangles. The marker supplies its own ink bounds, stroke and color.
func Decorations(target print.Target) paint.Decorations {
	return callbacks(func(batch print.Batch, err error) error {
		if nilTarget(target) {
			return fmt.Errorf("%w: decoration target required", print.ErrInvalidInput)
		}
		if err != nil {
			return err
		}
		return target.Submit(batch)
	})
}

// Both bindings consume the same conversion result. Only the binding knows
// which error category its caller expects when conversion fails.
func callbacks(submit func(print.Batch, error) error) paint.Decorations {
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

func nilTarget(target print.Target) bool {
	if target == nil {
		return true
	}
	v := reflect.ValueOf(target)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Interface, reflect.Chan:
		return v.IsNil()
	}
	return false
}

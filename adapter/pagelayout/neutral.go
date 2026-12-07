package pagelayout

import (
	"fmt"
	"image/color"
	"reflect"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

// Decorations binds page, frame and box decoration to a neutral drawing target.
// Binding has no effects. Each callback constructs one complete immutable batch
// before calling target.Submit once. A nil target, including a typed nil, is
// rejected on invocation. Use the callbacks and their target serially.
//
// Geometry arrives in CSS pixels, top-left, Y down, and is converted to big
// points once. Page covers (0, 0, Width, Height); Frame uses BorderBox and Border;
// Box uses pageBorder and Edges.Border. These are already resolved page origins
// and effective continuation edges. No ancestors, First/Last flags, clipping,
// source-root propagation or atomic offsets are applied here.
//
// Each batch contains the background first, with RolePageBackground,
// RoleFrameBackground or RoleBoxBackground, followed by RoleBorder bands in
// top, bottom, left, right order. Zero-width sides are absent, regardless of
// their retained source paint. Transparent and zero-area fills remain available
// for inspection or recoloring. All NRGBA alpha values are retained; target
// support is separate from conversion.
//
// Border geometry supports square solid sides with a common color on all
// positive-width sides, or wholly transparent sides (whose invisible RGB may
// differ). Widths may differ. Other styles or mixed side colors wrap
// print.ErrUnsupported: their corner/style geometry needs a separate design.
// Nonfinite geometry, negative extents/widths, widths exceeding an extent, and
// positive widths with none/hidden styles wrap print.ErrInvalidInput.
//
// Conversion failure never calls the target. Errors add page/frame/box context
// and preserve underlying causes. Target errors are not retried; the target owns
// complete-batch preflight and its emission-failure policy. Earlier submissions
// are not rolled back. Closures retain only target; batches retain numeric
// geometry, colors and roles, with no source boxes or preparation services.
// Page creation, finalization and paragraph/atomic traversal belong to the caller.
func Decorations(target print.Target) paint.Decorations {
	return paint.Decorations{
		Marker: func(m content.PlacedMarker, rect layout.Rect) error { return submitMarker(target, m, rect) },
		Page: func(p template.PageInfo) error {
			if err := submitDecoration(target, layout.Rect{W: p.Width, H: p.Height}, layout.Edges{}, p.Paint.Background, [4]content.BorderPaint{}, print.RolePageBackground); err != nil {
				return fmt.Errorf("print decoration page: %w", err)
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
			if err := submitDecoration(target, f.BorderBox, f.Border, f.Paint.Background, borders, print.RoleFrameBackground); err != nil {
				return fmt.Errorf("print decoration frame %d: %w", f.ID, err)
			}
			return nil
		},
		Box: func(c content.FitContainer, pageBorder layout.Rect) error {
			if err := submitDecoration(target, pageBorder, c.Edges.Border, c.Paint.Background, c.Paint.Borders, print.RoleBoxBackground); err != nil {
				if info, ok := c.Box.Info(); ok {
					return fmt.Errorf("print decoration box %d:%d: %w", info.Tree, info.ID, err)
				}
				return fmt.Errorf("print decoration box: %w", err)
			}
			return nil
		},
	}
}

// submitDecoration publishes no prefix, even when validation of a later side
// fails. The submitted batch contains only detached print values.
func submitDecoration(target print.Target, rect layout.Rect, edges layout.Edges, background color.NRGBA, borders [4]content.BorderPaint, role print.PaintRole) error {
	if nilTarget(target) {
		return fmt.Errorf("%w: decoration target required", print.ErrInvalidInput)
	}
	batch, err := decorationBatch(rect, edges, background, borders, role)
	if err != nil {
		return err
	}
	return target.Submit(batch)
}

// decorationBatch preserves PDFDecorations' square-band calculation without
// invoking PDF or imposing its alpha restrictions. Source side indexes are
// top/right/bottom/left; the drawing order is background/top/bottom/left/right.
func decorationBatch(rect layout.Rect, edges layout.Edges, background color.NRGBA, borders [4]content.BorderPaint, role print.PaintRole) (print.Batch, error) {
	x, y, w, h := float64(rect.X), float64(rect.Y), float64(rect.W), float64(rect.H)
	widths := [4]float64{float64(edges.Top), float64(edges.Right), float64(edges.Bottom), float64(edges.Left)}
	if !finite(x) || !finite(y) || !finite(w) || !finite(h) || w < 0 || h < 0 {
		return print.Batch{}, fmt.Errorf("%w: decoration rectangle", print.ErrInvalidInput)
	}
	for i, width := range widths {
		if !finite(width) || width < 0 {
			return print.Batch{}, fmt.Errorf("%w: border width on side %d", print.ErrInvalidInput, i)
		}
	}
	// Keep edge fitting and middle height in the snapshots' float32 precision:
	// e.g. 0.1 + 0.4 borders fit a published 0.5 extent. Promote positions before
	// addition to avoid float32 overflow; convert each final band once.
	horizontal, vertical := edges.Left+edges.Right, edges.Top+edges.Bottom
	if horizontal > rect.W || vertical > rect.H {
		return print.Batch{}, fmt.Errorf("%w: border widths exceed decoration extent", print.ErrInvalidInput)
	}
	var common color.NRGBA
	haveBorder := false
	for i, width := range widths {
		if width == 0 {
			continue
		}
		border := borders[i]
		switch border.Style {
		case "solid":
		case "none", "hidden":
			return print.Batch{}, fmt.Errorf("%w: positive effective width for %s border on side %d", print.ErrInvalidInput, border.Style, i)
		default:
			return print.Batch{}, fmt.Errorf("%w: border style %q on side %d", print.ErrUnsupported, border.Style, i)
		}
		if haveBorder && (common.A != border.Color.A || common.A != 0 && common != border.Color) {
			return print.Batch{}, fmt.Errorf("%w: border color on side %d: positive-width sides need one common color or wholly transparent paint", print.ErrUnsupported, i)
		}
		common, haveBorder = border.Color, true
	}
	var ops []print.Op
	fill := func(x, y, w, h float64, c color.NRGBA, purpose print.PaintRole) error {
		op, err := print.NewFillRect(print.Rect{X: .75 * x, Y: .75 * y, W: .75 * w, H: .75 * h}, c, purpose)
		if err == nil {
			ops = append(ops, op)
		}
		return err
	}
	if err := fill(x, y, w, h, background, role); err != nil {
		return print.Batch{}, err
	}
	t, r, b, l := widths[0], widths[1], widths[2], widths[3]
	middle := float64(rect.H - vertical)
	// Full-width top/bottom and the remaining middle sides retain the existing
	// corner allocation. Only absent effective edges are omitted, not no-ink data.
	bands := [4][4]float64{
		{x, y, w, t},
		{x + w - r, y + t, r, middle},
		{x, y + h - b, w, b},
		{x, y + t, l, middle},
	}
	for _, side := range [...]int{0, 2, 3, 1} {
		if widths[side] == 0 {
			continue
		}
		band := bands[side]
		if err := fill(band[0], band[1], band[2], band[3], borders[side].Color, print.RoleBorder); err != nil {
			return print.Batch{}, fmt.Errorf("border side %d: %w", side, err)
		}
	}
	return print.NewBatch(ops...)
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

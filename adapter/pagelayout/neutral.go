package pagelayout

import (
	"fmt"
	"image/color"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
)

const bpPerPixel = 72.0 / 96.0

func rectBP(x, y, w, h float64) print.Rect {
	return print.Rect{X: x * bpPerPixel, Y: y * bpPerPixel, W: w * bpPerPixel, H: h * bpPerPixel}
}

// Sides in content.Paint.Borders are in CSS order. Painting starts with the
// two full-width bands so the remaining sides only cover the middle height.
const (
	top = iota
	right
	bottom
	left
)

func decorationBatch(rect layout.Rect, edges layout.Edges, background color.NRGBA,
	borders [4]content.BorderPaint, role print.PaintRole,
) (print.Batch, error) {
	// Promote before adding offsets. Two finite float32 values can overflow
	// at source precision even when their sum fits easily in a print.Rect.
	x, y, w, h := float64(rect.X), float64(rect.Y), float64(rect.W), float64(rect.H)
	bg, err := print.NewFillRect(rectBP(x, y, w, h), background, role)
	if err != nil {
		return print.Batch{}, fmt.Errorf("decoration rectangle: %w", err)
	}
	if edges == (layout.Edges{}) {
		return print.NewBatch(bg)
	}
	if err := validateBorders(rect, edges, borders); err != nil {
		return print.Batch{}, err
	}
	t, r, b, l := float64(edges.Top), float64(edges.Right), float64(edges.Bottom), float64(edges.Left)
	middle := float64(rect.H - (edges.Top + edges.Bottom))
	bands := [...]struct {
		side  int
		width float64
		rect  print.Rect
	}{
		{top, t, rectBP(x, y, w, t)},
		{bottom, b, rectBP(x, y+h-b, w, b)},
		{left, l, rectBP(x, y+t, l, middle)},
		{right, r, rectBP(x+w-r, y+t, r, middle)},
	}
	// A positive side can have zero area when the top and bottom meet.
	// Keep it for inspection, even though it produces no ink in PDF.
	ops := make([]print.Op, 1, 5)
	ops[0] = bg
	for _, band := range bands {
		if band.width == 0 {
			continue
		}
		op, err := print.NewFillRect(band.rect, borders[band.side].Color, print.RoleBorder)
		if err != nil {
			return print.Batch{}, fmt.Errorf("border side %d: %w", band.side, err)
		}
		ops = append(ops, op)
	}
	return print.NewBatch(ops...)
}

func validateBorders(rect layout.Rect, edges layout.Edges, borders [4]content.BorderPaint) error {
	widths := [4]float32{edges.Top, edges.Right, edges.Bottom, edges.Left}
	for i, width := range widths {
		if width < 0 || math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) {
			return fmt.Errorf("%w: border width on side %d", print.ErrInvalidInput, i)
		}
	}
	// Keep fitting and middle height at the published float32 precision.
	// For example, 0.1 and 0.4 pixel borders fit a 0.5 pixel box.
	if edges.Left+edges.Right > rect.W || edges.Top+edges.Bottom > rect.H {
		return fmt.Errorf("%w: border widths exceed decoration extent", print.ErrInvalidInput)
	}
	var common color.NRGBA
	haveBorder := false
	for i, width := range widths {
		if width == 0 {
			continue // A continuation can omit a side while retaining its source style.
		}
		border := borders[i]
		switch border.Style {
		case "solid":
		case "none", "hidden":
			return fmt.Errorf("%w: positive effective width for %s border on side %d", print.ErrInvalidInput, border.Style, i)
		default:
			return fmt.Errorf("%w: border style %q on side %d", print.ErrUnsupported, border.Style, i)
		}
		if haveBorder && common != border.Color && (common.A != 0 || border.Color.A != 0) {
			return fmt.Errorf("%w: border color on side %d differs from other positive-width sides", print.ErrUnsupported, i)
		}
		common, haveBorder = border.Color, true
	}
	return nil
}

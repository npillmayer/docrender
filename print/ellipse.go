package print

import "image/color"

// NewFillEllipse retains an ellipse inscribed in bounds. Coordinates are page
// big points, top-left/Y down. Empty and transparent geometry remains inspectable.
func NewFillEllipse(bounds Rect, ink color.NRGBA, role PaintRole) (Op, error) {
	op, err := NewFillRect(bounds, ink, role)
	if err != nil {
		return Op{}, err
	}
	op.kind = OpFillEllipse
	return op, nil
}

// NewStrokeEllipse retains centerline bounds and a positive stroke width.
// Its outer ink bounds expand bounds by half the width on every side. The
// width may not exceed either diameter; zero-area centerlines are invalid.
func NewStrokeEllipse(bounds Rect, width float64, ink color.NRGBA, role PaintRole) (Op, error) {
	op, err := NewFillEllipse(bounds, ink, role)
	if err != nil {
		return Op{}, err
	}
	if !finite(width) || width <= 0 || width > bounds.W || width > bounds.H {
		return Op{}, invalid("ellipse stroke width")
	}
	if _, err := NewFillRect(Rect{bounds.X - width/2, bounds.Y - width/2, bounds.W + width, bounds.H + width}, ink, role); err != nil {
		return Op{}, err
	}
	op.kind, op.stroke = OpStrokeEllipse, width
	return op, nil
}

// Ellipse returns copied centerline bounds and stroke width (zero for a fill).
func (op Op) Ellipse() (bounds Rect, stroke float64, ok bool) {
	if op.kind != OpFillEllipse && op.kind != OpStrokeEllipse {
		return Rect{}, 0, false
	}
	return op.rect, op.stroke, true
}

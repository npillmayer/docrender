package print

import "image/color"

// Rect is a rectangle in page-local big points. X and Y locate the top-left
// corner. W and H extend right and down. Coordinates may lie outside the page.
type Rect struct {
	X, Y, W, H float64
}

// valid also checks the far corner, since adding finite values can overflow.
func (r Rect) valid() bool {
	return finite(r.X) && finite(r.Y) && finite(r.W) && finite(r.H) &&
		r.W >= 0 && r.H >= 0 && finite(r.X+r.W) && finite(r.Y+r.H)
}

// NewFillRect creates a rectangle fill with the given paint and role.
// Coordinates and endpoints must be finite, extents nonnegative and role
// a declared [PaintRole]. Invalid inputs wrap [ErrInvalidInput]. Transparent
// and zero-area fills remain available for inspection and recoloring.
func NewFillRect(rect Rect, ink color.NRGBA, role PaintRole) (Op, error) {
	return newShape(OpFillRect, rect, ink, role)
}

// NewFillEllipse fills the ellipse inscribed in bounds. It accepts the same
// bounds, paint and roles as [NewFillRect], including zero-area fills.
// Invalid bounds or roles wrap [ErrInvalidInput].
func NewFillEllipse(bounds Rect, ink color.NRGBA, role PaintRole) (Op, error) {
	return newShape(OpFillEllipse, bounds, ink, role)
}

// NewStrokeEllipse outlines the ellipse inscribed in bounds. The stroke
// straddles the ellipse, extending width/2 beyond each edge. Both bounds
// and width use big points. Width must be finite, positive and no larger
// than either diameter. Invalid bounds, width, role or overflowing outer
// bounds wrap [ErrInvalidInput].
func NewStrokeEllipse(bounds Rect, width float64, ink color.NRGBA, role PaintRole) (Op, error) {
	op, err := newShape(OpStrokeEllipse, bounds, ink, role)
	if err != nil {
		return Op{}, err
	}
	if !finite(width) || width <= 0 || width > bounds.W || width > bounds.H {
		return Op{}, invalid("ellipse stroke width")
	}
	outer := Rect{bounds.X - width/2, bounds.Y - width/2, bounds.W + width, bounds.H + width}
	if !outer.valid() {
		return Op{}, invalid("ellipse stroke extent")
	}
	op.stroke = width
	return op, nil
}

func newShape(kind OpKind, bounds Rect, ink color.NRGBA, role PaintRole) (Op, error) {
	if !bounds.valid() {
		return Op{}, invalid("rectangle coordinates or extent")
	}
	if role > RoleMarker {
		return Op{}, invalid("paint role %d", role)
	}
	return Op{kind: kind, ink: ink, role: role, rect: bounds}, nil
}

// Rect returns the bounds of an [OpFillRect]. For all other kinds, including
// filled ellipses, it returns a zero rectangle and false.
func (op Op) Rect() (Rect, bool) {
	if op.kind != OpFillRect {
		return Rect{}, false
	}
	return op.rect, true
}

// Ellipse returns the bounds and stroke width supplied to [NewStrokeEllipse],
// or the bounds and a zero width for [NewFillEllipse]. It returns zero values
// and false for every other operation.
func (op Op) Ellipse() (bounds Rect, stroke float64, ok bool) {
	if op.kind != OpFillEllipse && op.kind != OpStrokeEllipse {
		return Rect{}, 0, false
	}
	return op.rect, op.stroke, true
}

package print

import (
	"fmt"
	"image/color"
)

// OpKind identifies a supported immutable drawing operation.
type OpKind uint8

const (
	// OpInvalid is the kind of a zero [Op]. Batches reject it.
	OpInvalid OpKind = iota
	// OpFillRect fills a rectangle with explicit paint.
	OpFillRect
	// OpGlyphRun draws ordered glyphs with one font and color.
	OpGlyphRun
	// OpFillEllipse fills an ellipse inside its bounding rectangle.
	OpFillEllipse
	// OpStrokeEllipse strokes an ellipse along its centerline.
	OpStrokeEllipse
)

// PaintRole describes why paint was emitted, without affecting its geometry or
// drawing behavior. It does not identify a source box or imply CSS analysis.
type PaintRole uint8

const (
	// RoleUnknown leaves the paint's purpose unspecified.
	RoleUnknown PaintRole = iota
	// RolePageBackground identifies a page background fill.
	RolePageBackground
	// RoleFrameBackground identifies a page-template frame background fill.
	RoleFrameBackground
	// RoleBoxBackground identifies a selected box background fill.
	RoleBoxBackground
	// RoleBorder identifies border paint, including individual rectangle bands.
	RoleBorder
	// RoleText identifies glyph paint. [NewGlyphRun] assigns it automatically.
	RoleText
	// RoleMarker identifies a geometric list marker, such as a disc or square.
	RoleMarker
)

// Op is an immutable drawing operation. Use [Op.Kind] to choose between
// [Op.Rect], [Op.Ellipse] and [Op.GlyphRun]. The zero value is safe to
// inspect but cannot be submitted, emitted or recolored.
type Op struct {
	kind   OpKind
	ink    color.NRGBA
	role   PaintRole
	rect   Rect
	run    GlyphRun
	stroke float64
}

// Kind returns the operation kind; a zero Op has kind OpInvalid.
func (op Op) Kind() OpKind { return op.kind }

// Color returns explicit paint by value. A zero Op returns transparent zero.
func (op Op) Color() color.NRGBA { return op.ink }

// Role returns the descriptive paint role, or RoleUnknown for a zero Op.
func (op Op) Role() PaintRole { return op.role }

// WithColor returns a recolored copy sharing immutable geometry and font data.
// It preserves all positions, glyph order and role. Any NRGBA color is permitted;
// the target decides alpha support. An invalid Op returns zero and ErrInvalidInput.
func (op Op) WithColor(ink color.NRGBA) (Op, error) {
	if !op.valid() {
		return Op{}, invalid("cannot recolor invalid operation")
	}
	op.ink = ink
	return op, nil
}

// Constructors validate and freeze the payload. Every path that retains or
// replays operations can check just the kind, even for long glyph runs.
func (op Op) valid() bool {
	switch op.kind {
	case OpFillRect, OpGlyphRun, OpFillEllipse, OpStrokeEllipse:
		return true
	}
	return false
}

// Capture and rewrite distinguish a missing operation from a kind that a
// newer producer might support. Neither may silently omit drawing.
func (op Op) checkKind() error {
	if op.valid() {
		return nil
	}
	if op.kind == OpInvalid {
		return invalid("invalid operation")
	}
	return fmt.Errorf("%w: operation kind %d", ErrUnsupported, op.kind)
}

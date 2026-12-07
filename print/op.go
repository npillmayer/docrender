package print

import (
	"image/color"
	"slices"
)

// Rect is a top-left rectangle in page-local big points, with Y increasing down.
// Drawing constructors require finite coordinates, nonnegative extents and
// finite endpoints. Positions outside the page are permitted.
type Rect struct {
	X, Y, W, H float64
}

// Glyph is an already selected GID and final page-local origin in big points,
// Y down. X/Y include all shaping offsets and placement. No advance or semantic
// source mapping is implied; the glyph ID belongs to its run's exact font.
type Glyph struct {
	ID   uint32
	X, Y float64
}

// OpKind identifies a supported immutable drawing operation.
type OpKind uint8

const (
	// OpInvalid is the kind of a zero Op; it cannot be submitted in a batch.
	OpInvalid OpKind = iota
	// OpFillRect fills a rectangle with explicit paint.
	OpFillRect
	// OpGlyphRun draws ordered glyphs with one font and color.
	OpGlyphRun
	// OpFillEllipse and OpStrokeEllipse retain geometric ellipses, without fonts.
	OpFillEllipse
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
	// RoleText identifies glyph paint; NewGlyphRun assigns it automatically.
	RoleText
	// RoleMarker is generated foreground paint, separate from backgrounds.
	RoleMarker
)

// Op is an immutable drawing value. Construct it with NewFillRect,
// NewFillEllipse, NewStrokeEllipse or NewGlyphRun. Its zero value is invalid but
// safe to inspect. Copies may share private frozen
// storage. No accessor exposes shared mutable storage.
type Op struct {
	kind   OpKind
	ink    color.NRGBA
	role   PaintRole
	rect   Rect
	run    GlyphRun
	stroke float64
}

// NewFillRect constructs a fill with explicit NRGBA paint and descriptive role.
// Rect must have finite coordinates/endpoints and nonnegative extents; role must
// be a declared PaintRole. All declared roles are descriptive, not restrictions
// on rectangle use. All alpha values are representable; target support is separate.
// Zero-area and transparent fills are retained for inspection or recoloring.
// Failure returns a zero Op and wraps ErrInvalidInput.
func NewFillRect(rect Rect, ink color.NRGBA, role PaintRole) (Op, error) {
	if !finite(rect.X) || !finite(rect.Y) || !finite(rect.W) || !finite(rect.H) ||
		rect.W < 0 || rect.H < 0 || !finite(rect.X+rect.W) || !finite(rect.Y+rect.H) {
		return Op{}, invalid("rectangle coordinates or extent")
	}
	if role > RoleMarker {
		return Op{}, invalid("paint role %d", role)
	}
	return Op{kind: OpFillRect, ink: ink, role: role, rect: rect}, nil
}

// NewGlyphRun copies glyphs in their supplied order and assigns RoleText. Font
// must be valid and every origin finite, including for transparent paint. Empty
// runs require a valid font and remain inspectable. All uint32 GIDs and NRGBA
// colors are representable; program-specific bounds and capabilities belong to
// the target. Keep the input slice stable during construction.
// Failure returns a zero Op and wraps ErrInvalidInput with the offending glyph
// index when applicable. No parsing, ordering or font-service calls occur.
func NewGlyphRun(font FontRef, glyphs []Glyph, ink color.NRGBA) (Op, error) {
	if !font.Valid() {
		return Op{}, invalid("glyph run font reference")
	}
	for i, g := range glyphs {
		if !finite(g.X) || !finite(g.Y) {
			return Op{}, invalid("glyph %d origin", i)
		}
	}
	return Op{kind: OpGlyphRun, ink: ink, role: RoleText,
		run: GlyphRun{font: font, glyphs: slices.Clone(glyphs)}}, nil
}

// Kind returns the operation kind; a zero Op has kind OpInvalid.
func (op Op) Kind() OpKind { return op.kind }

// Color returns explicit paint by value. A zero Op returns transparent zero.
func (op Op) Color() color.NRGBA { return op.ink }

// Role returns the descriptive paint role, or RoleUnknown for a zero Op.
func (op Op) Role() PaintRole { return op.role }

// Rect returns the rectangle by value for a fill, or zero and false otherwise.
func (op Op) Rect() (Rect, bool) {
	if op.kind != OpFillRect {
		return Rect{}, false
	}
	return op.rect, true
}

// GlyphRun returns an immutable view of a glyph operation's payload, or zero and
// false otherwise. The view may be retained independently of the Op wrapper.
func (op Op) GlyphRun() (GlyphRun, bool) {
	if op.kind != OpGlyphRun {
		return GlyphRun{}, false
	}
	return op.run, true
}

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

// Only constructors can publish nonzero kinds. Their payloads have already been
// validated and are immutable, so reuse need not rescan every glyph.
func (op Op) valid() bool {
	return op.kind == OpFillRect || op.kind == OpGlyphRun || op.kind == OpFillEllipse || op.kind == OpStrokeEllipse
}

// GlyphRun is an immutable glyph payload obtained from Op.GlyphRun. Its font and
// ordered records may be shared by copies. A zero run inspects as empty with an
// invalid font; it is not itself a constructed glyph operation.
type GlyphRun struct {
	font   FontRef
	glyphs []Glyph
}

// Font returns the retained font reference, or an invalid reference for a zero run.
func (r GlyphRun) Font() FontRef { return r.font }

// GlyphCount returns the number of records, including zero for an empty run.
func (r GlyphRun) GlyphCount() int { return len(r.glyphs) }

// Glyph returns record i by value. Invalid indexes return zero and false.
// Records remain in the producer's drawing order; do not sort them by X or GID.
func (r GlyphRun) Glyph(i int) (Glyph, bool) {
	if i < 0 || i >= len(r.glyphs) {
		return Glyph{}, false
	}
	return r.glyphs[i], true
}

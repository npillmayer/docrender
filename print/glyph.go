package print

import (
	"image/color"
	"slices"
)

// Glyph is an already selected GID and final page-local origin in big points,
// Y down. X/Y include all shaping offsets and placement. No advance or semantic
// source mapping is implied; the glyph ID belongs to its run's exact font.
type Glyph struct {
	ID   uint32
	X, Y float64
}

// NewGlyphRun copies glyphs in their supplied order and assigns [RoleText]. The font
// must be valid and every origin finite, including for transparent paint. Empty
// runs require a valid font and remain inspectable. All uint32 GIDs and NRGBA
// colors are representable; program-specific bounds and capabilities belong to
// the target. Keep the input slice stable during construction.
// Failure returns a zero Op and wraps [ErrInvalidInput] with the offending glyph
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

// GlyphRun returns an immutable view of a glyph operation's payload, or zero and
// false otherwise. The view may be retained independently of the Op wrapper.
func (op Op) GlyphRun() (GlyphRun, bool) {
	if op.kind != OpGlyphRun {
		return GlyphRun{}, false
	}
	return op.run, true
}

// GlyphRun is an immutable glyph payload obtained from [Op.GlyphRun]. Its font and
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

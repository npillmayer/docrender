package pdf

import (
	"fmt"

	"github.com/npillmayer/typography/render"
)

// PaintFragmentGlyphs paints a half-open range of the result's glyph table
// in order. Pass render.IndexRange{End: result.GlyphCount()} for all glyphs.
// The translation (x, y) locates the fragment origin in page-local big
// points. Glyph positions already include their baselines and offsets.
//
// For a fragment with child boxes, submit the ranges on either side of
// each atomic anchor and paint the child between calls. A page walker can
// supply these ranges and translations directly.
//
// Fully transparent glyphs are skipped. Partial alpha wraps [ErrUnsupported].
// Only visible glyphs need fonts. Each uses its captured scale and sized
// instance. Keep the result and fonts stable for the duration of the call.
//
// A valid empty range draws nothing. The page, nonnil result, translation
// and range must still be valid. A failed call leaves both the page and the
// document's font bindings unchanged.
func (p *Page) PaintFragmentGlyphs(result *render.FragmentResult, glyphRange render.IndexRange, x, y float64) error {
	if p == nil || p.owner == nil || result == nil || !finite(x) || !finite(y) {
		return fmt.Errorf("%w: fragment result, page or origin", ErrInvalidInput)
	}
	if glyphRange.Start < 0 || glyphRange.End < glyphRange.Start || glyphRange.End > result.GlyphCount() {
		return fmt.Errorf("%w: fragment glyph range [%d,%d)", ErrInvalidInput, glyphRange.Start, glyphRange.End)
	}
	bindings := p.owner.stageFonts()
	fonts := make(map[int]Font)
	glyphs := make([]Glyph, 0, glyphRange.End-glyphRange.Start)
	for i := glyphRange.Start; i < glyphRange.End; i++ {
		g, _ := result.Glyph(i)
		if g.Color.A == 0 {
			continue
		}
		if g.Color.A != 255 {
			return fmt.Errorf("%w: fragment glyph %d requires opaque RGB or transparent paint", ErrUnsupported, i)
		}
		gx, gy := x+g.X, y+g.Y
		if !p.validGlyphOrigin(gx, gy) {
			return fmt.Errorf("%w: fragment glyph %d translated origin", ErrInvalidInput, i)
		}
		font, exists := fonts[g.Font]
		if !exists {
			retained, ok := result.Font(g.Font)
			if !ok {
				return fmt.Errorf("%w: fragment glyph %d font index %d", ErrInvalidInput, i, g.Font)
			}
			var err error
			font, err = bindings.bind(retained.Instance, retained.UnitsToBP)
			if err != nil {
				return fmt.Errorf("pdf: fragment glyph %d font %d: %w", i, g.Font, err)
			}
			fonts[g.Font] = font
		}
		glyphs = append(glyphs, Glyph{Font: font, ID: g.GlyphID, X: gx, Y: gy, Color: g.Color})
	}
	if err := p.PaintGlyphs(glyphs); err != nil {
		return fmt.Errorf("pdf: fragment glyph range [%d,%d): %w", glyphRange.Start, glyphRange.End, err)
	}
	p.owner.fonts = bindings.programs
	return nil
}

package pdf

import (
	"errors"
	"fmt"
	"image/color"

	"github.com/npillmayer/docrender/print"
)

var _ print.Target = (*Page)(nil)

// Submit paints a [print.Batch] in order. It validates every operation and
// prepares all required fonts before changing the page or document. A failed
// submission leaves earlier drawing intact. An empty batch succeeds on a
// valid page. The caller can reuse the batch after Submit returns.
//
// Fills, strokes and glyph runs accept opaque or fully transparent colors.
// Partial alpha is rejected even on zero-area fills and empty runs. Transparent
// operations, empty runs and zero-area fills draw nothing. Their geometry is
// checked, but only visible glyphs require font parsing and glyph ID checks.
// Their em size must be at least 0.000001 big points and the captured scale
// must match the font program.
//
// Errors wrap [print.ErrInvalidInput] or [print.ErrUnsupported] and preserve
// the underlying cause. They include the zero-based operation index and,
// when applicable, the glyph index within its run. [Document.WriteTo] handles
// destination I/O separately.
func (p *Page) Submit(batch print.Batch) error {
	if p == nil || p.owner == nil {
		return batchFailure(fmt.Errorf("%w: page", ErrInvalidInput))
	}
	bindings := p.owner.stageFonts()
	fonts := make(map[print.FontRef]Font)
	prepared := make([]batchPaint, 0, batch.Len())
	for i := range batch.Len() {
		op, _ := batch.Op(i)
		paint, err := p.preparePaint(op, &bindings, fonts)
		if err != nil {
			return fmt.Errorf("pdf: batch operation %d: %w", i, batchFailure(err))
		}
		if paint.kind != print.OpInvalid {
			prepared = append(prepared, paint)
		}
	}

	// Encoding glyphs updates Folio's usage sets. Nothing before this point
	// may encode a glyph or publish a binding, even for an existing font.
	p.owner.fonts = bindings.programs
	for _, paint := range prepared {
		switch paint.kind {
		case print.OpFillRect:
			r := paint.rect
			p.fillRect(r.X, r.Y, r.W, r.H, paint.ink)
		case print.OpFillEllipse, print.OpStrokeEllipse:
			p.paintEllipse(paint.rect, paint.stroke, paint.ink)
		case print.OpGlyphRun:
			p.paintGlyphs(paint.glyphs)
		}
	}
	return nil
}

// batchPaint lives only until Submit returns. Its zero value means that a
// validated operation contributes no ink.
type batchPaint struct {
	kind   print.OpKind
	rect   print.Rect
	ink    color.NRGBA
	glyphs []Glyph
	stroke float64
}

func (p *Page) preparePaint(op print.Op, bindings *fontBindings, fonts map[print.FontRef]Font) (batchPaint, error) {
	switch op.Kind() {
	case print.OpFillRect:
		r, _ := op.Rect()
		return p.prepareShape(op, r, 0)
	case print.OpFillEllipse, print.OpStrokeEllipse:
		r, stroke, _ := op.Ellipse()
		return p.prepareShape(op, r, stroke)
	case print.OpGlyphRun:
		run, _ := op.GlyphRun()
		return p.prepareRun(run, op.Color(), bindings, fonts)
	default:
		return batchPaint{}, fmt.Errorf("%w: operation kind %d", ErrUnsupported, op.Kind())
	}
}

func (p *Page) prepareShape(op print.Op, r print.Rect, stroke float64) (batchPaint, error) {
	// Check the outer ink bounds in PDF coordinates. Keep the original
	// centerline for drawing so the renderer applies the stroke only once.
	if err := p.validateRect(r.X-stroke/2, r.Y-stroke/2, r.W+stroke, r.H+stroke); err != nil {
		return batchPaint{}, err
	}
	ink := op.Color()
	if ink.A != 0 && ink.A != 255 {
		return batchPaint{}, fmt.Errorf("%w: shape paint requires opaque RGB or transparent paint", ErrUnsupported)
	}
	if ink.A == 0 || r.W == 0 || r.H == 0 {
		return batchPaint{}, nil
	}
	return batchPaint{kind: op.Kind(), rect: r, stroke: stroke, ink: ink}, nil
}

func (p *Page) prepareRun(run print.GlyphRun, ink color.NRGBA, bindings *fontBindings, fonts map[print.FontRef]Font) (batchPaint, error) {
	if ink.A != 0 && ink.A != 255 {
		return batchPaint{}, fmt.Errorf("%w: glyph paint requires opaque RGB or transparent paint", ErrUnsupported)
	}
	if ink.A == 0 || run.GlyphCount() == 0 {
		// Visible runs get this check in validateGlyphs. Transparent runs
		// still need valid positions but can skip font parsing entirely.
		for i := range run.GlyphCount() {
			g, _ := run.Glyph(i)
			if !p.validGlyphOrigin(g.X, g.Y) {
				return batchPaint{}, fmt.Errorf("%w: glyph %d origin", ErrInvalidInput, i)
			}
		}
		return batchPaint{}, nil
	}
	font, err := bindings.bindRef(run.Font(), fonts)
	if err != nil {
		return batchPaint{}, err
	}
	glyphs := make([]Glyph, run.GlyphCount())
	for i := range glyphs {
		g, _ := run.Glyph(i)
		glyphs[i] = Glyph{Font: font, ID: g.ID, X: g.X, Y: g.Y, Color: ink}
	}
	if err := p.validateGlyphs(glyphs); err != nil {
		return batchPaint{}, err
	}
	return batchPaint{kind: print.OpGlyphRun, glyphs: glyphs}, nil
}

// bindRef caches sized references within one submission. bindResource shares
// the underlying program by digest across references, sizes and submissions.
func (b *fontBindings) bindRef(ref print.FontRef, fonts map[print.FontRef]Font) (Font, error) {
	if font, ok := fonts[ref]; ok {
		return font, nil
	}
	if !ref.Valid() {
		return Font{}, fmt.Errorf("%w: font reference", ErrInvalidInput)
	}
	if ref.EmSizeBP() < 1e-6 {
		return Font{}, fmt.Errorf("%w: font size below PDF serialization precision", ErrUnsupported)
	}
	resource := ref.Resource()
	font, err := b.bindResource(resource, resource.SHA256(), ref.EmSizeBP(), ref.UnitsToBP())
	if err != nil {
		return Font{}, fmt.Errorf("glyph font: %w", err)
	}
	fonts[ref] = font
	return font, nil
}

// batchFailure preserves the PDF error while adding the target's classification.
func batchFailure(err error) error {
	if errors.Is(err, ErrUnsupported) {
		return fmt.Errorf("%w: %w", print.ErrUnsupported, err)
	}
	return fmt.Errorf("%w: %w", print.ErrInvalidInput, err)
}

package pdf

import (
	"errors"
	"fmt"
	"image/color"

	"github.com/npillmayer/docrender/print"
)

var _ print.Target = (*Page)(nil)

// Submit implements print.Target for this page. It validates the complete batch
// and stages every required font before changing page streams, document bindings,
// resource names or used-glyph sets. Failure leaves those states and previously
// accepted output unchanged. A zero/empty batch is a no-op on a valid page.
//
// Rectangle/ellipse fills, ellipse strokes and glyph runs paint in supplied
// order; roles are descriptive.
// Coordinates are final page-local big points, top-left, Y down. Every glyph
// receives an absolute PDF text matrix with no reshaping, sorting, nominal-width
// advance, baseline offset or second scale conversion.
//
// Opaque and transparent NRGBA paint are supported. Partial alpha is rejected,
// including on empty runs or zero-area geometry. Transparent fills/runs,
// zero-area fills and empty runs produce no output. Their geometry is checked,
// but no-ink runs do not parse/register fonts or check program-specific GID bounds.
// Visible glyphs require static, single-face monochrome TrueType resources with
// matching captured em size/UnitsToBP and in-range GIDs. Visible font sizes must
// be at least 0.000001 bp, the content stream's serialization precision.
//
// Errors identify the offending zero-based operation (and glyph, if applicable),
// wrap print.ErrInvalidInput or print.ErrUnsupported, and retain backend causes
// for errors.Is/errors.As. Unknown operation kinds are rejected. Nothing is
// retried. After preflight, emission uses only non-failing in-memory Folio calls;
// destination I/O and its partial-write policy belong to Document.WriteTo.
//
// Use the page and its document serially. The batch is borrowed only during the
// call. Success retains private PDF font bytes/state, not the batch, neutral font
// references or upstream services. Surface creation and finalization remain the
// caller's responsibility. Semantic text and display-list storage are not added.
func (p *Page) Submit(batch print.Batch) error {
	if p == nil || p.owner == nil {
		return batchFailure(fmt.Errorf("%w: page", ErrInvalidInput))
	}
	bindings := p.owner.stageFonts()
	fonts := make(map[print.FontRef]Font)
	prepared := make([]batchPaint, 0, batch.Len())
	for i := 0; i < batch.Len(); i++ {
		op, _ := batch.Op(i)
		paint, err := p.preparePaint(op, &bindings, fonts)
		if err != nil {
			return fmt.Errorf("pdf: batch operation %d: %w", i, batchFailure(err))
		}
		prepared = append(prepared, paint)
	}
	// All validation and resource preparation have completed. Nothing below can
	// return a validation or I/O error; EncodeGIDs first runs during this phase.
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

// batchPaint is call-local preflight scratch, never retained page storage. A zero
// kind is a validated no-op. Only preparePaint may create these private records.
type batchPaint struct {
	kind   print.OpKind
	rect   print.Rect
	ink    color.NRGBA
	glyphs []Glyph
	stroke float64
}

// preparePaint inspects immutable input and stages bindings without encoding any
// GIDs. The font map caches identical FontRef wrappers within this submission;
// program sharing across references, sizes and calls uses the bytes' SHA256.
func (p *Page) preparePaint(op print.Op, bindings *fontBindings, fonts map[print.FontRef]Font) (batchPaint, error) {
	ink := op.Color()
	switch op.Kind() {
	case print.OpFillEllipse, print.OpStrokeEllipse:
		r, stroke, _ := op.Ellipse()
		if err := p.validateRect(r.X-stroke/2, r.Y-stroke/2, r.W+stroke, r.H+stroke); err != nil {
			return batchPaint{}, err
		}
		if ink.A != 0 && ink.A != 255 {
			return batchPaint{}, fmt.Errorf("%w: ellipse paint requires opaque RGB or transparent paint", ErrUnsupported)
		}
		if ink.A == 0 || r.W == 0 || r.H == 0 {
			return batchPaint{}, nil
		}
		return batchPaint{kind: op.Kind(), rect: r, stroke: stroke, ink: ink}, nil
	case print.OpFillRect:
		r, _ := op.Rect()
		if err := p.validateRect(r.X, r.Y, r.W, r.H); err != nil {
			return batchPaint{}, err
		}
		if ink.A != 0 && ink.A != 255 {
			return batchPaint{}, fmt.Errorf("%w: rectangle paint requires opaque RGB or transparent paint", ErrUnsupported)
		}
		if ink.A == 0 || r.W == 0 || r.H == 0 {
			return batchPaint{}, nil
		}
		return batchPaint{kind: print.OpFillRect, rect: r, ink: ink}, nil
	case print.OpGlyphRun:
		run, _ := op.GlyphRun()
		if ink.A != 0 && ink.A != 255 {
			return batchPaint{}, fmt.Errorf("%w: glyph paint requires opaque RGB or transparent paint", ErrUnsupported)
		}
		// Even no-ink data keeps its geometry contract. Program-specific checks
		// are needed only if the font contributes actual ink.
		for i := 0; i < run.GlyphCount(); i++ {
			g, _ := run.Glyph(i)
			if !finite(g.X) || !finite(g.Y) || !finite(p.height-g.Y) {
				return batchPaint{}, fmt.Errorf("%w: glyph %d origin", ErrInvalidInput, i)
			}
		}
		if ink.A == 0 || run.GlyphCount() == 0 {
			return batchPaint{}, nil
		}
		ref := run.Font()
		font, ok := fonts[ref]
		if !ok {
			if !ref.Valid() {
				return batchPaint{}, fmt.Errorf("%w: font reference", ErrInvalidInput)
			}
			if ref.EmSizeBP() < 1e-6 {
				return batchPaint{}, fmt.Errorf("%w: font size below PDF serialization precision", ErrUnsupported)
			}
			resource := ref.Resource()
			var err error
			font, err = bindings.bindResource(resource, resource.SHA256(), ref.EmSizeBP(), ref.UnitsToBP())
			if err != nil {
				return batchPaint{}, fmt.Errorf("glyph font: %w", err)
			}
			fonts[ref] = font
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
	default:
		return batchPaint{}, fmt.Errorf("%w: operation kind %d", ErrUnsupported, op.Kind())
	}
}

// batchFailure adds the neutral error classification while preserving the
// existing PDF sentinel or resource/parser cause. Parsing is part of validation.
func batchFailure(err error) error {
	if errors.Is(err, ErrUnsupported) {
		return fmt.Errorf("%w: %w", print.ErrUnsupported, err)
	}
	return fmt.Errorf("%w: %w", print.ErrInvalidInput, err)
}

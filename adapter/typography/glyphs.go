// Package typography converts retained typography glyph ranges into neutral
// print batches. Import it as typrint to distinguish it from the typography
// module and pagelayout's typography paint bridge.
//
// Use this adapter for a neutral Target or the print extension workflow: capture
// a page, inspect or rewrite its operations, then replay to an output target.
// Normal PDF clients can instead call pdf.Page.PaintFragmentGlyphs directly;
// selected-page clients pair it with adapter/pagelayout.PDFDecorations. Neither
// direct path requires captured print pages or transformation callbacks.
//
// Pass [FragmentGlyphs] as the glyph callback to
// github.com/npillmayer/pagelayout/paint/typography.WalkPage, or call it directly
// with an existing render.FragmentResult. Each call submits exactly one complete
// batch, preserving selected glyph order, colors and final placement. Conversion
// performs no shaping, ordering, metric queries, size binding or outline extraction.
//
// The callback adds its translation in big points once. Baselines, frame origins
// and atomic placement are already accounted for by its caller. It consumes only
// the supplied range; atomic interiors and decoration remain the caller's work.
//
// Font resource identity is checked while capturing each selected font binding.
// Keep borrowed faces and result wrappers stable during the call. A submitted
// batch retains copied glyph records and immutable resource snapshots, not the
// result or font services. The callback itself retains only its target. No PDF,
// pagelayout or concrete font backend is selected by this package.
package typography

import (
	"fmt"
	"image/color"
	"math"
	"reflect"

	"github.com/npillmayer/docrender/print"
	fontmeta "github.com/npillmayer/typography/font"
	"github.com/npillmayer/typography/render"
)

// FragmentGlyphs binds target to a glyph callback matching pagelayout's typography
// paint bridge. Binding has no effects. A nil target, including a typed nil, is
// rejected when the callback is invoked, before conversion or submission.
//
// Each call validates a nonnil result, a half-open result-local glyph range and
// finite xBP/yBP, then constructs the entire batch before calling Submit once.
// Translations and glyph origins use big points, top-left, Y down. They are added
// once, with no extra baseline, scale or atomic offset. Runs split at changes in
// the result-local font index or color; nonadjacent matching glyphs are never
// regrouped. Each callback remains a separate submission.
//
// Transparent and partial-alpha glyphs are retained, with their font resources,
// for inspection or recoloring. Their target support is not decided here. Every
// selected font must expose a valid font.ResourceFace association. Only fonts
// used by the selected range are inspected; captured UnitsToBP is used without
// calling a scale service. No font format or glyph-program bounds are imposed.
//
// A valid empty range submits an empty batch without consulting font services.
// A nonnil zero result is usable for that empty case. Invalid inputs or capture
// failures wrap print.ErrInvalidInput with range/glyph/font context and never
// call the target. Target errors preserve their causes and are not retried.
// The target owns submission validation and any output-failure policy; earlier
// submissions are not rolled back. Use the callback and its target serially.
func FragmentGlyphs(target print.Target) func(*render.FragmentResult, render.IndexRange, float64, float64) error {
	return func(result *render.FragmentResult, span render.IndexRange, xBP, yBP float64) error {
		if nilTarget(target) {
			return fmt.Errorf("%w: typography glyph target required", print.ErrInvalidInput)
		}
		batch, err := fragmentBatch(result, span, xBP, yBP)
		if err != nil {
			return fmt.Errorf("typography glyph range [%d,%d): %w", span.Start, span.End, err)
		}
		if err := target.Submit(batch); err != nil {
			return fmt.Errorf("typography submit glyph range [%d,%d): %w", span.Start, span.End, err)
		}
		return nil
	}
}

// fragmentBatch keeps all construction private until the complete selected range
// succeeds. The font map is call-local and keyed by result indexes, never opaque
// face values. This also prevents caches from retaining upstream font services.
func fragmentBatch(result *render.FragmentResult, span render.IndexRange, x, y float64) (print.Batch, error) {
	if result == nil || !finite(x) || !finite(y) {
		return print.Batch{}, fmt.Errorf("%w: fragment result or translation", print.ErrInvalidInput)
	}
	snapshot := *result
	if span.Start < 0 || span.End < span.Start || span.End > snapshot.GlyphCount() {
		return print.Batch{}, fmt.Errorf("%w: glyph range outside result", print.ErrInvalidInput)
	}
	fonts := make(map[int]print.FontRef)
	var ops []print.Op
	var glyphs []print.Glyph
	var fontIndex int
	var ink color.NRGBA
	flush := func() error {
		if len(glyphs) == 0 {
			return nil
		}
		op, err := print.NewGlyphRun(fonts[fontIndex], glyphs, ink)
		if err != nil {
			return err
		}
		ops = append(ops, op)
		// NewGlyphRun copies the records; reuse only this private scratch buffer.
		glyphs = glyphs[:0]
		return nil
	}
	for i := span.Start; i < span.End; i++ {
		g, _ := snapshot.Glyph(i)
		gx, gy := x+g.X, y+g.Y
		if !finite(gx) || !finite(gy) {
			return print.Batch{}, fmt.Errorf("%w: glyph %d translated origin", print.ErrInvalidInput, i)
		}
		if len(glyphs) > 0 && (g.Font != fontIndex || g.Color != ink) {
			if err := flush(); err != nil {
				return print.Batch{}, err
			}
		}
		if _, found := fonts[g.Font]; !found {
			retained, ok := snapshot.Font(g.Font)
			if !ok {
				return print.Batch{}, fmt.Errorf("%w: glyph %d font index %d", print.ErrInvalidInput, i, g.Font)
			}
			captured, err := captureFont(retained)
			if err != nil {
				return print.Batch{}, fmt.Errorf("glyph %d font %d: %w", i, g.Font, err)
			}
			fonts[g.Font] = captured
		}
		fontIndex, ink = g.Font, g.Color
		glyphs = append(glyphs, print.Glyph{ID: g.GlyphID, X: gx, Y: gy})
	}
	if err := flush(); err != nil {
		return print.Batch{}, err
	}
	return print.NewBatch(ops...)
}

func captureFont(retained render.RetainedFont) (print.FontRef, error) {
	if !retained.Instance.Valid() {
		return print.FontRef{}, fmt.Errorf("%w: invalid retained font instance", print.ErrInvalidInput)
	}
	face := retained.Instance.Face()
	if _, err := fontmeta.Identify(face); err != nil {
		return print.FontRef{}, fmt.Errorf("%w: retained font identity: %w", print.ErrInvalidInput, err)
	}
	// Identify verifies this capability and its exact resource association. Faces
	// must stay stable during the call; NewFontRef detaches the resource wrapper.
	resource := face.(fontmeta.ResourceFace).Resource()
	return print.NewFontRef(resource, retained.Instance.EmSize().Points(), retained.UnitsToBP)
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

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

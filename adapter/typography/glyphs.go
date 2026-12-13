package typography

import (
	"fmt"
	"math"
	"reflect"

	"github.com/npillmayer/docrender/print"
	fontmeta "github.com/npillmayer/typography/font"
	"github.com/npillmayer/typography/render"
)

// FragmentGlyphs returns a callback that submits a half-open glyph range
// from a [render.FragmentResult] as one [print.Batch]. The translation and
// glyph origins use big points, top-left, Y down. The callback adds xBP and
// yBP once. Pass the walker's translation unchanged.
//
// Runs split whenever the result-local font index or color changes. Even
// transparent glyphs retain their fonts for recoloring. Each selected face
// must implement [fontmeta.ResourceFace] with the exact resource used for
// shaping. The callback uses the captured scale. The target decides which
// programs and colors it supports.
//
// Use the callback serially. A valid empty range submits an empty batch.
// A nil target (including a typed nil), nil result, invalid range, nonfinite
// translation or font capture failure wraps [print.ErrInvalidInput] without
// calling the target. Submission errors retain their causes and are never
// retried.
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
	for start := span.Start; start < span.End; {
		first, _ := snapshot.Glyph(start)
		// NewGlyphRun copies the records, so reuse this buffer for the next run.
		glyphs = glyphs[:0]
		for i := start; i < span.End; i++ {
			g, _ := snapshot.Glyph(i)
			if g.Font != first.Font || g.Color != first.Color {
				break
			}
			gx, gy := x+g.X, y+g.Y
			if !finite(gx) || !finite(gy) {
				return print.Batch{}, fmt.Errorf("%w: glyph %d translated origin", print.ErrInvalidInput, i)
			}
			glyphs = append(glyphs, print.Glyph{ID: g.GlyphID, X: gx, Y: gy})
		}
		font, err := fragmentFont(&snapshot, fonts, first.Font)
		if err != nil {
			return print.Batch{}, fmt.Errorf("glyph %d font %d: %w", start, first.Font, err)
		}
		op, err := print.NewGlyphRun(font, glyphs, first.Color)
		if err != nil {
			return print.Batch{}, err
		}
		ops = append(ops, op)
		start += len(glyphs)
	}
	return print.NewBatch(ops...)
}

// Nonadjacent runs can share a font reference without merging their drawing.
func fragmentFont(result *render.FragmentResult, fonts map[int]print.FontRef, index int) (print.FontRef, error) {
	if font, ok := fonts[index]; ok {
		return font, nil
	}
	retained, ok := result.Font(index)
	if !ok {
		return print.FontRef{}, fmt.Errorf("%w: font index outside result", print.ErrInvalidInput)
	}
	font, err := captureFont(retained)
	if err != nil {
		return print.FontRef{}, err
	}
	fonts[index] = font
	return font, nil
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

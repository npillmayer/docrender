package print_test

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/typography/fontresource"
)

func pageBatch(t *testing.T, ops ...print.Op) print.Batch {
	t.Helper()
	batch, err := print.NewBatch(ops...)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

func pageOps(t *testing.T, page print.Page) []print.Op {
	t.Helper()
	var ops []print.Op
	if err := page.Walk(func(op print.Op) error {
		ops = append(ops, op)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return ops
}

func TestCapturePagePreservesDrawingAndOwnership(t *testing.T) {
	data := []byte("unparsed retained resource")
	r := resource(t, data)
	wantID, wantSHA := r.ID(), r.SHA256()
	// Deliberately outside PDF's font/paint profile. Capture must not parse this
	// resource, impose GID bounds or check its scale against a font program.
	f, err := print.NewFontRef(r, .00000001, .123)
	if err != nil {
		t.Fatal(err)
	}
	glyphs := []print.Glyph{{ID: math.MaxUint32, X: 50.25, Y: -2}, {ID: 7, X: 30.5, Y: -2}, {ID: 8, X: 30.5, Y: -2}}
	wantGlyphs := append([]print.Glyph(nil), glyphs...)
	parent, err := print.NewGlyphRun(f, glyphs, color.NRGBA{R: 100, A: 127})
	if err != nil {
		t.Fatal(err)
	}
	child, err := print.NewGlyphRun(f, glyphs[:1], color.NRGBA{B: 19})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := print.NewGlyphRun(f, nil, color.NRGBA{A: 255})
	if err != nil {
		t.Fatal(err)
	}
	atomic, err := print.NewFillRect(print.Rect{X: 900, Y: -20, H: 10}, color.NRGBA{G: 20}, print.RoleBoxBackground)
	if err != nil {
		t.Fatal(err)
	}
	ops := []print.Op{fill(t, print.RolePageBackground), parent, atomic, child, fill(t, print.RoleBorder), empty, parent}
	want := append([]print.Op(nil), ops...)
	batches := []print.Batch{pageBatch(t, ops[:2]...), {}, pageBatch(t, ops[2:5]...), pageBatch(t, ops[5:]...)}
	var expired print.Target
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	page, err := print.CapturePage(ctx, 200.5, 300.75, func(target print.Target) error {
		expired = target
		for i, batch := range batches {
			if err := target.Submit(batch); err != nil {
				return err
			}
			batches[i] = print.Batch{}
		}
		return nil
	})
	if err != nil || !page.Valid() {
		t.Fatal("capture failed", err)
	}
	// All producer-owned inputs/wrappers and the producing context can now go.
	cancel()
	clear(data)
	clear(glyphs)
	clear(ops)
	*r = fontresource.Resource{}
	f = print.FontRef{}
	parent, child, empty = print.Op{}, print.Op{}, print.Op{}
	w, h := page.Size()
	if w != 200.5 || h != 300.75 || !reflect.DeepEqual(pageOps(t, page), want) {
		t.Fatal("capture changed size, geometry, order, paint or no-ink operations")
	}
	if err := expired.Submit(pageBatch(t, fill(t, print.RoleUnknown))); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("expired target accepted drawing", err)
	}
	copyOfPage := page
	page = print.Page{}
	retained := pageOps(t, copyOfPage)
	if !reflect.DeepEqual(retained, want) {
		t.Fatal("page copy followed the source wrapper or late submission")
	}
	// Retained accessor results also survive release of the page wrapper.
	copyOfPage = print.Page{}
	run, _ := retained[1].GlyphRun()
	ref := run.Font()
	res := ref.Resource()
	if res.ID() != wantID || res.SHA256() != wantSHA || string(readResource(t, res)) != "unparsed retained resource" ||
		ref.EmSizeBP() != .00000001 || ref.UnitsToBP() != .123 {
		t.Fatal("captured font followed producer state")
	}
	for i, want := range wantGlyphs {
		if got, ok := run.Glyph(i); !ok || got != want {
			t.Fatalf("glyph %d changed: %+v", i, got)
		}
	}
}

func TestCapturePageArgumentsAndBlankPage(t *testing.T) {
	called := false
	producer := func(print.Target) error { called = true; return nil }
	for _, v := range []float64{0, -1, math.NaN(), math.Inf(-1), math.Inf(1)} {
		for _, size := range [][2]float64{{v, 100}, {100, v}} {
			page, err := print.CapturePage(t.Context(), size[0], size[1], producer)
			if page.Valid() || !errors.Is(err, print.ErrInvalidInput) || called {
				t.Fatalf("invalid dimensions %v invoked producer: %v", size, err)
			}
		}
	}
	page, err := print.CapturePage(nil, 100, 100, producer)
	if page.Valid() || !errors.Is(err, print.ErrInvalidInput) || called {
		t.Fatal("nil context invoked producer", err)
	}
	page, err = print.CapturePage(t.Context(), 100, 100, nil)
	if page.Valid() || !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("nil producer accepted", err)
	}
	for _, size := range [][2]float64{{200.5, 300.75}, {math.SmallestNonzeroFloat64, math.MaxFloat64}} {
		page, err = print.CapturePage(t.Context(), size[0], size[1], func(target print.Target) error {
			return target.Submit(print.Batch{})
		})
		w, h := page.Size()
		if err != nil || !page.Valid() || w != size[0] || h != size[1] || len(pageOps(t, page)) != 0 {
			t.Fatal("valid blank page rejected or confused with zero value", err)
		}
	}
	var zero print.Page
	if w, h := zero.Size(); zero.Valid() || w != 0 || h != 0 {
		t.Fatal("invalid page has dimensions")
	}
	if err := zero.Walk(func(print.Op) error { called = true; return nil }); !errors.Is(err, print.ErrInvalidInput) || called {
		t.Fatal("invalid page invoked visitor", err)
	}
	if err := page.Walk(nil); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("blank page accepted nil visitor", err)
	}
}

func TestCapturePageProducerFailure(t *testing.T) {
	cause := errors.New("producer failed after drawing")
	want := &os.PathError{Op: "produce", Path: "fixture", Err: cause}
	batch := pageBatch(t, fill(t, print.RoleBoxBackground))
	var expired print.Target
	page, err := print.CapturePage(t.Context(), 100, 200, func(target print.Target) error {
		expired = target
		if err := target.Submit(batch); err != nil {
			return err
		}
		return fmt.Errorf("traversal: %w", want)
	})
	var got *os.PathError
	if page.Valid() || !errors.Is(err, cause) || !errors.As(err, &got) || got != want {
		t.Fatal("partial page published or producer cause lost", err)
	}
	if err := expired.Submit(batch); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("failed target remained usable", err)
	}
	if err := page.Walk(func(print.Op) error { t.Fatal("partial page is inspectable"); return nil }); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal(err)
	}
	// Failure neither mutates the source batch nor poisons a fresh capture.
	page, err = print.CapturePage(t.Context(), 100, 200, func(target print.Target) error { return target.Submit(batch) })
	if err != nil || len(pageOps(t, page)) != 1 || batch.Len() != 1 {
		t.Fatal("fresh capture failed", err)
	}
}

func TestCapturePageCancellation(t *testing.T) {
	batch := pageBatch(t, fill(t, print.RoleBorder))
	for _, checkpoint := range []string{"before-producer", "during-submit", "before-publication"} {
		t.Run(checkpoint, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if checkpoint == "before-producer" {
				cancel()
			}
			called := false
			var expired print.Target
			page, err := print.CapturePage(ctx, 100, 200, func(target print.Target) error {
				called, expired = true, target
				if err := target.Submit(batch); err != nil {
					return err
				}
				cancel()
				if checkpoint == "during-submit" {
					// Even an empty submission must observe cancellation. Ignore it
					// deliberately; capture must still fail instead of publishing.
					if err := target.Submit(print.Batch{}); !errors.Is(err, context.Canceled) {
						t.Fatal("submission ignored cancellation", err)
					}
				}
				return nil
			})
			if page.Valid() || !errors.Is(err, context.Canceled) || called != (checkpoint != "before-producer") {
				t.Fatal("cancellation published drawing or invoked producer", err)
			}
			if expired != nil && !errors.Is(expired.Submit(batch), print.ErrInvalidInput) {
				t.Fatal("canceled target remained usable")
			}
		})
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	page, err := print.CapturePage(ctx, 100, 200, func(print.Target) error { t.Fatal("expired deadline invoked producer"); return nil })
	if page.Valid() || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("deadline cause lost", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	producerErr := errors.New("independent producer failure")
	page, err = print.CapturePage(ctx, 100, 200, func(target print.Target) error {
		stop()
		return producerErr
	})
	if page.Valid() || !errors.Is(err, producerErr) || !errors.Is(err, context.Canceled) {
		t.Fatal("producer failure or cancellation hidden", err)
	}
}

func TestPageWalkFailureAndConcurrentInspection(t *testing.T) {
	op, err := print.NewGlyphRun(font(t), []print.Glyph{{ID: 7, X: -3.5, Y: 20.75}}, color.NRGBA{A: 255})
	if err != nil {
		t.Fatal(err)
	}
	batch := pageBatch(t, fill(t, print.RolePageBackground), op, fill(t, print.RoleBorder))
	page, err := print.CapturePage(t.Context(), 200, 300, func(target print.Target) error { return target.Submit(batch) })
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop inspecting")
	calls := 0
	err = page.Walk(func(print.Op) error {
		calls++
		if calls == 2 {
			return stop
		}
		return nil
	})
	if err != stop || calls != 2 || len(pageOps(t, page)) != 3 {
		t.Fatal("Walk did not stop or consumed the page", err)
	}
	if err := page.Walk(nil); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("accepted nil visitor", err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				ops := pageOps(t, page)
				recolored, err := ops[1].WithColor(color.NRGBA{R: 255, A: 255})
				run, _ := recolored.GlyphRun()
				g, _ := run.Glyph(0)
				if err != nil || ops[1].Color() != (color.NRGBA{A: 255}) || g != (print.Glyph{ID: 7, X: -3.5, Y: 20.75}) ||
					string(readResource(t, run.Font().Resource())) != "retained bytes" {
					t.Error("inspection/recoloring mutated the page", err)
				}
				clear(ops)
			}
		})
	}
	wg.Wait()
}

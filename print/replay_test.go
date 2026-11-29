package print_test

import (
	"context"
	"errors"
	"image/color"
	"io"
	"math"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/typography/fontresource"
)

type replayTargetFunc func(print.Batch) error

func (f replayTargetFunc) Submit(batch print.Batch) error { return f(batch) }

type replayRecorder struct{ batches []print.Batch }

func (r *replayRecorder) Submit(batch print.Batch) error {
	r.batches = append(r.batches, batch)
	return nil
}

func replaySource(t *testing.T, batches ...print.Batch) print.Page {
	t.Helper()
	page, err := print.CapturePage(t.Context(), 200.5, 300.75, func(target print.Target) error {
		for _, batch := range batches {
			if err := target.Submit(batch); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func batchOps(batch print.Batch) []print.Op {
	var ops []print.Op
	for i := range batch.Len() {
		op, _ := batch.Op(i)
		ops = append(ops, op)
	}
	return ops
}

func TestReplayOneBatchPreservesOrderAndOwnership(t *testing.T) {
	data := []byte("retained unparsed resource")
	r := resource(t, data)
	wantID, wantSHA := r.ID(), r.SHA256()
	f, err := print.NewFontRef(r, .00000001, .123)
	if err != nil {
		t.Fatal(err)
	}
	glyphs := []print.Glyph{{ID: math.MaxUint32, X: 45.5, Y: -5}, {ID: 7, X: 25.25, Y: -5}, {ID: 8, X: 25.25, Y: -5}}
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
	atomicBox, err := print.NewFillRect(print.Rect{X: 900, Y: -20, H: 10}, color.NRGBA{G: 20}, print.RoleBoxBackground)
	if err != nil {
		t.Fatal(err)
	}
	ops := []print.Op{fill(t, print.RolePageBackground), parent, atomicBox, child, fill(t, print.RoleBorder), empty, parent}
	page := replaySource(t, pageBatch(t, ops[:2]...), print.Batch{}, pageBatch(t, ops[2:5]...), pageBatch(t, ops[5:]...))
	want := pageOps(t, page)
	var destination replayRecorder
	for range 2 {
		if err := print.ReplayPage(t.Context(), page, &destination); err != nil {
			t.Fatal(err)
		}
	}
	if len(destination.batches) != 2 {
		t.Fatal("replay split the page or retried submission", len(destination.batches))
	}
	if !reflect.DeepEqual(pageOps(t, page), want) {
		t.Fatal("replay consumed or changed its source")
	}
	// The retained batches outlive page, input wrappers, source slices and font
	// resource wrappers. No parsing or backend limits apply to this replay.
	page = print.Page{}
	clear(ops)
	clear(glyphs)
	clear(data)
	*r = fontresource.Resource{}
	f = print.FontRef{}
	parent, child, empty = print.Op{}, print.Op{}, print.Op{}
	for _, batch := range destination.batches {
		if !reflect.DeepEqual(batchOps(batch), want) {
			t.Fatal("replay changed ordering, roles, colors, glyph records or no-ink material")
		}
		op, _ := batch.Op(1)
		run, _ := op.GlyphRun()
		res := run.Font().Resource()
		if res.ID() != wantID || res.SHA256() != wantSHA || string(readResource(t, res)) != "retained unparsed resource" ||
			run.Font().EmSizeBP() != .00000001 || run.Font().UnitsToBP() != .123 {
			t.Fatal("target batch depended on a released producer")
		}
	}
}

// Nil named reference types can implement Target, as can a nil pointer. None
// may be invoked, even if its method could otherwise handle a nil receiver.
type nilMapTarget map[string]int
type nilSliceTarget []int
type nilChanTarget chan int

func (nilMapTarget) Submit(print.Batch) error   { panic("nil map target invoked") }
func (nilSliceTarget) Submit(print.Batch) error { panic("nil slice target invoked") }
func (nilChanTarget) Submit(print.Batch) error  { panic("nil channel target invoked") }

func TestReplayArgumentsAndBlankPage(t *testing.T) {
	blank := replaySource(t)
	var destination replayRecorder
	if err := print.ReplayPage(nil, blank, &destination); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("nil context accepted", err)
	}
	if err := print.ReplayPage(t.Context(), print.Page{}, &destination); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("invalid page accepted", err)
	}
	if len(destination.batches) != 0 {
		t.Fatal("invalid arguments reached target")
	}
	for _, target := range []print.Target{nil, (*replayRecorder)(nil), replayTargetFunc(nil), nilMapTarget(nil), nilSliceTarget(nil), nilChanTarget(nil)} {
		if err := print.ReplayPage(t.Context(), blank, target); !errors.Is(err, print.ErrInvalidInput) {
			t.Fatalf("nil target %T accepted: %v", target, err)
		}
	}
	if err := print.ReplayPage(t.Context(), blank, &destination); err != nil || len(destination.batches) != 1 || destination.batches[0].Len() != 0 {
		t.Fatal("blank page did not submit one empty batch", err)
	}
	calls := 0
	if err := print.ReplayPage(t.Context(), blank, replayTargetFunc(func(batch print.Batch) error {
		calls++
		return print.ErrInvalidInput // An unusable destination still rejects blank pages.
	})); !errors.Is(err, print.ErrInvalidInput) || calls != 1 {
		t.Fatal("blank replay skipped target validation or retried", err)
	}
}

// Cancel through a real context at a chosen cooperative checkpoint, avoiding
// sleeps or timing assumptions about a large page's preparation duration.
type replayCancelContext struct {
	context.Context
	cancel context.CancelFunc
	at     int32
	checks atomic.Int32
}

func (c *replayCancelContext) Err() error {
	if c.checks.Add(1) == c.at {
		c.cancel()
	}
	return c.Context.Err()
}

func TestReplayCancellationBeforeSubmission(t *testing.T) {
	page := replaySource(t, pageBatch(t, fill(t, print.RolePageBackground), fill(t, print.RoleBorder)))
	for _, tc := range []struct {
		name string
		at   int32
	}{
		{"before-preparation", 1},
		{"during-preparation", 2},
		{"before-submit", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			checked := &replayCancelContext{Context: ctx, cancel: cancel, at: tc.at}
			var target replayRecorder
			if err := print.ReplayPage(checked, page, &target); !errors.Is(err, context.Canceled) || len(target.batches) != 0 {
				t.Fatal("canceled replay reached target or lost context error", err)
			}
		})
	}
	deadline, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	var target replayRecorder
	if err := print.ReplayPage(deadline, page, &target); !errors.Is(err, context.DeadlineExceeded) || len(target.batches) != 0 {
		t.Fatal("expired deadline reached target", err)
	}
	// Blank pages also have a final check before calling the target.
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	checked := &replayCancelContext{Context: ctx, cancel: stop, at: 2}
	if err := print.ReplayPage(checked, replaySource(t), &target); !errors.Is(err, context.Canceled) || len(target.batches) != 0 {
		t.Fatal("blank replay omitted cancellation check", err)
	}
}

func TestReplaySubmissionResultIsAuthoritative(t *testing.T) {
	page := replaySource(t, pageBatch(t, fill(t, print.RoleBoxBackground)))
	wantPage := pageOps(t, page)
	writeFailure := &os.PathError{Op: "write", Path: "destination", Err: io.ErrShortWrite}
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"unsupported", print.ErrUnsupported},
		{"invalid", print.ErrInvalidInput},
		{"partial-emission", writeFailure},
		{"target-cancellation", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			var emitted []print.Op
			err := print.ReplayPage(ctx, page, replayTargetFunc(func(batch print.Batch) error {
				calls++
				if tc.name == "partial-emission" {
					op, _ := batch.Op(0)
					emitted = append(emitted, op)
				}
				cancel() // Submit has begun; replay must not check context afterward.
				return tc.err
			}))
			if calls != 1 || !errors.Is(err, tc.err) || (tc.err != context.Canceled && errors.Is(err, context.Canceled)) {
				t.Fatal("replay retried or replaced the target result with cancellation", err, calls)
			}
			if tc.name == "partial-emission" {
				var cause *os.PathError
				if !errors.Is(err, io.ErrShortWrite) || !errors.As(err, &cause) || cause != writeFailure || len(emitted) != 1 {
					t.Fatal("emission cause lost or output retried/rolled back", err)
				}
			}
			if !reflect.DeepEqual(pageOps(t, page), wantPage) {
				t.Fatal("target outcome changed source page")
			}
			var fresh replayRecorder
			if err := print.ReplayPage(t.Context(), page, &fresh); err != nil || len(fresh.batches) != 1 {
				t.Fatal("source not reusable with a fresh target", err)
			}
		})
	}
}

func TestConcurrentReplayToIndependentTargets(t *testing.T) {
	run, err := print.NewGlyphRun(font(t), []print.Glyph{{ID: 7, X: -3.5, Y: 20.75}}, color.NRGBA{A: 255})
	if err != nil {
		t.Fatal(err)
	}
	page := replaySource(t, pageBatch(t, fill(t, print.RolePageBackground), run))
	want := pageOps(t, page)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			var target replayRecorder
			if err := print.ReplayPage(t.Context(), page, &target); err != nil || len(target.batches) != 1 {
				t.Error("concurrent replay failed", err)
				return
			}
			ops := batchOps(target.batches[0])
			if !reflect.DeepEqual(ops, want) {
				t.Error("concurrent replay changed drawing")
			}
			recolored, err := ops[1].WithColor(color.NRGBA{R: 255, A: 255})
			glyphs, _ := recolored.GlyphRun()
			if err != nil || string(readResource(t, glyphs.Font().Resource())) != "retained bytes" {
				t.Error("replayed resource lost", err)
			}
			clear(ops)
		})
	}
	wg.Wait()
	if !reflect.DeepEqual(pageOps(t, page), want) {
		t.Fatal("target inspection changed source")
	}
}

package print_test

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/typography/fontresource"
)

func TestRewriteActionsAndReplayOrder(t *testing.T) {
	keep := fill(t, print.RolePageBackground)
	replace := fill(t, print.RoleFrameBackground)
	remove := fill(t, print.RoleBoxBackground)
	insertAround := fill(t, print.RoleBorder)
	before, after := fill(t, print.RoleUnknown), fill(t, print.RoleText)
	ink := color.NRGBA{R: 180, A: 128}
	replacement, err := replace.WithColor(ink)
	if err != nil {
		t.Fatal(err)
	}
	source := replaySource(t, pageBatch(t, keep, replace), pageBatch(t, remove, insertAround))
	original := pageOps(t, source)
	var visited []print.Op
	result, err := print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error {
		visited = append(visited, op)
		switch op.Role() {
		case print.RoleFrameBackground:
			return emit(replacement)
		case print.RoleBoxBackground:
			return nil
		case print.RoleBorder:
			for _, inserted := range []print.Op{before, op, op, after} {
				if err := emit(inserted); err != nil {
					return err
				}
			}
			return nil
		default:
			return emit(op)
		}
	})
	want := []print.Op{keep, replacement, before, insertAround, insertAround, after}
	if err != nil || !result.Valid() {
		t.Fatal("rewrite failed", err)
	}
	if !reflect.DeepEqual(visited, original) || !reflect.DeepEqual(pageOps(t, source), original) ||
		!reflect.DeepEqual(pageOps(t, result), want) {
		t.Fatal("source changed, emissions were revisited, or keep/replace/delete/insert order changed")
	}
	if w, h := result.Size(); w != 200.5 || h != 300.75 {
		t.Fatal("rewrite changed dimensions")
	}
	var target replayRecorder
	if err := print.ReplayPage(t.Context(), result, &target); err != nil || len(target.batches) != 1 ||
		!reflect.DeepEqual(batchOps(target.batches[0]), want) {
		t.Fatal("rewritten page did not replay as one ordered batch", err)
	}
}

func TestRewriteRetainsGlyphOwnershipAndNeutralValues(t *testing.T) {
	data := []byte("exact retained font bytes, deliberately not a font program")
	r := resource(t, data)
	wantID, wantSHA := r.ID(), r.SHA256()
	ref, err := print.NewFontRef(r, .00000001, .123)
	if err != nil {
		t.Fatal(err)
	}
	glyphs := []print.Glyph{{ID: math.MaxUint32, X: 45.5, Y: -5}, {ID: 7, X: 25.25, Y: -5}, {ID: 8, X: 25.25, Y: -5}}
	wantGlyphs := append([]print.Glyph(nil), glyphs...)
	parent, err := print.NewGlyphRun(ref, glyphs, color.NRGBA{B: 32, A: 127})
	if err != nil {
		t.Fatal(err)
	}
	child, err := print.NewGlyphRun(ref, glyphs[:1], color.NRGBA{A: 255})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := print.NewGlyphRun(ref, nil, color.NRGBA{})
	if err != nil {
		t.Fatal(err)
	}
	atomic, err := print.NewFillRect(print.Rect{X: 900, Y: -20, H: 10}, color.NRGBA{}, print.RoleBoxBackground)
	if err != nil {
		t.Fatal(err)
	}
	inputs := []print.Op{parent, atomic, child, empty, parent}
	source := replaySource(t, pageBatch(t, inputs...))
	original := pageOps(t, source)
	ink := color.NRGBA{R: 120, A: 127}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var retained []print.Op
	result, err := print.Rewrite(ctx, source, func(op print.Op, emit print.Emit) error {
		retained = append(retained, op)
		if op.Kind() == print.OpGlyphRun {
			recolored, err := op.WithColor(ink)
			if err != nil {
				return err
			}
			return emit(recolored)
		}
		return emit(op)
	})
	if err != nil || !reflect.DeepEqual(pageOps(t, source), original) {
		t.Fatal("neutral rewrite failed or changed source paint", err)
	}
	// Producer wrappers, the original page and the producing context can go.
	cancel()
	clear(data)
	clear(glyphs)
	clear(inputs)
	*r = fontresource.Resource{}
	ref = print.FontRef{}
	parent, child, empty, atomic = print.Op{}, print.Op{}, print.Op{}, print.Op{}
	source = print.Page{}
	if !reflect.DeepEqual(retained, original) {
		t.Fatal("retained callback values followed producer storage")
	}
	got := pageOps(t, result)
	if len(got) != len(original) {
		t.Fatal("rewrite discarded no-ink material")
	}
	for i, op := range got {
		if op.Kind() != print.OpGlyphRun {
			if !reflect.DeepEqual(op, original[i]) {
				t.Fatal("atomic decoration changed or moved")
			}
			continue
		}
		want, err := original[i].WithColor(ink)
		if err != nil || !reflect.DeepEqual(op, want) {
			t.Fatal("recolor changed glyph placement, ordering, font or atomic interleaving", err)
		}
	}
	// Operations also outlive the result wrapper, with exact resources intact.
	result = print.Page{}
	run, _ := got[0].GlyphRun()
	res := run.Font().Resource()
	if res.ID() != wantID || res.SHA256() != wantSHA || string(readResource(t, res)) !=
		"exact retained font bytes, deliberately not a font program" ||
		run.Font().EmSizeBP() != .00000001 || run.Font().UnitsToBP() != .123 {
		t.Fatal("rewritten font depended on producer services or wrappers")
	}
	for i, want := range wantGlyphs {
		if got, ok := run.Glyph(i); !ok || got != want {
			t.Fatalf("glyph %d changed: %+v", i, got)
		}
	}
}

func TestRewriteInsertedGlyphsCopyMutableInputs(t *testing.T) {
	source := replaySource(t, pageBatch(t, fill(t, print.RoleBorder)))
	glyphs := []print.Glyph{{ID: 7, X: 18, Y: 24}}
	ref := font(t)
	result, err := print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error {
		inserted, err := print.NewGlyphRun(ref, glyphs, color.NRGBA{A: 255})
		if err != nil {
			return err
		}
		if err := emit(inserted); err != nil {
			return err
		}
		clear(glyphs)
		inserted = print.Op{}
		return emit(op)
	})
	if err != nil {
		t.Fatal(err)
	}
	ops := pageOps(t, result)
	run, ok := ops[0].GlyphRun()
	if got, present := run.Glyph(0); !ok || !present || got != (print.Glyph{ID: 7, X: 18, Y: 24}) || len(ops) != 2 {
		t.Fatal("inserted operation retained mutable constructor inputs")
	}
}

func TestRewriteArgumentsAndBlankPages(t *testing.T) {
	blank := replaySource(t)
	for _, tc := range []struct {
		name         string
		ctx          context.Context
		source       print.Page
		nilTransform bool
	}{
		{"nil-context", nil, blank, false},
		{"invalid-source", t.Context(), print.Page{}, false},
		{"nil-transform", t.Context(), blank, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var transform print.Transform = func(print.Op, print.Emit) error { t.Fatal("invalid arguments invoked transform"); return nil }
			if tc.nilTransform {
				transform = nil
			}
			result, err := print.Rewrite(tc.ctx, tc.source, transform)
			if result.Valid() || !errors.Is(err, print.ErrInvalidInput) {
				t.Fatal("invalid arguments accepted", err)
			}
		})
	}
	result, err := print.Rewrite(t.Context(), blank, func(print.Op, print.Emit) error { t.Fatal("blank source invoked transform"); return nil })
	if err != nil || !result.Valid() || len(pageOps(t, result)) != 0 {
		t.Fatal("blank rewrite failed", err)
	}
	source := replaySource(t, pageBatch(t, fill(t, print.RoleBorder), fill(t, print.RoleBoxBackground)))
	calls := 0
	deleted, err := print.Rewrite(t.Context(), source, func(print.Op, print.Emit) error { calls++; return nil })
	if err != nil || !deleted.Valid() || calls != 2 || len(pageOps(t, deleted)) != 0 || len(pageOps(t, source)) != 2 {
		t.Fatal("deleting all operations did not produce an independent blank page", err)
	}
	for _, page := range []print.Page{result, deleted} {
		if w, h := page.Size(); w != 200.5 || h != 300.75 {
			t.Fatal("blank result lost dimensions")
		}
		var target replayRecorder
		if err := print.ReplayPage(t.Context(), page, &target); err != nil || len(target.batches) != 1 || target.batches[0].Len() != 0 {
			t.Fatal("blank result did not replay as one empty batch", err)
		}
	}
}

func TestRewriteEmitterExpiresAfterEachCallback(t *testing.T) {
	source := replaySource(t, pageBatch(t, fill(t, print.RoleBorder), fill(t, print.RoleBoxBackground)))
	want := pageOps(t, source)
	var saved []print.Emit
	result, err := print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error {
		for _, expired := range saved {
			if err := expired(op); !errors.Is(err, print.ErrInvalidInput) {
				t.Fatal("earlier callback emitter remained active", err)
			}
		}
		saved = append(saved, emit)
		return emit(op)
	})
	if err != nil {
		t.Fatal("rejected late call poisoned active callback", err)
	}
	for _, expired := range saved {
		if err := expired(want[0]); !errors.Is(err, print.ErrInvalidInput) {
			t.Fatal("emitter remained usable after publication", err)
		}
	}
	if !reflect.DeepEqual(pageOps(t, result), want) || !reflect.DeepEqual(pageOps(t, source), want) {
		t.Fatal("expired emitter changed a page")
	}
	// A second pass is explicit and cannot modify the first pass's result.
	second, err := print.Rewrite(t.Context(), result, func(op print.Op, emit print.Emit) error {
		if op.Role() == print.RoleBoxBackground {
			return nil
		}
		return emit(op)
	})
	if err != nil || len(pageOps(t, second)) != 1 || !reflect.DeepEqual(pageOps(t, result), want) {
		t.Fatal("chained rewrite changed its source", err)
	}
}

func TestRewriteCallbackFailureDiscardsAllDrawing(t *testing.T) {
	source := replaySource(t, pageBatch(t, fill(t, print.RolePageBackground), fill(t, print.RoleBorder), fill(t, print.RoleBoxBackground)))
	want := pageOps(t, source)
	cause := &os.PathError{Op: "rewrite", Path: "fixture", Err: errors.New("callback failed")}
	calls := 0
	var expired print.Emit
	result, err := print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error {
		calls++
		expired = emit
		if err := emit(op); err != nil {
			return err
		}
		if calls == 2 {
			return fmt.Errorf("print policy: %w", cause)
		}
		return nil
	})
	var got *os.PathError
	if result.Valid() || calls != 2 || !errors.Is(err, cause.Err) || !errors.As(err, &got) || got != cause ||
		!strings.Contains(err.Error(), "source operation 1") {
		t.Fatal("partial result published, traversal continued, or callback cause lost", err)
	}
	if err := result.Walk(func(print.Op) error { t.Fatal("partial result is inspectable"); return nil }); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := expired(want[0]); !errors.Is(err, print.ErrInvalidInput) {
		t.Fatal("failed callback kept emitter alive", err)
	}
	if !reflect.DeepEqual(pageOps(t, source), want) {
		t.Fatal("callback failure changed source")
	}
	result, err = print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error { return emit(op) })
	if err != nil || !reflect.DeepEqual(pageOps(t, result), want) {
		t.Fatal("failed pass poisoned fresh rewrite", err)
	}
}

func TestRewriteEmissionFailureIsStickyAndPreservesCauses(t *testing.T) {
	source := replaySource(t, pageBatch(t, fill(t, print.RoleBorder), fill(t, print.RoleBoxBackground), fill(t, print.RolePageBackground)))
	want := pageOps(t, source)
	for _, mode := range []string{"ignored", "wrapped", "independent-and-canceled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			independent := &os.PathError{Op: "policy", Path: "fixture", Err: errors.New("independent error")}
			var rejected error
			var expired print.Emit
			calls := 0
			result, err := print.Rewrite(ctx, source, func(op print.Op, emit print.Emit) error {
				calls++
				expired = emit
				if err := emit(op); err != nil {
					return err
				}
				if calls != 2 {
					return nil
				}
				rejected = emit(print.Op{})
				if !errors.Is(rejected, print.ErrInvalidInput) || !strings.Contains(rejected.Error(), "source operation 1 emission 1") {
					t.Fatal("emission lost validation cause or indexes", rejected)
				}
				if again := emit(op); again != rejected {
					t.Fatal("emission failure not remembered", again)
				}
				switch mode {
				case "wrapped":
					return fmt.Errorf("policy: %w", rejected)
				case "independent-and-canceled":
					cancel()
					return independent
				default:
					return nil
				}
			})
			if result.Valid() || calls != 2 || !errors.Is(err, rejected) || strings.Count(err.Error(), "source operation 1 emission 1") != 1 {
				t.Fatal("failed pass published, continued, lost or duplicated its emission failure", err)
			}
			if mode == "independent-and-canceled" {
				var got *os.PathError
				if !errors.Is(err, context.Canceled) || !errors.As(err, &got) || got != independent {
					t.Fatal("independent cancellation/callback cause lost", err)
				}
			}
			if !errors.Is(expired(want[0]), print.ErrInvalidInput) || !reflect.DeepEqual(pageOps(t, source), want) {
				t.Fatal("failure left emitter active or changed source")
			}
		})
	}
}

func TestRewriteCancellation(t *testing.T) {
	for _, checkpoint := range []string{"before-traversal", "during-emission", "between-callbacks", "before-publication"} {
		t.Run(checkpoint, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ops := []print.Op{fill(t, print.RoleBorder)}
			if checkpoint == "between-callbacks" {
				ops = append(ops, fill(t, print.RoleBoxBackground))
			}
			source := replaySource(t, pageBatch(t, ops...))
			if checkpoint == "before-traversal" {
				cancel()
			}
			calls := 0
			var expired print.Emit
			result, err := print.Rewrite(ctx, source, func(op print.Op, emit print.Emit) error {
				calls++
				expired = emit
				if err := emit(op); err != nil {
					return err
				}
				cancel()
				if checkpoint == "during-emission" {
					rejected := emit(op)
					if !errors.Is(rejected, context.Canceled) || !strings.Contains(rejected.Error(), "source operation 0 emission 1") {
						t.Fatal("emission ignored cancellation or lost indexes", rejected)
					}
					if emit(op) != rejected {
						t.Fatal("cancellation was not sticky")
					}
				}
				return nil
			})
			wantCalls := 1
			if checkpoint == "before-traversal" {
				wantCalls = 0
			}
			if result.Valid() || !errors.Is(err, context.Canceled) || calls != wantCalls || !reflect.DeepEqual(pageOps(t, source), ops) {
				t.Fatal("cancellation published drawing, continued traversal or changed source", err)
			}
			if expired != nil && !errors.Is(expired(ops[0]), print.ErrInvalidInput) {
				t.Fatal("canceled callback kept emitter alive")
			}
		})
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	result, err := print.Rewrite(ctx, replaySource(t), func(print.Op, print.Emit) error { t.Fatal("expired deadline invoked transform"); return nil })
	if result.Valid() || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("canceled blank page published or deadline cause lost", err)
	}
}

func TestRewritePanicExpiresEmitter(t *testing.T) {
	source := replaySource(t, pageBatch(t, fill(t, print.RoleBorder)))
	want := pageOps(t, source)
	var expired print.Emit
	var result print.Page
	const panicValue = "policy panic"
	func() {
		defer func() {
			if got := recover(); got != panicValue {
				t.Fatal("rewrite swallowed or changed panic", got)
			}
		}()
		result, _ = print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error {
			expired = emit
			if err := emit(op); err != nil {
				t.Fatal(err)
			}
			panic(panicValue)
		})
	}()
	if result.Valid() || !errors.Is(expired(want[0]), print.ErrInvalidInput) || !reflect.DeepEqual(pageOps(t, source), want) {
		t.Fatal("panic published drawing, left emitter active or changed source")
	}
}

func TestRewriteConcurrentIndependentPasses(t *testing.T) {
	source := replaySource(t, pageBatch(t, fill(t, print.RoleBorder), fill(t, print.RoleBoxBackground)))
	want := pageOps(t, source)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 16 {
				result, err := print.Rewrite(t.Context(), source, func(op print.Op, emit print.Emit) error {
					return emit(op)
				})
				if err != nil {
					t.Error(err)
					return
				}
				if !reflect.DeepEqual(pageOps(t, source), want) || !reflect.DeepEqual(pageOps(t, result), want) {
					t.Error("concurrent pass changed immutable drawing")
					return
				}
			}
		})
	}
	wg.Wait()
}

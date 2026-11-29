package print

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"
)

// Public constructors cannot produce a malformed batch. Exercise the target's
// rejection boundary inside the package, including a future unknown OpKind.
func TestCaptureRejectsWholeBatchAndRemembersFailure(t *testing.T) {
	good, err := NewFillRect(Rect{W: 1, H: 1}, color.NRGBA{A: 255}, RoleBorder)
	if err != nil {
		t.Fatal(err)
	}
	prefix, err := NewBatch(good)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		op   Op
		want error
	}{
		{"zero", Op{}, ErrInvalidInput},
		{"unknown", Op{kind: OpKind(255)}, ErrUnsupported},
	} {
		for _, returnMode := range []string{"ignored", "wrapped", "independent"} {
			t.Run(tc.name+"/"+returnMode, func(t *testing.T) {
				var expired *pageCapture
				independent := errors.New("independent traversal error")
				page, err := CapturePage(t.Context(), 100, 200, func(target Target) error {
					expired = target.(*pageCapture)
					if err := target.Submit(prefix); err != nil {
						t.Fatal(err)
					}
					bad := Batch{ops: []Op{good, tc.op, good}}
					rejected := target.Submit(bad)
					if !errors.Is(rejected, tc.want) || !strings.Contains(rejected.Error(), "operation 1") || len(expired.ops) != 1 {
						t.Fatal("bad batch retained a prefix or lost context", rejected)
					}
					if again := target.Submit(prefix); again != rejected || len(expired.ops) != 1 {
						t.Fatal("failed capture accepted more material or forgot its error", again)
					}
					switch returnMode {
					case "wrapped":
						return fmt.Errorf("traversal: %w", rejected)
					case "independent":
						return independent
					default:
						return nil
					}
				})
				if page.Valid() || !errors.Is(err, tc.want) || !strings.Contains(err.Error(), "operation 1") {
					t.Fatal("failed capture published or lost rejection", err)
				}
				if returnMode == "independent" && !errors.Is(err, independent) {
					t.Fatal("independent producer failure hidden", err)
				}
				if returnMode == "wrapped" && strings.Count(err.Error(), "operation 1") != 1 {
					t.Fatal("wrapped failure reported twice", err)
				}
				if !expired.closed || expired.ops != nil || expired.ctx != nil || expired.err != nil {
					t.Fatal("expired target retained failed construction state")
				}
				if err := expired.Submit(prefix); !errors.Is(err, ErrInvalidInput) {
					t.Fatal("expired target remained usable", err)
				}
			})
		}
	}
}

func TestCaptureTargetDetachesOnSuccessAndPanic(t *testing.T) {
	op, err := NewFillRect(Rect{W: 1, H: 1}, color.NRGBA{A: 255}, RolePageBackground)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := NewBatch(op)
	if err != nil {
		t.Fatal(err)
	}
	for _, panicProducer := range []bool{false, true} {
		var expired *pageCapture
		var page Page
		const panicValue = "producer panic"
		func() {
			defer func() {
				if got := recover(); panicProducer && got != panicValue || !panicProducer && got != nil {
					t.Fatalf("unexpected recovered panic: %v", got)
				}
			}()
			page, err = CapturePage(t.Context(), 100, 200, func(target Target) error {
				expired = target.(*pageCapture)
				if err := target.Submit(batch); err != nil {
					t.Fatal(err)
				}
				if panicProducer {
					panic(panicValue)
				}
				return nil
			})
		}()
		if err != nil || page.Valid() == panicProducer {
			t.Fatal("unexpected capture outcome", err)
		}
		if !expired.closed || expired.ops != nil || expired.ctx != nil || expired.err != nil {
			t.Fatal("expired target kept construction state alive")
		}
		if err := expired.Submit(batch); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("target not revoked", err)
		}
		if !panicProducer {
			calls := 0
			if err := page.Walk(func(got Op) error {
				calls++
				if got.Kind() != OpFillRect || got.Role() != RolePageBackground {
					t.Fatal("cleanup erased published data")
				}
				return nil
			}); err != nil || calls != 1 {
				t.Fatal("cleanup changed published page", err)
			}
		}
	}
}

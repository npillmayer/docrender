package print

import (
	"errors"
	"image/color"
	"strings"
	"testing"
)

// Unknown kinds cannot be constructed publicly. Verify the rejection boundary
// rather than allowing a future operation to disappear silently during rewrite.
func TestRewriteRejectsUnknownEmission(t *testing.T) {
	op, err := NewFillRect(Rect{W: 1, H: 1}, color.NRGBA{A: 255}, RoleBorder)
	if err != nil {
		t.Fatal(err)
	}
	source := Page{data: &pageData{widthBP: 100, heightBP: 200, ops: []Op{op, op}}}
	calls := 0
	result, err := Rewrite(t.Context(), source, func(op Op, emit Emit) error {
		calls++
		if err := emit(op); err != nil {
			t.Fatal(err)
		}
		rejected := emit(Op{kind: OpKind(255)})
		if !errors.Is(rejected, ErrUnsupported) || !strings.Contains(rejected.Error(), "source operation 0 emission 1") {
			t.Fatal("unknown emission lost rejection cause or indexes", rejected)
		}
		if emit(op) != rejected {
			t.Fatal("unknown emission did not stop further acceptance")
		}
		return nil // Ignoring rejection must still prevent publication.
	})
	if result.Valid() || calls != 1 || !errors.Is(err, ErrUnsupported) || len(source.data.ops) != 2 {
		t.Fatal("unknown emission published a partial result or changed source", err)
	}
}

// Public tests verify revoked emitters cannot affect pages. Inspect detachment
// here as well: a retained method value must not keep private accumulation alive.
func TestRewriteEmitterReleasesConstructionState(t *testing.T) {
	op, err := NewFillRect(Rect{W: 1, H: 1}, color.NRGBA{A: 255}, RoleBorder)
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range []string{"success", "failure", "panic"} {
		t.Run(outcome, func(t *testing.T) {
			var ops []Op
			emitter := &rewriteEmitter{ctx: t.Context(), ops: &ops}
			var retained Emit
			func() {
				defer func() {
					got := recover()
					if outcome == "panic" && got != "panic" || outcome != "panic" && got != nil {
						t.Fatal("unexpected panic", got)
					}
				}()
				err := emitter.apply(op, func(op Op, emit Emit) error {
					retained = emit
					if err := emit(op); err != nil {
						t.Fatal(err)
					}
					switch outcome {
					case "failure":
						return emit(Op{})
					case "panic":
						panic("panic")
					}
					return nil
				})
				if outcome == "failure" && !errors.Is(err, ErrInvalidInput) || outcome == "success" && err != nil {
					t.Fatal("unexpected callback result", err)
				}
			}()
			if !emitter.closed || emitter.ctx != nil || emitter.ops != nil || emitter.err != nil {
				t.Fatal("expired emitter retained construction state")
			}
			if !errors.Is(retained(op), ErrInvalidInput) || len(ops) != 1 || ops[0].Role() != RoleBorder {
				t.Fatal("cleanup accepted new drawing or cleared retained immutable data")
			}
		})
	}
}

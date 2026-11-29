package print

import (
	"errors"
	"image/color"
	"strings"
	"testing"
)

type replayProbe func(Batch) error

func (f replayProbe) Submit(batch Batch) error { return f(batch) }

// Malformed pages cannot be produced through the public constructors. Inject a
// bad late operation to verify preparation never submits a valid prefix.
func TestReplayPreparationFailureDoesNotSubmit(t *testing.T) {
	good, err := NewFillRect(Rect{W: 10, H: 20}, color.NRGBA{A: 255}, RoleBorder)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Op{{}, {kind: OpKind(255)}} {
		page := Page{data: &pageData{widthBP: 100, heightBP: 200, ops: []Op{good, bad}}}
		calls := 0
		err := ReplayPage(t.Context(), page, replayProbe(func(Batch) error { calls++; return nil }))
		if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "operation 1") || calls != 0 {
			t.Fatal("preparation published a prefix or lost the operation index", err)
		}
		if len(page.data.ops) != 2 || page.data.ops[1].Kind() != bad.Kind() {
			t.Fatal("preparation mutated the source")
		}
	}
}

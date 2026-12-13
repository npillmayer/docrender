package print_test

import (
	"errors"
	"image/color"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/docrender/print"
)

type ellipseSink struct{ ops []print.Op }

func (s *ellipseSink) Submit(b print.Batch) error {
	for i := 0; i < b.Len(); i++ {
		op, _ := b.Op(i)
		s.ops = append(s.ops, op)
	}
	return nil
}

func TestEllipseCaptureRewriteReplay(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	fill, err := print.NewFillEllipse(print.Rect{X: -2, Y: 5, W: 7, H: 9}, red, print.RoleMarker)
	if err != nil {
		t.Fatal(err)
	}
	stroke, err := print.NewStrokeEllipse(print.Rect{X: 1, Y: 2, W: 5.8, H: 5.8}, 1.2, red, print.RoleMarker)
	if err != nil {
		t.Fatal(err)
	}
	want := []print.Op{fill, stroke}
	page, err := print.CapturePage(t.Context(), 200, 300, func(target print.Target) error {
		return target.Submit(pageBatch(t, want...))
	})
	if err != nil {
		t.Fatal(err)
	}
	blue := color.NRGBA{B: 255, A: 255}
	rewritten, err := print.Rewrite(t.Context(), page, func(op print.Op, emit print.Emit) error {
		recolored, err := op.WithColor(blue)
		if err != nil {
			return err
		}
		return emit(recolored)
	})
	if err != nil {
		t.Fatal(err)
	}
	var sink ellipseSink
	if err := print.ReplayPage(t.Context(), rewritten, &sink); err != nil {
		t.Fatal(err)
	}
	if len(sink.ops) != 2 || !reflect.DeepEqual(pageOps(t, page), want) {
		t.Fatal("mutable capture or missing operations")
	}
	for i, op := range sink.ops {
		r, s, ok := op.Ellipse()
		wr, ws, _ := want[i].Ellipse()
		if !ok || r != wr || s != ws || op.Color() != blue || op.Role() != print.RoleMarker {
			t.Fatal(op)
		}
	}
}

func TestEllipseRejectsInvalidGeometry(t *testing.T) {
	ink := color.NRGBA{A: 255}
	for _, width := range []float64{-1, 0, 6, math.Inf(1), math.NaN()} {
		_, err := print.NewStrokeEllipse(print.Rect{W: 5, H: 5}, width, ink, print.RoleMarker)
		if !errors.Is(err, print.ErrInvalidInput) {
			t.Errorf("width %g: got %v, want invalid input", width, err)
		}
	}
	overflow := print.Rect{X: math.MaxFloat64, W: math.MaxFloat64}
	if _, err := print.NewFillEllipse(overflow, ink, print.RoleMarker); !errors.Is(err, print.ErrInvalidInput) {
		t.Errorf("overflowing fill: %v", err)
	}

	// The centerline fits. Only the expanded outer bounds overflow.
	large := print.Rect{W: math.MaxFloat64, H: math.MaxFloat64}
	if _, err := print.NewStrokeEllipse(large, large.W/2, ink, print.RoleMarker); !errors.Is(err, print.ErrInvalidInput) {
		t.Errorf("overflowing stroke: %v", err)
	}
}

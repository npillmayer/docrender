package print_test

import (
	"context"
	"fmt"
	"image/color"

	"github.com/npillmayer/docrender/print"
)

type replayInspector struct{ calls int }

func (t *replayInspector) Submit(batch print.Batch) error {
	t.calls++
	fmt.Println("batch operations:", batch.Len())
	for i := range batch.Len() {
		op, _ := batch.Op(i)
		rect, _ := op.Rect()
		fmt.Printf("fill %d: %.0f x %.0f bp\n", i, rect.W, rect.H)
	}
	return nil
}

func ExampleReplayPage() {
	ctx := context.Background()
	page, err := print.CapturePage(ctx, 240, 160, func(target print.Target) error {
		for _, rect := range []print.Rect{{W: 240, H: 160}, {X: 24, Y: 24, W: 192, H: 8}} {
			op, err := print.NewFillRect(rect, color.NRGBA{A: 255}, print.RoleUnknown)
			if err != nil {
				return err
			}
			batch, err := print.NewBatch(op)
			if err != nil {
				return err
			}
			if err := target.Submit(batch); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	var target replayInspector
	if err := print.ReplayPage(ctx, page, &target); err != nil {
		panic(err)
	}
	fmt.Println("submissions:", target.calls)
	fmt.Println("page remains valid:", page.Valid())
	// Output:
	// batch operations: 2
	// fill 0: 240 x 160 bp
	// fill 1: 192 x 8 bp
	// submissions: 1
	// page remains valid: true
}

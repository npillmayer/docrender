package print_test

import (
	"context"
	"fmt"
	"image/color"

	"github.com/npillmayer/docrender/print"
)

func ExampleRewrite() {
	ctx := context.Background()
	original, err := print.CapturePage(ctx, 240, 160, func(target print.Target) error {
		var ops []print.Op
		for _, role := range []print.PaintRole{print.RolePageBackground, print.RoleBoxBackground, print.RoleBorder} {
			op, err := print.NewFillRect(print.Rect{X: 24, Y: 24, W: 192, H: 8}, color.NRGBA{A: 255}, role)
			if err != nil {
				return err
			}
			ops = append(ops, op)
		}
		batch, err := print.NewBatch(ops...)
		if err != nil {
			return err
		}
		return target.Submit(batch)
	})
	if err != nil {
		panic(err)
	}
	mark, err := print.NewFillRect(print.Rect{X: 24, Y: 36, W: 12, H: 2}, color.NRGBA{R: 180, A: 255}, print.RoleUnknown)
	if err != nil {
		panic(err)
	}
	revised, err := print.Rewrite(ctx, original, func(op print.Op, emit print.Emit) error {
		switch op.Role() {
		case print.RoleBoxBackground:
			return nil // Delete the box background.
		case print.RoleBorder:
			recolored, err := op.WithColor(color.NRGBA{B: 180, A: 255})
			if err != nil {
				return err
			}
			if err := emit(recolored); err != nil { // Replace the border paint.
				return err
			}
			return emit(mark) // Insert a mark after the border.
		default:
			return emit(op) // Keep the remaining drawing.
		}
	})
	if err != nil {
		panic(err)
	}
	if err := revised.Walk(func(op print.Op) error {
		fmt.Printf("role %d: %+v\n", op.Role(), op.Color())
		return nil
	}); err != nil {
		panic(err)
	}
	fmt.Println("original remains valid:", original.Valid())
	// Output:
	// role 1: {R:0 G:0 B:0 A:255}
	// role 4: {R:0 G:0 B:180 A:255}
	// role 0: {R:180 G:0 B:0 A:255}
	// original remains valid: true
}

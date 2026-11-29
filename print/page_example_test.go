package print_test

import (
	"context"
	"fmt"
	"image/color"

	"github.com/npillmayer/docrender/print"
)

func ExampleCapturePage() {
	page, err := print.CapturePage(context.Background(), 240, 160,
		func(target print.Target) error {
			// A page traversal normally calls the neutral adapters with target.
			// This standalone example submits a single background directly.
			background, err := print.NewFillRect(print.Rect{W: 240, H: 160},
				color.NRGBA{R: 240, G: 240, B: 240, A: 255}, print.RolePageBackground)
			if err != nil {
				return err
			}
			batch, err := print.NewBatch(background)
			if err != nil {
				return err
			}
			return target.Submit(batch)
		})
	if err != nil {
		panic(err)
	}
	w, h := page.Size()
	fmt.Printf("page: %.0f x %.0f bp\n", w, h)
	if err := page.Walk(func(op print.Op) error {
		r, _ := op.Rect()
		fmt.Printf("background: %t, %.0f x %.0f bp\n", op.Role() == print.RolePageBackground, r.W, r.H)
		return nil
	}); err != nil {
		panic(err)
	}
	// Output:
	// page: 240 x 160 bp
	// background: true, 240 x 160 bp
}

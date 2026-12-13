package print_test

import (
	"bytes"
	"fmt"
	"image/color"
	"os"

	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/typography/fontresource"
)

// A filter constructs a new batch, preserving the original operations and order.
func ExampleBatch() {
	background, err := print.NewFillRect(print.Rect{X: 10, Y: 20, W: 100, H: 40},
		color.NRGBA{R: 240, G: 240, B: 240, A: 255}, print.RoleBoxBackground)
	if err != nil {
		panic(err)
	}
	border, err := print.NewFillRect(print.Rect{X: 10, Y: 20, W: 100, H: 1},
		color.NRGBA{A: 255}, print.RoleBorder)
	if err != nil {
		panic(err)
	}
	source, err := print.NewBatch(background, border)
	if err != nil {
		panic(err)
	}
	var kept []print.Op
	for i := 0; i < source.Len(); i++ {
		op, _ := source.Op(i)
		if op.Kind() != print.OpFillRect || op.Role() != print.RoleBoxBackground {
			kept = append(kept, op)
		}
	}
	filtered, err := print.NewBatch(kept...)
	if err != nil {
		panic(err)
	}
	remaining, _ := filtered.Op(0)
	fmt.Println("original operations:", source.Len())
	fmt.Println("filtered operations:", filtered.Len())
	fmt.Println("border retained:", remaining.Role() == print.RoleBorder)
	// Output:
	// original operations: 2
	// filtered operations: 1
	// border retained: true
}

// Recoloring preserves the font and exact positioned glyph records. The explicit
// fixture has 2048 font units per em; a typography adapter would supply its
// already captured conversion instead of establishing one here.
func ExampleOp_WithColor() {
	const path = "../../opentype/testdata/fonts/GentiumPlus-R.ttf"
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	resource, err := fontresource.Read(bytes.NewReader(data), fontresource.Origin{Location: path})
	if err != nil {
		panic(err)
	}
	font, err := print.NewFontRef(resource, 12, 12.0/2048)
	if err != nil {
		panic(err)
	}
	// Assume GID 4 and this final origin were supplied by layout.
	original, err := print.NewGlyphRun(font, []print.Glyph{{ID: 4, X: 12, Y: 24}}, color.NRGBA{A: 255})
	if err != nil {
		panic(err)
	}
	red, err := original.WithColor(color.NRGBA{R: 255, A: 255})
	if err != nil {
		panic(err)
	}
	run, _ := red.GlyphRun()
	glyph, _ := run.Glyph(0)
	fmt.Println("original remains black:", original.Color() == (color.NRGBA{A: 255}))
	fmt.Println("replacement is red:", red.Color() == (color.NRGBA{R: 255, A: 255}))
	fmt.Printf("glyph %d at (%.0f, %.0f) bp, em %.0f bp\n", glyph.ID, glyph.X, glyph.Y, run.Font().EmSizeBP())
	// Output:
	// original remains black: true
	// replacement is red: true
	// glyph 4 at (12, 24) bp, em 12 bp
}

// A one-point stroke extends half a point on each side of the centerline.
func ExampleNewStrokeEllipse() {
	ink := color.NRGBA{B: 120, A: 255}
	op, err := print.NewStrokeEllipse(print.Rect{X: 10, Y: 20, W: 6, H: 6}, 1, ink, print.RoleMarker)
	if err != nil {
		panic(err)
	}
	bounds, width, _ := op.Ellipse()
	fmt.Println("outer diameter:", bounds.W+width)
	fmt.Println("list marker:", op.Role() == print.RoleMarker)
	// Output:
	// outer diameter: 7
	// list marker: true
}

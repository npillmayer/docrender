package pdf_test

import (
	"bytes"
	"fmt"
	"image/color"

	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
)

func ExamplePage_Submit() {
	var doc pdf.Document
	page, err := doc.AddPage(240, 160)
	if err != nil {
		panic(err)
	}
	background, err := print.NewFillRect(print.Rect{X: 24, Y: 24, W: 192, H: 80},
		color.NRGBA{R: 240, G: 240, B: 240, A: 255}, print.RoleBoxBackground)
	if err != nil {
		panic(err)
	}
	border, err := print.NewFillRect(print.Rect{X: 24, Y: 24, W: 192, H: 2},
		color.NRGBA{R: 36, G: 80, B: 121, A: 255}, print.RoleBorder)
	if err != nil {
		panic(err)
	}
	batch, err := print.NewBatch(background, border)
	if err != nil {
		panic(err)
	}
	// Page implements the neutral target interface. The complete batch is
	// validated before either rectangle can affect the PDF stream.
	var target print.Target = page
	if err := target.Submit(batch); err != nil {
		panic(err)
	}
	var data bytes.Buffer
	if _, err := doc.WriteTo(&data); err != nil {
		panic(err)
	}
	fmt.Println("PDF:", bytes.HasPrefix(data.Bytes(), []byte("%PDF-1.7")))
	// Output: PDF: true
}

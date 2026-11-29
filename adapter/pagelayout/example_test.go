package pagelayout_test

import (
	"bytes"
	"fmt"
	"strings"

	pgpdf "github.com/npillmayer/docrender/adapter/pagelayout"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/pagelayout/template"
)

func ExamplePDFDecorations() {
	// Compile a template to obtain resolved page/frame geometry and paint.
	// No content or fonts are needed to demonstrate decoration callbacks.
	catalog, err := template.Load(strings.NewReader(`
<style>
.page { width: 320px; height: 240px; background-color: #eeeeee; }
.frame { position: fixed; left: 20px; top: 20px; width: 280px; height: 200px;
         border: 2px solid #245079; flow-from: main; }
</style>
<body><template id="sheet" data-type="page">
<div class="page"><div class="frame"></div></div>
</template></body>`), template.LoadOptions{})
	if err != nil {
		panic(err)
	}
	sheet, ok := catalog.Lookup("sheet")
	if !ok {
		panic("missing sheet template")
	}
	info := sheet.Page()
	var doc pdf.Document
	page, err := doc.AddPage(.75*float64(info.Width), .75*float64(info.Height))
	if err != nil {
		panic(err)
	}
	decorations := pgpdf.PDFDecorations(page)
	// A selected-page WalkPage normally invokes these callbacks. This template-
	// only example invokes them directly because there is no attached content.
	if err := decorations.Page(info); err != nil {
		panic(err)
	}
	for _, frame := range sheet.Frames() {
		if err := decorations.Frame(frame); err != nil {
			panic(err)
		}
	}
	var data bytes.Buffer
	if _, err := doc.WriteTo(&data); err != nil {
		panic(err)
	}
	fmt.Println("PDF:", bytes.HasPrefix(data.Bytes(), []byte("%PDF-1.7")))
	// Output: PDF: true
}

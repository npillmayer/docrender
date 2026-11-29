package pdf_test

import (
	"bytes"
	"fmt"
	"image/color"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/uax/bidi"
	"golang.org/x/text/language"
)

func ExampleDocument() {
	var doc pdf.Document               // The zero value is ready to use.
	page, err := doc.AddPage(240, 160) // Big points, 1/72 inch.
	if err != nil {
		panic(err)
	}
	if err := page.FillRect(24, 24, 192, 8, color.NRGBA{R: 36, G: 80, B: 121, A: 255}); err != nil {
		panic(err)
	}
	var data bytes.Buffer
	if _, err := doc.WriteTo(&data); err != nil {
		panic(err)
	}
	// The caller can now publish the complete bytes to its chosen destination.
	fmt.Println("PDF:", bytes.HasPrefix(data.Bytes(), []byte("%PDF-1.7")))
	// Output: PDF: true
}

func ExamplePage_PaintFragmentGlyphs() {
	// The application supplies typography output. This example prepares a small
	// paragraph using an explicit sibling fixture; it does not discover fonts.
	face, err := glyphot.LoadFile("../../opentype/testdata/fonts/GentiumPlus-R.ttf")
	if err != nil {
		panic(err)
	}
	prepared, err := paragraph.Prepare(paragraph.Input{
		Text: styled.TextFromString("Office affinity."), Direction: bidi.LeftToRight,
	}, khipu.PrepareOptions{}, khipu.Config{
		Streaming: &khipu.StreamingConfig{
			Resolver: helpers.DefaultStyleResolver{},
			Defaults: contracts.ResolvedRunStyle{
				Font: face, EmSize: 18 * dimen.BP,
				Script: language.MustParseScript("Latn"), Language: language.English,
				Features: []contracts.ShapeFeature{{Tag: [4]byte{'l', 'i', 'g', 'a'}, Enabled: true}},
			},
			NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(16) },
		},
	})
	if err != nil {
		panic(err)
	}
	laidOut, err := prepared.Layout(paragraph.LayoutRequest{
		Params: paragraph.Params{
			Constraints: paragraph.Constraints{Width: 240 * dimen.BP}, Breaker: paragraph.FirstFit,
			Assembly:   paragraph.Options{Policy: paragraph.CSSLineHeight},
			LineLayout: &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.NormalHeight}},
		},
		Horizontal: &paragraph.HorizontalLayout{},
	})
	if err != nil {
		panic(err)
	}
	fragment, err := paragraph.Fragment(laidOut.VList)
	if err != nil {
		panic(err)
	}
	result, err := render.BuildFragmentResult(fragment,
		render.TextPaint{Default: color.NRGBA{A: 255}}, renderot.New())
	if err != nil {
		panic(err)
	}

	var doc pdf.Document
	page, err := doc.AddPage(300, 180)
	if err != nil {
		panic(err)
	}
	// Translate the fragment origin once. Its glyphs already contain baseline
	// and shaping offsets. This paragraph has no atomic child interiors.
	if err := page.PaintFragmentGlyphs(result,
		render.IndexRange{End: result.GlyphCount()}, 24, 24); err != nil {
		panic(err)
	}
	var data bytes.Buffer
	if _, err := doc.WriteTo(&data); err != nil {
		panic(err)
	}
	fmt.Println("glyphs painted:", result.GlyphCount() > 0)
	fmt.Println("PDF:", bytes.HasPrefix(data.Bytes(), []byte("%PDF-1.7")))
	// Output:
	// glyphs painted: true
	// PDF: true
}

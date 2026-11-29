package typography_test

import (
	"fmt"
	"image/color"

	"github.com/npillmayer/cords/styled"
	typrint "github.com/npillmayer/docrender/adapter/typography"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"golang.org/x/text/language"
)

// exampleCapture accepts all structurally valid print operations for inspection.
// It has no drawing backend or additional capability restrictions.
type exampleCapture struct{ batch print.Batch }

func (c *exampleCapture) Submit(batch print.Batch) error {
	c.batch = batch
	return nil
}

func ExampleFragmentGlyphs() {
	// Use an explicit sibling fixture; there is no installed-font discovery.
	face, err := glyphot.LoadFile("../../../opentype/testdata/fonts/GentiumPlus-R.ttf")
	if err != nil {
		panic(err)
	}
	prepared, err := paragraph.Prepare(
		paragraph.Input{Text: styled.TextFromString("Hi")}, khipu.PrepareOptions{},
		khipu.Config{Streaming: &khipu.StreamingConfig{
			Resolver: helpers.DefaultStyleResolver{},
			Defaults: contracts.ResolvedRunStyle{Font: face, EmSize: 12 * dimen.BP,
				Script: language.MustParseScript("Latn"), Language: language.English},
			NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(16) },
		}})
	if err != nil {
		panic(err)
	}
	laidOut, err := prepared.Layout(paragraph.LayoutRequest{
		Params: paragraph.Params{
			Constraints: paragraph.Constraints{Width: 120 * dimen.BP}, Breaker: paragraph.FirstFit,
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

	var target exampleCapture
	glyphs := typrint.FragmentGlyphs(&target)
	if err := glyphs(result, render.IndexRange{End: result.GlyphCount()}, 24, 36); err != nil {
		panic(err)
	}
	op, _ := target.batch.Op(0)
	run, _ := op.GlyphRun()
	first, _ := run.Glyph(0)
	original, _ := result.Glyph(0)
	resource := run.Font().Resource()
	fmt.Println("operations:", target.batch.Len(), "glyphs:", run.GlyphCount())
	fmt.Println("translated:", first.X == original.X+24 && first.Y == original.Y+36)
	fmt.Println("captured font:", resource.ID() == face.Resource().ID() && run.Font().EmSizeBP() == 12)
	// Output:
	// operations: 1 glyphs: 2
	// translated: true
	// captured font: true
}

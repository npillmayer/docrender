package main

import (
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

// proofRow places one prepared paragraph at an explicit first-baseline origin.
// size is an integer em size in big points; x/y are page-local big points, Y down.
type proofRow struct {
	text  string
	size  int
	x, y  float64
	paint color.NRGBA
}

func drawPage(page *pdf.Page, number int, latin, hebrew *glyphot.Face) error {
	blue := color.NRGBA{R: 36, G: 80, B: 121, A: 255}
	if err := page.FillRect(48, 48, 36, 4, blue); err != nil {
		return err
	}
	if number == 1 {
		// The last row uses white lettering on this band.
		if err := page.FillRect(48, 460, 404, 56, blue); err != nil {
			return err
		}
	} else {
		row := proofRow{"שָׁלוֹם עוֹלָם", 32, 48, 232, blue}
		if err := row.paintOn(page, hebrew, bidi.RightToLeft); err != nil {
			return err
		}
	}
	for _, row := range latinRows(number, blue) {
		if err := row.paintOn(page, latin, bidi.LeftToRight); err != nil {
			return err
		}
	}
	return nil
}

func latinRows(number int, blue color.NRGBA) []proofRow {
	ink := color.NRGBA{R: 32, G: 45, B: 61, A: 255}
	muted := color.NRGBA{R: 95, G: 110, B: 124, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	rows := []proofRow{
		{fmt.Sprintf("Fragment result / %02d", number), 26, 48, 92, ink},
		{"Retained typography through the Folio adapter", 12, 48, 117, muted},
		{"Fragment proof: fixed rows, no CSS traversal or pagination.", 10, 48, 625, muted},
	}
	if number == 1 {
		rows = append(rows,
			proofRow{"Office affinity: ffi, fi, fl.", 24, 48, 184, ink},
			proofRow{"AVATAR and To: shaped spacing.", 20, 48, 228, ink},
			proofRow{"One font program, several sizes, two pages.", 12, 48, 263, muted},
			proofRow{"Captured glyph origins and solid color", 12, 48, 336, muted},
			proofRow{"AVATAR", 30, 48, 382, blue},
			proofRow{"Opaque foreground and rectangle paint", 16, 64, 493, white},
		)
	} else {
		rows = append(rows,
			proofRow{"Hebrew marks and right-to-left glyph order", 12, 48, 164, muted},
			proofRow{"One glyph, one absolute origin", 22, 48, 338, ink},
			proofRow{"The caller supplies paint order and settled geometry.", 13, 48, 376, ink},
			proofRow{"Nominal font widths do not place the next glyph.", 13, 48, 404, ink},
			proofRow{"Semantic text remains deferred.", 12, 48, 468, muted},
		)
	}
	return rows
}

// paintOn aligns the fragment's first baseline with the row's position.
// PaintFragmentGlyphs expects an origin, so subtract the baseline here.
func (row proofRow) paintOn(page *pdf.Page, face *glyphot.Face, direction bidi.Direction) error {
	result, err := row.fragment(face, direction)
	if err != nil {
		return err
	}
	span := render.IndexRange{End: result.GlyphCount()}
	return page.PaintFragmentGlyphs(result, span, row.x, row.y-result.Box().Baseline)
}

func (row proofRow) fragment(face *glyphot.Face, direction bidi.Direction) (*render.FragmentResult, error) {
	script, lang := language.MustParseScript("Latn"), language.English
	if direction == bidi.RightToLeft {
		script, lang = language.MustParseScript("Hebr"), language.Hebrew
	}
	input := paragraph.Input{Text: styled.TextFromString(row.text), Direction: direction}
	config := khipu.Config{
		Streaming: &khipu.StreamingConfig{
			Resolver: helpers.DefaultStyleResolver{},
			Defaults: contracts.ResolvedRunStyle{
				Font: face, EmSize: dimen.DU(row.size) * dimen.BP,
				Script: script, Language: lang,
				Features: []contracts.ShapeFeature{{Tag: [4]byte{'l', 'i', 'g', 'a'}, Enabled: true}},
			},
			NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(16) },
		},
	}
	prepared, err := paragraph.Prepare(input, khipu.PrepareOptions{}, config)
	if err != nil {
		return nil, err
	}
	laidOut, err := prepared.Layout(paragraph.LayoutRequest{
		Params: paragraph.Params{
			Constraints: paragraph.Constraints{Width: 404 * dimen.BP},
			Breaker:     paragraph.FirstFit,
			Assembly:    paragraph.Options{Policy: paragraph.CSSLineHeight},
			LineLayout:  &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.NormalHeight}},
		},
		Horizontal: &paragraph.HorizontalLayout{},
	})
	if err != nil {
		return nil, err
	}
	fragment, err := paragraph.Fragment(laidOut.VList)
	if err != nil {
		return nil, err
	}
	return render.BuildFragmentResult(fragment, render.TextPaint{Default: row.paint}, renderot.New())
}

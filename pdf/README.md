# Write a PDF

Start with a zero-valued `pdf.Document`. Add pages with `AddPage`, draw in
paint order and call `WriteTo` once all pages succeed. Use each document
serially. The [font-free example](../README.md#create-a-pdf-directly) writes
a complete file with `Page.FillRect`.

Use big points (1/72 inch), measured right and down from the top left.
For text, supply the exact static, single-face monochrome TrueType font
used for layout. CFF, variable, color and collection fonts are unsupported.

## Paint a retained fragment

Pass a completed `render.FragmentResult` and keep its fonts available through
the call. This example places the fragment origin 48 points from the left
and 60 from the top.

```go
package example

import (
    "io"

    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/typography/render"
)

func WriteFragment(out io.Writer, result *render.FragmentResult) error {
    var doc pdf.Document
    page, err := doc.AddPage(595, 842)
    if err != nil {
        return err
    }
    span := render.IndexRange{End: result.GlyphCount()}
    if err := page.PaintFragmentGlyphs(result, span, 48, 60); err != nil {
        return err
    }
    _, err = doc.WriteTo(out)
    return err
}
```

To place the first baseline at Y = 60, pass `60 - result.Box().Baseline`
as the Y translation. For fragments containing child boxes, use the
[selected-page example](../adapter/pagelayoutpdf/README.md#connect-a-selected-page-directly-to-pdf).
It pairs `pagelayoutpdf.Decorations(page)` with `page.PaintFragmentGlyphs`
so the walker can paint each child between glyph ranges.

## Paint individual positioned glyphs

Bind the sized font instance to the same document as the destination page.
Use a glyph ID from that font and its final baseline coordinates. Set alpha
to 255 for opaque black.

```go
package example

import (
    "image/color"
    "io"

    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/khipu/contracts"
)

func WriteGlyph(out io.Writer, instance contracts.FontInstance,
    gid uint32, x, y float64) error {
    var doc pdf.Document
    font, err := doc.BindFont(instance)
    if err != nil {
        return err
    }
    page, err := doc.AddPage(595, 842)
    if err != nil {
        return err
    }
    glyph := pdf.Glyph{Font: font, ID: gid, X: x, Y: y, Color: color.NRGBA{A: 255}}
    if err := page.PaintGlyphs([]pdf.Glyph{glyph}); err != nil {
        return err
    }
    _, err = doc.WriteTo(out)
    return err
}
```

## Submit neutral batches

Pass a `*pdf.Page` to the [neutral adapters](../adapter/pagelayout/README.md#submit-neutral-decoration-and-glyphs)
or submit a batch directly. The page can add PDF error categories only
when it receives the batch. For PDF errors during decoration conversion,
use the [direct binding](../adapter/pagelayoutpdf/README.md#handle-failures).

This example draws a circular list marker.

```go
package example

import (
    "image/color"

    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/docrender/print"
)

func DrawMarker(page *pdf.Page) error {
    bounds := print.Rect{X: 24, Y: 40, W: 6, H: 6}
    circle, err := print.NewStrokeEllipse(bounds, 1, color.NRGBA{A: 255}, print.RoleMarker)
    if err != nil {
        return err
    }
    batch, err := print.NewBatch(circle)
    if err != nil {
        return err
    }
    return page.Submit(batch)
}
```

Use opaque or fully transparent paint in a batch. Partial alpha rejects
the whole batch. Use `errors.Is` with `pdf.ErrUnsupported` for unsupported
paint or fonts and `pdf.ErrInvalidInput` for bad geometry or glyph IDs.
If `WriteTo` fails, retry with a fresh destination.

Run the [fragment](example_test.go) and [batch](target_example_test.go)
examples from the module root.

```sh
go test ./pdf -run '^Example' -v
```

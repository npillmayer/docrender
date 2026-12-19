# Paint a selected page directly into PDF

Use `adapter/pagelayoutpdf` when the destination is a PDF document and
the caller needs PDF error categories throughout decoration painting.
[TySE](../../../tyse/internal/typeset/render.go) uses this path. To inspect
or rewrite drawing before delivery, use the [neutral callbacks](../pagelayout/README.md)
with [capture and replay](../../print/README.md#capture-a-complete-page).

## Connect a selected page directly to PDF

Call `AppendPage` for each page delivered by shipout. Use the same PDF
page for decorations and glyphs. The walker interleaves glyph ranges
with child boxes, so each callback paints only its assigned range.

```go
package example

import (
    "context"

    pgpdf "github.com/npillmayer/docrender/adapter/pagelayoutpdf"
    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/pagelayout"
    paintty "github.com/npillmayer/pagelayout/paint/typography"
    "github.com/npillmayer/typography/render"
)

func AppendPage(ctx context.Context, doc *pdf.Document,
    selected *pagelayout.Page, orderer render.GlyphOrderer) error {
    info := selected.Info()
    page, err := doc.AddPage(.75*float64(info.Width), .75*float64(info.Height))
    if err != nil {
        return err
    }
    return paintty.WalkPage(ctx, selected, orderer,
        pgpdf.Decorations(page), page.PaintFragmentGlyphs)
}
```

Convert only the sheet dimensions from CSS pixels to big points. The
decoration callbacks convert page-local rectangles and marker geometry.
Glyph translations already use big points. Keep the selected fonts
available through the walk. Direct glyph painting skips transparent glyphs.

Use solid borders with one color across positive-width sides, or make
them all transparent. For supplied images, set `Image` on the returned
[decorations](../../doc/PAINT.md#drawing-callbacks) before calling `WalkPage`.

## Handle failures

Check wrapped errors with `errors.Is`. A decoration can fail at two stages.

| Stage | Example | Causes |
| --- | --- | --- |
| Conversion, before submission | A border exceeds the box extent | `pdf.ErrInvalidInput` and `print.ErrInvalidInput` |
| Conversion, before submission | Two visible borders have different colors, or the marker type is unknown | `pdf.ErrUnsupported` and `print.ErrUnsupported` |
| [PDF batch validation](../../pdf/README.md#submit-neutral-batches) | A background has partial alpha | Both unsupported categories, with the operation index |

A failed conversion submits nothing. Submitting a valid batch to a nil or
uninitialized page returns both invalid-input categories. A rejected batch
leaves earlier drawing intact, so a failed walk can leave a partially painted page.
Call `doc.WriteTo` only after all pages succeed.

## Migrate an existing PDF caller

Change the import and function name together. Keep the glyph callback.

```diff
-pgpdf "github.com/npillmayer/docrender/adapter/pagelayout"
+pgpdf "github.com/npillmayer/docrender/adapter/pagelayoutpdf"

-pgpdf.PDFDecorations(page)
+pgpdf.Decorations(page)
```

Run the [font-free PDF example](example_test.go) from the docrender module root.

```sh
go test ./adapter/pagelayoutpdf -run '^ExampleDecorations$' -v
```

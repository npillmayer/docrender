# Paint a selected page

Use these callbacks with a selected `pagelayout.Page` and the glyph orderer
from your typography pipeline. Keep its fonts available through the walk.

## Connect a selected page directly to PDF

Call `AppendPage` for each delivered page. Convert the page dimensions
from CSS pixels to big points by multiplying by 0.75. Pass the decoration
and glyph callbacks straight to the walker.

```go
package example

import (
    "context"

    pgpdf "github.com/npillmayer/docrender/adapter/pagelayout"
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
        pgpdf.PDFDecorations(page), page.PaintFragmentGlyphs)
}
```

Call `doc.WriteTo` after all pages succeed. A failed walk can leave a
partially painted page. To validate a whole page before drawing, use
[capture and replay](../../print/README.md#capture-a-complete-page).

## Submit neutral decoration and glyphs

Use the same target for both callbacks. Supply a PDF page, your own
`print.Target` or the temporary target from `print.CapturePage`.

```go
package example

import (
    "context"

    pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
    typrint "github.com/npillmayer/docrender/adapter/typography"
    "github.com/npillmayer/docrender/print"
    "github.com/npillmayer/pagelayout"
    paintty "github.com/npillmayer/pagelayout/paint/typography"
    "github.com/npillmayer/typography/render"
)

func SubmitPage(ctx context.Context, page *pagelayout.Page,
    orderer render.GlyphOrderer, target print.Target) error {
    return paintty.WalkPage(ctx, page, orderer,
        pgprint.Decorations(target), typrint.FragmentGlyphs(target))
}
```

Both examples cover pages with backgrounds, borders, text and geometric
list markers, including those in [custom boxes](../../../pagelayout/doc/API.md#fixed-boxes-in-document-flow).
If a box contains supplied images, set the returned decorations' `Image`
callback before calling `WalkPage`. The walker checks for this callback
before drawing the page. Use the supplied rectangle directly in CSS pixels
and convert once for the destination. See [drawing callbacks](../../doc/PAINT.md#drawing-callbacks).

- Use square solid borders. Give all positive-width sides one color or
  make them all transparent. For PDF, use opaque or fully transparent paint.
- Keep the supplied page-local positions. The callbacks convert decoration
  coordinates from CSS pixels. Glyph translations already use big points.
- Use `print.RoleMarker` to [find or recolor list markers](../../print/README.md#inspect-or-rewrite-a-captured-page).
  Discs, circles and squares all carry that role.

Run the [PDF](example_test.go) and [batch](neutral_example_test.go)
template examples without fonts from the module root.

```sh
go test ./adapter/pagelayout -run '^Example' -v
```

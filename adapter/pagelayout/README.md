# Send a selected page to a print target

Use `adapter/pagelayout` to inspect drawing, [capture a page](../../print/README.md#capture-a-complete-page)
or send batches to a device. The adapter has no PDF or Folio dependency.
For PDF error categories on conversion failures, use the
[direct PDF adapter](../pagelayoutpdf/README.md). Its
[migration instructions](../pagelayoutpdf/README.md#migrate-an-existing-pdf-caller)
apply only to callers of the former `PDFDecorations` function.

## Submit neutral decoration and glyphs

Pass the same target to `Decorations` and
[`FragmentGlyphs`](../typography/README.md). It can be a PDF page, your
own `print.Target` or the temporary target from `print.CapturePage`.
Keep the selected fonts available through the walk. The glyph adapter
retains font resources even for transparent glyphs so they can be recolored.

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

The callbacks cover backgrounds, borders, text and geometric list markers,
including those in [custom boxes](../../../pagelayout/doc/API.md#fixed-boxes-in-document-flow).
If a box contains supplied images, set the returned decorations' `Image`
callback before calling `WalkPage`. The walker checks for this callback
before drawing the page. Use the supplied rectangle directly in CSS pixels
and convert once for the destination. See [drawing callbacks](../../doc/PAINT.md#drawing-callbacks).

- Use square solid borders. Give all positive-width sides one color or
  make them all transparent. For PDF, use opaque or fully transparent paint.
- Size the destination in big points (0.75 per CSS pixel). The callbacks
  convert page-local decoration coordinates from CSS pixels. Glyph
  translations already use big points.
- Use `print.RoleMarker` to [find or recolor list markers](../../print/README.md#inspect-or-rewrite-a-captured-page).
  Discs, circles and squares all carry that role.

## Handle conversion and target errors

Each decoration produces one batch. Invalid geometry or a missing target
(including a typed nil) fails on use with `print.ErrInvalidInput`. Mixed
visible border colors or an unknown marker type yield `print.ErrUnsupported`.
Check with `errors.Is`. These failures occur before `Submit`, so even a PDF
page used as the target cannot add a PDF error category.

The target decides which valid batches it accepts. For example, capture
retains partial alpha, while a PDF page rejects it. A target error stops
the walk with its cause intact. The adapter never retries a submission.

Run the [batch inspection example](neutral_example_test.go) without fonts
from the docrender module root.

```sh
go test ./adapter/pagelayout -run '^ExampleDecorations$' -v
```

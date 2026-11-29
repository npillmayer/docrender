# Pagelayout PDF decorations

`PDFDecorations` binds pagelayout's page, frame and box decoration callbacks to an
existing `pdf.Page`. The neutral traversal chooses what to paint and when; this
adapter translates one resolved decoration into PDF rectangle fills.

## Connect a selected page

Import this package as `pgpdf` and `pagelayout/paint/typography` as `paintty`.
This complete helper appends one selected page to a caller-owned PDF document:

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
    selectedPage *pagelayout.Page, orderer render.GlyphOrderer) error {
    info := selectedPage.Info()
    pdfPage, err := doc.AddPage(.75*float64(info.Width), .75*float64(info.Height))
    if err != nil {
        return err
    }
    return paintty.WalkPage(ctx, selectedPage, orderer,
        pgpdf.PDFDecorations(pdfPage), pdfPage.PaintFragmentGlyphs)
}
```

Supply a nonnil context/document, a valid frozen selected page produced using
pagelayout's typography preparation adapter, and the pipeline's explicit glyph
orderer. Keep the selected paragraphs' borrowed font resources usable through
painting. The preparation session may already be closed. The decoration adapter
itself needs no orderer or font service; the typography bridge consumes them.

Use this helper in a `Sequence.Shipout` callback for each selected span, sharing
one PDF document across all delivered pages. After all delivery succeeds, call
`doc.WriteTo` once. If appending a page fails, discard that document or apply your
own recovery policy; the helper does not remove the partially painted page.
Binding alone creates no page, paints nothing and reports no errors. Invalid
targets are reported when a callback is used.

The [executable Go example](example_test.go) shows page/frame callbacks using a
compiled template without content. For the complete load/prepare/paginate/deliver
workflow, use the [tytui PDF demo](../../../tytui/demo/README.md) and its
[file-based notebook](../../../tytui/demo/testdata/notebook/README.md). The demo
connects this adapter to actual selected pages and preserves existing output on
failure. Paragraph painting remains governed by khipu/typography, including
existing style-span, cluster and atomic-anchor decisions.

## Mapping and supported paint

| Callback | Painted area and borders |
| --- | --- |
| `Page` | Background over `(0, 0, Width, Height)`. The current page profile has no effective borders. |
| `Frame` | Background over `BorderBox`, then borders from `Border` and the named border paints. `ContentBox` adds no translation. |
| `Box` | Background over the supplied `pageBorder`, then borders from `Edges.Border` and top/right/bottom/left paint records. |

Each complete decoration draws its background first. Backgrounds cover the
border rectangle, including padding; margins receive no paint. Source-root paint
stays on its selected box. The adapter uses the supplied page-local rectangle
without resolving `Geometry.RelativeTo`, adding another frame origin, or
reinterpreting `First`/`Last`. Effective continuation edges are already resolved.
Complete atomic interiors use the same mapping.

The supported profile includes:

- Opaque or transparent backgrounds.
- Square solid borders with a common opaque color on all positive-width sides,
  or wholly transparent borders. Widths may differ.
- Zero-width sides, including fragment-omitted edges, regardless of retained
  source paint on those sides.

Borders leave a transparent interior's existing paint intact. Partial alpha,
different colors on positive-width sides,
mixed opaque/transparent sides and unsupported nonzero border styles return
`pdf.ErrUnsupported`. This limit is local to the PDF adapter, not the layout loader.

All input geometry is in CSS pixels, top-left, Y down. Positions and extents are
converted to big points by `0.75` exactly once; `pdf.Page.FillRect` performs the
PDF Y-axis conversion. Negative positions are allowed. No clipping is installed.
Glyph callbacks keep their separate, already-converted big-point coordinates.

## Validation and ownership

Every callback validates its entire decoration before its first fill. Coordinates,
sizes and effective border widths must be finite; sizes/widths must be nonnegative.
Opposite border widths must fit within the corresponding rectangle extent.
Positive effective widths with `none` or `hidden` styles are inconsistent inputs.
Invalid geometry returns `pdf.ErrInvalidInput`; degenerate valid rectangles draw
nothing. Invalid paint does not leave a partially drawn background.

Errors preserve backend causes and add page/frame/box context. When called through
the traversal, `paint.Error` adds the selected occurrence context. Earlier
decorations are not rolled back. Page creation, finalization and retry/discard
decisions belong to the caller.

Closures retain only the target PDF page, consume copied records synchronously,
and retain no source or glyph data. Keep the target valid and use its document
serially. The PDF backend does not import pagelayout; the module dependency is
confined to this integration package. Semantic text and display-list design
remain deferred.

Run the executable example from the module directory:

```sh
go test ./adapter/pagelayout -run '^Example' -v
```

The callback example needs no fonts. Use `go test ./adapter/pagelayout` for the
full package checks, which also use explicit sibling font fixtures.

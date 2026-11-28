# Pagelayout PDF decorations

`PDFDecorations` binds pagelayout's page, frame and box decoration callbacks to an
existing `pdf.Page`. The neutral traversal chooses what to paint and when; this
adapter translates one resolved decoration into PDF rectangle fills.

## Connect a selected page

Import this package as `pgpdf` and `pagelayout/paint/typography` as `paintty`:

```go
// doc is the caller's pdf.Document; selectedPage is a frozen pagelayout.Page.
info := selectedPage.Info()
pdfPage, err := doc.AddPage(.75*float64(info.Width), .75*float64(info.Height))
if err != nil { return err }

err = paintty.WalkPage(ctx, selectedPage, orderer,
    pgpdf.PDFDecorations(pdfPage), pdfPage.PaintFragmentGlyphs)
```

Use the pipeline's existing explicit glyph orderer. The decoration adapter needs
no orderer, font service or preparation session itself. A `Shipout` consumer can
perform this binding for each selected page; the caller writes the document after
successful delivery. Binding alone creates no page, paints nothing and reports
no errors. Invalid targets are reported when a callback is used.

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

The initial profile supports:

- Opaque or transparent backgrounds.
- Square solid borders with a common opaque color on all positive-width sides,
  or wholly transparent borders. Widths may differ.
- Zero-width sides, including fragment-omitted edges, regardless of retained
  source paint on those sides.

The borders are four nonoverlapping bands: full-width top and bottom, then left
and right through the remaining middle. This leaves a transparent interior's
existing paint intact. Partial alpha, different colors on positive-width sides,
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

Run `go test ./adapter/pagelayout`. Tests inspect serialized rectangles, colors
and operators, including asymmetric borders, continuation edges, negative
origins, transparent/empty paint and failures before mutation. A two-page test
uses the existing typography bridge after preparation closes, covering an unused
frame, a continued container and decorated atomic interiors.

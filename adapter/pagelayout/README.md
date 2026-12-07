# Pagelayout decorations

This package converts pagelayout's resolved page, frame and box decoration into
drawing output. The traversal chooses what to paint and when; the adapter
completes one decoration at a time, with background before borders.

Choose a binding according to the output you need. Normal PDF clients can start
with the direct helper below; advanced clients can retain or change paint through
the neutral binding. Both use the same pagelayout traversal and paragraph rules.

| Client | Binding | Output |
| --- | --- | --- |
| Normal PDF output | `PDFDecorations(*pdf.Page)` | Resolved decoration painted directly to the PDF page. Pair with `Page.PaintFragmentGlyphs`. |
| Neutral output or extension API | `Decorations(print.Target)` | One immutable batch per callback, with paint roles and resolved geometry. Pair with `adapter/typography.FragmentGlyphs`. |

## Normal PDF output

### Connect a selected page directly to PDF

For normal PDF output, import this package as `pgpdf` and
`pagelayout/paint/typography` as `paintty`. This complete helper appends one
selected page to a caller-owned PDF document, without the print extension API:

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
uses the neutral binding and capture/replay internally with actual selected pages,
but its normal invocation requires no print policy. It preserves existing output
on failure. Paragraph painting remains governed by khipu/typography, including
existing style-span, cluster and atomic-anchor decisions.

## Extension API output

### Submit neutral decoration and glyphs

Use this binding when you want immutable drawing for inspection, rewriting or a
target other than the direct PDF methods. Import this package as `pgprint`.
Supply a target for the selected page and use both conversion adapters with the
existing typography bridge:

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

The [executable neutral example](neutral_example_test.go) demonstrates direct
page/frame calls using a compiled template and an inspecting target. The
[typography adapter](../typography/README.md) captures existing glyph ranges;
the [bridge](../../../pagelayout/paint/typography/README.md) continues to own
paragraph/atomic interleaving. This package introduces no new paragraph rules.

Each decoration batch starts with `RolePageBackground`, `RoleFrameBackground`
or `RoleBoxBackground`, followed by `RoleBorder` bands in top, bottom, left,
right order. Zero-width sides are omitted, including continuation-omitted edges.
Backgrounds and positive-width border bands remain inspectable even when
transparent or zero-area. Partial alpha is retained without imposing PDF limits;
the target decides its support. Filtering by role or recoloring produces new
`print` values without retaining the input boxes.

The square solid-border geometry requires a common NRGBA color on positive-width
sides, or wholly transparent sides whose invisible RGB may differ. Other styles
or mixed side colors return `print.ErrUnsupported` because their geometry needs
a separate design. Geometry validation follows the rules below and returns
`print.ErrInvalidInput`. Effective widths of zero ignore their source style/color.

Each callback validates and constructs its entire batch before calling `Submit`
once. A bad later border never submits a background prefix. Binding has no
effects; nil and typed-nil targets are rejected when used, including for no-ink
decoration. Target errors keep their causes and are not retried. The target owns
complete-batch preflight and its emission-failure policy, as described by
[`print.Target`](../../print/README.md). Earlier submissions are not rolled back.

Callbacks retain only the target. Submitted batches contain copied geometry,
colors and roles; they retain no source, layout or preparation handles. Inputs
can be reused after each call. Use the target serially; page creation and
finalization belong to the application.

[`pdf.Page`](../../pdf/README.md#submit-neutral-batches) implements `print.Target`;
create a page and pass it to both neutral adapters to use this path for PDF.
For the [advanced extension workflow](../../print/README.md), pass the temporary
target from `CapturePage` to both adapters instead. After capture, `Page.Walk`
inspects drawing and `Rewrite` can filter by background role or replace paint
without consulting the original boxes. `ReplayPage` then submits the retained
page to PDF as one complete validation batch. Capture/rewrite success does not
establish PDF font or paint support.

The runnable [tytui/demo](../../../tytui/demo/README.md) uses this workflow for
embedded and file inputs. Rewriting is opt-in through `-suppress-backgrounds`
and `-text-color '#204060'`. The direct binding above needs none of these steps.
This package imports PDF for `PDFDecorations`; neutral conversion itself makes
no PDF calls.

## Geometry mapping for both bindings

| Callback | Painted area and borders |
| --- | --- |
| `Page` | Background over `(0, 0, Width, Height)`. The current page profile has no effective borders. |
| `Frame` | Background over `BorderBox`, then borders from `Border` and the named border paints. `ContentBox` adds no translation. |
| `Box` | Background over the supplied `pageBorder`, then borders from `Edges.Border` and top/right/bottom/left paint records. |
| `Marker` | Retained local ink offset from the supplied page-local metric rectangle; disc/circle/square geometry and color are already resolved. |

Each complete decoration draws its background first. Backgrounds cover the
border rectangle, including padding; margins receive no paint. Source-root paint
stays on its selected box. The adapter uses the supplied page-local rectangle
without resolving `Geometry.RelativeTo`, adding another frame origin, or
reinterpreting `First`/`Last`. Effective continuation edges are already resolved.
Complete atomic interiors use the same mapping.

Both bindings convert CSS pixels to big points by `0.75` exactly once, preserving
top-left, Y-down coordinates. Positions are promoted to `float64` before adding
band offsets; edge fitting and middle height use the snapshots' `float32`
precision. Negative positions are allowed. No clipping is installed. Glyph
callbacks keep their separate, already-converted big-point coordinates.

## Direct PDF paint profile

`PDFDecorations` supports:

- Opaque or transparent backgrounds.
- Square solid borders with a common opaque color on all positive-width sides,
  or wholly transparent borders. Widths may differ.
- Zero-width sides, including fragment-omitted edges, regardless of retained
  source paint on those sides.

Borders leave a transparent interior's existing paint intact. Partial alpha,
different colors on positive-width sides,
mixed opaque/transparent sides and unsupported nonzero border styles return
`pdf.ErrUnsupported`. This limit is local to the PDF adapter, not the layout loader.

`pdf.Page.FillRect` performs the PDF Y-axis conversion. The neutral `Decorations`
binding retains transparent and partial-alpha fills, leaving output capabilities
to its target; it does not change the direct PDF profile.

## Geometry validation and direct PDF ownership

Every callback validates its entire decoration before output. Coordinates,
sizes and effective border widths must be finite; sizes/widths must be nonnegative.
Opposite border widths must fit within the corresponding rectangle extent.
Positive effective widths with `none` or `hidden` styles are inconsistent inputs.
Invalid geometry returns `print.ErrInvalidInput` from `Decorations` or
`pdf.ErrInvalidInput` from `PDFDecorations`. Degenerate valid rectangles draw
nothing in PDF and remain inspectable in neutral batches. Invalid paint does
not leave a partially drawn or submitted background.

Errors preserve backend causes and add page/frame/box context. When called through
the traversal, `paint.Error` adds the selected occurrence context. Earlier
decorations are not rolled back. Page creation, finalization and retry/discard
decisions belong to the caller.

Direct PDF closures retain only the target PDF page, consume copied records
synchronously, and retain no source or glyph data. Keep the target valid and use its document
serially. The PDF backend does not import pagelayout; the module dependency is
confined to this integration package. Semantic text and display-list design
remain deferred.

Run the executable examples from the module directory:

```sh
go test ./adapter/pagelayout -run '^Example' -v
```

The callback examples need no fonts. Use `go test ./adapter/pagelayout` for the
full package checks, which also use explicit sibling font fixtures.

## Outside geometric markers

Both bindings supply `Decorations.Marker`. The neutral adapter emits one
`RoleMarker` operation per selected occurrence: filled ellipse for disc, stroked
ellipse for circle, filled rectangle for square. It converts the retained local
ink plus the supplied page-local origin to big points once. It does not choose
font, size, gap, color or placement. The direct PDF binding uses the same marker
conversion and PDF batch preflight. Marker callbacks need no font resources.

Capture/rewrite/replay retain these operations just like rectangles and glyphs;
background suppression keeps them. Tytui's foreground recolor policy includes
`RoleMarker`. No new page-layout or source traversal occurs at export. PDF's
opaque/transparent paint restriction remains; partial-alpha markers fail batch
preflight. See the [three-page proof fixture](../../../tytui/demo/testdata/outside-list.html).

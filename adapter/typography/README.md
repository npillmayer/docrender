# typography adapter

`adapter/typography` converts selected `render.FragmentResult` glyph ranges into
immutable `print.Batch` submissions. Import it as `typrint`. It uses the glyphs,
positions and colors already settled by khipu/typography, without shaping,
reordering, font parsing or outline extraction.

This is the glyph conversion adapter for the neutral drawing boundary and
advanced print extensions. If you only want to paint a retained fragment to PDF,
start with [`pdf.Page.PaintFragmentGlyphs`](../../pdf/README.md#paint-a-retained-fragment).
For a whole selected page, the
[direct pagelayout binding](../pagelayout/README.md#connect-a-selected-page-directly-to-pdf)
also handles decoration and atomic interiors without captured print pages.

Supply a [`print.Target`](../../print/README.md) to `FragmentGlyphs`. The returned
callback matches pagelayout's typography bridge and can also be called directly.
This package supplies conversion, not a concrete output backend. The runnable
[tytui/demo](../../../tytui/demo/README.md) uses this adapter and neutral decoration
conversion with `print.CapturePage` and `print.ReplayPage` for its embedded and
file-based examples, submitting each complete page as one PDF batch. Optional
background suppression and text recoloring use `Rewrite` between those steps.
[`pdf.Page.Submit`](../../pdf/README.md#submit-neutral-batches) implements
`print.Target` for clients choosing the neutral path.

For an extension, supply the capture target to `FragmentGlyphs`, then inspect or
rewrite the resulting page through [`print`](../../print/README.md). Those steps
retain exact font resources and glyph records independently of the fragment's
borrowed services. `Page.PaintFragmentGlyphs` paints the original result directly;
to output changed neutral operations, use `ReplayPage` or `pdf.Page.Submit`.

## Submit an existing fragment result

This complete helper submits a caller-selected, half-open glyph range:

```go
package example

import (
    typrint "github.com/npillmayer/docrender/adapter/typography"
    "github.com/npillmayer/docrender/print"
    "github.com/npillmayer/typography/render"
)

func SubmitRange(target print.Target, result *render.FragmentResult,
    span render.IndexRange, xBP, yBP float64) error {
    glyphs := typrint.FragmentGlyphs(target)
    return glyphs(result, span, xBP, yBP)
}
```

The [executable example](example_test.go) builds a fragment using an explicit
Gentium fixture, submits it to an inspecting consumer, and checks captured font
identity and placement. See [typography/render](../../../typography/render/README.md)
for result construction and borrowing contracts.

Both local glyph origins and the supplied translation use big points (1/72 inch),
top-left, Y down. The adapter adds the translation once. It does not convert CSS
pixels, add a baseline, apply another font scale or derive an atomic origin.

Each successful conversion calls `Submit` exactly once. Its batch contains
contiguous runs split only when the result-local font index or NRGBA color
changes. Nonadjacent matching runs stay separate, and glyph X positions may
coincide or decrease. Fully transparent and partial-alpha glyphs remain in the
batch, with their fonts, so a consumer can inspect or recolor them. A target
decides which paint and font formats it supports.

## Connect pagelayout's paragraph/atomic bridge

Pass the callback directly to `paint/typography.WalkPage`. The application supplies
the existing orderer, selected page, all decoration callbacks and a target:

```go
package example

import (
    "context"

    typrint "github.com/npillmayer/docrender/adapter/typography"
    "github.com/npillmayer/docrender/print"
    "github.com/npillmayer/pagelayout"
    "github.com/npillmayer/pagelayout/paint"
    paintty "github.com/npillmayer/pagelayout/paint/typography"
    "github.com/npillmayer/typography/render"
)

func SubmitPageGlyphs(ctx context.Context, page *pagelayout.Page,
    orderer render.GlyphOrderer, decorations paint.Decorations,
    target print.Target) error {
    return paintty.WalkPage(ctx, page, orderer, decorations,
        typrint.FragmentGlyphs(target))
}
```

The [bridge](../../../pagelayout/paint/typography/README.md) composes page placement
and splits parent glyph ranges around atomic interiors. This adapter consumes
only the supplied range on each call. It neither enters child boxes nor merges
submissions across them. Existing paragraph style-span, cluster, paint and order
decisions stay authoritative.

Decoration callbacks still receive CSS pixels. Use
[`adapter/pagelayout.Decorations(target)`](../pagelayout/README.md) to convert them
into batches for the same target. The existing `PDFDecorations` binding writes
directly to PDF. A `pdf.Page` can also serve as the target for both neutral adapters.

## Ownership and failures

- Keep the result wrapper and its borrowed font services stable during the call.
  Each used font index must expose `font.ResourceFace` with matching metadata and
  resource identity. Unselected fonts are not inspected.
- Capture copies the resource wrapper and shares its immutable bytes, retaining
  the existing em size and `UnitsToBP`. It does not call metrics or scale services,
  reload files or bind fonts to new sizes. A batch keeps no result, paragraph,
  face or preparation services alive. The callback retains only its target.
- Font capture, run construction and validation finish for the entire range
  before any submission. Invalid input or a late font failure produces no call
  to the target and wraps `print.ErrInvalidInput`, with range and offending glyph/
  font context where applicable.
- A valid empty range submits one empty batch without font queries. A nonnil
  zero result supports this case. Nil results, invalid ranges and nonfinite
  translations are errors. A nil or typed-nil target is rejected on invocation.
- Target errors retain their causes for `errors.Is`/`errors.As` and are never
  retried. The target owns complete-batch preflight and its documented emission
  failure policy. Earlier successful submissions are not rolled back.

Use each callback and target serially. Font-format support, glyph bounds and
consistency with the font program's units-per-em belong to the target. The adapter
does not impose the current PDF backend's font or alpha restrictions.

Semantic text and display-list representation remain outside this boundary.
From the docrender module directory:

```sh
go test ./adapter/typography -count=1
go test ./adapter/typography -run '^Example' -v
```

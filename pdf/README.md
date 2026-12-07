# PDF output

Package `pdf` creates PDF 1.7 documents from settled glyph positions and opaque
rectangle fills. Use it when typography/layout is complete. It performs no text
shaping, line breaking, CSS traversal or atomic-box composition.

For normal PDF output, start with a zero-valued `Document`, call `AddPage`, paint
each page, then call `WriteTo`. The [module example](../README.md#create-a-pdf-directly)
is a complete font-free program. [Go examples](example_test.go) demonstrate
document creation and glyph submission from a real retained typography fragment.
No captured `print.Page`, rewrite callback or custom target is needed.

For selected pagelayout pages, use
[`PDFDecorations` and `Page.PaintFragmentGlyphs`](../adapter/pagelayout/README.md#connect-a-selected-page-directly-to-pdf)
with the existing typography bridge. It supplies box order and atomic interiors;
the application supplies document creation, page delivery and serialization.

If you need to inspect or alter print material first, use the
[print extension guide](../print/README.md). This backend also accepts its output
through [neutral batches](#submit-neutral-batches), described after the direct
PDF methods and their lifetime rules below.

## Paint a retained fragment

This function accepts a completed `render.FragmentResult` from your typography
pipeline. Its fonts must remain usable until submission succeeds. It writes one
page containing the result's glyphs:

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
    if err := page.PaintFragmentGlyphs(result,
        render.IndexRange{End: result.GlyphCount()}, 48, 60); err != nil {
        return err
    }
    _, err = doc.WriteTo(out)
    return err
}
```

The range is half-open and indexes the result's glyph table. The translation
`(48, 60)` is the fragment origin on the page, not its first baseline. Local
glyph origins already include baselines and shaping offsets. Coordinates are
big points (1/72 inch), top-left, Y down. Positions outside the page are valid;
the backend does the PDF Y-axis conversion.

This function paints glyphs only. A result's atomic anchors and child interiors
need the owning page bridge: use [the pagelayout adapter](../adapter/pagelayout/README.md)
for selected pages. It submits glyph ranges around existing atomic anchors and
paints each selected interior once. Do not paint the full result a second time.

## Paint individual positioned glyphs

For a caller that already has selected GIDs and final positions, bind the exact
sized font instance and submit `Glyph` values. This example takes one GID and its
settled baseline origin; it does not map Unicode or calculate an advance:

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
    if err := page.PaintGlyphs([]pdf.Glyph{{
        Font: font, ID: gid, X: x, Y: y, Color: color.NRGBA{A: 255},
    }}); err != nil {
        return err
    }
    _, err = doc.WriteTo(out)
    return err
}
```

Font handles belong to their document and include the physical em size. A handle
from another document is invalid. GID zero deliberately paints `.notdef`; IDs
must fit the bound font. Every glyph has explicit paint and an absolute origin,
so nominal PDF font widths do not position subsequent glyphs.

## Fonts and paint

Direct font faces must implement `typography/font.ResourceFace`; neutral batches
supply `print.FontRef`. Both carry the exact retained binary used for their GIDs.
Supported programs are static, single-face
monochrome TrueType SFNT fonts. CFF, collections, variable/color fonts and font
containers are unsupported. The backend neither reopens a font path nor discovers
or substitutes a font. Equal programs share document-owned resources across
sizes and pages; full font embedding affects output size.

`BindFont` reads the instance's bound scale; fragment and batch submission use
captured `UnitsToBP`. After successful binding/submission, the PDF document needs no
upstream font services for painting with that binding or serialization.

`PaintGlyphs` and `FillRect` require opaque `color.NRGBA` (`A: 255`). The zero
color is transparent, not black. `PaintFragmentGlyphs` skips fully transparent
glyphs and binds only visible selected fonts; partial alpha is unsupported.
`FillRect` uses a top-left origin and nonnegative width/height. Valid zero-area
rectangles draw nothing, but inputs and paint are still validated.

## Lifetime, failures and output

Do not copy a used `Document` or a `Page`; use each document serially. `Font`
handles may be copied. Painting follows submission order. A complete glyph call
is validated before changing page/font state, and fragment results are borrowed
only during the call. Earlier successful calls are not rolled back.

Use `errors.Is(err, pdf.ErrInvalidInput)` for invalid geometry, ranges or font
bindings, and `errors.Is(err, pdf.ErrUnsupported)` for excluded font/paint
features. Resource, parse and writer errors preserve their original causes;
not every error belongs to one of these two categories.

`WriteTo` requires at least one page and a nonnil writer. Repeated writes and
later painting are supported. The caller owns the writer; a write error can
leave partial bytes. Retry with a fresh destination. To avoid publishing a failed
document, serialize to a buffer first and choose the application's file-replacement
policy separately. The [tytui demo](../../tytui/demo/README.md) shows complete
selected-page delivery and temporary-file publication.

There are no semantic-text, extraction/search, `ToUnicode`, `ActualText` or
accessibility guarantees. Paragraph paint remains authoritative upstream;
display-list design is separate from these immediate PDF methods.

## Extension API output

### Submit neutral batches

This is the backend connection for clients using the neutral drawing boundary.
It is also the final output step for the advanced capture/inspect/rewrite path.
PDF-only clients can use the direct methods above; existing neutral clients may
submit batches directly without introducing capture or rewriting.

`*pdf.Page` implements [`print.Target`](../print/README.md). `Submit` consumes
rectangle fills, filled/stroked ellipses and positioned glyph runs in batch order.
Ellipse bounds and stroke width are retained in big points; no font is consulted
for them. Rectangle/glyph emission and font-program sharing use the same path as
the direct methods. It does not infer text,
reorder glyphs or move them by nominal font widths.

This complete helper writes one already-constructed batch:

```go
package example

import (
    "io"

    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/docrender/print"
)

func WriteBatch(out io.Writer, batch print.Batch) error {
    var doc pdf.Document
    page, err := doc.AddPage(595, 842)
    if err != nil {
        return err
    }
    if err := page.Submit(batch); err != nil {
        return err
    }
    _, err = doc.WriteTo(out)
    return err
}
```

For selected pages, pass the PDF page to both
[`adapter/pagelayout.Decorations`](../adapter/pagelayout/README.md) and
[`adapter/typography.FragmentGlyphs`](../adapter/typography/README.md), then use
their callbacks with `paint/typography.WalkPage`. The bridge keeps the existing
paragraph/atomic interleaving; page creation and finalization remain yours.
For retained or editable print material, send both adapters to `print.CapturePage`,
inspect with `Page.Walk` or create a changed page with `Rewrite`, then create a
destination of the captured size and call `ReplayPage`. Replay sends the entire
page as one batch; individual direct adapter submissions validate only their own
batches. Neither path adds rollback for earlier calls or serialization failures.

The [tytui demo](../../tytui/demo/README.md) uses capture/replay internally for both
embedded and file inputs. Its optional `-suppress-backgrounds` and
`-text-color '#204060'` flags demonstrate rewriting before PDF validation.
Default invocation needs no extension policy. The
[batch example](target_example_test.go) demonstrates a direct neutral submission.

`Submit` inspects all operations and stages required fonts before changing page
streams, document bindings, resource names or used-glyph sets. A bad later font,
GID or paint rejects the whole batch without drawing its prefix. Earlier batches
remain unchanged. Unknown operation kinds are rejected, and paint roles do not
affect rendering. A zero/empty batch is a no-op on a valid page.

Use `errors.Is(err, print.ErrInvalidInput)` for malformed geometry, invalid GIDs,
bad font programs or mismatched size/scale; use `print.ErrUnsupported` for excluded
font formats or paint. Errors include the zero-based operation index and, for
individual glyph failures, the index within that run. Backend causes and PDF
sentinels are preserved for `errors.Is`/`errors.As`.

Opaque and transparent paint are accepted; partial alpha is rejected even for
empty runs or zero-area fills. Transparent fills/runs, zero-area fills and empty
runs produce no output. Geometry is still checked, but no-ink runs do not parse
fonts, register resources or check program-specific GID bounds. Visible runs
require the static TrueType profile described below and an em size of at least
`0.000001` bp, the stream's serialization precision. `FontRef.UnitsToBP` must
agree with the exact program's units-per-em and em size; it never rescales origins.

The batch is borrowed only during the call. Successful submission retains private
PDF font bytes and state, without source batches, neutral references or upstream
services. All returned submission errors occur before effects. Emission after
preflight uses in-memory Folio calls with no error return; destination I/O and
partial-write handling belong to `WriteTo`.

Run the executable examples from the module directory:

```sh
go test ./pdf -run '^Example' -v
```

The glyph example uses the sibling Gentium Plus fixture. Go runs it from this
package directory; replace that explicit font path when adapting the example.

# Print extension API

This guide is for advanced clients that want to inspect, retain or change print
material before output. `print` defines immutable font references, rectangle
fills, filled/stroked ellipses, positioned glyph runs, submission batches and
captured pages. Use it after
layout and paragraph painting decisions are complete; it performs no shaping,
font parsing, outline extraction or backend resource registration.

If your goal is normal PDF output, start with the [PDF guide](../pdf/README.md)
and [direct selected-page integration](../adapter/pagelayout/README.md#connect-a-selected-page-directly-to-pdf).
You do not need to construct operations, implement a target or write a transform
to use those APIs.

| Extension task | Workflow |
| --- | --- |
| Retain a complete page or inspect its drawing/fonts | `CapturePage` → `Page.Walk` → `ReplayPage` when ready to output. |
| Suppress backgrounds, recolor runs, replace or insert drawing | `CapturePage` → `Rewrite` → `ReplayPage`. Keep the source page for another policy or output. |
| Consume neutral drawing in another output backend or tool | Supply a `Target` to the neutral adapters, or replay a captured page to it. Implement the complete-batch validation contract below. |

`pdf.Page` already implements `Target` for PDF. A custom target is not required
for inspection or rewriting, either: `CapturePage` supplies the temporary
collector. The usual advanced caller writes only its inspection or transform
callback. The [construction examples](#construct-and-submit-a-decoration) later
in this guide cover clients that also need to create their own drawing.

`Target` is a synchronous delivery interface. `CapturePage` provides a temporary
target that publishes an immutable page after successful painting. The
[typography adapter](../adapter/typography/README.md) and
[decoration adapter](../adapter/pagelayout/README.md) convert existing glyph ranges
and resolved page/frame/box paint into batches for a caller-provided target.
[`pdf.Page.Submit`](../pdf/README.md#submit-neutral-batches) implements the target
with complete-batch preflight and private PDF font bindings. The runnable
[tytui/demo](../../tytui/demo/README.md) connects both adapters to `CapturePage`
and calls `ReplayPage` for each complete page, for both embedded and file inputs.
Its default invocation writes normal PDF without a rewrite policy; optional
`-suppress-backgrounds` and `-text-color '#204060'` demonstrate the extension API.
The shared adapters can also submit directly to `pdf.Page` without a retained
page. Capture and rewriting are optional uses of the neutral boundary.

## Capture a complete page

Pass the capture target to the existing neutral adapters. This complete helper
accepts a selected pagelayout page and the caller's glyph orderer:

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

func Capture(ctx context.Context, selected *pagelayout.Page,
    orderer render.GlyphOrderer) (print.Page, error) {
    info := selected.Info()
    return print.CapturePage(ctx, .75*float64(info.Width), .75*float64(info.Height),
        func(target print.Target) error {
            return paintty.WalkPage(ctx, selected, orderer,
                pgprint.Decorations(target), typrint.FragmentGlyphs(target))
        })
}
```

The caller converts page dimensions to big points once. Capture preserves all
submitted operations and their established order, including atomic interiors,
transparent paint, empty runs and zero-area fills. It adds no clipping, translation
or paragraph painting decisions. The producer is responsible for traversing the
whole selected page and returning adapter/traversal errors; capture cannot detect
omitted work or ignored errors that never reach `Submit`.

`page.Size()` returns dimensions by value. `page.Walk(func(Op) error)` visits the
current drawing vocabulary in order, with no exposed batch grouping or storage
format. Visitors may retain immutable operations; their first error stops the walk
without consuming or changing the page. A valid blank page invokes no visitor;
the invalid zero page and nil visitors return `ErrInvalidInput`.

The [standalone capture example](page_example_test.go) constructs and inspects a
page without layout or fonts. The [two-page regression](../adapter/pagelayout/page_capture_test.go)
uses both neutral adapters over actual selected pages, including continued boxes,
atomic interiors and unused frames.

The capture target is serial and usable only during the callback. Later submissions
return `ErrInvalidInput`. Any submission failure prevents publication, even if the
producer ignores it. Producer errors and cancellation also return an invalid page,
preserving their causes. Cancellation is checked before the producer, during
submissions and before publication; the traversal checks its own work. Panics
propagate while still expiring the target and releasing construction state.

Successful capture retains only immutable drawing data and font resources; it
needs no `Close`, and no producer services need to survive it. Backend capability
checks remain separate: a captured page may contain a font or alpha value that
PDF rejects. Capture neither registers PDF resources nor guarantees whole-page
transactions during later output. `ReplayPage` supplies the single-batch delivery
contract below. The demo supports optional background suppression and text recoloring
between capture and replay through `-suppress-backgrounds` and `-text-color '#204060'`;
semantic text is deferred and display-list representation remains open.

## Rewrite a captured page

`Rewrite(ctx, page, transform)` constructs a new immutable page with the same
dimensions. The callback receives each source operation in `Page.Walk` order and
a temporary `Emit` function. Emit the input once to keep it, emit a replacement,
emit nothing to delete it, or emit extra operations before/after it to insert
drawing. Emitted operations are not recursively transformed. No implicit
placement, clipping, glyph ordering or layout occurs.

This complete helper removes box backgrounds and recolors glyph runs while
preserving the remaining drawing and paragraph/atomic interleaving:

```go
package example

import (
    "context"
    "image/color"

    "github.com/npillmayer/docrender/print"
)

func RecolorText(ctx context.Context, source print.Page, ink color.NRGBA) (print.Page, error) {
    return print.Rewrite(ctx, source, func(op print.Op, emit print.Emit) error {
        if op.Role() == print.RoleBoxBackground {
            return nil
        }
        if op.Kind() == print.OpGlyphRun {
            recolored, err := op.WithColor(ink)
            if err != nil {
                return err
            }
            return emit(recolored)
        }
        return emit(op)
    })
}
```

The [executable rewrite example](rewrite_example_test.go) demonstrates all four
actions, including inserting a mark after a recolored border. Inserted operations
use the same page-local coordinates; emitting an operation twice deliberately
duplicates its drawing. Deleting all operations yields a valid blank page. A
blank source invokes no transform, so use `CapturePage` to construct a page when
there are no source operations to transform.

Source and result may share immutable drawing payloads and font resources; the
source remains unchanged after success or failure. Callback operations may be
retained. Emitters must be used synchronously and serially and expire after their
particular callback returns, including before the next callback starts. Expired
calls return `ErrInvalidInput` without affecting any page or construction state.

Publication requires every callback and emission to succeed. Validation errors
are remembered even if ignored; later emissions return the same failure and no
further source callbacks run. Callback errors and cancellation also discard the
entire prospective result and return an invalid page. Errors preserve causes and
identify source-operation and per-callback emission indexes where applicable.
Cancellation is checked before traversal, between callbacks, during emission and
before publication; callback code checks its own long work. Panics propagate with
emitters expired and construction state released. Return constructor errors that
occur before emission: rewrite cannot detect ignored errors or undo arbitrary
callback side effects.

Rewriting performs neutral validation only. A rewritten page may still contain
fonts or paint that a backend rejects. `ReplayPage` submits it through the same
one-batch contract as a captured page. Rewriting retains no callback, context,
producer services or backend state and exposes no storage representation. The
demo offers optional background suppression and text recoloring through this
boundary, preserving both examples' output when the options are omitted.

## Replay a captured page

`ReplayPage(ctx, page, target)` sends the exact `Page.Walk` sequence in one
synchronous `Submit` call. It preserves transparent paint, empty runs, zero-area
fills and paragraph/atomic interleaving. A blank page submits one empty batch.
Original adapter batch boundaries are not reconstructed, and replay adds no
filtering, clipping, translation or scaling.

The caller creates the destination with the desired dimensions. This complete
helper appends a destination to a PDF document and replays an already captured page:

```go
package example

import (
    "context"

    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/docrender/print"
)

func AppendCapturedPage(ctx context.Context, document *pdf.Document,
    captured print.Page) error {
    width, height := captured.Size()
    destination, err := document.AddPage(width, height)
    if err != nil {
        return err
    }
    return print.ReplayPage(ctx, captured, destination)
}
```

Replay cannot check target dimensions: `Target` exposes only `Submit`. The caller
owns serialization and complete-output publication. Replay rejection does not
undo the helper's `AddPage` call. The [executable replay example](replay_example_test.go)
instead uses an inspecting target and demonstrates that two capture submissions
become one replay batch.

The batch may share immutable operation payloads and font resources with the
source page. Targets may retain it safely. The page remains unchanged and reusable
after success or failure, and replay retains no target. Independent targets may
consume the same page concurrently; each target still requires serial use.

Invalid arguments (including nil/typed-nil targets), preparation errors and
cancellation observed before submission make no target call. Cancellation is
checked before and during preparation and immediately before submission. Once
`Submit` starts, its result is authoritative: replay cannot interrupt it and does
not turn successful submission into a cancellation error afterward. Errors retain
their causes for `errors.Is`/`errors.As`, and replay never retries.

One batch makes the entire replay a validation unit under the target contract.
A late unsupported font or paint value rejects all of that replay before drawing
or published resource changes. Actual emission/I/O failures follow the target's
documented partial-effect policy; replay adds no rollback. The [PDF regression](../pdf/replay_test.go)
checks late rejection without changing earlier drawing, font bindings or glyph
usage. The [two-page comparison](../adapter/pagelayout/pdf_target_test.go) verifies
that captured replay preserves direct output's resolved drawing.

Replay performs no font parsing or backend resource registration itself. The
single-batch delivery policy defines no display-list storage or graphics grouping.
Chunking, transforms and sheet composition remain
separate work; semantic text stays deferred.

## Construct and submit a decoration

This complete helper accepts a caller-provided target. A decoration is one batch,
so the target can validate all its operations before committing any output:

```go
package example

import (
    "image/color"

    "github.com/npillmayer/docrender/print"
)

func Decorate(target print.Target) error {
    background, err := print.NewFillRect(
        print.Rect{X: 10, Y: 20, W: 100, H: 40},
        color.NRGBA{R: 240, G: 240, B: 240, A: 255},
        print.RoleBoxBackground)
    if err != nil {
        return err
    }
    border, err := print.NewFillRect(
        print.Rect{X: 10, Y: 20, W: 100, H: 1},
        color.NRGBA{A: 255}, print.RoleBorder)
    if err != nil {
        return err
    }
    batch, err := print.NewBatch(background, border)
    if err != nil {
        return err
    }
    return target.Submit(batch)
}
```

Coordinates use big points (1/72 inch), top-left, with Y increasing downward.
Extents must be nonnegative and coordinates/endpoints finite. Positions outside
a page and zero-area rectangles are permitted. Colors are resolved NRGBA values;
zero is transparent, and black requires `A: 255`. Partial alpha is representable
even when a particular backend does not support it.

Paint roles describe purpose without changing rendering. To suppress backgrounds,
inspect each `Batch.Op(i)`, omit the desired fill/role combinations and call
`NewBatch` with the remaining operations in their original order. The
[executable batch example](example_test.go) preserves borders and the source batch.

## Construct positioned glyph output

Provide the exact font resource associated with the glyph IDs, its existing
physical em size and captured font-unit conversion. This helper receives already
positioned glyphs; it does not choose GIDs, scale their origins or add a baseline:

```go
package example

import (
    "image/color"

    "github.com/npillmayer/docrender/print"
    "github.com/npillmayer/typography/fontresource"
)

func GlyphBatch(resource *fontresource.Resource, emBP, unitsToBP float64,
    glyphs []print.Glyph, ink color.NRGBA) (print.Batch, error) {
    font, err := print.NewFontRef(resource, emBP, unitsToBP)
    if err != nil {
        return print.Batch{}, err
    }
    run, err := print.NewGlyphRun(font, glyphs, ink)
    if err != nil {
        return print.Batch{}, err
    }
    return print.NewBatch(run)
}
```

Every glyph origin is final and page-local. Preserve the supplied physical order,
including coincident or decreasing X coordinates. `UnitsToBP` converts font-unit
data such as outlines; the glyph origins are already in big points. A run has one
font and color. Splitting at existing font/color changes must preserve contiguous
order and atomic-interior interleaving established upstream.

`op.WithColor(ink)` creates a recolored operation sharing immutable geometry and
fonts. It preserves GIDs, positions and roles. The original remains usable with
its original color. The [recoloring example](example_test.go) loads an explicit
sibling Gentium fixture; no installed-font or network discovery is involved.

## Ownership and inspection

| Value | Owned or shared data | Inspection |
| --- | --- | --- |
| `FontRef` | Copied resource wrapper, shared immutable bytes, captured size/scale | `Resource()` returns a wrapper by value; `EmSizeBP`, `UnitsToBP`, `Valid` |
| `Op` / `GlyphRun` | Value attributes and copied glyph records; copies may share private frozen storage | `Kind`, `Color`, `Role`, typed `Rect`/`GlyphRun`, then `Font`, `GlyphCount`, `Glyph` |
| `Batch` | Copied operation sequence; immutable operation payloads and resources remain shared | `Len`, `Op` |
| `Page` | Captured dimensions and ordered drawing values; immutable payloads/resources may be shared | `Valid`, `Size`, `Walk` |

Keep input wrappers and slices stable during construction. Afterward they can be
reused without affecting the constructed values. Accessors expose no shared
mutable storage, and no live font service is retained. Values can be copied,
retained and inspected concurrently; callers must synchronize mutation of their
own wrapper variables. Resource identity/provenance does not identify fallback
usage, and pointer equality is not a font-identity contract.

Zero `FontRef` and `Op` values are invalid but safe to inspect. A zero `GlyphRun`
inspects as empty with an invalid font. A zero or constructed empty `Batch` is a
valid no-op. Wrong-kind and out-of-range access return zero and `false`.

Zero-area fills, empty runs and transparent operations remain inspectable and
can be recolored. Their inputs still require validation; even an empty run needs
a valid font reference. Targets need not register fonts for no-ink output.

## Validation and targets

Constructors return zero/empty values and wrap `ErrInvalidInput` on failure. They
check finite geometry, nonnegative extents, known roles, nonempty resource
snapshots, positive finite font size/conversion and valid operation values.
`FontRef.Valid()` establishes structural construction, not font-program validity.
All uint32 GIDs are representable; actual glyph bounds, scale agreement and format
support are target responsibilities. No PDF limits are imposed here.

Implementations of `Target.Submit` must:

- Use each target serially, painting batches and operations in submission order.
- Validate the entire batch and prepare its required resources before committing
  output or published resource usage. Validation failure leaves that state intact.
- Report excluded capabilities through `ErrUnsupported`, preserve underlying
  causes and identify offending operations by their batch indexes. Unknown kinds
  must not be silently skipped.
- Document partial effects for actual emission/I/O failures. Earlier successful
  submissions are not rolled back merely because a later submission fails.

These are interface obligations, not transaction machinery supplied by `print`.
A target may retain batches. Surface creation, dimensions, cancellation,
finalization and serialization remain outside this interface. A batch is not a
graphics group, whole-page transaction or storage format.

Semantic text, font-substitution attribution, display-list representation,
transforms, clips, sheet composition and group-aware rewriting remain
separate work. See the
[design and walkthroughs](../doc/PRINT_EXTENSION_API_DESIGN.md) for the wider plan.

From the module root:

```sh
go test ./print -count=1
go test -race ./print -count=1
go test ./print -run '^Example' -v
```

## Geometric ellipses

`NewFillEllipse` uses a top-left bounding rectangle in big points.
`NewStrokeEllipse` uses the stroke **centerline** rectangle plus finite positive
stroke width, no larger than either diameter. Validation also checks the expanded
outer ink bounds. `Op.Ellipse()` returns copied bounds/stroke; fill returns zero
stroke. Both operations preserve color and `PaintRole` through batches,
`WithColor`, capture, rewrite and replay. `RoleMarker` describes generated list
symbols independently of their geometry; squares use `NewFillRect` with that
role. No font resources are needed. Targets must handle these operation kinds
or reject the whole batch before emission; PDF supports opaque/transparent
ellipse paint and rejects partial alpha, as for its rectangle paint.

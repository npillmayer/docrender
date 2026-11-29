# print

`print` defines immutable drawing data: retained font references, rectangle fills,
positioned glyph runs and ordered submission batches. Use it after layout and
paragraph painting decisions are complete. It does no shaping, font parsing,
outline extraction or backend resource registration.

`Target` is a synchronous delivery interface. This package provides no concrete
output target, print-page container or display list. The
[typography adapter](../adapter/typography/README.md) and
[decoration adapter](../adapter/pagelayout/README.md) convert existing glyph ranges
and resolved page/frame/box paint into batches for a caller-provided target.
[`pdf.Page.Submit`](../pdf/README.md#submit-neutral-batches) implements the target
with complete-batch preflight and private PDF font bindings. The runnable
[tytui/demo](../../tytui/demo/README.md) connects both adapters to this PDF target
for its embedded and file-based examples.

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

Semantic text, font-substitution attribution, page storage, transforms, clips,
sheet composition and a general rewrite framework remain separate work. See the
[design and walkthroughs](../doc/PRINT_EXTENSION_API_DESIGN.md) for the wider plan.

From the module root:

```sh
go test ./print -count=1
go test -race ./print -count=1
go test ./print -run '^Example' -v
```

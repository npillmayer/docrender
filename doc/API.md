# Print extension API

The [`print` package](../print/doc.go) lets a consumer retain, inspect and
rewrite a **logical page** after layout has determined the geometry and the
painter has determined the order. The extension sees the drawing that would
reach an output device. Removing a background leaves the positions, page
breaks and drawing order of everything else intact.

## Boundary and design decisions

Three objects have distinct lifetimes and responsibilities.

| Object | What it owns | What a consumer can decide |
| --- | --- | --- |
| `pagelayout.Page` | A selected arrangement of frames, fragments and positioned content | How to traverse the selected result and where to send its callbacks |
| `print.Page` | Logical dimensions, ordered operations and immutable resources | Which operations to keep, replace or insert, which pages to retain and in which order to replay them |
| `*pdf.Page` | A mutable destination in one PDF document | When to submit drawing and serialize the document |

Layout, font selection, shaping, line breaking, pagination and CSS paint order
are settled before a print transform runs. The separate
[`tyse-api/compose`](../../tyse-api/compose/doc.go) API measures,
fits and composes material **before** painting. A change that needs a new
line break, another page template or a different paragraph width belongs there
or in the paginator. Print consumers need neither source boxes nor live layout
services. To reserve space for a chart between paragraphs, [bind a fixed
box](../../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs)
during document loading. Its [drawing callbacks](PAINT.md#drawing-callbacks)
run at the selected position before any print transform.

`Target` is the output extension point. `Transform` is the operation editing
extension point. Both use the same drawing values. A producer can send batches
straight to a target, or a caller can capture a page and apply one or more
policies to the original. Each rewrite constructs a new value, so a failed
policy cannot damage the source. There is no mandatory policy object or
backend callback in the page.

![Neutral callbacks submit drawing to a target or capture it for optional rewriting and replay in a single batch.](diagrams/print-delivery.svg)

[Graphviz source](diagrams/print-delivery.dot) · Arrows show runtime delivery
through the neutral callbacks. See [page delivery](PAGELAYOUT.md) for the
direct PDF path.

## Current package dependencies

These are direct production imports outside the standard library for the
packages that define or connect the API. Paths omit `github.com/npillmayer/`.
`folio` denotes `github.com/carlos7ags/folio`. The module pins are in
[`go.mod`](../go.mod).

| Importing package | Direct imports | Reason |
| --- | --- | --- |
| `docrender/print` | `typography/fontresource` | Immutable font bytes and provenance are the only external service-independent data needed by the drawing model. |
| `docrender/adapter/typography` | `docrender/print`, `typography/font`, `typography/render` | Verify the association of a face with its resource and detach the selected glyphs. |
| [`docrender/adapter/pagelayout`](../adapter/pagelayout/README.md) | `docrender/adapter/internal/decoration`, `docrender/print`, `pagelayout/paint` | Submit decorations to any `print.Target` without importing PDF or Folio. |
| [`docrender/adapter/pagelayoutpdf`](../adapter/pagelayoutpdf/README.md) | `docrender/adapter/internal/decoration`, `docrender/print`, `docrender/pdf`, `pagelayout/paint` | Submit decorations to a PDF page and add PDF error categories to conversion failures. |
| [`docrender/adapter/internal/decoration`](../adapter/internal/decoration/callbacks.go) | `docrender/print`, `css-box-layout/layout`, `pagelayout/content`, `pagelayout/paint`, `pagelayout/template` | Convert resolved page, frame, box and marker records into batches and identify the decoration on failure. |
| `docrender/pdf` | `docrender/print`, `khipu/contracts`, `khipu/dimen`, `typography/font`, `typography/fontresource`, `typography/render`, `folio/content`, `folio/core`, `folio/document`, `folio/font` | Consume batches and direct glyph calls, own font embedding and write the document. |

Dependency direction differs from drawing flow. `pdf` imports `print` to
satisfy `print.Target`. The interface lets `print` call `Submit` without
importing PDF. The drawing model has no dependency on the renderer, a shaper
or the layout tree. The PDF backend has no dependency on pagelayout.

The [dependency tests](../adapter/pagelayout/dependencies_test.go) check
transitive production imports. Both the neutral decoration adapter and
the shared converter stay independent of the PDF adapter, PDF and Folio.
Folio remains a module requirement for the PDF backend.

The application connects [`pagelayout/paint/typography`](../../pagelayout/paint/typography/paint.go)
to a [pair of callbacks](PAINT.md#drawing-callbacks). That bridge imports
`pagelayout/paint`, the typography preparation adapter and `typography/render`.
It knows how to visit a child
box between parent glyphs. Neither walker imports docrender. Concrete font
loaders, the choice of glyph orderer and output policy belong to the caller.

## Operations and geometry

[`Op`](../print/op.go) is a closed, immutable value. Constructors establish
the invariants once. `Kind` selects the payload, `Color` supplies resolved
`color.NRGBA` paint, and `Role` describes the purpose. Self-contained paint
lets a transform remove or move an operation without having to reconstruct a
preceding color change. A wrong-kind accessor returns zero values and false.

| Constructor | Kind and inspection | Contract |
| --- | --- | --- |
| `NewFillRect` | `OpFillRect` via `Rect()` | Top-left rectangle with finite coordinates, nonnegative extents and finite endpoints |
| `NewFillEllipse` | `OpFillEllipse` via `Ellipse()` | Ellipse inscribed in the rectangle, with returned stroke width zero |
| `NewStrokeEllipse` | `OpStrokeEllipse` via `Ellipse()` | Bounds describe the centerline. The finite positive width cannot exceed either diameter. The outer bounds extend half a width on each side and must remain finite. |
| `NewGlyphRun` | `OpGlyphRun` via `GlyphRun()` | One valid `FontRef`, one color and an ordered sequence of `uint32` glyph IDs with finite absolute origins |

[Shapes](../print/shape.go) and [glyphs](../print/glyph.go) use fractional
big points (1/72 inch), measured right and down from the page's top left.
Dimensions imply no clipping. Negative positions and drawing beyond the page
are valid. Glyph origins include all shaping offsets. Their X values can
coincide or decrease. Sorting, advancing by nominal font widths or scaling
origins again would corrupt placement.

The zero color is transparent. Neutral operations retain all alpha values,
transparent drawings, zero-area fills and empty runs. These can be inspected
and recolored even when they would contribute no ink. An empty run still
requires a valid font. `WithColor` preserves the role, geometry, glyph order
and font while replacing only the paint.

### Roles and producer decisions

Geometry alone cannot distinguish a square bullet from box shading.
`RolePageBackground`, `RoleFrameBackground` and `RoleBoxBackground` allow a
policy to remove selected classes of fills while keeping `RoleBorder` and
`RoleMarker`. `NewGlyphRun` assigns `RoleText`. `RoleUnknown` leaves intent
unspecified. Shape constructors accept any declared role. The role neither
identifies a source box nor changes how the backend draws. Removing fills,
converting colors to grayscale and thresholding them are distinct policies.

- [Decoration conversion](../adapter/internal/decoration/rectangles.go) takes resolved
  CSS pixels and converts each final rectangle once by 72/96. A callback
  produces a background followed by effective border bands in top, bottom,
  left, right order. A zero-width side is absent. Square solid sides must
  share a color or all be transparent. The full-width bands own the corners.
- [Marker conversion](../adapter/internal/decoration/markers.go) uses the supplied
  origin and retained local ink. A disc, circle or square becomes one
  marker operation, independent of any font.
- [Glyph conversion](../adapter/typography/glyphs.go) consumes exactly the
  half-open range supplied by the walker. It adds the translation in big
  points once. A change in the result-local font index or color starts a new
  run. Matching runs separated by other drawing stay separate. Each callback
  yields one batch, including an empty batch for an empty range.
- The neutral adapters construct the entire batch before submission. If
  conversion fails, the target receives none of that batch. A parent range, a child's
  decoration and glyphs, and the resumed parent range keep their traversal
  order. The page carries no atomic anchors or traversal callbacks.

## Resource ownership

[`FontRef`](../print/font.go) captures a nonempty `fontresource.Resource`,
the physical em size in big points and the conversion from one font unit to
big points. Both numbers must be finite and positive. The adapter verifies
`font.ResourceFace` identity while the source services are usable, including
for transparent glyphs. The constructor copies the resource wrapper and
shares its immutable bytes. It neither parses the font nor opens a source
path. `Valid` means structurally constructed. The target checks font format,
glyph bounds and agreement of the scale with the exact program.

`GlyphRun` and `Batch` copy caller-owned slices. Accessors return values or
immutable views. Keep the inputs stable during construction. A retained
operation, batch or page outlives the source wrapper, preparation session
and font services. Ordinary Go references keep the resources alive. These
values need no `Close`. They may share storage and be inspected concurrently.
Callers synchronize mutable callback state and use each target serially.

A zero `Op`, `FontRef` or `Page` is invalid and safe to inspect. A zero
`GlyphRun` reads as empty with an invalid font. A zero `Batch` is valid.
An invalid page reports zero dimensions. A **blank page** has positive
dimensions and zero operations.

## Capture, inspection, rewriting and replay

| Operation | Observable order and result | Lifetime |
| --- | --- | --- |
| [`CapturePage`](../print/page.go) | Calls the producer synchronously with a temporary target, concatenating successful batches in submission order. Publishes a page only on complete success. | The target expires when the producer returns or panics. |
| [`Page.Walk`](../print/page.go) | Visits operations in paint order. The first visitor error stops the walk and is returned unchanged. | The visitor may retain operations. The page remains reusable. |
| [`Rewrite`](../print/rewrite.go) | Calls a `Transform` once per source operation in walk order. Preserves dimensions and emission order. Only input operations are visited. | Each `Emit` expires when its own callback ends, even before the next callback. |
| [`ReplayPage`](../print/replay.go) | Calls `Submit` exactly once with the complete page in walk order. A blank page sends one empty batch. | The destination may retain the batch. The page can be replayed to independent targets concurrently. |

A transform emits nothing to delete, emits its input to keep, emits a
replacement to change, or emits several values to insert or duplicate drawing.
A blank source invokes no visitor or transform. Deleting all drawing yields a
valid blank page. Separate passes compose by passing one result into another.
The source is reusable after either success or failure.

`Walk` and `Rewrite` expose no original batch boundaries, public slices or
group identity. A batch groups work for validation. A logical page describes
what to draw. Replay performs no translation, scaling or clipping. The caller
owns destination creation, sizing from `Page.Size` and finalization.

### Failure and cancellation

- Invalid inputs wrap `ErrInvalidInput`. Examples include nonpositive or
  nonfinite page dimensions, missing callbacks, invalid source pages and
  nil contexts. Replay also rejects typed-nil targets. Invalid arguments
  prevent callback or target invocation. Unsupported capabilities and unknown
  operation kinds received by a target wrap `ErrUnsupported`.
- Capture and rewrite publish either a complete page or `Page{}` with an
  error. A failed submission or emission is remembered even if the callback
  ignores it. Subsequent calls in that scope return the failure. Rewrite
  stops before the next source operation. Expired calls wrap `ErrInvalidInput`
  and cannot modify a result. Panics propagate after scoped state is detached.
- A callback must return errors that arise before `Submit` or `Emit`. The
  caller owns omissions and unrelated side effects. Independent failures
  preserve their causes for `errors.Is` and `errors.As`. Indexes are zero-based
  within the batch, source page, emission callback or glyph run as applicable.
- Capture checks cancellation before the producer, during submissions and
  before publication. Rewrite checks before and between callbacks, during
  emission and before publication. Long callbacks check their own work.
  Replay checks before and during preparation and immediately before
  submission. Once `Submit` starts its result stands, even if cancellation
  follows. Delivery never retries automatically.

## Target validation and PDF output

[`Target.Submit(Batch) error`](../print/batch.go) is synchronous. The
target validates **every** operation and prepares resources before changing
drawing or published resource usage. Rejection preserves earlier work.
Targets must document any partial effects of actual emission or I/O errors.
Page creation and file publication are outside the batch guarantee.

[`(*pdf.Page).Submit`](../pdf/target.go) accepts opaque and fully transparent
paint. It rejects partial alpha even on empty or degenerate drawing. It
checks geometry for all operations and skips font parsing and glyph bounds
for invisible runs. Visible glyphs require static, single-face monochrome
TrueType resources, a matching scale, an em size of at least 0.000001 big
points and IDs within the font. Errors preserve PDF and print categories
and underlying causes.

Registration follows the final decision to emit. A filtered run contributes
no glyph usage and an inserted run can introduce a new font. Preparing a
batch stages bindings without changing streams, resource names or used-glyph
sets. A bad last run therefore rejects the entire replay, including an
otherwise valid background. Identical programs share embedding state within
one document across sizes and pages. Different documents remain independent.
The backend embeds each used program in full.

Direct adapter submissions validate **one callback** at a time. Replay
validates **one page** at a time. A failed replay leaves the destination page
created by `AddPage` in the document. `Document.WriteTo` can leave partial
bytes on writer failure. Publication of a complete file requires a separate
decision by the application.

## Open design questions and to-dos

These are unresolved contracts. The names of possible concepts below imply
no exported Go types.

- **Scoped drawing and representation.** Define safe rewrite units for paths,
  clips, transforms, transparency groups and marked content. Specify whether
  walks enter groups, whether a transform can replace a complete group and
  how balanced state is enforced. Flat, nested and persistent representations
  remain possible. Define how a page-level hook can add drawing to a blank page.
- **Provenance and diagnostics.** Determine which paint origins need stable
  identifiers for individual selection. Font identity cannot reveal why a
  face was selected. Carry actual fallback decisions from font selection,
  distinguish unknown from confirmed normal use, and determine whether
  run splits or per-glyph attribution provide the required precision.
- **Text and accessibility.** Define cluster and source associations if
  extraction, reading order or tagging is required. Ligatures and repeated
  glyph IDs prevent reliable reconstruction. Define how deletion, insertion
  and duplication keep semantic spans, `ToUnicode` and `ActualText` consistent.
- **Physical composition.** A logical page can be retained or replayed more
  than once. Booklets and N-up output also need a physical sheet side with
  ordered placements. Specify affine composition, precision, clip coordinates,
  bleed, crop marks, duplex orientation and sheet-local drawing. Transform
  all graphics together, including glyph shapes and strokes. A four-page
  booklet can pair pages 4 and 1 on one side and 2 and 3 on the other.
- **Job lifetime and failure.** Define streaming, signature buffering,
  end-of-job handling, page identity across jobs and memory limits. Decide
  what a failed sheet submission leaves behind and what can be retried.
  Chunked replay needs an explicit validation guarantee. Large pages raise
  questions about copying, resource reuse and cancellation latency.
- **Other resources and consumers.** Specify immutable references and
  reclamation for images, masks, gradients, patterns and color profiles.
  Keep registration local to the destination. Define capabilities for
  additional backends and whether new operation families need public builders.
- **Script bindings.** Decide whether a language binding is useful and at
  what granularity. Preserve Go validation, immutable ownership, bounded
  resource retention, cancellation and actionable errors without exposing
  backend objects or mutable slices.

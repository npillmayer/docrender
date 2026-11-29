# Print extension: pipeline mapping and output decoupling design

**Status:** Minimal `docrender/print` value API, both conversion adapters and the
PDF `print.Target` implemented and used by `tytui/demo`. Complete print-page
capture and replay are implemented as described in sections 12 and 13 and used by
the demo for embedded and file-based inputs. The minimal `Rewrite` API in section
14 is implemented and used for optional background suppression and text recoloring
in both demo examples. Omitted rewrite options preserve their original output.
Display-list representation remains open.  
**Reviewed:** 29 November 2026.  
**Basis:** [Print extension proposal](PRINT_EXTENSION_API.md), the implemented
[rendering pipeline](docrender_rendering_pipeline_folio_handoff.md), and
[REMARKS.md](REMARKS.md).

**Audience:** advanced print-extension users and maintainers. For ordinary PDF
output, start with the [PDF client guide](../pdf/README.md) and the
[direct selected-page example](../adapter/pagelayout/README.md#connect-a-selected-page-directly-to-pdf).
They require no retained print page or rewrite policy. For using the extension
API, the [print package guide](../print/README.md) supplies client examples; this
document explains its contracts and remaining design questions.

The print extension fits between completed painting and PDF emission. Complete,
immutable, inspectable pages now survive independently of the traversal and can
be retained before backend resources are registered. Group-aware rewriting,
physical-page composition and their output contracts remain unimplemented.

Semantic text remains deferred. The proposal's original-text, cluster-mapping,
`/ActualText`, `/ToUnicode`, extraction and accessibility requirements are not
prerequisites for this work. The display-list representation, operation grouping
and scripting language remain open.

Sections 1–8 inventory the current pipeline and missing contracts. Section 9
details a possible first step: a shared drawing contract for resolved decorations
and positioned glyphs, consumed by PDF or another output target. Section 10
describes the implemented minimal Go API and its ownership and validation
contracts. Section 11 walks through filtering, recoloring and unsupported-font
rejection. Section 12 describes implemented complete page capture using the
existing neutral adapters, including ownership and failure contracts. Section 13
describes implemented replay to a target, including batch boundaries, ownership and
failure guarantees. Section 14 describes implemented rewriting of captured pages,
including ownership, ordering and failure contracts. Section 9's typography/decoration
adapters and PDF target are implemented. Other output targets and the broader
rewrite and composition APIs remain proposals.

The [print package](../print/README.md) implements `FontRef`, immutable `Op` and
`GlyphRun` values, `Batch`, the two error sentinels and the `Target` interface.
[Tests](../print/print_test.go) cover ownership, structural validation and neutral
dependencies; [executable examples](../print/example_test.go) cover filtering and
recoloring. The [typography adapter](../adapter/typography/README.md) now captures
selected glyph ranges into batches, with [conversion and ownership tests](../adapter/typography/glyphs_test.go)
and an [executable example](../adapter/typography/example_test.go). The
[neutral decoration adapter](../adapter/pagelayout/README.md) supplies corresponding
page/frame/box batches, with [tests](../adapter/pagelayout/neutral_test.go) and an
[executable example](../adapter/pagelayout/neutral_example_test.go). Existing direct
PDF behavior is preserved. [`pdf.Page.Submit`](../pdf/target.go) implements the
target with complete-batch validation and staged font preparation;
[tests](../pdf/target_test.go) cover late rejection, resource lifetime and program
sharing, and the [two-page comparison](../adapter/pagelayout/pdf_target_test.go)
checks drawing equivalence with the direct path. `print.Target` itself remains
an interface, with no transaction machinery. [`CapturePage`](../print/page.go)
adds complete capture publication without establishing whole-page output
transactions. [Ownership and failure tests](../print/page_test.go), an
[executable example](../print/page_example_test.go) and a
[two-page adapter regression](../adapter/pagelayout/page_capture_test.go) cover
that boundary. [`ReplayPage`](../print/replay.go) delivers a captured page as one
complete validation batch. [Replay tests](../print/replay_test.go), an
[executable example](../print/replay_example_test.go) and
[PDF rejection tests](../pdf/replay_test.go) cover batch boundaries, ownership,
cancellation and failure behavior. [`Rewrite`](../print/rewrite.go) constructs a
new immutable page without modifying its source; [tests](../print/rewrite_test.go)
cover ownership, order, failure and replay, [internal tests](../print/rewrite_internal_test.go)
cover unknown-operation rejection and emitter detachment, and an
[executable example](../print/rewrite_example_test.go) demonstrates keep, replace,
delete and insert. Semantic text remains deferred.

## 1. Position in the pipeline

Today, [tytui/demo](../../tytui/demo/pdf.go) receives selected pagelayout pages and
calls `print.CapturePage` for each one. Inside capture, `paint/typography.WalkPage`
uses `adapter/pagelayout.Decorations(target)` and
`adapter/typography.FragmentGlyphs(target)`. After capture succeeds, the caller
optionally applies `print.Rewrite` to suppress page/frame/box background fills or
replace glyph paint, creates a `pdf.Page` from the resulting dimensions and
invokes `print.ReplayPage`.
`pdf.Page.Submit` preflights the entire page's batch before updating PDF streams
and document-local resource state. Each page is replayed before the next is
captured; the demo does not buffer a second document of print pages. Embedded and
file-based examples share this path, and serialization follows successful delivery
of all selected pages.

The implemented drawing boundary and current demo path are:

```mermaid
flowchart TD
    A["Selected pagelayout pages"] --> B["Existing box traversal and typography bridge"]
    B --> C["Neutral adapters: resolved print.Batch values"]
    C --> D["CapturePage: immutable print page"]
    D --> R["ReplayPage: one complete-page batch"]
    R --> F["PDF target: validation, drawing and resource registration"]
    D -.-> E["Optional Rewrite: backgrounds and text color"]
    E -.-> R
    D -.-> S["Proposed collect and sheet composition"]
    S -.-> F
    F --> G["PDF serialization"]
```

Capture must preserve the original interleaving of decoration and glyph callbacks.
It must not collect all decorations separately from all text and then replay them
in a different order.

“Completed painting” means the supported static normal-flow and inline-block
behavior, including our relaxed paragraph painting rules. It does not imply that
broader CSS stacking, effects or clipping are implemented. `khipu` and `typography`
remain authoritative for style-span paint, glyph clusters and horizontal ordering.
The print extension receives the resulting graphics and does not revisit those
decisions or inspect the box tree.

## 2. Reuse inventory

| Current component | Reusable capability | Missing for the print proposal |
| --- | --- | --- |
| [`render.FragmentResult`](../../typography/render/result.go) | Immutable glyph IDs, exact sized fonts, captured scale, positions and colors, without outline extraction | Whole-page content, page placement, rewritable paint attributes and a print-page resource-lifetime contract |
| [`paint/typography.WalkPage`](../../pagelayout/paint/typography/paint.go) | Ordered glyph-range submissions, page translations and entry into selected atomic interiors; the demo captures this complete result through the neutral adapters | Broader CSS paint coverage |
| [`Decorations`](../adapter/pagelayout/neutral.go) / [`PDFDecorations`](../adapter/pagelayout/decorations.go) | Validation, effective continuation edges, background/border geometry and CSS-to-BP conversion, with neutral batch and direct PDF bindings | Broader border geometry |
| [`Page.PaintFragmentGlyphs`](../pdf/fragment.go) | Exact glyph placement, selected-range handling, retained-font adaptation and validation | Playback of rewritten glyph paint and general page-placement transforms |
| [`Page.Submit`](../pdf/target.go) | Ordered neutral batch playback, including rewritten colors, with whole-batch preflight and staged resources | General page-placement transforms and broader graphics capabilities |
| [`print.CapturePage` / `Page`](../print/page.go) | Complete capture publication, retained immutable resources and ordered operation inspection | Playback grouping and sheet composition |
| [`print.Rewrite`](../print/rewrite.go) | Ordered keep/replace/delete/insert with immutable ownership and all-or-nothing result publication; optional demo background suppression/text recoloring | Page-boundary hooks and future group-aware rewriting |
| [`print.ReplayPage`](../print/replay.go) | Complete-page single-batch submission with preserved order, resources and target error causes | Chunked replay, placement transforms and sheet composition |
| [`pdf.Document` and `pdf.Page`](../pdf/document.go) | PDF streams, rectangle/glyph emission, document assembly and serialization | Backend-neutral inspection, rewriting, retained logical pages and sheet composition |
| [`tytui/demo`](../../tytui/demo/README.md) | Real pagination, preparation release, complete-page capture, optional background suppression/text recoloring, replay and complete-output handling | Broader rewrite policies, buffering and physical-page composition |

## 3. FragmentResult as retained drawing material

`FragmentResult` remains useful inside the new boundary. It need not become the
public print-page abstraction or gain document-level responsibilities.

The typography bridge supplies a result, a half-open glyph range and a page
translation. Together they provide final page-local glyph positions without
reshaping, reordering, metric queries or outline extraction. The neutral adapter
captures font resources and copies selected drawing records; `CapturePage` can
share these immutable operation payloads without retaining a `FragmentResult`
or its borrowed services. Public consumers see printable material, not fragment
APIs. Page storage remains private and does not select a display-list contract.

Two distinctions are important:

- One submitted range can contain multiple fonts and colors. It is not
  automatically the proposal's illustrative single-font, single-color
  `DrawGlyphRun`. Public operation granularity remains a separate decision; it
  must preserve the established painting order and does not require new cluster
  or source-element ownership rules.
- A fragment result does not contain the complete painting of its atomic
  interiors. The bridge submits parent glyph ranges around each child's
  decorations and contents. Retaining parent results alone would omit that work.

After successful page capture, atomic entry has already happened. The print
consumer needs the resulting graphics in their established order, not
`AtomicAnchor`, `SelectedBox` or an `enterAtomic` callback. Existing anchors and
occurrence associations remain construction machinery upstream of the boundary.
In particular, the bridge uses composed child origins; capture must not add the
parent atomic anchor as another translation.

## 4. Decoration conversion before publication

`PDFDecorations` currently mixes two responsibilities: converting supported
decoration into drawing geometry, and sending that geometry to the PDF backend.
It validates a decoration, paints its background and turns square solid borders
into nonoverlapping rectangle bands. It already uses the effective edges of
continued fragments and converts CSS pixels to big points once.

`Decorations(print.Target)` now applies the same square-band calculation and
delivers one complete neutral batch per callback. It is separate from the direct
PDF path, which remains unchanged. The batch exposes resolved rectangles, colors
and paint roles without CSS border styles, source-box handles or continuation
flags. `pdf.Page.Submit` consumes those batches, while `CapturePage` retains their
ordered operations. Additional output targets remain future work.

This is also where useful metadata can disappear. Page backgrounds, box shading
and border bands all eventually become `FillRect` calls. Selective shading
suppression therefore needs a descriptive paint role assigned before that
distinction is lost. A print extension should not reconstruct the role from
geometry or consult CSS afterward.

The direct PDF profile remains opaque/transparent backgrounds and square solid
borders with a common visible color. Neutral conversion retains all alpha values,
transparent and zero-area fills for inspection, with the same square solid-border
geometry profile. This does not add PDF alpha support, richer borders, images,
paths or general graphics-state support.
Resolved rectangle fills and positioned glyphs already cover the existing spike;
the larger candidate vocabulary in the proposal is not an initial prerequisite.

## 5. Font references and resource lifetime

`FragmentResult` strongly references borrowed font services through
`RetainedFont.Instance`. Callers must keep those services stable and usable.
That supports retention under the current contract, but does not by itself
guarantee a self-contained print page suitable for arbitrary delayed output.

There are reusable building blocks:

- [`font.ResourceFace`](../../typography/font/identity.go) associates glyph IDs
  with exact retained font bytes and identity.
- [`fontresource.Resource`](../../typography/fontresource/resource.go) supplies
  immutable shared bytes and provenance without exposing a mutable byte slice.
- `RetainedFont` supplies the existing sized instance and captured font-unit
  conversion. Glyph origins are already scaled and must not be scaled again.

The print layer needs an explicit contract for which resources it retains and
what remains borrowed while pages are buffered, duplicated or used in another
output job. Stable shared resources can satisfy that contract without deep-copying
font programs. The implemented neutral `FontRef` builds on those facilities;
section 10 describes its resource and ownership contract.

`pdf.Font` is not that neutral reference. It belongs to one PDF document and
points to document-local Folio embedding state. Resource association, font parsing
for PDF and Folio-specific adaptation stay in `docrender`'s backend.

No semantic text is required for retained font identity or delayed drawing.

## 6. PDF playback and registration timing

The existing PDF backend remains useful downstream. It emits authoritative GIDs
at explicit positions, never using Folio's nominal widths to advance subsequent
glyphs. It adapts retained font bytes, shares identical programs within a document
and serializes pages with their resources.

Playback and registration have three distinct concerns:

1. **Rewritten glyph paint.** `PaintFragmentGlyphs` reads the colors stored in the
   immutable result; it cannot accept rewritten colors directly. `Page.Submit`
   now consumes rewritten neutral operations with explicit edited colors and
   document-local font bindings. Recoloring does not require changing or
   reconstructing the original `FragmentResult` from layout inputs.
2. **Page-placement transforms.** The fragment method supports translation.
   General scaling, rotation and clipping need additional backend support.
   Transforming glyph origins alone would not scale or rotate their shapes
   correctly. Whole-page placement must transform all its graphics consistently
   without changing the logical page's stored geometry.
3. **Late registration.** Glyph submission binds fonts and records usage after
   complete-batch validation. Neutral conversion itself registers nothing.
   Merely postponing `Document.WriteTo` is insufficient. Rewriting, filtering and
   physical-page selection must precede those submissions so resources reflect
   the material actually shipped.

The current backend embeds full font programs. Valid glyph-only subsetting is a
separate backend follow-up, not an existing benefit or a prerequisite for print
rewriting. Omitting an entirely unused font is still useful. Duplicate placements
can reuse the current document-local program sharing.

The existing mutable PDF page and its content stream are output objects, not
substitutes for the immutable, inspectable logical `print.Page`. The print
API should not expose their resource names, Folio types or PDF operators.

Coordinates use big points with a top-left origin and downward Y throughout
neutral drawing and the public PDF methods. Decoration conversion applies its
CSS-to-BP conversion once, and the PDF backend applies its axis convention.
This does not choose a display-list representation; affine composition order
and clip coordinates still need explicit contracts.

## 7. Readiness of the motivating examples

| Use case | Available now | Missing |
| --- | --- | --- |
| Suppress shading | Neutral page capture, paint roles, immutable batch filtering and `Rewrite`; demo `-suppress-backgrounds` removes page/frame/box backgrounds while retaining borders | Selection of individual backgrounds rather than all supported background roles |
| Highlight substituted fonts | Exact selected fonts and final glyph colors | Reliable attribution of why a font was selected, carried from font selection to print material |
| Booklet/N-up | Completed logical page selection, fixed geometry and retainable print pages | Placement/composition, buffering policy and transformed PDF playback |

Font identity alone cannot establish substitution. The same face may be explicitly
requested in one place and used as fallback elsewhere. The relevant decision is
known upstream during font selection; there is no substitution marker in the
current `FragmentResult`. Diagnostic highlighting needs attributable provenance,
not an inference from font names or GIDs. The choice of metadata and its transport
remain open. They do not require semantic text or a new paragraph painting policy.

`tytui` remains the integration playground. Its existing demo is an appropriate
place to exercise further print policies and imposition; it already uses capture,
optional rewriting and replay. The library boundary should not take over demo/application policy.

## 8. Publication, failures and remaining decisions

Current traversal errors can occur after earlier callbacks have produced output.
Individual PDF drawing calls validate before mutation, but a whole page is not
transactional. The demo's complete-output handling avoids publishing a failed
PDF; it does not provide reusable page-level transactions.

The print boundary therefore needs these contracts:

- Publish a complete immutable page only after capture succeeds; failed capture
  must not expose a partially painted page as ready for output.
- Preserve the source page when rewriting fails, and validate the replacement
  before publishing it.
- Retain valid resources throughout buffering, replay and duplicate placement.
- Define validation of geometry, resource references and any future scoped
  transforms, clips or groups without deciding their storage representation here.
- Specify what a failed `Ship` leaves behind, including retry/discard behavior and
  whether physical-page emission is atomic. Existing per-call PDF validation does
  not answer this for an entire sheet.
- Keep backend-independent validity distinct from backend capability limits, such
  as the current static TrueType and opaque-paint profile.

Flat streams, nested operations, persistent structures and other representations
remain candidates. Likewise, extensions to the operation vocabulary, broader
rewrite units, page identity, resource disposal, buffering lifecycle and scripting
binding need their own design decisions. The inventory identifies reusable
capabilities and missing contracts. The following decoupling proposal suggests a bounded first
step without settling those decisions or reopening semantic text or paragraph
painting. Section 12 defines the implemented scoped capture lifetime and
complete-page publication contract for the current immutable drawing values.
Section 13 defines one complete-page batch for replay, using the existing target
validation contract. Section 14 defines implemented operation-level rewriting with
all-or-nothing publication of a new page. General output transactions, storage
and broader rewriting remain open. The demo exercises the current rewrite boundary
through optional background suppression and text recoloring.

## 9. Proposed decoupling of drawing data from PDF

Positioned glyph data is already backend-neutral: `FragmentResult` contains no
PDF objects. The missing piece is a shared output contract that accepts both
resolved decoration graphics and positioned glyphs, with PDF as one consumer.

This contract can precede retained pages, rewriting and imposition. It would
establish the drawing vocabulary and resource ownership those later layers need,
without requiring a complete print-extension system in the first change.

```mermaid
flowchart TD
    A["pagelayout paint traversal"] --> B["Decoration adapter"]
    A --> C["Typography bridge → FragmentResult"]
    C --> D["Fragment-to-print adapter"]
    B --> E["Neutral drawing operations"]
    D --> E
    E --> F["PDF target"]
    E --> G["Future SVG target"]
    E --> H["CapturePage: immutable print page"]
```

These arrows preserve the traversal's existing interleaving. They do not introduce
separate decoration and text passes beyond those already owned by pagelayout.

### 9.1 Package placement and dependencies

| Package | Responsibility and status |
| --- | --- |
| `docrender/print` — implemented | Neutral drawing values, retained font references, construction/validation and the output contract |
| `docrender/adapter/pagelayout` — implemented | Convert resolved page/frame/box decoration into neutral batches via `Decorations`; `PDFDecorations` retains the direct PDF binding |
| `docrender/adapter/typography` — implemented | Convert selected `FragmentResult` glyph ranges into neutral glyph batches for a caller-provided target |
| `docrender/pdf` — implemented | `Page.Submit` consumes neutral batches, manages document-local PDF resources and serializes; direct APIs remain usable |
| `pagelayout/paint` and `paint/typography` | Continue owning box traversal, frame attachment and paragraph/atomic interleaving |
| `tytui/demo` | Connect the producer and chosen consumer |

`print` imports neither pagelayout nor `typography/render`; it reuses the shared
immutable `typography/fontresource` package. The typography conversion adapter
depends on `typography/render` and font identity, without pagelayout, a concrete
font backend or PDF dependencies. Decoration conversion carries its upstream
types; its package still imports PDF for the existing direct binding. PDF consumes
the neutral contract; no dependency from pagelayout to docrender is needed.

This places the proposal's drawing vocabulary in `docrender/print` without
requiring `Page`, `Rewrite`, `Sheet` and `Sink` to be implemented immediately.

### 9.2 Initial drawing values

The current pipeline needs two operation families:

| Operation | Resolved contents |
| --- | --- |
| Rectangle fill | Page-local rectangle, color and optional paint role |
| Glyph run | Retained font reference, ordered GIDs with final page-local origins, color and optional provenance |

Each operation carries its own paint. There would be no ambient `SetColor`,
selected font or current pen that a consumer must reconstruct.

Illustrative value shapes, not implementation-ready declarations:

```go
type Point struct{ X, Y float64 }
type Rect struct{ X, Y, W, H float64 }

type Glyph struct {
    ID uint32
    X, Y float64
}

type FontRef struct {
    // Private immutable resource and size information.
}

type GlyphRun struct {
    // Private FontRef and ordered glyph records.
    // The containing operation carries paint and role.
}
```

The implemented API uses big points, top-left origin and downward Y throughout the
neutral drawing boundary. Glyph origins already include shaping offsets and
layout placement. No advances, source text or clusters are needed. Colors are
resolved values using the existing NRGBA convention.

`GlyphRun` offers value accessors, with construction copying its input records.
The containing operation's `WithColor` method returns a new wrapper sharing
immutable glyph data. Rectangle operations follow the same immutable-value
approach. Font resources remain shared. Section 10 describes this ownership boundary and limits
initial metadata to paint roles; font-substitution attribution remains later work.

A single-font, single-color run is the initial glyph operation. Conversion
splits a submitted fragment range only at existing font or color changes,
preserving contiguous order. It never collects matching glyphs from
different positions in the sequence. These boundaries are output batching
decisions, not new glyph-cluster or CSS ownership rules.

These are drawing records, not a choice of whole-page storage. A page could later
organize them in a sequence, tree or another representation. Section 10 describes
an opaque `Op` value for the initial vocabulary. Its treatment of future scoped
graphics and the whole-page representation remain open.

### 9.3 Retained font references

The conversion adapter captures the following from each selected
`RetainedFont` for the current static-font pipeline:

- The exact immutable resource associated with the glyph IDs.
- The physical em size in big points.
- The captured font-unit-to-BP conversion.
- Resource identity needed for validation and sharing.

The existing `ResourceFace` capability supplies the resource association. Capture
performs no discovery, file reopening, reshaping or outline extraction. If
an exact retained resource is unavailable, conversion reports that limitation.

This makes `FontRef` independently retainable: downstream drawing does not require
the original preparation or callable metric/scaling services. Font bytes remain
shared. PDF would later map the reference to its private Folio model. An SVG
consumer could obtain outlines from the retained resource and apply the supplied
scale; that would remain the consumer's responsibility.

Resource identity and diagnostic provenance stay distinct. Two operations can
share a font resource while differing in whether its use was a fallback. Missing
substitution information must remain unknown, rather than becoming an invented
“not substituted” value. Broader font-instance models would need their own
resource association design; they are not implied by this static-font proposal.

### 9.4 Producer-side conversion

The implemented `Decorations` binding uses the existing decoration calculation:

1. Validate the supplied resolved decoration.
2. Use the effective continuation edges supplied by pagelayout.
3. Calculate its background and border bands.
4. Convert CSS pixels to big points once.
5. Submit one complete batch in background-before-border order.

The entry point is `func Decorations(target print.Target) paint.Decorations`.
Backgrounds carry `RolePageBackground`, `RoleFrameBackground` or
`RoleBoxBackground`; bands carry `RoleBorder`. These preserve useful distinctions
for filtering without exposing CSS boxes. Whether a background counts as
“shading” remains an explicit print policy.

Each callback constructs its whole batch before calling the target once. It
retains a background operation even for transparent or zero-area paint, followed
by the positive-width sides in top, bottom, left, right order. Effective zero-width
sides are absent regardless of their source paint. All alpha values are retained;
conversion does not add PDF capabilities. The square-band profile requires a
common color on positive-width solid sides, or wholly transparent sides. Mixed
side colors and other styles wrap `print.ErrUnsupported`; invalid geometry or
positive widths with `none`/`hidden` wrap `print.ErrInvalidInput`.

Closures retain only their target. Batches contain copied numeric rectangles,
colors and roles, not source boxes or services. Binding has no effects; nil and
typed-nil targets are rejected on use. Conversion failure never submits a prefix.
Target errors retain their causes, are not retried, and follow the target's
documented preflight/emission guarantees. Earlier submissions are not rolled back.
The [package guide](../adapter/pagelayout/README.md) shows direct callback use and
the shared traversal with typography conversion.

The implemented typography adapter does the following:

1. Validate the supplied glyph range and translation.
2. Inspect only the selected glyphs.
3. Capture their font references.
4. Add the supplied page translation to local glyph origins.
5. Produce ordered glyph operations and submit one complete batch.

It does not revisit line geometry, baseline placement or atomic coordinates.
Atomic handling stays upstream; delivery can be:

```text
parent glyph operations
inline-block background and border operations
inline-block paragraph glyph operations
remaining parent glyph operations
```

The output contract receives that order. It needs no `EnterAtomic`, `Paragraph`
or `Box` operation. Conversion must consume only each supplied glyph range,
including when the same fragment result is submitted in several parts.

The implemented entry point is:

```go
func FragmentGlyphs(target print.Target) func(
    *render.FragmentResult, render.IndexRange, float64, float64,
) error
```

Binding retains only the target. Each call adds its big-point translation once
and splits runs only at existing result-local font-index or color changes. It
captures each selected font index once per call, using `font.Identify` to verify
the retained resource association. Font services must stay stable during capture;
completed batches retain copied records and immutable resources, not those
services or the source result. There is no cross-call font cache.

Transparent and partial-alpha glyphs stay in the batch with their resources,
allowing later recoloring. Even transparent selected glyphs require a valid
resource association. A valid empty range submits one empty batch without font
queries; a nonnil zero result supports that case. Conversion failures wrap
`print.ErrInvalidInput` with range and offending glyph/font context and never
call the target. Target failures retain their causes and are not retried;
target preflight and emission-failure guarantees remain target responsibilities.
The [package guide](../adapter/typography/README.md) shows direct and bridge use.

### 9.5 Synchronous delivery and validation batches

A drawing target is separate from the proposal's physical-sheet `Sink`. One
possible contract is:

```go
type Target interface {
    Submit(Batch) error
}

type Batch struct {
    // Immutable ordered operations belonging to one submission.
}
```

A batch has a practical purpose: one existing glyph callback can become several
font/color runs, and one decoration becomes several rectangles. Currently,
`PaintFragmentGlyphs` validates its complete submission before changing PDF
state. Delivering every new run separately should not silently weaken that
guarantee.

The batch preserves a validation unit. It is not a graphics group, an imposition
object or a requirement that retained pages preserve these boundaries. The
proposal's operation-by-operation inspection and rewriting can still work
independently. Section 13's implemented `ReplayPage` uses one batch per replayed
page without exposing or reconstructing the original adapter batch boundaries.
Other playback policies would require separate contracts.

The implemented target interface specifies:

- Submission order is painting order.
- Calls are synchronous and serial for a given target.
- Operations contain immutable data that may be retained.
- Input and capability validation complete before the target commits a batch;
  validation failure leaves its output/resource state unchanged.
- Actual emission or I/O failures have explicitly documented partial-effect
  behavior and preserve their causes. No whole-page transaction is implied.

`CapturePage` collects operations and publishes a complete page only after
successful traversal and submissions. The PDF target consumes those batches
immediately. The eventual `Sink.Ship(sheet)` remains a higher-level
operation responsible for physical-page composition and output.

No context is required on every drawing operation. The existing traversal can
continue checking cancellation around synchronous submissions.

### 9.6 Application wiring

Both conversion adapters accept a caller-provided `print.Target`. This wiring
is usable with a PDF page created through `Document.AddPage`:

```go
var target print.Target = pdfPage

err := paintty.WalkPage(
    ctx,
    selectedPage,
    orderer,
    pgprint.Decorations(target),
    typrint.FragmentGlyphs(target),
)
```

Here `pgprint` and `typrint` denote the implemented docrender conversion adapters;
`paintty` remains pagelayout's existing typography paint bridge. The caller still
creates the output page with the correct dimensions and later finalizes the
document. The demo uses the same adapters with `CapturePage` (section 12), then
creates the PDF destination and calls `ReplayPage` (section 13). The direct
submission example above remains usable for callers that do not need capture.

### 9.7 PDF target responsibilities

The implemented `(*pdf.Page).Submit(print.Batch) error` does the following:

- Accept neutral rectangle and glyph operations.
- Resolve `FontRef` into document-local bindings.
- Validate a complete batch, staging any new font bindings.
- Emit the existing rectangle and absolute-position glyph instructions.
- Commit font usage only for successfully emitted material.

The common staging code in [`pdf/font.go`](../pdf/font.go) accepts retained bytes,
size and conversion, sharing program parsing, scale checks and Folio adaptation
between direct instances and neutral references. New programs stay private until
every operation succeeds in preflight. Existing programs are inspected without
encoding GIDs or changing used-glyph sets. Emission reuses the direct rectangle
and absolute-position glyph routines after all validation succeeds. Direct API
behavior is preserved; the demo uses both neutral adapters and this target.

Each returned error identifies the offending operation and, for per-glyph
failures, its run-local index. Errors wrap `print.ErrInvalidInput` or
`print.ErrUnsupported`, retaining PDF sentinels and parser causes. Unknown kinds
are rejected. Validation failure leaves page streams, published bindings,
resource names, used-glyph sets and previous output unchanged. Emission then
uses only in-memory Folio calls without error returns; destination I/O and its
partial-write contract remain in `Document.WriteTo`.

Opaque and transparent paint are supported. Partial alpha is rejected even for
no-ink operations. Transparent/zero-area fills and transparent/empty runs emit
nothing; geometry remains checked, but no-ink runs do not parse or register fonts
or check program-specific GID bounds. Visible runs require the static TrueType
profile, valid GIDs and matching em size/`UnitsToBP`; sizes below the stream's
`0.000001` bp serialization precision are unsupported. The batch is borrowed for
the call, and successful output retains private PDF resources without retaining
the neutral input or upstream services. A zero batch is a no-op on a valid page.

Generic validity and backend support remain distinct. A resolved color or font
resource can be representable in neutral data while the current PDF backend
rejects partial alpha or an unsupported font format. Such failures must be
explicit; a backend must not silently discard unknown operations. Capturing
neutral data must not register PDF fonts or glyph usage before rewriting and
page selection are complete.

### 9.8 Relationship to the later print extension

The proposal's later layers could use the same drawing values:

- `Page.Walk` exposes retained operations.
- `Rewrite` replaces, removes or inserts immutable operations.
- Recoloring changes print data without reconstructing `FragmentResult`.
- A capture target retains resources before PDF registration.
- Sheet playback applies whole-page placement and delivers material to a backend.

Transforms, clipping and scoped graphics still need a separate design. Starting
with resolved rectangle fills and glyphs does not choose a flat representation
for those future features. Font-substitution highlighting still requires upstream
provenance; the neutral boundary can carry it once available but cannot infer it.

The initial integration now covers neutral drawing/font values, both conversion
adapters, a PDF target and `tytui/demo` wiring. Validation compares page geometry,
glyph placement, paint order and failure behavior, and exercises inspecting
consumers alongside PDF. Both demo examples retain byte-identical PDFs and
identical rendered pages after capture/replay migration.
Retained pages and single-batch replay are now implemented through `CapturePage`
and `ReplayPage`. Section 14 implements rewriting on this boundary; the demo now
uses it for optional print-paint changes. Imposition remains later work.

The neutral values and interface portion in section 10, both conversion adapters
and the PDF target are implemented and used by the demo, together with page
capture and replay. Other output targets remain future work.
Semantic text, display-list representation, general graphics-state
structure and the scripting language remain outside the implemented scope.

## 10. Minimal Go API for docrender/print

The implemented starting point is immutable drawing values, an explicit retained
font reference and a synchronous batch-submission interface. `print` depends on
the shared `typography/fontresource` package, but not on pagelayout,
`typography/render` or Folio.

The following declarations summarize the implemented signatures. Private fields
and method bodies are intentionally omitted, so these excerpts are not standalone
package files. The implementation does not select a display-list representation.

### 10.1 FontRef: retained resource and captured size

```go
package print

import (
    "image/color"

    "github.com/npillmayer/typography/fontresource"
)

type FontRef struct {
    // Private resource snapshot, physical size and captured conversion.
}

func NewFontRef(
    resource *fontresource.Resource,
    emSizeBP float64,
    unitsToBP float64,
) (FontRef, error)

func (f FontRef) Valid() bool
func (f FontRef) Resource() fontresource.Resource
func (f FontRef) EmSizeBP() float64
func (f FontRef) UnitsToBP() float64
```

The ownership contract is:

- Construction copies the resource wrapper and shares its private immutable
  bytes. Replacing the caller's resource variable cannot retarget the reference.
- `Resource()` returns another wrapper by value. Its existing `Open`, `ID` and
  `SHA256` methods provide resource access without exposing mutable bytes.
- No `FontFace`, scale service, preparation or PDF binding is retained.
- Copies remain usable independently of the producing adapter.

Construction checks for a present, nonempty resource and finite, positive size
and conversion values. It performs no font parsing, metrics queries or outline
extraction. `Valid()` means the reference was structurally constructed; backend
acceptance, GID bounds and consistency with the program's units-per-em are checked
when a target prepares output.

The typography adapter first validates the upstream `ResourceFace`
association, then captures its resource, `Instance.EmSize()` in big points and
retained `UnitsToBP`. It must not rediscover a font. The zero `FontRef` is invalid;
its value accessors return empty or zero values.

### 10.2 Immutable operations with typed inspection

For this minimum API, `Op` is an opaque value with typed inspection. This
refines the original proposal's illustrative `Op` interface: callers construct
supported operations through the API rather than supplying arbitrary
implementations whose immutability cannot be guaranteed.

```go
type Rect struct {
    X, Y, W, H float64
}

type Glyph struct {
    ID   uint32
    X, Y float64
}

type OpKind uint8

const (
    OpInvalid OpKind = iota
    OpFillRect
    OpGlyphRun
)

type PaintRole uint8

const (
    RoleUnknown PaintRole = iota
    RolePageBackground
    RoleFrameBackground
    RoleBoxBackground
    RoleBorder
    RoleText
)

type Op struct {
    // Private immutable operation data.
}

func NewFillRect(
    rect Rect,
    ink color.NRGBA,
    role PaintRole,
) (Op, error)

func NewGlyphRun(
    font FontRef,
    glyphs []Glyph,
    ink color.NRGBA,
) (Op, error)

func (op Op) Kind() OpKind
func (op Op) Color() color.NRGBA
func (op Op) Role() PaintRole

func (op Op) Rect() (Rect, bool)
func (op Op) GlyphRun() (GlyphRun, bool)

func (op Op) WithColor(ink color.NRGBA) (Op, error)
```

`NewGlyphRun` assigns `RoleText`. Rectangle roles preserve distinctions already
known by the decoration adapter; a role is descriptive and does not change
drawing behavior. Every operation carries its own color. There is no implicit
black, active font or current pen. The zero NRGBA color is transparent.

The opaque `Op` permits a fixed initial vocabulary while leaving its internal
storage unspecified. Future operation kinds would require an explicit API and
consumer contract; targets must reject unsupported kinds rather than silently
skip them. This does not prescribe how a whole page stores operations.

The zero `Op` has kind `OpInvalid`. Inspection is safe: colors and roles return
their zero values, and typed inspection returns zero and `false` when the kind
does not match.

### 10.3 GlyphRun payload and recoloring ownership

```go
type GlyphRun struct {
    // Private FontRef and immutable ordered glyph records.
}

func (r GlyphRun) Font() FontRef
func (r GlyphRun) GlyphCount() int
func (r GlyphRun) Glyph(i int) (Glyph, bool)
```

`NewGlyphRun` protects the supplied slice by copying its records. Subsequent
copies of an operation or run may share that immutable storage. `Glyph(i)`
returns a value; invalid indexes return zero and `false`. A zero run inspects as
empty with an invalid font; it is not a constructed glyph operation.

`Op.WithColor` returns a new operation sharing the original geometry and font
resource. It preserves position, glyph order and role. It does not mutate the
source or reconstruct a `FragmentResult`. Calling it on an invalid zero operation
returns an error.

One glyph operation has one font and one color. The typography adapter may split
a submitted fragment range at existing font/color changes, preserving contiguous
order. It must not combine matching glyphs across intervening operations or
atomic interiors. This does not introduce new paragraph painting rules.

### 10.4 Geometry and construction validation

| Concern | Proposed contract |
| --- | --- |
| Units | Fractional big points, top-left origin, Y downward |
| Glyph origins | Final page-local origins, including shaping offsets and placement |
| Rectangles | Finite coordinates, nonnegative extents and finite endpoints |
| Glyph positions | Finite; positions outside page bounds are allowed |
| Font scaling | Already reflected in origins; `UnitsToBP` is available for font-unit geometry such as outlines |
| Colors | Resolved NRGBA values; backend support for alpha remains separate |
| No-ink operations | Zero-area fills, empty runs and transparent paint are representable |
| Zero values | `FontRef` and `Op` are invalid; typed inspection remains safe |

No-ink operations can remain available for inspection or recoloring. A target
need not register fonts for output that produces no ink. Construction still
requires structurally valid inputs, including a valid font reference for a glyph
operation.

Constructors do not apply PDF page-size limits or require a particular font
format. Those belong to the target. In particular, accepting an NRGBA value does
not imply that the current PDF backend implements partial alpha.

### 10.5 Batch and Target

```go
type Batch struct {
    // Private immutable ordered operation values.
}

func NewBatch(ops ...Op) (Batch, error)

func (b Batch) Len() int
func (b Batch) Op(i int) (Op, bool)

type Target interface {
    Submit(Batch) error
}
```

`NewBatch` copies the operation sequence and rejects invalid operations. The
operations themselves can share immutable geometry and resources. Invalid
indexes return zero and `false`. A zero or empty batch is a valid no-op.

A batch corresponds to one producer submission, such as all rectangle bands of
one decoration or all runs produced from one glyph callback. Its purpose is to
preserve validation behavior: splitting a current glyph submission into several
operations should not let an unsupported later run leave earlier runs painted
accidentally.

`Target.Submit` requires implementations to honor this contract:

1. Calls execute synchronously and serially for a given target.
2. Operations paint in their supplied order, following earlier successful
   submissions.
3. The target validates the complete batch and prepares required resources before
   committing output or published resource usage.
4. Validation failure leaves output and published resource state unchanged.
5. Emission or I/O failures follow the target's documented partial-effect policy;
   earlier successful batches are not rolled back.
6. A target may retain the batch because its data and resources are immutable.

The target is associated with an output surface by its creator. Page creation,
dimensions, finalization and serialization stay outside this interface.
Cancellation can remain around submissions in the existing traversal.

### 10.6 Error contract

The exported error vocabulary consists of two sentinel errors (initializers
omitted here):

```go
var (
    ErrInvalidInput error
    ErrUnsupported  error
)
```

Constructors wrap `ErrInvalidInput` for malformed geometry, invalid
references or invalid operation values. Targets must use `ErrUnsupported` for
excluded operation, font or paint capabilities and preserve underlying resource
and output causes.

Operation indexes should be included when reporting a failed batch element. A
detailed error type can be added if callers need structured inspection; it is
not necessary to settle that now.

### 10.7 Integration and deliberately omitted APIs

The implemented delivery paths are:

```text
FragmentResult range
    → typography adapter
    → FontRef + immutable glyph operations
    → Batch
    → Target

resolved decoration
    → pagelayout adapter
    → immutable rectangle operations
    → Batch
    → Target
```

For PDF, `Page.Submit` adapts `FontRef` into document-local Folio state.
`CapturePage` instead retains neutral operations without registering PDF resources.

Font-substitution metadata is omitted from this minimum API until its upstream
attribution is defined. When added, it must distinguish unknown attribution from
confirmed non-substitution. The `Resource()` provenance describes the font
resource; it does not establish why a particular operation uses that font.

`Batch` is only a delivery and validation unit. It is not a print page or graphics
group, and captured pages expose no batch boundaries. Section 12 describes the
implemented `Page` and capture APIs, and section 13 defines `ReplayPage` as one
complete-page submission. Section 14 defines `Rewrite`; placement transforms,
clips, groups and sheet composition remain separate designs. Semantic text
remains deferred, and no display-list representation is selected. The neutral
value API, target interface, both conversion adapters and the PDF target are
implemented and used by the demo; the demo now captures and replays complete
pages. Additional output targets remain
separate work.

## 11. API walkthroughs and guarantees

All three cases below use the API in section 10. Construction validates
neutral drawing data; `Target.Submit` validates whether that target can render
the complete batch before committing it. The snippets are usage fragments, not a
new API layer. Filtering and recoloring have executable examples in `print`;
unsupported-font rejection is covered by the implemented PDF target's tests.

### 11.1 Suppress a background fill

Suppose a decoration batch contains:

```text
0  rectangle fill — RoleBoxBackground
1  rectangle fill — RoleBorder
2  rectangle fill — RoleBorder
```

The filter selects the background through its operation kind and paint role,
inspects immutable values and builds a new batch:

```go
var kept []print.Op

for i := 0; i < source.Len(); i++ {
    op, _ := source.Op(i)

    if op.Kind() == print.OpFillRect &&
        op.Role() == print.RoleBoxBackground {
        continue
    }
    kept = append(kept, op)
}

filtered, err := print.NewBatch(kept...)
if err != nil {
    return err
}
return target.Submit(filtered)
```

The result contains the two border operations in their original order. Their
geometry does not change: suppressing the background leaves the box's layout
allocation intact.

Ownership and failure guarantees:

- `source` remains unchanged and reusable.
- `NewBatch` copies the operation sequence; kept operations may share immutable
  data with the source.
- If nothing remains, the result is a valid empty batch.
- If construction fails, no submission occurs and the source is unchanged.
- Submission follows the complete-batch validation and output-failure contracts
  in section 10.5; filtering itself changes no target state.

The predicate suppresses all box-background fills in this batch. It preserves
page/frame backgrounds and borders. Selecting one particular fill would require
a narrower caller-supplied predicate; the minimum API does not identify source
boxes. No CSS inspection or general `Rewrite` implementation is needed.

### 11.2 Recolor a glyph run

Suppose a glyph batch contains two runs, and the caller has selected the second:

```text
Before: [run A, black] [run B, black]
After:  [run A, black] [run B, red]
```

The caller replaces one operation while sharing its unchanged drawing payload:

```go
first, _ := source.Op(0)
original, _ := source.Op(1) // Known glyph-run operation.

red, err := original.WithColor(color.NRGBA{R: 255, A: 255})
if err != nil {
    return err
}

recolored, err := print.NewBatch(first, red)
if err != nil {
    return err
}
return target.Submit(recolored)
```

`WithColor` changes only the operation's color. It preserves:

- The `FontRef`, including resource, size and captured conversion.
- Every GID and final glyph origin.
- Glyph order and paint role.

The new operation can share the original immutable glyph storage. The original
operation remains black, so both versions can subsequently be submitted
independently. Neither the operation nor the source batch is mutated. A
`WithColor` or `NewBatch` error stops before submission and preserves the source.
If the target later rejects the replacement batch during validation, it commits
none of that batch; the original and recolored values remain usable.

This recolors the entire selected run. The API does not infer that it represents
a word, source element or substituted font. Substitution highlighting still
requires the upstream attribution identified in sections 7 and 10.7.

There is no reshaping, outline extraction, `FragmentResult` reconstruction or
change to paragraph painting. The example uses opaque red, which is within the
current PDF paint profile; neutral construction alone would not establish target
support for every other color/alpha choice.

### 11.3 Reject a batch with an unsupported font

Consider two nonempty, opaque glyph runs:

```text
0  run A — supported static TrueType resource
1  run B — valid CFF OpenType resource
```

Assume the font resources are well-formed, both references have finite positive
sizes/scales, and the glyph records have valid positions. The neutral constructors
can succeed:

| Call | Why it can succeed |
| --- | --- |
| `NewFontRef` for each resource | Retained bytes and size/conversion values are structurally valid; construction does not parse fonts |
| `NewGlyphRun` | The reference and glyph records satisfy neutral construction requirements |
| `NewBatch(runA, runB)` | Both operations are valid immutable values |

The current [PDF font profile](../pdf/font.go) excludes CFF. The PDF target
rejects the batch during `Submit`. The runs are
nonempty and opaque so this example requires font use; it does not rely on a
target inspecting fonts for no-ink operations.

The target follows this sequence:

1. Inspect the complete batch.
2. Prepare and validate the required font bindings without publishing them.
3. Detect the unsupported resource in operation 1.
4. Return an error wrapping `print.ErrUnsupported`, with that operation index.
5. Discard staged changes.

The observable result must be:

| State | After validation failure |
| --- | --- |
| Run A drawn | No |
| Run B drawn | No |
| New published font bindings or glyph usage | None |
| Previously successful submissions | Unchanged |
| Source batch and font references | Unchanged |

The target cannot paint run A and only then discover that run B is unsupported.
The shared drawing routines run only after complete-batch preflight.
The guarantee concerns output and published resource state; it does
not prohibit private parsing or preparation during validation.

The caller could remove run B and submit a new batch, or select a target that
supports its font. The PDF target must not silently substitute a font: that would
break the association between the selected GIDs and their font program.

The capture target accepts this neutral batch even though the PDF target
rejects it. Acceptance is specific to the target's capabilities, not a promise
that every backend supports the material. A malformed reference or font resource
would be a different failure from this example's supported-versus-unsupported
format distinction; `FontRef.Valid()` is not proof of backend compatibility.

### 11.4 Scope of the guarantees

These cases require no page-storage or graphics-group decision. Filtering and
recoloring operate on immutable drawing values; `Batch` supplies the submission
and validation boundary. They neither regroup paragraph material nor change the
existing order of retained operations.

The no-partial-batch guarantee above applies to validation failure. An output or
I/O failure after emission starts follows the target's documented partial-effect
policy. Earlier successful batches are not rolled back, and retry/discard rules
must not be inferred from source immutability. The source drawing values remain
available even when a target has partially emitted output.

Semantic text remains deferred. Display-list representation, whole-page output
transactions, scoped graphics and physical-sheet composition remain separate
designs. Section 12 implements complete-page capture publication, which does not
establish a whole-page output transaction. The concrete PDF target implements the
batch validation guarantee, and the demo now uses capture and replay to apply it
to each complete page. The demo can apply background suppression and text
recoloring through `Rewrite` before replay.

## 12. Complete print-page capture

**Status: implemented and used by the demo, before optional rewriting and replay.**
[`docrender/print`](../print/page.go) supplies an opaque `Page` and a scoped
`CapturePage` function. Both neutral adapters remain unchanged: they receive a
`Target`, which captures their submissions
instead of drawing into PDF. The package gains no dependency on pagelayout,
typography traversal or the PDF backend.

This extends the immutable `FontRef`, `Op` and `Batch` contracts in section 10
with page dimensions, successful-capture ownership and ordered inspection. It
does not introduce rewriting, output placement or a public mutable recorder.

### 12.1 Minimal API

The declarations below summarize the implemented signatures; private fields and
method bodies are omitted:

```go
package print

import "context"

// Page is a complete, immutable logical print page.
// Its zero value is invalid; copies may share private immutable storage.
type Page struct {
    // Private representation.
}

// CapturePage invokes paint synchronously with a temporary capture target.
// It returns a valid page only after paint and all submissions succeed.
func CapturePage(
    ctx context.Context,
    widthBP, heightBP float64,
    paint func(Target) error,
) (Page, error)

// Valid reports successful construction, not backend compatibility.
func (p Page) Valid() bool

// Size returns the page dimensions in big points.
// An invalid page returns zero dimensions.
func (p Page) Size() (widthBP, heightBP float64)

// Walk visits immutable operations in established painting order.
// It stops at the first visitor error and preserves that error.
func (p Page) Walk(visit func(Op) error) error
```

An opaque value follows the existing `FontRef`, `Op` and `Batch` approach. The
scoped function avoids a public mutable recorder with separate `Finish`, `Abort`
and reuse rules. A successfully captured page with no operations is a valid blank
page, distinct from the invalid zero value.

### 12.2 Wiring and completeness

A caller connects the same neutral adapters to the temporary target. The demo
uses this path. This usage fragment assumes the existing selected page, context
and glyph orderer, with `pgprint`, `typrint` and `paintty` naming the
pagelayout decoration adapter, typography adapter and pagelayout typography
bridge respectively:

```go
info := selectedPage.Info()

captured, err := print.CapturePage(
    ctx,
    .75*float64(info.Width),
    .75*float64(info.Height),
    func(target print.Target) error {
        return paintty.WalkPage(
            ctx,
            selectedPage,
            orderer,
            pgprint.Decorations(target),
            typrint.FragmentGlyphs(target),
        )
    },
)
if err != nil {
    return err
}

// captured can now be retained or inspected independently of layout.
// PDF page creation and submission can happen later.
```

The caller converts page dimensions from CSS pixels to big points once. The
adapters continue supplying resolved page-local coordinates with a top-left
origin and downward Y. Capture adds no translation, scaling, clipping or ordering.
Positions outside the page remain valid; the dimensions do not imply an ink-bounds
check or implicit clip.

"Complete" means the entire supplied paint traversal finished successfully.
Capture cannot detect a producer that deliberately omits material. Using the
existing `WalkPage` supplies that completeness obligation, including frame
decoration, continued boxes and atomic interiors.

Capture preserves submission order and operation order within each batch. Parent
glyphs, atomic decoration/interior glyphs and subsequent parent glyphs retain
their existing interleaving. Atomic entry is already complete when the page is
published; capture retains neither anchors nor selected-box associations and adds
no atomic translation. Khipu/typography remain authoritative for paragraph
painting, style spans, clusters and glyph order.

Every submitted operation remains inspectable, including transparent paint,
empty glyph runs and zero-area fills. Paint roles, font references, colors and
exact glyph records remain intact. Capture does not discard no-ink material that
could later be inspected or recolored.

### 12.3 Ownership and lifetime

| Boundary | Contract |
| --- | --- |
| During capture | The producer keeps selected pages, fragment results and borrowed font services usable under their existing contracts. Calls to the supplied target are synchronous and serial. |
| After success | The page retains immutable operations and their resources. It retains no selected boxes, fragment results, font services, producer callback or PDF objects. |
| Fonts | Existing `FontRef` values retain exact resource bytes, physical em size and captured conversion. Immutable resource bytes and drawing payloads may be shared; capture performs no discovery, font parsing, metrics queries or outline extraction. |
| Inspection | `Walk` passes immutable `Op` values that visitors may retain. Accessors expose no shared mutable storage. Walking or retaining a page does not consume it. |
| Concurrent use | Successfully captured pages and operations may be inspected concurrently. Callers synchronize changes to their own wrapper variables and visitor state; construction remains serial. |
| Resource lifetime | No `Close` is needed under the current in-memory immutable resource contract. Ordinary references keep the captured data alive independently of producer services. |
| Temporary target | It is usable only during the producer callback. After that callback returns, `Submit` fails with `ErrInvalidInput` and cannot change a published page. The producer must not submit asynchronously. |

The page may retain batches or share their immutable payloads privately, but no
specific retention strategy is part of the API. Failed capture releases its
private accumulation without publishing a page. A retained temporary target must
not keep that failed accumulation available as a partially usable result.

### 12.4 Validation and failure guarantees

Capture validates neutral structure, not PDF compatibility. It uses the existing
operation and font-reference contracts: finite geometry, valid operation values,
retained nonempty font resources and positive finite font size/conversion.
Actual font-program validity, GID bounds, scale agreement with the program and
backend format/paint support remain target checks during later output.

| Situation | Guarantee |
| --- | --- |
| Invalid dimensions, nil context or nil producer | Return an invalid page and an error wrapping `ErrInvalidInput`; do not invoke the producer. Dimensions must be positive and finite. |
| Invalid submission | Reject the whole batch before retaining any of it, record the failure and prevent page publication even if the producer ignores the returned error. Include the offending operation's batch index when applicable; never silently discard unknown kinds. |
| Traversal or adapter failure | Discard the private capture and return an invalid page, preserving underlying causes for `errors.Is`/`errors.As`. If submission and producer failures both need reporting, neither cause is lost. |
| Cancellation | Check before invoking the producer, during submissions and before publication. Return no page when cancellation is observed, preserving the context error. Traversal remains responsible for cancellation within its own work. |
| Successful traversal with no operations | Return a valid blank page with the supplied dimensions. |
| Unsupported PDF font or paint | Capture can succeed. For example, a structurally valid CFF-backed run or partial-alpha fill remains capturable even though the current PDF target rejects it. |
| `Walk` visitor failure | Stop immediately and preserve the visitor's error. The captured page remains unchanged and reusable. Invalid pages or nil visitors return `ErrInvalidInput`. |
| Submission after the producer returns | Reject it with `ErrInvalidInput`; a previously returned page remains unchanged. |

Malformed submission values wrap `ErrInvalidInput`; unknown operation kinds wrap
`ErrUnsupported`. Once a submission fails, further submissions during that
callback return the recorded failure and retain no additional drawing. If the
producer already wraps that failure, capture preserves its context without
duplicating the cause; independent producer and cancellation errors are preserved
as well. Producer panics propagate while the target is expired and its private
construction state is released.

Earlier accepted batches are private construction material until the entire
capture succeeds. A later error prevents publication of all of that material as
a page. Capture does not register PDF resources, create PDF pages or emit output.

These guarantees concern publication of the captured page. They do not roll back
arbitrary side effects inside the producer callback or establish whole-page
transactions for later PDF playback. The current PDF guarantee remains
complete-batch validation. Section 13 implements replay as one complete-page batch,
with explicit cancellation and failure rules. Successful capture alone is not a
promise that every backend can render the page.

### 12.5 Representation and scope remain open

`Walk` exposes established operation order, not storage structure. Adapter batch
boundaries remain submission details, with no promised page grouping or identity.
No batch accessor, public operation slice or page builder is required by this
API. The signature does not choose between flat, nested, persistent or
other private representations. Future scoped graphics would need their own
inspection and validity contracts rather than inheriting a design accidentally
from capture.

This implementation adds only page dimensions, complete capture publication,
retained ownership and ordered inspection of the current drawing vocabulary.
Section 13 adds single-batch replay and section 14 adds rewriting. Other playback
policies, transforms, clipping, sheet composition, font-substitution
attribution and scripting remain separate work. Semantic text remains deferred;
display-list representation remains open. The demo captures each complete page
before creating its PDF destination and replaying it, preserving the existing
traversal and paragraph painting rules.

## 13. Captured-page replay

**Status: implemented and used by the demo, after capture and optional rewriting.**
[`ReplayPage`](../print/replay.go) submits an entire captured page as one batch
through the existing `Target` interface. This gives replay a complete-page
validation boundary without adding a target interface, replay options or public
batch accessor.

### 13.1 Minimal API

The declaration below summarizes the implemented signature; its body is omitted:

```go
package print

import "context"

// ReplayPage submits all page operations, in their established order,
// through exactly one synchronous target.Submit call.
//
// Invalid arguments, preparation errors or cancellation observed before
// submission produce no target call. Target errors preserve their causes.
// Replay never consumes or modifies page, and never retries submission.
func ReplayPage(ctx context.Context, page Page, target Target) error
```

Replay uses already captured drawing values. It performs no layout, shaping,
glyph ordering, font discovery, font parsing, outline extraction or backend
resource registration itself. Font-program validation and output resource
registration remain target responsibilities.

### 13.2 Batch boundaries and painting order

The batch contract is:

- Preserve the exact operation sequence exposed by `Page.Walk`, including
  transparent paint, empty runs and zero-area fills.
- Deliver the whole sequence in one submission batch. Captured pages expose no
  original adapter submission boundaries, and replay does not reconstruct them.
- Submit one empty batch for a valid blank page. The target can still reject an
  unusable destination even though the batch contributes no drawing.
- Perform no filtering, merging, glyph reordering, translation or scaling.
  Paragraph painting and atomic-interior interleaving remain unchanged.

The page becomes a validation unit for this replay call. A batch does not thereby
become a graphics group or prescribe how the captured page stores operations.
Under this contract, a target's offending batch-operation index also identifies
the corresponding operation in the page's `Walk` order.

One batch allows a late unsupported font or paint value to be rejected before
any drawing from this replay is committed. Splitting replay into smaller batches
would allow earlier submissions to succeed before that rejection. Chunked replay
and batching options therefore remain outside this API. `ReplayPage` never
silently splits the page and weakens its validation boundary.

The tradeoff is complete-page batch preparation and target preflight rather than
incremental submission. Immutable payloads and font resources can remain shared;
the API does not require deep copies or a particular private storage strategy.

### 13.3 Destination ownership and PDF wiring

The caller creates the destination and owns its dimensions and serialization.
For an already valid captured page and an existing PDF document, the
usage is:

```go
width, height := captured.Size()

destination, err := document.AddPage(width, height)
if err != nil {
    return err
}

if err := print.ReplayPage(ctx, captured, destination); err != nil {
    return err
}

// Serialize the document after the application's complete output succeeds.
```

`Target` exposes no surface dimensions, so replay cannot verify that a destination
matches the captured page. It neither resizes the destination nor clips drawing
to page bounds. Coordinates remain page-local big points with a top-left origin
and downward Y, with no extra CSS conversion or page placement.

Ownership follows the existing immutable contracts:

- Replay borrows the page during the call. It may share immutable operation
  payloads and `FontRef` resources with the submission batch.
- The target may retain that immutable batch safely, independently of the
  caller's page wrapper or producer services.
- Neither the page nor its operations are consumed or modified. The same page
  remains available for repeated output or another backend, including after a
  failed replay.
- Replay retains no target after returning. Each target follows its own serial
  use requirements; immutable page sharing does not make a target concurrent.

### 13.4 Validation, cancellation and failures

| Situation | Guarantee |
| --- | --- |
| Invalid page, nil context, or nil/typed-nil target | Return an error wrapping `ErrInvalidInput`; make no target call. |
| Batch preparation fails | Make no target call, preserve the cause and leave the page unchanged. |
| Cancellation observed before submission | Return the context error; make no target call. Check before preparation, during preparation and immediately before submission. |
| Target rejects the batch during validation | Preserve the target error, including `ErrUnsupported` or `ErrInvalidInput`. Under the existing target contract, none of this replay's drawing or published resource changes are committed; previously accepted state remains unchanged. |
| Target fails during emission or I/O | Preserve its error. Partial effects follow that target's documented policy; replay adds no rollback or automatic retry. |
| Target succeeds | Return `nil`; the source page remains reusable. |

All underlying causes remain available through `errors.Is` and `errors.As`.
Successful neutral capture is not proof of backend acceptance: the replay batch
may still contain unsupported font programs or paint values.

Cancellation after submission starts has a deliberate boundary. `Target.Submit`
has no context parameter, so replay cannot interrupt it. Once called, its result
is authoritative. If submission succeeds while the context becomes canceled,
replay returns success rather than reporting cancellation after drawing was
committed. There is no post-submission cancellation check. If the target itself
returns a cancellation error, replay preserves it under that target's documented
failure policy.

The current [PDF target](../pdf/target.go) preflights the complete batch before
changing drawing streams, document-local font bindings or glyph usage. With this
replay policy, that preflight covers the complete captured page. Its subsequent
emission uses non-failing in-memory calls; serialization remains a separate
operation with its own I/O failure policy.

Replay does not undo an earlier `Document.AddPage` call or alter previously
accepted drawing. A rejected replay leaves any destination page object already
created by the caller in place. Source-page immutability does not make retrying
an arbitrary target safe after a partial emission failure; the caller follows
the target's retry/discard policy.

### 13.5 Representation and scope remain open

The one-batch submission policy is the boundary decision implemented here.
It does not prescribe page storage, a flat or nested display list, public
operation grouping or graphics-state structure. Future scoped graphics need
their own contracts; they must not inherit a representation from this initial
replay helper.

Rewriting is implemented in section 14. Chunked replay, transforms, clipping and
sheet composition remain separate work. Existing paragraph painting rules are preserved.
Semantic text remains deferred and display-list representation remains open.
The demo exercises replay for embedded and file-based examples, optionally applying
`Rewrite` first. Its errors distinguish capture, rewrite, PDF destination creation and replay
by page number. Capture preserves traversal causes; PDF rejection during replay
reports an operation index in the complete page's sequence. No partial PDF bytes
are published, including when a later page fails after earlier pages replayed.

## 14. Captured-page rewriting

**Status: implemented and optionally used by both demo examples.**
[`Rewrite`](../print/rewrite.go) constructs a new immutable page by transforming
the operations of an existing captured page. Each source operation can emit zero, one or multiple
operations, supporting keep, replace, delete and insert without a public mutable
builder or separate edit objects. The source remains unchanged on every path.

This follows the original proposal's `Emit`/`Transform` model, adding a context
parameter to match capture and replay. It operates on completed drawing values;
it does not revisit layout, CSS paint traversal or paragraph shaping.

### 14.1 Minimal API

The declarations below summarize the implemented API; bodies are omitted:

```go
package print

import "context"

// Emit appends an immutable operation to the prospective result.
// It is valid only during the current Transform invocation.
type Emit func(Op) error

// Transform handles one source operation.
// Returning nil accepts the operations emitted during this invocation,
// provided every emission succeeded. Publication awaits the entire rewrite.
type Transform func(op Op, emit Emit) error

// Rewrite constructs a new page with src's dimensions.
// Failure returns an invalid Page; src is always unchanged.
func Rewrite(ctx context.Context, src Page, transform Transform) (Page, error)
```

The callback expresses each action through emission:

| Action | Callback behavior |
| --- | --- |
| Keep | `return emit(op)` |
| Replace | Construct a replacement and emit it instead of `op`, returning construction or emission errors. |
| Delete | Return `nil` without emitting. |
| Insert | Emit additional operations before or after emitting `op`, propagating each error. |

For example, with a valid `original` page, context `ctx` and chosen `color.NRGBA`
value `ink`, a caller can suppress box backgrounds and recolor text:

```go
revised, err := print.Rewrite(ctx, original,
    func(op print.Op, emit print.Emit) error {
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
```

`WithColor` preserves the run's font reference, glyph positions and glyph order.
An insertion uses the same callback: emit a separately constructed operation,
then emit the original, or reverse those calls to insert after it. Emitting the
same operation more than once deliberately duplicates its drawing at the same
coordinates; rewrite supplies no automatic placement.

### 14.2 Ordering, dimensions and paragraph painting

The ordering contract is:

- Visit source operations once, synchronously and serially, in `Page.Walk` order.
- Append emissions in callback order and in the order of calls within each
  callback. Emitted operations are not recursively transformed in this pass.
- Preserve every kept operation, including transparent paint, empty glyph runs
  and zero-area fills. Perform no implicit filtering or merging.
- Preserve page dimensions and the existing big-point, top-left, downward-Y
  coordinate convention. Replacement and inserted operations use those same
  page-local coordinates. There is no implicit translation, scaling, clipping or
  layout, and drawing need not lie within page bounds.
- Deleting every source operation produces a valid blank page with the original
  dimensions. A successful result may be passed to another rewrite explicitly.

Khipu/typography remain authoritative for style spans, clusters, glyph selection
and horizontal ordering. Rewrite does not reconstruct these decisions or inspect
source elements. Kept operations preserve the established paragraph/atomic
interleaving; any deliberate deletion, replacement or insertion is the caller's
print policy. Atomic composition and CSS box traversal remain upstream.

A blank source invokes no transform, so this minimal API cannot insert into an
initially blank page. `CapturePage` already supports constructing such a page.
Before/after-page hooks remain deferred until a caller needs them; no sentinel
operation is introduced to represent page boundaries.

### 14.3 Ownership and lifetime

| Boundary | Contract |
| --- | --- |
| Source page | Borrowed, never consumed or modified. It remains usable after success, callback failure, validation failure or cancellation. |
| Operations | Input and emitted `Op` values are immutable and may be retained independently. Accessors expose no shared mutable storage. Existing constructors continue to copy caller-owned mutable inputs. |
| Result | Retains only immutable drawing values and resources. It retains no transform, context, selected boxes, fragment results, live font services or backend bindings. |
| Fonts and payloads | Unchanged geometry, glyph records and `FontRef` resources may be shared between source and result. Exact font bytes, physical em size and captured conversion remain available without producer services. No deep-copy strategy is prescribed. |
| Emitter | Valid only during its particular transform invocation, with synchronous serial calls. It expires when that callback returns, including on failure or panic. Later calls wrap `ErrInvalidInput` and cannot change the accumulation or a published page, even during another callback. |
| Concurrent use | Immutable pages may be inspected or rewritten concurrently. Each rewrite invokes its callback serially; callers synchronize their own wrapper variables and mutable callback state. |
| Resource lifetime | Ordinary references retain immutable resources; no `Close` is needed under the current contract. The result remains usable independently of the source wrapper. |

Accepted emissions remain private until the entire rewrite succeeds. On failure,
private construction state is released without publishing a partial page.
Retaining an expired emitter must not keep that accumulation available as a
partially usable result. Rewrite retains no callback or backend target after it
returns.

### 14.4 Validation, cancellation and failures

The guarantee is **all-or-nothing publication of the new page**. Every error
returns `Page{}`; the source remains unchanged. Rewrite performs neutral
validation using the existing operation and `FontRef` contracts, not backend
capability checks. Constructor-established payload invariants need not be
recomputed through font parsing or shaping.

| Situation | Guarantee |
| --- | --- |
| Nil context, invalid source or nil transform | Return an error wrapping `ErrInvalidInput`; invoke no callback. |
| Invalid emission | Reject the operation before accepting it and remember the first failure, even if the callback ignores the returned error. Malformed values wrap `ErrInvalidInput`; unknown kinds wrap `ErrUnsupported` rather than being silently discarded. |
| Further emission after a failure | During the active callback, return the recorded failure and accept no additional drawing. After that callback returns, invoke no further source callbacks. |
| Transform returns an error | Discard the complete prospective result, including emissions from earlier successful callbacks. Preserve the callback's cause. |
| Cancellation | Check before traversal, between callbacks, during emission and before publication. Observed cancellation prevents publication and preserves the context error. Callback code cannot be forcibly interrupted and remains responsible for cancellation within its own work. |
| Transform or emission panic | Propagate the panic, expire emitters and release private construction state. |
| Successful rewrite with no emissions | Publish a valid blank page with the source dimensions. |
| Emission through an expired emitter | Return `ErrInvalidInput` without changing any page or construction state. A late call cannot retroactively invalidate a published result. |

Errors preserve underlying causes for `errors.Is` and `errors.As`, with the
zero-based source-operation index and, for emission failures, the zero-based
emission index within that callback where applicable. Independent callback,
emission and cancellation causes are preserved without duplicating a recorded
failure already wrapped by the callback. An ignored emission failure still
prevents publication.

Construction errors occurring before `emit` must be returned by the callback.
Rewrite cannot detect an ignored constructor error, an intentionally omitted
operation or arbitrary callback side effects. Its publication guarantee does not
roll back those side effects. Output dimensions and neutral drawing validity are
checked without registering backend resources or producing output.

### 14.5 Replay, backend acceptance and scope

Successful rewriting establishes a valid neutral page, not compatibility with a
particular target. It performs no font discovery, font-program parsing, outline
extraction, GID-bound checks or PDF registration. For example, a replacement run
can have a structurally valid `FontRef` that the PDF target later rejects.

`ReplayPage` submits the rewritten page through its existing contract:
exactly one complete-page batch, including an empty batch for a blank result.
Original adapter batch boundaries are not restored or exposed. Target validation
can reject the entire rewritten page before drawing or published resource
changes; emission and I/O failures retain the target's existing partial-effect
policy. Rewrite adds no output rollback or automatic retry.

The API defines observable transformation order and immutable ownership. It
does not expose a public operation slice, prescribe private storage, or choose a
flat or nested display list. Future scoped graphics and group-aware rewriting
need their own validity and inspection contracts. Page-boundary hooks, placement
transforms, clipping, sheet composition, font-substitution attribution and
scripting remain separate work.

Semantic text remains deferred and display-list representation remains open.
The capture/replay APIs remain unchanged. The demo now offers
`-suppress-backgrounds` and `-text-color '#204060'` independently or together,
using a single rewrite pass after capture and before PDF destination creation.
The first removes page/frame/box background fills while retaining borders; the
second replaces glyph-run paint without changing fonts, glyph records or order.
The CLI accepts opaque `#RRGGBB`; library callers can supply NRGBA, with backend
alpha support still checked during replay. Both embedded and file-based examples
retain their default output when the options are omitted. Errors publish no
partial PDF bytes, including when a later page fails.

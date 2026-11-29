# `docrender`: Print-Ready Page Extension API

**Design proposal and implementation handoff**  
**Status:** Exploratory; guiding architecture agreed, concrete display-list representation still open  
**Date:** 2026-11-29  
**Audience:** Implementers of `docrender`, Go API designers, and future extension-language authors

---

## Executive summary

`docrender` should expose an **extension point operating on print-ready pages**: pages whose layout, pagination, CSS paint ordering, glyph selection, glyph positioning, and graphical geometry are finished. An extension consumes the final *painting material*, not HTML nodes, boxes, CSS declarations, paragraph fragments, or shaping input.

The extension can:

1. **Collect, duplicate, reorder, scale, and place entire pages** onto physical output pages or sheets.
2. **Inspect and rewrite painting operations**, including replacing their attributes, inserting additional operations, or discarding selected operations.
3. **Ship the resulting physical pages** to a backend such as PDF (initially via Folio).

These are two granularities of manipulation—whole pages and individual paint operations—of the **same print-ready material**, not two distinct extension systems.

The proposed initial API centers on `print.Page`, `print.Op`, `print.Rewrite`, `print.Placement`, `print.Sheet`, and `print.Sink`. The names and Go signatures are illustrative rather than finalized.

**Important boundary:** A separate, more general extension mechanism will operate earlier in the layout/pagination process, perhaps taking inspiration from Typst. That extension mechanism is **out of scope here**. Nothing in the print API may re-run, reopen, or reinterpret layout.

**Intentionally undecided:** Whether the recorded paint material is represented internally as a flat display list, hierarchical/groups of operations, an instruction stream with balanced state, a persistent tree, or a hybrid. The print API must allow this decision to be postponed.

---

## 1. Motivation

### 1.1 The TeX output-routine analogy

TeX's output routine receives a completed page box (`\box255`) before it is shipped out. It gives macros a last opportunity to arrange or augment output instead of having the page builder immediately write a page.

A corresponding facility is attractive for `docrender`, but **at a later and more strictly delimited boundary**:

- TeX's output routine can participate in page-building behavior.
- `docrender`'s proposed **print routine** receives already-painted, print-ready material.
- The user has had other opportunities to influence layout, pagination, and box ordering before reaching this point.
- The print routine must not need to understand or inspect the original box tree.

The public contract should feel as though the engine is saying:

> “Here is a complete page description. You may retain it, inspect or rewrite its painting instructions, compose it with other pages, or send it to the output backend. No layout decisions remain.”

### 1.2 Three motivating use cases

| Use case | Manipulation at the print boundary | What it must *not* require |
|---|---|---|
| Booklet / N-up output | Buffer logical print pages; reorder, scale, rotate, and place them on physical sheets | Re-run pagination or read source boxes |
| Highlight substituted fonts | Find glyph runs marked as having a substituted font; paint those runs red | Re-resolve font fallback or reshape text |
| Suppress shaded areas | Omit chosen rectangle-fill operations; optionally retain other paint operations | Inspect CSS backgrounds or reconstruct layout semantics |

The examples have a common denominator: each is a transformation of **completed printable instructions**. Hence a general page-and-operation API should serve them all.

### 1.3 Why expose print material rather than renderer callbacks?

A callback tied to `pagelayout/paint` or a PDF-specific paint method would give the extension too much implementation knowledge. A PDF-only hook would also prevent reusing the logic for another fixed-layout backend.

A print-ready page abstraction instead offers:

- A stable point in the pipeline to retain output pages for later use.
- A backend-neutral representation of the graphics to be drawn.
- A straightforward way to transform output without changing layout.
- Inspection, diagnostics, output filters, imposition, and proofing via the same vocabulary.
- A natural boundary for a future scripting language without committing the core to Starlark, Tengo, or anything else.

---

## 2. Position in the overall architecture

The existing/typesetter-side path is conceptually:

```text
Semantic HTML + CSS + resources
           |
           v
Layout / text shaping / line breaking
           |
           v
Pagination into fixed-size page-template frames
           |
           v
Selected page fragments with final positions
           |
           v
CSS-aware painting traversal (final paint order)
           |
           v
PRINT-READY PAGE(S)  <==== print extension boundary
           |
           |  - buffer / reorder / duplicate
           |  - rewrite / filter / insert paint operations
           |  - place pages on physical sheets
           v
PHYSICAL OUTPUT PAGE(S) / SHEET(S)
           |
           v
PDF backend (Folio content + document + core)
           |
           v
PDF file
```

A *logical print page* is the completed painting result for one page delivered by the paginator/painter. A *physical output page* or *sheet side* is an output surface onto which one or more logical pages are placed. In a PDF, each output page will normally become a PDF page. Physical printing may arrange those pages onto paper with additional device-specific settings.

**There is no arrow back to pagination.** A print extension is not a second layout engine.

### 2.1 Responsibilities by layer

| Layer | Owns | Does not own |
|---|---|---|
| Layout and pagination | Used CSS values, shapes, glyph advances, fragment placement, page-frame selection | PDF operator syntax |
| CSS painter | CSS painting order, backgrounds/borders converted to graphics, clipping, stacking behavior | Physical output-page order |
| Print-ready API | Immutable pages, paint operations and metadata, operation rewrite, page placement/composition | CSS property interpretation or glyph shaping |
| Output routine / extension | Policy decisions, filtering, insertion, page collection, imposition, when to ship | Structural re-layout |
| Backend | Convert printable operations to output format, register fonts/images and serialize | Reordering source boxes or repeating CSS layout |

### 2.2 Relationship to the earlier `SelectedBox` work

A selected page or fragment view is appropriate *while determining what to paint*. It is not the public input to this print extension. Even if `print.Page` initially wraps some internal selected-page or paint data, that fact must remain private.

A print consumer sees resolved graphics and optional **provenance metadata**. It does not encounter `SelectedBox`, paragraph occurrences, `RelativeTo`, page frames, CSS boxes, or line-breaking structures. Fragment-specific geometry and CSS paint ordering are already incorporated into the result.

---

## 3. Core abstractions

### 3.1 `Page`: immutable, ordered print material

A page has a definite size and a way to inspect its painting operations in their established order.

Illustrative Go interface:

```go
package print

type Page interface {
    Size() Size
    Walk(func(Op) error) error
}
```

The public `Walk` method describes **inspection order**, not an invitation to visit and change a box tree. It visits the already-resolved print sequence. The implementation could use arrays, a persistent sequence, nested groups, or something else underneath.

A `Page` should be:

- **Immutable to consumers.** Changing a page means creating a transformed page.
- **Retainable.** An extension may hold a page until the end of the document.
- **Replayable.** The same page may be placed more than once or rendered through different backends.
- **Self-contained in ownership terms.** It retains or safely references the data and resources necessary for later output.
- **Backend-independent.** It should not expose Folio or PDF object types.

The term *self-contained* need not imply deep-copying large glyph arrays or image/font binaries. Stable, shared, read-only references are preferred where possible.

### 3.2 `Op`: one printable instruction

```go
type Op interface {
    Kind() OpKind
}
```

An operation represents an instruction that is already printable, such as a rectangle fill or glyph run, not an instruction to re-evaluate CSS. Candidate operation families include:

| Family | Candidate operations | Typical data |
|---|---|---|
| Paths / geometry | `FillRect`, `FillPath`, `StrokePath` | Geometry, fill/stroke style, paint rule |
| Text | `DrawGlyphRun` | Selected font, glyph IDs, final positions, color, Unicode metadata |
| Images | `DrawImage` | Image reference, destination geometry, transform |
| Graphics state | `PushState`, `PopState`, `Transform`, `Clip` | Matrix, clip, stack boundaries |
| Compositing | `BeginGroup`, `EndGroup` | Isolation, opacity, blend configuration |
| Semantic output metadata | Text association/marked-content metadata | Text extraction and accessibility relationships |

**These names are candidate concepts, not a commitment to a specific display-list structure.** In particular, groups and state might ultimately be hierarchical rather than independent top-level operations.

### 3.3 Prefer self-contained drawing instructions

For transformation safety, `DrawGlyphRun` should normally know its color; `FillRect` should know its fill; `StrokePath` should know its stroke style. This is preferable to requiring a user to infer all those values from unrelated earlier `SetColor`-style commands.

Some state necessarily remains contextual: clipping paths, transforms, and transparency groups may affect multiple drawing instructions. The API must make those contexts reliable and not casually editable into invalid sequences.

### 3.4 Paint provenance: optional metadata, not boxes

Certain print decisions require information that is no longer visible in geometry alone. Example: two visually identical glyph runs may differ only because one uses a substituted font.

The painter should carry forward *minimal provenance* where required:

```go
// Purely illustrative, not the final public type.
type Provenance struct {
    FontSubstituted bool
    Role            PaintRole
    Source          SourceID // Optional diagnostic reference.
}
```

Typical roles could distinguish text, page/background fills, box shading, decorative borders, and images. A role is descriptive metadata; it must **not** cause the print extension to re-enter CSS analysis.

For font substitution, attribution should be precise enough that a run can be colored without recoloring adjacent normal-font glyphs. This may require splitting runs or retaining per-glyph provenance.

Extensible metadata may be useful, but avoid placing arbitrary unvalidated data on every glyph or making the print API depend on internal layout types.

---

## 4. The central operation-rewriting API

The simplest useful model is an operation transformer that receives an operation and emits **zero, one, or multiple** replacement operations.

```go
package print

type Emit func(Op) error

type Transform func(op Op, emit Emit) error

// Returns a new page; the input page is unchanged.
func Rewrite(src Page, transform Transform) (Page, error)
```

Semantics:

- **Keep:** emit the incoming operation unchanged.
- **Replace:** emit a modified or different operation.
- **Delete:** emit nothing.
- **Insert:** emit extra operations before or after the original.
- **Chain:** feed the result into another rewrite pass.

Illustrative core algorithm, abstracting away ownership, grouping, and error validation:

```go
func Rewrite(src Page, transform Transform) (Page, error) {
    b := newPageBuilder(src.Size()) // Conceptual builder.
    err := src.Walk(func(op Op) error {
        return transform(op, b.Emit)
    })
    if err != nil {
        return nil, err
    }
    return b.BuildValidated() // Ensures printable output.
}
```

This is deliberately *not* a proposed production implementation: it omits stack/group rules, resource accounting, provenance propagation, and optimization. Those requirements appear below.

### 4.1 Why a rewrite is better than mutating a page

- It preserves a known-good original.
- Multiple print policies can run on the same logical page.
- Imposition can reuse identical page references safely.
- Tests can compare source and rewritten output.
- The engine can share unchanged operation data rather than copying all graphics.
- Errors in a transformation can be reported before a PDF file is finalized.

### 4.2 Value versus pointer semantics

The following examples treat `DrawGlyphRun` and `FillRect` as **value operations**. Copying an operation value permits changing scalar attributes such as `Color` without changing the source. However, a slice field such as `Glyphs []Glyph` still shares its backing array: the implementation must enforce read-only data, copy-on-write, or private accessors.

For a scripting API, immutable wrapper objects and explicit `with_*` methods may make these semantics much easier to guarantee.

---

## 5. Example 1: highlight substituted fonts in red

### Requirement

The user wants to see precisely which text was printed with fallback/replacement fonts. All glyph IDs, font selection, widths, layout positions, line breaks, and paint order remain unchanged. Only the ink color changes.

**Precondition:** The typesetter/painter has retained the fact that a font was substituted. It is not possible to infer this reliably from glyph IDs alone.

### Proposed operation and transform

```go
// Illustration of the public *concepts*.
type DrawGlyphRun struct {
    Font            FontRef
    Glyphs          []PositionedGlyph
    Color           Color
    OriginalText    string // Or richer cluster metadata.
    FontSubstituted bool
}

func HighlightFallback(op Op, emit Emit) error {
    run, ok := op.(DrawGlyphRun)
    if !ok || !run.FontSubstituted {
        return emit(op)
    }

    run.Color = RGB(1, 0, 0) // Proposed helper.
    return emit(run)
}
```

The transformation is not a re-shaping action. It changes no geometry and should not change `/ActualText` or other text-extraction information.

### Granularity considerations

- A single source word might be split across multiple fonts. The operation boundaries or metadata must permit highlighting only substituted glyphs.
- Some output may use glyph paths rather than text operators. If so, provenance must survive that conversion if diagnostic coloring is desired.
- It may be useful to distinguish *requested family unavailable*, *missing glyph fallback*, and *synthetic style* rather than one Boolean, but a Boolean suffices for the first prototype.

### Expected effect

```text
Before: DrawGlyphRun(FontA, black, substituted=false)
        DrawGlyphRun(FontB, black, substituted=true)

After:  DrawGlyphRun(FontA, black, substituted=false)
        DrawGlyphRun(FontB, red,   substituted=true)
```

---

## 6. Example 2: suppress shaded areas / rectangle fills

### Requirement

The user wants a simplified black-and-white or ink-saving output, with certain shaded areas suppressed.

At the broadest level, the extension can simply discard `FillRect` operations:

```go
func SuppressRectangleFills(op Op, emit Emit) error {
    if _, ok := op.(FillRect); ok {
        return nil // No operation emitted: the fill disappears.
    }
    return emit(op)
}
```

This precisely demonstrates the **filtering** aspect of the API, but suppresses *all* rectangle fills, including a white page background, if represented by such an operation. That may be acceptable for some output jobs but is often too indiscriminate.

### Selective suppression using print metadata

If paint roles are retained, the filter can distinguish shading from essential fills:

```go
func SuppressShading(op Op, emit Emit) error {
    fill, ok := op.(FillRect)
    if ok && fill.Role == RoleShading {
        return nil
    }
    return emit(op)
}
```

Roles are **paint-level metadata**. They must be decided before the page reaches the print extension, not by inspecting CSS rules afterward.

### Black-and-white is not the same as suppressing fills

The phrase “black-and-white output” can mean at least three different jobs:

1. Convert colored paint to grayscale.
2. Convert paint to strictly black or white using a threshold/dither policy.
3. Suppress selected categories of paint altogether.

The print API can support all three through operation rewriting, but the output policy must distinguish them. Images and gradients are separate cases; removing `FillRect` does not automatically make a PDF monochrome.

### Structural safety

Skipping a drawable `FillRect` is normally harmless. Skipping a `PushState`, `Clip`, or `BeginGroup` operation may invalidate the subsequent sequence. `Rewrite` should restrict or validate such edits; see §9.

---

## 7. Example 3: collect and impose pages for booklet printing

### Requirement

An extension retains several completed pages, reorders them, and puts them at scaled positions on a larger output page. It must not move any glyph within the original logical page or change a line break.

### Logical page versus physical output sheet

- **Logical print page:** one finished page description delivered by the painter.
- **Physical output page / sheet side:** one output surface with one or more logical pages placed onto it.
- **Placement:** a reference to a logical print page plus a transformation and possibly a clip.

A tentative API is:

```go
package print

type Placement struct {
    Page      Page
    Transform Affine
    Clip      *Rect // Optional, in the chosen documented coordinate space.
}

type Sheet struct {
    Size       Size
    Placements []Placement
}

type Sink interface {
    Ship(ctx context.Context, sheet Sheet) error
}
```

`Affine`, `Size`, and `Rect` are backend-neutral types. The concrete units and coordinate conventions must be documented. At this stage, a `Sheet` is a *PDF output page* when the sink is a PDF backend; it is not necessarily a device's two-sided paper sheet object.

### Example: four-page booklet signature

For a conventional left-to-right four-page booklet printed two-up and duplexed, a common imposition is:

```text
Logical pages in reading order: 1  2  3  4

Physical output page 1 (front):  [4 | 1]
Physical output page 2 (back):   [2 | 3]
```

Actual reverse-side orientation depends on duplex/printer and binding settings. **Four-page booklet imposition is different from “four pages on one side” (4-up)**; the API should support both without conflating them.

Conceptually:

```go
func ImposeFour(p1, p2, p3, p4 Page, paper Size) (Sheet, Sheet) {
    left, right := TwoUpPlacements(paper) // Proposed geometry helper.

    front := Sheet{Size: paper, Placements: []Placement{
        {Page: p4, Transform: left},
        {Page: p1, Transform: right},
    }}
    back := Sheet{Size: paper, Placements: []Placement{
        {Page: p2, Transform: left},
        {Page: p3, Transform: right},
    }}
    return front, back
}
```

`TwoUpPlacements` is a conceptual helper; real imposition also needs margin, bleed, crop, rotation, scaling, and perhaps duplex direction options.

### Buffered output-routine lifecycle

It should be possible for an extension to accept pages **without immediately emitting a sheet**. A streaming contract could be:

```go
type Routine interface {
    Accept(ctx context.Context, page Page, sink Sink) error
    Finish(ctx context.Context, sink Sink) error
}
```

- A default routine ships every logical page in a full-size, identity-transformed placement.
- A booklet routine buffers pages and emits rearranged sheets after collecting a signature or at `Finish`.
- A job requiring the total number of pages may retain all pages until the end, or use a preflight/finalization phase.

A minimal array-based consumer might simply do:

```go
var collected []Page

func collect(p Page) {
    collected = append(collected, p)
}

// Later: reorder and pass compositions to Sink.Ship(...).
```

**Ownership is crucial:** buffering must remain safe after `Accept` returns. An implementation cannot hand out borrowed fragment pointers that expire when the paginator advances.

---

## 8. Composition and rewriting are one coherent print system

A complete routine might:

1. Receive completed logical pages.
2. Rewrite each page to highlight substituted glyphs.
3. Rewrite again to suppress selected background fills.
4. Buffer the resulting immutable pages.
5. Create imposed physical output pages from placements.
6. Ship those physical output pages to the backend.

Conceptually:

```go
func PrepareProofPage(p Page) (Page, error) {
    highlighted, err := Rewrite(p, HighlightFallback)
    if err != nil {
        return nil, err
    }
    return Rewrite(highlighted, SuppressShading)
}
```

One should also be able to apply a print transformation **per placement**, allowing the same logical page to appear normally in one placement and diagnostically colored in another. Whether a `Placement` carries a rewritten `Page` or an explicit transformation pipeline is an implementation choice, not a requirement for the initial API.

This approach avoids an additional mandatory `PaintPolicy` abstraction. Policy is simply code that rewrites paint operations, though optimized Go-side filters or declarative policies may be useful later for scripting performance.

---

## 9. Structural invariants and print correctness

A paint description is not necessarily a bag of independent draw calls. It may contain nested graphics state, clips, transparency groups, text metadata, and transforms.

For example:

```text
PushState
    Clip(rect)
    FillRect(...)
    DrawGlyphRun(...)
PopState
```

Deleting `FillRect` leaves a meaningful sequence. Deleting `PushState` but not `PopState` does not.

### 9.1 Minimum validity requirements

A rewritten page must:

- Have properly balanced graphics-state save/restore scopes.
- Preserve valid clipping and coordinate context.
- Preserve group/compositing boundaries, unless an API intentionally replaces a complete group.
- Have stable, valid resource references for every emitted operation.
- Keep Unicode/`ActualText` associations synchronized with transformed glyph operations.
- Avoid ambiguous underflow/overflow of the graphics-state or marked-content stacks.
- Produce deterministic painting order for retained/replacement operations.

The engine should validate results and return errors rather than generate subtly corrupt PDF output.

### 9.2 Open representation choices

Two broad strategies remain possible:

**Flat instruction stream:** save/restore, clipping, and groups appear as explicit operations. This is straightforward to serialize and replay, but editing must preserve balanced state; a validator becomes essential.

**Structured/grouped display list:** stateful scopes become nested operation sequences. Some invalid edits become impossible by construction, but the public traversal and rewrite semantics need clear rules for group replacement, recursion, and scope boundaries.

A hybrid is also possible. **This proposal does not choose among them.** What matters is that the public print API can inspect and transform safe units of print material, regardless of the internal representation.

### 9.3 Atomic rewrites and failures

Prefer constructing and validating a new page before publishing it. If a rewrite reports an error, the source page remains intact. A transformation should not leave a half-mutated page that could still be shipped accidentally.

---

## 10. Fonts, Unicode, and resource lifecycle

### 10.1 Font identifiers are not font objects

A print operation should refer to a backend-neutral `FontRef` (or font-instance identity), plus final glyph IDs, positions, color, and text provenance. It must not expose Folio's `font.Face` or `font.EmbeddedFont` directly.

The PDF backend later maps `FontRef` to its PDF font resource, using the previously discussed adapter from `docrender`'s OpenType implementation to **Folio's existing `font.Face` interface**.

The adapter leaves shaping and layout entirely under the control of the typesetter. Folio's remaining useful tasks include PDF font embedding, used-glyph tracking, subsetting, and font-resource construction.

### 10.2 Register glyphs *after* rewriting

Font and image resources should be finalized from the **material that will actually be output**:

```text
Source print page
    -> rewrite / filter / insert
    -> composition of physical output pages
    -> traverse final printable material
    -> collect used fonts / glyphs / images
    -> Folio resource registration and serialization
```

Why this order matters:

- A removed glyph run need not contribute glyphs to a PDF subset.
- An inserted glyph run may reference a font not used elsewhere.
- A page duplicated in an imposed sheet can reuse the same embedded font resource.
- A page that is never shipped need not contribute resources to the PDF.

The PDF adapter may choose lazy registration while emitting operations rather than a separate preflight, provided the resulting resource set is equivalent and finalized before document serialization. Shared Folio font embedding state may require synchronization or sequential emission if pages are processed concurrently.

### 10.3 Text identity must survive printing

As discussed previously, **glyph IDs do not uniquely encode the source Unicode text**. A ligature may represent several code points; one glyph may occur in multiple text contexts.

The print representation should carry sufficient text-cluster/original-text information to produce correct output extraction where possible:

- `/ToUnicode` maps PDF character codes to Unicode sequences.
- `/ActualText` can attach original Unicode text to an emitted glyph sequence when a font-wide CMap cannot fully express the relationship.
- For PDF 1.7 compatibility, Folio can encode `/ActualText` using UTF-16BE with a BOM. The source text may remain UTF-8 in Go.

A simple `OriginalText string` per run may be sufficient for a prototype, but a production implementation may need cluster-level mappings or explicit text spans. Recoloring a glyph run must preserve this metadata. Deleting a run must also delete its associated text-extraction output.

### 10.4 Other resources

Images, masks, gradients, patterns, transparency groups, and color profiles should likewise be referenced symbolically until backend emission. Late resource resolution keeps print rewriting independent of a particular PDF object registry.

---

## 11. Coordinates, scaling, and imposition

A logical print page should have a defined coordinate system and dimensions. Placements then apply transformations without changing the stored coordinates of any operation.

Suggested policies:

- Choose and document a **single print coordinate system** (e.g., CSS-derived units with origin top-left) for the backend-neutral page model.
- Define `Affine` composition order precisely; transformations are notoriously easy to apply in the wrong order.
- Convert to PDF points and PDF's coordinate convention **inside the Folio backend**, not during print rewriting.
- Treat clipping and page boundaries explicitly; an imposed placement may be intentionally cropped.
- Retain numerical precision sufficient for accumulated transforms and glyph positioning.

For example, the PDF adapter can convert standard CSS pixel units to points using `72/96`, and account for its different default Y-axis direction. This is backend work, not print-extension work.

Repeated or scaled placement should be possible without reshaping any glyphs or rebuilding the source page's layout.

---

## 12. Relationship to the Folio backend

Folio remains a promising PDF target because it separates PDF content emission from document assembly:

- `content.Stream` emits drawing/text operators such as `q/Q`, `cm`, path fills and strokes, `BT/Tm/Tj/TJ/ET`, marked content, and XObject invocation.
- `document` assembles pages and PDF resource dictionaries, including shared fonts and images.
- `core` supplies PDF object representations and lower-level serialization primitives.

A possible backend procedure for an output sheet is:

1. Create a Folio PDF page with the sheet's size.
2. Iterate through its placements in order.
3. Save graphics state, apply the placement transform and optional clip.
4. Replay the placed print page's operations through `content.Stream`.
5. Resolve font/image resource references on that PDF page and track used glyphs.
6. Restore graphics state.
7. Complete the Folio document and serialize it.

The previous `font.Face` adapter proposal still applies. Separately, a clean low-level implementation may need small Folio API additions to register embedded fonts independently of text drawing and to initialize/get a writable page content stream. Those were proposed extensions, **not claims about existing Folio methods**.

An important backend optimization is to render a reusable print page as a PDF Form XObject and place it repeatedly, but that is optional. Straightforward replay is adequate for an initial implementation and keeps behavior clear.

The print API itself must not expose PDF resource names (`F1`), Type0 font dictionaries, `/CIDToGIDMap`, or operators such as `Tj` and `TJ`.

---

## 13. Go API sketch: one cohesive proposal

All types in this section are **design placeholders**, not a finalized compile-ready package.

```go
package print

import "context"

// Core geometric and resource types are defined elsewhere in print.
type Size struct{ W, H float64 }
type Rect struct{ X, Y, W, H float64 }
type Affine struct{ A, B, C, D, E, F float64 }

type OpKind uint16

type Op interface {
    Kind() OpKind
}

// Immutable completed logical print page.
type Page interface {
    Size() Size
    Walk(func(Op) error) error
}

// The fundamental operation rewriting interface.
type Emit func(Op) error
type Transform func(op Op, emit Emit) error

// Produces a validated new Page; never mutates src.
func Rewrite(src Page, fn Transform) (Page, error) {
    panic("API sketch: implementation undecided")
}

// Physical page composition.
type Placement struct {
    Page      Page
    Transform Affine
    Clip      *Rect
}

type Sheet struct {
    Size       Size
    Placements []Placement
}

type Sink interface {
    Ship(ctx context.Context, sheet Sheet) error
}

// Optional streaming routine/lifecycle.
type Routine interface {
    Accept(ctx context.Context, page Page, out Sink) error
    Finish(ctx context.Context, out Sink) error
}
```

### Design directions worth considering

- Expose read-only typed accessors and `WithColor`, `WithBrush`, etc. rather than allowing unrestricted mutation of an `Op` value.
- Permit a page-level convenience method or function to chain transforms, without requiring the source `Page` to be writable.
- Consider `context.Context` for expensive rewrites and printing, but do not require a context on every individual operation callback unless it serves a purpose.
- Avoid exporting an interface implemented only by private types if third-party Go callers are expected to author new paint operations; either make extension points explicit or provide builders for supported operations.
- Ensure deterministic resource retention and reclamation when pages are buffered or duplicated.
- Keep the extension-language binding thin: Go is the authoritative behavior and validation layer.

---

## 14. Potential Starlark exposure (secondary design)

The choice of extension language is intentionally **not decided**. Starlark is a strong candidate, but the Go API should be designed and tested first.

A future script might be given immutable page and operation values with safe rewriting methods:

```python
# Conceptual Starlark; not binding syntax committed to implementation.

def recolor_substitutions(op):
    if op.kind == "glyph_run" and op.font_substituted:
        return op.with_color("red")
    if op.kind == "fill_rect" and op.role == "shading":
        return None   # Drop the operation.
    return op

def on_page(page, job):
    job.collect(page.rewrite(recolor_substitutions))

def finish(job):
    for sheet in impose_booklet(job.take_all()):
        job.ship(sheet)
```

The script should not directly access Go font pointers, `SelectedBox` structures, mutable glyph backing arrays, Folio PDF objects, or graphics-state implementation details.

Potential concerns:

- Per-glyph interpreter callbacks can be very expensive; prefer run-level operations and allow efficient Go-side transforms.
- A script can retain arbitrarily many pages unless quotas/limits are imposed. Define buffering limits and cancellation behavior.
- Preserve operation and provenance invariants during conversion from/to script values.
- Keep error messages specific enough for an extension author to diagnose illegal changes.

These are binding concerns; they should not dictate the core representation prematurely.

---

## 15. Non-goals and deliberate exclusions

The following do **not** belong to this print extension point:

- Recomputing font fallback, shaping, advances, kerning, or line breaking.
- Re-running pagination or placing document material in page frames.
- Reinspecting CSS boxes, the DOM, or the selected-fragment tree.
- Deciding CSS painting order or reconstructing stacking contexts.
- Changing the logical reading structure of the original document.
- Acting as a general document-transformation language like XSLT.
- Implementing reflowable EPUB conversion, which should branch earlier from semantic HTML/CSS.

The separate earlier layout/page-generation extension API is intentionally out of scope, even though its existence motivates keeping this print API narrow.

---

## 16. Open questions (intentionally not settled)

1. **Display-list representation.** Flat stream, nested operations, or hybrid? How should `Walk` and `Rewrite` work around scoped state and groups?
2. **Atomicity.** What is the smallest safely replaceable paint unit? Can complex text spans or transparency groups be rewritten atomically?
3. **Metadata.** Which provenance fields deserve first-class API access versus extensible metadata?
4. **Operation types.** What is the minimal command vocabulary that supports the current renderer without becoming a mirror of PDF syntax?
5. **Page identity and ownership.** How are print pages identified, shared, retained, and disposed of across multiple jobs?
6. **Resource availability.** How are fonts, images, and other assets retained while a page is buffered or placed multiple times?
7. **Output units.** Which coordinate convention will be public, and what precision is required?
8. **Text granularity.** Are glyph runs sufficient for all desired annotation and diagnostic workflows, or is explicit cluster-level paint material needed?
9. **Transform composition.** Can a transform target a whole nested group, and how should multiple rewrites compose?
10. **Page composition objects.** Should `Sheet` hold only placements, or also its own paint operations (crop marks, watermarks, registration marks)?
11. **Streaming versus batch.** What output-routine lifecycle offers early shipping without preventing whole-document imposition?
12. **Validation and error contracts.** Can invalid rewrite output be rejected before invoking any backend? What happens on failed `Ship`?
13. **Performance.** How can large immutable pages be cheaply rewritten and replayed without materializing many copies?

These questions should be addressed through small prototypes and tests. The API should not accidentally answer them merely because the first implementation is convenient.

---

## 17. Suggested prototype and acceptance criteria

### Phase 1 — Tiny print page / operation model

Build a page containing a handful of operations: a filled rectangle, a stroked rectangle, and two glyph runs with fixed positions. Use an in-memory implementation of `Page` and a simple `Walk`.

**Accept when:** The page can be inspected deterministically, retained, and replayed without a dependency on CSS or selected boxes.

### Phase 2 — Rewrite and validation

Implement `Rewrite` with keep/replace/delete/insert semantics. Add a validator or a representation that prevents broken graphics-state structure.

**Accept when:** Suppressing a rectangle fill preserves the rest of the output; rewriting a page does not alter its source; errors do not publish partial results.

### Phase 3 — Font substitution diagnostic

Preserve `FontSubstituted` (or richer font provenance) in the glyph-run paint data. Rewrite substituted runs to red without touching geometry or original text.

**Accept when:** Mixed normal/substituted text is colored precisely and extracted text remains unchanged.

### Phase 4 — Page buffering and imposition

Implement `Sheet`, `Placement`, and a basic `Sink`. Build a four-logical-page booklet example that emits `[4|1]`, then `[2|3]` on two physical output pages.

**Accept when:** Reordering and scaling do not mutate any logical page or glyph positions; the same logical page can be placed twice.

### Phase 5 — Folio playback

Adapt the transformed material to Folio's `content.Stream` and document resource management. Use the existing OpenType-to-`font.Face` bridge where appropriate. Finalize font usage from the emitted output, not the pre-rewrite source.

**Accept when:** The resulting PDF shows correct ordering, positioning, clipping, font colors, text extraction, and resource sharing across physical pages.

### Phase 6 — Script binding experiment

Expose an intentionally limited subset of the Go print API through Starlark (or another candidate), beginning with immutable operations and two transformations.

**Accept when:** A script can recolor substituted glyph runs and suppress shading, then collect/ship pages, without knowing any CSS, pagination, or Folio types.

### Test matrix

| Test | Expected result |
|---|---|
| Keep all operations | Visually identical to unmodified output |
| Drop selected fill | Only the intended fill disappears |
| Recolor fallback run | Glyph IDs/positions/text identity unchanged |
| Insert diagnostic mark | Correct order and coordinate context |
| Rewrite malformed state | Clear validation error; source intact |
| Reuse one page twice | Both placements render correctly without modifying source |
| Scale/reorder four pages | Correct physical page ordering and margins |
| Omit glyphs through filter | Unused glyphs may be excluded from PDF subset |
| Preserve ActualText | Copy/paste remains correct after recoloring |
| Delay output until Finish | Buffered page resources remain valid |

---

## 18. Recommendations and design principles

1. **Promote print-ready material to a real public abstraction.** The print API should expose drawing operations, not the structures that produced them.
2. **Treat pages as immutable and retainable.** This is essential for imposition and repeated output.
3. **Use one general operation-rewriting mechanism** with zero/one/many emission, rather than inventing specialized APIs for each coloring or filtering rule.
4. **Model page placement separately from painting details.** It is an operation on complete printable pages, not an invitation to edit the page's glyph positions.
5. **Keep graphics-state and text-metadata invariants intact.** Validate transformations or use a structure that enforces well-formedness.
6. **Defer backend-specific resource generation.** Let Folio embed only the glyphs and other resources used in material actually shipped.
7. **Carry minimal provenance forward.** User-visible print diagnostics are impossible if all causality information was discarded during painting.
8. **Do not commit to a flat or nested display list yet.** The current proposal specifies semantics and extension capabilities, not storage internals.
9. **Design and test the Go API before binding a scripting language.** Starlark is a candidate, not an architectural prerequisite.
10. **Keep the earlier layout extension strictly separate.** A print extension should never need to revisit the box hierarchy.

### One-sentence architectural statement

> **`docrender` exposes complete, immutable, backend-neutral print pages that consumers can rewrite at paint-operation granularity, buffer and compose at page granularity, and ship to an output backend—without reopening any layout decision.**

---

## 19. Relevant background links

These are orientation links, not dependencies of the proposed print API:

- Folio repository: <https://github.com/carlos7ags/folio>
- Folio `content` package: <https://pkg.go.dev/github.com/carlos7ags/folio/content>
- Folio `document` package: <https://pkg.go.dev/github.com/carlos7ags/folio/document>
- Folio `font` package: <https://pkg.go.dev/github.com/carlos7ags/folio/font>
- `docrender` selected-box walkthrough: <https://github.com/npillmayer/docrender/blob/main/doc/selected_box_subtree_walkthrough.md>
- CSS 2.2 painting order (Appendix E): <https://www.w3.org/TR/CSS22/zindex.html>
- Starlark-Go: <https://github.com/google/starlark-go>

**Document disposition:** Design handoff, suitable for use as a starting point by a coding AI. The pseudocode is illustrative and must be reconciled with existing `docrender` types and current Folio APIs before implementation.

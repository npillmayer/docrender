# docrender: rendering responsibilities for the two-page spike

**Status:** Implemented pipeline handoff, reviewed 29 November 2026 under
[REMARKS.md](REMARKS.md). The straightforward two-page PDF with simple paint is
runnable in [tytui/demo](../../tytui/demo/README.md). The Folio adapter is implemented in
[`docrender/pdf`](../pdf), along with the slim fragment result in
[`typography/render`](../../typography/render/result.go). The neutral typography
adapter converts explicit glyph ranges and translations into neutral batches.
Pagelayout's neutral traversal and typography bridge supply supported box order
and atomic composition;
`docrender/adapter/pagelayout.Decorations` supplies decoration batches to the same
target. The demo feeds both adapters to `print.CapturePage`, optionally applies
`print.Rewrite` for background suppression or text recoloring, then uses
`print.ReplayPage` to deliver each complete page as one PDF validation batch.
Tytui's caller owns document-level delivery and complete-output publication.
Display-list design remains open; see [current status and remaining work](STATUS.md).

This is an integration and ownership reference. Normal PDF clients can start
with the [PDF guide](../pdf/README.md) and
[direct selected-page adapter](../adapter/pagelayout/README.md#connect-a-selected-page-directly-to-pdf),
without capturing or transforming print operations. Advanced clients that need
retained, inspectable or editable drawing should use the
[print extension guide](../print/README.md). Both routes keep the existing box
and paragraph traversal; the demo's capture/replay choices are not mandatory
steps for every PDF client.

## Objective

Establish a sound division between completed typesetting, glyph traversal, page
paint traversal and PDF output. Use a small print example to exercise those
boundaries. Full browser painting and high-quality semantic PDF output are later
work, not prerequisites for this spike.

CSS planning focuses on box subtrees, stacking contexts and box decoration around
contained paragraph output. Preserve the agreed relaxed paragraph painting rules:
existing horizontal glyph/atomic traversal, settled positions and resolved colors.
No glyph-level CSS ownership, logical reordering or source-element association is
required by the page paint boundary.

The demo's implemented pipeline, which also exercises the extension boundary, is:

```text
completed pagelayout pages and selected paragraph fragments
    ├─ reusable typography traversal → immutable local glyph/color/anchor results
    └─ retained page/box geometry and resolved paint
                         ↓
              page occurrence / atomic bindings
                         ↓
        required supported CSS paint traversal
          (pagelayout/paint and paint/typography)
                         ↓
       backend-neutral decoration/glyph callbacks
                         ↓
       docrender adapters → immutable print batches
                         ↓
        CapturePage → complete immutable print page
                         ↓
         optional Rewrite → changed immutable page
                         ↓
           ReplayPage → one page submission batch
                         ↓
        pdf.Page.Submit and font/resource pairing
                         ↓
                        PDF
```

The chosen shaper remains authoritative for glyph selection and shaping
advances/offsets. Layout supplies final spacing, baselines and page placement.
The output backend serializes those results without changing typography.

The interplay of `khipu` and `typography` already handles the agreed style-span,
glyph-cluster and horizontal ordering behavior. The renderer must not reopen
those decisions. Differences from strict CSS inline painting are accepted for
the current practical scope and do not create new renderer requirements.

## Responsibilities

| Responsibility | Owner or placement |
| --- | --- |
| Shaping, line breaking and local geometry | Existing typography/khipu and layout stages. |
| Pagination, selected occurrences and receiving frames | `pagelayout`. |
| Shared retained glyph traversal | Implemented in `typography/render`, sharing placement and paint-mapping algorithms with outline proofs. |
| Paragraph/page association and atomic child composition | `pagelayout/paint` resolves selected box placement; `paint/typography` joins existing glyph anchors to selected interiors. |
| Supported CSS box/context paint traversal | Neutral `pagelayout/paint` traversal and separate `paint/typography` bridge implemented. Paragraph painting keeps its existing rules. |
| Page/frame/box decoration conversion | `docrender/adapter/pagelayout.Decorations`, bound to the selected page's `print.Target`. |
| Complete page capture and replay | `docrender/print.CapturePage` retains immutable drawing; `ReplayPage` submits it as one batch. The demo invokes them sequentially for each selected page. |
| Optional print-policy changes | `docrender/print.Rewrite` owns immutable publication and ordering; the demo's callback selects background suppression and text recoloring. Layout and paragraph rules remain upstream. |
| PDF batch validation and drawing | `docrender/pdf.Page.Submit`; the direct drawing APIs remain available. |
| Folio-specific fonts, resources, encoding and serialization | `docrender`. |
| Document assembly and runnable integration | `tytui/demo.RenderPDF` and its CLI, including embedded/file inputs, font configuration and complete-output publication. |
| Diagnostic SVG and pipeline experiments | Existing proof consumers and `tytui/tycli`; new integration examples belong in `tytui/demo`. |

CSS paint traversal stays outside `docrender` and is not inferred from glyph
traversal. It is an integral pipeline requirement; no pluggable paint-order
interface or new module is implied.

## Current page boundary

Pagelayout publishes selected pages, frames, structural fitted fragments and
typed paragraph occurrences. It does not publish the complete page render tree
assumed by the earliest handoff. Use the
[boundary inventory](pagelayout_painter_boundary_inventory.md) for available
geometry, paint and occurrence facts.

Current typography fragments retain enough shaped material to derive final glyph
origins. Shared rendering traversal performs that derivation once, without
reshaping, measuring, breaking or restacking. The completed
[fragment result](immutable_fragment_result_api_proposal.md) exposes GIDs, fonts,
final origins, resolved foreground colors, logical lines and atomic anchors.

Source text, direction, replacement spellings and cluster associations are
temporary construction facts where required for ordering or paint. They do
not become renderer output obligations. Existing source information used by
pagination and source paint remains in its current stages.

## First print profile

The demo uses positioned text in existing page-template frames and the supported
solid paint. Existing typography and bridge regressions cover font changes,
RTL/marks, ligatures, selected replacements and atomic placement, preserving
their existing geometry and supported foreground behavior.

The [embedded fixture and file-based notebook](../../tytui/demo/README.md) declare
the small box-paint subset they exercise.
Ordinary inline backgrounds are outside this simple painting target; their
per-line geometry remains deferred. They do not justify new glyph-level paint
associations or approximating backgrounds by glyph ink bounds.

Transforms, stacking-level extensions, group opacity/blending, images, rich
backgrounds, decorations, outlines, rounded borders and generated content do not
drive the initial contract. The accepted profile can favor sensible print
defaults. Any relaxation should be explicit for admitted input; it is not a
claim of general HTML/CSS fidelity.

## Required paint traversal and retained context

The owner is `pagelayout/paint`, following the last section of REMARKS. It consumes
selected box subtrees, resolved decoration and paragraph occurrences. Its
`paint/typography` bridge connects atomic anchors and completed glyph results.
The reduced algorithm and package boundaries are implemented; general stacking
contexts and additional effect rules remain deferred.

Important cases include decorated blocks containing paragraphs, selected inline
box interiors and page/frame attachment. A stacking context occupies a place in
its parent context; it is not a global BoxID or z-index sort. General authored
stacking levels remain deferred. Existing horizontal painting does not need to
be reopened to establish these box-level responsibilities.

The [CSS paint-context trace](css_paint_context_trace.md) inventories what survives
styling, normalization, fitting and template attachment. Private normalized trees
and source ancestry survive; [selected subtree access](selected_box_subtree_api_proposal.md)
and neutral frame/box traversal are implemented for the spike's restricted profile.
The [box-subtree walkthrough](box_subtree_paint_walkthrough.md)
illustrates the scope. Keep ordering logic independently testable from Folio and
preserve the existing typography adapter dependency boundary.

The [box traversal sketch](box_paint_traversal_sketch.md) describes implemented rules
for the spike: finish frames in catalog order, use shared decoration/content
phases for their ordinary blocks, and enter inline-block interiors at existing
paragraph anchors. It uses the published composed CSS origins for placement.
Neutral tests cover frame attachment, continued boxes and nested atomic interiors;
the typed bridge submits existing glyph ranges around atomic anchors. Display-list
design remains open.

The [traversal API note](box_paint_traversal_api_proposal.md) documents the
package split and a concrete `WalkPage` entry point with synchronous decoration
and paragraph callbacks. The typed bridge uses existing glyph results and atomic
anchors; it adds no further glyph-order policy or display-list design.

The [PDF decoration adapter contract](pdf_decoration_adapter_sketch.md) describes
`docrender/adapter/pagelayout` to translate page/frame/box decoration callbacks to
the existing PDF rectangle primitive. Its first profile uses opaque or transparent
backgrounds and common-color square borders with effective per-side widths.
The implemented restriction is local to that adapter, not to upstream loading.

The callback boundary is backend-neutral. Flat/nested display-list
representation, operation types, graphics-state encoding and replay interfaces
remain open.

## Geometry and atomic composition

Typography results use local float64 big points, Y downward. Page/frame and
group origins currently use CSS pixels. For frame content origin F, group
origin G relative to the receiver, and local glyph origin q in big points:

```text
page origin in big points = 0.75 × (F + G) + q
```

Do not rescale q or add already-composed ancestor edges again. Logical allocation
is not an instruction to clip glyph overhang.

The bridge qualifies atomic IDs by paragraph occurrence and uses the matching
selected child layout. The spike uses already-composed CSS float32 origins for
boxes and paragraphs, retaining local glyph offsets in float64 big points.
Content edges are already included; the local atomic anchor controls entry, not
another translation. Each included interior is visited once. Preserving additional
local-anchor precision through composition is future work. The glyph result owns
no child tree or drawing callback.

## Font integration and PDF output

The [Folio boundary brief](folio_pdf_backend_integration_brief.md) follows an
isolated backend approach. `docrender` associates each retained upstream font
with the same immutable font binary and Folio's private font model. A second
parse is acceptable. Avoiding that parse is not an upstream API requirement.

Folio may need nominal widths, descriptors and other font data for its own
encoding/subsetting machinery. Those requirements remain in `docrender`.
They neither replace chosen glyphs nor determine a new pen trajectory.
The backend must reproduce the authoritative final origins; explicit glyph
placement is implemented for the spike.

The [pinned backend audit](folio_pdf_backend_integration_brief.md#pinned-backend-audit-and-local-adaptation)
and first adapter establish glyph-only registration, resource publication and
explicit positioned output against Folio v0.11.0. They introduce no original
Unicode strings into the backend boundary. Backend-specific resource names and
mutable caches do not enter generic results.

## Deferred semantic text

The rendering result does not retain original paragraph strings, decoded HTML
text, replacement strings, cluster/source graphs or reading-order metadata.
Text extraction, search/copy guarantees, accessibility/tagging and semantic
`/ActualText` or `/ToUnicode` design are deferred.

Font machinery may create incidental metadata, but it does not set semantic
acceptance criteria or require a retained text subsystem. Do not invent Unicode
from GIDs. Later semantic output needs an explicit, separately scoped contract.

## Completed integration and evidence

The bottom-up sequence is complete for the agreed spike: Folio font pairing and
explicit glyph placement, the immutable fragment result, selected-box inspection,
neutral traversal, typography/atomic joining and PDF decorations are connected.
The [demo implementation](../../tytui/demo/pdf.go) is the document-level caller.
It paginates actual content, requires complete selected output, closes preparation,
delivers each selected sequence through `Shipout`, creates appropriately sized
PDF pages and serializes the completed document.

The [demo guide](../../tytui/demo/README.md) provides the embedded default and
flags for HTML, page-template HTML, separate author CSS files and explicit
font mappings shared with tycli. The [notebook example](../../tytui/demo/testdata/notebook/README.md)
supplies all five files and exercises Hebrew fallback, a continued container,
atomic interiors and unused frame paint. Both examples produce two pages with
their supplied inputs; custom file/CSS inputs use the actual selected page count.

The library returns complete bytes only on success. The CLI writes a temporary
file beside the destination and renames it after completion, preserving existing
output on failure. Individual traversal callbacks still have no rollback promise;
the demo discards the failed document. A successful page callback alone does not
mean a finished PDF.

Structural and typed traversal tests cover occurrence joins, coordinates,
continuation and atomic entry. The
[decoration integration test](../adapter/pagelayout/integration_test.go) and
[demo tests](../../tytui/demo/pdf_test.go) inspect serialized PDF operators,
resources and complete-output behavior. The
[CLI notebook test](../../tytui/demo/cmd/two-page-pdf/main_test.go) runs the actual
file-based inputs. Both example pages were rendered for visual inspection and
checked with qpdf during implementation; semantic extraction is not an acceptance
criterion.

The [status overview](STATUS.md) records current limits and deferred ideas.
Richer decoration, broader fonts and local PDF optimizations are extensions to
this working integration. General CSS context/effect support, semantic text and
display-list design remain separately scoped. Existing paragraph painting is
settled and is not reopened by those notes.

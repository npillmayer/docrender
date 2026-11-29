# Minimal retained box-paint context

**Status:** Implemented snapshot boundary, reviewed 29 November 2026. Follows
[REMARKS.md](REMARKS.md), the [pipeline trace](css_paint_context_trace.md) and the
agreed relaxed paragraph painting rules. Selected-box inspection, neutral box
traversal and its typography/PDF connections are implemented. Semantic text,
broader stacking/effects and display-list design remain deferred. See
[current status](STATUS.md).

The implemented boundary is a read-only view of selected box subtrees over the existing
page, content and fitted-fragment snapshots. It supplies box relationships,
decoration, context membership where applicable, and contained paragraph output.
Paragraphs retain their existing horizontal glyph/atomic traversal and resolved
paint. No additional glyph-level ordering or source-element association is required.

The [box-subtree walkthrough](box_subtree_paint_walkthrough.md) illustrates this
scope. `pagelayout/paint` manages the required reduced ordering algorithm,
without a pluggable paint-order interface.

The [selected-box Go API](selected_box_subtree_api_proposal.md) supplies a small
fragment-scoped inspection handle over these snapshots. It adds no glyph-level
requirements or paint-order algorithm.

The [minimal box traversal sketch](box_paint_traversal_sketch.md) documents the
implemented frame attachment, ordinary-block decoration/content phases and entry
into atomic interiors through existing paragraph anchors. No display-list
representation is chosen.

## Exposed information

| Information | Minimum content | Current use and limits |
| --- | --- | --- |
| Receiver attachment | Selected page/frame identity and order; ordered branch-fragment placements; each selected root's receiver. | Reuse `Page`, `PageFrame` and their fragments. Finish frames in catalog order, with shared ordinary-root phases and no implicit clip or recascade. |
| Selected box relationships | Qualified box occurrence, structural parent/ordered children, and relevant box role. | `SelectedRoot`, `Selected` and `SelectedBox.Children` expose the selected projection using existing snapshots and `Box.Info()`. Carry the parent path during inspection; no second tree is needed. |
| Paint-context participation | Box roles sufficient for frame scopes, ordinary-block phases and local atomic interiors. | Derive the current rules from existing roles/profile. No general context graph or stack-level fields are retained; authored `z-index` and effects remain deferred. |
| Decoration and placement | Resolved box paint, this occurrence's geometry/coordinate parent and effective fragment edges. | Reuse `FitContainer`, geometry, used values and source paint, including consumed atomic interiors. |
| Contained paragraph output | Selected paragraph occurrence, owning box/group and resolved placement. | Reuse `FragmentID`, `FitParagraph` and typed inspection. Replay the completed horizontal output under the existing relaxed rules. |
| Inline child subtree attachment | Selected parent paragraph/local atomic ID, corresponding box occurrence and selected interior. | Reuse `GroupInput.Occurrences`, `ParentAtomic` and atomic anchors. The interior includes box decoration even when it contains no glyphs. |

These are observable facts, not proposed record types or separate stores. Context
and structural relationships need not be duplicated when one can be derived from
the other for the supported profile. The algorithm determines decoration/content
phases; no final paint index or phase must be stored on every box.

Sources: [content snapshots](../../pagelayout/content/document.go),
[selected fragments](../../pagelayout/content/fit.go),
[atomic references](../../pagelayout/content/extract.go),
[typed inspection](../../pagelayout/preparation/typography/fit.go),
[page output](../../pagelayout/page.go) and
[glyph results](../../typography/render/result.go).

## Snapshot reuse and occurrence identity

A `content.Box` already identifies its snapshot, tree and normalized box and keeps
that snapshot alive. Its selected placement additionally belongs to a particular
page/frame/branch-fragment occurrence. A container continued onto another page
reuses the same source box with different selected geometry and edges. Paragraph
`FragmentID`s already distinguish paragraph occurrences. No new global ID scheme
or identity based on addresses of copied inspection values is required here.

The selected view combines normalized order with fitted containers, geometry and
paragraph membership. Geometry maps alone do not identify all structural ancestors
or paragraph relationships. Keep the ancestors needed to order selected subtrees;
exclude unselected suffixes. Ordinary inline source boundaries inside settled
paragraph output do not each require a paint record.

Structural parentage, coordinate parentage and stacking-context membership remain
distinct. A block formatting context is not automatically a stacking context.
`RelativeTo` supplies a coordinate origin, while `BoxInfo.Context` supplies source
style context. Neither is a substitute for the supported paint-context rules.

## Paragraph and atomic boundary

Completed paragraph output is the horizontal painting authority for the spike.
`khipu` and `typography` already embody the agreed treatment of style spans,
glyph clusters and ordering. The renderer consumes those decisions without
reopening them; practical differences from strict CSS inline painting are accepted.
Existing glyph order, positions, resolved foreground and atomic placement remain
usable as published. RTL, combining marks and ligatures do not introduce additional
CSS scope labels, logical glyph ordinals or source-to-glyph maps. A cross-element
ligature keeps its existing single-glyph, resolved-color behavior.

Atomic anchors remain useful for finding a selected inline box and its local
placement within that horizontal material. Existing physical traversal boundaries
can support this join; there is no new requirement to reconstruct strict CSS
logical ordering inside the paragraph.

The bridge qualifies the local atomic ID by its selected parent paragraph, joins
the corresponding box and selected interior, and reaches that interior once.
Interior paragraph output has its own occurrence identity. Empty atomics may still
have decoration. The original group's occurrence list can contain suffix atomics,
so only selected attachments participate.

Composition retains one coordinate authority. Child paragraph origins already
include receiver composition; adding the local anchor to them again is incorrect.
The implemented bridge uses composed CSS float32 origins and local float64 glyph
offsets. Preserving extra local-anchor precision through page composition would
be a separate extension, independent of glyph-level CSS ordering.

## Read-only access and ownership

The ordering stage needs to inspect:

1. Receivers and their selected roots in defined order, including empty receivers.
2. Selected box relationships, context participation and decoration/geometry.
3. Contained paragraph occurrences and their existing completed output.
4. The selected inline child subtree attached to a paragraph's atomic occurrence.

The selected-box API exposes immutable handles and copied child slices; this
does not choose an execution or display-list representation. No mutable tree nodes
escape; inspection performs no cascade, shaping, fitting or backend painting.

The content snapshot remains authoritative for structure and source paint; fitted
fragments for selected geometry/edges; paragraph results for horizontal output.
The typed adapter keeps typography dependencies out of root/content/template.
No new glyph-result construction handshake or CSS association payload is required.

Holding Box handles also retains existing source text privately. Semantic text
remains deferred as an output requirement; this boundary does not require stripping
current snapshots or exporting their text. Existing borrowed-font lifetime
obligations remain unchanged. Painting needs no live preparation session or fitter.

## Implemented rules and deferred extensions

Selected subtree access includes continuing containers and consumed atomic
interiors. The neutral walker paints each selected decoration and paragraph once,
using shared ordinary-block decoration/content phases within each frame. It
finishes frames in catalog order, retains source-root paint on the selected box,
and adds neither an implicit clip nor new CSS ancestry. The typography bridge
enters atomic interiors at existing anchors. These rules are exercised by the
[PDF demo](../../tytui/demo/README.md).

Ordinary inline backgrounds still lack per-line paint geometry. General stacking
levels and richer effects need resolved facts from the original style boundary
if admitted later. They are deferred extensions, not missing metadata for the
current spike. Display-list representation remains undecided.

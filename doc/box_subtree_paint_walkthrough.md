# Box subtrees and stacking contexts in painting

**Status:** Walkthrough reviewed against implementation, 29 November 2026. Follows
[REMARKS.md](REMARKS.md) and the
[minimal box-paint context](paint_context_data_sketch.md). Paragraphs preserve their
agreed relaxed horizontal painting rules. Selected-box inspection, frame/box
traversal and the typography/PDF integration are implemented. Example 2 describes
a deferred extension; semantic text and display-list design remain deferred. See
[current status](STATUS.md).

The examples concern where box decoration, contained paragraph output and nested
box subtrees participate in painting. They do not prescribe new glyph metadata or
source-element-to-glyph associations.

## 1. A decorated block containing paragraphs

Consider a shaded content box containing two ordinary paragraphs. The selected
box subtree provides the outer decoration, paragraph-owning boxes and the placed
paragraph occurrences. Each paragraph supplies its settled horizontal output.

CSS distinguishes box-decoration and inline-content phases; an ordinary block is
not automatically an indivisible paint context. Thus a traversal needs more than
an instruction to finish each entire subtree before visiting the next. For this
example the practical checks are that decoration appears behind its contents,
selected paragraph output is included once, and fragment edges come from the
selected layout. [CSS painting order](https://www.w3.org/TR/CSS22/zindex.html)

The [selected-box API](selected_box_subtree_api_proposal.md) exposes normalized
structural order, resolved paint, selected geometry/edges and paragraph ownership.
`pagelayout/paint` now applies a shared ordinary-block decoration pass followed by
the content pass across all roots in a frame. It does not inspect glyphs to
reconstruct logical text order.

## 2. Nested stacking contexts

For illustration, assume these boxes establish stacking contexts:

```text
root context
    A, z-index 1
        C, z-index 999
    B, z-index 2
```

C remains behind B because A occupies a lower position in the root context.
C's level is interpreted within A. Sorting all boxes globally by z-index would
lose that relationship. A stacking context occupies one position in its parent;
ordinary formatting or coordinate containment does not establish that grouping.
[CSS layered presentation](https://www.w3.org/TR/CSS22/visuren.html#z-index)

This illustrates why context membership and nesting matter. General authored
z-index is outside the current content profile, so implementing this extension
is not a prerequisite for the two-page spike. When admitted, the relevant resolved
facts must survive source projection and selected fragmentation. The implemented
frame policy is narrower: finish each frame in catalog order, without recascade,
source-root background propagation or implicit clipping.

## 3. An inline box with its own subtree

```html
<p>Before <span style="display:inline-block; background:lightgray">badge</span> after.</p>
```

The badge occupies one inline position in the paragraph. Its interior is a box
subtree with a background and its own text; a larger badge could contain several
blocks. Inline-blocks have context-like painting rules, with exceptions for
positioned descendants and actual descendant stacking contexts.
[CSS painting order](https://www.w3.org/TR/CSS22/zindex.html)

For the current normal-flow profile, the practical requirement is to reach that
selected subtree and paint its decoration and contained output once. Keep the
existing horizontal traversal and atomic placement in the surrounding paragraph.
There is no new logical reorder of surrounding glyphs.

The parent paragraph occurrence plus local atomic ID identifies the selected box.
Its interior paragraphs have their own occurrences; interior box decoration must
also remain reachable. A flat list of all paragraph groups must not cause a second
visit to the same interior. An empty badge can still have background or borders.

The implemented bridge uses already-composed CSS float32 child origins, with
typography's local float64 glyph offsets. The anchor controls entry and is not
added again as a translation. These are subtree selection and geometry concerns,
not glyph-ordering requirements.

## Current answers and extension boundary

| Question | Implemented answer or deferred extension |
| --- | --- |
| Which selected boxes belong to this subtree, and in what structural order? | `SelectedBox` combines immutable normalized relationships with selected fitted membership. |
| Which boxes participate in or establish a paint context? | The reduced walker uses frame scopes, ordinary-block phases and local atomic interiors. General nested stacking contexts and authored levels remain deferred. |
| Which decoration belongs to this occurrence? | `PDFDecorations` consumes selected paint, used geometry and effective fragment edges. |
| Which paragraph output and inline child subtrees are contained here? | `paint/typography` joins paragraph occurrence IDs and existing anchors to selected atomic interiors, once each. |
| How are separate frames and routed roots attached? | Frames finish in catalog order; roots share the frame's ordinary phases. Published origins apply once, without implicit clipping or restyling. |

RTL, combining marks, cross-element ligatures and selected replacements continue
to use existing typography behavior. The implemented boundary adds no per-glyph CSS
ownership, paint-piece partition, source coverage requirement or new association
between glyph indexes and source elements.

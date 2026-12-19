# Painting a selection

Start with a frozen `*pagelayout.Page` from [shipout](PAGELAYOUT.md#shipout).
Use [paint.WalkPage](../../pagelayout/paint/paint.go) for a custom paragraph
backend. For pages prepared by `preparation/typography`, use
[paint/typography.WalkPage](../../pagelayout/paint/typography/paint.go).
It supplies paragraph playback. Choose [drawing callbacks](#drawing-callbacks)
for direct PDF output or a print target.

## What was selected

A source document describes all the material that can flow. A page contains
only the portions placed by one accepted alternative. Start at `Page.Frames()`,
take each `PageFrame.Fragments()` in order and inspect each
[FitFragment.SelectedRoot](../../pagelayout/content/selected.go). This view
includes consumed inline-block interiors and excludes those in the remainder.

| Question | Where to look |
| --- | --- |
| Which source box is this? | `content.Box` qualifies an ID by snapshot and tree. `Box.Info()` exposes the kind, source, style context and formatting facts. Anonymous groups can lack a source element. |
| Where does this piece belong? | Keep the page, frame and selected fragment with the handle. `SelectedBox` retains its selection but has no frame attachment. A bare numeric box ID can recur in other trees. |
| Which children were consumed? | `Children()` returns structural order. Containers expose blocks and paragraph groups. Groups expose immediate selected atomic roots through inline wrappers. Text runs are in the paragraph output. |
| Which paragraph should play? | `Paragraph()` returns a [FitParagraph](../../pagelayout/content/fit.go). Its `FragmentID` identifies this occurrence, including when a group continues elsewhere. `From` and `To` describe the selected interval. |
| Which edges survived the break? | `Container()` returns a `FitContainer` with the effective `Edges`, paint, geometry and `First` / `Last` flags. |
| What is inside a custom block? | `Interior()` returns the finished box selected for this wrapper. Its placements are separate from `Children()`. |
| Is the selection empty? | An invalid root means no selected material. A valid root can have zero height or no glyphs and still carry decoration, a marker or an atomic child. |

`Selected(box)` looks up the box within one selection. Looking up the same
source group in two fragments can yield different paragraph occurrences and
different atomic children. The handles survive reassignment of the original
fragment wrapper. Keep borrowed rendering resources usable.

## Paint order

1. Paint the template page background once.
2. Visit frames in catalog order. Draw each frame, even an empty one, then
   finish its contents before starting the next frame. Use the resolved
   `FrameInfo` on the page. A catalog lookup can return different geometry.
3. For **all roots in this frame**, visit ordinary containers parent first,
   background before borders. Stop at each paragraph. Only after the last
   root has been decorated, walk the roots again for content.
4. On the content pass, draw an outside marker on entry to its item and an
   inside marker on entry to its paragraph group. Visit paragraphs and
   [fixed](../../pagelayout/doc/API.md#fixed-boxes-in-document-flow) or
   [responsive](../../pagelayout/doc/API.md#responsive-boxes-in-document-flow) custom interiors
   in structural order. The walker enters each finished box at the wrapper's
   content origin. Its wrapper already received a decoration in step 3.
   During horizontal playback enter each inline-block at its anchor, run
   both passes inside it, then resume the parent.

For two ordinary siblings that overlap, both backgrounds precede the first
sibling's text. A recursive routine that draws an entire sibling before starting
the next would cover that text. A flow-root creates a formatting boundary but
does not by itself isolate painting. Neither `BoxInfo.Context` (the style source)
nor `Geometry.RelativeTo` (the coordinate parent) specifies stacking order.

There is no second CSS cascade when content enters a frame. A source root
background stays on its selected box. The walker adds no clip at the frame,
line or paragraph allocation. Glyph overhang and admitted preformatted overflow
can extend past a receiver. There is no general stacking-level, float,
transform, opacity or inline-background pass here. A glyph's ink bounds cannot
supply an inline box's per-line background geometry.

## A continued box with an inline-block

Assume a box C continues across two pages. It has six pixels of border plus
padding per side. Its paragraph G includes inline-block A only on the second
page. All origins below are CSS pixels, with Y increasing downwards.

| Origin | Page 1 | Page 2 |
| --- | --- | --- |
| Frame content F on page | (40, 50) | (60, 70) |
| C border in receiver | (0, 20) | (0, 0) |
| C content in receiver | (6, 26) | (6, 0) |
| C border on page | (40, 70) | (60, 70) |
| G on page | (46, 76) | (66, 70) |

Earlier material occupies the first 20 pixels on page 1. The continuation
omits the opening edge on page 2. Use the effective top and bottom widths as
given. Reapplying source padding or trimming by `First` and `Last` a second
time moves the text or removes valid borders.

On page 2 the inspection path is C → G → A → B, where B is a block inside A.
For a **border**, start at the box's `Geometry.Frame` origin. Follow
`RelativeTo` through ancestor **content** origins up to the receiver, then
add F. The frame and content rectangles of one box use the same parent space.

| Box | Coordinate parent | Frame origin | Content origin | Page border origin |
| --- | --- | --- | --- | --- |
| C | receiver | (0, 0) | (6, 0) | (60, 70) |
| A | C | (40, 12) | (44, 16) | (106, 82) |
| B | A | (0, 5) | (2, 7) | (110, 91) |

For a **paragraph** inside B the published `X,Y` already include C, A and B.
Here they are (52, 23). Adding F gives `PageX,PageY` = (112, 93).
The typography bridge supplies a translation of (84, 69.75) big points.
A local glyph at (9, 15) big points reaches (93, 84.75) big points.

```text
paragraph translation in bp = 0.75 × (frame content origin + paragraph X,Y)
glyph origin on page in bp  = paragraph translation + local glyph origin
```

The walker has already composed the CSS `float32` coordinates when the
callbacks run. The bridge keeps the local `float64` offsets in big points.
The atomic anchor schedules entry. Adding it to the inner paragraph's origin
would shift the entire interior twice.

## Joining a paragraph to its children

The [typography bridge](../../pagelayout/paint/typography/paint.go) inspects
the frozen payload with `InspectFragment`, finds `Group(p.Info.ID)` and checks
the group, owner, atomic parent and receiver origin. It builds one
[fragment result](GLYPHS.md) using the existing foreground spans and orderer.

For each anchor, submit the nonempty range ending at `BeforeGlyph`. Resolve
the anchor's one-based ID against **that group's full** `Input.Occurrences`
table, even for a suffix. Call `enterAtomic` with the resulting box, resume at
the same boundary and finally submit the tail. For three glyphs and two
anchors at index 1 the calls are `[0,1)`, A, B, `[1,3)`. End anchors and
glyph-free paragraphs can still enter children. A separate loop over every
group or placement would draw interiors twice.

A custom consumer must enter every immediate selected child exactly once,
synchronously during its parent callback. A duplicate, omission, foreign
child, expired entry or reentry fails with `paint.ErrAtomicEntry`. The walker
remembers a failed entry even if the consumer discards its error. Use
`errors.As` with `*paint.Error` for the operation and available occurrence
identifiers. Callback failure and cancellation stop further work. Earlier
output remains with the target.

## Drawing callbacks

For the typography walker, choose a pair that paints to the same destination.

| Destination | Decoration callbacks | Glyph callback |
| --- | --- | --- |
| [PDF page](../adapter/pagelayoutpdf/README.md) | `pgpdf.Decorations(page)` | `page.PaintFragmentGlyphs` |
| [Print target or capture](../adapter/pagelayout/README.md) | `pgprint.Decorations(target)` | `typrint.FragmentGlyphs(target)` |

A PDF page also works as a print target. If two visible border colors
prevent conversion, the neutral adapter wraps `print.ErrUnsupported`
before the target sees that decoration. The direct PDF adapter also wraps
`pdf.ErrUnsupported`. Use `errors.Is` to check either cause.

For `paint.WalkPage`, supply a paragraph consumer separately. Both
decoration adapters supply `Page`, `Frame`, `Box` and `Marker` and leave
`Image` unset. Bind it before walking supplied images, including those
in custom interiors. The callback interprets the payload and draws at
the page-local CSS-pixel rectangle.
The [bookshop example](../../tyse-api/internal/integration/paint_custom_document_test.go)
turns each supplied sales value into a bar in SVG. A PDF consumer must
supply its own drawing for these values. Use explicit no-ops to omit drawing.

Both bindings use the
[same callbacks](../adapter/internal/decoration/callbacks.go) to convert
the page size, frame border box and supplied page-local box rectangle
from CSS pixels to big points once.
[Border strips](../adapter/internal/decoration/rectangles.go)
cover the top and bottom at full width and the sides between them, avoiding
double paint at corners. [Marker ink](../adapter/internal/decoration/markers.go) is
local to the translated metric rectangle. See the [print contract](API.md)
for paint restrictions, batching and error categories.

For a [finished box](BOXES.md) use [WalkBox](../../pagelayout/paint/box.go)
with a CSS-pixel origin. It visits manual children in declaration order,
including overlaps. `Occurrence` distinguishes repeated placements. Each native
fragment runs both passes, spacers are silent and an image receives its
translated allocation. Supply `Box` and the paragraph consumer, plus `Marker`
and `Image` as needed. Page and frame callbacks are unused.

Exercise the order and attachment rules in
[walker tests](../../pagelayout/paint/paint_test.go) and
[bridge tests](../../pagelayout/paint/typography/paint_test.go).

```sh
(cd ../pagelayout && go test ./paint/...)
go test ./adapter/pagelayout ./adapter/pagelayoutpdf
```

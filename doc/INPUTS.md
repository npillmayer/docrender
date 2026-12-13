# Loading and preparing layout inputs

The template and content loaders accept separate HTML documents. The
template describes available space. The content document supplies the
material and its own styles. Both loaders validate the supported CSS subset,
including losing and nonmatching declarations. Neither fetches linked
resources nor runs scripts. The caller owns readers passed to `Load`.

For a concrete pair, open the [notebook template](../../tytui/demo/testdata/two-page-template.html)
beside [its source](../../tytui/demo/testdata/two-page.html). The 640 × 880 px
page has a main frame and a decorative frame bound to `unused`. The main
frame starts at (48, 44), with a 1 px border and 16 px padding. Its content
starts at (65, 61). The article's own border and padding apply inside that
rectangle. At 0.75 big points per CSS pixel, the PDF is 480 × 660 bp.

## Template catalog

[template.Load](../../pagelayout/template/README.md#load-and-inspect-a-collection)
compiles every definition into one immutable `Catalog`. Use `LoadFS` for an
exact path on a supplied file system and `LoadFile` for configured template
lookup. `LoadOptions.Stylesheets` appends author sheets after the head CSS,
subject to normal specificity, importance and inline style precedence.

- Each `<template data-type="page" id="…">` is a direct body child containing
  one page `div`. Its direct empty `div` children are frames. Instantiation
  removes the storage template from selector ancestry and keeps the HTML
  and body attributes. Each page definition is styled independently.
- Give the page positive absolute dimensions. Use `position:fixed` and
  `flow-from` on frames. Their border boxes must stay inside the page without
  overlap. Touching edges are legal. Each content rectangle must be positive.
- `Catalog.IDs()` gives definition order. `Lookup` uses the exact template
  name. `FramesForFlow` returns that channel's receivers in source order,
  independent of their visual positions. A numeric `FrameID` is local to one
  template. Optional frame HTML IDs use ASCII letters then optional digits.

An invalid definition rejects the entire collection. Check the template
separately before diagnosing typography. From the docrender directory run

```sh
(cd ../pagelayout && go run ./pgtmpl load examples/constraints/stacked.html)
(cd ../pagelayout && go test ./template -run '^ExampleLoad_declaration$' -v)
```

[`pgtmpl serve`](../../pagelayout/pgtmpl/README.md#preview-frames-in-a-browser)
shows empty compiled frames. It cannot show the actual occupied heights of
a selected page.

## Content-height receivers

In [stacked.html](../../pagelayout/examples/constraints/stacked.html), main
occupies the top 380 px of a 500 px page and notes the remaining 120 px. The
notes frame has `data-frame-sizing="content-height"`. A head declaration
connects the two border edges.

```html
<script type="application/x-pagelayout-constraints" data-template="stacked">
main.bottom = notes.top
</script>
```

`bottom` is a page coordinate. The equation releases main's bottom and
notes' top from their CSS positions while leaving the other edges fixed.
If the selected notes occupy 80 px, the common edge is at 420 px. Padding
and borders are zero here. In general the occupied height measures content
and the solver adds the edges once.

[template/dsl](../../pagelayout/template/dsl/README.md) parses the inert
equations. [Template compilation](../../pagelayout/template/declaration_compile.go)
binds exact frame IDs. Equations hold simultaneously. Mentioning `height`
releases both vertical anchors, even in a cancelling expression. Horizontal
edges stay fixed. A sizing attribute alone releases no anchors. A Go
[ConstraintLoader](../../pagelayout/template/README.md#supply-frame-relationships)
can supply a full system instead. A Go contribution has no implicit CSS
anchors and conflicts with a declaration for the same definition.

Use `Template.Sizing()` for preferences and bounds, `Frames()` for compiled
defaults and `ResolveHeights` to try explicit requirements independently.
A rejected height is a geometric outcome. An invalid declaration or exhausted
loading budget is an error. Inspect `*template.LoadError` and
`*template.ConstraintAuthoringError` for source identity, excerpt and
block-relative line and column. See [constraint examples](../../pagelayout/examples/constraints/README.md).

[Dynamic pagination](../../pagelayout/page_constraints.go) explores secondary
prefixes, resolves their height requirements together, refits main and
checks actual anchor placement. Use `Page.Frames()` for the selected geometry.
The dynamic profile has narrower limits than template inspection.

| Dimension | Dynamic pagination accepts |
| --- | --- |
| Receivers | One or two unmarked main frames. Up to two secondary channels with one frame each. At least one secondary opts in. Include receivers for channels needed in later spans. |
| Paragraphs | Nonempty flat ASCII paragraphs with normal whitespace. Main can have one root paragraph or direct `p` children. Each secondary branch has one paragraph. No atomics. |
| Blocks | Static auto-width blocks with zero horizontal edges. Main has zero vertical edges. Secondary roots permit nonnegative absolute vertical edges. |
| Ordering | Source-ordered chains, transitive ownership and forced boundaries between main paragraphs. |

Unsupported combinations fail before dynamic fitting. For broader content
use fixed receivers. A successful load alone does not establish that an input
can paginate.

## Source and channels

[content.Load](../../pagelayout/content/load.go) computes styles in the original
ancestry, then [routes](../../pagelayout/content/route.go) nonnested block
branches by `flow-into`. Everything left belongs to `main`. An explicit
`flow-into:main` is redundant. A nested route or a route inside an inline-block
is invalid. The template's `flow-from` selects a channel without changing its
font, colors or margins.

[Normalization](../../pagelayout/content/normalize.go) creates the block
structure and anonymous inline groups used for paragraph work. Widths can
remain automatic or percentage-based until a receiver is known. Compare

- `Document.NodeSource` and `TextSource` for original ancestry and decoded bytes,
- `Document.Branches` and `Bank` for the source-ordered queues,
- `Document.Groups` and `Box.Info` for normalized owners, styles and atomic
  children, and
- `SourceEvents` and `EventPositions` for IDs, owning links and breaks.

These views answer different questions. For example, a routed aside still
has its original source parent even when its text belongs to a separate
channel. See [ownership and activation](PAGELAYOUT.md#what-moves-through-the-document)
and the [source inspection example](../../pagelayout/content/README.md#inspect-boxes-groups-and-source-text).

## Text, whitespace and list markers

[GroupInput](../../pagelayout/content/group_input.go) carries processed
paragraph text, style and foreground spans, whitespace policy, source
associations and occurrences of inline objects. Offsets in the processed
UTF-8 string can differ from offsets in a decoded node.

- `normal` collapses eligible whitespace across inline boundaries. The first
  contributor supplies the surviving space's style. `pre` preserves spaces,
  expands a tab to four spaces and preserves line feeds as mandatory breaks.
  `TextSources` maps expansion and collapse back to source.
- Inline scopes govern soft wrapping. The normalized paragraph owner governs
  horizontal text overflow. A `pre` span inside a normal block can still make
  fitting fail. In a preformatted block the physical starting edge stays left
  even for RTL text. Blank lines can consume height without glyphs.
- Compare `AllocationBounds()` with `ContentBounds()`. Permission for text
  overflow leaves height, structural boxes, markers and atomics constrained.
  See [whitespace examples](../../pagelayout/doc/WHITESPACE.md).
- Visible `disc`, `circle` and `square` markers require an LTR item. An item
  can contain RTL text. Use `none` for an RTL item. [Marker metrics and ink](../../pagelayout/content/marker.go)
  are geometric. An outside marker uses the actual first line. An inside
  marker takes space in the paragraph without consuming text bytes. Its
  checkpoint step may advance at the same offset. Follow the exact remainder
  so it appears only once.

## Preparation and fitting services

[content.Prepare](../../pagelayout/content/prepare.go) extracts and preflights
the full set of groups, including empty groups and inline-block interiors.
Failure releases acquired handles in reverse order. Success returns a
`PreparedSnapshot` for inspection and a `PreparationSession` that owns the
executable handles. A fresh load of identical bytes has a different identity.

The [typography backend](../../pagelayout/preparation/typography/README.md#prepare-once-and-lay-out-at-two-widths)
borrows an explicit font resolver and a factory for fresh shaping streams.
Use a uniform `hyphens:none` or `manual` policy per group. The default manual
policy needs an explicit-marker hyphenator. The application supplies fonts
and fallback choices. Pass `prep.FittingAdapter()` to `NewPagination` with
the matching snapshot and session.

The adapter converts CSS pixels to fixed-point [dimensions](../../khipu/dimen/dimen.go)
at 49,152 units per CSS pixel. It rounds finite receiving widths inward and
intrinsic width bounds outward. Complete layout uses nearest rounding and
can retain overflow. A measured bound alone cannot guarantee a finite fit.

For a [custom backend](../../pagelayout/content/README.md#supply-a-custom-backend),
implement preflight, group preparation and release, plus the execution
interfaces needed by the caller. A group fitter must honor cancellation and
a false yield, preserve exact checkpoints and report exhaustive enumeration
accurately. Pagination needs selected line counts and actual placed events
for annotated groups. Consumed bytes alone cannot identify covered anchors.

Serialize execution and closure. A borrowed group handle is usable only
during its callback. `session.Check(prepared)` verifies the pairing and
availability. Use `errors.As` with `*content.PreparationError` for the
stage, owner and source range. Continue to [page selection](PAGELAYOUT.md#fitting-one-page)
or [manual composition](BOXES.md).

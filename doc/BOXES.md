# Composing and filling boxes with tyse-api

Use [tyse-api/compose](../../tyse-api/compose/doc.go) when the
application supplies a region, arranges children or controls the next
receiver. Use the [paginator](PAGELAYOUT.md) when template choice, owning
links and pagespans should drive the document. For changes to drawing after
page selection use the [print API](API.md).

## Choose the input

| Starting material | Entry point | Who owns execution |
| --- | --- | --- |
| A block from a prepared document | [NewLayoutService and NewContent](../../tyse-api/compose/README.md#host-setup) | The service borrows the matching snapshot, session and fitting backend. The host closes the session separately. |
| A literal label or caption | [NewTextService and PrepareText](../../tyse-api/compose/README.md#prepare-supplied-text) | The text service owns the sessions it creates. Resolve any page number before supplying text, a style and a named origin. |
| A mixed-style paragraph | [PrepareGroup](../../tyse-api/compose/README.md#prepare-an-existing-paragraph) | The text service admits one complete eligible `content.GroupInput`. [GroupFromStyledText](../../pagelayout/preparation/typography/styled_text.go) can supply it without a document. |
| A fixed assembly between HTML paragraphs | [`content.LoadOptions.ResolveBox`](../../pagelayout/content/README.md#insert-a-fixed-box-between-paragraphs) | The application binds the box to an empty main-flow block. The paginator places it and `WalkPage` visits its contents. |
| A warning that wraps to the frame width | [`content.LoadOptions.ResolveContainer`](../../pagelayout/content/README.md#declare-a-responsive-host) | Page search borrows the formatter. `WalkPage` replays the [selected interior](../../tyse-api/compose/testdata/proof/responsive-document.svg) after execution closes. |
| An assembly, container or table in a separate region | [Custom block flow](../../tyse-api/compose/README.md#custom-block-flow) | The caller supplies the receiver and binds any callbacks on an execution. |

A [compose.Content](../../tyse-api/compose/content.go) holds available
material, including any exact remainder. A `content.Box` identifies source
material. A `compose.Box` is a finished `layout.Box` with fixed geometry.
Keeping just the finished box suffices for painting. Retain the remainder
separately to continue fitting.

## Fit a prefix or finish the input

- `Intrinsic` reports minimum and maximum content width for the available
  material. These are bounds for choosing a width.
- `Layout` completes the material at a containing width without a height cut.
  It preserves finite overflow. Source widths and margins still apply. A
  detached paragraph uses the given width as its line measure.
- [Fill](../../tyse-api/compose/layout.go) takes finite nonnegative width
  and height in CSS pixels. Use `MostProgress` to select the furthest logical
  endpoint after complete enumeration. Equal endpoints keep the first
  alternative and its checkpoint. `MaxSteps` can bound structural fitting.

From the docrender directory, try the [unequal-width example](../../tyse-api/compose/example_test.go).

```sh
(cd ../tyse-api && go test ./compose -run '^ExampleLayoutService_Fill$' -v)
```

The example uses a test backend with 10 × 10 px cells. `ABCDEFG` in a
30 × 10 receiver yields `ABC`. Passing `selection.Rest()` to the same service
in a 20 × 20 receiver places `DEFG` on two lines. The original input remains
available for a different trial.

| Result | What to do |
| --- | --- |
| Error, cancellation or interrupted enumeration | Discard the invalid selection. Earlier inputs remain usable. |
| `!selection.Progress()` | No box is available. If `Rest().Empty()` is false, change the receiver or stop. Repeating the same request cannot advance it. |
| Progress and nonempty rest | Place `Box()` and carry `Rest()` with the originating service. |
| Progress and empty rest | Place the last box even if its height is zero. |

Use [Content.Items](../../tyse-api/compose/items.go) to inspect remaining
immediate children. If A is finished and B partly consumed, B and C retain
their original ordinals 1 and 2. Only B is continued. `Item.Content()` takes
that child's available portion without advancing its parent. A detached
paragraph is a leaf. It owns its selected inline objects and omits ancestor
decoration. Reconstructing it from `ItemInfo.Box` would lose the checkpoint.

## Arrange finished results

[HBox, VBox and Compose](../../tyse-api/compose/box.go) preserve child
allocations. `HBox` aligns tops. `VBox` aligns left edges. `Compose` takes
explicit placements and allocation. These operations apply no additional
margin collapse. Use `HSpace`, `VSpace` or `EmptyBox` for reusable spacing.

The same visual position can hold different children, but a single native
source obligation cannot be consumed twice. Even empty material counts.
Disjoint exact pieces can be combined. Inspect `*content.CoverageError`
when `errors.Is(err, content.ErrOverlappingContent)` is true. Use
[BoxFragment](../../pagelayout/content/finished_box.go) for detached native
records. A caller-supplied [image box](../../pagelayout/content/image_box.go)
needs a cloneable payload, an explicit size and an [image callback](PAINT.md#drawing-callbacks).

## Supply custom behavior

[NewExecution](../../tyse-api/compose/execution.go) binds callbacks for
one run. A declaration's capability identifies it across copies. Two
declarations with the same name remain distinct.

| Callback | Task | Boundary |
| --- | --- | --- |
| Producer | Prepare or select stable input from supplied parameters and content. | Production precedes formatting. Parameters are ordinary strings. Text preparation needs a configured text service. |
| Formatter | Lay out the required inputs and compose a complete box at the requested width. | Each required input must occur intact in the returned assembly. Intrinsic measurement is a separate optional capability. |
| Fragmenter | Enumerate the legal cuts declared by a finished box. | Use the supplied split request and respect a false yield. A partial set of choices cannot establish exhaustion. |

Use the callback's services only during that call. Nested work shares
cancellation and `MaxWork`. A failed service call aborts the invocation even
if the callback ignores its error. Inspect `*layout.ExtensionError` for the
capability and cause. See the [executable hook example](../../tyse-api/compose/hook_example_test.go).

## Carry custom blocks and tables

`NewBoxContent` fixes an assembly's geometry. `NewContainerContent` requests
a formatter at the resolved interior width. `WithVerticalBreaks` declares
shallow cuts between immediate non-spacer children. Nested groups stay
together. A split leaves fixed geometry in the remainder.

For an independent FIFO, export admitted entries with `Content.FlowBlock()`,
build a register and pass it to [flow.NewBlockFlow](../../tyse-api/flow/block_flow.go).
`FillBlockFlow` selects the most progress. `EnumerateBlockFlow` exposes
alternatives. A partial head can make progress while `Count()` is zero.
Check `Progress()` and call `Accept(originalFlow)` on the chosen selection.
The returned flow is the new version. Applying that selection to the advanced
version fails. This queue has no document activation, template search or
automatic delivery.

[Native tables](../../pagelayout/content/README.md#native-tables-and-repeated-headers)
are ordinarily indivisible. The supported profile uses LTR automatic widths,
separate borders and simple cells without spans or nested tables. To repeat
a header, lay out the table completely, inspect `content.BoxTable` and use
[NewTableContent](../../tyse-api/compose/README.md#repeated-table-headers)
with a bound fragmenter. For five body rows, `Groups: []int{2, 1, 2}` permits
cuts between those three groups. Each receiver needs room for the header,
spacing and at least one group. Only body rows advance. A wider receiver
keeps the existing columns. A narrower one may fail to fit.

Serialize execution, service use and closure. Close the execution separately
from its borrowed services. Finished boxes survive closure while font and
image resources remain valid. Use [`WalkBox`](PAINT.md#drawing-callbacks)
for standalone assemblies. For boxes embedded in a selected page, `WalkPage`
already visits the interior in reading order.

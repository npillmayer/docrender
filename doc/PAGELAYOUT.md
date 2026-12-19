# How pagelayout selects and delivers pages

[`github.com/npillmayer/pagelayout`](../../pagelayout/doc.go) answers two
questions. Which material can fit on each candidate page? Which sequence of
those pages finishes a section of the document at the lowest cost the search
can find? The caller decides how to draw the selected pages.

![Selected pages reach PDF through direct PDF callbacks, neutral callbacks targeting a PDF page, or capture and replay.](diagrams/layout-to-output.svg)

The [diagram](diagrams/layout-to-output.dot) follows runtime delivery.
The application selects the [callback pair](PAINT.md#drawing-callbacks).
See [package dependencies](API.md#current-package-dependencies) for Go imports.

## Follow a complete run

From the docrender directory, run the sibling module's
[executable example](../../pagelayout/shipout_example_test.go). It uses the
Gentium Plus fixture from the neighboring opentype checkout.

```sh
(cd ../pagelayout && go test . -run '^ExamplePagination_Paginate$' -v)
```

The example checks for two spans and two deliveries, numbered 1 and 2, both
using template `body`. The second paragraph has `break-before:page`. Remove
that constraint in your own input and the two paragraphs can share a page.
A span can also require many pages when its material fills several frames.

| Step | Call and source | What to keep |
| --- | --- | --- |
| Load | [template.Load](../../pagelayout/template/load.go) and [content.Load](../../pagelayout/content/load.go) | An immutable catalog of receivers and a separately styled source document. See [inputs](INPUTS.md). |
| Relate | [pagelayout.Plan](../../pagelayout/plan.go) | A `SpanPlan` describing branches, owning links and forced boundaries in this source. |
| Prepare | [content.Prepare](../../pagelayout/content/prepare.go) | A snapshot for inspection and a session for execution. Planning and preparation can occur in either order. |
| Bind | [NewPagination](../../pagelayout/state.go) | A run using that plan, catalog, matching snapshot and session, fitting adapter and selection policy. |
| Select | [run.Paginate(ctx, run.InitialState())](../../pagelayout/document.go) | `DocumentResult`, including the selected spans and an exact completion or retry state. Check the error **and** `Complete()`. |
| Deliver | [span.Selected().Shipout](../../pagelayout/shipout.go) | Synchronous callbacks with frozen pages. The consumer owns drawing and output. |

See the [complete Go helper](../../pagelayout/README.md#paginate-and-deliver-a-document)
for application wiring. To follow the same calls through actual PDF generation,
start at [demo.RenderPDF](../../tytui/demo/pdf.go). The sibling module's
[source guide](../../pagelayout/doc/README.md) links to the detailed input
profiles, fixtures and package examples.

## What moves through the document

A **channel** is a named stream of material. Each channel has a FIFO queue
called a register. A **branch** is a routed subtree in one of those queues.
The residual tree belongs to `main`. A **receiver** is a frame's content
rectangle for a channel. Multiple receivers for the same channel form a
chain in template source order. Two columns can have different widths.

A **pagespan** is the interval of main content between forced boundaries,
together with all the secondary branches it owns, including indirect ones.
For example, one note can own a figure. The following source illustrates
the difference between a link, a channel and a span.

```html
<body style="hyphens:none">
  <p>First chapter <a href="#n" data-flow-anchor>1</a>.</p>
  <p style="break-before:page">Second chapter.</p>
  <aside id="n" style="flow-into:notes">
    See <a href="#f" data-flow-anchor>the illustration</a>.
  </aside>
  <div id="f" style="flow-into:figures">Figure text.</div>
</body>
```

1. `Plan` validates that every secondary branch has exactly one owner and
   the ownership graph is acyclic and rooted in main. A marked link must
   resolve to a unique active branch root. An ordinary link has no such effect.
2. Placing the first covered part of link `1` activates `n`. Placing the
   owning link inside `n` activates `f`. Empty links use their recorded
   position and affinity. Planning alone activates nothing.
3. Activated material can fit on the same page or carry over. The queue stays
   in **branch source order**. An earlier unconsumed entry can block a later
   target even if the later one is active.
4. The first span finishes only when main reaches the boundary and both
   secondary targets drain. The second chapter then starts on a new page.

For this input, `len(plan.Anchors())` is 2. The first entry in
`plan.Spans()` has target IDs 2 and 3. The second has no targets.
These numbers identify branches within this plan.

Use forced `break-before` on block-level main material outside inline-blocks.
`page`, `left`, `right`, `recto` and `verso` all impose the same boundary.
There is no parity adjustment. Initial and coincident breaks do not insert
blank sheets. Inspect [source events](../../pagelayout/content/events.go) and
[logical positions](../../pagelayout/content/positions.go) when a boundary
appears in an unexpected place.

## Fitting one page

[State](../../pagelayout/state.go) is a persistent value tied to one run.
`Info()` reports the span, next page, channel heads, activated branches and
pending targets. Two alternatives can start from the same state. Discarding
one leaves the other's queues and continuation intact.

[PageAttempt](../../pagelayout/page.go) takes a state and one template ID.
It bypasses the search eligibility filter. In the fixed-frame path,
[the enumerator](../../pagelayout/page_arrangements.go) explores placements
across the chains, including shorter prefixes and empty receivers. A
[structural fitter](../../pagelayout/content/fit.go) pairs each frozen
fragment with the exact continuation needed to resume it. Several branches
can share a receiver. [Composition](../../pagelayout/content/compose.go)
resolves their placement and adjoining margins before final fit checks.

An unconsumed paragraph suffix may reflow at the next receiver's width.
Already consumed lines and atomic interiors stay frozen. A logical byte
position, copied box or line count cannot reconstruct the checkpoint.
Use the same fitter and its continuation for low-level fitting, or the
candidate's `Successor()` for another page attempt.

[Content-height templates](INPUTS.md#content-height-receivers) also couple
the space available for main to the secondary material chosen on that page.
In both paths final placement must support every claimed activation. A page
has to advance material. Failed or interrupted enumeration cannot establish
that nothing fits.

| Outcome | Interpretation |
| --- | --- |
| `Constructed` | Inspect the candidate's `Page()`, `Score()` and `Successor()`. A trial alone cannot be shipped. |
| `NoFit` | This template produced no legal advancing arrangement. Check `Obstructions()` and compare another template from the same state. |
| `SpanComplete` | The input was already drained. No page is needed. |

## Comparing a page with a sequence

The [local ranking](../../pagelayout/state.go) keeps one page per template
and starting state. Lower loss wins. A tie favors further logical progress
in main, then in source-channel order, then earlier enumeration. Compare
completed queue entries before progress in the head entry.

[Loss](../../pagelayout/loss.go) combines page cost, underfill, one-line
splits, carried targets and missing main. `Score.Facts` retains the input
measurements. Occupancy uses allocation, including surviving edges and
spacing. `Participating` and `Exempt` explain which frames count toward
underfill. Use `Compare` and checked `Add` for exact costs. One point is
1,000,000 units. Blocked is a distinct value. A low cost alone cannot
establish that a page fits.

For example, the [scoring example](../../pagelayout/loss_example_test.go)
has one half-full main receiver and a newly activated note. The note
contributes a carry penalty immediately. Its receiver participates in
underfill only if that channel has pending material **on entry**. With the
default weights the page costs 1 point, the squared unused fraction costs
0.25 and the carry costs 1, for 2.25 points in total.

[PaginationSearch](../../pagelayout/search.go) explores those local winners
one page depth at a time. In this **illustrative** fixed-frame search,
template A has a large main frame and no notes frame. B has both. The
owning link occurs early enough to activate the note on either first page.
The numbers are example costs chosen to show the search decision.

![A costs less initially but leaves a pending note. B followed by A finishes at total cost 3 instead of 5.](diagrams/span-search.svg)

[Graphviz source](diagrams/span-search.dot)

Width 1 would discard B after round one and leave A → B as the only
completion. At width 2 both first pages survive and B → A wins. A useful
debugging distinction is whether the fit was impossible or a different
sequence was preferred.

- The search ranks accumulated loss, then the lexicographic sequence of
  catalog ordinals. It keeps the best completion separately. A strictly
  positive page cost supplies a lower bound. Only a strictly worse bound
  rules a path out because a tie could still win on catalog order.
- `PaginationConfig.BeamWidth` defaults to 32 unfinished paths after each
  round. A width cut is heuristic. Inspect `HeuristicTruncated()` even on
  success. Without cuts the guarantee is limited to eligible templates and
  the single local winner per template. There is no state merging.
- `Eligible` can reserve a template for an opening page. It must be
  deterministic and must not reenter pagination or use its session.
  `Policy` changes loss weights. `Limits` bounds work. Use context
  cancellation for time limits. See [configuration examples](../../pagelayout/README.md#configure-selection-and-work-limits).

`PaginationSearch` selects just the current span. For manual control call
`AdvanceSpan(sequence.FinalState())` after draining it unless
`DocumentComplete()` is true. `Paginate` repeats this process, preserving
numbering and continuations. It does not revisit an earlier selection to
improve later spans.

## Diagnosing an incomplete document

Always inspect `err` first. With a nil error, `Complete()` can still be false.
Use `result.LastSearch().Outcome()` and `result.LastSearch().Stats()` to
distinguish these cases. An interruption between spans can leave the last
report pointing at the preceding successful search.

| Observation | Action |
| --- | --- |
| `SearchInfeasible` | Inspect channel heads, ownership, receiver sizes and eligibility. No completion exists under the configured search and local page rules. |
| `SearchHeuristicExhausted` | A beam cut left feasibility uncertain. Compare with a wider beam in a new run. |
| Cancellation, work limit or backend failure | Inspect the wrapped cause. A complete `Incumbent()` from an interrupted search is unselected and cannot be delivered. |
| Earlier spans succeeded | `Spans()` contains just the selections made by this invocation. Retain them if retrying. `State()` can resume the same live run at a valid selected boundary or unsuccessful span entry. |

Use `errors.As` with `*pagelayout.PlanError` for owning links and breaks,
or [`*pagelayout.PaginationError`](../../pagelayout/outcomes.go) for the
category, location and cause. A fresh run has a distinct state identity.
There is no automatic widening or retry. A caller requiring a whole document
can withhold every page until `Complete()` is true.

## Shipout

Close preparation once no more fitting or retries are needed. Keep the
borrowed font resources usable. Iterate `result.Spans()` in order and call
`Selected().Shipout(ctx, consumer)` once per span. [Page.Number](../../pagelayout/page.go)
is one-based. `Template()` identifies the selected definition. `Info()`
contains dimensions and page paint. `Frames()` includes the actual resolved
receivers and their frozen fragments, including unused frames.

To see which frames received material, use `TraceFrames` as the consumer
in your application, as in `span.Selected().Shipout(ctx, TraceFrames)`.
It also prints the empty receivers. A frame's fragment count measures
pieces of branches. A piece can contain several paragraphs and inline objects.

```go
package example

import (
    "fmt"

    "github.com/npillmayer/pagelayout"
)

func TraceFrames(page *pagelayout.Page) error {
    for _, frame := range page.Frames() {
        r := frame.Frame.ContentBox
        _, err := fmt.Printf("page %d template %s flow %s at (%g,%g) size %gx%g fragments %d\n",
            page.Number(), page.Template(), frame.Frame.Flow,
            r.X, r.Y, r.W, r.H, len(frame.Fragments()))
        if err != nil {
            return err
        }
    }
    return nil
}
```

For the [two-paragraph example](../../pagelayout/shipout_example_test.go)
this consumer prints one fragment per page.

```text
page 1 template body flow main at (10,10) size 200x120 fragments 1
page 2 template body flow main at (10,10) size 200x120 fragments 1
```

A delivery failure preserves the selected sequence. `DeliveryReport`
distinguishes `CompletedPages()`, `FailedPage()` and `NextPage()`. Cancellation
just after a successful call still counts that page, even the last one.
A failed consumer may already have written bytes. Calling `Shipout` again
starts at the beginning of the sequence. Choose a fresh destination or
handle duplicates explicitly.

Continue with [paint order and coordinates](PAINT.md). For an explicit
queue of custom boxes outside document search see [box composition](BOXES.md).

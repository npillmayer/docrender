# Capture, inspect and change drawing

Use `print` to retain a page for later output or change its drawing before
sending it to a target. A `*pdf.Page` accepts both individual batches and
complete pages. For direct PDF painting, see the [PDF examples](../pdf/README.md).

## Capture a complete page

Pass the temporary target from `CapturePage` to both adapters. Convert the
selected page size from CSS pixels to big points once. Return any traversal
error so an incomplete page is discarded.

```go
package example

import (
    "context"

    pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
    typrint "github.com/npillmayer/docrender/adapter/typography"
    "github.com/npillmayer/docrender/print"
    "github.com/npillmayer/pagelayout"
    paintty "github.com/npillmayer/pagelayout/paint/typography"
    "github.com/npillmayer/typography/render"
)

func Capture(ctx context.Context, selected *pagelayout.Page,
    orderer render.GlyphOrderer) (print.Page, error) {
    info := selected.Info()
    return print.CapturePage(ctx, .75*float64(info.Width), .75*float64(info.Height),
        func(target print.Target) error {
            return paintty.WalkPage(ctx, selected, orderer,
                pgprint.Decorations(target), typrint.FragmentGlyphs(target))
        })
}
```

Use the target only during the callback. For a page you draw yourself,
see the [standalone capture example](page_example_test.go).

## Inspect or rewrite a captured page

Use `Page.Walk` to inspect drawing in paint order. Select by role to find
list markers of every shape. In a rewrite, emit the input once to keep it,
emit nothing to remove it, or emit one or more replacements.

```go
package example

import (
    "context"
    "image/color"

    "github.com/npillmayer/docrender/print"
)

func CountMarkers(page print.Page) (int, error) {
    count := 0
    err := page.Walk(func(op print.Op) error {
        if op.Role() == print.RoleMarker {
            count++
        }
        return nil
    })
    return count, err
}

func Recolor(ctx context.Context, page print.Page, ink color.NRGBA) (print.Page, error) {
    return print.Rewrite(ctx, page, func(op print.Op, emit print.Emit) error {
        switch op.Role() {
        case print.RoleBoxBackground:
            return nil
        case print.RoleText, print.RoleMarker:
            replacement, err := op.WithColor(ink)
            if err != nil {
                return err
            }
            return emit(replacement)
        default:
            return emit(op)
        }
    })
}
```

Call `emit` only during its callback. Keep the original page to compare
versions or apply another change. The [rewrite example](rewrite_example_test.go)
also inserts drawing after an existing border.

## Replay a captured page

Create a destination of the captured size. Replay submits all drawing in
one batch. Check the returned error before serializing the document, since
PDF can reject a font or paint accepted during capture.

```go
package example

import (
    "context"

    "github.com/npillmayer/docrender/pdf"
    "github.com/npillmayer/docrender/print"
)

func AppendCapturedPage(ctx context.Context, doc *pdf.Document, page print.Page) error {
    dst, err := doc.AddPage(page.Size())
    if err != nil {
        return err
    }
    return print.ReplayPage(ctx, page, dst)
}
```

If replay fails, the new destination page still belongs to `doc`.
See [ReplayPage](replay_example_test.go) for an example with a custom target.

## Construct your own operations

Use big points measured right and down from the top left. Set `A: 255`
for opaque paint. Group operations in paint order with `print.NewBatch`
and call `target.Submit(batch)`.

| To draw | Constructor | Inspect with |
| --- | --- | --- |
| Background, border band or square | `NewFillRect` | `op.Rect()` |
| Disc | `NewFillEllipse` | `op.Ellipse()` returns zero stroke width |
| Circle | `NewStrokeEllipse` | `op.Ellipse()` returns centerline bounds and stroke width |
| Positioned glyphs | `NewFontRef` then `NewGlyphRun` | `op.GlyphRun()` then `run.Font()` and `run.Glyph(i)` |

For a circle, inset its bounds by half the stroke width on each side.
See the [PDF marker sample](../pdf/README.md#submit-neutral-batches).
For glyphs, supply the original font bytes, physical em size and captured
font-unit conversion. Pass final glyph origins unchanged.

Run the [construction examples](example_test.go) and page examples from
the module root.

```sh
go test ./print -run '^Example' -v
```

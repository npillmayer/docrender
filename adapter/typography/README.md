# Submit positioned glyphs

Use `typrint.FragmentGlyphs` to send glyphs from a retained typography
result to a `print.Target`. Pass a PDF page to draw immediately or a
[capture target](../../print/README.md#capture-a-complete-page) to inspect
or change the drawing first.

## Submit an existing fragment result

This helper places the fragment origin at (48, 60) big points from the
top left. Keep the result and its fonts available until the call returns.

```go
package example

import (
    typrint "github.com/npillmayer/docrender/adapter/typography"
    "github.com/npillmayer/docrender/print"
    "github.com/npillmayer/typography/render"
)

func SubmitFragment(target print.Target, result *render.FragmentResult) error {
    draw := typrint.FragmentGlyphs(target)
    span := render.IndexRange{End: result.GlyphCount()}
    return draw(result, span, 48, 60)
}
```

Set `span.Start` and `span.End` to select a smaller range. The end index
is exclusive. Each call submits one batch. Inspect each glyph run with
`op.GlyphRun()` and read its font using `run.Font()`. Even transparent
glyphs need their original font resources so you can recolor them later.

## Connect the page walker

When using `paint/typography.WalkPage`, pass `typrint.FragmentGlyphs(target)`
as the glyph callback. The walker supplies the ranges between child boxes
and the final translation in big points. Forward both unchanged. See the
[selected-page example](../pagelayout/README.md#submit-neutral-decoration-and-glyphs).

To draw a retained fragment directly to PDF, use
[`Page.PaintFragmentGlyphs`](../../pdf/README.md#paint-a-retained-fragment).

## Run the example

From the module root, run the [Gentium Plus example](example_test.go).
It builds a fragment and checks glyph placement and font identity.

```sh
go test ./adapter/typography -run '^ExampleFragmentGlyphs$' -v
```

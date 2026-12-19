# docrender

Use docrender to write positioned glyphs, backgrounds, borders and geometric
list markers to PDF. Start with the guide that matches your input.

| I want to… | Example |
| --- | --- |
| Write a PDF from a retained fragment or individual glyphs | [pdf](pdf/README.md) |
| Paint a selected page directly into PDF | [adapter/pagelayoutpdf](adapter/pagelayoutpdf/README.md) |
| Send selected page decorations to a print target | [adapter/pagelayout](adapter/pagelayout/README.md) |
| Send glyph ranges to a drawing target | [adapter/typography](adapter/typography/README.md) |
| Inspect, recolor or filter a page before writing it | [print](print/README.md) |
| Check Latin and Hebrew output with local fonts | [folio-proof](cmd/folio-proof/README.md) |

If you used `PDFDecorations`, [update the import and function name](adapter/pagelayoutpdf/README.md#migrate-an-existing-pdf-caller).
Callers of `pagelayout.Decorations(target)` keep their existing import.

## Development setup

Use Go 1.27.4 or newer. Keep the local modules listed in the
[`replace` directives](go.mod) alongside this checkout. The font examples
use fixtures in `../opentype/testdata/fonts`. Run commands from the
docrender directory unless a different directory is specified.

## Normal PDF output

### Create a PDF directly

Save this program as `main.go` in a new directory under the module and run
`go run .` there. It writes a blue bar to `example.pdf` without loading fonts.

```go
package main

import (
    "bytes"
    "image/color"
    "os"

    "github.com/npillmayer/docrender/pdf"
)

func main() {
    var doc pdf.Document
    page, err := doc.AddPage(240, 160)
    if err != nil {
        panic(err)
    }
    blue := color.NRGBA{R: 36, G: 80, B: 121, A: 255}
    if err := page.FillRect(24, 24, 192, 8, blue); err != nil {
        panic(err)
    }
    var data bytes.Buffer
    if _, err := doc.WriteTo(&data); err != nil {
        panic(err)
    }
    if err := os.WriteFile("example.pdf", data.Bytes(), 0o644); err != nil {
        panic(err)
    }
}
```

All dimensions are big points (1/72 inch). Measure from the top left, with
Y increasing downward. Add and paint each page before calling `WriteTo`.
For text, supply the static TrueType font used to position the glyphs.

### Run the HTML-to-PDF integration

From the sibling **tytui** module, run the embedded two-page example.

```sh
go run ./demo/cmd/two-page-pdf
```

Open `output/pdf/two-page-demo.pdf`. To supply HTML, CSS, templates and
fonts, follow the [file-based notebook](../tytui/demo/testdata/notebook/README.md).

## Inspect or change a page

Use [print](print/README.md) to capture drawing, inspect it with `Page.Walk`
or change it with `Rewrite`. Replay the result to a PDF page of the same size.

Try removing backgrounds and recoloring text and list markers from **tytui**.

```sh
go run ./demo/cmd/two-page-pdf \
  -html demo/testdata/outside-list.html \
  -template demo/testdata/outside-list-template.html \
  -suppress-backgrounds -text-color '#204060' \
  -o output/pdf/rewritten.pdf
```

See the [example index](doc/README.md) for more runnable examples.

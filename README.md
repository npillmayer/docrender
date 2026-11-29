# docrender

Docrender writes positioned glyphs and simple box decoration to PDF. It consumes
completed typography and pagelayout output; the chosen shaper and layout stages
remain authoritative for glyph selection, positions and paragraph painting.

| Package | Use it for |
| --- | --- |
| [`pdf`](pdf/README.md) | Creating PDF pages, painting retained glyph results or individual glyphs, filling rectangles and serializing a document. |
| [`adapter/pagelayout`](adapter/pagelayout/README.md) | Connecting resolved page, frame and box decoration to a PDF page alongside pagelayout's typography paint bridge. |
| [`cmd/folio-proof`](cmd/folio-proof/README.md) | Running a small fixed-row glyph/paint proof against explicit local fonts. |

## Run the HTML-to-PDF integration

[`tytui/demo`](../tytui/demo/README.md) is the runnable integration playground.
It loads HTML/CSS and page templates, selects actual pagelayout pages, and connects
the typography bridge and `PDFDecorations` to the PDF backend. From the **tytui
module directory**:

```sh
go run ./demo/cmd/two-page-pdf
```

This produces `output/pdf/two-page-demo.pdf` using embedded two-page inputs and
an explicit sibling Gentium Plus font. The
[file-based notebook](../tytui/demo/testdata/notebook/README.md) supplies separate
HTML, page-template, content CSS, template CSS and tycli-compatible font-mapping
files. The demo guide documents the input flags and output-publication behavior.
New pipeline examples and interactive experiments belong in tytui; reusable
rendering behavior belongs in the libraries here.

## Create a PDF directly

This complete program creates one page with an opaque rectangle. It needs no
fonts and leaves destination I/O to the application:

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
    page, err := doc.AddPage(240, 160) // big points, 1/72 inch
    if err != nil {
        panic(err)
    }
    if err := page.FillRect(24, 24, 192, 8, color.NRGBA{R: 36, G: 80, B: 121, A: 255}); err != nil {
        panic(err)
    }
    var data bytes.Buffer
    if _, err := doc.WriteTo(&data); err != nil {
        panic(err)
    }
    if err := os.WriteFile("example.pdf", data.Bytes(), 0644); err != nil {
        panic(err)
    }
}
```

The [PDF guide](pdf/README.md) shows retained-fragment and individual-glyph use.
The [pagelayout guide](adapter/pagelayout/README.md) shows how to consume selected
pages without adding another traversal or coordinate transform.

## Supported output and ownership

- Coordinates use big points with a top-left origin and Y downward. Submission
  order is paint order; each glyph's settled position is preserved.
- Fonts must expose retained resources and use static, single-face monochrome
  TrueType outlines. Programs are embedded in full and shared across sizes/pages
  within a document. CFF, collections and variable/color fonts are unsupported.
- Direct glyph/rectangle calls use opaque RGB. Fragment submission skips fully
  transparent glyphs. The decoration adapter accepts opaque/transparent
  backgrounds and square solid borders with a common visible color. Partial
  alpha and richer paint are unsupported.
- Use each document serially. Successful glyph submission retains private PDF
  resources, not the source result or upstream font services. A write failure
  can leave partial destination bytes; retry with a fresh destination.

Semantic text, tagging and extraction guarantees are deferred. The existing
paragraph painting rules are preserved; these APIs do not choose a display-list
representation. See the [status overview](doc/STATUS.md) for scope and remaining
work, and the [backend audit](doc/folio_pdf_backend_integration_brief.md) for
Folio-specific implementation details.

## Development setup

Use **Go 1.27.4 or newer**. Folio is pinned to **v0.11.0**. The checked-in
`go.mod` uses local sibling replacements for the typesetting modules; keep those
checkouts alongside docrender. Font examples/tests use explicit fixtures from
`../opentype/testdata/fonts`, without system font discovery.

From this module directory:

```sh
go test ./...
go vet ./...
```

The package guides link to compilable Go examples. To run just the examples,
use `go test ./pdf ./adapter/pagelayout -run '^Example'`.

# docrender

Docrender supplies neutral immutable drawing values and writes positioned glyphs
and simple box decoration to PDF. It consumes completed typography and pagelayout
output; the chosen shaper and layout stages remain authoritative for glyph
selection, positions and paragraph painting.

| Package | Use it for |
| --- | --- |
| [`print`](print/README.md) | Constructing immutable drawing values, capturing complete pages, rewriting their operations without changing the source and replaying each page as one batch. `Target` defines delivery; `CapturePage` supplies a temporary capture target and `pdf.Page` consumes batches for output. |
| [`adapter/typography`](adapter/typography/README.md) | Converting selected `FragmentResult` glyph ranges into neutral batches for a caller-provided `print.Target`, preserving paragraph painting. |
| [`pdf`](pdf/README.md) | Creating PDF pages, consuming neutral batches with complete-batch validation, painting through the direct APIs and serializing a document. |
| [`adapter/pagelayout`](adapter/pagelayout/README.md) | Converting resolved page, frame and box decoration to neutral batches, or using the existing direct PDF binding. |
| [`cmd/folio-proof`](cmd/folio-proof/README.md) | Running a small fixed-row glyph/paint proof against explicit local fonts. |

## Run the HTML-to-PDF integration

[`tytui/demo`](../tytui/demo/README.md) is the runnable integration playground.
It loads HTML/CSS and page templates, selects actual pagelayout pages, and connects
the typography bridge through neutral decoration/glyph adapters to
`print.CapturePage`. Each complete page then reaches `pdf.Page.Submit` as one
batch through `print.ReplayPage`. From the **tytui module directory**:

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

## Supported PDF output and ownership

- Coordinates use big points with a top-left origin and Y downward. Submission
  order is paint order; each glyph's settled position is preserved.
- Fonts must expose retained resources and use static, single-face monochrome
  TrueType outlines. Programs are embedded in full and shared across sizes/pages
  within a document. CFF, collections and variable/color fonts are unsupported.
- Direct glyph/rectangle calls use opaque RGB. Fragment submission skips fully
  transparent glyphs. The direct PDF decoration adapter accepts opaque/transparent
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

The neutral `print` package has its own construction and ownership contracts.
`adapter/typography.FragmentGlyphs` and `adapter/pagelayout.Decorations` connect
the existing glyph and decoration callbacks to a caller-provided `print.Target`.
`pdf.Page.Submit` implements this target with staged font preparation and
complete-batch validation. The demo uses this path for both embedded and file inputs.
The demo uses `print.CapturePage` and `print.ReplayPage`, capturing each complete
immutable page before creating its PDF destination and delivering it as one
validation batch. Rewriting and transformed page composition remain separate work.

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
use `go test ./print ./pdf ./adapter/pagelayout ./adapter/typography -run '^Example'`.

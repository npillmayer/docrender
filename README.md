# docrender

Docrender writes completed typography and simple box decoration to PDF. The
chosen shaper and layout stages remain authoritative for glyph selection,
positions and paragraph painting. HTML/CSS loading and pagination belong to the
upstream modules; docrender consumes their results.

Choose the guide for the work you want to do:

| Your goal | Start here |
| --- | --- |
| Produce a PDF from settled glyphs or selected pages | [Normal PDF output](#normal-pdf-output), then the [PDF package](pdf/README.md). No print-operation inspection or rewriting is required. |
| Inspect, retain or change drawing before output | [Advanced: the print extension API](#advanced-the-print-extension-api), then the [print package](print/README.md). |

## Normal PDF output

Start with `pdf.Document`, add pages, paint the completed material, and call
`WriteTo` after all pages succeed. Use `Page.PaintFragmentGlyphs` for a retained
typography fragment, or `BindFont` and `Page.PaintGlyphs` for individual positioned
glyphs. `Page.FillRect` supplies simple decoration.

For selected pagelayout pages, use
[`PDFDecorations` with `Page.PaintFragmentGlyphs`](adapter/pagelayout/README.md#connect-a-selected-page-directly-to-pdf)
in the existing `paint/typography.WalkPage` bridge. That bridge owns box traversal
and atomic interiors. Your application owns the document, page delivery and
destination I/O. This route needs no `print.Page`, `Transform` or custom `Target`.

### Create a PDF directly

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

### Run the HTML-to-PDF integration

[`tytui/demo`](../tytui/demo/README.md) is the runnable integration playground.
It loads HTML/CSS and page templates, selects actual pagelayout pages and writes
PDF using the existing typography bridge. From the **tytui module directory**:

```sh
go run ./demo/cmd/two-page-pdf
```

This produces `output/pdf/two-page-demo.pdf` using embedded two-page inputs and
an explicit sibling Gentium Plus font. The
[file-based notebook](../tytui/demo/testdata/notebook/README.md) supplies separate
HTML, page-template, content CSS, template CSS and tycli-compatible font-mapping
files. Use these inputs and the normal command when you just want PDF output.

Internally the demo uses neutral adapters, `CapturePage` and `ReplayPage` for
complete-page validation. Those are its orchestration choices; running the demo
does not require implementing a print policy. Rewriting is disabled by default.
The demo guide documents input flags and complete-output publication. New
pipeline examples belong in tytui; reusable rendering belongs in these libraries.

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

## Advanced: the print extension API

Use [`docrender/print`](print/README.md) when you want access to print material
before a backend consumes it: inspect operations and font references, remove
backgrounds, recolor glyph runs, insert drawing or retain a page for later output.
The extension operates on completed drawing, with immutable values and no new
shaping or CSS traversal.

The usual workflow is:

1. Feed the [neutral decoration](adapter/pagelayout/README.md#submit-neutral-decoration-and-glyphs)
   and [glyph](adapter/typography/README.md) adapters to `print.CapturePage`.
2. Inspect the result with `Page.Walk`, or create a changed page with `Rewrite`.
   A transform emits zero, one or multiple operations to delete, keep, replace
   or insert drawing. The original page remains usable.
3. Create the destination PDF page from `Page.Size()` and call `ReplayPage`.
   The existing `pdf.Page` implements `print.Target`; no custom target is needed
   for PDF output. Implement a target only if you need a different consumer.

For a runnable example, from the **tytui module directory**:

```sh
go run ./demo/cmd/two-page-pdf \
  -suppress-backgrounds -text-color '#204060' \
  -o output/pdf/rewritten.pdf
```

Both options work with the embedded and file-based examples. Suppression removes
page/frame/box backgrounds while retaining borders; recoloring changes glyph paint
without changing fonts, positions or order. Omit the flags for the original output.

Capture and rewrite publish a complete immutable result or return an invalid
page. They validate neutral data, so PDF can still reject unsupported fonts or
paint. Replay submits one complete-page batch for PDF validation; serialization
and publication of the output file remain the application's responsibility.
Direct painting validates each call, and direct neutral submission validates each
batch; neither acquires a whole-page guarantee merely by using the PDF backend.

Neutral adapters can also submit straight to `pdf.Page` without capturing or
rewriting anything. The shared batch boundary supports both kinds of client;
retained pages and transformations are optional. See the [print guide](print/README.md)
for API examples and the [extension design](doc/PRINT_EXTENSION_API_DESIGN.md)
for detailed ownership, ordering and failure contracts. Page composition,
transformed playback and a public display-list representation remain open.

The [documentation index](doc/README.md) separates client guides from pipeline
design notes. [`cmd/folio-proof`](cmd/folio-proof/README.md) is a smaller direct-PDF
proof using fixed rows, useful for inspecting the font/backend boundary.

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

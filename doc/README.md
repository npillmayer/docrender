# From HTML to a PDF

Start with the [development setup](../README.md#development-setup). These
examples run from the docrender module root. Links to neighboring modules
resolve in the same sibling checkout layout as the local Go replacements.
[`pagelayout`](../../pagelayout/README.md) fits styled material into page
templates and delivers selected pages. Use `docrender` to turn the painting
callbacks into drawing operations or a PDF.

## Follow one document

Run the pagination example on its own, then generate a complete example
with the sibling tytui application. Use a fresh directory for the output.

```sh
(cd ../pagelayout && go test . -run '^ExamplePagination_Paginate$' -v)
out=$(mktemp -d)
(cd ../tytui && go run ./demo/cmd/two-page-pdf -o "$out/notebook.pdf")
printf '%s\n' "$out/notebook.pdf"
```

Open the PDF alongside the [content](../../tytui/demo/testdata/two-page.html)
and [template](../../tytui/demo/testdata/two-page-template.html). Find the
inline card, the small colored square and the article border that continues
onto the second sheet. Follow [RenderPDF](../../tytui/demo/pdf.go) to see
where each selected page is captured and replayed.

| To understand or change | Start here |
| --- | --- |
| The path from two HTML files to a sequence of pages | [Pagination walkthrough and flow diagram](PAGELAYOUT.md) |
| Template constraints, CSS, whitespace, fonts and paragraph preparation | [Layout inputs](INPUTS.md) |
| Which note goes on which page, or why pagination stopped | [Ownership and spans](PAGELAYOUT.md#what-moves-through-the-document) and [search outcomes](PAGELAYOUT.md#diagnosing-an-incomplete-document) |
| A custom box in HTML or a separate region | [Choosing the input](BOXES.md#choose-the-input) and [drawing callbacks](PAINT.md#drawing-callbacks) |
| Missing borders, duplicate inline objects or misplaced text | [Paint order and coordinates](PAINT.md) |
| RTL marks, ligatures, hyphens or text color | [Positioned glyphs](GLYPHS.md) |
| Inspecting, changing or replaying drawing after layout | [Print extension API](API.md) and [package dependencies](API.md#current-package-dependencies) |
| PDF coordinates, supported fonts or output failures | [PDF backend](PDF.md) and [private CFF1 reader](CFF1_PREPARATION.md) |

## Try a smaller example

| Task | Example |
| --- | --- |
| Write a PDF without fonts | [Create a PDF directly](../README.md#create-a-pdf-directly) |
| Place a fragment by its first baseline | [Paint a retained fragment](../pdf/README.md#paint-a-retained-fragment) |
| Use a known glyph ID and sized font | [Paint individual glyphs](../pdf/README.md#paint-individual-positioned-glyphs) |
| Draw a circular list marker | [Submit a batch](../pdf/README.md#submit-neutral-batches) |
| Paint a page with child boxes directly into PDF | [Connect a selected page to PDF](../adapter/pagelayoutpdf/README.md#connect-a-selected-page-directly-to-pdf) |
| Send a page to a print target | [Pair decoration and glyph callbacks](../adapter/pagelayout/README.md#submit-neutral-decoration-and-glyphs) |
| Update a caller of `PDFDecorations` | [Migrate an existing PDF caller](../adapter/pagelayoutpdf/README.md#migrate-an-existing-pdf-caller) |
| Submit part of a paragraph | [Choose a glyph range](../adapter/typography/README.md#submit-an-existing-fragment-result) |
| Count markers, recolor text or remove backgrounds | [Inspect and rewrite a page](../print/README.md#inspect-or-rewrite-a-captured-page) |
| Add a captured page to a PDF document | [Replay a page](../print/README.md#replay-a-captured-page) |

Run the docrender examples and generate the [Latin and Hebrew proof](../cmd/folio-proof/README.md)
to check glyph positioning independently of page selection.

```sh
go test ./... -run '^Example' -v
go run ./cmd/folio-proof
```

To change the application inputs try the [file-based notebook](../../tytui/demo/testdata/notebook/README.md).
To keep the selected layout and change only drawing, try [recoloring a list](../README.md#inspect-or-change-a-page).

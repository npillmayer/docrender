# Folio glyph proof

`folio-proof` writes a two-page PDF demonstrating retained typography fragments,
positioned glyphs and opaque rectangle paint. It includes Latin ligatures,
shaped spacing, Hebrew marks, several font sizes and colors. Rows are placed
explicitly by the command; it does not perform pagination or CSS paint traversal.

This command demonstrates the direct PDF APIs and needs no print extension
policy. For library use, start with the [normal PDF guide](../../pdf/README.md).
For inspecting or modifying completed print material, use the separate
[print extension guide](../../print/README.md); the tytui demo's optional
background-suppression and text-color flags exercise that path.

For actual HTML/CSS page layout, use the
[tytui PDF demo](../../../tytui/demo/README.md), including its
[file-based notebook](../../../tytui/demo/testdata/notebook/README.md).

## Run

With the [module's development setup](../../README.md#development-setup), run
from the **docrender module directory**:

```sh
go run ./cmd/folio-proof
```

The command prints the output path on success. Its defaults are:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-o` | `output/pdf/folio-proof.pdf` | Output PDF; parent directories are created. |
| `-latin` | `../opentype/testdata/fonts/GentiumPlus-R.ttf` | Explicit local Latin font. |
| `-hebrew` | `../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf` | Explicit local Hebrew font. |

All relative paths resolve from the current working directory. The command
does not search installed fonts or download replacements. Custom fonts must
provide the demonstrated text coverage, satisfy the OpenType loader, and meet
the PDF backend's static TrueType profile.

To select a destination and fonts explicitly:

```sh
go run ./cmd/folio-proof \
  -o /tmp/folio-proof.pdf \
  -latin ../opentype/testdata/fonts/GentiumPlus-R.ttf \
  -hebrew ../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf
```

Use `go run ./cmd/folio-proof -h` to inspect the flags. Font, rendering or output
errors are reported to stderr with a nonzero exit status. Serialization completes
in memory before the destination is opened. The final write replaces an existing
file directly; it is not an atomic rename and a write failure may leave partial
output. The tytui demo provides temporary-file publication when that is needed.

## Inspect the output

With Poppler and qpdf installed, these optional commands render both pages and
check PDF structure:

```sh
mkdir -p /tmp/folio-proof-preview
pdftoppm -r 110 -png output/pdf/folio-proof.pdf /tmp/folio-proof-preview/page
qpdf --check output/pdf/folio-proof.pdf
```

Inspect ligatures, mark positioning, colors and spacing visually. Semantic text
and extraction are outside the proof's scope. Generated PDFs belong under
`output/` or another chosen destination, not among source fixtures.

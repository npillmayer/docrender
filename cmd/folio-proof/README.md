# Generate a two-page font proof

From the [docrender module root](../../README.md#development-setup), run the
command with its default font fixtures.

```sh
go run ./cmd/folio-proof
```

Open `output/pdf/folio-proof.pdf`. Check Latin ligatures and spacing on
page one, then Hebrew marks and right-to-left placement on page two.

## Choose fonts and output

```sh
go run ./cmd/folio-proof \
  -o /tmp/folio-proof.pdf \
  -latin ../opentype/testdata/fonts/GentiumPlus-R.ttf \
  -hebrew ../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf
```

| Flag | Default |
| --- | --- |
| `-o` | `output/pdf/folio-proof.pdf` |
| `-latin` | `../opentype/testdata/fonts/GentiumPlus-R.ttf` |
| `-hebrew` | `../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf` |

Use static TrueType fonts covering the sample text. Relative paths start
at the working directory. Choose a new output path to preserve an existing
file. The command creates missing parent directories and replaces the file
directly. A write failure can leave a partial PDF.

## Check the PDF

With qpdf installed, check the default output and confirm it has two pages.

```sh
qpdf --check output/pdf/folio-proof.pdf
qpdf --show-npages output/pdf/folio-proof.pdf
```

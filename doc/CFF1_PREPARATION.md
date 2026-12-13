# CID-keyed CFF1 preparation

The private reader handles static, single-face, monochrome OpenType fonts
containing CID-keyed CFF1 and Type 2 charstrings. **[PDF output](PDF.md)
accepts only TrueType.** Parsing a CFF table provides metadata for inspection.
There is no CFF glyph encoder or PDF object builder.

## Private font boundary

[`pdf/font.go`](../pdf/font.go) separates the parsed SFNT face from its
format-specific state. Metrics, glyph-count checks and descriptor normalization
use the face directly. Only TrueType encoding and embedding use a private
Folio `EmbeddedFont`. Each document owns its mutable font usage, while
sized bindings within one document share their exact program.

[`prepareFontProgram`](../pdf/sfnt.go) copies the input and prepares either
TrueType embedding state or CFF metadata. It registers no document resources.
The public binding path rejects OTTO data in `prepareOutputFont` before
parsing. CFF metadata cannot reach the TrueType encoder or object builder.

The [CFF reader](../pdf/cff.go) owns a read-only record with these fields.

- The complete original CFF table and its font name.
- Registry, Ordering and Supplement, resolving both standard and custom SIDs.
- The charset mapping each glyph ID (GID) to a character identifier (CID),
  including implicit GID 0 / CID 0 (`.notdef`).
- The glyph-to-font-dictionary selection and optional per-FD matrices.
- The top-level matrix, including its CFF default when omitted.

The CFF table is copied independently of the parsed SFNT snapshot. None of its
slices or metadata is exposed publicly. Preparation neither mutates the caller's
bytes nor registers used glyphs, resource names or page output.

## Validation and limits

The private SFNT inspection checks directory bounds, duplicate tags and outline
consistency. Collections, CFF2, variable/color formats and non-SFNT containers are
excluded. Folio supplies ordinary SFNT metric parsing from the same exact bytes.

The CFF reader checks INDEX bounds and offset order, required DICT operand types,
a single font, CID-keyed ROS, Type 2 charstrings, and agreement between CharStrings
count and `maxp`. Charset formats 0/1/2 support nonidentity, nonmonotonic and sparse
CIDs, reject duplicate CIDs, and respect CIDCount. FDSelect formats 0/3 must cover
all glyphs and refer to existing font dictionaries. Each FD's Private DICT and
local subroutine INDEX, plus the Global Subrs INDEX, have checked structure.
Matrices must have six finite operands and a finite, nonzero determinant.

Malformed required structures wrap `pdf.ErrInvalidInput`. Excluded profiles wrap
`pdf.ErrUnsupported`. Failure returns no partial preparation record. Underlying
Folio parse errors retain their causes. The [decoder](../pdf/cff_decode.go)
and [mapping checks](../pdf/cff_mapping.go) validate metadata only. They
neither execute charstrings and subroutines nor validate their drawing
instructions. Matrix composition and compatibility with PDF em scaling
are outside these checks.

The data formats follow [Adobe Technical Note #5176](https://adobe-type-tools.github.io/font-tech-notes/pdfs/5176.CFF.pdf)
and the [OpenType CFF specification](https://learn.microsoft.com/en-us/typography/opentype/spec/cff).
The [standard SID table](../pdf/cff_strings.go) uses the Unlicense option of
go-text/typesetting v0.3.3.

## Fixtures and verification

[`cff_fixture_test.go`](../pdf/cff_fixture_test.go) builds a deterministic,
self-contained four-glyph font with original rectangular outlines. GIDs
`0, 1, 2, 3` map to CIDs `0, 412, 413, 7` across two font dictionaries.
Variants exercise all supported charset and FDSelect formats. The SFNT wrapper
has checksums, metrics and a small cmap, with no installed-font dependency.
An independent `golang.org/x/image/font/sfnt` parse and outline load validate the
fixture. Outline extraction occurs only in that test.

[Focused tests](../pdf/cff_test.go) cover ownership, malformed offsets,
truncation, duplicate CIDs, font-dictionary selection, strings, matrices,
excluded formats and public CFF rejection without partial batch effects.
The fixture omits the shaping loader's GSUB/GPOS tables. Use it for backend
tests only. Run these checks from the docrender module directory.

```sh
go test ./pdf -count=1
go test ./pdf -run '^$' -fuzz '^FuzzPrepareCFF$' -fuzztime=15s -parallel=2
```

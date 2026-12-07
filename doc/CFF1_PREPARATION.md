# CID-keyed CFF1 preparation

Implemented on 7 December 2026: the first internal preparation step for static,
single-face, monochrome OpenType fonts containing CID-keyed CFF1 and Type 2
charstrings. **PDF output still accepts only the existing TrueType profile.**
There is no new public API or client option in this change.

## Private font boundary

[`pdf/font.go`](../pdf/font.go) separates the parsed SFNT face from its
format-specific state. Metrics, glyph-count checks and descriptor normalization
use the face directly. TrueType encoding and embedding continue to use a private
Folio `EmbeddedFont`. Independent documents still have independent mutable font
usage, while sized bindings within one document share their exact program.

`prepareFontProgram` copies the input and prepares either TrueType embedding
state or CFF metadata. It registers no document resources. The public binding
path checks the narrower `checkFontProfile` gate first, so prepared CFF metadata
cannot reach the TrueType encoder or object builder.

[`pdf/cff.go`](../pdf/cff.go) prepares an owned, read-only record containing:

- The complete original CFF table and its font name.
- Registry, Ordering and Supplement, resolving both standard and custom SIDs.
- The GID-to-CID charset, including implicit GID 0 / CID 0 (`.notdef`).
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

Malformed required structures wrap `pdf.ErrInvalidInput`; excluded profiles wrap
`pdf.ErrUnsupported`. Failure returns no partial preparation record. Underlying
Folio parse errors retain their causes. This is a bounded metadata reader, not a
complete font sanitizer: charstrings and subroutines are not executed or checked
for valid drawing instructions. Matrix composition and compatibility with PDF
em scaling are also deferred to the output implementation.

The data formats follow [Adobe Technical Note #5176](https://adobe-type-tools.github.io/font-tech-notes/pdfs/5176.CFF.pdf)
and the [OpenType CFF specification](https://learn.microsoft.com/en-us/typography/opentype/spec/cff).
The standard SID table in `cff_strings.go` uses the Unlicense option of
go-text/typesetting v0.3.3; the reader adds no external parser dependency.

## Fixtures and verification

[`cff_fixture_test.go`](../pdf/cff_fixture_test.go) builds a deterministic,
self-contained four-glyph font with original rectangular outlines. GIDs
`0, 1, 2, 3` map to CIDs `0, 412, 413, 7`; glyphs use two font dictionaries.
Variants exercise all supported charset and FDSelect formats. The SFNT wrapper
has checksums, metrics and a small cmap, with no installed-font dependency.
An independent `golang.org/x/image/font/sfnt` parse and outline load validate the
fixture; outline extraction occurs only in that test.

Focused tests cover ownership, malformed offsets, truncation, duplicate CIDs,
font-dictionary selection, strings, matrices, excluded formats and the continued
public CFF rejection without partial batch effects. A fuzz target exercises the
CFF preparation boundary. Run from the docrender module directory:

```sh
go test ./pdf -count=1
go test ./pdf -run '^$' -fuzz '^FuzzPrepareCFF$' -fuzztime=15s -parallel=2
```

The fixture intentionally does not supply the shaping loader's GSUB/GPOS tables;
it is backend test material, not the later `tytui/demo` integration font.

## Subsequent work

The next step must implement GID-to-CID emission, a CFF PDF resource builder,
CID-indexed widths, actual collection metadata and full CFF-table embedding.
Validate scaling and the complete output before opening the public acceptance
gate. Then exercise the direct and neutral adapters and add a real CFF example
to `tytui/demo` with visual verification.

CFF2, name-keyed CFF, subsetting and semantic text remain outside this work.
Paragraph painting and display-list representation are unaffected.

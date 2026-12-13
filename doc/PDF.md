# PDF output and embedded fonts

A zero `pdf.Document` owns pages, output streams and font programs. Use one
document serially. Keep its pages attached to it and avoid copying either
after use. [AddPage](../pdf/document.go) takes width and height in big points
(1/72 inch), each between 0.000001 and 14,400 inclusive. For a selected
template page multiply the CSS dimensions by 0.75. For a captured page use
`print.Page.Size()` directly.

## Choosing an entry point

| Input | Call | Caller supplies |
| --- | --- | --- |
| Simple geometry | [Page.FillRect](../README.md#create-a-pdf-directly) | Top-left rectangle and opaque color |
| Known glyph IDs | [Document.BindFont and Page.PaintGlyphs](../pdf/README.md#paint-individual-positioned-glyphs) | Sized font for this document, absolute origins and opaque colors |
| Selected typography range | [Page.PaintFragmentGlyphs](../pdf/README.md#paint-a-retained-fragment) | Result, half-open range and translation in big points |
| Mixed operations | [Page.Submit](../pdf/README.md#submit-neutral-batches) | An ordered batch of fills, ellipse strokes and glyph runs |
| Captured logical page | [print.ReplayPage](../print/README.md#replay-a-captured-page) | Matching destination page and captured drawing |

The last three paths permit fully transparent paint and skip its ink.
Partial alpha is unsupported. In a batch even a transparent operation must
have valid geometry. Empty runs and transparent runs require no font parse.
A visible run needs a representable size, matching scale and valid GIDs.
A direct primitive requires opaque paint.

## Font identity and ownership

A GID has meaning in the exact program that produced it. A family name,
file path or fallback with similar metrics cannot reproduce that choice.
[Binding](../pdf/font.go) uses the retained bytes from a
[ResourceFace](../../typography/font/identity.go) or a captured `print.FontRef`.
Check the following identities separately.

- A [resource](../../typography/fontresource/resource.go) has provenance.
  The face's advertised identity must match its resource.
- SHA-256 identifies the binary. Equal bytes from different origins can
  share one private parsed program and glyph usage set within a document.
- A `pdf.Font` binds that program at one size in one document. The conversion
  from font units to big points must match the em size and program units per
  em. Two sizes can share a program. A zero or foreign binding is invalid.

The backend reads and parses the binary independently of the shaper.
Once bound, drawing and serialization require no upstream font service.
Only used programs are embedded. Independent documents have independent
mutable state. The [output gate](../pdf/sfnt.go) accepts static single-face
monochrome TrueType. Collections, variable and color fonts and CFF output
are unsupported. The [CID-keyed CFF1 reader](CFF1_PREPARATION.md) is private.

## What goes into the content stream

[Glyph drawing](../pdf/document.go) emits the chosen GID through Folio's
`EncodeGIDs` and `ShowTextHex`. Each glyph receives an upright absolute
text matrix at `(x, pageHeight − y)`. Nominal widths remain font metadata.
The next origin comes from layout, including for marks and ligatures.

Rectangles use `pageHeight − y − height` for their bottom edge.
[Ellipses](../pdf/ellipse.go) use the center and half-extents. A stroke's
rectangle describes its centerline. Validation accounts for half the stroke
on each side. Saving and restoring graphics state keeps the stroke width and
color local to the operation.

## Folio integration

The [module dependency](../go.mod) supplies Folio v0.11.0. The backend uses
its content stream, embedded font and document writer, building the page tree
and resource dictionaries locally. Two integration details matter when
reviewing [TrueType object construction](../pdf/truetype.go).

1. GID-only registration gives Folio placeholder rune values. Its generated
   subset can contain duplicate cmap segments. The registration callback
   replaces the `FontFile2` payload with the exact full program, updates
   `Length1` and removes the subset tag where appropriate. This costs file
   size and the work of building a temporary subset. It preserves glyph IDs
   without inventing Unicode.
2. The descriptor callback scales ascent, descent, cap height and bounding
   box from design units to the PDF 1,000-unit em. It leaves placement alone.

The font dictionary drops the placeholder `ToUnicode` reference. The output
preserves the visual selection. It provides no guarantee of copy, search,
reading order, tagging or accessibility. The [glyph result](GLYPHS.md)
does not contain enough information to synthesize those mappings.

## Failure boundaries and serialization

[Submit](../pdf/target.go) stages programs and validates **all** operations
before encoding a glyph. Encoding itself updates the used-glyph set. A late
bad ID must leave the page stream, names, bindings and usage sets untouched.
The same call-level guarantee applies to direct painting. Earlier successful
calls and an already added page remain. For one validation boundary around
all drawing on a page, replay a captured page as one batch.

Use `errors.Is` with `pdf.ErrInvalidInput` or `pdf.ErrUnsupported`. Batch
errors also preserve the [print categories](API.md#target-validation-and-pdf-output)
and identify the operation and applicable glyph index.

[WriteTo](../pdf/write.go) requires at least one page and a caller-owned
writer. It builds a fresh PDF 1.7 object graph, shares used fonts across pages
and lists only the resources each page uses. A short write can leave partial
bytes. Retry with a fresh destination. The document can also receive more
paint and be serialized again.

Run the [font proof](../cmd/folio-proof/README.md) to check Latin ligatures
and Hebrew marks. For resource reuse, stream contents and failure behavior
see [document tests](../pdf/document_test.go) and [batch tests](../pdf/target_test.go).

```sh
go test ./pdf -run 'Test(TwoPage|Submit|WriteFailure|Binding|SameProgram)'
```

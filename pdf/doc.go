// Package pdf writes PDF 1.7 documents from positioned glyphs and geometric
// drawing operations. Supply the glyph IDs and final positions from layout.
// The output preserves paint order and placement, without a text extraction
// or accessibility mapping.
//
// # Creating a document
//
// Start with a zero [Document]. Call [Document.AddPage] for each page, paint
// it, then call [Document.WriteTo] with a writer you own. Use a document and
// its pages serially. Do not copy a page or a document in use.
//
// [Page.FillRect] paints an opaque rectangle. For text, use
// [Page.PaintFragmentGlyphs] with a retained typography result, or bind a
// sized font with [Document.BindFont] and pass glyphs to [Page.PaintGlyphs].
// For selected pages, pair [Page.PaintFragmentGlyphs] with Decorations
// from github.com/npillmayer/docrender/adapter/pagelayoutpdf on the same
// page. This adapter supplies PDF errors even if conversion fails before
// [Page.Submit].
//
// All coordinates use big points (1/72 inch) measured from the top left,
// with Y increasing downward. Glyph positions include shaping offsets and
// baseline placement. Each glyph has its own absolute origin.
//
// # Batches and replay
//
// A [Page] implements [print.Target]. Use [Page.Submit] for rectangle fills,
// filled or stroked ellipses and glyph runs. The neutral adapters in
// github.com/npillmayer/docrender/adapter/pagelayout and
// github.com/npillmayer/docrender/adapter/typography can submit batches
// directly to the page or to a capture target. Use [print.ReplayPage] to
// submit a whole captured page as one batch. Create the destination with
// the dimensions returned by [print.Page.Size].
//
// # Fonts, paint and errors
//
// Use static, single-face monochrome TrueType fonts with the exact bytes
// used to select the glyph IDs. Each document embeds used programs in full
// and shares them across sizes and pages. CFF output is unsupported.
//
// Supply opaque NRGBA colors (alpha 255). Fragment and batch submissions
// also accept transparent paint (alpha 0), which produces no output.
// Partial alpha wraps [ErrUnsupported]. Invalid geometry, glyph IDs and
// bindings wrap [ErrInvalidInput]. Use [errors.Is] to check wrapped errors.
//
// A failed painting call leaves the document as it was before that call.
// A writer failure can leave partial bytes in the destination. Retry
// [Document.WriteTo] with a fresh writer.
package pdf

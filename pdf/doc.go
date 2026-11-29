// Package pdf writes positioned glyphs and opaque rectangle fills to PDF 1.7.
// Typography and layout supply the selected glyphs and final positions; this
// package performs no shaping, line breaking or CSS paint traversal. Folio types
// and mutable embedding state stay private to the backend.
//
// # Creating a document
//
// Start with a zero-valued [Document], add pages with [Document.AddPage], paint
// them, then serialize with [Document.WriteTo] to a caller-owned writer.
// [Page.PaintFragmentGlyphs] accepts retained typography results directly.
// For individual positioned glyphs, use [Document.BindFont] followed by [Page.PaintGlyphs].
// [Page.FillRect] needs no fonts. Each document must be used serially; do not
// copy a used Document or a Page. These normal PDF methods require no captured
// print pages, transformation callback or custom target.
//
// For selected pagelayout pages, the companion package
// github.com/npillmayer/docrender/adapter/pagelayout supplies decoration callbacks.
// Connect its PDFDecorations(page) and [Page.PaintFragmentGlyphs] to
// pagelayout/paint/typography.WalkPage. That traversal owns box order and atomic
// entry; the application owns page delivery and serialization.
//
// # Output from the print extension API
//
// Advanced clients can use docrender/print to capture, inspect and rewrite
// immutable drawing before PDF output. [Page.Submit] consumes its batches: Page
// implements print.Target with complete-batch validation and staged font
// preparation. print.ReplayPage delivers a captured or rewritten page in one
// complete-page batch. The PDF backend still decides font and paint support.
//
// Neutral clients may also connect adapter/pagelayout.Decorations(page) and
// adapter/typography.FragmentGlyphs(page) directly to the same traversal, without
// capture or rewriting. Those calls validate individual batches. Use
// print.ReplayPage to submit the complete page as one validation batch.
//
// # Coordinates and paint
//
// All dimensions are big points (1/72 inch), with page origins at the top left
// and Y increasing downwards. Glyph origins include all shaping offsets and
// layout adjustments. Calls paint in submission order. Each glyph gets its own
// absolute PDF text matrix, so nominal font widths cannot change its placement.
// Fragment translations are explicit; no baseline, frame or atomic offset is
// added implicitly. Fragment glyph calls do not draw atomic interiors.
//
// Direct glyph/rectangle calls require opaque RGB. Fragment submission skips
// fully transparent glyphs. Batch submission skips transparent and zero-area
// fills, transparent/empty glyph runs, without registering no-ink fonts.
// Partial alpha is unsupported, even on no-ink batch operations. The zero color is
// transparent, so callers must supply A: 255 for opaque black.
//
// # Fonts and failures
//
// Direct font instances must implement typography/font.ResourceFace. Batches
// carry print.FontRef values, requiring no live font services. Both must expose
// the exact retained program used for their GIDs. The supported profile is static,
// single-face monochrome TrueType SFNT. Programs are embedded in full, with
// document-local sharing across sizes/pages. Successful binding or submission
// retains private PDF resources, not upstream font services or fragment results.
//
// Invalid inputs wrap [ErrInvalidInput]; excluded font/paint features wrap
// [ErrUnsupported]. Resource, parse and writer errors preserve their causes.
// Submit also wraps print.ErrInvalidInput or print.ErrUnsupported with the
// offending operation index. It validates all operations before committing any
// stream data, bindings, resource names or used-glyph sets; emission then uses
// in-memory Folio calls with no error return. Destination I/O is in WriteTo.
// Each glyph submission validates before changing page or font state. Earlier
// successful calls are not rolled back. A write failure may leave partial bytes;
// retry with a fresh destination. WriteTo supports repeated writes and later paint.
//
// Semantic text, extraction/search guarantees and accessibility tags are outside
// this package's current scope. These immediate methods do not define a display
// list or change the pipeline's paragraph painting rules.
package pdf

// Package pdf writes positioned glyphs and opaque rectangle fills to PDF 1.7.
// Typography and layout supply the selected glyphs and final positions; this
// package performs no shaping, line breaking or CSS paint traversal. Folio types
// and mutable embedding state stay private to the backend.
//
// # Creating a document
//
// Start with a zero-valued [Document], add pages with [Document.AddPage], paint
// them, then serialize with [Document.WriteTo] to a caller-owned writer. Use
// [Page.PaintFragmentGlyphs] for retained typography results. For individual
// positioned glyphs, use [Document.BindFont] followed by [Page.PaintGlyphs].
// [Page.FillRect] needs no fonts. Each document must be used serially; do not
// copy a used Document or a Page.
//
// For selected pagelayout pages, the companion package
// github.com/npillmayer/docrender/adapter/pagelayout supplies decoration callbacks.
// Connect them and Page.PaintFragmentGlyphs to pagelayout/paint/typography.WalkPage;
// that traversal owns box order and entry into atomic interiors.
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
// fully transparent glyphs; partial alpha is unsupported. The zero color is
// transparent, so callers must supply A: 255 for opaque black.
//
// # Fonts and failures
//
// Font faces must implement typography/font.ResourceFace and expose the exact
// retained program used for their GIDs. The supported profile is static,
// single-face monochrome TrueType SFNT. Programs are embedded in full, with
// document-local sharing across sizes/pages. Successful binding or submission
// retains private PDF resources, not upstream font services or fragment results.
//
// Invalid inputs wrap [ErrInvalidInput]; excluded font/paint features wrap
// [ErrUnsupported]. Resource, parse and writer errors preserve their causes.
// Each glyph submission validates before changing page or font state. Earlier
// successful calls are not rolled back. A write failure may leave partial bytes;
// retry with a fresh destination. WriteTo supports repeated writes and later paint.
//
// Semantic text, extraction/search guarantees and accessibility tags are outside
// this package's current scope. These immediate methods do not define a display
// list or change the pipeline's paragraph painting rules.
package pdf

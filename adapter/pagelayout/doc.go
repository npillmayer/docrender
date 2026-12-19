// Package pagelayout converts resolved page, frame, box and list marker
// decoration into drawing operations. The pagelayout walker determines
// paint order and calls each decoration with its page-local geometry.
//
// Pass the same print.Target to [Decorations] and FragmentGlyphs from
// github.com/npillmayer/docrender/adapter/typography. This works with a
// capture target, a PDF page or a caller's own target.
//
// Conversion failures wrap print.ErrInvalidInput or print.ErrUnsupported
// before the target receives a batch. For PDF error categories on these
// failures, use github.com/npillmayer/docrender/adapter/pagelayoutpdf.
//
// Size the destination page in big points (0.75 per CSS pixel). These callbacks
// convert decoration geometry from CSS pixels. The walker already supplies
// glyph translations in big points. Both use a top-left origin and Y down.
//
// [Decorations] leaves the Image callback unset. Supply it before walking
// content with image attachments. Keep the target valid and use it serially.
package pagelayout

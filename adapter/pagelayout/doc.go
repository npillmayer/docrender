// Package pagelayout converts resolved page, frame, box and list marker
// decoration into drawing operations. The pagelayout walker determines
// paint order and calls each decoration with its page-local geometry.
//
// For PDF output, pass [PDFDecorations] and the same page's PaintFragmentGlyphs
// method to github.com/npillmayer/pagelayout/paint/typography.WalkPage.
// To capture or change drawing first, use [Decorations] with the target from
// print.CapturePage and the glyph callback from
// github.com/npillmayer/docrender/adapter/typography.
//
// Size the destination page in big points (0.75 per CSS pixel). These callbacks
// convert decoration geometry from CSS pixels. The walker already supplies
// glyph translations in big points. Both use a top-left origin and Y down.
//
// Both bindings leave the Image callback unset. Supply it before walking
// content with image attachments. Keep the target valid and use it serially.
package pagelayout

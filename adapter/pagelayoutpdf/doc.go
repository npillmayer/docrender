// Package pagelayoutpdf binds resolved page, frame, box and list marker
// decorations to a PDF page.
//
// For direct delivery, create the page with pdf.Document.AddPage and pass
// [Decorations] and the same page's PaintFragmentGlyphs method to
// github.com/npillmayer/pagelayout/paint/typography.WalkPage. Size the page
// in big points (0.75 per CSS pixel). The decoration callbacks convert their
// own coordinates. Glyph translations already use big points. Supply the
// Image callback separately for pages with image attachments.
//
// Conversion failures preserve both print and PDF error categories before
// the page receives a batch. Use the page serially. A failed callback
// leaves earlier drawing intact.
//
// To capture or rewrite drawing before delivery, use the neutral adapters
// in github.com/npillmayer/docrender/adapter/pagelayout and
// github.com/npillmayer/docrender/adapter/typography.
package pagelayoutpdf

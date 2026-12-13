// Package typography converts positioned glyphs from a retained typography
// result into immutable print batches. Import it as typrint to distinguish
// it from the typography module and the pagelayout paint bridge.
//
// Pass [FragmentGlyphs] a [print.Target] such as a PDF page or the temporary
// target from [print.CapturePage]. Call the returned function directly or
// pass it to github.com/npillmayer/pagelayout/paint/typography.WalkPage.
// The walker splits glyph ranges around child boxes. Each callback paints
// only its assigned range so that children keep their place in paint order.
//
// Keep the result and borrowed font services stable during conversion.
// Submitted batches retain glyph records and immutable font resources.
// Callbacks retain only their target.
package typography

package pdf

import (
	"fmt"
	"io"

	"github.com/carlos7ags/folio/core"
	"github.com/carlos7ags/folio/document"
)

// WriteTo writes the current document as PDF 1.7 and returns the number of
// bytes written. The document must contain at least one page. Each call
// includes all current drawing and embeds every used font program in full.
// You can paint more content and call WriteTo again.
//
// The caller owns out. An I/O error may leave partial output. The document
// remains usable for retry with a fresh destination.
func (d *Document) WriteTo(out io.Writer) (int64, error) {
	if d == nil || len(d.pages) == 0 || out == nil {
		return 0, fmt.Errorf("%w: document needs pages and an output writer", ErrInvalidInput)
	}
	w := document.NewWriter("1.7")
	pagesRef := d.writePageTree(w)
	catalog := core.NewPdfDictionary()
	catalog.Set("Type", core.NewPdfName("Catalog"))
	catalog.Set("Pages", pagesRef)
	w.SetRoot(w.AddObject(catalog))
	n, err := w.WriteTo(checkedWriter{out})
	if err != nil {
		return n, fmt.Errorf("pdf: serialize: %w", err)
	}
	return n, nil
}

// writePageTree embeds each used font once. Page dictionaries refer only
// to the fonts used on that page, in document binding order.
func (d *Document) writePageTree(w *document.Writer) *core.PdfIndirectReference {
	fontRefs := make(map[*fontProgram]*core.PdfIndirectReference)
	for _, f := range d.fonts {
		if !f.used {
			continue
		}
		fontRefs[f] = w.AddObject(f.buildObjects(w.AddObject))
	}
	pages := core.NewPdfDictionary()
	pages.Set("Type", core.NewPdfName("Pages"))
	pages.Set("Count", core.NewPdfInteger(len(d.pages)))
	pagesRef := w.AddObject(pages)
	kids := core.NewPdfArray()
	for _, p := range d.pages {
		kids.Add(w.AddObject(p.pageDictionary(w, pagesRef, fontRefs)))
	}
	pages.Set("Kids", kids)
	return pagesRef
}

func (p *Page) pageDictionary(w *document.Writer, parent *core.PdfIndirectReference,
	fontRefs map[*fontProgram]*core.PdfIndirectReference,
) *core.PdfDictionary {
	fonts := core.NewPdfDictionary()
	for _, f := range p.owner.fonts {
		if p.fonts[f] {
			fonts.Set(f.name, fontRefs[f])
		}
	}
	resources := core.NewPdfDictionary()
	resources.Set("Font", fonts)
	page := core.NewPdfDictionary()
	page.Set("Type", core.NewPdfName("Page"))
	page.Set("Parent", parent)
	page.Set("MediaBox", core.NewPdfArray(
		core.NewPdfInteger(0), core.NewPdfInteger(0),
		core.NewPdfReal(p.width), core.NewPdfReal(p.height),
	))
	page.Set("Resources", resources)
	page.Set("Contents", w.AddObject(p.stream.ToPdfStream()))
	return page
}

type checkedWriter struct{ io.Writer }

// Write reports a silent short write as [io.ErrShortWrite] so the caller
// can distinguish a truncated PDF from a successful serialization.
func (w checkedWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

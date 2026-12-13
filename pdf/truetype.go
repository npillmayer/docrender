package pdf

import (
	"bytes"
	"strings"

	"github.com/carlos7ags/folio/core"
)

// buildObjects contains the v0.11.0 font-object adaptations. Glyph-only
// EncodeGIDs usage gives every used GID a placeholder rune 0. Folio's subsetter
// turns these into duplicate cmap segments. Embed the original program instead
// until glyph-only subsetting has a sound backend API; never invent Unicode.
func (f *fontProgram) buildObjects(add func(core.PdfObject) *core.PdfIndirectReference) *core.PdfDictionary {
	raw := f.face.RawData()
	subsetName := false
	dict := f.trueType.BuildObjects(func(obj core.PdfObject) *core.PdfIndirectReference {
		if stream, ok := obj.(*core.PdfStream); ok && stream.Dict.Get("Length1") != nil {
			// In the accepted TrueType profile this is the FontFile2 stream,
			// built before the descriptor and CID font by the pinned release.
			subsetName = !bytes.Equal(stream.Data, raw)
			stream.Data = raw
			stream.Dict.Set("Length1", core.NewPdfInteger(len(raw)))
		}
		if desc, ok := obj.(*core.PdfDictionary); ok {
			if kind, ok := desc.Get("Type").(*core.PdfName); ok && kind.Value == "FontDescriptor" {
				// Folio writes design units here; PDF expects 1000-em units.
				normalizeDescriptor(desc, f)
			}
			if subsetName {
				removeSubsetTag(desc, "FontName")
				removeSubsetTag(desc, "BaseFont")
			}
		}
		return add(obj)
	})
	if subsetName {
		removeSubsetTag(dict, "BaseFont")
	}
	// Do not advertise U+0000 placeholders as semantic mappings. BuildObjects
	// has already registered the CMap object; it remains unreferenced.
	dict.Remove("ToUnicode")
	return dict
}

func removeSubsetTag(dict *core.PdfDictionary, key string) {
	if name, ok := dict.Get(key).(*core.PdfName); ok {
		prefix, rest, found := strings.Cut(name.Value, "+")
		if found && len(prefix) == 6 {
			dict.Set(key, core.NewPdfName(rest))
		}
	}
}

// normalizeDescriptor converts Folio's design-unit descriptor metrics to PDF's
// 1000-em convention. These values describe the font; they never place glyphs.
func normalizeDescriptor(desc *core.PdfDictionary, f *fontProgram) {
	face := f.face
	scale := 1000 / float64(face.UnitsPerEm())
	for _, key := range []string{"Ascent", "Descent", "CapHeight"} {
		if v, ok := desc.Get(key).(*core.PdfNumber); ok {
			desc.Set(key, core.NewPdfReal(v.FloatValue()*scale))
		}
	}
	b := face.BBox()
	desc.Set("FontBBox", core.NewPdfArray(
		core.NewPdfReal(float64(b[0])*scale), core.NewPdfReal(float64(b[1])*scale),
		core.NewPdfReal(float64(b[2])*scale), core.NewPdfReal(float64(b[3])*scale),
	))
}

package pdf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/carlos7ags/folio/core"
	foliofont "github.com/carlos7ags/folio/font"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	fontmeta "github.com/npillmayer/typography/font"
	"github.com/npillmayer/typography/fontresource"
)

// Font is an opaque sized font binding belonging to one Document. Copies are
// safe to retain; the zero value is invalid. No upstream face is closed or
// mutated, and no Folio service is exposed.
type Font struct {
	owner   *Document
	program *fontProgram
	size    float64
}

// fontProgram owns one document's embedding state for an exact binary, shared
// across sized Font bindings. name is its PDF resource name; used distinguishes
// a merely bound program from one referenced by painted glyphs.
type fontProgram struct {
	sha256 string
	name   string
	kind   outlineKind
	face   foliofont.Face // private parsed snapshot; metrics do not depend on embedding
	// Exactly one format-specific record is present. CFF preparation is private;
	// binding still rejects it until CID encoding and embedding are implemented.
	trueType *foliofont.EmbeddedFont
	cff      *cffProgram
	used     bool
}

// outlineKind selects private preparation state; it does not advertise an
// output capability. checkFontProfile separately gates public font binding.
type outlineKind uint8

const (
	outlineTrueType outlineKind = iota + 1
	outlineCFF1
)

// prepareFontProgram owns a copy of data and publishes no document state. It
// recognizes the future CFF1 profile independently of the current output gate.
// The returned face, raw bytes and CFF metadata are private and read-only;
// TrueType glyph usage is the only mutable state created here.
func prepareFontProgram(data []byte) (*fontProgram, error) {
	data = slices.Clone(data)
	kind, cffData, err := inspectFontProfile(data)
	if err != nil {
		return nil, err
	}
	face, err := foliofont.ParseTTF(data)
	if err != nil {
		return nil, fmt.Errorf("%w: Folio font parse: %w", ErrInvalidInput, err)
	}
	if face.UnitsPerEm() <= 0 || face.NumGlyphs() <= 0 {
		return nil, fmt.Errorf("%w: font has invalid em or glyph count", ErrInvalidInput)
	}
	p := &fontProgram{kind: kind, face: face}
	if kind == outlineTrueType {
		p.trueType = foliofont.NewEmbeddedFont(face)
	} else {
		p.cff, err = prepareCFF(cffData, face.NumGlyphs())
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}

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

// BindFont pairs an upstream sized instance with a private Folio model of the
// same retained binary. The face must implement typography/font.ResourceFace.
// No source path is reopened and no font is rediscovered or substituted.
//
// Programs with identical bytes share document-local embedding state, including
// across sizes and provenance records. The size remains part of each binding.
// BindFont reads the instance's already-bound scale, but never calls Face.Scale
// or Face.Metrics. Painting and writing need no upstream font services afterward.
// The program must satisfy the package's static TrueType profile and agree with
// the instance's size/scale. Failure publishes no binding or resource name.
func (d *Document) BindFont(instance contracts.FontInstance) (Font, error) {
	if d == nil || !instance.Valid() {
		return Font{}, fmt.Errorf("%w: document or font instance", ErrInvalidInput)
	}
	bindings := d.stageFonts()
	font, err := bindings.bind(instance, instance.Scale().ToDU(1)/float64(dimen.BP))
	if err != nil {
		return Font{}, err
	}
	d.fonts = bindings.programs
	return font, nil
}

// fontBindings stages new programs without publishing them to the document.
// Existing programs are only inspected until the entire drawing call succeeds.
type fontBindings struct {
	owner    *Document
	programs []*fontProgram
}

func (d *Document) stageFonts() fontBindings {
	// Limit capacity so the first append cannot change the document's backing
	// storage. Existing program pointers remain shared within this document.
	return fontBindings{owner: d, programs: d.fonts[:len(d.fonts):len(d.fonts)]}
}

// bind uses an explicit font-unit-to-big-point conversion so fragment submission
// can use captured scale without querying a borrowed scale service again. New
// programs remain staged until the caller commits a successful bind/draw call.
func (b *fontBindings) bind(instance contracts.FontInstance, unitsToBP float64) (Font, error) {
	if !instance.Valid() || !finite(unitsToBP) || unitsToBP <= 0 {
		return Font{}, fmt.Errorf("%w: retained font instance or scale", ErrInvalidInput)
	}
	info, err := fontmeta.Identify(instance.Face())
	if err != nil {
		return Font{}, fmt.Errorf("%w: font identity: %w", ErrInvalidInput, err)
	}
	resource := *instance.Face().(fontmeta.ResourceFace).Resource()
	return b.bindResource(resource, info.SHA256, instance.EmSize().Points(), unitsToBP)
}

// bindResource is the common staging path for upstream instances and neutral
// references. sha256 identifies these exact retained bytes, checked by Identify
// or obtained from the immutable resource. No font service is retained/called.
func (b *fontBindings) bindResource(resource fontresource.Resource, sha256 string, em, unitsToBP float64) (Font, error) {
	if !finite(em) || em <= 0 || !finite(unitsToBP) || unitsToBP <= 0 {
		return Font{}, fmt.Errorf("%w: retained font size or scale", ErrInvalidInput)
	}
	var program *fontProgram
	for _, candidate := range b.programs {
		if candidate.sha256 == sha256 {
			program = candidate
			break
		}
	}
	newProgram := program == nil
	if newProgram {
		r := resource.Open()
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return Font{}, fmt.Errorf("pdf: read retained font: %w", err)
		}
		if err := checkFontProfile(data); err != nil {
			return Font{}, err
		}
		program, err = prepareFontProgram(data)
		if err != nil {
			return Font{}, err
		}
		program.sha256 = sha256
		program.name = fmt.Sprintf("F%d", len(b.programs)+1)
	}
	// The retained conversion must agree with the exact program's UPEM and
	// physical em size. This guards against a mismatched resource association.
	scaledEm := unitsToBP * float64(program.face.UnitsPerEm())
	if !finite(scaledEm) || math.Abs(scaledEm-em) > em*1e-9 {
		return Font{}, fmt.Errorf("%w: retained scale disagrees with font program", ErrInvalidInput)
	}
	if newProgram {
		b.programs = append(b.programs, program)
	}
	return Font{owner: b.owner, program: program, size: em}, nil
}

// checkFontProfile is the output gate, deliberately narrower than private font
// preparation. No CFF font may reach the TrueType encoder/object builder.
func checkFontProfile(data []byte) error {
	if len(data) >= 12 && string(data[:4]) == "OTTO" {
		return fmt.Errorf("%w: CFF PDF output is not implemented", ErrUnsupported)
	}
	_, _, err := inspectFontProfile(data)
	return err
}

// inspectFontProfile checks the directory and classifies one static monochrome
// SFNT face. The CFF table view borrows data; prepareCFF takes its own copy.
// Outline metadata and ordinary SFNT metrics are validated separately.
func inspectFontProfile(data []byte) (outlineKind, []byte, error) {
	if len(data) < 12 {
		return 0, nil, fmt.Errorf("%w: truncated font header", ErrInvalidInput)
	}
	signature := binary.BigEndian.Uint32(data)
	otto := string(data[:4]) == "OTTO"
	if signature != 0x00010000 && string(data[:4]) != "true" && !otto {
		return 0, nil, fmt.Errorf("%w: expected a single SFNT face", ErrUnsupported)
	}
	n := int(binary.BigEndian.Uint16(data[4:6]))
	if len(data) < 12+16*n {
		return 0, nil, fmt.Errorf("%w: truncated font directory", ErrInvalidInput)
	}
	var glyf, loca bool
	var cff []byte
	seen := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		entry := data[12+16*i : 12+16*(i+1)]
		tag := string(entry[:4])
		if seen[tag] {
			return 0, nil, fmt.Errorf("%w: duplicate font table %q", ErrInvalidInput, tag)
		}
		seen[tag] = true
		offset, length := binary.BigEndian.Uint32(entry[8:]), binary.BigEndian.Uint32(entry[12:])
		if uint64(offset)+uint64(length) > uint64(len(data)) {
			return 0, nil, fmt.Errorf("%w: font table outside snapshot", ErrInvalidInput)
		}
		switch tag {
		case "glyf":
			glyf = true
		case "loca":
			loca = true
		case "CFF ":
			cff = data[int(offset) : int(offset)+int(length)]
		case "fvar", "CFF2", "COLR", "CPAL", "SVG ", "CBDT", "CBLC", "sbix", "EBDT", "EBLC":
			return 0, nil, fmt.Errorf("%w: font table %q outside static outline profile", ErrUnsupported, tag)
		}
	}
	if otto && seen["CFF "] && !glyf && !loca {
		return outlineCFF1, cff, nil
	}
	if otto || seen["CFF "] {
		return 0, nil, fmt.Errorf("%w: inconsistent SFNT outline tables", ErrInvalidInput)
	}
	if !glyf || !loca {
		return 0, nil, fmt.Errorf("%w: font has no TrueType outlines", ErrUnsupported)
	}
	return outlineTrueType, nil, nil
}

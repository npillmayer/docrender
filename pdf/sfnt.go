package pdf

import (
	"encoding/binary"
	"fmt"
	"slices"

	foliofont "github.com/carlos7ags/folio/font"
)

// outlineKind selects private preparation state; it does not advertise an
// output capability. prepareOutputFont separately gates public font binding.
type outlineKind uint8

const (
	outlineTrueType outlineKind = iota + 1
	outlineCFF1
)

// prepareOutputFont rejects OTTO before parsing. Only TrueType programs
// have a PDF glyph encoder and an object builder. A recognizable CFF
// container is unsupported for output even if its directory is malformed.
func prepareOutputFont(data []byte) (*fontProgram, error) {
	if len(data) >= 12 && string(data[:4]) == "OTTO" {
		return nil, fmt.Errorf("%w: CFF PDF output is not implemented", ErrUnsupported)
	}
	return prepareFontProgram(data)
}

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

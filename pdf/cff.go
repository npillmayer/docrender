package pdf

import (
	"fmt"
	"slices"
	"strings"
)

const (
	cffCharset        = 15
	cffEncoding       = 16
	cffCharStrings    = 17
	cffPrivate        = 18
	cffSubrs          = 19
	cffPaintType      = 0x0c05
	cffCharstringType = 0x0c06
	cffMatrix         = 0x0c07
	cffSyntheticBase  = 0x0c14
	cffMultipleMaster = 0x0c18
	cffROS            = 0x0c1e
	cffCIDFontType    = 0x0c21
	cffCIDCount       = 0x0c22
	cffFDArray        = 0x0c24
	cffFDSelect       = 0x0c25
)

// cffProgram is owned, read-only preparation for a single CID-keyed CFF1 font.
// GIDs index CharStrings; gidToCID is the font's charset, not a Unicode map.
// The original table is retained verbatim for future full-font embedding.
// Preparation does not interpret charstrings, extract outlines, subset fonts,
// prove rasterizer acceptance, or enable CFF PDF output.
type cffProgram struct {
	data               []byte
	name               string
	registry, ordering string
	supplement         int
	gidToCID           []uint16
	gidToFD            []uint8
	matrix             [6]float64
	fontDicts          []cffFontDict
}

// cffFontDict retains optional per-FD matrices without guessing their composition
// with the top-level matrix. PDF scale compatibility belongs to the output path.
// Private dictionaries and local subroutine INDEXes are checked, then kept only
// in the unchanged program bytes; a future embedder need not reconstruct them.
type cffFontDict struct {
	matrix    [6]float64
	hasMatrix bool
}

// prepareCFF takes its own copy and returns no partial result on failure. The
// expected glyph count comes from the same SFNT's maxp table. CFF1 structures
// follow Adobe Technical Note #5176; charstring bytecode remains opaque.
func prepareCFF(data []byte, numGlyphs int) (*cffProgram, error) {
	data = slices.Clone(data)
	if err := cffCheckHeader(data, numGlyphs); err != nil {
		return nil, err
	}
	// The first four INDEXes are sequential. The Top DICT locates the
	// remaining glyph tables by absolute offsets from the start of CFF.
	name, pos, err := cffReadName(data, int(data[2]))
	if err != nil {
		return nil, err
	}
	top, pos, err := cffReadTop(data, pos)
	if err != nil {
		return nil, err
	}
	p := &cffProgram{data: data, name: name}
	if err := p.readCollection(top, pos); err != nil {
		return nil, err
	}
	if err := top.checkProfile(); err != nil {
		return nil, err
	}
	p.matrix, _, err = cffFontMatrix(top, [6]float64{.001, 0, 0, .001, 0, 0})
	if err != nil {
		return nil, err
	}
	if err := p.readGlyphTables(top, numGlyphs); err != nil {
		return nil, err
	}
	return p, nil
}

func cffCheckHeader(data []byte, numGlyphs int) error {
	if len(data) < 4 {
		return cffInvalid("truncated header")
	}
	if data[0] != 1 || data[1] != 0 {
		return fmt.Errorf("%w: CFF version %d.%d", ErrUnsupported, data[0], data[1])
	}
	if int(data[2]) < 4 || int(data[2]) > len(data) || data[3] < 1 || data[3] > 4 {
		return cffInvalid("invalid header size or offSize")
	}
	if numGlyphs < 1 || numGlyphs > 65535 {
		return cffInvalid("invalid SFNT glyph count")
	}
	return nil
}

func cffReadName(data []byte, pos int) (string, int, error) {
	names, pos, err := cffIndex(data, pos)
	if err != nil {
		return "", 0, err
	}
	if len(names) != 1 {
		if len(names) > 1 {
			return "", 0, fmt.Errorf("%w: CFF font set", ErrUnsupported)
		}
		return "", 0, cffInvalid("empty Name INDEX")
	}
	name := string(names[0])
	if len(name) == 0 || len(name) > 127 || strings.ContainsAny(name, "[](){}<>/%") {
		return "", 0, cffInvalid("invalid font name")
	}
	for _, b := range names[0] {
		if b < 33 || b > 126 {
			return "", 0, cffInvalid("invalid font name byte")
		}
	}
	return name, pos, nil
}

func cffReadTop(data []byte, pos int) (cffDict, int, error) {
	tops, pos, err := cffIndex(data, pos)
	if err != nil {
		return cffDict{}, 0, err
	}
	if len(tops) != 1 {
		return cffDict{}, 0, cffInvalid("expected one Top DICT")
	}
	top, err := cffDICT(tops[0])
	if err != nil {
		return cffDict{}, 0, err
	}
	return top, pos, nil
}

// readCollection resolves Registry and Ordering from the String INDEX.
// Check the following Global Subrs INDEX even though its programs stay opaque.
func (p *cffProgram) readCollection(top cffDict, pos int) error {
	if _, ok := top.values[cffROS]; !ok {
		return fmt.Errorf("%w: name-keyed CFF", ErrUnsupported)
	}
	if top.first != cffROS {
		return cffInvalid("ROS must be the first Top DICT operator")
	}
	ros, err := top.integers(cffROS, 3)
	if err != nil {
		return err
	}
	stringsIndex, pos, err := cffIndex(p.data, pos)
	if err != nil {
		return err
	}
	if _, _, err = cffIndex(p.data, pos); err != nil { // Global Subrs
		return err
	}
	p.supplement = ros[2]
	if p.registry, err = cffString(ros[0], stringsIndex); err != nil {
		return err
	}
	if p.ordering, err = cffString(ros[1], stringsIndex); err != nil {
		return err
	}
	for _, s := range []string{p.registry, p.ordering} {
		if len(s) == 0 || strings.ContainsRune(s, 0) {
			return cffInvalid("empty or NUL-containing ROS string")
		}
	}
	return nil
}

// checkProfile limits preparation to static CID fonts with filled Type 2
// charstrings. Each omitted type operator takes its CFF1 default.
func (top cffDict) checkProfile() error {
	for _, field := range []struct {
		op   uint16
		want int
	}{{cffCharstringType, 2}, {cffPaintType, 0}, {cffCIDFontType, 0}} {
		value, err := top.integer(field.op, field.want)
		if err != nil {
			return err
		}
		if value != field.want {
			return fmt.Errorf("%w: CFF operator %#x value %d", ErrUnsupported, field.op, value)
		}
	}
	for _, op := range []uint16{cffSyntheticBase, cffMultipleMaster} {
		if _, ok := top.values[op]; ok {
			return fmt.Errorf("%w: synthetic or multiple-master CFF", ErrUnsupported)
		}
	}
	if _, ok := top.values[cffEncoding]; ok {
		return cffInvalid("CID font has an Encoding operator")
	}
	return nil
}

func (p *cffProgram) readGlyphTables(top cffDict, numGlyphs int) error {
	data := p.data
	offsets, err := top.glyphOffsets(data)
	if err != nil {
		return err
	}
	if err := cffCheckCharStrings(data, offsets[cffCharStrings], numGlyphs); err != nil {
		return err
	}
	// CFF1 defaults CIDCount to 8720, independently of the glyph count.
	cidCount, err := top.integer(cffCIDCount, 8720)
	if err != nil {
		return err
	}
	if cidCount < 1 || cidCount > 65536 {
		return cffInvalid("invalid CIDCount")
	}
	p.gidToCID, err = cffReadCharset(data[offsets[cffCharset]:], numGlyphs, cidCount)
	if err != nil {
		return err
	}
	p.fontDicts, err = cffReadFontDicts(data, offsets[cffFDArray])
	if err != nil {
		return err
	}
	p.gidToFD, err = cffReadFDSelect(data[offsets[cffFDSelect]:], numGlyphs, len(p.fontDicts))
	return err
}

func (top cffDict) glyphOffsets(data []byte) (map[uint16]int, error) {
	// Required offsets have no defaults in a CID-keyed font. In particular,
	// predefined name-keyed charsets 0..2 are not valid table offsets here.
	offsets := make(map[uint16]int, 4)
	for _, op := range []uint16{cffCharset, cffCharStrings, cffFDArray, cffFDSelect} {
		v, err := top.integers(op, 1)
		if err != nil {
			return nil, err
		}
		if v[0] < int(data[2]) || v[0] >= len(data) {
			return nil, cffInvalid("operator %#x offset outside table", op)
		}
		offsets[op] = v[0]
	}
	return offsets, nil
}

func cffCheckCharStrings(data []byte, offset, numGlyphs int) error {
	charstrings, _, err := cffIndex(data, offset)
	if err != nil {
		return err
	}
	if len(charstrings) != numGlyphs {
		return cffInvalid("CharStrings count %d disagrees with maxp %d", len(charstrings), numGlyphs)
	}
	for _, cs := range charstrings {
		if len(cs) == 0 {
			return cffInvalid("empty charstring")
		}
	}
	return nil
}

func cffReadFontDicts(data []byte, offset int) ([]cffFontDict, error) {
	fds, _, err := cffIndex(data, offset)
	if err != nil {
		return nil, err
	}
	if len(fds) == 0 || len(fds) > 256 {
		return nil, cffInvalid("FDArray count outside 1..256")
	}
	dicts := make([]cffFontDict, len(fds))
	for i, raw := range fds {
		if dicts[i], err = cffPrepareFD(data, raw); err != nil {
			return nil, fmt.Errorf("pdf: CFF font dictionary %d: %w", i, err)
		}
	}
	return dicts, nil
}

func cffString(sid int, stringsIndex [][]byte) (string, error) {
	if sid >= 0 && sid < len(cffStandardStrings) {
		return cffStandardStrings[sid], nil
	}
	i := sid - len(cffStandardStrings)
	if i < 0 || sid > 65535 || i >= len(stringsIndex) {
		return "", cffInvalid("SID %d outside String INDEX", sid)
	}
	return string(stringsIndex[i]), nil
}

// cffFontMatrix retains an explicit, nonsingular matrix or the caller's default.
func cffFontMatrix(d cffDict, fallback [6]float64) ([6]float64, bool, error) {
	v, ok := d.values[cffMatrix]
	if !ok {
		return fallback, false, nil
	}
	if len(v) != 6 {
		return [6]float64{}, false, cffInvalid("FontMatrix needs six operands")
	}
	var m [6]float64
	for i := range m {
		m[i] = v[i].value
	}
	det := m[0]*m[3] - m[1]*m[2]
	if !finite(det) || det == 0 {
		return [6]float64{}, false, cffInvalid("singular or overflowing FontMatrix")
	}
	return m, true, nil
}

// cffPrepareFD checks one FD and the private structures it references. Subrs
// offsets are relative to the Private DICT, unlike the absolute Private offset.
func cffPrepareFD(data, raw []byte) (cffFontDict, error) {
	d, err := cffDICT(raw)
	if err != nil {
		return cffFontDict{}, err
	}
	matrix, hasMatrix, err := cffFontMatrix(d, [6]float64{})
	if err != nil {
		return cffFontDict{}, err
	}
	p, err := d.integers(cffPrivate, 2)
	if err != nil {
		return cffFontDict{}, err
	}
	size, offset := p[0], p[1]
	if offset > len(data) || size > len(data)-offset {
		return cffFontDict{}, cffInvalid("Private DICT outside table")
	}
	private, err := cffDICT(data[offset : offset+size])
	if err != nil {
		return cffFontDict{}, err
	}
	if _, ok := private.values[cffSubrs]; ok {
		relative, err := private.integers(cffSubrs, 1)
		if err != nil {
			return cffFontDict{}, err
		}
		if relative[0] < size || relative[0] > len(data)-offset {
			return cffFontDict{}, cffInvalid("local Subrs offset outside table or inside Private DICT")
		}
		if _, _, err := cffIndex(data, offset+relative[0]); err != nil {
			return cffFontDict{}, err
		}
	}
	return cffFontDict{matrix: matrix, hasMatrix: hasMatrix}, nil
}

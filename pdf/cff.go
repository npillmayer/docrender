package pdf

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

const (
	cffCharset     = 15
	cffCharStrings = 17
	cffPrivate     = 18
	cffSubrs       = 19
	cffMatrix      = 0x0c07
	cffROS         = 0x0c1e
	cffCIDCount    = 0x0c22
	cffFDArray     = 0x0c24
	cffFDSelect    = 0x0c25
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
	if len(data) < 4 {
		return nil, cffInvalid("truncated header")
	}
	if data[0] != 1 || data[1] != 0 {
		return nil, fmt.Errorf("%w: CFF version %d.%d", ErrUnsupported, data[0], data[1])
	}
	if int(data[2]) < 4 || int(data[2]) > len(data) || data[3] < 1 || data[3] > 4 {
		return nil, cffInvalid("invalid header size or offSize")
	}
	if numGlyphs < 1 || numGlyphs > 65535 {
		return nil, cffInvalid("invalid SFNT glyph count")
	}
	names, pos, err := cffIndex(data, int(data[2]))
	if err != nil {
		return nil, err
	}
	if len(names) != 1 {
		if len(names) > 1 {
			return nil, fmt.Errorf("%w: CFF font set", ErrUnsupported)
		}
		return nil, cffInvalid("empty Name INDEX")
	}
	name := string(names[0])
	if len(name) == 0 || len(name) > 127 || strings.ContainsAny(name, "[](){}<>/%") {
		return nil, cffInvalid("invalid font name")
	}
	for _, b := range names[0] {
		if b < 33 || b > 126 {
			return nil, cffInvalid("invalid font name byte")
		}
	}
	tops, pos, err := cffIndex(data, pos)
	if err != nil {
		return nil, err
	}
	if len(tops) != 1 {
		return nil, cffInvalid("expected one Top DICT")
	}
	top, err := cffDICT(tops[0])
	if err != nil {
		return nil, err
	}
	if _, ok := top.values[cffROS]; !ok {
		return nil, fmt.Errorf("%w: name-keyed CFF", ErrUnsupported)
	}
	if top.first != cffROS {
		return nil, cffInvalid("ROS must be the first Top DICT operator")
	}
	ros, err := top.integers(cffROS, 3)
	if err != nil {
		return nil, err
	}
	stringsIndex, pos, err := cffIndex(data, pos)
	if err != nil {
		return nil, err
	}
	if _, _, err = cffIndex(data, pos); err != nil { // Global Subrs
		return nil, err
	}
	p := &cffProgram{data: data, name: name, supplement: ros[2]}
	if p.registry, err = cffString(ros[0], stringsIndex); err != nil {
		return nil, err
	}
	if p.ordering, err = cffString(ros[1], stringsIndex); err != nil {
		return nil, err
	}
	for _, s := range []string{p.registry, p.ordering} {
		if len(s) == 0 || strings.ContainsRune(s, 0) {
			return nil, cffInvalid("empty or NUL-containing ROS string")
		}
	}
	for _, field := range []struct {
		op   uint16
		want int
	}{{0x0c06, 2}, {0x0c05, 0}, {0x0c21, 0}} { // CharstringType, PaintType, CIDFontType
		value, err := top.integer(field.op, field.want)
		if err != nil {
			return nil, err
		}
		if value != field.want {
			return nil, fmt.Errorf("%w: CFF operator %#x value %d", ErrUnsupported, field.op, value)
		}
	}
	for _, op := range []uint16{0x0c14, 0x0c18} { // SyntheticBase, MultipleMaster
		if _, ok := top.values[op]; ok {
			return nil, fmt.Errorf("%w: synthetic or multiple-master CFF", ErrUnsupported)
		}
	}
	if _, ok := top.values[16]; ok {
		return nil, cffInvalid("CID font has an Encoding operator")
	}
	p.matrix, _, err = cffFontMatrix(top, [6]float64{.001, 0, 0, .001, 0, 0})
	if err != nil {
		return nil, err
	}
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
	charstrings, _, err := cffIndex(data, offsets[cffCharStrings])
	if err != nil {
		return nil, err
	}
	if len(charstrings) != numGlyphs {
		return nil, cffInvalid("CharStrings count %d disagrees with maxp %d", len(charstrings), numGlyphs)
	}
	for _, cs := range charstrings {
		if len(cs) == 0 {
			return nil, cffInvalid("empty charstring")
		}
	}
	cidCount, err := top.integer(cffCIDCount, 8720)
	if err != nil {
		return nil, err
	}
	if cidCount < 1 || cidCount > 65536 {
		return nil, cffInvalid("invalid CIDCount")
	}
	p.gidToCID, err = cffReadCharset(data[offsets[cffCharset]:], numGlyphs, cidCount)
	if err != nil {
		return nil, err
	}
	fds, _, err := cffIndex(data, offsets[cffFDArray])
	if err != nil {
		return nil, err
	}
	if len(fds) == 0 || len(fds) > 256 {
		return nil, cffInvalid("FDArray count outside 1..256")
	}
	p.fontDicts = make([]cffFontDict, len(fds))
	for i, raw := range fds {
		if p.fontDicts[i], err = cffPrepareFD(data, raw); err != nil {
			return nil, fmt.Errorf("pdf: CFF font dictionary %d: %w", i, err)
		}
	}
	p.gidToFD, err = cffReadFDSelect(data[offsets[cffFDSelect]:], numGlyphs, len(fds))
	if err != nil {
		return nil, err
	}
	return p, nil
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

// cffReadCharset expands formats 0/1/2. CID 0 belongs only to GID 0; all other
// CIDs must be unique, but need not be dense, ordered or equal to their GIDs.
func cffReadCharset(data []byte, numGlyphs, cidCount int) ([]uint16, error) {
	if len(data) == 0 || data[0] > 2 {
		return nil, cffInvalid("invalid charset format")
	}
	result := make([]uint16, numGlyphs)
	seen := make([]bool, 65536)
	seen[0] = true
	for pos, gid := 1, 1; gid < numGlyphs; {
		length := 2
		if data[0] != 0 {
			length += int(data[0])
		}
		if len(data)-pos < length {
			return nil, cffInvalid("truncated charset")
		}
		first := int(binary.BigEndian.Uint16(data[pos:]))
		count := 1
		if data[0] == 1 {
			count += int(data[pos+2])
		} else if data[0] == 2 {
			count += int(binary.BigEndian.Uint16(data[pos+2:]))
		}
		if count > numGlyphs-gid || first+count > cidCount {
			return nil, cffInvalid("charset range exceeds glyph count or CIDCount")
		}
		for cid := first; cid < first+count; cid++ {
			if seen[cid] {
				return nil, cffInvalid("duplicate CID %d", cid)
			}
			seen[cid] = true
			result[gid] = uint16(cid)
			gid++
		}
		pos += length
	}
	return result, nil
}

// cffReadFDSelect expands both CFF1 formats, validating complete coverage and
// every FD index before returning a glyph-indexed selection table.
func cffReadFDSelect(data []byte, numGlyphs, numFDs int) ([]uint8, error) {
	if len(data) == 0 {
		return nil, cffInvalid("truncated FDSelect")
	}
	result := make([]uint8, numGlyphs)
	switch data[0] {
	case 0:
		if len(data)-1 < numGlyphs {
			return nil, cffInvalid("truncated FDSelect format 0")
		}
		copy(result, data[1:1+numGlyphs])
	case 3:
		if len(data) < 3 {
			return nil, cffInvalid("truncated FDSelect ranges")
		}
		n := int(binary.BigEndian.Uint16(data[1:]))
		if n == 0 || n > numGlyphs || len(data) < 5+3*n {
			return nil, cffInvalid("invalid FDSelect range count")
		}
		if binary.BigEndian.Uint16(data[3:]) != 0 || int(binary.BigEndian.Uint16(data[3+3*n:])) != numGlyphs {
			return nil, cffInvalid("FDSelect must cover all glyphs")
		}
		for i := range n {
			pos := 3 + 3*i
			first := int(binary.BigEndian.Uint16(data[pos:]))
			next := int(binary.BigEndian.Uint16(data[pos+3:]))
			if first >= next || next > numGlyphs {
				return nil, cffInvalid("invalid FDSelect range order")
			}
			for gid := first; gid < next; gid++ {
				result[gid] = data[pos+2]
			}
		}
	default:
		return nil, cffInvalid("unknown FDSelect format %d", data[0])
	}
	for _, fd := range result {
		if int(fd) >= numFDs {
			return nil, cffInvalid("FDSelect index %d outside FDArray", fd)
		}
	}
	return result, nil
}

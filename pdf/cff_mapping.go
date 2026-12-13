package pdf

import "encoding/binary"

// cffReadCharset expands formats 0/1/2. CID 0 belongs only to GID 0; all other
// CIDs must be unique, but need not be dense, ordered or equal to their GIDs.
func cffReadCharset(data []byte, numGlyphs, cidCount int) ([]uint16, error) {
	if len(data) == 0 || data[0] > 2 {
		return nil, cffInvalid("invalid charset format")
	}
	result := make([]uint16, numGlyphs)
	// Each range starts with a two-byte CID. Formats 1 and 2 add a
	// one- or two-byte count of additional consecutive CIDs.
	length := 2 + int(data[0])
	var seen [1 << 16]bool
	seen[0] = true
	for pos, gid := 1, 1; gid < numGlyphs; {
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

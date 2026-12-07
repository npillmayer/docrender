package pdf

import (
	"encoding/binary"
	"slices"
	"sort"
)

// cidFixture is an original, deterministic four-glyph CFF1 font, built here
// rather than borrowed from installed fonts. Each INDEX uses four-byte offsets
// and each DICT integer uses the five-byte encoding, making mutations explicit.
// GIDs 0..3 have CIDs 0, 412, 413, 7 and use FDs 0, 1, 1, 0. Both FDs include
// a Private DICT and a local subroutine; the global subroutine is also retained.
// These tiny rectangular outlines are test material, not a demo typeface.
type cidFixture struct {
	data []byte
	at   map[string]int // byte offsets of structures or DICT integer payloads
}

func testCFFIndex(objects ...[]byte) []byte {
	data := binary.BigEndian.AppendUint16(nil, uint16(len(objects)))
	if len(objects) == 0 {
		return data
	}
	data = append(data, 4)
	offset := 1
	data = binary.BigEndian.AppendUint32(data, uint32(offset))
	for _, o := range objects {
		offset += len(o)
		data = binary.BigEndian.AppendUint32(data, uint32(offset))
	}
	for _, o := range objects {
		data = append(data, o...)
	}
	return data
}

func testCFFInt(n int) []byte {
	return binary.BigEndian.AppendUint32([]byte{29}, uint32(n))
}

func newCIDFixture(charsetFormat, fdFormat byte) cidFixture {
	f := cidFixture{data: []byte{1, 0, 4, 4}, at: make(map[string]int)}
	f.data = append(f.data, testCFFIndex([]byte("DocrenderCIDTest"))...)
	f.at["top-index"] = len(f.data)
	var top []byte
	operand := func(name string, n int) {
		f.at[name] = len(f.data) + 11 + len(top) + 1 // INDEX header + two offsets
		top = append(top, testCFFInt(n)...)
	}
	operand("registry", 391)
	operand("ordering", 392)
	operand("supplement", 0)
	f.at["ros-op"] = len(f.data) + 11 + len(top)
	top = append(top, 12, 30)
	operand("cidcount", 65536)
	top = append(top, 12, 34)
	for _, item := range []struct {
		name string
		op   []byte
	}{
		{"charset-offset", []byte{15}},
		{"charstrings-offset", []byte{17}},
		{"fdarray-offset", []byte{12, 36}},
		{"fdselect-offset", []byte{12, 37}},
	} {
		operand(item.name, 0)
		top = append(top, item.op...)
	}
	f.data = append(f.data, testCFFIndex(top)...)
	f.data = append(f.data, testCFFIndex([]byte("Docrender"), []byte("Test"))...)
	f.at["gsubrs"] = len(f.data)
	f.data = append(f.data, testCFFIndex([]byte{11})...)
	section := func(name string, data []byte) {
		f.at[name] = len(f.data)
		binary.BigEndian.PutUint32(f.data[f.at[name+"-offset"]:], uint32(len(f.data)))
		f.data = append(f.data, data...)
	}
	charset := []byte{0, 1, 156, 1, 157, 0, 7}
	if charsetFormat == 1 {
		charset = []byte{1, 1, 156, 1, 0, 7, 0}
	} else if charsetFormat == 2 {
		charset = []byte{2, 1, 156, 0, 1, 0, 7, 0, 0}
	}
	section("charset", charset)
	fdselect := []byte{0, 0, 1, 1, 0}
	if fdFormat == 3 {
		fdselect = []byte{3, 0, 3, 0, 0, 0, 0, 1, 1, 0, 3, 0, 0, 4}
	}
	section("fdselect", fdselect)
	// 500-unit width, move to (0,0), trace a 200 x 300 rectangle, endchar.
	box := []byte{248, 136, 139, 139, 21, 247, 92, 139, 139, 247, 192, 251, 92, 139, 139, 251, 192, 5, 14}
	section("charstrings", testCFFIndex([]byte{248, 136, 14}, box, box, box))
	fd := append(append(testCFFInt(6), testCFFInt(0)...), 18)
	section("fdarray", testCFFIndex(fd, fd))
	for i, name := range []string{"private0", "private1"} {
		// Two-object INDEX: 3 + 3*4 header bytes, then 11-byte Font DICTs.
		patch := f.at["fdarray"] + 15 + i*len(fd) + 6
		f.at[name+"-offset"] = patch
		f.at[name+"-size"] = patch - 5
		f.at[name] = len(f.data)
		binary.BigEndian.PutUint32(f.data[patch:], uint32(len(f.data)))
		f.data = append(f.data, append(testCFFInt(6), 19)...)
		f.data = append(f.data, testCFFIndex([]byte{11})...)
	}
	return f
}

// testCFFSFNT wraps the fixture in a self-contained OpenType face with valid
// directory checksums. cmap maps A/B/C to GIDs 1/2/3; hmtx gives 500-unit widths.
// It supplies metrics for backend parsing, not the layout loader's GSUB/GPOS
// policy. That integration is deliberately a later implementation step.
func testCFFSFNT(cff []byte) []byte {
	head, hhea := make([]byte, 54), make([]byte, 36)
	binary.BigEndian.PutUint32(head, 0x10000)
	binary.BigEndian.PutUint32(head[4:], 0x10000)
	binary.BigEndian.PutUint32(head[12:], 0x5f0f3cf5)
	binary.BigEndian.PutUint16(head[18:], 1000)
	binary.BigEndian.PutUint16(head[40:], 200)
	binary.BigEndian.PutUint16(head[42:], 300)
	binary.BigEndian.PutUint16(head[46:], 8)
	binary.BigEndian.PutUint32(hhea, 0x10000)
	binary.BigEndian.PutUint16(hhea[4:], 800)
	binary.BigEndian.PutUint16(hhea[6:], 0xff38) // -200
	binary.BigEndian.PutUint16(hhea[10:], 500)
	binary.BigEndian.PutUint16(hhea[18:], 1)
	binary.BigEndian.PutUint16(hhea[34:], 4)
	var hmtx []byte
	for range 4 {
		hmtx = append(hmtx, 1, 244, 0, 0)
	}
	// Windows Unicode cmap containing one format-12 group.
	cmap := []byte{0, 0, 0, 1, 0, 3, 0, 10, 0, 0, 0, 12, 0, 12, 0, 0}
	for _, v := range []uint32{28, 0, 1, 65, 67, 1} {
		cmap = binary.BigEndian.AppendUint32(cmap, v)
	}
	name := []byte{0, 0, 0, 1, 0, 18, 0, 3, 0, 1, 4, 9, 0, 6, 0, 32, 0, 0}
	for _, b := range []byte("DocrenderCIDTest") {
		name = append(name, 0, b)
	}
	post := make([]byte, 32)
	binary.BigEndian.PutUint32(post, 0x30000)
	tables := map[string][]byte{
		"CFF ": cff, "cmap": cmap, "head": head, "hhea": hhea, "hmtx": hmtx,
		"maxp": {0, 0, 0x50, 0, 0, 4}, "name": name, "post": post,
	}
	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	data := make([]byte, 12+16*len(tags))
	copy(data, "OTTO")
	binary.BigEndian.PutUint16(data[4:], uint16(len(tags)))
	binary.BigEndian.PutUint16(data[6:], 128)
	binary.BigEndian.PutUint16(data[8:], 3)
	headOffset := 0
	for i, tag := range tags {
		table := slices.Clone(tables[tag])
		length := len(table)
		for len(table)%4 != 0 {
			table = append(table, 0)
		}
		entry := data[12+16*i : 28+16*i]
		copy(entry, tag)
		binary.BigEndian.PutUint32(entry[4:], testSFNTChecksum(table))
		binary.BigEndian.PutUint32(entry[8:], uint32(len(data)))
		binary.BigEndian.PutUint32(entry[12:], uint32(length))
		if tag == "head" {
			headOffset = len(data)
		}
		data = append(data, table...)
	}
	binary.BigEndian.PutUint32(data[headOffset+8:], 0xb1b0afba-testSFNTChecksum(data))
	return data
}

func testSFNTChecksum(data []byte) uint32 {
	var sum uint32
	for pos := 0; pos < len(data); pos += 4 {
		sum += binary.BigEndian.Uint32(data[pos:])
	}
	return sum
}

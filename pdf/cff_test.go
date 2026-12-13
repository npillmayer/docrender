package pdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/npillmayer/docrender/print"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestPrepareCFFCharsetAndFontDictionaries(t *testing.T) {
	for _, charset := range []byte{0, 1, 2} {
		for _, fdselect := range []byte{0, 3} {
			t.Run(fmt.Sprintf("charset%d/fdselect%d", charset, fdselect), func(t *testing.T) {
				f := newCIDFixture(charset, fdselect)
				program, err := prepareFontProgram(testCFFSFNT(f.data))
				if err != nil {
					t.Fatal(err)
				}
				cff := program.cff
				if program.kind != outlineCFF1 || program.trueType != nil || cff == nil {
					t.Fatal("CFF preparation created TrueType embedding state")
				}
				if cff.name != "DocrenderCIDTest" || cff.registry != "Docrender" || cff.ordering != "Test" || cff.supplement != 0 {
					t.Fatal("font name or collection metadata", cff)
				}
				if !slices.Equal(cff.gidToCID, []uint16{0, 412, 413, 7}) || !slices.Equal(cff.gidToFD, []uint8{0, 1, 1, 0}) {
					t.Fatal("GID/CID or FD association", cff.gidToCID, cff.gidToFD)
				}
				if len(cff.fontDicts) != 2 || cff.fontDicts[0].hasMatrix || cff.matrix != [6]float64{.001, 0, 0, .001, 0, 0} {
					t.Fatal("font dictionaries or default matrix")
				}
				if !bytes.Equal(cff.data, f.data) || program.face.UnitsPerEm() != 1000 || program.face.NumGlyphs() != 4 || program.face.GlyphAdvance(1) != 500 {
					t.Fatal("program bytes or independent SFNT metrics changed")
				}
			})
		}
	}
}

func TestCFFFixtureIndependentParser(t *testing.T) {
	data := testCFFSFNT(newCIDFixture(2, 3).data)
	if testSFNTChecksum(data) != 0xb1b0afba {
		t.Fatal("fixture SFNT checksum")
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal("fixture rejected by independent SFNT parser:", err)
	}
	gid, err := face.GlyphIndex(nil, 'A')
	if err != nil || gid != 1 || face.NumGlyphs() != 4 {
		t.Fatal("fixture cmap/count", gid, err)
	}
	// Only the test extracts an outline, to establish that the generated fixture
	// is real CFF rather than a byte layout understood solely by our reader.
	segments, err := face.LoadGlyph(nil, gid, fixed.I(1000), nil)
	if err != nil || len(segments) == 0 {
		t.Fatal("fixture charstring rejected by independent parser:", err)
	}
}

func TestCFFPreparationOwnsSnapshots(t *testing.T) {
	f := newCIDFixture(0, 0)
	data := testCFFSFNT(f.data)
	first, err := prepareFontProgram(data)
	if err != nil {
		t.Fatal(err)
	}
	second, err := prepareFontProgram(data)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(data)
	clear(data)
	clear(f.data)
	if !bytes.Equal(first.face.RawData(), want) || !bytes.Equal(first.cff.data, second.cff.data) {
		t.Fatal("preparation borrowed caller bytes")
	}
	// White-box mutation tests independence of otherwise read-only private data.
	first.cff.data[0] = 9
	first.cff.gidToCID[1] = 1
	first.cff.gidToFD[1] = 0
	first.cff.fontDicts[0].hasMatrix = true
	if second.cff.data[0] != 1 || second.cff.gidToCID[1] != 412 || second.cff.gidToFD[1] != 1 || second.cff.fontDicts[0].hasMatrix {
		t.Fatal("independent preparations share mutable backing arrays")
	}
	if !bytes.Equal(first.face.RawData(), want) {
		t.Fatal("CFF metadata aliases the SFNT snapshot")
	}
}

func TestCFFStringsAndMatrices(t *testing.T) {
	if len(cffStandardStrings) != 391 {
		t.Fatal("wrong standard-string table size")
	}
	for sid, want := range map[int]string{0: ".notdef", 1: "space", 379: "001.000", 390: "Semibold", 391: "Custom"} {
		got, err := cffString(sid, [][]byte{[]byte("Custom")})
		if err != nil || got != want {
			t.Fatalf("SID %d: %q, %v", sid, got, err)
		}
	}
	for _, sid := range []int{-1, 392, 65536} {
		if _, err := cffString(sid, [][]byte{[]byte("Custom")}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid SID %d: %v", sid, err)
		}
	}
	// Matrix [0.002 0 0 0.002 0 0], using real, short and long DICT operands.
	matrix := []byte{30, 0x0a, 0x00, 0x2f, 139, 28, 0, 0, 30, 0x2c, 0x3f, 139, 29, 0, 0, 0, 0, 12, 7}
	d, err := cffDICT(matrix)
	if err != nil {
		t.Fatal(err)
	}
	m, present, err := cffFontMatrix(d, [6]float64{})
	if err != nil || !present || m != [6]float64{.002, 0, 0, .002, 0, 0} {
		t.Fatal("explicit matrix", m, present, err)
	}
	// A per-FD matrix is retained as explicit, without applying it to glyphs.
	fd := append(slices.Clone(matrix), 139, 139, 18) // empty Private DICT
	f, err := cffPrepareFD(nil, fd)
	if err != nil || !f.hasMatrix || f.matrix != m {
		t.Fatal("per-FD matrix", f, err)
	}
	for _, data := range [][]byte{
		{139, 12, 7},                          // wrong arity
		{139, 139, 139, 139, 139, 139, 12, 7}, // singular
	} {
		d, err := cffDICT(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := cffFontMatrix(d, [6]float64{}); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid matrix accepted", err)
		}
	}
}

func TestCFFDICTDecoding(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		want float64
	}{
		{[]byte{32}, -107}, {[]byte{246}, 107}, {[]byte{247, 0}, 108},
		{[]byte{250, 255}, 1131}, {[]byte{251, 0}, -108}, {[]byte{254, 255}, -1131},
		{[]byte{28, 128, 0}, -32768}, {[]byte{29, 128, 0, 0, 0}, -2147483648},
		{[]byte{30, 0xe2, 0xa5, 0xff}, -2.5}, {[]byte{30, 0x2b, 0x3f}, 2000},
	} {
		d, err := cffDICT(append(slices.Clone(tc.data), 0))
		if err != nil || len(d.values[0]) != 1 || d.values[0][0].value != tc.want {
			t.Fatal("DICT operand", tc.data, d, err)
		}
	}
	for _, data := range [][]byte{
		{12}, {139}, {28}, {29, 0, 0}, {247}, {255}, {31},
		{30, 0x12}, {30, 0xdf}, {30, 0xff}, {30, 0x1b, 0x99, 0x9f}, {30, 0x12, 0xf0},
		{139, 0, 140, 0}, // duplicate operator
		append(bytes.Repeat([]byte{139}, 49), 0),
	} {
		if _, err := cffDICT(data); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid DICT accepted", data, err)
		}
	}
	for _, data := range [][]byte{{30, 0x1f, 15}, {138, 15}, {139, 140, 15}} {
		d, err := cffDICT(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.integers(15, 1); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid offset operand accepted", data, err)
		}
	}
}

func TestPrivateFontProfileClassification(t *testing.T) {
	f := newCIDFixture(0, 0)
	data := testCFFSFNT(f.data)
	for _, tc := range []struct {
		name string
		edit func([]byte)
		want error
	}{
		{"CFF2", func(b []byte) { copy(b[12:16], "CFF2") }, ErrUnsupported},
		{"variable", func(b []byte) { copy(b[28:32], "fvar") }, ErrUnsupported},
		{"color", func(b []byte) { copy(b[28:32], "COLR") }, ErrUnsupported},
		{"collection", func(b []byte) { copy(b, "ttcf") }, ErrUnsupported},
		{"mixed-outlines", func(b []byte) { copy(b[28:32], "glyf") }, ErrInvalidInput},
		{"wrong-signature", func(b []byte) { copy(b[:4], []byte{0, 1, 0, 0}) }, ErrInvalidInput},
		{"duplicate-tag", func(b []byte) { copy(b[28:32], "CFF ") }, ErrInvalidInput},
		{"table-offset", func(b []byte) { binary.BigEndian.PutUint32(b[20:], 0xffffffff) }, ErrInvalidInput},
		{"table-length", func(b []byte) { binary.BigEndian.PutUint32(b[24:], 0xffffffff) }, ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := slices.Clone(data)
			tc.edit(copy)
			if p, err := prepareFontProgram(copy); p != nil || !errors.Is(err, tc.want) {
				t.Fatal("unsupported or malformed profile", p, err)
			}
		})
	}
	for size := 0; size < 12+8*16; size++ {
		if _, _, err := inspectFontProfile(data[:size]); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("truncated SFNT prefix %d: %v", size, err)
		}
	}
}

func TestPrepareCFFRejectsMalformedMetadata(t *testing.T) {
	set := func(f cidFixture, key string, value uint32) { binary.BigEndian.PutUint32(f.data[f.at[key]:], value) }
	for _, tc := range []struct {
		name   string
		mutate func(cidFixture)
	}{
		{"header-size", func(f cidFixture) { f.data[2] = 3 }},
		{"header-offsize", func(f cidFixture) { f.data[3] = 5 }},
		{"name-first-offset", func(f cidFixture) { f.data[10] = 2 }},
		{"name-outside-table", func(f cidFixture) { f.data[11] = 255 }},
		{"name-delimiter", func(f cidFixture) { f.data[15] = '/' }},
		{"bad-registry-SID", func(f cidFixture) { set(f, "registry", 9000) }},
		{"negative-supplement", func(f cidFixture) { set(f, "supplement", 0xffffffff) }},
		{"predefined-charset", func(f cidFixture) { set(f, "charset-offset", 1) }},
		{"charset-outside-table", func(f cidFixture) { set(f, "charset-offset", 0x7fffffff) }},
		{"duplicate-CID", func(f cidFixture) { copy(f.data[f.at["charset"]+3:], []byte{1, 156}) }},
		{"duplicate-notdef", func(f cidFixture) { copy(f.data[f.at["charset"]+1:], []byte{0, 0}) }},
		{"CIDCount-too-small", func(f cidFixture) { set(f, "cidcount", 413) }},
		{"CIDCount-too-large", func(f cidFixture) { set(f, "cidcount", 65537) }},
		{"unknown-charset", func(f cidFixture) { f.data[f.at["charset"]] = 3 }},
		{"unknown-fdselect", func(f cidFixture) { f.data[f.at["fdselect"]] = 4 }},
		{"fd-index", func(f cidFixture) { f.data[f.at["fdselect"]+1] = 2 }},
		{"fdarray-offset", func(f cidFixture) { set(f, "fdarray-offset", uint32(len(f.data))) }},
		{"private-offset", func(f cidFixture) { set(f, "private0-offset", 0x7fffffff) }},
		{"private-size", func(f cidFixture) { set(f, "private0-size", 0x7fffffff) }},
		{"subrs-inside-private", func(f cidFixture) { binary.BigEndian.PutUint32(f.data[f.at["private1"]+1:], 1) }},
		{"subrs-offset", func(f cidFixture) { binary.BigEndian.PutUint32(f.data[f.at["private1"]+1:], 0x7fffffff) }},
		{"global-index", func(f cidFixture) { f.data[f.at["gsubrs"]+2] = 0 }},
		{"local-index", func(f cidFixture) { f.data[f.at["private1"]+8] = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCIDFixture(0, 0)
			tc.mutate(f)
			p, err := prepareCFF(f.data, 4)
			if p != nil || !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("got partial result or wrong error: %v, %v", p, err)
			}
		})
	}
	f := newCIDFixture(2, 3)
	for i := 0; i < len(f.data); i++ {
		if p, err := prepareCFF(f.data[:i], 4); p != nil || err == nil {
			t.Fatalf("accepted truncated prefix of %d bytes", i)
		}
	}
	if p, err := prepareCFF(f.data, 3); p != nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatal("accepted maxp/CharStrings mismatch", err)
	}
}

func TestCFFUnsupportedProfiles(t *testing.T) {
	// A name-keyed CFF can be recognized without inventing a CID collection.
	nameKeyed := []byte{1, 0, 4, 4}
	nameKeyed = append(nameKeyed, testCFFIndex([]byte("NameKeyedTest"))...)
	nameKeyed = append(nameKeyed, testCFFIndex([]byte{141, 12, 6})...)
	collection := append([]byte{1, 0, 4, 4}, testCFFIndex([]byte("First"), []byte("Second"))...)
	for _, data := range [][]byte{{2, 0, 5, 0, 0}, nameKeyed, collection} {
		if p, err := prepareCFF(data, 4); p != nil || !errors.Is(err, ErrUnsupported) {
			t.Fatal("excluded profile", p, err)
		}
	}
}

func TestCFFOutputRemainsGated(t *testing.T) {
	data := testCFFSFNT(newCIDFixture(0, 0).data)
	if _, err := prepareFontProgram(data); err != nil {
		t.Fatal("fixture must pass preparation", err)
	}
	if _, err := prepareOutputFont(data); !errors.Is(err, ErrUnsupported) {
		t.Fatal("CFF output gate was opened", err)
	}
	var d Document
	p := page(t, &d, 100, 100)
	font := neutralFont(t, data, "absent/CID.otf", 12, .012)
	before := encoded(t, &d)
	batch := batchOf(t,
		fillOp(t, print.Rect{W: 20, H: 20}, black, print.RolePageBackground),
		runOp(t, font, []print.Glyph{{ID: 1, X: 20, Y: 40}}, black))
	if err := p.Submit(batch); !errors.Is(err, ErrUnsupported) || !errors.Is(err, print.ErrUnsupported) {
		t.Fatal("CID CFF submitted to TrueType path", err)
	}
	if len(d.fonts) != 0 || len(p.fonts) != 0 || len(p.stream.Bytes()) != 0 || !bytes.Equal(before, encoded(t, &d)) {
		t.Fatal("CFF rejection changed document state")
	}
}

func TestCFFMappingBoundaries(t *testing.T) {
	for _, data := range [][]byte{{0, 255, 255}, {1, 255, 255, 0}, {2, 255, 255, 0, 0}} {
		cids, err := cffReadCharset(data, 2, 65536)
		if err != nil || !slices.Equal(cids, []uint16{0, 65535}) {
			t.Fatal("maximum CID", cids, err)
		}
	}
	for _, data := range [][]byte{{1, 255, 255, 1}, {2, 255, 255, 0, 1}, {1, 0, 1, 2}, {2, 0, 1, 0, 2}, {0, 1}, {1, 0, 1}} {
		if cids, err := cffReadCharset(data, 3, 65536); cids != nil || !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid charset range", data, err)
		}
	}
	for _, data := range [][]byte{
		{3, 0, 1, 0, 1, 0, 0, 4},          // does not start at GID 0
		{3, 0, 1, 0, 0, 0, 0, 3},          // wrong sentinel
		{3, 0, 2, 0, 0, 0, 0, 0, 1, 0, 4}, // repeated first GID
		{3, 0, 1, 0, 0, 2, 0, 4},          // FD index outside array
		{3, 0, 1, 0, 0, 0},                // truncated range/sentinel
	} {
		if fds, err := cffReadFDSelect(data, 4, 2); fds != nil || !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid FDSelect range", data, err)
		}
	}
}

func FuzzPrepareCFF(f *testing.F) {
	f.Add(newCIDFixture(0, 0).data, uint16(4))
	f.Add(newCIDFixture(2, 3).data, uint16(4))
	f.Add([]byte{2, 0, 5, 0, 0}, uint16(4))
	f.Fuzz(func(t *testing.T, data []byte, count uint16) {
		p, err := prepareCFF(data, int(count))
		if err != nil {
			if p != nil || !errors.Is(err, ErrInvalidInput) && !errors.Is(err, ErrUnsupported) {
				t.Fatal("partial result or unclassified error", err)
			}
			return
		}
		if len(p.gidToCID) != int(count) || len(p.gidToFD) != int(count) || !bytes.Equal(p.data, data) {
			t.Fatal("successful preparation violated invariants")
		}
	})
}

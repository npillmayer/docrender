package pdf

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// These readers decode CFF1 containers only, not Type 2 charstring programs.
// Offsets are checked against the supplied table before slicing or allocating.
// Reference: Adobe Technical Note #5176, sections 4 and 5.

func cffInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: CFF: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

// cffIndex returns borrowed object views and the first byte after the INDEX.
// Offsets are one-based; empty INDEXes have no offSize or offset array.
func cffIndex(data []byte, pos int) ([][]byte, int, error) {
	if pos < 0 || pos > len(data)-2 {
		return nil, 0, cffInvalid("truncated INDEX at %d", pos)
	}
	n := int(binary.BigEndian.Uint16(data[pos:]))
	pos += 2
	if n == 0 {
		return nil, pos, nil
	}
	if pos == len(data) || data[pos] < 1 || data[pos] > 4 {
		return nil, 0, cffInvalid("invalid INDEX offSize")
	}
	size := int(data[pos])
	pos++
	base := pos + (n+1)*size
	if base > len(data) {
		return nil, 0, cffInvalid("truncated INDEX offsets")
	}
	offsets := make([]int, n+1)
	for i := range offsets {
		var offset uint32
		for _, b := range data[pos+i*size : pos+(i+1)*size] {
			offset = offset<<8 | uint32(b)
		}
		if offset == 0 || uint64(offset)-1 > uint64(len(data)-base) {
			return nil, 0, cffInvalid("INDEX offset outside table")
		}
		offsets[i] = int(offset - 1)
		if i == 0 && offset != 1 || i > 0 && offsets[i] < offsets[i-1] {
			return nil, 0, cffInvalid("invalid INDEX offset order")
		}
	}
	objects := make([][]byte, n)
	for i := range objects {
		objects[i] = data[base+offsets[i] : base+offsets[i+1]]
	}
	return objects, base + offsets[n], nil
}

// cffNumber preserves whether an operand was encoded as an integer: offsets,
// SIDs and counts require integers even when a real has an integral value.
type cffNumber struct {
	value   float64
	integer bool
}

type cffDict struct {
	first  uint16
	values map[uint16][]cffNumber
}

// cffDICT records operators without assigning semantics to unrelated metadata.
// Required operators are checked by the preparation code for arity and type.
func cffDICT(data []byte) (cffDict, error) {
	d := cffDict{values: make(map[uint16][]cffNumber)}
	var stack []cffNumber
	for pos := 0; pos < len(data); {
		b := data[pos]
		if b <= 21 {
			pos++
			op := uint16(b)
			if b == 12 {
				if pos == len(data) {
					return cffDict{}, cffInvalid("truncated DICT operator")
				}
				op = 0x0c00 | uint16(data[pos])
				pos++
			}
			if _, duplicate := d.values[op]; duplicate {
				return cffDict{}, cffInvalid("duplicate DICT operator %#x", op)
			}
			if len(d.values) == 0 {
				d.first = op
			}
			d.values[op] = stack
			stack = nil
			continue
		}
		n, used, err := cffOperand(data[pos:])
		if err != nil {
			return cffDict{}, err
		}
		if len(stack) == 48 {
			return cffDict{}, cffInvalid("DICT operand stack exceeds 48")
		}
		stack = append(stack, n)
		pos += used
	}
	if len(stack) != 0 {
		return cffDict{}, cffInvalid("DICT ends with unused operands")
	}
	return d, nil
}

func cffOperand(data []byte) (cffNumber, int, error) {
	b := data[0] // cffDICT calls only with nonempty input.
	n, size := int64(0), 1
	switch {
	case b >= 32 && b <= 246:
		n = int64(b) - 139
	case b >= 247 && b <= 254:
		if len(data) < 2 {
			return cffNumber{}, 0, cffInvalid("truncated DICT integer")
		}
		size = 2
		if b <= 250 {
			n = int64(b-247)*256 + int64(data[1]) + 108
		} else {
			n = -int64(b-251)*256 - int64(data[1]) - 108
		}
	case b == 28 || b == 29:
		size = 3
		if b == 29 {
			size = 5
		}
		if len(data) < size {
			return cffNumber{}, 0, cffInvalid("truncated DICT integer")
		}
		if b == 28 {
			n = int64(int16(binary.BigEndian.Uint16(data[1:])))
		} else {
			n = int64(int32(binary.BigEndian.Uint32(data[1:])))
		}
	case b == 30:
		return cffReal(data)
	default:
		return cffNumber{}, 0, cffInvalid("reserved DICT byte %d", b)
	}
	return cffNumber{value: float64(n), integer: true}, size, nil
}

// cffReal decodes the nibble representation, including exponent notation and
// the required full-byte terminator padding.
func cffReal(data []byte) (cffNumber, int, error) {
	var text strings.Builder
	for i := 1; i < len(data); i++ {
		for half, nibble := range []byte{data[i] >> 4, data[i] & 15} {
			switch {
			case nibble <= 9:
				text.WriteByte('0' + nibble)
			case nibble == 10:
				text.WriteByte('.')
			case nibble == 11:
				text.WriteByte('E')
			case nibble == 12:
				text.WriteString("E-")
			case nibble == 14:
				text.WriteByte('-')
			case nibble == 15:
				if half == 0 && data[i]&15 != 15 {
					return cffNumber{}, 0, cffInvalid("invalid DICT real padding")
				}
				value, err := strconv.ParseFloat(text.String(), 64)
				if err != nil || !finite(value) {
					return cffNumber{}, 0, cffInvalid("invalid DICT real")
				}
				return cffNumber{value: value}, i + 1, nil
			default:
				return cffNumber{}, 0, cffInvalid("reserved DICT real nibble")
			}
		}
	}
	return cffNumber{}, 0, cffInvalid("unterminated DICT real")
}

// integers requires exactly n nonnegative signed-32-bit integer operands.
func (d cffDict) integers(op uint16, n int) ([]int, error) {
	values, ok := d.values[op]
	if !ok || len(values) != n {
		return nil, cffInvalid("missing or malformed DICT operator %#x", op)
	}
	result := make([]int, n)
	for i, v := range values {
		if !v.integer || v.value < 0 || v.value > 0x7fffffff {
			return nil, cffInvalid("invalid integer for DICT operator %#x", op)
		}
		result[i] = int(v.value)
	}
	return result, nil
}

func (d cffDict) integer(op uint16, fallback int) (int, error) {
	if _, ok := d.values[op]; !ok {
		return fallback, nil
	}
	v, err := d.integers(op, 1)
	if err != nil {
		return 0, err
	}
	return v[0], nil
}

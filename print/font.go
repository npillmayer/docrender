package print

import (
	"fmt"
	"io"

	"github.com/npillmayer/typography/fontresource"
)

// FontRef retains an exact font resource, physical em size and captured font-unit
// conversion. Its zero value is invalid. Copies share immutable data and remain
// usable independently of the producer; no font service or PDF binding is held.
type FontRef struct {
	data *fontData
}

// fontData owns the resource wrapper by value, so replacing a producer's wrapper
// cannot retarget a reference. Resource's private immutable bytes remain shared.
type fontData struct {
	resource  fontresource.Resource
	emSizeBP  float64
	unitsToBP float64
}

// NewFontRef captures resource by value, sharing its immutable bytes. Resource
// must be nonnil and nonempty; emSizeBP and unitsToBP must be finite and positive.
// Keep the input wrapper stable during construction. Replacing it afterward does
// not affect the reference.
//
// This only checks structural validity and reads one retained byte to reject an
// empty snapshot. It performs no font parsing, file loading or service calls.
// The producer supplies the exact resource associated with its GIDs; the target
// checks format support, GID bounds and scale agreement with the font program.
// Failure returns an invalid FontRef and wraps ErrInvalidInput.
func NewFontRef(resource *fontresource.Resource, emSizeBP, unitsToBP float64) (FontRef, error) {
	if resource == nil || !finite(emSizeBP) || emSizeBP <= 0 || !finite(unitsToBP) || unitsToBP <= 0 {
		return FontRef{}, invalid("font resource, em size or font-unit conversion")
	}
	snapshot := *resource
	reader := snapshot.Open()
	defer reader.Close()
	var first [1]byte
	if _, err := io.ReadFull(reader, first[:]); err != nil {
		return FontRef{}, fmt.Errorf("%w: empty font resource: %w", ErrInvalidInput, err)
	}
	return FontRef{data: &fontData{resource: snapshot, emSizeBP: emSizeBP, unitsToBP: unitsToBP}}, nil
}

// Valid reports whether f was structurally constructed. It does not establish
// font-program validity or compatibility with a particular target.
func (f FontRef) Valid() bool { return f.data != nil }

// Resource returns a copied wrapper sharing immutable font bytes. Its Open, ID
// and SHA256 methods expose the bytes and identity without mutable storage.
// An invalid reference returns an empty resource.
func (f FontRef) Resource() fontresource.Resource {
	if f.data == nil {
		return fontresource.Resource{}
	}
	return f.data.resource
}

// EmSizeBP returns the physical em size in big points, or zero for an invalid ref.
func (f FontRef) EmSizeBP() float64 {
	if f.data == nil {
		return 0
	}
	return f.data.emSizeBP
}

// UnitsToBP returns the captured conversion from font units to big points, or
// zero for an invalid reference. Glyph origins are already in big points and
// must not be scaled by this value again.
func (f FontRef) UnitsToBP() float64 {
	if f.data == nil {
		return 0
	}
	return f.data.unitsToBP
}

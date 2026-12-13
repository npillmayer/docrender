package pdf

import (
	"fmt"
	"io"
	"math"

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

// BindFont binds a sized instance to this document for [Page.PaintGlyphs].
// Its face must implement [fontmeta.ResourceFace] and supply the exact
// static TrueType program used to select the glyph IDs. The captured scale
// must agree with the program's units per em and the instance's size.
//
// BindFont uses the existing scale and retained bytes. It does not reopen
// files, rebind the face or query metrics. After success, painting and
// writing no longer need the upstream font services. Sizes and pages share
// one embedded program per distinct binary. Failure leaves the document
// unchanged.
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
	program, err := b.program(resource, sha256)
	if err != nil {
		return Font{}, err
	}
	// The retained conversion must agree with the exact program's UPEM and
	// physical em size. This guards against a mismatched resource association.
	scaledEm := unitsToBP * float64(program.face.UnitsPerEm())
	if !finite(scaledEm) || math.Abs(scaledEm-em) > em*1e-9 {
		return Font{}, fmt.Errorf("%w: retained scale disagrees with font program", ErrInvalidInput)
	}
	return Font{owner: b.owner, program: program, size: em}, nil
}

// program stages a private program on first use. Equal bytes can have
// different provenance and sizes, so only the digest identifies a program.
// Callers discard the entire staging area if any later check fails.
func (b *fontBindings) program(resource fontresource.Resource, sha256 string) (*fontProgram, error) {
	for _, candidate := range b.programs {
		if candidate.sha256 == sha256 {
			return candidate, nil
		}
	}
	r := resource.Open()
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("pdf: read retained font: %w", err)
	}
	program, err := prepareOutputFont(data)
	if err != nil {
		return nil, err
	}
	program.sha256 = sha256
	program.name = fmt.Sprintf("F%d", len(b.programs)+1)
	b.programs = append(b.programs, program)
	return program, nil
}

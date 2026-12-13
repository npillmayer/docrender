package pdf

import (
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/carlos7ags/folio/content"
)

var (
	// ErrInvalidInput identifies invalid geometry, GIDs or resource bindings.
	ErrInvalidInput = errors.New("pdf: invalid input")
	// ErrUnsupported identifies input outside the supported font/paint profile.
	ErrUnsupported = errors.New("pdf: unsupported by initial backend profile")
)

// Document owns page streams and font embedding state. Its zero value is ready
// to use. Do not copy a Document after first use. A Document and its Pages must
// be used serially; separate Documents have independent mutable state.
type Document struct {
	pages []*Page
	fonts []*fontProgram
}

// Page belongs to the Document that created it through [Document.AddPage].
// Its zero value is invalid. Do not copy it; use it and its owner serially.
type Page struct {
	owner         *Document
	width, height float64
	stream        *content.Stream
	fonts         map[*fontProgram]bool
}

// Glyph pairs a glyph ID with its final baseline origin on a page.
// Bind Font with [Document.BindFont] on the destination document.
// ID zero paints the font's .notdef glyph. X and Y include shaping
// offsets in big points, measured right and down from the top left.
// [Page.PaintGlyphs] requires an opaque Color (alpha 255).
type Glyph struct {
	Font  Font
	ID    uint32
	X, Y  float64
	Color color.NRGBA
}

// AddPage appends a page with the given dimensions in big points. Width and
// height must each be between 0.000001 and 14400 inclusive.
// An invalid request wraps [ErrInvalidInput] without adding a page.
func (d *Document) AddPage(width, height float64) (*Page, error) {
	if d == nil || !validPageExtent(width) || !validPageExtent(height) {
		return nil, fmt.Errorf("%w: page dimensions", ErrInvalidInput)
	}
	p := &Page{owner: d, width: width, height: height, stream: content.NewStream(), fonts: make(map[*fontProgram]bool)}
	d.pages = append(d.pages, p)
	return p, nil
}

// Use the precision of the content stream and the PDF default user-space limit.
func validPageExtent(v float64) bool { return v >= 1e-6 && v <= 14400 }

// PaintGlyphs paints glyphs in the supplied order. It validates the entire
// slice before drawing and releases it on return. Each origin is absolute
// and independent of the preceding glyph's width. Finite positions outside
// the page are allowed.
func (p *Page) PaintGlyphs(glyphs []Glyph) error {
	if err := p.validateGlyphs(glyphs); err != nil {
		return err
	}
	p.paintGlyphs(glyphs)
	return nil
}

// validateGlyphs checks bindings, geometry and paint without encoding glyphs.
// EncodeGIDs would change Folio's used-glyph tracking before validation ends.
func (p *Page) validateGlyphs(glyphs []Glyph) error {
	if p == nil || p.owner == nil {
		return fmt.Errorf("%w: page", ErrInvalidInput)
	}
	for i, g := range glyphs {
		if g.Font.owner != p.owner || g.Font.program == nil {
			return fmt.Errorf("%w: glyph %d has no font binding in this document", ErrInvalidInput, i)
		}
		if g.ID > math.MaxUint16 || int(g.ID) >= g.Font.program.face.NumGlyphs() {
			return fmt.Errorf("%w: glyph %d ID %d outside bound font", ErrInvalidInput, i, g.ID)
		}
		if !p.validGlyphOrigin(g.X, g.Y) {
			return fmt.Errorf("%w: glyph %d origin", ErrInvalidInput, i)
		}
		if g.Color.A != 255 {
			return fmt.Errorf("%w: glyph %d paint requires opaque RGB", ErrUnsupported, i)
		}
	}
	return nil
}

// Check both the supplied coordinates and the Y value written to PDF.
func (p *Page) validGlyphOrigin(x, y float64) bool {
	return finite(x) && finite(y) && finite(p.height-y)
}

// paintGlyphs emits preflighted glyphs in order. The in-memory Folio stream and
// GID encoder have no error-returning operations; destination I/O is in WriteTo.
func (p *Page) paintGlyphs(glyphs []Glyph) {
	if len(glyphs) == 0 {
		return
	}
	s := p.stream
	s.SaveState()
	s.BeginText()
	for _, g := range glyphs {
		program := g.Font.program
		program.used = true
		p.fonts[program] = true
		s.SetFillColorRGB(float64(g.Color.R)/255, float64(g.Color.G)/255, float64(g.Color.B)/255)
		s.SetFont(program.name, g.Font.size)
		s.SetTextMatrix(1, 0, 0, 1, g.X, p.height-g.Y)
		// Empty text registers exact GIDs without introducing a source-text
		// dependency. WriteTo removes Folio's resulting placeholder ToUnicode.
		s.ShowTextHex(program.trueType.EncodeGIDs([]uint16{uint16(g.ID)}, ""))
	}
	s.EndText()
	s.RestoreState()
}

// FillRect paints an opaque rectangle with a top-left origin. Its extent must
// be finite and nonnegative. Coordinates and extents use big points; positions
// may lie outside the page. Paint.A must be 255. A valid zero width or height
// is a no-op, but page, geometry and paint are still validated before returning.
func (p *Page) FillRect(x, y, width, height float64, paint color.NRGBA) error {
	if err := p.validateRect(x, y, width, height); err != nil {
		return err
	}
	if paint.A != 255 {
		return fmt.Errorf("%w: rectangle paint requires opaque RGB", ErrUnsupported)
	}
	p.fillRect(x, y, width, height, paint)
	return nil
}

// validateRect checks the PDF-axis conversion as well as top-left geometry.
// Paint policy is separate so neutral submissions can accept transparent fills.
func (p *Page) validateRect(x, y, width, height float64) error {
	if p == nil || p.owner == nil || !finite(x) || !finite(y) || !finite(width) || !finite(height) || width < 0 || height < 0 {
		return fmt.Errorf("%w: rectangle", ErrInvalidInput)
	}
	bottom := p.height - y - height
	if !finite(bottom) || !finite(x+width) || !finite(y+height) {
		return fmt.Errorf("%w: rectangle extent", ErrInvalidInput)
	}
	return nil
}

// fillRect emits an already validated opaque rectangle without further failure
// points. It is shared by direct calls and fully preflighted batch submission.
func (p *Page) fillRect(x, y, width, height float64, paint color.NRGBA) {
	if width == 0 || height == 0 {
		return
	}
	p.stream.SaveState()
	p.stream.SetFillColorRGB(float64(paint.R)/255, float64(paint.G)/255, float64(paint.B)/255)
	p.stream.Rectangle(x, p.height-y-height, width, height)
	p.stream.Fill()
	p.stream.RestoreState()
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

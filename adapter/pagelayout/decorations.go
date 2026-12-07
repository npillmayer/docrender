// Package pagelayout converts resolved page, frame and box decoration into
// drawing output. Box ordering, paragraph playback and atomic entry remain in
// pagelayout; this adapter handles one supplied decoration at a time.
//
// For normal PDF output, import as pgpdf and bind [PDFDecorations] to a pdf.Page
// with CSS dimensions multiplied by 0.75. Pass the callbacks alongside
// pdf.Page.PaintFragmentGlyphs to pagelayout/paint/typography.WalkPage. This path
// requires no captured print page or transform. The caller owns page delivery
// and document lifecycle.
//
// For the neutral boundary or print extensions, import as pgprint and pass
// [Decorations] a print.Target for neutral immutable
// batches. Combine its callbacks with docrender/adapter/typography.FragmentGlyphs
// in pagelayout/paint/typography.WalkPage. Each decoration is validated and built
// completely before one submission, with background before border operations.
// Batches retain paint roles, all alpha values and no source/preparation handles.
// A concrete drawing target must be supplied by the caller.
//
// A pdf.Page can consume these batches directly. To inspect or rewrite drawing
// first, use the temporary target from print.CapturePage with both adapters,
// then print.Rewrite and print.ReplayPage as needed. Capture and rewriting retain
// immutable values; they do not establish the PDF backend's font/paint support.
//
// Decoration geometry uses CSS pixels, top-left, Y down; the glyph callback's
// translation is already in big points. Both adapters convert decoration units
// once and use supplied page origins and effective continuation edges. Their
// square solid-border profile requires a common color on positive-width sides,
// or wholly transparent sides. PDF additionally restricts alpha to opaque or
// transparent paint. Neither adapter chooses paragraph order, visits children
// or adds clipping. Semantic text and display-list design remain outside scope.
package pagelayout

import (
	"fmt"
	"image/color"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

// PDFDecorations binds page, frame and box decoration to target. Binding performs
// no drawing or validation; target must be a page created by pdf.Document.AddPage.
// Each callback validates its complete decoration before drawing its background,
// then its borders. Failures preserve pdf.ErrInvalidInput, pdf.ErrUnsupported or
// the backend cause. Earlier decorations are not rolled back.
//
// Geometry arrives in CSS pixels, top-left, Y down. It is converted to big points
// once; the backend handles the PDF axis convention. Box uses the supplied
// pageBorder and effective Edges.Border, without resolving ancestors or removing
// continuation edges again. No clipping or source-root background propagation
// is introduced.
//
// The supported profile is transparent/opaque backgrounds and square solid
// borders with one common opaque color on all positive-width sides, or wholly
// transparent borders. Widths may differ; zero-width sides have no paint.
// Partial alpha, other positive-width border styles and mixed side colors are
// unsupported.
// Geometry must be finite and nonnegative in extent, with opposite border widths
// fitting within the corresponding extent. Degenerate rectangles draw nothing.
//
// The closures retain only target. Use its document serially and keep it valid
// throughout the calls. The adapter neither creates nor finalizes pages/documents,
// and retains no source, preparation, glyph or font data.
func PDFDecorations(target *pdf.Page) paint.Decorations {
	return paint.Decorations{
		Marker: Decorations(target).Marker,
		Page: func(p template.PageInfo) error {
			if err := decorate(target, layout.Rect{W: p.Width, H: p.Height}, layout.Edges{}, p.Paint.Background, [4]content.BorderPaint{}); err != nil {
				return fmt.Errorf("pdf decoration page: %w", err)
			}
			return nil
		},
		Frame: func(f template.FrameInfo) error {
			b := f.Paint.Borders
			borders := [4]content.BorderPaint{
				{Style: string(b.Top.Style), Color: b.Top.Color},
				{Style: string(b.Right.Style), Color: b.Right.Color},
				{Style: string(b.Bottom.Style), Color: b.Bottom.Color},
				{Style: string(b.Left.Style), Color: b.Left.Color},
			}
			if err := decorate(target, f.BorderBox, f.Border, f.Paint.Background, borders); err != nil {
				return fmt.Errorf("pdf decoration frame %d: %w", f.ID, err)
			}
			return nil
		},
		Box: func(c content.FitContainer, pageBorder layout.Rect) error {
			if err := decorate(target, pageBorder, c.Edges.Border, c.Paint.Background, c.Paint.Borders); err != nil {
				if info, ok := c.Box.Info(); ok {
					return fmt.Errorf("pdf decoration box %d:%d: %w", info.Tree, info.ID, err)
				}
				return fmt.Errorf("pdf decoration box: %w", err)
			}
			return nil
		},
	}
}

// decorate validates one complete decoration before emitting background and
// border bands. borders uses the content snapshot's top/right/bottom/left order.
func decorate(target *pdf.Page, rect layout.Rect, edges layout.Edges, background color.NRGBA, borders [4]content.BorderPaint) error {
	// Work in float64 CSS pixels, then convert each final band once. In
	// particular, adding finite float32 positions must not overflow in float32.
	x, y, w, h := float64(rect.X), float64(rect.Y), float64(rect.W), float64(rect.H)
	widths := [4]float64{float64(edges.Top), float64(edges.Right), float64(edges.Bottom), float64(edges.Left)}
	if !finite(x) || !finite(y) || !finite(w) || !finite(h) || w < 0 || h < 0 {
		return fmt.Errorf("%w: decoration rectangle", pdf.ErrInvalidInput)
	}
	for i, width := range widths {
		if !finite(width) || width < 0 {
			return fmt.Errorf("%w: border width on side %d", pdf.ErrInvalidInput, i)
		}
	}
	// Extents and effective edges are published in float32. Use that precision
	// for their sums, so an empty box with 0.1 + 0.4 pixel borders still fits its
	// published 0.5 pixel height. Positions and final band conversion use float64.
	horizontal, vertical := edges.Left+edges.Right, edges.Top+edges.Bottom
	if horizontal > rect.W || vertical > rect.H {
		return fmt.Errorf("%w: border widths exceed decoration extent", pdf.ErrInvalidInput)
	}
	t, r, b, l := widths[0], widths[1], widths[2], widths[3]
	middle := float64(rect.H - vertical)
	if background.A != 0 && background.A != 255 {
		return fmt.Errorf("%w: background requires opaque RGB or transparent paint", pdf.ErrUnsupported)
	}
	var common color.NRGBA
	haveBorder := false
	for i, width := range widths {
		if width == 0 {
			continue // Effective fragment edges override retained source paint.
		}
		border := borders[i]
		switch border.Style {
		case "solid":
		case "none", "hidden":
			return fmt.Errorf("%w: positive effective width for %s border on side %d", pdf.ErrInvalidInput, border.Style, i)
		default:
			return fmt.Errorf("%w: border style %q on side %d", pdf.ErrUnsupported, border.Style, i)
		}
		if border.Color.A != 0 && border.Color.A != 255 {
			return fmt.Errorf("%w: border alpha on side %d", pdf.ErrUnsupported, i)
		}
		if haveBorder && (common.A != border.Color.A || common.A != 0 && common != border.Color) {
			return fmt.Errorf("%w: positive-width borders need one opaque color or wholly transparent paint", pdf.ErrUnsupported)
		}
		common, haveBorder = border.Color, true
	}
	// The backend's zero-area no-op validates the page, even when all paint is
	// transparent. Binding itself stays effect-free and needs no new backend API.
	if err := target.FillRect(0, 0, 0, 0, color.NRGBA{A: 255}); err != nil {
		return err
	}
	fill := func(x, y, w, h float64, c color.NRGBA) error {
		if w == 0 || h == 0 {
			return nil
		}
		return target.FillRect(.75*x, .75*y, .75*w, .75*h, c)
	}
	if background.A == 255 {
		if err := fill(x, y, w, h, background); err != nil {
			return err
		}
	}
	if !haveBorder || common.A == 0 {
		return nil
	}
	// Full-width top/bottom and the remaining middle sides do not overlap.
	// The shared color makes their allocation of corners visually immaterial.
	for _, band := range [4][4]float64{
		{x, y, w, t},
		{x, y + h - b, w, b},
		{x, y + t, l, middle},
		{x + w - r, y + t, r, middle},
	} {
		if err := fill(band[0], band[1], band[2], band[3], common); err != nil {
			return err
		}
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

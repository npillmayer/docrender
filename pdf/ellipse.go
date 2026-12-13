package pdf

import (
	"image/color"

	"github.com/npillmayer/docrender/print"
)

// paintEllipse converts top-left bounds to Folio's center and radii.
// A zero stroke selects a fill. Save and restore isolate the line width
// and paint from subsequent drawing.
func (p *Page) paintEllipse(r print.Rect, stroke float64, ink color.NRGBA) {
	p.stream.SaveState()
	if stroke == 0 {
		p.stream.SetFillColorRGB(float64(ink.R)/255, float64(ink.G)/255, float64(ink.B)/255)
	} else {
		p.stream.SetStrokeColorRGB(float64(ink.R)/255, float64(ink.G)/255, float64(ink.B)/255)
		p.stream.SetLineWidth(stroke)
	}
	p.stream.Ellipse(r.X+r.W/2, p.height-(r.Y+r.H/2), r.W/2, r.H/2)
	if stroke == 0 {
		p.stream.Fill()
	} else {
		p.stream.Stroke()
	}
	p.stream.RestoreState()
}

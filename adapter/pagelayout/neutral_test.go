package pagelayout_test

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

var black = color.NRGBA{A: 255}
var red = color.NRGBA{R: 255, A: 255}
var blue = color.NRGBA{B: 255, A: 255}

func borders(c color.NRGBA) [4]content.BorderPaint {
	b := content.BorderPaint{Style: "solid", Color: c}
	return [4]content.BorderPaint{b, b, b, b}
}

// captureTarget accepts every print value for inspection. A configured failure
// rejects the entire submission, preserving previously accepted batches.
type captureTarget struct {
	calls   int
	batches []print.Batch
	fail    error
}

func (c *captureTarget) Submit(batch print.Batch) error {
	c.calls++
	if c.fail != nil {
		return c.fail
	}
	c.batches = append(c.batches, batch)
	return nil
}

type capturedFill struct {
	rect print.Rect
	ink  color.NRGBA
	role print.PaintRole
}

func assertBatch(t *testing.T, batch print.Batch, want []capturedFill) {
	t.Helper()
	if batch.Len() != len(want) {
		t.Fatalf("operations: %d, want %d", batch.Len(), len(want))
	}
	for i, fill := range want {
		op, _ := batch.Op(i)
		r, ok := op.Rect()
		if !ok || op.Kind() != print.OpFillRect || r != fill.rect || op.Color() != fill.ink || op.Role() != fill.role {
			t.Fatalf("operation %d: rect %+v ink %+v role %d; want %+v", i, r, op.Color(), op.Role(), fill)
		}
	}
}

func TestNeutralPageFrameAndBoxMapping(t *testing.T) {
	var target captureTarget
	a := pgprint.Decorations(&target)
	if a.Page == nil || a.Frame == nil || a.Box == nil || a.Marker == nil || a.Image != nil {
		t.Fatal("expected page, frame, box and marker callbacks only")
	}
	if target.calls != 0 {
		t.Fatal("binding submitted drawing")
	}
	p := template.PageInfo{Width: 400, Height: 800, Paint: template.Paint{Background: blue}}
	// Page borders have no effective widths in this profile.
	p.Paint.Borders.Top = template.BorderPaint{Style: "dashed", Color: red}
	if err := a.Page(p); err != nil {
		t.Fatal(err)
	}
	b := template.BorderPaint{Style: template.BorderSolid, Color: black}
	f := template.FrameInfo{ID: 3, BorderBox: layout.Rect{X: 12, Y: 20, W: 80, H: 60}, ContentBox: layout.Rect{X: 999, Y: 999},
		Margin: layout.Edges{Top: 99}, Padding: layout.Edges{Left: 50}, Border: layout.Edges{Top: 2, Right: 4, Bottom: 6, Left: 8},
		Paint: template.Paint{Background: red, Borders: template.BorderPaints{Top: b, Right: b, Bottom: b, Left: b}}}
	if err := a.Frame(f); err != nil {
		t.Fatal(err)
	}
	c := content.FitContainer{First: false, Last: false, Geometry: layout.LayoutGeometry{RelativeTo: 999, Frame: layout.Rect{X: 999, Y: 999}},
		Edges: layout.BoxEdges{Border: f.Border}, Paint: content.Paint{Background: red, Borders: borders(black)}}
	if err := a.Box(c, f.BorderBox); err != nil {
		t.Fatal(err)
	}
	if target.calls != 3 || len(target.batches) != 3 {
		t.Fatal("decoration was split into multiple submissions")
	}
	// Overwrite the caller's snapshots; accepted batches must remain independent.
	p, f, c = template.PageInfo{}, template.FrameInfo{}, content.FitContainer{}
	assertBatch(t, target.batches[0], []capturedFill{{print.Rect{W: 300, H: 600}, blue, print.RolePageBackground}})
	want := []capturedFill{
		{print.Rect{X: 9, Y: 15, W: 60, H: 45}, red, print.RoleFrameBackground},
		{print.Rect{X: 9, Y: 15, W: 60, H: 1.5}, black, print.RoleBorder},
		{print.Rect{X: 9, Y: 55.5, W: 60, H: 4.5}, black, print.RoleBorder},
		{print.Rect{X: 9, Y: 16.5, W: 6, H: 39}, black, print.RoleBorder},
		{print.Rect{X: 66, Y: 16.5, W: 3, H: 39}, black, print.RoleBorder},
	}
	assertBatch(t, target.batches[1], want)
	want[0].role = print.RoleBoxBackground
	assertBatch(t, target.batches[2], want)
}

func TestNeutralContinuationEdgesAndNegativeOrigins(t *testing.T) {
	var target captureTarget
	a := pgprint.Decorations(&target)
	c := content.FitContainer{First: true, Paint: content.Paint{Background: red, Borders: borders(black)},
		Edges: layout.BoxEdges{Border: layout.Edges{Top: 2, Right: 1, Left: 3}}}
	// A source style on an absent effective edge must not prevent conversion.
	c.Paint.Borders[2] = content.BorderPaint{Style: "dotted", Color: blue}
	if err := a.Box(c, layout.Rect{X: -4, Y: 10, W: 40, H: 30}); err != nil {
		t.Fatal(err)
	}
	c.First, c.Last = false, true
	c.Edges.Border.Top, c.Edges.Border.Bottom = 0, 4
	c.Paint.Borders[0], c.Paint.Borders[2] = c.Paint.Borders[2], c.Paint.Borders[0]
	if err := a.Box(c, layout.Rect{X: 8, Y: -2, W: 40, H: 30}); err != nil {
		t.Fatal(err)
	}
	assertBatch(t, target.batches[0], []capturedFill{
		{print.Rect{X: -3, Y: 7.5, W: 30, H: 22.5}, red, print.RoleBoxBackground},
		{print.Rect{X: -3, Y: 7.5, W: 30, H: 1.5}, black, print.RoleBorder},
		{print.Rect{X: -3, Y: 9, W: 2.25, H: 21}, black, print.RoleBorder},
		{print.Rect{X: 26.25, Y: 9, W: .75, H: 21}, black, print.RoleBorder},
	})
	assertBatch(t, target.batches[1], []capturedFill{
		{print.Rect{X: 6, Y: -1.5, W: 30, H: 22.5}, red, print.RoleBoxBackground},
		{print.Rect{X: 6, Y: 18, W: 30, H: 3}, black, print.RoleBorder},
		{print.Rect{X: 6, Y: -1.5, W: 2.25, H: 19.5}, black, print.RoleBorder},
		{print.Rect{X: 35.25, Y: -1.5, W: .75, H: 19.5}, black, print.RoleBorder},
	})
}

func TestNeutralAlphaAndNoInkAreRetained(t *testing.T) {
	var target captureTarget
	a := pgprint.Decorations(&target)
	ink := color.NRGBA{R: 40, G: 60, B: 80, A: 127}
	c := content.FitContainer{Paint: content.Paint{Background: ink, Borders: borders(ink)},
		Edges: layout.BoxEdges{Border: layout.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1}}}
	if err := a.Box(c, layout.Rect{W: 10, H: 10}); err != nil {
		t.Fatal(err)
	}
	if target.calls != 1 || target.batches[0].Len() != 5 {
		t.Fatal("expected a single batch with background and four borders")
	}
	for i := range target.batches[0].Len() {
		op, _ := target.batches[0].Op(i)
		if op.Color() != ink {
			t.Fatal("alpha changed", op.Color())
		}
	}
	// Wholly transparent sides may retain different invisible RGB components.
	c.Paint.Background.A = 0
	for i := range c.Paint.Borders {
		c.Paint.Borders[i].Color = color.NRGBA{R: uint8(i + 1)}
	}
	if err := a.Box(c, layout.Rect{W: 10, H: 2}); err != nil {
		t.Fatal(err)
	}
	batch := target.batches[1]
	if batch.Len() != 5 {
		t.Fatal("transparent or zero-area fills dropped")
	}
	for i, side := range []int{0, 2, 3, 1} {
		op, _ := batch.Op(i + 1)
		r, _ := op.Rect()
		if op.Color() != c.Paint.Borders[side].Color || i >= 2 && r.H != 0 {
			t.Fatal("side data changed", i, r, op.Color())
		}
	}
	original, _ := batch.Op(0)
	recolored, err := original.WithColor(red)
	if err != nil || original.Color() != c.Paint.Background || recolored.Color() != red {
		t.Fatal("transparent background not independently recolorable", err)
	}
	// Zero-area backgrounds still carry purpose and validate the target on use.
	if err := a.Page(template.PageInfo{}); err != nil {
		t.Fatal(err)
	}
	assertBatch(t, target.batches[2], []capturedFill{{print.Rect{}, color.NRGBA{}, print.RolePageBackground}})
}

func TestNeutralGeometryPrecision(t *testing.T) {
	var target captureTarget
	a := pgprint.Decorations(&target)
	c := content.FitContainer{Edges: layout.BoxEdges{Border: layout.Edges{Top: .1, Right: .2, Bottom: .4, Left: .3}}, Paint: content.Paint{Borders: borders(black)}}
	if err := a.Box(c, layout.Rect{W: .5, H: .5}); err != nil {
		t.Fatal("rounded edge sums must fit published extent", err)
	}
	for i := 3; i < 5; i++ {
		op, _ := target.batches[0].Op(i)
		r, _ := op.Rect()
		if r.H != 0 {
			t.Fatal("empty middle sides", r)
		}
	}
	// Promote before adding positions: these finite float32 inputs have finite
	// BP endpoints even though their CSS-pixel sum would overflow float32.
	large := float32(math.MaxFloat32)
	if err := a.Box(content.FitContainer{Edges: layout.BoxEdges{Border: layout.Edges{Right: 2}}, Paint: content.Paint{Borders: borders(black)}},
		layout.Rect{X: large, Y: -large, W: large, H: 10}); err != nil {
		t.Fatal(err)
	}
	op, _ := target.batches[1].Op(1)
	r, _ := op.Rect()
	if !isFinite(r.X) || r.X != .75*(float64(large)+float64(large)-2) {
		t.Fatal("position added at source precision", r)
	}
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func TestNeutralValidationBeforeSubmission(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*content.FitContainer, *layout.Rect)
		want   error
	}{
		{"nan-x", func(_ *content.FitContainer, r *layout.Rect) { r.X = float32(math.NaN()) }, print.ErrInvalidInput},
		{"infinite-y", func(_ *content.FitContainer, r *layout.Rect) { r.Y = float32(math.Inf(1)) }, print.ErrInvalidInput},
		{"negative-width", func(_ *content.FitContainer, r *layout.Rect) { r.W = -1 }, print.ErrInvalidInput},
		{"infinite-height", func(_ *content.FitContainer, r *layout.Rect) { r.H = float32(math.Inf(1)) }, print.ErrInvalidInput},
		{"nan-border", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Left = float32(math.NaN()) }, print.ErrInvalidInput},
		{"negative-border", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Bottom = -1 }, print.ErrInvalidInput},
		{"wide-borders", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Left = 19 }, print.ErrInvalidInput},
		{"tall-borders", func(c *content.FitContainer, _ *layout.Rect) { c.Edges.Border.Bottom = 19 }, print.ErrInvalidInput},
		{"mixed-colors", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[3].Color = blue }, print.ErrUnsupported},
		{"mixed-alpha", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[3].Color.A = 127 }, print.ErrUnsupported},
		{"mixed-transparency", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Color.A = 0 }, print.ErrUnsupported},
		{"dashed", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[3].Style = "dashed" }, print.ErrUnsupported},
		{"missing-style", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "" }, print.ErrUnsupported},
		{"none-with-width", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "none" }, print.ErrInvalidInput},
		{"hidden-with-width", func(c *content.FitContainer, _ *layout.Rect) { c.Paint.Borders[2].Style = "hidden" }, print.ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var target captureTarget
			c := content.FitContainer{Edges: layout.BoxEdges{Border: layout.Edges{Top: 2, Right: 2, Bottom: 2, Left: 2}}, Paint: content.Paint{Background: red, Borders: borders(black)}}
			r := layout.Rect{W: 20, H: 20}
			tc.change(&c, &r)
			err := pgprint.Decorations(&target).Box(c, r)
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), "decoration box") || target.calls != 0 {
				t.Fatal("invalid decoration submitted a prefix or lost its cause", err)
			}
		})
	}
}

type decorationTargetFunc func(print.Batch) error

func (f decorationTargetFunc) Submit(b print.Batch) error { return f(b) }

func TestNeutralTargetFailuresAndContexts(t *testing.T) {
	for _, target := range []print.Target{nil, (*captureTarget)(nil), decorationTargetFunc(nil)} {
		a := pgprint.Decorations(target)
		marker := content.PlacedMarker{Marker: content.MarkerInfo{Type: layout.ListMarkerSquare, Ink: layout.Rect{W: 1, H: 1}}}
		for _, err := range []error{
			a.Page(template.PageInfo{}), a.Frame(template.FrameInfo{}),
			a.Box(content.FitContainer{}, layout.Rect{}), a.Marker(marker, layout.Rect{}),
		} {
			if !errors.Is(err, print.ErrInvalidInput) {
				t.Fatal("nil target accepted", err)
			}
		}
	}
	var target captureTarget
	a := pgprint.Decorations(&target)
	if err := a.Page(template.PageInfo{Width: -1}); !errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), "page") || target.calls != 0 {
		t.Fatal("invalid page submitted", err)
	}
	f := template.FrameInfo{ID: 7, BorderBox: layout.Rect{W: 20, H: 20}, Border: layout.Edges{Right: 2}, Paint: template.Paint{Background: red}}
	f.Paint.Borders.Right = template.BorderPaint{Style: "dotted", Color: black}
	if err := a.Frame(f); !errors.Is(err, print.ErrUnsupported) || !strings.Contains(err.Error(), "frame 7") || target.calls != 0 {
		t.Fatal("invalid frame submitted", err)
	}
	if err := a.Page(template.PageInfo{Width: 1, Height: 1}); err != nil {
		t.Fatal(err)
	}
	before := target.batches[0]
	// Concrete box identity is diagnostics only and must survive target failure.
	doc, err := content.Load(strings.NewReader(`<body><p>Test</p></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	box := doc.Residual().Root
	info, _ := box.Info()
	cause := errors.New("consumer rejects paint")
	target.fail = errors.Join(print.ErrUnsupported, cause)
	err = a.Box(content.FitContainer{Box: box}, layout.Rect{W: 10, H: 10})
	if !errors.Is(err, cause) || !errors.Is(err, print.ErrUnsupported) || !strings.Contains(err.Error(), fmt.Sprintf("box %d:%d", info.Tree, info.ID)) || target.calls != 2 || len(target.batches) != 1 {
		t.Fatal("target failure lost, retried or published output", err)
	}
	if !reflect.DeepEqual(before, target.batches[0]) {
		t.Fatal("later failure changed previous batch")
	}
}

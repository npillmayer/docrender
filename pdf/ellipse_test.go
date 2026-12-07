package pdf

import (
	"bytes"
	"errors"
	"image/color"
	"testing"

	"github.com/npillmayer/docrender/print"
)

func TestEllipseBatchPreflightAndEmission(t *testing.T) {
	var d Document
	p := page(t, &d, 200, 300)
	ink := color.NRGBA{R: 255, A: 255}
	a, err := print.NewFillEllipse(print.Rect{X: 10, Y: 20, W: 7, H: 7}, ink, print.RoleMarker)
	if err != nil {
		t.Fatal(err)
	}
	b, err := print.NewStrokeEllipse(print.Rect{X: 30, Y: 20, W: 5.8, H: 5.8}, 1.2, ink, print.RoleMarker)
	if err != nil {
		t.Fatal(err)
	}
	bad, _ := b.WithColor(color.NRGBA{A: 127})
	if err := p.Submit(batchOf(t, a, bad)); !errors.Is(err, print.ErrUnsupported) || len(p.stream.Bytes()) != 0 || len(d.fonts) != 0 {
		t.Fatal("partial ellipse batch", err)
	}
	if err := p.Submit(batchOf(t, a, b)); err != nil {
		t.Fatal(err)
	}
	data := p.stream.Bytes()
	if bytes.Count(data, []byte(" c\n")) != 8 || !bytes.Contains(data, []byte("S\n")) || !bytes.Contains(data, []byte("f\n")) || len(d.fonts) != 0 {
		t.Fatalf("ellipse emission/font dependency: %s", data)
	}
}

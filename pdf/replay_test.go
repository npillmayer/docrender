package pdf

import (
	"bytes"
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/khipu/dimen"
)

func TestReplayRejectsLateOperationWithoutPageOrResourceEffects(t *testing.T) {
	face, _ := fixture(t)
	regular := neutralFixture(t, "GentiumPlus-R.ttf", 12)
	second := neutralFixture(t, "NotoSansHebrew-Regular.ttf", 16)
	cff := neutralFixture(t, "Go-Regular.otf", 12)
	prefix := []print.Op{
		fillOp(t, print.Rect{W: 20, H: 30}, black, print.RolePageBackground),
		runOp(t, regular, []print.Glyph{{ID: 2, X: 30, Y: 40}}, black),
		runOp(t, second, []print.Glyph{{ID: 1}}, black),
	}
	for _, tc := range []struct {
		name string
		late print.Op
	}{
		{"unsupported-font", runOp(t, cff, []print.Glyph{{ID: 1}}, black)},
		{"unsupported-paint", fillOp(t, print.Rect{}, color.NRGBA{A: 128}, print.RoleBorder)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured, err := print.CapturePage(t.Context(), 100, 100, func(target print.Target) error {
				// Distinct successful capture batches must become one replay
				// validation unit; the late rejection must not draw this prefix.
				for _, op := range append(append([]print.Op(nil), prefix...), tc.late) {
					if err := target.Submit(batchOf(t, op)); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			var document Document
			existingPage := page(t, &document, 100, 100)
			existingFont := bind(t, &document, face, 12*dimen.BP)
			if err := existingPage.PaintGlyphs([]Glyph{{Font: existingFont, ID: 1, Color: black}}); err != nil {
				t.Fatal(err)
			}
			destination := page(t, &document, 100, 100)
			before := encoded(t, &document)
			err = print.ReplayPage(t.Context(), captured, destination)
			if !errors.Is(err, print.ErrUnsupported) || !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "operation 3") {
				t.Fatal("replay lost target causes or page-operation index", err)
			}
			if len(document.pages) != 2 || len(document.fonts) != 1 || document.fonts[0] != existingFont.program ||
				len(destination.fonts) != 0 || len(destination.stream.Bytes()) != 0 || !bytes.Equal(before, encoded(t, &document)) {
				t.Fatal("failed replay changed drawing, font usage/bindings or existing page objects")
			}
			count := 0
			if err := captured.Walk(func(print.Op) error { count++; return nil }); err != nil || count != 4 {
				t.Fatal("failed replay consumed the source page", err)
			}
			if err := destination.Submit(batchOf(t, prefix...)); err != nil || len(document.fonts) != 2 || document.fonts[1].name != "F2" {
				t.Fatal("rejection left stale resources or burned font names", err)
			}
		})
	}
}

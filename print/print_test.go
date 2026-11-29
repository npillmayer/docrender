package print_test

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"io"
	"math"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/typography/fontresource"
)

func resource(t *testing.T, data []byte) *fontresource.Resource {
	t.Helper()
	r, err := fontresource.Read(bytes.NewReader(data), fontresource.Origin{Location: "absent-original.font"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func font(t *testing.T) print.FontRef {
	t.Helper()
	// Intentionally not a font binary: neutral construction must not parse it.
	f, err := print.NewFontRef(resource(t, []byte("retained bytes")), 12, .012)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func readResource(t *testing.T, r fontresource.Resource) []byte {
	t.Helper()
	reader := r.Open()
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fill(t *testing.T, role print.PaintRole) print.Op {
	t.Helper()
	op, err := print.NewFillRect(print.Rect{X: -10, Y: 20, W: 40, H: 30}, color.NRGBA{B: 64, A: 255}, role)
	if err != nil {
		t.Fatal(err)
	}
	return op
}

func TestFontRefSnapshotsResourceWrapper(t *testing.T) {
	data := []byte("retained bytes")
	r := resource(t, data)
	wantID, wantSHA, wantOrigin := r.ID(), r.SHA256(), r.Origin()
	f, err := print.NewFontRef(r, 12, .012)
	if err != nil {
		t.Fatal(err)
	}
	// Both caller-owned bytes and the resource wrapper can be reused afterward.
	clear(data)
	*r = *resource(t, []byte("replacement"))
	copyOfRef := f
	f = print.FontRef{}
	got := copyOfRef.Resource()
	if !copyOfRef.Valid() || copyOfRef.EmSizeBP() != 12 || copyOfRef.UnitsToBP() != .012 ||
		got.ID() != wantID || got.SHA256() != wantSHA || got.Origin() != wantOrigin ||
		string(readResource(t, got)) != "retained bytes" {
		t.Fatal("font reference followed mutable producer state")
	}
	// Accessors and readers cannot retarget the retained resource either.
	readback := readResource(t, got)
	clear(readback)
	got = fontresource.Resource{}
	if string(readResource(t, copyOfRef.Resource())) != "retained bytes" {
		t.Fatal("resource accessor exposed mutable storage")
	}
}

func TestFontRefValidationAndNeutrality(t *testing.T) {
	r := resource(t, []byte("unparsed snapshot"))
	empty := resource(t, nil)
	for name, input := range map[string]*fontresource.Resource{"nil": nil, "zero": {}, "empty": empty} {
		t.Run(name, func(t *testing.T) {
			f, err := print.NewFontRef(input, 12, .012)
			if !errors.Is(err, print.ErrInvalidInput) || f.Valid() {
				t.Fatalf("accepted empty resource: %v", err)
			}
		})
	}
	for _, v := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, pair := range [][2]float64{{v, .012}, {12, v}} {
			f, err := print.NewFontRef(r, pair[0], pair[1])
			if !errors.Is(err, print.ErrInvalidInput) || f.Valid() {
				t.Fatalf("accepted size/scale %v: %v", pair, err)
			}
		}
	}
	// No binary parsing, PDF size limit or UPEM agreement check belongs here.
	for _, v := range []float64{math.SmallestNonzeroFloat64, 12, math.MaxFloat64} {
		f, err := print.NewFontRef(r, v, v)
		if err != nil || !f.Valid() || f.EmSizeBP() != v || f.UnitsToBP() != v {
			t.Fatalf("backend limit leaked into font reference: %v", err)
		}
	}
}

func TestFillValidationAndValues(t *testing.T) {
	bad := []print.Rect{{W: -1}, {H: -1}, {X: math.MaxFloat64, W: math.MaxFloat64}, {Y: math.MaxFloat64, H: math.MaxFloat64}}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		bad = append(bad, print.Rect{X: v}, print.Rect{Y: v}, print.Rect{W: v}, print.Rect{H: v})
	}
	for _, rect := range bad {
		// Transparency must not bypass geometry validation.
		op, err := print.NewFillRect(rect, color.NRGBA{}, print.RoleUnknown)
		if !errors.Is(err, print.ErrInvalidInput) || op.Kind() != print.OpInvalid {
			t.Fatalf("accepted bad rectangle %+v: %v", rect, err)
		}
	}
	if op, err := print.NewFillRect(print.Rect{}, color.NRGBA{}, print.PaintRole(255)); !errors.Is(err, print.ErrInvalidInput) || op.Kind() != print.OpInvalid {
		t.Fatalf("accepted unknown role: %v", err)
	}
	for _, rect := range []print.Rect{{}, {X: -100, Y: -20, W: 10, H: 5}, {W: math.MaxFloat64}} {
		for role := print.RoleUnknown; role <= print.RoleText; role++ {
			for _, alpha := range []uint8{0, 127, 255} {
				ink := color.NRGBA{R: 200, A: alpha}
				op, err := print.NewFillRect(rect, ink, role)
				got, ok := op.Rect()
				if err != nil || !ok || got != rect || op.Color() != ink || op.Role() != role {
					t.Fatalf("neutral fill changed or rejected: %+v, %v", got, err)
				}
				got.X++
				again, _ := op.Rect()
				if again != rect {
					t.Fatal("rectangle accessor exposed mutable geometry")
				}
				if _, ok := op.GlyphRun(); ok {
					t.Fatal("fill exposed glyph payload")
				}
			}
		}
	}
}

func TestGlyphOwnershipOrderAndRecoloring(t *testing.T) {
	f := font(t)
	input := []print.Glyph{{ID: 0, X: 20, Y: 30}, {ID: math.MaxUint32, X: 5, Y: -2}, {ID: 0, X: 20, Y: 30}}
	want := append([]print.Glyph(nil), input...)
	black, red := color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255}
	op, err := print.NewGlyphRun(f, input, black)
	if err != nil {
		t.Fatal(err)
	}
	clear(input)
	run, ok := op.GlyphRun()
	if !ok || run.GlyphCount() != len(want) || op.Role() != print.RoleText {
		t.Fatal("missing glyph payload or role")
	}
	if _, ok := op.Rect(); ok {
		t.Fatal("glyph operation exposed a rectangle")
	}
	recolored, err := op.WithColor(red)
	if err != nil {
		t.Fatal(err)
	}
	coloredRun, _ := recolored.GlyphRun()
	if op.Color() != black || recolored.Color() != red || recolored.Role() != op.Role() ||
		coloredRun.Font().EmSizeBP() != f.EmSizeBP() || coloredRun.Font().UnitsToBP() != f.UnitsToBP() {
		t.Fatal("recoloring changed the source or font binding")
	}
	for i, expected := range want {
		for _, view := range []print.GlyphRun{run, coloredRun} {
			got, ok := view.Glyph(i)
			if !ok || got != expected {
				t.Fatalf("glyph %d changed/reordered: %+v, want %+v", i, got, expected)
			}
			got.X = 999
			again, _ := view.Glyph(i)
			if again != expected {
				t.Fatal("glyph accessor exposed mutable storage")
			}
		}
	}
	// The typed view remains usable independently of its operation wrapper.
	op = print.Op{}
	if g, ok := run.Glyph(1); !ok || g != want[1] {
		t.Fatal("glyph view depended on operation wrapper")
	}
}

func TestGlyphValidationAndNoInkOperations(t *testing.T) {
	f := font(t)
	if op, err := print.NewGlyphRun(print.FontRef{}, nil, color.NRGBA{}); !errors.Is(err, print.ErrInvalidInput) || op.Kind() != print.OpInvalid {
		t.Fatal("empty run accepted an invalid font", err)
	}
	first := print.Glyph{ID: 3, X: 20, Y: 40}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, bad := range []print.Glyph{{X: v}, {Y: v}} {
			input := []print.Glyph{first, bad}
			op, err := print.NewGlyphRun(f, input, color.NRGBA{})
			if !errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), "glyph 1") ||
				op.Kind() != print.OpInvalid || input[0] != first {
				t.Fatal("invalid later glyph changed/published input or lost context", err)
			}
		}
	}
	for _, glyphs := range [][]print.Glyph{nil, {first}} {
		for _, alpha := range []uint8{0, 127, 255} {
			op, err := print.NewGlyphRun(f, glyphs, color.NRGBA{A: alpha})
			run, ok := op.GlyphRun()
			if err != nil || !ok || !run.Font().Valid() || run.GlyphCount() != len(glyphs) {
				t.Fatal("neutral run was discarded or rejected", err)
			}
		}
	}
}

func TestBatchFilteringAndOwnership(t *testing.T) {
	background, border := fill(t, print.RoleBoxBackground), fill(t, print.RoleBorder)
	glyphs, err := print.NewGlyphRun(font(t), []print.Glyph{{ID: 7, X: 10, Y: 20}}, color.NRGBA{A: 255})
	if err != nil {
		t.Fatal(err)
	}
	ops := []print.Op{background, border, glyphs}
	source, err := print.NewBatch(ops...)
	if err != nil {
		t.Fatal(err)
	}
	clear(ops)
	var kept []print.Op
	for i := 0; i < source.Len(); i++ {
		op, _ := source.Op(i)
		if op.Kind() != print.OpFillRect || op.Role() != print.RoleBoxBackground {
			kept = append(kept, op)
		}
	}
	filtered, err := print.NewBatch(kept...)
	if err != nil {
		t.Fatal(err)
	}
	clear(kept)
	first, _ := filtered.Op(0)
	second, _ := filtered.Op(1)
	if source.Len() != 3 || filtered.Len() != 2 || first.Role() != print.RoleBorder || second.Kind() != print.OpGlyphRun {
		t.Fatal("filtering changed source, order or aliased the operation list")
	}
	red, err := first.WithColor(color.NRGBA{R: 255, A: 255})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := red.Rect()
	b, _ := border.Rect()
	if a != b || red.Role() != border.Role() || red.Color() == border.Color() {
		t.Fatal("fill recoloring changed geometry or role")
	}
	first = print.Op{}
	again, _ := filtered.Op(0)
	if again.Color() != border.Color() {
		t.Fatal("returned operation retargeted batch")
	}
	// Failure must not publish the valid prefix or damage an earlier batch.
	failed, err := print.NewBatch(border, print.Op{}, glyphs)
	if !errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), "operation 1") ||
		failed.Len() != 0 || source.Len() != 3 {
		t.Fatal("invalid batch published a prefix or lost context", err)
	}
	copyOfBatch := filtered
	filtered = print.Batch{}
	if copyOfBatch.Len() != 2 {
		t.Fatal("batch copy depended on source wrapper")
	}
}

func TestZeroValuesAndIndexBounds(t *testing.T) {
	var f print.FontRef
	if f.Valid() || f.EmSizeBP() != 0 || f.UnitsToBP() != 0 || len(readResource(t, f.Resource())) != 0 {
		t.Fatal("invalid font cannot be inspected")
	}
	var op print.Op
	if op.Kind() != print.OpInvalid || op.Role() != print.RoleUnknown || op.Color() != (color.NRGBA{}) {
		t.Fatal("unexpected zero operation")
	}
	if _, ok := op.Rect(); ok {
		t.Fatal("invalid op returned a rectangle")
	}
	run, ok := op.GlyphRun()
	if ok || run.Font().Valid() || run.GlyphCount() != 0 {
		t.Fatal("invalid op returned a run")
	}
	if changed, err := op.WithColor(color.NRGBA{A: 255}); !errors.Is(err, print.ErrInvalidInput) || changed.Kind() != print.OpInvalid {
		t.Fatal("recolored invalid operation", err)
	}
	empty, err := print.NewBatch()
	if err != nil || empty.Len() != 0 {
		t.Fatal("empty batch invalid", err)
	}
	full, err := print.NewBatch(fill(t, print.RoleUnknown))
	if err != nil {
		t.Fatal(err)
	}
	glyphOp, err := print.NewGlyphRun(font(t), []print.Glyph{{ID: 1}}, color.NRGBA{})
	if err != nil {
		t.Fatal(err)
	}
	fullRun, _ := glyphOp.GlyphRun()
	for _, i := range []int{-1, 0, 1, math.MaxInt} {
		for _, b := range []print.Batch{{}, empty, full} {
			got, ok := b.Op(i)
			if ok != (i >= 0 && i < b.Len()) || !ok && got.Kind() != print.OpInvalid {
				t.Fatalf("batch index %d", i)
			}
		}
		for _, r := range []print.GlyphRun{run, fullRun} {
			got, ok := r.Glyph(i)
			if ok != (i >= 0 && i < r.GlyphCount()) || !ok && got != (print.Glyph{}) {
				t.Fatalf("glyph index %d", i)
			}
		}
	}
}

func TestConcurrentImmutableInspection(t *testing.T) {
	f := font(t)
	op, err := print.NewGlyphRun(f, []print.Glyph{{ID: 7, X: 3, Y: 5}}, color.NRGBA{A: 255})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := print.NewBatch(op)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				item, _ := batch.Op(0)
				recolored, err := item.WithColor(color.NRGBA{R: 255, A: 255})
				run, _ := recolored.GlyphRun()
				g, _ := run.Glyph(0)
				if err != nil || g != (print.Glyph{ID: 7, X: 3, Y: 5}) || item.Color().R != 0 ||
					string(readResource(t, run.Font().Resource())) != "retained bytes" {
					t.Error("concurrent inspection changed immutable data", err)
				}
			}
		})
	}
	wg.Wait()
}

func TestDependencyBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "go", "list", "-deps", "github.com/npillmayer/docrender/print").CombinedOutput()
	if err != nil {
		t.Fatalf("dependency inspection: %v: %s", err, data)
	}
	for _, path := range strings.Fields(string(data)) {
		if strings.Contains(strings.Split(path, "/")[0], ".") &&
			path != "github.com/npillmayer/docrender/print" && path != "github.com/npillmayer/typography/fontresource" {
			t.Errorf("unexpected nonstandard dependency: %s", path)
		}
	}
}

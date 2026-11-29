package typography_test

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"io"
	"math"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/npillmayer/cords/styled"
	typrint "github.com/npillmayer/docrender/adapter/typography"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/khipu/helpers"
	fontmeta "github.com/npillmayer/typography/font"
	"github.com/npillmayer/typography/fontresource"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/layout"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/uax/bidi"
	"golang.org/x/text/language"
)

var black = color.NRGBA{A: 255}

type recordingTarget struct {
	calls   int
	batches []print.Batch
	fail    error
}

func (t *recordingTarget) Submit(b print.Batch) error {
	t.calls++
	if t.fail != nil {
		return t.fail
	}
	t.batches = append(t.batches, b)
	return nil
}

// These services are deliberately not a font parser. Their retained bytes are
// usable by the neutral API but not by a real font backend. Once a result exists,
// all metrics, scale conversion and rebinding are forbidden.
type retainedFace struct {
	resource  *fontresource.Resource
	info      fontmeta.Info
	sealed    bool
	infoCalls int
}

func newFace(t *testing.T, name string) *retainedFace {
	t.Helper()
	r, err := fontresource.Read(strings.NewReader("unparsed "+name), fontresource.Origin{Location: name})
	if err != nil {
		t.Fatal(err)
	}
	return &retainedFace{resource: r, info: fontmeta.Info{
		ResourceID: r.ID(), SHA256: r.SHA256(), Origin: r.Origin(), Path: r.Origin().Location,
	}}
}

func (f *retainedFace) Metrics() (contracts.FontMetrics, error) {
	if f.sealed {
		panic("metrics after result construction")
	}
	return helpers.NewSyntheticFont().Metrics()
}

func (f *retainedFace) Scale(size dimen.DU) (contracts.FontScale, error) {
	if f.sealed {
		panic("font rebound after result construction")
	}
	s, err := helpers.NewSyntheticFont().Scale(size)
	return guardedScale{s, f}, err
}

type guardedScale struct {
	contracts.FontScale
	face *retainedFace
}

func (s guardedScale) ToDU(n int32) float64 {
	if s.face.sealed {
		panic("scale queried after result construction")
	}
	return s.FontScale.ToDU(n)
}

func (f *retainedFace) Resource() *fontresource.Resource { return f.resource }
func (f *retainedFace) Info() fontmeta.Info {
	f.infoCalls++
	return f.info
}

type syntheticStream struct {
	*helpers.SyntheticStreamingShaper
}

func (syntheticStream) CheckFace(contracts.FontFace) error { return nil }
func (s syntheticStream) Shape(ctx context.Context, p contracts.ShapeParams, r contracts.RuneReader, o contracts.ShapeBufferOptions) error {
	p.Font, _ = contracts.NewFontInstance(helpers.NewSyntheticFont(), p.Font.EmSize())
	return s.SyntheticStreamingShaper.Shape(ctx, p, r, o)
}

func realConfig(face contracts.FontFace, size dimen.DU) khipu.Config {
	return khipu.Config{Streaming: &khipu.StreamingConfig{
		Resolver:  helpers.DefaultStyleResolver{},
		Defaults:  contracts.ResolvedRunStyle{Font: face, EmSize: size, Script: language.MustParseScript("Latn"), Language: language.English},
		NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(16) },
	}}
}

func syntheticConfig(face contracts.FontFace) khipu.Config {
	cfg := realConfig(face, 12*dimen.BP)
	cfg.Streaming.NewShaper = func() (contracts.StreamingShaper, error) {
		s, err := helpers.NewSyntheticStreamingShaper(16)
		return syntheticStream{s}, err
	}
	return cfg
}

func fragment(t *testing.T, input paragraph.Input, cfg khipu.Config, width dimen.DU, boxes []paragraph.AtomicBox) *layout.Fragment {
	t.Helper()
	options := khipu.PrepareOptions{}
	if cfg.Hyphenator != nil {
		options.Hyphenation = khipu.ExplicitHyphenation
	}
	p, err := paragraph.Prepare(input, options, cfg)
	if err != nil {
		t.Fatal(err)
	}
	laidOut, err := p.Layout(paragraph.LayoutRequest{
		Params: paragraph.Params{
			Constraints: paragraph.Constraints{Width: width}, Breaker: paragraph.FirstFit,
			Assembly:   paragraph.Options{Policy: paragraph.CSSLineHeight},
			LineLayout: &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.NormalHeight}},
		},
		Horizontal: &paragraph.HorizontalLayout{}, Atomics: boxes,
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := paragraph.Fragment(laidOut.VList)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func result(t *testing.T, f *layout.Fragment, paint render.TextPaint) *render.FragmentResult {
	t.Helper()
	r, err := render.BuildFragmentResult(f, paint, renderot.New())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func simpleResult(t *testing.T, face contracts.FontFace, text string, paint render.TextPaint) *render.FragmentResult {
	t.Helper()
	return result(t, fragment(t, paragraph.Input{Text: styled.TextFromString(text)}, syntheticConfig(face), 120*dimen.BP, nil), paint)
}

// compare checks the public conversion contract against the authoritative result,
// including original glyph indexes, exact captured scale and all alpha values.
func compare(t *testing.T, batch print.Batch, r *render.FragmentResult, span render.IndexRange, x, y float64) {
	t.Helper()
	i := span.Start
	for n := 0; n < batch.Len(); n++ {
		op, _ := batch.Op(n)
		run, ok := op.GlyphRun()
		if !ok || run.GlyphCount() == 0 || op.Role() != print.RoleText {
			t.Fatal("non-glyph or empty output operation")
		}
		for j := 0; j < run.GlyphCount(); j++ {
			g, _ := run.Glyph(j)
			original, ok := r.Glyph(i)
			if !ok || i >= span.End || g.ID != original.GlyphID || g.X != x+original.X || g.Y != y+original.Y || op.Color() != original.Color {
				t.Fatalf("glyph %d changed: %+v, original %+v", i, g, original)
			}
			retained, _ := r.Font(original.Font)
			identity, err := fontmeta.Identify(retained.Instance.Face())
			resource := run.Font().Resource()
			if err != nil || resource.ID() != identity.ResourceID || run.Font().EmSizeBP() != retained.Instance.EmSize().Points() || run.Font().UnitsToBP() != retained.UnitsToBP {
				t.Fatal("font resource, size or conversion changed", err)
			}
			i++
		}
	}
	if i != span.End {
		t.Fatalf("selected glyphs missing: ended at %d, want %d", i, span.End)
	}
}

func TestContiguousPaintRunsAndSelectedRanges(t *testing.T) {
	face := newFace(t, "first.font")
	red, partial := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 127}
	r := simpleResult(t, face, "abcdef", render.TextPaint{Default: black, Spans: []render.SolidPaintSpan{
		{Start: 1, End: 2, Color: red}, {Start: 3, End: 4, Color: partial}, {Start: 4, End: 5},
	}})
	face.sealed = true
	if r.FontCount() != 1 || r.GlyphCount() != 6 {
		t.Fatal("fixture needs one font and six glyphs")
	}
	target := &recordingTarget{}
	callback := typrint.FragmentGlyphs(target)
	for _, span := range []render.IndexRange{{End: 6}, {Start: 1, End: 5}, {Start: 2, End: 3}} {
		before := face.infoCalls
		if err := callback(r, span, -13.125, 21.375); err != nil {
			t.Fatal(err)
		}
		if face.infoCalls != before+1 {
			t.Fatal("one selected font was captured repeatedly within a batch")
		}
		batch := target.batches[len(target.batches)-1]
		if batch.Len() != span.End-span.Start {
			t.Fatal("nonadjacent equal colors were regrouped")
		}
		compare(t, batch, r, span, -13.125, 21.375)
	}
	if target.calls != 3 {
		t.Fatal("callback submitted more than once per range")
	}
	// A uniform piece remains one operation rather than one operation per glyph.
	plainFace := newFace(t, "plain.font")
	plain := simpleResult(t, plainFace, "aaa", render.TextPaint{Default: black})
	if err := callback(plain, render.IndexRange{End: 3}, 0, 0); err != nil || target.batches[3].Len() != 1 {
		t.Fatal("uniform contiguous glyphs not batched", err)
	}
}

type runStyle struct{ contracts.ResolvedRunStyle }

func (s *runStyle) Equals(other styled.Style) bool { return s == other }
func (*runStyle) String() string                   { return "retained run" }

type resolver struct{}

func (resolver) ResolveStyle(s styled.Style, defaults contracts.ResolvedRunStyle) (contracts.ResolvedRunStyle, error) {
	if s == nil {
		return defaults, nil
	}
	return s.(*runStyle).ResolvedRunStyle, nil
}

func twoFontResult(t *testing.T, first, second contracts.FontFace) *render.FragmentResult {
	t.Helper()
	var text styled.TextBuilder
	if err := text.AppendString("aa", nil); err != nil {
		t.Fatal(err)
	}
	if err := text.AppendString("bb", &runStyle{contracts.ResolvedRunStyle{Font: second, EmSize: 18 * dimen.BP}}); err != nil {
		t.Fatal(err)
	}
	cfg := syntheticConfig(first)
	cfg.Streaming.Resolver = resolver{}
	return result(t, fragment(t, paragraph.Input{Text: text.Text()}, cfg, 120*dimen.BP, nil), render.TextPaint{Default: black})
}

type opaqueFace struct{ contracts.FontFace }
type nonComparableFace struct {
	fontmeta.ResourceFace
	data []byte
}

func TestFontBoundariesAndFailuresBeforeSubmission(t *testing.T) {
	first, second := newFace(t, "first.font"), newFace(t, "second.font")
	r := twoFontResult(t, nonComparableFace{first, []byte{1}}, second)
	first.sealed, second.sealed = true, true
	target := &recordingTarget{}
	callback := typrint.FragmentGlyphs(target)
	if err := callback(r, render.IndexRange{End: 4}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if target.batches[0].Len() != 2 {
		t.Fatal("font boundary lost")
	}
	compare(t, target.batches[0], r, render.IndexRange{End: 4}, 0, 0)
	original := second.info
	second.info.SHA256 = "incorrect association"
	err := callback(r, render.IndexRange{End: 4}, 0, 0)
	if !errors.Is(err, print.ErrInvalidInput) || !strings.Contains(err.Error(), "glyph 2 font") || target.calls != 1 {
		t.Fatal("late identity failure submitted a partial batch", err)
	}
	// Unselected broken fonts must not be inspected.
	if err := callback(r, render.IndexRange{End: 2}, 0, 0); err != nil {
		t.Fatal(err)
	}
	second.info = original
	if err := callback(r, render.IndexRange{Start: 2, End: 4}, 0, 0); err != nil {
		t.Fatal("retry retained a failed capture", err)
	}
	goodFace := newFace(t, "good.font")
	missing := twoFontResult(t, goodFace, opaqueFace{newFace(t, "opaque.font")})
	before := target.calls
	if err := callback(missing, render.IndexRange{End: 4}, 0, 0); !errors.Is(err, print.ErrInvalidInput) || target.calls != before {
		t.Fatal("missing ResourceFace submitted a prefix", err)
	}
	if err := callback(missing, render.IndexRange{End: 2}, 0, 0); err != nil {
		t.Fatal("unselected face was inspected", err)
	}
}

type targetFunc func(print.Batch) error

func (f targetFunc) Submit(b print.Batch) error { return f(b) }

func TestInvalidInputsEmptyRangesAndTargetErrors(t *testing.T) {
	face := newFace(t, "input.font")
	r := simpleResult(t, face, "ab", render.TextPaint{Default: black})
	target := &recordingTarget{}
	callback := typrint.FragmentGlyphs(target)
	for _, tc := range []struct {
		r    *render.FragmentResult
		s    render.IndexRange
		x, y float64
	}{
		{nil, render.IndexRange{}, 0, 0},
		{r, render.IndexRange{Start: -1}, 0, 0},
		{r, render.IndexRange{Start: 2, End: 1}, 0, 0},
		{r, render.IndexRange{End: 3}, 0, 0},
		{r, render.IndexRange{Start: 3, End: 3}, 0, 0},
		{r, render.IndexRange{}, math.NaN(), 0},
		{r, render.IndexRange{}, 0, math.Inf(1)},
		{r, render.IndexRange{}, math.Inf(-1), 0},
	} {
		if err := callback(tc.r, tc.s, tc.x, tc.y); !errors.Is(err, print.ErrInvalidInput) || target.calls != 0 {
			t.Fatal("invalid request reached target", err)
		}
	}
	for _, nilTarget := range []print.Target{nil, (*recordingTarget)(nil), targetFunc(nil)} {
		if err := typrint.FragmentGlyphs(nilTarget)(r, render.IndexRange{}, 0, 0); !errors.Is(err, print.ErrInvalidInput) {
			t.Fatal("nil target accepted", err)
		}
	}
	face.info.SHA256 = "unusable"
	before := face.infoCalls
	if err := callback(r, render.IndexRange{Start: 1, End: 1}, 4, 8); err != nil {
		t.Fatal(err)
	}
	if err := callback(new(render.FragmentResult), render.IndexRange{}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if target.calls != 2 || target.batches[0].Len() != 0 || face.infoCalls != before {
		t.Fatal("empty range queried fonts or failed to submit one empty batch")
	}
	cause := errors.Join(print.ErrUnsupported, errors.New("consumer policy"))
	target.fail = cause
	if err := callback(r, render.IndexRange{}, 0, 0); !errors.Is(err, cause) || !errors.Is(err, print.ErrUnsupported) || target.calls != 3 || len(target.batches) != 2 {
		t.Fatal("target error lost, retried or changed earlier submissions", err)
	}
}

func TestFiniteTranslationHasNoPageBounds(t *testing.T) {
	r := simpleResult(t, newFace(t, "large-origin.font"), "ab", render.TextPaint{Default: black})
	target := &recordingTarget{}
	span := render.IndexRange{End: r.GlyphCount()}
	if err := typrint.FragmentGlyphs(target)(r, span, -math.MaxFloat64, math.MaxFloat64); err != nil {
		t.Fatal(err)
	}
	compare(t, target.batches[0], r, span, -math.MaxFloat64, math.MaxFloat64)
}

func TestAtomicRangesPreserveInterleavingAndBackwardPositions(t *testing.T) {
	face := newFace(t, "atomic.font")
	f := fragment(t, paragraph.Input{Text: styled.TextFromString("aa\uFFFCa"), Atomics: []contracts.AtomicAnchor{{ID: 7, ByteOffset: 2}}},
		syntheticConfig(face), 120*dimen.BP, []paragraph.AtomicBox{{ID: 7, BorderWidth: 2 * dimen.BP, BorderHeight: 4 * dimen.BP,
			Margin: paragraph.AtomicMargins{Left: -8 * dimen.BP, Right: -4 * dimen.BP}, Alignment: paragraph.AlignBottomMarginEdge}})
	r := result(t, f, render.TextPaint{Default: black})
	anchor, _ := r.Atomic(0)
	last, _ := r.Glyph(2)
	previous, _ := r.Glyph(1)
	if anchor.BeforeGlyph != 2 || last.X >= previous.X {
		t.Fatal("fixture needs a backward glyph after its atomic")
	}
	target := &recordingTarget{}
	callback := typrint.FragmentGlyphs(target)
	first, tail := render.IndexRange{End: anchor.BeforeGlyph}, render.IndexRange{Start: anchor.BeforeGlyph, End: r.GlyphCount()}
	if err := callback(r, first, 10, 20); err != nil {
		t.Fatal(err)
	}
	// The caller, not this adapter, supplies the child's drawing between ranges.
	mark, _ := print.NewFillRect(print.Rect{X: 40, Y: 50, W: 2, H: 4}, black, print.RoleBoxBackground)
	interior, _ := print.NewBatch(mark)
	if err := target.Submit(interior); err != nil {
		t.Fatal(err)
	}
	if err := callback(r, tail, 10, 20); err != nil {
		t.Fatal(err)
	}
	if len(target.batches) != 3 {
		t.Fatal("atomic boundary duplicated or merged submissions")
	}
	compare(t, target.batches[0], r, first, 10, 20)
	compare(t, target.batches[2], r, tail, 10, 20)
	middle, _ := target.batches[1].Op(0)
	if middle.Kind() != print.OpFillRect {
		t.Fatal("interior order changed")
	}
}

type markerHyphen struct{}

func (markerHyphen) Discretionaries(string, *khipu.Params) ([]khipu.HyphenationFragment, error) {
	return []khipu.HyphenationFragment{{PreBreak: "-"}}, nil
}

func TestRealLigatureRTLAndSoftHyphenSuffix(t *testing.T) {
	load := func(name string) *glyphot.Face {
		t.Helper()
		face, err := glyphot.LoadFile("../../../opentype/testdata/fonts/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return face
	}
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	cfg := realConfig(load("ShaperTestProgress.ttf"), 12*dimen.BP)
	cfg.Streaming.Defaults.Features = []contracts.ShapeFeature{{Tag: [4]byte{'t', 'e', 's', 't'}, Enabled: true}}
	ligature := result(t, fragment(t, paragraph.Input{Text: styled.TextFromString("fi fi")}, cfg, 120*dimen.BP, nil),
		render.TextPaint{Default: black, Spans: []render.SolidPaintSpan{{Start: 0, End: 1, Color: red}, {Start: 3, End: 4, Color: blue}}})
	if ligature.GlyphCount() != 2 {
		t.Fatal("fixture needs two ligatures")
	}
	for i := 0; i < 2; i++ {
		g, _ := ligature.Glyph(i)
		if g.GlyphID != 6 {
			t.Fatal("fixture did not shape ligature", g)
		}
	}
	cfg = realConfig(load("NotoSansHebrew-Regular.ttf"), 20*dimen.BP)
	cfg.Streaming.Defaults.Script, cfg.Streaming.Defaults.Language = language.MustParseScript("Hebr"), language.Hebrew
	rtl := result(t, fragment(t, paragraph.Input{Text: styled.TextFromString("אְב"), Direction: bidi.RightToLeft}, cfg, 150*dimen.BP, nil), render.TextPaint{Default: black})
	cfg = realConfig(load("GentiumPlus-R.ttf"), 10*dimen.BP)
	cfg.Hyphenator = markerHyphen{}
	whole := fragment(t, paragraph.Input{Text: styled.TextFromString("co\u00adoperate")}, cfg, 18*dimen.BP, nil)
	if len(whole.Lines()) < 2 {
		t.Fatal("fixture needs a selected soft-hyphen break")
	}
	prefix, suffix, err := paragraph.SplitFragment(whole, 1)
	if err != nil {
		t.Fatal(err)
	}
	paint := render.TextPaint{Default: black, Spans: []render.SolidPaintSpan{{Start: 2, End: 4, Color: red}}}
	pre, post := result(t, prefix, paint), result(t, suffix, paint)
	hyphens := 0
	for _, r := range []*render.FragmentResult{pre, post} {
		for i := 0; i < r.GlyphCount(); i++ {
			g, _ := r.Glyph(i)
			if g.Color == red {
				hyphens++
			}
		}
	}
	if hyphens != 1 {
		t.Fatal("fixture must retain exactly one painted replacement")
	}
	target := &recordingTarget{}
	callback := typrint.FragmentGlyphs(target)
	for _, r := range []*render.FragmentResult{ligature, rtl, pre, post} {
		span := render.IndexRange{End: r.GlyphCount()}
		if err := callback(r, span, 17.125, -22.375); err != nil {
			t.Fatal(err)
		}
		compare(t, target.batches[len(target.batches)-1], r, span, 17.125, -22.375)
	}
}

func lifetimeFixture(t *testing.T) (func(*render.FragmentResult, render.IndexRange, float64, float64) error, *recordingTarget, weak.Pointer[render.FragmentResult], weak.Pointer[retainedFace]) {
	t.Helper()
	face := newFace(t, "lifetime.font")
	r := simpleResult(t, face, "ab", render.TextPaint{Default: black})
	face.sealed = true
	out := &recordingTarget{}
	callback := typrint.FragmentGlyphs(out)
	if err := callback(r, render.IndexRange{End: r.GlyphCount()}, 1, 2); err != nil {
		t.Fatal(err)
	}
	// A producer may reuse its wrapper after submission without retargeting output.
	*face.resource = fontresource.Resource{}
	return callback, out, weak.Make(r), weak.Make(face)
}

func TestSubmissionReleasesUpstreamServices(t *testing.T) {
	callback, out, resultRef, faceRef := lifetimeFixture(t)
	for range 5 {
		runtime.GC()
	}
	if resultRef.Value() != nil || faceRef.Value() != nil {
		t.Fatal("callback or batch retained upstream result/font services")
	}
	op, _ := out.batches[0].Op(0)
	run, _ := op.GlyphRun()
	resource := run.Font().Resource()
	reader := resource.Open()
	data, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || !bytes.Equal(data, []byte("unparsed lifetime.font")) || run.GlyphCount() != 2 {
		t.Fatal("resource or glyphs lost with producer", err)
	}
	runtime.KeepAlive(callback)
}

func TestProductionDependencyBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "go", "list", "-deps", "github.com/npillmayer/docrender/adapter/typography").CombinedOutput()
	if err != nil {
		t.Fatalf("dependency inspection: %v: %s", err, data)
	}
	for _, dep := range strings.Fields(string(data)) {
		for _, excluded := range []string{"github.com/carlos7ags/folio", "github.com/npillmayer/docrender/pdf", "github.com/npillmayer/pagelayout", "github.com/npillmayer/typography/glyphing", "github.com/npillmayer/typography/render/adapter", "github.com/npillmayer/opentype"} {
			if dep == excluded || strings.HasPrefix(dep, excluded+"/") {
				t.Errorf("unexpected concrete or upstream dependency: %s", dep)
			}
		}
	}
}

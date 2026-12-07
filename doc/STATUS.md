# Rendering implementation status

**Reviewed against the sibling checkouts: 29 November 2026.** The two-page PDF
spike is implemented from HTML/CSS loading through selected page delivery and
PDF serialization. The runnable integration lives in `tytui/demo`, the playground
for examples and interactive experiments. It uses actual pagelayout output;
there is no manual page slicing or row placement in that integration.

[REMARKS.md](REMARKS.md) remains the design guidance. Documents with `proposal`
or `sketch` in their filenames now describe implemented contracts where marked;
their names do not imply that those steps are still pending.

For client code, start with the [documentation guide](README.md):
[normal PDF output](../README.md#normal-pdf-output) uses the direct PDF methods
and selected-page adapter, while [print extensions](../print/README.md) expose
retained drawing for inspection and rewriting. The demo uses capture/replay
internally and enables print-policy changes only when requested. Those
implementation choices do not make the extension API a prerequisite for PDF use.

## Completed boundaries

| Boundary | Implementation and evidence |
| --- | --- |
| Neutral immutable drawing API | [`docrender/print`](../print/README.md) supplies captured font resources/sizes, immutable rectangle and glyph operations, recoloring, batches and a `Target` interface. Ownership, construction validation and examples are tested. |
| Complete print-page capture | [`print.CapturePage`](../print/page.go) publishes an immutable page only after traversal and all submissions succeed. `Page.Walk` preserves ordered drawing and retained font resources. Tests cover ownership, cancellation, ignored failures, expired targets and capture from both neutral adapters over two selected pages. The demo uses capture before optional rewriting and replay. |
| Captured-page replay | [`print.ReplayPage`](../print/replay.go) submits the complete page in one batch, preserving order and immutable resources. Tests cover blank pages, ownership, cancellation before submission, authoritative target results, late PDF rejection without partial effects and equivalence over two selected pages. The demo replays each captured page before visiting the next. |
| Captured-page rewriting | [`print.Rewrite`](../print/rewrite.go) keeps, replaces, deletes or inserts immutable operations, preserving the source and publishing a new page only after all callbacks and emissions succeed. Tests cover ordering, font ownership, blank pages, emitter expiry, ignored failures, cancellation, panics, concurrent independent passes and single-batch replay. The demo optionally suppresses page/frame/box backgrounds and recolors glyph paint before PDF replay. |
| Neutral glyph conversion | [`docrender/adapter/typography`](../adapter/typography/README.md) converts each selected fragment glyph range into one complete batch, capturing font resources and preserving order, colors and placement. Tests cover ownership, late capture failures, range selection and atomic interleaving. |
| Neutral decoration conversion | [`docrender/adapter/pagelayout.Decorations`](../adapter/pagelayout/README.md) converts each page/frame/box decoration to one complete batch with background/border roles, resolved positions and effective continuation edges. Tests join both neutral adapters over actual two-page output, including atomic interiors and unused frames. |
| PDF batch target | [`pdf.Page.Submit`](../pdf/target.go) implements `print.Target`, with complete-batch validation and staged font bindings before stream/resource changes. Tests cover late rejection without partial effects, font sharing and direct/neutral drawing equivalence over two actual selected pages. |
| Immutable paragraph-fragment drawing result | [`typography/render.FragmentResult`](../../typography/render/result.go) captures selected glyph IDs, exact sized fonts, scale, positions, colors, line geometry and atomic anchors without outline extraction. Source/cluster data is temporary construction input. |
| Selected box inspection | [`pagelayout/content.SelectedBox`](../../pagelayout/content/selected.go) reuses frozen snapshots, including continued containers and complete consumed atomic interiors. |
| Required box paint traversal | [`pagelayout/paint`](../../pagelayout/paint/README.md) owns frame attachment, ordinary-block decoration/content phases and scoped atomic entry. Frames include unused receivers; source styles and effective fragment edges are preserved. |
| Typography join | [`pagelayout/paint/typography`](../../pagelayout/paint/typography/README.md) builds fragment results, submits glyph ranges and enters selected interiors at existing atomic anchors, once each. |
| PDF output | [`docrender/pdf`](../pdf) pairs retained font bytes with private Folio models, emits authoritative glyph positions and opaque rectangle fills, and serializes a document. Neutral adapters feed `Page.Submit`; the direct APIs remain available. |
| Private CFF1 preparation | [CID-keyed CFF1 preparation](CFF1_PREPARATION.md) separates font metrics from embedding state and retains validated CFF metadata, GID-to-CID mappings and font-dictionary selection. Fixtures cover nonidentity CIDs, ownership and malformed inputs. **CFF PDF output remains gated** pending CID encoding and embedding. |
| Runnable integration and complete output | [`tytui/demo.RenderPDF`](../../tytui/demo/pdf.go) loads, prepares, paginates, closes preparation and captures each selected page through both neutral adapters. Optional `print.Rewrite` applies background suppression/text recoloring before PDF destination creation and complete-page replay. It returns complete PDF bytes; the CLI replaces its destination only after successful generation and writing. Embedded and file-based examples share this path. |
| File-based experiments | The [demo](../../tytui/demo/README.md) accepts HTML, page-template HTML, separate content/template CSS and the same YAML font mappings as tycli. [`fontselection.LoadMapping`](../../tytui/fontselection/mapping.go) is shared by both callers. |

The current development modules use Go 1.27.4; docrender pins Folio v0.11.0.
Local sibling replacements and explicit fixture fonts remain part of the setup.

## Agreed behavior

- `khipu`/`typography` remain authoritative for paragraph shaping, glyph clusters,
  style-span paint and horizontal ordering. Strict CSS inline painting is relaxed;
  glyph-level paint-piece ownership is not a pending requirement.
- The traversal finishes each frame in catalog order. Ordinary roots share the
  frame's decoration pass and then its content pass. Atomic interiors apply those
  phases locally when reached through their paragraph anchors.
- Placement uses pagelayout's composed CSS `float32` origins. The bridge converts
  them to big points once and adds typography's local `float64` glyph offsets.
  Atomic anchors control entry, not an extra translation. Frame attachment adds
  no clip or recascade; source-root backgrounds stay on their selected boxes.
- Font services are borrowed while constructing/consuming fragment results.
  Successful PDF submission keeps private font bytes/state, not upstream services.
  Neutral glyph conversion captures immutable resources and copied glyph records
  before submission, retaining no result or live font services. It preserves all
  alpha values; target capabilities are separate from neutral construction.
  Folio's nominal widths never override shaped placement.

## Runnable evidence

From the **tytui module directory**, `go run ./demo/cmd/two-page-pdf` produces the
embedded two-page example. The [notebook example](../../tytui/demo/testdata/notebook/README.md)
provides five separate input files and the complete command. With its supplied
fonts it produces two 480 × 660 bp pages, a continued container, an inline-block
with its own paragraphs, an empty decorated atomic and explicit Hebrew fallback.

[Demo tests](../../tytui/demo/pdf_test.go), [CSS tests](../../tytui/demo/css_test.go),
[font tests](../../tytui/demo/fonts_test.go) and the
[CLI notebook regression](../../tytui/demo/cmd/two-page-pdf/main_test.go) check
serialized pages, placement, resources, input overrides and failure publication.
Both example PDFs pass qpdf validation and have been rendered with Poppler.
[`folio-proof`](../cmd/folio-proof/main.go) remains a separate bottom-layer
fixed-row proof; it is no longer the only runnable PDF evidence.

The demo's capture/replay migration preserves both examples' page, glyph, atomic
and continuation counts. Both generated PDFs are byte-identical to the previous
neutral-target versions; all four before/after Poppler renders are identical.
[Failure tests](../../tytui/demo/neutral_test.go) retain traversal causes on capture
failure, report page-wide operation indexes on replay rejection and publish no
partial bytes even when page two fails after page one replayed. [CLI regressions](../../tytui/demo/cmd/two-page-pdf/target_test.go)
preserve existing output on capture or replay failure. Demo tests and race checks,
plus tytui build/vet and PDF validation, pass.

The demo's optional `-suppress-backgrounds` and `-text-color '#204060'` flags
apply print-paint changes after capture. Both defaults remain byte-identical.
[Rewrite regressions](../../tytui/demo/rewrite_integration_test.go) compare exact
glyph IDs, fonts, positions and order for both examples, including atomic interiors
and Hebrew fallback. Borders retain their geometry and paint; selection counts
remain unchanged. CLI checks preserve existing output for invalid colors and
later-page failures with rewriting enabled.

## Implementation limits and possible follow-ups

These are current limits, not an agreed next implementation sequence:

- **Neutral output integration:** `print` is implemented independently of the
  existing direct PDF path, with typography and pagelayout adapters delivering
  glyph and decoration batches and `pdf.Page.Submit` consuming them. The demo now
  uses this integration. The PDF target implements complete-batch preflight; the
  batch interface itself does not supply transaction machinery. `CapturePage`
  now supplies complete capture publication and retained immutable pages, without
  promising whole-page output transactions. `ReplayPage` submits one complete-page
  validation batch; emission failures remain target-specific. The demo captures
  and replays pages sequentially. `Rewrite` now publishes a new immutable page
  after a successful transformation pass. The demo uses it for optional background
  suppression and text recoloring. Transformed playback and other output targets
  remain separate work.
  See the [print extension design](PRINT_EXTENSION_API_DESIGN.md).
- **Decoration coverage:** PDF paint is opaque or transparent. Partial alpha,
  different colors/styles on positive-width border sides and richer border shapes
  are unsupported. Neutral decoration batches retain all alpha values and no-ink
  fills, while preserving the square solid-border/common-color geometry profile.
  Ordinary inline backgrounds can be retained upstream but lack
  per-line geometry in this paint path; they are not rendered. Loader acceptance
  therefore does not imply complete PDF paint support.
- **Font and PDF coverage:** the backend requires `ResourceFace` and static,
  single-face monochrome TrueType programs; demo fonts must also satisfy the
  existing OpenType loader. Private CID-keyed CFF1 preparation is implemented;
  CFF PDF encoding/embedding and demo integration remain pending. Other face
  associations, collections and variable/color fonts need separate work. Full programs are
  embedded; valid glyph-only subsetting and avoiding Folio's temporary subset work
  remain local backend follow-ups. PDF glyph-emission batching is also unimplemented.
- **Precision and other consumers:** the current CSS `float32` composition is an
  explicit spike choice. Preserving precise local atomic origins through page
  composition would be additional work. Existing SVG proofs share traversal
  helpers, but a full-page SVG consumer of the new paint bridge is not implemented.

## Deliberately postponed

- Semantic text: original-text retention in rendering results, extraction/search/
  copy guarantees, `/ToUnicode`, `/ActualText`, reading order and accessibility.
- Display-list representation, transformed page playback and general graphics-state
  APIs. Capture and single-batch replay do not choose those designs.
- Broader CSS painting: authored stacking levels/positioned contexts, transforms,
  group opacity/blending, clipping, images, rich backgrounds, text decoration,
  outlines, rounded borders and generated content. These are extensions beyond
  the agreed simple-print target, not missing steps in the completed spike.
- Broader PDF features and conformance profiles, such as annotations and tagged
  output. They need their own requirements rather than speculative retained data.

## Detailed notes

Start with the [pipeline handoff](docrender_rendering_pipeline_folio_handoff.md)
and [boundary inventory](pagelayout_painter_boundary_inventory.md). The
[fragment API](immutable_fragment_result_api_proposal.md),
[selected-box API](selected_box_subtree_api_proposal.md),
[traversal API](box_paint_traversal_api_proposal.md),
[decoration adapter](pdf_decoration_adapter_sketch.md) and
[Folio audit](folio_pdf_backend_integration_brief.md) document their respective
contracts. The [CSS trace](css_paint_context_trace.md) and
[retained-context sketch](paint_context_data_sketch.md) explain snapshot reuse
and the boundary for future context/effect support.

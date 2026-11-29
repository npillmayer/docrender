# Rendering implementation status

**Reviewed against the sibling checkouts: 29 November 2026.** The two-page PDF
spike is implemented from HTML/CSS loading through selected page delivery and
PDF serialization. The runnable integration lives in `tytui/demo`, the playground
for examples and interactive experiments. It uses actual pagelayout output;
there is no manual page slicing or row placement in that integration.

[REMARKS.md](REMARKS.md) remains the design guidance. Documents with `proposal`
or `sketch` in their filenames now describe implemented contracts where marked;
their names do not imply that those steps are still pending.

## Completed boundaries

| Boundary | Implementation and evidence |
| --- | --- |
| Immutable paragraph-fragment drawing result | [`typography/render.FragmentResult`](../../typography/render/result.go) captures selected glyph IDs, exact sized fonts, scale, positions, colors, line geometry and atomic anchors without outline extraction. Source/cluster data is temporary construction input. |
| Selected box inspection | [`pagelayout/content.SelectedBox`](../../pagelayout/content/selected.go) reuses frozen snapshots, including continued containers and complete consumed atomic interiors. |
| Required box paint traversal | [`pagelayout/paint`](../../pagelayout/paint/README.md) owns frame attachment, ordinary-block decoration/content phases and scoped atomic entry. Frames include unused receivers; source styles and effective fragment edges are preserved. |
| Typography join | [`pagelayout/paint/typography`](../../pagelayout/paint/typography/README.md) builds fragment results, submits glyph ranges and enters selected interiors at existing atomic anchors, once each. |
| PDF output | [`docrender/pdf`](../pdf) pairs retained font bytes with private Folio models, emits authoritative glyph positions and opaque rectangle fills, and serializes a document. [`PDFDecorations`](../adapter/pagelayout/README.md) adapts page/frame/box decoration. |
| Runnable integration and complete output | [`tytui/demo.RenderPDF`](../../tytui/demo/pdf.go) loads, prepares, paginates, closes preparation, delivers selected pages and returns complete PDF bytes. The CLI replaces its destination only after successful generation and writing. |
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
The earlier implementation checks also rendered both example pages with Poppler
and checked the PDFs with qpdf. This documentation audit does not constitute a new
test run. [`folio-proof`](../cmd/folio-proof/main.go) remains a separate bottom-layer
fixed-row proof; it is no longer the only runnable PDF evidence.

## Implementation limits and possible follow-ups

These are current limits, not an agreed next implementation sequence:

- **Decoration coverage:** PDF paint is opaque or transparent. Partial alpha,
  different colors/styles on positive-width border sides and richer border shapes
  are unsupported. Ordinary inline backgrounds can be retained upstream but lack
  per-line geometry in this paint path; they are not rendered. Loader acceptance
  therefore does not imply complete PDF paint support.
- **Font and PDF coverage:** the backend requires `ResourceFace` and static,
  single-face monochrome TrueType programs; demo fonts must also satisfy the
  existing OpenType loader. Other face associations, CFF,
  collections and variable/color fonts need separate work. Full programs are
  embedded; valid glyph-only subsetting and avoiding Folio's temporary subset work
  remain local backend follow-ups. Glyph batching is also unimplemented.
- **Precision and other consumers:** the current CSS `float32` composition is an
  explicit spike choice. Preserving precise local atomic origins through page
  composition would be additional work. Existing SVG proofs share traversal
  helpers, but a full-page SVG consumer of the new paint bridge is not implemented.

## Deliberately postponed

- Semantic text: original-text retention in rendering results, extraction/search/
  copy guarantees, `/ToUnicode`, `/ActualText`, reading order and accessibility.
- Display-list representation, recording/replay and general graphics-state APIs.
  The current synchronous callbacks and PDF methods do not decide that design.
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

# Documentation guide

Choose a client path first. The implementation and design notes below explain
the pipeline in more depth; they are not prerequisites for producing a PDF.

## Clients producing normal PDF output

Start with the [module quick start](../README.md#normal-pdf-output), then follow
the [PDF package guide](../pdf/README.md). Create a `pdf.Document`, add pages,
paint retained fragments or positioned glyphs, and serialize after all pages
succeed. No `print.Page`, inspection callback or rewrite policy is required.

For selected pagelayout pages, the
[direct decoration/paragraph bridge example](../adapter/pagelayout/README.md#connect-a-selected-page-directly-to-pdf)
connects `PDFDecorations` and `Page.PaintFragmentGlyphs` to the existing traversal.
It includes frame attachment and atomic interiors without adding another paint
order. The caller owns document delivery and output publication.

For a runnable HTML/CSS-to-PDF example, use
[tytui/demo](../../tytui/demo/README.md) or its
[file-based notebook](../../tytui/demo/testdata/notebook/README.md). The default
command uses the captured paint unchanged. Its internal capture/replay path
does not require ordinary users to learn or implement the extension API.

## Advanced clients inspecting or changing print material

Start with the [print extension guide](../print/README.md). Its client workflow is
`CapturePage` → optional `Page.Walk` / `Rewrite` → `ReplayPage`. Capture uses the
[neutral decoration adapter](../adapter/pagelayout/README.md#submit-neutral-decoration-and-glyphs)
and [neutral glyph adapter](../adapter/typography/README.md). The resulting page
retains immutable drawing and font resources independently of layout services.

`Rewrite` lets a callback keep, replace, delete or insert operations. For example,
filter page/frame/box background roles or recolor glyph runs with `WithColor`.
The [executable example](../print/rewrite_example_test.go) demonstrates the API;
the demo's `-suppress-backgrounds` and `-text-color '#204060'` flags provide a
runnable integration. `pdf.Page` already implements the output `Target`, so
PDF extensions need no custom backend.

Neutral adapters can also feed a PDF page directly without capture or rewriting.
Choose retention when you need a complete page for inspection, changes, later
output or complete-page replay validation. The public `Batch`/`Target` boundary
serves both normal output and extension clients.

| Boundary | Failure guarantee |
| --- | --- |
| Direct PDF painting or direct adapter submission | Each drawing call or submitted batch validates before its effects. Earlier successful work remains. |
| Capture and rewrite | Publish a complete immutable page or return an invalid page. Rewrite leaves the source unchanged; arbitrary callback side effects are not rolled back. |
| Replay to PDF | Submit the entire page in one validation batch. Unsupported fonts or paint reject that batch before drawing/resource changes; prior destination creation is not undone. |
| Serialization and file publication | The caller owns the writer and publication policy. `WriteTo` can leave partial bytes on I/O failure; the tytui CLI publishes only completed output through a temporary file. |

Normal and advanced clients share the current PDF font/paint profile. Successful
neutral capture or rewriting does not imply PDF compatibility. Neither path
adds semantic text or changes the established paragraph painting rules;
display-list representation remains open.

## Status and design references

- [Current status](STATUS.md) identifies implemented boundaries and postponed work.
- [Pipeline responsibilities](docrender_rendering_pipeline_folio_handoff.md)
  explains module ownership and the demo's integration, including its optional
  rewrite step.
- [Print extension design](PRINT_EXTENSION_API_DESIGN.md) records the detailed
  ownership, ordering and failure contracts. Sections 10–14 describe implemented
  APIs; other proposals are marked separately.
- [Original print extension proposal](PRINT_EXTENSION_API.md) supplies broader
  motivation and candidate future features. It is not the current client API
  reference; semantic-text and composition ideas there remain deferred.
- [Folio backend audit](folio_pdf_backend_integration_brief.md) is backend
  implementation reference. Normal clients need not depend on Folio types.
- [CID-keyed CFF1 preparation](CFF1_PREPARATION.md) describes the private font
  preparation foundation and the remaining work before enabling CFF PDF output.

The remaining box, fragment and traversal sketches document design decisions and
upstream boundaries. Use the package guides for client code and
[REMARKS.md](REMARKS.md) for the project's scope preferences.

// Package print defines immutable drawing values, complete page capture and
// rewriting, replay, and synchronous batch delivery for completed typography and
// decoration. It performs no layout, shaping, CSS traversal, font parsing or
// backend resource registration.
//
// Use this extension API to inspect, retain or change completed print material,
// or supply another output target. Normal PDF clients can use docrender/pdf's
// direct painting methods and adapter/pagelayout.PDFDecorations without captured
// pages or transformations. The shared neutral adapters can also submit directly
// to pdf.Page; using the batch boundary does not require rewriting.
//
// For the extension workflow, feed the neutral adapters to [CapturePage], inspect
// with [Page.Walk] or create a changed page with [Rewrite], then [ReplayPage] to a
// destination. CapturePage supplies its own collector and pdf.Page implements
// [Target], so PDF clients need not implement a custom target.
//
// Construct a [FontRef] from the exact retained font resource and captured size
// information. [NewFillRect], [NewFillEllipse], [NewStrokeEllipse] and
// [NewGlyphRun] create operations with explicit
// paint. [NewBatch] preserves their order and protects the supplied sequence.
// Accessors return values; [Op.WithColor] shares immutable geometry without
// changing the original operation. Constructed values can be retained and
// inspected concurrently while callers keep their own wrapper variables stable.
//
// [CapturePage] supplies a temporary [Target] to a caller's paint traversal and
// publishes an immutable [Page] only after the traversal and all submissions
// succeed. [Page.Walk] exposes established painting order without exposing batch
// boundaries or page storage. Pages retain drawing values and font resources,
// not producer services. Capture does not establish backend compatibility or a
// whole-page output transaction; its target expires when the callback returns.
//
// [Rewrite] visits a page in order and supplies a callback-scoped [Emit] to keep,
// replace, delete or insert operations. It publishes a new page only after all
// callbacks and emissions succeed, preserving the source on every path. Emitted
// operations are not recursively transformed; a blank source invokes no callback.
// No callback, context or producer service is retained in the result.
//
// [ReplayPage] submits a captured page to a [Target] in one complete batch,
// including an empty batch for a blank page. It preserves operation order and
// resource ownership without consuming the page. Cancellation observed before
// submission prevents the target call; once Submit starts, its result is
// authoritative. Validation rejection leaves target drawing and published
// resources unchanged. Emission failures follow the target's policy, with no
// automatic retry or rollback of destination creation.
//
// Geometry uses fractional big points (1/72 inch), top-left, with Y increasing
// downward. Glyph origins already contain shaping offsets, scale and page
// placement. The consumer must not reorder glyphs or derive their positions from
// nominal font advances. Colors use NRGBA; transparent zero is not implicit black.
//
// Constructors validate neutral data and wrap [ErrInvalidInput] on failure.
// [Target] implementations additionally validate their capabilities and prepare
// the complete batch before committing output or published resource usage.
// Unsupported capabilities wrap [ErrUnsupported]. Actual output failures follow
// the target's documented partial-effect policy. This package provides the
// delivery interface and a capture target, not an output backend.
//
// A batch is a delivery and validation unit, not a print page or graphics group.
// Semantic text, display-list representation, scoped graphics, transforms,
// clipping and sheet composition are outside this package's current API.
package print

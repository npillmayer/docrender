// Package print captures, inspects, rewrites and replays completed drawing.
// It preserves the producer's paint order and final glyph placement.
//
// # Drawing and delivery
//
// Create operations with [NewFillRect], [NewFillEllipse], [NewStrokeEllipse]
// or [NewGlyphRun]. Group them with [NewBatch] and call [Target.Submit].
// A target validates the whole batch before committing any of its drawing.
// Use each target serially. A PDF page from github.com/npillmayer/docrender/pdf
// implements [Target].
//
// Geometry uses big points (1/72 inch) measured from the top left, with Y
// increasing downward. Glyph positions already include shaping offsets and
// page placement. Colors use straight alpha. The zero color is transparent.
// Constructors accept every alpha value. A target may reject unsupported
// paint or font programs with [ErrUnsupported].
//
// # Working with a complete page
//
// Use [CapturePage] to collect the batches from a paint traversal. Pass its
// temporary target to the decoration and glyph adapters. Return any traversal
// error so capture can discard incomplete drawing.
//
// Inspect operations with [Page.Walk] or use [Rewrite] to build a new page.
// [PaintRole] distinguishes backgrounds, borders, text and list markers.
// [Op.WithColor] changes paint while sharing the original geometry and fonts.
// [ReplayPage] submits the resulting page to a destination in one batch.
//
// Pages, batches, operations and font references are immutable. They can be
// retained and inspected concurrently after the producer returns. Capture
// and rewriting check the drawing data. The destination checks that it can
// render the page when it receives the batch.
package print

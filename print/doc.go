// Package print defines immutable drawing values and synchronous batch delivery
// for completed typography and decoration. It performs no layout, shaping, CSS
// traversal, font parsing or backend resource registration.
//
// Construct a [FontRef] from the exact retained font resource and captured size
// information. [NewFillRect] and [NewGlyphRun] create operations with explicit
// paint. [NewBatch] preserves their order and protects the supplied sequence.
// Accessors return values; [Op.WithColor] shares immutable geometry without
// changing the original operation. Constructed values can be retained and
// inspected concurrently while callers keep their own wrapper variables stable.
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
// interface, not a backend or a transaction implementation.
//
// A batch is a delivery and validation unit, not a print page or graphics group.
// Semantic text, page storage, rewriting frameworks, transforms, clipping and
// sheet composition are outside this package's current API.
package print

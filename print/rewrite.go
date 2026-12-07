package print

import (
	"context"
	"errors"
	"fmt"
)

// Emit appends an immutable operation to a rewrite's prospective result. Calls
// must be synchronous and serial during the current Transform invocation. After
// that invocation returns, Emit wraps ErrInvalidInput and cannot change any page
// or construction state, even during another invocation of the transform.
//
// The first emission failure is remembered even if the transform ignores it;
// subsequent calls during that invocation return the same failure. Operations
// and their font resources may be shared, but no mutable input storage is retained.
type Emit func(Op) error

// Transform handles one source operation. Emit the original to keep it, emit a
// replacement instead, emit nothing to delete it, or emit additional operations
// before or after it to insert drawing. Emissions are not recursively transformed.
// Return construction errors and other failures that occur before calling Emit;
// Rewrite cannot detect ignored errors or omitted drawing outside emission.
type Transform func(op Op, emit Emit) error

// Rewrite constructs a new immutable page with src's dimensions. It invokes
// transform once per source operation in Page.Walk order, synchronously and
// serially, and preserves emission order within each invocation. Kept operations
// retain their geometry, glyph order, paint and resources, including transparent
// paint, empty runs and zero-area fills. No layout, implicit placement or clipping
// occurs. A blank source invokes no transform; deleting everything produces a
// valid blank page. CapturePage can construct a page without source operations.
//
// A nil context, invalid source or nil transform wraps ErrInvalidInput without
// invoking transform. Emissions validate neutral operation values, not backend
// font/paint support. Failure returns an invalid Page and discards all private
// accumulation, even if transform ignored an emission error. Causes remain
// available through errors.Is/errors.As, with zero-based source-operation and
// per-invocation emission indexes when applicable. Panics propagate while
// emitters expire and construction state is released. Arbitrary callback side
// effects are not rolled back.
//
// Cancellation is checked before traversal, between callbacks, during emission
// and before publication. Observed cancellation prevents publication, but Rewrite
// cannot interrupt callback code. The callback must check its own long work.
//
// The source is borrowed, never consumed or modified, including after failure.
// Source and result may share immutable payloads and FontRef resources. The
// result retains no transform, context, producer service or backend binding.
// Independent rewrites and inspection may share a page concurrently; callers
// synchronize their own wrapper variables and mutable callback state. This API
// chooses no display-list representation and adds no semantic text.
func Rewrite(ctx context.Context, src Page, transform Transform) (Page, error) {
	if ctx == nil || !src.Valid() || transform == nil {
		return Page{}, invalid("rewrite requires context, valid page and transform")
	}
	if err := ctx.Err(); err != nil {
		return Page{}, fmt.Errorf("print: rewrite: %w", err)
	}
	var ops []Op
	for i, op := range src.data.ops {
		if err := ctx.Err(); err != nil {
			return Page{}, fmt.Errorf("print: rewrite source operation %d: %w", i, err)
		}
		emitter := &rewriteEmitter{ctx: ctx, ops: &ops, sourceIndex: i}
		if err := emitter.apply(op, transform); err != nil {
			return Page{}, fmt.Errorf("print: rewrite: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return Page{}, fmt.Errorf("print: rewrite: %w", err)
	}
	return Page{data: &pageData{widthBP: src.data.widthBP, heightBP: src.data.heightBP, ops: ops}}, nil
}

// rewriteEmitter lends access to private accumulation for exactly one callback.
// Expiration detaches the accumulation so retaining an old Emit cannot retain
// failed drawing or append material during a later callback.
type rewriteEmitter struct {
	ctx         context.Context
	ops         *[]Op
	sourceIndex int
	next        int
	err         error
	closed      bool
}

func (e *rewriteEmitter) apply(op Op, transform Transform) error {
	defer e.close() // Also revokes the emitter when the transform panics.
	err := transform(op, e.emit)
	e.closed = true
	if err != nil && (e.err == nil || !errors.Is(err, e.err)) {
		err = fmt.Errorf("source operation %d: %w", e.sourceIndex, err)
	}
	// Preserve independent failures, without reporting a remembered emission
	// failure twice when the callback already returned or wrapped it.
	if e.err != nil && !errors.Is(err, e.err) {
		err = errors.Join(err, e.err)
	}
	if canceled := e.ctx.Err(); canceled != nil && !errors.Is(err, canceled) {
		err = errors.Join(err, fmt.Errorf("source operation %d: %w", e.sourceIndex, canceled))
	}
	return err
}

func (e *rewriteEmitter) emit(op Op) error {
	if e.closed {
		return invalid("rewrite emitter has expired")
	}
	if e.err != nil {
		return e.err
	}
	err := e.ctx.Err()
	if err == nil {
		// Constructors establish immutable payload invariants; there is no
		// reason to parse fonts or rescan glyphs when retaining an operation.
		switch op.Kind() {
		case OpFillRect, OpGlyphRun, OpFillEllipse, OpStrokeEllipse:
		case OpInvalid:
			err = invalid("cannot emit invalid operation")
		default:
			err = fmt.Errorf("%w: operation kind %d", ErrUnsupported, op.Kind())
		}
	}
	if err != nil {
		e.err = fmt.Errorf("source operation %d emission %d: %w", e.sourceIndex, e.next, err)
		return e.err
	}
	*e.ops = append(*e.ops, op)
	e.next++
	return nil
}

// close detaches state without clearing immutable payloads published in a page.
func (e *rewriteEmitter) close() {
	*e = rewriteEmitter{closed: true}
}

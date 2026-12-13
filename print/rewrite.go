package print

import (
	"context"
	"errors"
	"fmt"
)

// Emit appends an operation to the result of [Rewrite]. Use it synchronously
// and serially within the current [Transform] call. Later calls wrap
// [ErrInvalidInput], even during the next invocation of the same transform.
//
// The first failure prevents publication even if the transform ignores the
// error. Further calls during that invocation return the same failure.
type Emit func(Op) error

// Transform handles one source operation. Emit it once to keep it, emit a
// replacement to change it, or emit nothing to delete it. Extra emissions
// insert drawing in the order received. Only source operations are visited.
//
// Return any errors from constructing operations. [Rewrite] cannot detect
// an ignored error that occurs before calling [Emit].
type Transform func(op Op, emit Emit) error

// Rewrite creates an immutable page with the dimensions of src. It calls
// transform serially in [Page.Walk] order, once per source operation.
// A blank source invokes no callback. Deleting all operations produces a
// valid blank page. The source remains unchanged and reusable in all cases.
//
// A nil context, invalid source or nil transform wraps [ErrInvalidInput]
// without invoking transform. Callback and emission errors discard the
// entire result and preserve their causes. Error messages include zero-based
// source and emission indexes where applicable. Panics propagate and expire
// the emitter. Other callback side effects remain.
//
// Rewrite checks cancellation before traversal, between callbacks, during
// emission and before returning the page. Observed cancellation returns an
// invalid page. Long-running callbacks should check ctx themselves.
//
// Independent rewrites may share src concurrently. The new page can share
// immutable resources with src and retains neither ctx nor transform.
// The destination checks font and paint support during [ReplayPage].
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
		err = op.checkKind()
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

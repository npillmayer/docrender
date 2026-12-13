package print

import (
	"context"
	"errors"
	"fmt"
)

// Page is an immutable logical page created by [CapturePage] or [Rewrite].
// Its zero value is invalid. Copies share drawing data and font resources
// and may be inspected concurrently. A page needs no Close call.
//
// [Page.Walk] visits all submitted operations in paint order, including
// transparent paint, zero-area fills and empty runs. Page dimensions use
// big points. Drawing can extend beyond those dimensions.
type Page struct {
	data *pageData
}

// pageData shares immutable operations and resources across page copies.
type pageData struct {
	widthBP, heightBP float64
	ops               []Op
}

// CapturePage calls paint once with a temporary [Target] and returns the
// drawing as a [Page]. Width and height must be finite and positive, in big
// points. A nil context, nil callback or invalid size wraps [ErrInvalidInput]
// without calling paint. An already canceled context also prevents the call.
//
// Submit batches serially inside paint. Return any traversal or conversion
// errors, including failures before submission. An empty traversal creates
// a valid blank page. The target expires when paint returns or panics.
// Later submissions wrap [ErrInvalidInput]. Panics propagate.
//
// Capture checks cancellation before paint, during submissions and before
// returning the page. A callback error, observed cancellation or failed
// submission returns an invalid page and preserves the reported causes,
// even when paint ignored the submission error. Other callback side effects
// remain. The destination checks font and paint support during [ReplayPage].
func CapturePage(ctx context.Context, widthBP, heightBP float64, paint func(Target) error) (Page, error) {
	if ctx == nil || paint == nil || !finite(widthBP) || !finite(heightBP) || widthBP <= 0 || heightBP <= 0 {
		return Page{}, invalid("capture page requires context, producer and positive finite dimensions")
	}
	if err := ctx.Err(); err != nil {
		return Page{}, fmt.Errorf("print: capture page: %w", err)
	}
	target := &pageCapture{ctx: ctx}
	defer target.close() // Also releases construction state if paint panics.
	err := paint(target)
	target.closed = true
	// A producer may wrap a submission error or report its own independent error.
	// Preserve both without duplicating a cause already present in its error tree.
	if target.err != nil && !errors.Is(err, target.err) {
		err = errors.Join(err, target.err)
	}
	if canceled := ctx.Err(); canceled != nil && !errors.Is(err, canceled) {
		err = errors.Join(err, canceled)
	}
	if err != nil {
		return Page{}, fmt.Errorf("print: capture page: %w", err)
	}
	return Page{data: &pageData{widthBP: widthBP, heightBP: heightBP, ops: target.ops}}, nil
}

// Valid reports successful capture or rewriting, not backend compatibility.
func (p Page) Valid() bool { return p.data != nil }

// Size returns the page dimensions in big points, or zeros for an invalid page.
func (p Page) Size() (widthBP, heightBP float64) {
	if p.data == nil {
		return 0, 0
	}
	return p.data.widthBP, p.data.heightBP
}

// Walk visits immutable operations in established painting order. Visitors may
// retain operations independently of the page. The first visitor error is
// returned unchanged; it never consumes or changes the page. An invalid page or
// nil visitor wraps ErrInvalidInput. A valid blank page invokes no visitor.
func (p Page) Walk(visit func(Op) error) error {
	if !p.Valid() || visit == nil {
		return invalid("page inspection requires a valid page and visitor")
	}
	for _, op := range p.data.ops {
		if err := visit(op); err != nil {
			return err
		}
	}
	return nil
}

// pageCapture is the callback-scoped target. It records its first failure so an
// ignored Submit error cannot publish a page. No calls are allowed after close.
type pageCapture struct {
	ctx    context.Context
	ops    []Op
	err    error
	closed bool
}

var _ Target = (*pageCapture)(nil)

// Submit checks every operation before retaining any part of the batch.
// Constructors have already validated the immutable payloads.
func (c *pageCapture) Submit(batch Batch) error {
	if c.closed {
		return invalid("page capture target has expired")
	}
	if c.err != nil {
		return c.err
	}
	if c.err = c.ctx.Err(); c.err != nil {
		return c.err
	}
	for i, op := range batch.ops {
		if err := op.checkKind(); err != nil {
			c.err = fmt.Errorf("capture batch operation %d: %w", i, err)
			return c.err
		}
	}
	if c.err = c.ctx.Err(); c.err != nil {
		return c.err
	}
	c.ops = append(c.ops, batch.ops...)
	return nil
}

// close revokes the target and detaches all construction state. Published pages
// own the accepted sequence; clearing its elements here would mutate that page.
func (c *pageCapture) close() {
	*c = pageCapture{closed: true}
}

package print

import (
	"context"
	"errors"
	"fmt"
)

// Page is a complete, immutable logical print page. Its zero value is invalid;
// copies share private immutable drawing data and font resources. No producer,
// layout, font service or backend state is retained, and no Close is needed.
// Pages and operations obtained from them may be inspected concurrently while
// callers keep their own wrapper variables stable.
//
// A page preserves the submitted painting order, including transparent paint,
// zero-area fills and empty runs. Its dimensions and coordinates use big points,
// top-left, Y down; dimensions imply neither clipping nor an ink-bounds check.
// Batch boundaries have no public grouping or identity. This API does not define
// a display-list representation or semantic text. Rewrite constructs another
// immutable page without changing its source.
type Page struct {
	data *pageData
}

// pageData holds the published drawing values. The sequence is private storage,
// not a public display-list format; operation payloads and resources stay shared.
type pageData struct {
	widthBP, heightBP float64
	ops               []Op
}

// CapturePage invokes paint synchronously with a temporary capture Target. Width
// and height must be positive and finite; ctx and paint must be nonnil. Invalid
// arguments wrap ErrInvalidInput without invoking paint. An already canceled
// context also prevents invocation.
//
// The producer must submit serially during the callback and return any traversal
// or adapter error. Capture cannot detect omitted drawing or errors that occur
// before Submit and are ignored by the producer. A successful empty traversal
// produces a valid blank page. No drawing, font parsing or PDF registration occurs.
// Backend font/paint capabilities, GID bounds and font-program scale agreement
// are not established by successful capture.
//
// Publication requires paint and every submission to succeed. Submission failures
// are remembered even if paint ignores them. Context cancellation is checked
// before paint, during submissions and before publication. Failure returns an
// invalid Page, releases the private accumulation and preserves all reported
// causes for errors.Is/errors.As. Panics propagate, with the target still expired.
// These guarantees do not roll back arbitrary producer side effects or establish
// a whole-page output transaction for later playback.
//
// Keep upstream data/services usable under their existing contracts during paint.
// Success retains only immutable drawing values and their resources. The target
// expires when paint returns: later Submit calls wrap ErrInvalidInput and cannot
// alter a published page. The producer must not submit asynchronously.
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
	// Constructors enforce payload invariants and expose no mutable storage.
	// Check every operation kind before retaining any of this batch; do not
	// reparse resources or impose backend capabilities on these neutral values.
	for i, op := range batch.ops {
		switch op.Kind() {
		case OpFillRect, OpGlyphRun, OpFillEllipse, OpStrokeEllipse:
		case OpInvalid:
			c.err = invalid("capture batch operation %d is invalid", i)
		default:
			c.err = fmt.Errorf("%w: capture batch operation %d has kind %d", ErrUnsupported, i, op.Kind())
		}
		if c.err != nil {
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

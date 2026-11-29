package print

import "slices"

// Batch is an immutable ordered operation sequence for one submission. It is a
// delivery and validation unit, not a page or graphics group. Its zero value is
// a valid empty batch. Copies may share the private operation sequence.
type Batch struct {
	ops []Op
}

// NewBatch validates and copies the operation sequence, sharing immutable payloads
// and font resources. Keep ops stable during construction. An invalid operation
// returns an empty batch and wraps ErrInvalidInput with its zero-based index.
// No target capability checks or resource registration occur here.
func NewBatch(ops ...Op) (Batch, error) {
	for i, op := range ops {
		if !op.valid() {
			return Batch{}, invalid("operation %d is invalid", i)
		}
	}
	return Batch{ops: slices.Clone(ops)}, nil
}

// Len returns the number of operations, including zero for an empty batch.
func (b Batch) Len() int { return len(b.ops) }

// Op returns operation i by value. Invalid indexes return a zero Op and false.
func (b Batch) Op(i int) (Op, bool) {
	if i < 0 || i >= len(b.ops) {
		return Op{}, false
	}
	return b.ops[i], true
}

// Target consumes batches for a surface supplied by its creator. Calls execute
// synchronously and serially for each target. An empty batch is a no-op; other
// operations paint in sequence after earlier successful submissions. Targets may
// retain batches because operations and their resources are immutable.
//
// Implementations must validate the complete batch and prepare required resources
// before committing output or published resource usage. Validation failure leaves
// that state unchanged and identifies an offending operation by its batch index
// when applicable. Unsupported capabilities wrap ErrUnsupported; underlying causes
// are preserved. Unknown operations must not be silently discarded.
//
// Actual emission or I/O failures follow the implementation's documented
// partial-effect policy; earlier successful batches are not rolled back. This
// interface does not implement transactions. Page creation, dimensions,
// finalization, cancellation and serialization belong to the caller/target.
type Target interface {
	Submit(Batch) error
}

package print

import "slices"

// Batch is an immutable sequence of operations for one [Target.Submit]
// call. Its zero value is a valid empty batch. Copies may share storage.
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

// Target consumes batches synchronously, in submission order. Use each
// target serially. An empty batch draws nothing. A target may retain batches
// and their immutable resources. The caller creates and sizes the destination.
//
// Implementations must validate the entire batch and prepare its resources
// before committing drawing or resource usage. Validation failure leaves
// that state unchanged. Report the offending operation index when possible,
// preserve underlying causes and wrap [ErrUnsupported] for unknown operations
// or unsupported capabilities.
//
// Document any partial effects of emission or I/O errors. Earlier successful
// submissions remain in effect.
type Target interface {
	Submit(Batch) error
}

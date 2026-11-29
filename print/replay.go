package print

import (
	"context"
	"fmt"
	"reflect"
)

// ReplayPage submits the complete page through exactly one synchronous
// target.Submit call, preserving Page.Walk order and all operations, including
// transparent paint, empty runs and zero-area fills. A valid blank page submits
// one empty batch. Original adapter batch boundaries are not reconstructed.
//
// An invalid page, nil context or nil/typed-nil target wraps ErrInvalidInput
// without calling the target. Batch preparation and cancellation checks finish
// before submission; cancellation observed before preparation, during preparation
// or immediately before Submit returns the context error without a target call.
// Once Submit starts, its result is authoritative: replay cannot interrupt it and
// does not replace success with a later context error. Target errors preserve
// their causes for errors.Is/errors.As. No submission is retried.
//
// The whole page is one validation unit under the Target contract. Validation
// rejection leaves previously accepted target drawing and published resource
// state unchanged. Emission/I/O failures follow the target's partial-effect
// policy; replay adds no rollback, including for earlier destination creation.
// Successful capture alone does not establish target font or paint support.
//
// The page is borrowed, never consumed or modified. The batch may share its
// immutable drawing data and font resources, and the target may retain it after
// this call. Replay retains no target. A page may be replayed concurrently to
// independent targets; each target must still be used serially.
//
// The caller owns destination creation, dimensions and serialization. Target
// exposes no dimensions to check; replay neither clips nor transforms drawing.
// No shaping, font parsing or resource registration occurs here. This submission
// policy does not define display-list storage, rewriting or semantic text.
func ReplayPage(ctx context.Context, page Page, target Target) error {
	if ctx == nil || !page.Valid() || nilTarget(target) {
		return invalid("replay page requires context, valid page and target")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("print: replay page: %w", err)
	}
	// Page and Batch own immutable sequences, so the delivery batch can safely
	// share this page's private storage. Payload invariants are established by
	// constructors; do not parse fonts or impose backend capabilities here.
	for i, op := range page.data.ops {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("print: replay page: %w", err)
		}
		if !op.valid() {
			return invalid("replay page operation %d is invalid", i)
		}
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("print: replay page: %w", err)
	}
	if err := target.Submit(Batch{ops: page.data.ops}); err != nil {
		return fmt.Errorf("print: replay page: %w", err)
	}
	return nil
}

// nilTarget also rejects interfaces holding nil pointers or nil named function,
// map, slice or channel targets without invoking their Submit method.
func nilTarget(target Target) bool {
	if target == nil {
		return true
	}
	v := reflect.ValueOf(target)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Interface, reflect.Chan:
		return v.IsNil()
	}
	return false
}

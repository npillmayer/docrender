package print

import (
	"context"
	"fmt"
	"reflect"
)

// ReplayPage calls [Target.Submit] once with all operations in [Page.Walk]
// order. A blank page submits one empty batch. Use [Page.Size] to create
// the destination. Replay preserves coordinates without scaling or clipping.
//
// A nil context, invalid page or nil target (including a typed nil) wraps
// [ErrInvalidInput]. Validation failures and cancellation observed during
// preparation prevent submission. Once Submit starts, its result determines
// the outcome even if ctx is canceled. Errors preserve their causes and
// ReplayPage never retries.
//
// The target validates the whole page as one batch. Its emission and I/O
// failure policy applies. A failure leaves the destination itself in place.
// The page remains reusable and the target may retain the batch. Independent
// targets may replay the same page concurrently.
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

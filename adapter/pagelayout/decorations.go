package pagelayout

import (
	"fmt"
	"reflect"

	"github.com/npillmayer/docrender/adapter/internal/decoration"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/paint"
)

// Decorations binds page, frame, box and marker callbacks to target. Each
// callback calls [print.Target.Submit] once after the whole decoration is
// valid. A nil target, including a typed nil, fails on use. Target errors
// retain their causes and stop the callback without retry.
//
// Page covers the page dimensions. Frame uses BorderBox and Border. Box uses
// the supplied border rectangle and effective continuation edges. Backgrounds
// precede border bands in top, bottom, left, right order. Zero-width sides
// are omitted. Transparent and zero-area fills retain their colors and roles.
//
// Positive-width sides must be solid and share one color or all be transparent.
// Mixed colors and unsupported styles wrap [print.ErrUnsupported]. Negative
// extents, nonfinite geometry, oversized borders and positive widths with
// none or hidden styles wrap [print.ErrInvalidInput].
//
// Marker draws one [print.RoleMarker] operation at the supplied placement.
// Discs are filled ellipses, circles are stroked ellipses and squares are
// filled rectangles. The marker supplies its own ink bounds, stroke and color.
func Decorations(target print.Target) paint.Decorations {
	return decoration.Callbacks(func(batch print.Batch, err error) error {
		if nilTarget(target) {
			return fmt.Errorf("%w: decoration target required", print.ErrInvalidInput)
		}
		if err != nil {
			return err
		}
		return target.Submit(batch)
	})
}

func nilTarget(target print.Target) bool {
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

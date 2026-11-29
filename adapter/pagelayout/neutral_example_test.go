package pagelayout_test

import (
	"fmt"
	"strings"

	pgprint "github.com/npillmayer/docrender/adapter/pagelayout"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/template"
)

// inspectionTarget accepts all print operations for inspection, with no backend
// capability restrictions. Immutable batches can be retained after Submit.
type inspectionTarget struct{ batches []print.Batch }

func (t *inspectionTarget) Submit(batch print.Batch) error {
	t.batches = append(t.batches, batch)
	return nil
}

func ExampleDecorations() {
	catalog, err := template.Load(strings.NewReader(`
<style>
.page { width: 320px; height: 240px; background-color: #eeeeee; }
.frame { position: fixed; left: 20px; top: 20px; width: 280px; height: 200px;
         border: 2px solid #245079; flow-from: main; }
</style>
<body><template id="sheet" data-type="page">
<div class="page"><div class="frame"></div></div>
</template></body>`), template.LoadOptions{})
	if err != nil {
		panic(err)
	}
	sheet, ok := catalog.Lookup("sheet")
	if !ok {
		panic("missing sheet template")
	}
	var target inspectionTarget
	decorations := pgprint.Decorations(&target)
	// A selected-page traversal normally invokes these callbacks. This example
	// has a template only, so it submits page/frame decoration directly.
	if err := decorations.Page(sheet.Page()); err != nil {
		panic(err)
	}
	for _, frame := range sheet.Frames() {
		if err := decorations.Frame(frame); err != nil {
			panic(err)
		}
	}
	pageOp, _ := target.batches[0].Op(0)
	pageRect, _ := pageOp.Rect()
	frameOp, _ := target.batches[1].Op(0)
	fmt.Println("batches:", len(target.batches))
	fmt.Println("page size in BP:", pageRect.W, pageRect.H)
	fmt.Println("frame operations:", target.batches[1].Len())
	fmt.Println("frame background first:", frameOp.Role() == print.RoleFrameBackground)
	// Output:
	// batches: 2
	// page size in BP: 240 180
	// frame operations: 5
	// frame background first: true
}

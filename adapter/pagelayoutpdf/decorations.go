package pagelayoutpdf

import (
	"errors"
	"fmt"

	"github.com/npillmayer/docrender/adapter/internal/decoration"
	"github.com/npillmayer/docrender/pdf"
	"github.com/npillmayer/docrender/print"
	"github.com/npillmayer/pagelayout/paint"
)

// Decorations binds page, frame, box and marker callbacks to a page created
// by [pdf.Document.AddPage]. Supply Image separately for image attachments.
// Each callback submits one complete decoration after successful conversion.
//
// Errors retain their print category and decoration context. Unsupported
// styles and partial alpha wrap [pdf.ErrUnsupported]. Invalid geometry and
// invalid pages wrap [pdf.ErrInvalidInput]. A nil page fails on use.
func Decorations(page *pdf.Page) paint.Decorations {
	return decoration.Callbacks(func(batch print.Batch, err error) error {
		if err == nil {
			return page.Submit(batch)
		}
		// Submit already classifies target failures. Conversion can fail
		// before the page receives a batch, so classify those errors here.
		if errors.Is(err, print.ErrUnsupported) {
			return fmt.Errorf("%w: %w", pdf.ErrUnsupported, err)
		}
		return fmt.Errorf("%w: %w", pdf.ErrInvalidInput, err)
	})
}

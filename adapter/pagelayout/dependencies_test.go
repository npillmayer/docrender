package pagelayout_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDependencyBoundaries(t *testing.T) {
	const root = "github.com/npillmayer/"
	const render = root + "docrender/"

	// The application supplies typography services and selects the output
	// destination. The integration tests exercise these combinations, so
	// inspect only the production imports of each package.
	adapterExclusions := []string{
		render + "adapter/typography",
		root + "pagelayout/paint/typography",
		root + "pagelayout/preparation/typography",
		root + "typography/glyphing", // Includes glyphing/adapter.
		root + "typography/render/adapter",
		root + "opentype",
		root + "fontfind",
		root + "fontloading",
		root + "tyse",
		root + "tyse-api",
		root + "tytui",
		"tytui", // Module path used by the local demo.
	}
	neutralExclusions := append(adapterExclusions,
		render+"pdf",
		render+"adapter/pagelayoutpdf",
		"github.com/carlos7ags/folio",
	)
	for _, tc := range []struct {
		pkg       string
		forbidden []string
	}{
		{"adapter/pagelayout", neutralExclusions},
		{"adapter/internal/decoration", neutralExclusions},
		{"adapter/pagelayoutpdf", adapterExclusions},
		{"pdf", []string{root + "pagelayout", root + "css-box-layout", root + "w3c-dom"}},
	} {
		t.Run(tc.pkg, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-deps", render+tc.pkg)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("list production dependencies: %v: %s", err, out)
			}
			for _, dep := range strings.Fields(string(out)) {
				for _, prefix := range tc.forbidden {
					if dep == prefix || strings.HasPrefix(dep, prefix+"/") {
						t.Errorf("%s depends on %s", tc.pkg, dep)
					}
				}
			}
		})
	}
}

// Command folio-proof writes a two-page PDF with Latin ligatures and Hebrew
// marks at fixed baseline positions.
//
//	go run ./cmd/folio-proof [-o file.pdf] [-latin latin.ttf] [-hebrew hebrew.ttf]
//
// Run from the docrender module directory to use the sibling OpenType font
// fixtures. Paths are relative to the working directory. The default output
// is output/pdf/folio-proof.pdf. A successful run prints the output path.
// The final write can replace an existing file.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/npillmayer/docrender/pdf"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
)

func main() {
	out := flag.String("o", "output/pdf/folio-proof.pdf", "output PDF path")
	latin := flag.String("latin", "../opentype/testdata/fonts/GentiumPlus-R.ttf", "static TrueType Latin font fixture")
	hebrew := flag.String("hebrew", "../opentype/testdata/fonts/NotoSansHebrew-Regular.ttf", "static TrueType Hebrew font fixture")
	flag.Parse()
	if err := run(*out, *latin, *hebrew); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(*out)
}

func run(path, latinPath, hebrewPath string) error {
	latin, err := glyphot.LoadFile(latinPath)
	if err != nil {
		return err
	}
	hebrew, err := glyphot.LoadFile(hebrewPath)
	if err != nil {
		return err
	}
	var d pdf.Document
	for number := 1; number <= 2; number++ {
		page, err := d.AddPage(500, 680)
		if err != nil {
			return err
		}
		if err := drawPage(page, number, latin, hebrew); err != nil {
			return fmt.Errorf("proof page %d: %w", number, err)
		}
	}
	// Finish serialization before opening a potentially existing destination.
	var data bytes.Buffer
	if _, err := d.WriteTo(&data); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data.Bytes(), 0644)
}

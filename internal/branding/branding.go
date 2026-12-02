// Package branding contains jjgo's shared Jujutsu graph mark.
package branding

import (
	_ "embed"
	"image/png"
	"io"

	"github.com/egoist/mygo/ui"
)

//go:generate go run ./cmd/render ../../resources/icon.png

//go:embed mark.svg
var markSVG []byte

var mark = ui.MustParseSVG(markSVG)

// Mark returns the full-color graphic for use with ui.Image.
func Mark() *ui.SVG { return mark }

// WritePNG renders the mark in its own colors at the given square pixel size.
func WritePNG(w io.Writer, size int) error {
	return png.Encode(w, mark.Image(size, size, nil))
}

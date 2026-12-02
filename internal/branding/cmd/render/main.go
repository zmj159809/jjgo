// Command render regenerates the MyGo packaging icon from the shared mark.
package main

import (
	"bytes"
	"log"
	"os"

	"jjgo/internal/branding"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: render <icon.png>")
	}
	var png bytes.Buffer
	if err := branding.WritePNG(&png, 1024); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], png.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}

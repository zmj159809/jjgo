package resources

import _ "embed"

// AppIconPNG holds the embedded 512x512 RGBA PNG application icon.
//
//go:embed icon.png
var AppIconPNG []byte

// AppIconSVG holds the embedded vector SVG source for the application icon.
//
//go:embed icon.svg
var AppIconSVG []byte

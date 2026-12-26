package resources

import _ "embed"

// AppIconPNG 保存内嵌的 512x512 RGBA PNG 应用图标。
//
//go:embed icon.png
var AppIconPNG []byte

// AppIconSVG 保存内嵌的应用图标矢量 SVG 源码。
//
//go:embed icon.svg
var AppIconSVG []byte

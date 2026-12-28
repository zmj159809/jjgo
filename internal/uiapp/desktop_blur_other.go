//go:build !linux || android || (!amd64 && !arm64)

package uiapp

import "github.com/egoist/mygo"

// BindDesktopBlur 在使用 MyGo 原生材质的平台由 OnBackdropSync 处理。
func (a *App) BindDesktopBlur(*mygo.Window) {}

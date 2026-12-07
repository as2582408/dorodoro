//go:build !darwin

package main

// makeTopmost 在 macOS 以外的平台什麼都不做。
// Windows 上 ebiten.SetWindowFloating(true) 會直接設成 HWND_TOPMOST，本來就在最前面；
// Linux 則交給視窗管理員處理，SetWindowFloating 已經是能做到的極限。
func makeTopmost() {}

//go:build !darwin

package main

// 其他平台目前沒有右鍵選單：右鍵不會有反應，按 Esc 可以關閉寵物。
// 之後若要支援 Windows，可以用 Win32 的 TrackPopupMenu 實作同樣的兩個函式。

func showContextMenu() {}

func takeMenuAction() menuAction { return menuNone }

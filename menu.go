package main

// menuAction 是右鍵選單的選項。數值會存在 NSMenuItem 的 tag 裡，
// 使用者點選後再從 tag 讀回來，所以 0 保留給「沒有選任何東西」。
type menuAction int

const (
	menuNone     menuAction = iota // 沒有選任何東西（或選單被取消）
	menuNewPet                     // 新增一隻寵物
	menuClosePet                   // 關閉這隻寵物
)

// 平台相關的實作：
//
//	menu_darwin.go：macOS 原生右鍵選單（NSMenu）
//	menu_other.go ：其他平台目前沒有選單
//
// 兩邊都提供同樣的兩個函式：
//
//	showContextMenu() 在滑鼠位置跳出右鍵選單
//	takeMenuAction()  取出使用者選了什麼（取出後就清掉），沒選則回傳 menuNone

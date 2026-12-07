//go:build darwin

package main

import (
	"log"

	"github.com/ebitengine/purego/objc"
)

// 這個檔案用 macOS 原生的 NSMenu 做右鍵選單，外觀和系統其他 App 的右鍵選單一樣。
//
// 原生選單被點選時，AppKit 會呼叫「某個 Objective-C 物件」的方法，
// 所以這裡用 purego/objc 在執行時註冊一個小類別 DesktopPetMenuTarget，
// 它的方法 petMenuClicked: 其實就是一個 Go 函式，負責記下使用者選了哪一項。
//
// 和 topmost_darwin.go 一樣，這些 AppKit 呼叫都必須在主執行緒進行，
// 靠的是 main.go 的 SingleThread 模式（Update 跑在主執行緒上）。

var (
	selNew                 = objc.RegisterName("new")
	selAlloc               = objc.RegisterName("alloc")
	selInitWithUTF8String  = objc.RegisterName("initWithUTF8String:")
	selSetAutoenablesItems = objc.RegisterName("setAutoenablesItems:")
	selAddItemWithTitle    = objc.RegisterName("addItemWithTitle:action:keyEquivalent:")
	selAddItem             = objc.RegisterName("addItem:")
	selSeparatorItem       = objc.RegisterName("separatorItem")
	selSetTarget           = objc.RegisterName("setTarget:")
	selSetTag              = objc.RegisterName("setTag:")
	selTag                 = objc.RegisterName("tag")
	selCurrentEvent        = objc.RegisterName("currentEvent")
	selContentView         = objc.RegisterName("contentView")
	selPopUpContextMenu    = objc.RegisterName("popUpContextMenu:withEvent:forView:")

	// selPetMenuClicked 是選單項目被點選時會呼叫的方法名稱（我們自己定義的）
	selPetMenuClicked = objc.RegisterName("petMenuClicked:")
)

var (
	// contextMenu 是建好的 NSMenu，第一次右鍵時才建立，之後重複使用
	contextMenu objc.ID

	// pendingMenuAction 是使用者最後選的項目，由 petMenuClicked: 寫入、takeMenuAction 取出
	pendingMenuAction = menuNone
)

// showContextMenu 在滑鼠位置跳出右鍵選單。
//
// popUpContextMenu 會一直等到使用者選了項目或點旁邊取消才返回，
// 這段期間寵物會停住（Update 沒有在跑），選單關掉後才繼續。
func showContextMenu() {
	if contextMenu == 0 {
		m, err := buildContextMenu()
		if err != nil {
			log.Println("建立右鍵選單失敗：", err)
			return
		}
		contextMenu = m
	}

	app := objc.ID(objc.GetClass("NSApplication")).Send(selSharedApplication)

	// 選單要知道「在哪裡跳出來」：
	//   - event：目前正在處理的事件，也就是剛剛的右鍵點擊，選單會出現在它的位置
	//   - view ：寵物視窗的內容區域
	// 用這個方法的好處是只需要傳物件，不必自己組座標結構（purego 傳結構參數比較麻煩）。
	event := app.Send(selCurrentEvent)
	windows := app.Send(selWindows)
	if event == 0 || objc.Send[uint](windows, selCount) == 0 {
		return
	}
	view := windows.Send(selObjectAtIndex, uint(0)).Send(selContentView)
	if view == 0 {
		return
	}

	// 等同 [NSMenu popUpContextMenu:menu withEvent:event forView:view]
	objc.ID(objc.GetClass("NSMenu")).Send(selPopUpContextMenu, contextMenu, event, view)
}

// takeMenuAction 取出使用者選的項目，取出後就清掉，沒選則回傳 menuNone。
// Game 每個 tick 都會呼叫，所以不論 AppKit 是在選單關閉前或關閉後才通知，都不會漏掉。
func takeMenuAction() menuAction {
	a := pendingMenuAction
	pendingMenuAction = menuNone
	return a
}

// buildContextMenu 建立右鍵選單：
//
//	新增寵物
//	──────────
//	關閉這隻寵物
func buildContextMenu() (objc.ID, error) {
	// 1. 註冊接收點選事件的類別。
	//    petMenuClicked: 被呼叫時，sender 是被點的 NSMenuItem，從它的 tag 讀出是哪一項。
	class, err := objc.RegisterClass(
		"DesktopPetMenuTarget",
		objc.GetClass("NSObject"),
		nil, // 不需要實作任何 protocol
		nil, // 不需要任何欄位
		[]objc.MethodDef{
			{
				Cmd: selPetMenuClicked,
				Fn: func(self objc.ID, cmd objc.SEL, sender objc.ID) {
					pendingMenuAction = menuAction(objc.Send[int](sender, selTag))
				},
			},
		},
	)
	if err != nil {
		return 0, err
	}
	// 建立一個實例當作所有選單項目的 target。
	// 它會一直存在到程式結束，所以不需要釋放。
	target := objc.ID(class).Send(selNew)

	// 2. 建立選單。
	//    關掉 autoenablesItems：不讓 AppKit 自動判斷項目要不要變灰，所有項目一律可點。
	menu := objc.ID(objc.GetClass("NSMenu")).Send(selNew)
	menu.Send(selSetAutoenablesItems, false)

	add := func(title string, action menuAction) {
		// addItemWithTitle:action:keyEquivalent: 會建立項目並加進選單，回傳該項目。
		// keyEquivalent 是快捷鍵，這裡不需要，給空字串。
		item := menu.Send(selAddItemWithTitle, nsString(title), selPetMenuClicked, nsString(""))
		item.Send(selSetTarget, target)
		item.Send(selSetTag, int(action))
	}

	add("新增寵物", menuNewPet)
	menu.Send(selAddItem, objc.ID(objc.GetClass("NSMenuItem")).Send(selSeparatorItem))
	add("關閉這隻寵物", menuClosePet)

	return menu, nil
}

// nsString 把 Go 字串轉成 NSString。
// 等同 [[NSString alloc] initWithUTF8String:s]，Go 字串本身就是 UTF-8，中文也沒問題。
func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(selAlloc).Send(selInitWithUTF8String, s)
}

//go:build darwin

package main

import "github.com/ebitengine/purego/objc"

// 這個檔案只在 macOS 編譯，負責讓寵物視窗「真正」顯示在最前面。
//
// 為什麼光靠 ebiten.SetWindowFloating(true) 不夠？
// 它在 macOS 只把視窗層級設成 NSFloatingWindowLevel（3），這樣只會浮在一般視窗上面，但是：
//   - 層級比 Dock（20）和選單列（24）低，走到 Dock 那裡會被擋住
//   - 視窗只屬於目前的桌面（Space），切換桌面就看不到了
//   - 其他 App 切到全螢幕時，寵物也不會跟著出現
//
// 另外 RunGameOptions.SkipTaskbar 在 macOS 上沒有實作（Ebitengine v2.8 是空函式），
// Dock 圖示其實還在，所以這裡順便把 App 設成「配件」模式，把 Dock 圖示藏起來。
//
// 實作方式：透過 purego/objc 直接呼叫 AppKit 的 Objective-C API。
// purego 本來就是 Ebitengine 的依賴，所以不用額外引入套件，也不需要 cgo。

const (
	// NSStatusWindowLevel：狀態列等級，高於 Dock（20）與選單列（24）。
	// 再往上是彈出選單與螢幕保護程式的等級，寵物沒必要比那些還高。
	nsStatusWindowLevel = 25

	// NSWindowCollectionBehavior 旗標，決定視窗在桌面（Space）之間怎麼表現
	behaviorCanJoinAllSpaces    = 1 << 0 // 出現在所有桌面
	behaviorStationary          = 1 << 4 // 切換桌面、Mission Control 時固定不動
	behaviorIgnoresCycle        = 1 << 6 // 不出現在 Cmd+` 的視窗切換循環
	behaviorFullScreenAuxiliary = 1 << 8 // 可以疊在其他 App 的全螢幕畫面上

	// NSApplicationActivationPolicyAccessory：配件型 App，
	// 沒有 Dock 圖示也沒有選單列，但視窗照常顯示、可以點擊。
	activationPolicyAccessory = 1
)

var (
	selSharedApplication     = objc.RegisterName("sharedApplication")
	selSetActivationPolicy   = objc.RegisterName("setActivationPolicy:")
	selWindows               = objc.RegisterName("windows")
	selCount                 = objc.RegisterName("count")
	selObjectAtIndex         = objc.RegisterName("objectAtIndex:")
	selSetLevel              = objc.RegisterName("setLevel:")
	selSetCollectionBehavior = objc.RegisterName("setCollectionBehavior:")
)

// makeTopmost 把 App 的所有視窗提升到最前面，並出現在所有桌面與全螢幕 App 上。
//
// 注意：AppKit 只能在主執行緒呼叫，所以 main.go 用 SingleThread 模式啟動，
// 讓 Update 跑在主執行緒上，再從 Update 呼叫這個函式。
// 而且視窗要在主迴圈啟動後才存在，所以不能在 main() 裡 RunGame 之前呼叫。
func makeTopmost() {
	// 等同 Objective-C 的 [NSApplication sharedApplication]
	app := objc.ID(objc.GetClass("NSApplication")).Send(selSharedApplication)

	// 隱藏 Dock 圖示
	app.Send(selSetActivationPolicy, activationPolicyAccessory)

	// 走訪 App 的所有視窗（目前只有寵物一個），逐一設定層級與桌面行為
	windows := app.Send(selWindows)
	n := objc.Send[uint](windows, selCount)
	for i := uint(0); i < n; i++ {
		w := windows.Send(selObjectAtIndex, i)
		w.Send(selSetLevel, nsStatusWindowLevel)
		w.Send(selSetCollectionBehavior, uint(
			behaviorCanJoinAllSpaces|
				behaviorStationary|
				behaviorIgnoresCycle|
				behaviorFullScreenAuxiliary))
	}
}

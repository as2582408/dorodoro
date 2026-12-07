package main

import "github.com/hajimehoshi/ebiten/v2"

// 這個檔案集中所有「移動視窗」的操作。
//
// 座標系統：
//   - 原點是「目前所在螢幕」的左上角，x 向右、y 向下
//   - 單位是 DIP（device-independent pixels，邏輯像素），不受 Retina 縮放影響
//   - WindowPosition / SetWindowPosition 指的都是視窗左上角的位置
//
// 所以視窗在螢幕內的合法範圍是 x ∈ [0, 螢幕寬-winSize]、y ∈ [0, 螢幕高-winSize]。

// moveBy 把視窗從目前位置平移 (dx, dy)，不做邊界檢查。
// 拖曳時使用：讓使用者可以暫時拖到螢幕邊緣外，放開時再由 clampToMonitor 拉回。
func moveBy(dx, dy int) {
	wx, wy := ebiten.WindowPosition()
	ebiten.SetWindowPosition(wx+dx, wy+dy)
}

// moveWithin 移動視窗 (dx, dy)，並限制在螢幕範圍內。
// 回傳 hitX／hitY 表示「朝著移動方向」撞到了左右／上下邊緣，
// 呼叫端可據此讓寵物反彈。
//
// 注意在 macOS 上螢幕範圍包含選單列與 Dock，寵物可能會走到它們上面
// （視窗層級比它們高，見 topmost_darwin.go），這是刻意保留的行為。
func moveWithin(dx, dy int) (hitX, hitY bool) {
	sw, sh := ebiten.Monitor().Size()
	wx, wy := ebiten.WindowPosition()

	nx, hitX := clampAxis(wx+dx, dx, sw-winSize)
	ny, hitY := clampAxis(wy+dy, dy, sh-winSize)

	if nx != wx || ny != wy {
		ebiten.SetWindowPosition(nx, ny)
	}
	return hitX, hitY
}

// clampAxis 把單一軸的座標 v 夾在 [0, limit] 內。
// 只有在移動方向（delta 的正負）和撞到的那一邊一致時，hit 才是 true。
// 例如已經貼在左邊緣但正往右走，就不算撞牆，避免寵物原地來回抖動。
func clampAxis(v, delta, limit int) (clamped int, hit bool) {
	switch {
	case v < 0:
		return 0, delta < 0 // 超出左／上邊緣：貼齊
	case v > limit:
		return limit, delta > 0 // 超出右／下邊緣：貼齊
	default:
		return v, false
	}
}

// clampToMonitor 若視窗有任何部分超出螢幕，就把它拉回螢幕範圍內。
// 在放開拖曳時呼叫，避免寵物被拖到畫面外找不回來。
func clampToMonitor() {
	sw, sh := ebiten.Monitor().Size()
	wx, wy := ebiten.WindowPosition()

	// min/max 是 Go 1.21 起的內建函式，這裡用來把座標夾在合法範圍內
	nx := min(max(wx, 0), sw-winSize)
	ny := min(max(wy, 0), sh-winSize)

	// 位置沒變就不呼叫，省下一次視窗系統操作
	if nx != wx || ny != wy {
		ebiten.SetWindowPosition(nx, ny)
	}
}

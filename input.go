package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	// dragThreshold 是區分「按住」和「拖曳」的距離門檻（邏輯像素）。
	// 按住左鍵後游標移動超過這個距離才開始拖曳，在那之前寵物維持壓扁。
	// 手按滑鼠時難免會抖一點，所以不能設成 0。
	dragThreshold = 4
)

// Input 處理滑鼠與鍵盤輸入，目前支援：
//   - 左鍵按住不動：壓扁寵物（由 Game 依 Pressing／Dragging 判斷）
//   - 左鍵拖曳：移動視窗
//   - 右鍵：跳出選單（由 Game 依 RightClicked 判斷）
//   - Esc：離開
//
// 注意：鍵盤事件只有在視窗取得焦點時才收得到，所以按 Esc 前可能要先點一下寵物。
type Input struct {
	rightClicked bool // 這個 tick 是否剛按下右鍵

	pressing bool // 左鍵是否按住中（可能只是按著，也可能即將變成拖曳）
	dragging bool // 是否已經確定是拖曳（游標移動超過 dragThreshold）

	// 按下左鍵那一刻，游標在「視窗內」的座標。
	// 拖曳時會持續移動視窗，讓游標保持在視窗內的同一個位置，
	// 效果就像用手抓住寵物的那個點拖著走。
	grabX, grabY int
}

// newInput 建立輸入處理器。
func newInput() *Input {
	return &Input{}
}

// Update 處理這個 tick 的輸入，回傳 true 表示使用者要求離開。
func (in *Input) Update() (quit bool) {
	// Esc 離開
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return true
	}

	// 右鍵：只記下「剛按下」，實際跳出選單交給 Game
	in.rightClicked = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)

	in.updateLeftButton()
	return false
}

// RightClicked 回傳這個 tick 是否剛按下右鍵。
func (in *Input) RightClicked() bool { return in.rightClicked }

// Pressing 回傳左鍵是否按住中（包含還沒開始拖曳的階段，以及拖曳中）。
func (in *Input) Pressing() bool { return in.pressing }

// Dragging 回傳是否已確定在拖曳。
func (in *Input) Dragging() bool { return in.dragging }

// updateLeftButton 處理左鍵的按住與拖曳。
//
// 流程：
//  1. 按下：記住抓取點，進入「按住中」
//  2. 按住時游標移動超過 dragThreshold：確定是拖曳，開始移動視窗
//  3. 放開：結束按住；如果有拖曳，就結束拖曳
//
// 拖曳原理：CursorPosition 回傳的是游標相對於「視窗左上角」的座標。
// 每個 tick 計算游標偏離抓取點多少，就把視窗往同方向移動多少，
// 移動後游標又回到抓取點附近，下一個 tick 再重複，於是視窗會跟著游標走。
func (in *Input) updateLeftButton() {
	cx, cy := ebiten.CursorPosition()

	// 1. 剛按下左鍵：記住抓取點
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		in.pressing = true
		in.dragging = false
		in.grabX, in.grabY = cx, cy
	}
	if !in.pressing {
		return
	}

	// 3. 放開左鍵
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if in.dragging {
			// 結束拖曳，並確保寵物沒有被拖出螢幕外
			clampToMonitor()
		}
		in.pressing = false
		in.dragging = false
		return
	}

	// 2. 按住中：游標離抓取點夠遠就確定是拖曳
	dx, dy := cx-in.grabX, cy-in.grabY
	if !in.dragging && dx*dx+dy*dy > dragThreshold*dragThreshold {
		in.dragging = true
	}
	if in.dragging {
		// 把視窗移動「游標偏離抓取點」的距離
		moveBy(dx, dy)
	}
}

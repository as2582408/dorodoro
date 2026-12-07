package main

import "github.com/hajimehoshi/ebiten/v2"

// Game 實作 ebiten.Game 介面（Update / Draw / Layout 三個方法）。
//
// 它本身幾乎沒有狀態，只負責「串接」：
//
//	Input（輸入） → Pet（決定想做什麼） → window（實際移動視窗）
//	                                    ↘ render（用 Sprite 的影格畫出來）
//
// 這樣每個模組只管自己的事，要改某一塊時不必動到其他檔案。
type Game struct {
	pet     *Pet        // 寵物的行為狀態
	input   *Input      // 滑鼠鍵盤輸入狀態
	sprites *Sprites    // 寵物的所有動畫
	spawner AutoSpawner // 兩隻以上時每 5 分鐘自動新增一隻

	topmostDone bool // 是否已經把視窗提升到最前面（只需做一次）
}

// newGame 建立遊戲物件與各個子模組。
func newGame(sprites *Sprites) *Game {
	// 把每個 GIF 動作的長度與移動速度告訴 Pet，
	// 讓 Pet 知道「做一次」要多久，又不必直接碰圖片
	actions := make([]IdleAction, len(sprites.idles))
	for i, a := range sprites.idles {
		actions[i] = IdleAction{Ticks: a.total * a.repeats, Speed: a.moveSpeed}
	}

	return &Game{
		pet:     newPet(actions),
		input:   newInput(),
		sprites: sprites,
	}
}

// Update 每秒被呼叫 tps 次，負責所有邏輯，不做任何繪圖。
// 回傳 ebiten.Termination 會讓主迴圈正常結束、關閉視窗。
func (g *Game) Update() error {
	// 0. 第一次 Update 時視窗已經建立好了，這時才能設定置頂（見 topmost_darwin.go）
	if !g.topmostDone {
		makeTopmost()
		g.topmostDone = true
	}

	// 0-1. 自動新增寵物的計時。放在最前面，拖曳、按住時也照常計時。
	g.spawner.Update()

	// 1. 先處理輸入：使用者要求離開就直接結束
	if g.input.Update() {
		return ebiten.Termination
	}

	// 1-1. 右鍵：跳出選單（會等使用者選完或取消才返回），再處理選到的項目。
	//      takeMenuAction 每個 tick 都呼叫，避免選單結果晚一點才送到時被漏掉。
	if g.input.RightClicked() {
		showContextMenu()
	}
	switch takeMenuAction() {
	case menuNewPet:
		spawnPet()
	case menuClosePet:
		return ebiten.Termination
	}

	// 2. 壓扁互動：
	//    - 按住左鍵、還沒開始拖曳：維持壓扁
	//    - 放開左鍵，或游標移動到開始拖曳：彈回原狀
	//    用「目前狀態」判斷而不是「剛按下／剛放開」的事件，
	//    所以長按多久都會一直維持壓扁，放開或一拖動就立刻開始彈回。
	if g.input.Pressing() && !g.input.Dragging() {
		g.pet.HoldSquash()
	} else {
		g.pet.ReleaseSquash()
	}
	// 彈回動畫每個 tick 都要推進，拖曳中也一樣（拖曳時不會呼叫下面的 pet.Update）
	g.pet.UpdateSquash()

	// 3. 左鍵按住中（不論是在壓扁還是拖曳），寵物完全暫停：
	//    不走路、不切換行為，動畫也停在當下那一格。
	//    按下時就先停住，是因為寵物如果還在移動，視窗會從游標底下滑走，
	//    一個稍慢的點擊就可能被誤判成拖曳。
	if g.input.Pressing() {
		return nil
	}

	// 4. 讓寵物決定這個 tick 想往哪移動多少，再交給 window 實際移動視窗。
	//    如果撞到螢幕邊緣，回頭通知寵物反彈。
	if dx, dy := g.pet.Update(); dx != 0 || dy != 0 {
		if hitX, hitY := moveWithin(dx, dy); hitX || hitY {
			g.pet.Bounce(hitX, hitY)
		}
	}
	return nil
}

// Draw 在每次畫面刷新時被呼叫，只負責繪圖，不應修改任何狀態。
// Ebitengine 預設每幀會先清空畫面，所以這裡從透明背景開始畫。
func (g *Game) Draw(screen *ebiten.Image) {
	drawPet(screen, g.pet, g.sprites)
}

// Layout 回傳畫布的邏輯尺寸。
// 固定回傳 winSize，讓繪圖座標永遠是 0～winSize，與視窗實際大小無關。
func (g *Game) Layout(_, _ int) (int, int) { return winSize, winSize }

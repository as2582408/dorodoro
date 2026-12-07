package main

import (
	"math"
	"math/rand"
)

const (
	// walkSpeed 是走路時每個 tick 移動的邏輯像素，可以是小數。
	// 0.4 × 60 tps ≈ 每秒 24 像素，慢慢地往前爬。
	// 斜向移動時會自動換算，讓實際速度和直線一樣（見 Update）。
	walkSpeed = 0.4

	// walkFrameTicks 是走路動畫每一格停留的 tick 數。
	// 原始 GIF 每格只有 30ms，太急促；這裡放慢成 8 tick（約 0.13 秒），
	// 8 格動畫約 1 秒爬一輪，和慢速移動比較搭。
	walkFrameTicks = 8

	// breathCycleTicks 是呼吸一次（吸氣＋吐氣）的 tick 數，約 2 秒。
	// 停止時選到呼吸，就剛好呼吸一次後回到走路。
	breathCycleTicks = tps * 2

	// squashTicks 是放開壓扁後「彈回」動畫的長度，0.5 秒。
	// 彈回期間寵物仍停下所有行為，播完後接著做原本的事。
	squashTicks = tps / 2
)

// directions 是寵物可以移動的 8 個方向，每個元素是 (x, y) 的單位分量：
// x：1 向右、-1 向左；y：1 向下、-1 向上（螢幕座標 y 軸朝下）。
var directions = [8][2]int{
	{1, 0}, {1, 1}, {0, 1}, {-1, 1}, // 右、右下、下、左下
	{-1, 0}, {-1, -1}, {0, -1}, {1, -1}, // 左、左上、上、右上
}

// petState 表示寵物目前的主要行為。
type petState int

const (
	stateWalk petState = iota // 走路：朝 (dirX, dirY) 方向慢慢爬，並播放爬行動畫
	stateIdle                 // 停止：做一次隨機挑選的動作，做完就回到走路
)

// IdleAction 描述一個停止時的動作。
type IdleAction struct {
	Ticks int     // 這個動作總共持續多少 tick，時間到就回到走路
	Speed float64 // 動作期間沿目前方向移動的速度（每 tick 像素），0 表示原地
}

// Pet 是寵物的行為狀態機。
//
// 行為循環：走路（隨機 3～7 秒，隨機 8 個方向之一）→ 停下做動作 → 走路 → ……
// 停下時 GIF 動作各自連續做幾次（次數在 sprite.go 設定），呼吸則是一次。
//
// 設計原則：Pet 只決定「想做什麼」（例如這個 tick 想往右下走 1 像素、現在要播哪個動作），
// 完全不呼叫任何視窗 API，也不碰圖片。實際移動視窗交給 window.go，畫面交給 render.go。
//
// 所有時間都用 tick 計算（1 tick = 1/tps 秒）。
type Pet struct {
	state     petState // 目前行為
	stateLeft int      // 目前行為還剩幾個 tick，歸零時切換到下一個行為

	dirX, dirY int // 移動方向，各為 -1、0、1（見 directions）

	// facing 是畫面上角色面向的方向：1 向右、-1 向左。
	// 圖片只有左右兩種面向，所以往正上／正下走時沿用上一次的左右面向。
	facing int

	// 停止時可選的動作。前面是各個 GIF 動作（順序和 Sprites.idles 相同），
	// 最後一個固定是呼吸（停在走路圖第一格，身體輕輕上下伸縮）。
	actions    []IdleAction
	idleAction int // 目前停止時的動作編號（actions 的索引）

	animTicks int // 目前這段動畫已播放的 tick 數，每次切換行為都歸零

	// 壓扁互動分兩個階段：
	//   squashHeld：滑鼠按住中，維持壓得最扁的樣子
	//   squashLeft：放開（或開始拖曳）後，彈回動畫還剩幾個 tick
	// 任一階段進行中，原本的行為（走路、動作）都會暫停，不會切換狀態也不會移動。
	squashHeld bool
	squashLeft int

	// 還沒移動出去的小數像素（視窗位置只能是整數），x、y 分開累積
	fracX, fracY float64
}

// newPet 建立寵物，預設面向左邊（和走路圖的方向一致），一開始先走路。
// gifActions 是各個 GIF 動作的設定（Ticks 已經包含重複次數），
// 呼吸則自動加在最後（只做一次）。
func newPet(gifActions []IdleAction) *Pet {
	actions := append(gifActions, IdleAction{Ticks: breathCycleTicks})

	p := &Pet{facing: -1, dirX: -1, actions: actions}
	p.startWalk()
	return p
}

// Update 推進一個 tick，回傳這個 tick 想移動的整數像素 (dx, dy)。
// (0, 0) 表示不動；dx 正數往右、dy 正數往下。
func (p *Pet) Update() (dx, dy int) {
	// 壓扁或彈回中：原本的行為暫停（動畫停在當下那一格）。
	// 彈回的倒數由 UpdateSquash 負責，這裡不處理。
	if p.squashHeld || p.squashLeft > 0 {
		return 0, 0
	}

	p.animTicks++

	// 目前行為時間到了就切換：走完就停下做動作，動作做完就繼續走
	p.stateLeft--
	if p.stateLeft <= 0 {
		if p.state == stateWalk {
			p.startIdle()
		} else {
			p.startWalk()
		}
	}

	speed := walkSpeed
	if p.state == stateIdle {
		speed = p.actions[p.idleAction].Speed
	}
	if speed == 0 {
		return 0, 0
	}

	// 斜向時 x、y 都在動，如果各走 speed，實際距離會是 speed×√2（變快約 41%）。
	// 所以斜向時每個分量乘上 1/√2，讓 8 個方向的實際速度都一樣。
	if p.dirX != 0 && p.dirY != 0 {
		speed /= math.Sqrt2
	}

	// 速度小於 1 像素時，把小數部分累積起來，滿 1 像素才真的移動。
	// 例如速度 0.4：大約每 2～3 個 tick 移動 1 像素，平均下來就是 0.4。
	p.fracX += float64(p.dirX) * speed
	p.fracY += float64(p.dirY) * speed
	dx, dy = int(p.fracX), int(p.fracY) // int() 會往 0 截斷，正負方向都適用
	p.fracX -= float64(dx)
	p.fracY -= float64(dy)
	return dx, dy
}

// Bounce 在撞到螢幕邊緣時由 Game 呼叫：
// 撞到左右邊就把水平方向反過來，撞到上下邊就把垂直方向反過來，
// 像撞球碰到桌邊一樣反彈。撞到角落時兩個方向都會反過來。
func (p *Pet) Bounce(hitX, hitY bool) {
	if hitX {
		p.dirX = -p.dirX
		p.fracX = 0 // 清掉舊方向累積的小數，避免反彈後先往回退一步
	}
	if hitY {
		p.dirY = -p.dirY
		p.fracY = 0
	}
	p.updateFacing()
}

// HoldSquash 讓寵物維持壓扁，滑鼠按住（還沒開始拖曳）時由 Game 每個 tick 呼叫。
// 如果正在彈回途中又被按住，會直接回到最扁的樣子。
func (p *Pet) HoldSquash() {
	p.squashHeld = true
	p.squashLeft = 0
}

// ReleaseSquash 結束按住，開始彈回動畫；放開滑鼠或開始拖曳時由 Game 呼叫。
// 沒有在按住時呼叫不會有任何效果，所以 Game 可以每個 tick 放心呼叫。
func (p *Pet) ReleaseSquash() {
	if !p.squashHeld {
		return
	}
	p.squashHeld = false
	p.squashLeft = squashTicks
}

// UpdateSquash 推進彈回動畫一個 tick。
// 和 Update 分開，是因為拖曳中 Game 不會呼叫 Update，但彈回動畫仍要繼續播。
func (p *Pet) UpdateSquash() {
	if p.squashLeft > 0 {
		p.squashLeft--
	}
}

// SquashProgress 回傳壓扁互動的進度：0 表示壓得最扁（按住中，或剛放開），
// 接近 1 表示快彈回原狀。第二個回傳值為 false 表示目前沒有壓扁也沒有在彈回。
func (p *Pet) SquashProgress() (float64, bool) {
	if p.squashHeld {
		return 0, true
	}
	if p.squashLeft <= 0 {
		return 0, false
	}
	return float64(squashTicks-p.squashLeft) / squashTicks, true
}

// Walking 回傳是否正在走路。
func (p *Pet) Walking() bool { return p.state == stateWalk }

// Facing 回傳角色在畫面上面向的方向：1 向右、-1 向左。
func (p *Pet) Facing() int { return p.facing }

// Breathing 回傳是否正停在原地呼吸（呼吸固定是 actions 的最後一個）。
func (p *Pet) Breathing() bool {
	return p.state == stateIdle && p.idleAction == len(p.actions)-1
}

// IdleAction 回傳停止時正在播放第幾個 GIF 動作，
// 只有在 Walking() 和 Breathing() 都是 false 時有意義。
func (p *Pet) IdleAction() int { return p.idleAction }

// AnimTicks 回傳目前這段動畫已播放的 tick 數，render.go 用它決定要畫哪一格。
// 拖曳時 Game 不會呼叫 Update，所以這個值不變，動畫會停在當下那一格。
func (p *Pet) AnimTicks() int { return p.animTicks }

// startWalk 開始走路 3～7 秒，並從 8 個方向中隨機挑一個。
// Go 1.20 起 math/rand 會自動以隨機種子初始化，不需要手動 Seed。
func (p *Pet) startWalk() {
	p.state = stateWalk
	p.stateLeft = tps * (3 + rand.Intn(5))
	p.animTicks = 0

	d := directions[rand.Intn(len(directions))]
	p.dirX, p.dirY = d[0], d[1]
	p.fracX, p.fracY = 0, 0
	p.updateFacing()
}

// startIdle 停下來，從所有動作中平均隨機挑一個。
// 持續時間剛好是動畫的整數輪，所以做完時停在第一格，接著回到走路。
// 會移動的動作（例如 idle2）沿用走路時的方向繼續往前。
func (p *Pet) startIdle() {
	p.state = stateIdle
	p.idleAction = rand.Intn(len(p.actions))
	p.stateLeft = p.actions[p.idleAction].Ticks
	p.animTicks = 0
}

// updateFacing 依水平方向更新面向；正上／正下時保留原本的面向。
func (p *Pet) updateFacing() {
	if p.dirX != 0 {
		p.facing = p.dirX
	}
}

package main

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// 這個檔案負責把寵物目前的動畫影格畫到畫面上。
// 繪圖座標與 Layout 一致：(0,0) 是左上角，(winSize, winSize) 是右下角。

const (
	// 每段動畫都等比例縮放到能放進這個範圍（邏輯像素）。
	// 比視窗小一圈，左右留空間給壓扁時變寬的身體，才不會被視窗邊緣切掉。
	spriteBoxW = 152
	spriteBoxH = 156

	// spriteBottomMargin 是寵物底部距離視窗底部的距離。
	spriteBottomMargin = 4

	// breathAmount 是呼吸時身體高度起伏的比例（±3%）。
	// 呼吸一次的長度由 pet.go 的 breathCycleTicks 決定。
	breathAmount = 0.03

	// squashAmount 是按住時壓扁的程度：0.5 表示高度壓到原本的 50%。
	// 0.5 時最寬約 152 × 1.25 = 190、彈回時最高約 156 × 1.23 ≈ 192，
	// 視窗 winSize = 200 剛好容得下；再調大的話要一起放大 winSize，否則會被切掉。
	squashAmount = 0.5

	// squashWiden 是壓扁時寬度變化與高度變化的比例。
	// 高度少 50% 時寬度多 50% × 0.5 = 25%，看起來像有彈性的軟糖被壓扁往兩邊擠。
	squashWiden = 0.5
)

// drawPet 依寵物狀態挑出動畫與影格並畫出來。
//
//   - 走路：播放爬行動畫
//   - 呼吸：停在走路圖的第一格，身體高度輕輕起伏，腳底固定，嘴巴跟著一張一合
//   - 其他停止動作：播放 Pet 隨機挑選的 GIF 動作（播一輪）
//   - 被拖曳：Pet 的動畫時間不前進，所以會停在當下那一格（呼吸也會暫停）
//   - 被單擊：在目前的畫面上疊加壓扁 → 彈回的伸縮效果
func drawPet(screen *ebiten.Image, p *Pet, s *Sprites) {
	var anim *Animation
	var frame *ebiten.Image
	breath := 1.0 // 垂直方向的額外縮放倍率，1 表示不變
	var mouth *ebiten.Image
	sx, sy := squashScale(p)

	switch {
	case p.Walking():
		anim = s.walk
		frame = anim.FrameAt(p.AnimTicks())
	case p.Breathing():
		anim = s.walk
		frame = anim.frames[0]
		// sin 在 -1～1 之間平滑變化：吸氣時身體變高、吐氣時變矮。
		// 相位剛好在 breathCycleTicks 內走完 0～2π，所以正好呼吸一次，
		// 開始與結束都是原本的身高，切回走路時不會突然跳一下。
		phase := 2 * math.Pi * float64(p.AnimTicks()) / breathCycleTicks
		breath = 1 + breathAmount*math.Sin(phase)
		// 嘴巴開合：(1-cos)/2 從 0 平滑升到 1 再回到 0 是張合一次，
		// 相位乘上 mouthRepeats，呼吸一次的時間內就張合 mouthRepeats 次。
		// 因為是整數次，開始與結束都是閉著的，和原圖的嘴銜接。
		if s.mouth != nil {
			mouth = s.mouth.ImageAt((1 - math.Cos(phase*mouthRepeats)) / 2)
		}
	default:
		anim = s.idles[p.IdleAction()]
		frame = anim.FrameAt(p.AnimTicks())
	}

	// 每段動畫各自等比例縮放，塞進 spriteBoxW × spriteBoxH 的範圍內。
	// 三個 GIF 裁切後大小不同，但角色本身的比例差不多，這樣縮放後看起來大小一致。
	scale := min(
		float64(spriteBoxW)/float64(anim.w),
		float64(spriteBoxH)/float64(anim.h),
	)
	// 最終的水平、垂直縮放：基本縮放 × 壓扁效果（× 呼吸，只影響垂直）
	scaleX := scale * sx
	scaleY := scale * sy * breath

	op := &ebiten.DrawImageOptions{}
	// 線性濾波：縮小時邊緣比較平滑，不會有明顯鋸齒
	op.Filter = ebiten.FilterLinear

	// GeoM 的變換是「依呼叫順序」套用在原圖上：
	// 1. 角色在原圖的面向和行進方向相反時，水平翻轉（以圖片中線為軸）
	if (p.Facing() > 0) == anim.facesLeft {
		op.GeoM.Scale(-1, 1)
		op.GeoM.Translate(float64(anim.w), 0)
	}
	// 2. 縮放
	op.GeoM.Scale(scaleX, scaleY)
	// 3. 移到視窗水平置中、底部貼齊的位置。
	//    用縮放後的實際寬高計算，所以呼吸、壓扁時腳底固定、左右對稱地變形。
	drawW := float64(anim.w) * scaleX
	drawH := float64(anim.h) * scaleY
	op.GeoM.Translate((winSize-drawW)/2, winSize-spriteBottomMargin-drawH)

	screen.DrawImage(frame, op)

	// 4. 呼吸時把嘴巴圖疊在身體上：先移到嘴巴在影格中的位置，
	//    再套用和身體完全相同的翻轉、縮放、位移，所以會精準貼在臉上一起變形。
	if mouth != nil {
		mop := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		mop.GeoM.Translate(s.mouth.x, s.mouth.y)
		mop.GeoM.Concat(op.GeoM)
		screen.DrawImage(mouth, mop)
	}
}

// squashScale 依壓扁進度回傳水平、垂直的額外縮放倍率；沒在壓扁時回傳 (1, 1)。
//
// 變形量 s 用「衰減的餘弦波」計算：s = squashAmount × cos(3πt) × (1-t)²，
// 其中 t 是進度（0～1）。
//   - t = 0：cos = 1，壓到最扁（點下去的瞬間）
//   - t ≈ 1/3：cos = -1，反彈成比原本高一點的「拉長」
//   - t ≈ 2/3：再輕輕壓扁一次
//   - t = 1：(1-t)² = 0，完全回到原狀，接回原本的動作時不會跳一下
//
// (1-t)² 讓每次晃動越來越小，看起來像果凍彈一彈後停下來。
func squashScale(p *Pet) (sx, sy float64) {
	t, ok := p.SquashProgress()
	if !ok {
		return 1, 1
	}
	s := squashAmount * math.Cos(3*math.Pi*t) * (1 - t) * (1 - t)
	// s > 0 時變矮變寬（壓扁），s < 0 時變高變窄（拉長）
	return 1 + s*squashWiden, 1 - s
}

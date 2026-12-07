package main

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// 這個檔案負責「呼吸時嘴巴開合」的效果。
//
// 呼吸時畫面停在走路圖的第一格，原圖的嘴巴是閉著的小「ω」。
// 做法是在身體上面再疊一張嘴巴圖：
//  1. 先用膚色把原本的嘴巴蓋掉
//  2. 上面畫一條「ω」形的嘴唇線
//  3. 下面掛一個粉紅色、黑框的橢圓當作張開的嘴，張越大橢圓越高
//
// 不同張開程度的嘴巴圖在啟動時就先畫好（mouthLevels 張），
// 繪製時依呼吸進度挑一張，用和身體完全相同的縮放、翻轉疊上去，
// 所以呼吸起伏、壓扁、左右翻轉時嘴巴都會跟著身體走。

const (
	// mouthHintX、mouthHintY 是原始 walk.gif（200×200）第一格中嘴巴的大概位置。
	// 啟動時會在這附近找「小塊的深色線條」當作嘴巴，所以不必非常精準；
	// 如果找錯或找不到（終端機會印出訊息），調整這兩個數字即可。
	// 原圖的嘴巴是 x 52～69、y 124～130 的小 ω，中心約在 (60, 127)。
	mouthHintX = 60
	mouthHintY = 127

	// mouthSearchRadius 是從 hint 往外找嘴巴的最大距離（原圖像素）。
	mouthSearchRadius = 15

	// mouthRepeats 是呼吸一次（breathCycleTicks，約 2 秒）的時間內嘴巴張合幾次。
	// 3 次 → 每次約 0.67 秒。必須是整數，呼吸結束時嘴巴才會剛好閉上。
	mouthRepeats = 3

	// mouthLevels 是預先畫好的張嘴程度數量（含閉嘴）。越多越平滑，但嘴巴很小，8 張就夠了。
	mouthLevels = 8

	// mouthOpenRatio 是嘴巴張到最大時，開口高度相對於嘴巴寬度的比例。
	// 嘴寬約 18 像素，0.6 → 最多張開約 11 像素。
	mouthOpenRatio = 0.6

	// mouthLineWidth 是嘴唇線與開口外框的粗細（原圖像素），和原圖約 2 像素的線條差不多粗。
	mouthLineWidth = 1.8

	// mouthSupersample 是每個像素在每個方向取樣幾次，用來做抗鋸齒（4 → 每像素 16 個樣本）。
	mouthSupersample = 4
)

var (
	// mouthInsideColor 是張開的嘴巴裡面的顏色（參考範例圖的粉紅色）
	mouthInsideColor = color.RGBA{214, 140, 140, 255}
	// mouthLineColor 是嘴唇線與外框的顏色
	mouthLineColor = color.RGBA{20, 16, 20, 255}
	// mouthSkinFallback 是取不到膚色時使用的預設膚色
	mouthSkinFallback = color.RGBA{255, 242, 236, 255}
)

// Mouth 是預先畫好的各種張嘴程度的嘴巴圖。
type Mouth struct {
	// x, y 是嘴巴圖左上角在「裁切後的走路影格」中的位置（影格像素）
	x, y float64
	// images[i] 是張開程度 i/(mouthLevels-1) 的嘴巴圖；images[0] 是閉嘴，為 nil（直接顯示原圖的嘴）
	images []*ebiten.Image
}

// ImageAt 依張開程度（0～1）回傳要疊上去的嘴巴圖；閉嘴時回傳 nil，表示不用疊。
func (m *Mouth) ImageAt(open float64) *ebiten.Image {
	i := int(math.Round(open * float64(mouthLevels-1)))
	return m.images[min(max(i, 0), mouthLevels-1)]
}

// loadMouth 在走路圖第一格找出嘴巴，並畫好各種張嘴程度的嘴巴圖。
func loadMouth() (*Mouth, error) {
	frames, _, origin, err := processGIF(walkGIF)
	if err != nil {
		return nil, fmt.Errorf("walk.gif：%w", err)
	}
	f := frames[0]

	// 原圖座標 → 裁切後的影格座標
	hint := image.Pt(mouthHintX, mouthHintY).Sub(origin)
	box, ok := findMouth(f, hint)
	if !ok {
		return nil, fmt.Errorf("在 walk.gif 的 (%d, %d) 附近找不到嘴巴，請調整 mouth.go 的 mouthHintX／mouthHintY", mouthHintX, mouthHintY)
	}
	skin := sampleSkin(f, box)

	// 嘴巴的幾何形狀（影格像素座標）
	g := mouthGeometry{
		cx:    float64(box.Min.X+box.Max.X) / 2,
		top:   float64(box.Min.Y) + 0.5,
		halfW: float64(box.Dx())/2 + 0.5,
		box:   box,
	}
	g.arcR = g.halfW / 2
	g.maxOpen = float64(box.Dx()) * mouthOpenRatio

	// 嘴巴圖的範圍：要蓋得住原本的嘴、ω 線，以及張到最大的開口，四周再留一點邊
	const pad = 3
	area := image.Rect(
		int(math.Floor(g.cx-g.halfW))-pad,
		box.Min.Y-pad,
		int(math.Ceil(g.cx+g.halfW))+pad,
		int(math.Ceil(g.openTop()+g.maxOpen))+pad,
	)

	m := &Mouth{x: float64(area.Min.X), y: float64(area.Min.Y), images: make([]*ebiten.Image, mouthLevels)}
	for i := 1; i < mouthLevels; i++ {
		open := float64(i) / float64(mouthLevels-1)
		m.images[i] = ebiten.NewImageFromImage(g.render(area, open, skin))
	}
	return m, nil
}

// findMouth 在 hint 附近找嘴巴：把深色像素分成一塊一塊相連的區域，
// 挑出「夠小」（眼睛、頭髮輪廓都比較大）而且離 hint 最近的那一塊，回傳它的外框。
func findMouth(img *image.RGBA, hint image.Point) (image.Rectangle, bool) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	isDark := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.A > 200 && max(c.R, c.G, c.B) < 110
	}

	visited := make([]bool, w*h)
	best, bestDist := image.Rectangle{}, math.MaxFloat64
	// 只從 hint 附近的像素開始找，但每一塊會完整展開，才能判斷它的大小
	for sy := max(0, hint.Y-mouthSearchRadius); sy < min(h, hint.Y+mouthSearchRadius); sy++ {
		for sx := max(0, hint.X-mouthSearchRadius); sx < min(w, hint.X+mouthSearchRadius); sx++ {
			if visited[sy*w+sx] || !isDark(sx, sy) {
				continue
			}
			// 廣度優先搜尋，展開這一塊相連（含斜角）的深色像素
			r := image.Rect(sx, sy, sx+1, sy+1)
			queue := []image.Point{{sx, sy}}
			visited[sy*w+sx] = true
			for len(queue) > 0 {
				p := queue[0]
				queue = queue[1:]
				r = r.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						x, y := p.X+dx, p.Y+dy
						if x < 0 || y < 0 || x >= w || y >= h || visited[y*w+x] || !isDark(x, y) {
							continue
						}
						visited[y*w+x] = true
						queue = append(queue, image.Pt(x, y))
					}
				}
			}
			// 嘴巴是一小塊扁扁的線條
			if r.Dx() < 3 || r.Dx() > 22 || r.Dy() < 2 || r.Dy() > 12 {
				continue
			}
			cx := float64(r.Min.X+r.Max.X)/2 - float64(hint.X)
			cy := float64(r.Min.Y+r.Max.Y)/2 - float64(hint.Y)
			if d := math.Hypot(cx, cy); d < bestDist && d <= mouthSearchRadius {
				best, bestDist = r, d
			}
		}
	}
	return best, bestDist <= mouthSearchRadius
}

// sampleSkin 取嘴巴周圍一圈淺色像素的平均顏色，當作蓋掉原本嘴巴用的膚色。
func sampleSkin(img *image.RGBA, box image.Rectangle) color.RGBA {
	inner := box.Inset(-1)
	outer := box.Inset(-3).Intersect(img.Bounds())
	var r, g, b, n int
	for y := outer.Min.Y; y < outer.Max.Y; y++ {
		for x := outer.Min.X; x < outer.Max.X; x++ {
			if image.Pt(x, y).In(inner) {
				continue
			}
			c := img.RGBAAt(x, y)
			if c.A != 255 || min(c.R, c.G, c.B) < 180 {
				continue // 透明、線條或深色的地方不算
			}
			r, g, b, n = r+int(c.R), g+int(c.G), b+int(c.B), n+1
		}
	}
	if n == 0 {
		return mouthSkinFallback
	}
	return color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255}
}

// mouthGeometry 描述嘴巴的形狀，座標都是影格像素。
//
//	╲_╱╲_╱      ← ω 嘴唇線：兩個下半圓，半徑 arcR，上緣在 top
//	 (  )       ← 開口：粉紅橢圓，上緣在 openTop，高度依張開程度變化
//	  ‾‾
type mouthGeometry struct {
	cx, top float64         // 嘴巴中心的 x、ω 線上緣的 y
	halfW   float64         // 嘴巴半寬
	arcR    float64         // ω 每個半圓的半徑
	maxOpen float64         // 開口最大高度
	box     image.Rectangle // 原本嘴巴的外框（要用膚色蓋掉的範圍）
}

// openTop 是開口橢圓的上緣：從 ω 中間的尖角稍微往下，讓開口像是掛在嘴唇線下面。
func (g mouthGeometry) openTop() float64 { return g.top + g.arcR*0.6 }

// render 畫出張開程度為 open（0～1）的嘴巴圖，範圍是 area（影格座標）。
// 每個像素取 mouthSupersample² 個樣本平均，邊緣才會平滑。
func (g mouthGeometry) render(area image.Rectangle, open float64, skin color.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	const ss = mouthSupersample
	for py := 0; py < area.Dy(); py++ {
		for px := 0; px < area.Dx(); px++ {
			var r, gg, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(area.Min.X+px) + (float64(sx)+0.5)/ss
					y := float64(area.Min.Y+py) + (float64(sy)+0.5)/ss
					if c, ok := g.colorAt(x, y, open, skin); ok {
						r, gg, b, a = r+float64(c.R), gg+float64(c.G), b+float64(c.B), a+255
					}
				}
			}
			// image.RGBA 是預乘 alpha：沒被任何形狀蓋到的樣本當作透明（0,0,0,0）
			const n = ss * ss
			out.SetRGBA(px, py, color.RGBA{uint8(r / n), uint8(gg / n), uint8(b / n), uint8(a / n)})
		}
	}
	return out
}

// colorAt 回傳 (x, y) 這一點的顏色；不在任何形狀上時 ok 為 false（透明）。
// 由上層往下判斷：ω 線 → 開口外框 → 開口內部 → 蓋掉原嘴巴的膚色。
func (g mouthGeometry) colorAt(x, y, open float64, skin color.RGBA) (c color.RGBA, ok bool) {
	const half = mouthLineWidth / 2

	// ω 嘴唇線：左右兩個下半圓
	if y >= g.top {
		for _, ax := range []float64{g.cx - g.arcR, g.cx + g.arcR} {
			if math.Abs(math.Hypot(x-ax, y-g.top)-g.arcR) <= half {
				return mouthLineColor, true
			}
		}
	}

	// 開口：粉紅橢圓加黑框
	if h := g.maxOpen * open; h > 0 {
		rx := g.halfW * 0.6
		ry := h / 2
		d := ellipseDistance(x-g.cx, y-(g.openTop()+ry), rx, ry)
		if math.Abs(d) <= half {
			return mouthLineColor, true
		}
		if d < 0 {
			return mouthInsideColor, true
		}
	}

	// 膚色補丁：比原本的嘴巴大一點點，確保原圖的嘴完全被蓋住
	pr := float64(g.box.Dx())/2 + 1.5
	pry := float64(g.box.Dy())/2 + 1.5
	pcy := float64(g.box.Min.Y+g.box.Max.Y) / 2
	if ellipseDistance(x-g.cx, y-pcy, pr, pry) <= 0 {
		return skin, true
	}
	return color.RGBA{}, false
}

// ellipseDistance 回傳點 (dx, dy) 到「中心在原點、半徑 rx、ry 的橢圓」邊界的近似距離：
// 負數在橢圓內、正數在橢圓外，數值約等於像素距離（用 f/|∇f| 近似）。
func ellipseDistance(dx, dy, rx, ry float64) float64 {
	f := dx*dx/(rx*rx) + dy*dy/(ry*ry) - 1
	gx, gy := 2*dx/(rx*rx), 2*dy/(ry*ry)
	gl := math.Hypot(gx, gy)
	if gl == 0 {
		return -min(rx, ry) // 剛好在中心
	}
	return f / gl
}

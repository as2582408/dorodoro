package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
)

// 這個檔案負責載入寵物的動畫圖檔（assets/*.gif），並整理成可以直接繪製的影格。
//
// 目前有三個動畫：
//
//	walk.gif   走路時的爬行動畫
//	idle1.gif  停止時的動作 1（揮手）
//	idle2.gif  停止時的動作 2（提著購物袋踏步）
//
// 原始 GIF 有兩個問題需要先處理：
//  1. 背景是「不透明的白色」，直接貼到透明視窗上會變成一個白色方塊。
//     而寵物的身體本身也是白色，不能單純把所有白色都去掉。
//  2. GIF 的影格是「差分」儲存：第 2 格之後只存有變化的區域，
//     必須依序疊加到畫布上，才能得到每一格的完整畫面。
//
// 處理流程：疊加出完整影格 → 去除外圍白色背景 → 柔化邊緣 → 裁掉四周空白 → 轉成 ebiten.Image。

// 以下圖檔在編譯時嵌入執行檔，執行時不需要另外帶著 assets 資料夾。
var (
	//go:embed assets/walk.gif
	walkGIF []byte
	//go:embed assets/idle1.gif
	idle1GIF []byte
	//go:embed assets/idle2.gif
	idle2GIF []byte
)

const (
	// bgWhiteThreshold：RGB 三個值都大於等於這個數字，才視為「背景白」。
	// 太低會把淺色的頭髮、陰影也吃掉；太高會留下一圈灰白雜邊。
	bgWhiteThreshold = 235

	// edgeGrayTolerance：邊緣像素 RGB 最大值與最小值的差距小於這個數字，才視為「灰色」。
	// 只有灰色的抗鋸齒像素（黑色輪廓線與白背景混出來的）才做柔化，避免把粉紅頭髮變色。
	edgeGrayTolerance = 30

	// 停止時每個 GIF 動作連續做幾次才回到走路。動畫本來就會循環播放，
	// 拉長持續時間就等於多做幾次。GIF 本身很短，只做一次會一閃而過。
	//   idle1（揮手）     ：一輪約 0.33 秒 × 3 次 ≈ 1 秒
	//   idle2（購物袋踏步）：一輪 0.6 秒（36 tick）× 5 次 = 3 秒
	idle1Repeats = 3
	idle2Repeats = 5

	// idle2MoveSpeed 是 idle2 播放時往前移動的速度，每 tick 像素。
	// 0.5 × 36 tick ≈ 每輪往前挪 18 像素，做 5 次約 90 像素。
	idle2MoveSpeed = 0.5
)

// Animation 是一段處理好的動畫。
type Animation struct {
	frames []*ebiten.Image // 每一格動畫，全部已裁成相同大小
	delays []int           // 每一格停留的 tick 數，和 frames 一一對應
	total  int             // 播完一輪的總 tick 數（delays 的總和）
	w, h   int             // 影格寬高（裁切後）

	// facesLeft 表示原圖中角色面向左邊。
	// 繪製時會依寵物的行進方向決定要不要水平翻轉（見 render.go）。
	facesLeft bool

	// moveSpeed 是停止動作播放時，順便往面向方向移動的速度（每 tick 像素）。
	// 0 表示原地播放；只對停止時的動作有意義，走路速度由 pet.go 的 walkSpeed 決定。
	moveSpeed float64

	// repeats 是停止動作連續播放幾輪才回到走路，只對停止時的動作有意義。
	repeats int
}

// FrameAt 回傳動畫播放了 ticks 個 tick 之後，應該顯示的影格。
// 動畫會無限循環：超過一輪就從頭開始。
func (a *Animation) FrameAt(ticks int) *ebiten.Image {
	t := ticks % a.total
	for i, d := range a.delays {
		if t < d {
			return a.frames[i]
		}
		t -= d
	}
	return a.frames[len(a.frames)-1] // 理論上不會走到這裡
}

// Sprites 是寵物所有的動畫。
type Sprites struct {
	walk  *Animation   // 走路
	idles []*Animation // 停止時隨機挑一個播放的動作
	mouth *Mouth       // 呼吸時開合的嘴巴（疊在走路第一格上）；找不到嘴巴時為 nil
}

// loadSprites 解碼所有嵌入的 GIF。
// 在 RunGame 之前呼叫即可；Ebitengine 允許在主迴圈啟動前建立圖片。
func loadSprites() (*Sprites, error) {
	// 走路動畫不用 GIF 原本的速度（每格 30ms 太急促），改用 walkFrameTicks 放慢
	walk, err := loadAnimation("walk.gif", walkGIF, true, walkFrameTicks)
	if err != nil {
		return nil, err
	}
	// 停止時的動作照 GIF 原本的速度播放（傳 0 表示不覆寫）
	idle1, err := loadAnimation("idle1.gif", idle1GIF, false, 0)
	if err != nil {
		return nil, err
	}
	idle2, err := loadAnimation("idle2.gif", idle2GIF, true, 0)
	if err != nil {
		return nil, err
	}
	idle1.repeats = idle1Repeats
	idle2.repeats = idle2Repeats
	// 提購物袋踏步時一邊往前挪一點
	idle2.moveSpeed = idle2MoveSpeed

	// 嘴巴只是錦上添花：找不到的話印出原因，寵物照樣能跑，只是呼吸時嘴巴不會動
	mouth, err := loadMouth()
	if err != nil {
		log.Println("嘴巴開合停用：", err)
	}
	return &Sprites{walk: walk, idles: []*Animation{idle1, idle2}, mouth: mouth}, nil
}

// loadAnimation 把一個 GIF 轉成 Animation。
//   - name：只用在錯誤訊息，方便知道是哪個檔案出問題
//   - facesLeft：原圖角色是否面向左邊
//   - frameTicks：大於 0 時，每一格都改用這個停留時間；等於 0 時使用 GIF 自帶的速度
func loadAnimation(name string, data []byte, facesLeft bool, frameTicks int) (*Animation, error) {
	frames, delays, _, err := processGIF(data)
	if err != nil {
		return nil, fmt.Errorf("%s：%w", name, err)
	}

	a := &Animation{
		w:         frames[0].Bounds().Dx(),
		h:         frames[0].Bounds().Dy(),
		facesLeft: facesLeft,
	}
	for i, f := range frames {
		a.frames = append(a.frames, ebiten.NewImageFromImage(f))

		// GIF 的延遲單位是 1/100 秒，換算成 tick 並四捨五入，至少 1 tick
		d := frameTicks
		if d <= 0 {
			d = max(1, (delays[i]*tps+50)/100)
		}
		a.delays = append(a.delays, d)
		a.total += d
	}
	return a, nil
}

// processGIF 把 GIF 資料轉成去背、裁切好的完整影格，並回傳每格的延遲（單位 1/100 秒）。
// 只用標準函式庫的 image 套件，不依賴 Ebitengine。
// origin 是裁切範圍的左上角在原圖中的位置，用來把原圖座標換算成裁切後的座標（見 mouth.go）。
func processGIF(data []byte) (frames []*image.RGBA, delays []int, origin image.Point, err error) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, nil, image.Point{}, fmt.Errorf("解碼 GIF 失敗：%w", err)
	}
	if len(g.Image) == 0 {
		return nil, nil, image.Point{}, fmt.Errorf("GIF 沒有任何影格")
	}

	// 1. 依序把每一格疊加到同一張畫布上，複製出完整影格。
	//    目前這幾個 GIF 的處置方式（disposal）都是「保留上一格」，所以直接疊加即可。
	canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	for _, pal := range g.Image {
		draw.Draw(canvas, pal.Bounds(), pal, pal.Bounds().Min, draw.Over)
		f := image.NewRGBA(canvas.Bounds())
		copy(f.Pix, canvas.Pix)
		frames = append(frames, f)
	}

	// 2. 每一格去背並柔化邊緣，同時累計所有影格的可見範圍
	var union image.Rectangle
	for _, f := range frames {
		removeBackground(f)
		union = union.Union(opaqueBounds(f))
	}

	// 3. 所有影格用同一個範圍裁切，確保動畫播放時不會左右跳動
	for i, f := range frames {
		frames[i] = crop(f, union)
	}
	return frames, g.Delay, union.Min, nil
}

// removeBackground 從圖片四周邊緣開始做「洪水填充」（flood fill），
// 把和外圍相連的白色像素全部設成透明。
//
// 因為寵物的白色身體被深色輪廓線完整包住，填充會在輪廓線停下，
// 所以只會去掉外面的背景，身體內部的白色會保留。
func removeBackground(img *image.RGBA) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	removed := make([]bool, w*h) // 記錄哪些像素是背景

	// 用切片當佇列做廣度優先搜尋（BFS），比遞迴安全，不會因圖太大而堆疊溢位
	queue := make([]int, 0, w*h/4)
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		k := y*w + x
		if removed[k] || !isBackgroundWhite(img.RGBAAt(x, y)) {
			return
		}
		removed[k] = true
		queue = append(queue, k)
	}

	// 從四條邊上的每個像素開始
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	// 往上下左右擴散
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		x, y := k%w, k/w
		push(x+1, y)
		push(x-1, y)
		push(x, y+1)
		push(x, y-1)
	}

	// 背景像素設成完全透明（image.RGBA 是預乘 alpha，所以四個值都要歸零）
	for k, r := range removed {
		if r {
			copy(img.Pix[k*4:k*4+4], []uint8{0, 0, 0, 0})
		}
	}

	// 柔化邊緣：輪廓線外側的抗鋸齒像素是「黑線混白背景」的淺灰色，
	// 背景去掉後會殘留一圈灰白雜邊。這裡把這些灰色像素改成「半透明的黑」，
	// 越接近白色就越透明，讓輪廓自然融入任何桌布。
	isRemoved := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < w && y < h && removed[y*w+x]
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if removed[y*w+x] {
				continue
			}
			// 只處理緊鄰背景的像素
			if !isRemoved(x+1, y) && !isRemoved(x-1, y) && !isRemoved(x, y+1) && !isRemoved(x, y-1) {
				continue
			}
			c := img.RGBAAt(x, y)
			hi := max(c.R, c.G, c.B)
			lo := min(c.R, c.G, c.B)
			if hi-lo >= edgeGrayTolerance {
				continue // 有顏色（例如粉紅頭髮的邊），不處理
			}
			// 亮度越高 → 越透明。顏色設成黑色，預乘 alpha 下 RGB 為 0。
			brightness := (uint16(c.R) + uint16(c.G) + uint16(c.B)) / 3
			img.SetRGBA(x, y, color.RGBA{0, 0, 0, uint8(255 - brightness)})
		}
	}
}

// isBackgroundWhite 判斷像素是否夠白、可以當作背景去掉。
func isBackgroundWhite(c color.RGBA) bool {
	return c.R >= bgWhiteThreshold && c.G >= bgWhiteThreshold && c.B >= bgWhiteThreshold
}

// opaqueBounds 回傳圖片中所有非透明像素的最小外框。
func opaqueBounds(img *image.RGBA) image.Rectangle {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).A == 0 {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}
	if maxX < minX {
		return image.Rectangle{} // 整張都透明
	}
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

// crop 複製出 img 在 r 範圍內的部分，回傳的新圖片左上角為 (0,0)。
func crop(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}

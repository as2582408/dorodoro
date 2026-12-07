// 透明、無邊框、置頂的小視窗，寵物會往 8 個方向慢慢爬動、碰到螢幕邊緣反彈，
// 停下來時隨機做一個動作，可用滑鼠拖曳。
// 寵物的動畫來自 assets/*.gif，編譯時會嵌入執行檔，執行時不需要另外帶著圖檔。
//
// 操作方式：
//   - 左鍵按住：壓扁寵物；按住拖曳：移動寵物
//   - 右鍵：跳出選單，可以「新增寵物」或「關閉這隻寵物」（目前只支援 macOS）
//   - Esc：關閉這隻寵物
//   - 有兩隻以上時，每 5 分鐘會自己多一隻，最多 10 隻
//
// 檔案分工：
//
//	main.go   視窗設定與程式進入點
//	game.go   ebiten.Game 實作，每個 tick 串接各模組
//	pet.go    寵物行為狀態機（停止時隨機動作／走路），純邏輯，不碰視窗
//	input.go  滑鼠鍵盤輸入（按住、拖曳、右鍵、離開）
//	window.go 視窗位置操作（移動、邊界）
//	sprite.go 載入 GIF 動畫：去白色背景、裁切成影格
//	render.go 繪製目前的動畫影格
//	menu.go   右鍵選單的選項定義
//	menu_darwin.go    macOS 專用：原生右鍵選單
//	menu_other.go     其他平台的空實作
//	spawn.go  新增寵物：再啟動一個自己這個程式
//	registry.go  寵物名冊：讓多隻寵物（各自獨立的程式）知道總共有幾隻
//	alive_unix.go／alive_other.go  檢查某個 PID 的程式是否還活著
//	autospawn.go 兩隻以上時每 5 分鐘自動新增一隻，最多 10 隻
//	mouth.go  呼吸時嘴巴開合
//	topmost_darwin.go macOS 專用：視窗提升到最前面、出現在所有桌面
//	topmost_other.go  其他平台的空實作
//
// 底層使用 Ebitengine（github.com/hajimehoshi/ebiten/v2）。
// Ebitengine 的主迴圈會固定呼叫 Update（每秒 tps 次）處理邏輯，
// 並在每次畫面刷新時呼叫 Draw 繪圖，兩者是分開的。
package main

import (
	"flag"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	// winSize 是視窗的寬與高，單位是邏輯像素（DIP）。
	// 在 Retina 螢幕上實際像素會是兩倍，但程式內一律用邏輯像素計算。
	// 寵物本身縮放到 152×156 左右（見 render.go 的 spriteBoxW／spriteBoxH），
	// 視窗比寵物大一圈，留空間給壓扁時變寬的身體、以及彈回時拉長的頭頂。
	// squashAmount = 0.5 時最寬約 190、最高約 192（加底部邊距約 197），所以設 200。
	// 調大 squashAmount 時記得一起檢查這個值。
	winSize = 200

	// tps（ticks per second）是每秒呼叫 Update 的次數。
	// 所有「持續多久」的計時都以 tick 為單位，例如 tps*2 代表 2 秒。
	// 想降低 CPU 用量可以調小，但動畫會變得比較不流暢。
	tps = 60
)

func main() {
	// ===== 視窗外觀設定（必須在 RunGame 之前呼叫）=====

	ebiten.SetWindowSize(winSize, winSize)
	ebiten.SetWindowTitle("Desktop Pet")

	// 不要標題列與邊框，看起來才像寵物直接站在桌面上
	ebiten.SetWindowDecorated(false)

	// 視窗置頂，不會被其他視窗蓋住。
	// 在 macOS 上這只是基本的置頂，啟動後還會由 makeTopmost（topmost_darwin.go）
	// 再往上提升，讓寵物蓋過 Dock、出現在所有桌面與全螢幕 App 上。
	ebiten.SetWindowFloating(true)

	ebiten.SetTPS(tps)

	// ===== 初始位置 =====
	ebiten.SetWindowPosition(parseStartPosition())

	// ===== 載入寵物動畫 =====
	// 在開視窗前先處理好圖檔，圖檔有問題就直接結束，不會開出一個空視窗。
	sprites, err := loadSprites()
	if err != nil {
		log.Fatal(err)
	}

	// ===== 登記到寵物名冊（registry.go），結束時移除 =====
	// 用 defer：不論按 Esc、右鍵「關閉這隻寵物」，主迴圈結束後都會執行。
	// log.Fatal 或被強制結束時不會執行，留下的檔案由其他寵物讀名冊時清掉。
	registerPet()
	defer unregisterPet()

	// ===== 啟動主迴圈 =====
	// 這個呼叫會一直阻塞，直到視窗關閉或 Update 回傳錯誤。
	if err := ebiten.RunGameWithOptions(newGame(sprites), &ebiten.RunGameOptions{
		// 視窗背景透明：沒畫到的地方會直接看到後面的桌面
		ScreenTransparent: true,
		// 不在工作列顯示圖示（Windows／Linux 有效；macOS 由 makeTopmost 隱藏 Dock 圖示）
		SkipTaskbar: true,
		// 單執行緒模式：讓 Update／Draw 跑在主執行緒上。
		// macOS 的 AppKit API 只能在主執行緒呼叫，makeTopmost 需要這個設定。
		SingleThread: true,
	}); err != nil {
		// 正常關閉時 Update 回傳的是 ebiten.Termination，
		// RunGame 會把它轉成 nil，所以走到這裡代表真的出錯了。
		// log.Fatal 不會執行 defer，所以先自己移除登記。
		unregisterPet()
		log.Fatal(err)
	}
}

// parseStartPosition 決定視窗一開始的位置。
//
//   - 一般直接執行：螢幕右下角
//   - 從右鍵選單「新增寵物」啟動時：spawn.go 會帶 -x、-y 參數，出現在原本那隻旁邊
//
// 參數給的位置會被拉回螢幕範圍內，避免新寵物出現在畫面外。
// 注意這裡還在主迴圈啟動前，不能用 ebiten.WindowPosition（會 panic），
// 所以自己用螢幕大小計算，不呼叫 window.go 的 clampToMonitor。
func parseStartPosition() (x, y int) {
	px := flag.Int("x", -1, "視窗左上角的 x 座標（-1 表示使用預設位置）")
	py := flag.Int("y", -1, "視窗左上角的 y 座標（-1 表示使用預設位置）")
	flag.Parse()

	// Monitor() 在主迴圈啟動前呼叫會回傳主螢幕。
	sw, sh := ebiten.Monitor().Size()

	if *px < 0 || *py < 0 {
		// 預設：螢幕右下角。macOS 的 Size() 包含選單列與 Dock 的範圍，
		// 所以往內各留一點距離，避免一開始就被 Dock 擋住。
		return sw - winSize - 100, sh - winSize - 80
	}
	return min(*px, sw-winSize), min(*py, sh-winSize)
}

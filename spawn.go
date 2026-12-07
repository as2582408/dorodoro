package main

import (
	"log"
	"os"
	"os/exec"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

// spawnOffset 是新寵物出現的位置相對於目前寵物往右偏移的距離（邏輯像素），
// 讓兩隻不會完全疊在一起。超出螢幕的話，新寵物啟動時會自己拉回螢幕內。
const spawnOffset = winSize / 2

// spawnPet 新增一隻寵物。
//
// Ebitengine 一個程式只能有一個視窗，所以「新增寵物」的做法是：
// 再啟動一次自己這個執行檔，變成另一個獨立的程式（各自一個視窗、各自亂走）。
// 用 -x、-y 參數告訴新程式要出現在哪裡（見 main.go 的 parseStartPosition）。
//
// 每隻寵物都是獨立的程式，所以關掉其中一隻不會影響其他隻。
//
// 從右鍵選單新增時，新寵物出現在目前這隻的右邊。
func spawnPet() {
	wx, wy := ebiten.WindowPosition()
	spawnPetAt(wx+spawnOffset, wy)
}

// spawnPetAt 啟動一隻新寵物，視窗左上角在 (x, y)（超出螢幕會被拉回來）。
func spawnPetAt(x, y int) {
	exe, err := os.Executable()
	if err != nil {
		log.Println("新增寵物失敗：找不到執行檔：", err)
		return
	}

	cmd := exec.Command(exe,
		"-x", strconv.Itoa(x),
		"-y", strconv.Itoa(y),
	)
	// 新寵物的錯誤訊息也印到同一個終端機，方便除錯
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr

	if err := cmd.Start(); err != nil {
		log.Println("新增寵物失敗：", err)
		return
	}
	// 不等新寵物結束（它可能會跑很久），但在背景等待，
	// 讓它結束時作業系統能回收它的程序資源，不會留下殭屍程序。
	go cmd.Wait()
}

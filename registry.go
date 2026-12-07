package main

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// 這個檔案讓「好幾隻寵物」互相知道彼此的存在。
//
// 每隻寵物都是獨立的程式（見 spawn.go），彼此之間沒有直接溝通的管道，
// 所以用一個共用資料夾當作「名冊」：
//   - 啟動時在資料夾裡放一個以自己 PID（程序編號）命名的空檔案
//   - 結束時把它刪掉
//   - 想知道目前有幾隻，就看資料夾裡有幾個檔案
//
// 如果寵物被強制結束（例如在終端機按 Ctrl+C），檔案會留下來。
// 所以讀名冊時會順便檢查每個 PID 的程式是否還活著，死掉的就把檔案清掉。

// registryDir 是名冊資料夾。os.TempDir 在 macOS 上是每個使用者自己的暫存資料夾，
// 不同使用者的寵物不會互相干擾。
var registryDir = filepath.Join(os.TempDir(), "desktop-pet")

// registered 記錄自己是否成功登記；登記失敗時自動新增功能會停用（見 autospawn.go）。
var registered bool

// petFile 回傳某個 PID 在名冊中的檔案路徑。
func petFile(pid int) string {
	return filepath.Join(registryDir, strconv.Itoa(pid))
}

// registerPet 把自己登記到名冊。失敗只會印出訊息，寵物照常運作。
func registerPet() {
	if err := os.MkdirAll(registryDir, 0o755); err != nil {
		log.Println("登記寵物失敗：", err)
		return
	}
	if err := os.WriteFile(petFile(os.Getpid()), nil, 0o644); err != nil {
		log.Println("登記寵物失敗：", err)
		return
	}
	registered = true
}

// unregisterPet 把自己從名冊移除，在程式正常結束時呼叫。
func unregisterPet() {
	if registered {
		os.Remove(petFile(os.Getpid()))
	}
}

// livePets 回傳目前所有還活著的寵物 PID，由小到大排序。
// 順便清掉已經不存在的程式留下的檔案。
func livePets() []int {
	entries, err := os.ReadDir(registryDir)
	if err != nil {
		return nil
	}
	self := os.Getpid()
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue // 不是我們放的檔案
		}
		if pid != self && !processAlive(pid) {
			os.Remove(petFile(pid))
			continue
		}
		pids = append(pids, pid)
	}
	slices.Sort(pids)
	return pids
}

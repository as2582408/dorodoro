package main

import (
	"math/rand/v2"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
)

// 這個檔案負責「寵物自己繁殖」：當畫面上有兩隻以上時，每 5 分鐘自動多一隻，最多 10 隻。
//
// 每隻寵物都是獨立的程式，如果每隻都自己計時、自己新增，
// 有 5 隻就會一次多出 5 隻。所以只讓「隊長」負責新增：
// 名冊（registry.go）中 PID 最小的那隻就是隊長。
// 隊長被關掉後，PID 次小的那隻自動接手，重新開始計時。

const (
	autoSpawnMinPets  = 2            // 至少要有幾隻才會開始自動新增
	autoSpawnMaxPets  = 10           // 自動新增的上限
	autoSpawnInterval = tps * 60 * 5 // 每隔多久新增一隻：5 分鐘

	// autoSpawnCheckTicks 是多久看一次名冊。讀資料夾不必每個 tick 做，每 5 秒一次就夠了。
	autoSpawnCheckTicks = tps * 5
)

// AutoSpawner 記錄自動新增的計時狀態。
type AutoSpawner struct {
	checkTicks int // 距離上次看名冊過了幾個 tick
	waited     int // 當隊長、而且數量足夠，已經累積等了幾個 tick
}

// Update 每個 tick 呼叫一次，時間到就新增一隻寵物。
func (a *AutoSpawner) Update() {
	if !registered {
		return // 沒登記成功的話不知道總共有幾隻，乾脆不自動新增
	}
	a.checkTicks++
	if a.checkTicks < autoSpawnCheckTicks {
		return
	}
	a.checkTicks = 0

	pets := livePets()
	// 數量不足兩隻，或自己不是隊長：不負責新增，計時歸零
	if len(pets) < autoSpawnMinPets || pets[0] != os.Getpid() {
		a.waited = 0
		return
	}

	a.waited += autoSpawnCheckTicks
	if a.waited < autoSpawnInterval {
		return
	}
	a.waited = 0
	if len(pets) >= autoSpawnMaxPets {
		return // 已經滿了；之後有人被關掉，再等下一個 5 分鐘補一隻
	}
	spawnPetAt(randomSpawnPosition())
}

// randomSpawnPosition 在螢幕範圍內隨機挑一個位置，讓自動新增的寵物不會全部疊在一起。
func randomSpawnPosition() (x, y int) {
	sw, sh := ebiten.Monitor().Size()
	return rand.IntN(max(1, sw-winSize)), rand.IntN(max(1, sh-winSize))
}

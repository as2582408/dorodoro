//go:build !unix

package main

// processAlive 在非 Unix 平台（Windows）上沒有簡單的檢查方式，一律當作還活著。
// 影響是：寵物被強制結束時留下的名冊檔案不會自動清掉，可能讓數量算多。
func processAlive(pid int) bool { return true }

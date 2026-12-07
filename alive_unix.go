//go:build unix

package main

import "syscall"

// processAlive 判斷某個 PID 的程式是否還在執行。
//
// 對程式送「訊號 0」不會真的打擾它，只會檢查它存不存在：
//   - 回傳 nil：存在
//   - EPERM：存在，但我們沒有權限送訊號給它（屬於別的使用者），也算活著
//   - 其他錯誤（ESRCH）：不存在
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

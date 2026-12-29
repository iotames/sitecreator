//go:build windows

package main

import "os/exec"

// startBrowserByURL 用系统默认浏览器打开地址。
// 与 miniutils.StartBrowserByUrl 同路（cmd /c start），补空标题参数，避免 URL 被当作窗口标题。
func startBrowserByURL(url string) error {
	return exec.Command("cmd", "/c", "start", "", url).Start()
}

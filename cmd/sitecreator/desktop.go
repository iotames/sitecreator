package main

import (
	"context"
	"log/slog"
	"runtime"
	"time"

	"github.com/iotames/easyadmin"
)

// desktopBrowserDelay 是监听就绪后到打开默认浏览器的固定等待时间。
const desktopBrowserDelay = 3 * time.Second

// openBrowser 可在测试中替换，用于断言打开的地址。
var openBrowser = startBrowserByURL

// desktopLoginURL 组装桌面启动器打开的地址：有一次性票据时直达后台，否则打开首页走初始化/登录。
func desktopLoginURL(baseURL, ticket string) string {
	if ticket == "" {
		return baseURL + "/"
	}
	return baseURL + "/#desktop-login=" + ticket
}

// waitDesktopOpen 等待固定时长；停机信号先到时返回 false。
func waitDesktopOpen(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// openDesktopBrowserOnReady 在 HTTP 服务就绪后调用：仅 Windows 等待 3 秒后打开系统默认浏览器。
func openDesktopBrowserOnReady(ctx context.Context, info easyadmin.ReadyInfo) {
	if runtime.GOOS != "windows" {
		return
	}
	if !waitDesktopOpen(ctx, desktopBrowserDelay) {
		return
	}
	ticket := ""
	if info.DesktopTicket != nil {
		t, err := info.DesktopTicket(ctx)
		if err != nil {
			slog.Info("没有可用的本机快捷登录账号，打开普通登录页", "err", err)
		} else {
			ticket = t
		}
	}
	target := desktopLoginURL(info.BaseURL, ticket)
	if err := openBrowser(target); err != nil {
		slog.Error("打开系统默认浏览器失败，请手动访问管理后台", "url", info.BaseURL+"/", "err", err)
		return
	}
	slog.Info("已在系统默认浏览器打开管理后台", "url", info.BaseURL+"/", "desktop_login", ticket != "")
}

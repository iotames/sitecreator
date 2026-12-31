package main

import (
	"context"
	"log/slog"
	"runtime"

	"github.com/iotames/easyadmin"
)

// openBrowser 可在测试中替换，用于断言打开的地址。
var openBrowser = startBrowserByURL

// desktopLoginURL 组装桌面启动器打开的地址：有一次性票据时直达后台，否则打开首页走初始化/登录。
func desktopLoginURL(baseURL, ticket string) string {
	if ticket == "" {
		return baseURL + "/"
	}
	return baseURL + "/#desktop-login=" + ticket
}

// openDesktopBrowserOnReady 在 WithReady 回调触发时调用：管理后台与公开站点等端口均已监听成功，仅 Windows 立即打开系统默认浏览器。
func openDesktopBrowserOnReady(ctx context.Context, info easyadmin.ReadyInfo) {
	if runtime.GOOS != "windows" {
		return
	}
	if ctx.Err() != nil {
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
	if ctx.Err() != nil {
		return
	}
	target := desktopLoginURL(info.BaseURL, ticket)
	if err := openBrowser(target); err != nil {
		slog.Error("打开系统默认浏览器失败，请手动访问管理后台", "url", info.BaseURL+"/", "err", err)
		return
	}
	slog.Info("已在系统默认浏览器打开管理后台", "url", info.BaseURL+"/", "desktop_login", ticket != "")
}

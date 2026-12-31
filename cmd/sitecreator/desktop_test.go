package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/iotames/easyadmin"
)

func TestDesktopLoginURL(t *testing.T) {
	base := "http://127.0.0.1:19527"
	if got := desktopLoginURL(base, "abc_-123"); got != base+"/#desktop-login=abc_-123" {
		t.Fatalf("带票据 URL 错误: %q", got)
	}
	if got := desktopLoginURL(base, ""); got != base+"/" {
		t.Fatalf("无票据 URL 错误: %q", got)
	}
}

func TestRuntimeDir(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "cmd", "sitecreator"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cmd", "sitecreator", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	distDir := t.TempDir()
	cases := []struct {
		name string
		cwd  string
		exe  string
		want string
	}{
		{name: "仓库根目录启动", cwd: root, exe: filepath.Join(binDir, "sitecreator.exe"), want: binDir},
		{name: "仓库子目录 go run 启动", cwd: filepath.Join(root, "cmd", "sitecreator"), exe: filepath.Join(t.TempDir(), "go-build.exe"), want: binDir},
		{name: "仓库外启动仓库内二进制", cwd: t.TempDir(), exe: filepath.Join(binDir, "sitecreator.exe"), want: binDir},
		{name: "独立目录从任意工作目录启动", cwd: t.TempDir(), exe: filepath.Join(distDir, "sitecreator.exe"), want: distDir},
	}
	for _, tc := range cases {
		if got := runtimeDir(tc.cwd, tc.exe); got != tc.want {
			t.Fatalf("%s: runtimeDir = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestOpenDesktopBrowserOnReady(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows 自动打开浏览器")
	}
	orig := openBrowser
	t.Cleanup(func() { openBrowser = orig })

	readyCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	capture := func(ctx context.Context, info easyadmin.ReadyInfo) string {
		capturedURL := ""
		openBrowser = func(url string) error {
			capturedURL = url
			return nil
		}
		openDesktopBrowserOnReady(ctx, info)
		return capturedURL
	}

	url := capture(readyCtx, easyadmin.ReadyInfo{
		BaseURL:       "http://127.0.0.1:19527",
		DesktopTicket: func(context.Context) (string, error) { return "tkt-1", nil },
	})
	if url != "http://127.0.0.1:19527/#desktop-login=tkt-1" {
		t.Fatalf("有票据时应打开直达地址，实际 url=%q", url)
	}

	url = capture(readyCtx, easyadmin.ReadyInfo{
		BaseURL:       "http://127.0.0.1:19527",
		DesktopTicket: func(context.Context) (string, error) { return "", errors.New("no super admin") },
	})
	if url != "http://127.0.0.1:19527/" {
		t.Fatalf("无票据时应打开首页，实际 url=%q", url)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if url := capture(ctx, easyadmin.ReadyInfo{BaseURL: "http://127.0.0.1:19527"}); url != "" {
		t.Fatalf("停机后不应打开浏览器，实际 url=%q", url)
	}
}

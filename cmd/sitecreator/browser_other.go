//go:build !windows

package main

import "errors"

func startBrowserByURL(string) error {
	return errors.New("仅 Windows 支持自动打开浏览器")
}

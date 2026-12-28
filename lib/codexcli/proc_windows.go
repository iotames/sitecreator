//go:build windows

package codexcli

import (
	"os/exec"
	"strconv"
)

// killProcessTree 在 Windows 下用 taskkill 终止整个进程树，避免 codex 派生的 shell 子进程残留。
func killProcessTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	pid := strconv.Itoa(cmd.Process.Pid)
	kill := exec.Command("taskkill", "/T", "/F", "/PID", pid)
	_ = kill.Run()
	return cmd.Process.Kill()
}

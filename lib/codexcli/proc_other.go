//go:build !windows

package codexcli

import "os/exec"

// killProcessTree 在非 Windows 平台终止子进程（子进程自行负责清理其后代）。
func killProcessTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

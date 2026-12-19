//go:build !windows

package runner

import "os/exec"

func configureProcessTree(cmd *exec.Cmd) {
	// no-op on non-Windows
}

func killTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}

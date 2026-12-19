//go:build windows

package runner

import (
	"os/exec"
	"syscall"
)

// configureProcessTree sets the child in its own process group and hides the
// console window; the process-tree kill happens in killTree.
func configureProcessTree(cmd *exec.Cmd) {
	// CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW (no console flash)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x200 | 0x08000000}
}

// killTree forcefully terminates the process tree on Windows.
func killTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", itoa(cmd.Process.Pid))
	hideConsole(kill)
	_ = kill.Run()
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := make([]byte, 0, 12)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}

// hideConsole sets CREATE_NO_WINDOW so taskkill does not flash a console.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: true}
}

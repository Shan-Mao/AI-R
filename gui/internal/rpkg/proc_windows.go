//go:build windows

package rpkg

import (
	"os/exec"
	"strconv"
	"syscall"
)

// configureProcessTree puts the child in its own process group and hides the
// console window so Windows never flashes a black terminal.
func configureProcessTree(cmd *exec.Cmd) {
	// CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x200 | 0x08000000}
}

// killTree forcefully terminates the process tree on Windows.
func killTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: true}
	_ = kill.Run()
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

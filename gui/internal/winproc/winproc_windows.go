//go:build windows

package winproc

import (
	"os/exec"
	"syscall"
)

// hideWindow sets CREATE_NO_WINDOW (0x08000000) and SW_HIDE so no console
// window appears for the child process.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x08000000,
		HideWindow:    true,
	}
}

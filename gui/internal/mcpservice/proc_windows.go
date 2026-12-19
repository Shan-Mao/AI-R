//go:build windows

package mcpservice

import (
	"net"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: true}
}

// detachProcess gives the child its own process group so it survives the GUI,
// while still suppressing any console window.
//
// NOTE: DETACHED_PROCESS (0x08) must NOT be combined with CREATE_NO_WINDOW
// (0x08000000): Windows ignores CREATE_NO_WINDOW in that case and a
// console-subsystem child (python.exe) allocates a visible console window.
func detachProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// CREATE_NEW_PROCESS_GROUP (0x200) | CREATE_NO_WINDOW (0x08000000)
	cmd.SysProcAttr.CreationFlags |= 0x00000200 | 0x08000000
	cmd.SysProcAttr.HideWindow = true
}

func killProcessTree(pid int) {
	kill := exec.Command("taskkill", "/F", "/T", "/PID", itoa(pid))
	hideWindow(kill)
	_ = kill.Run()
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(0x1000, false, uint32(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

func netDialTimeout(host string, port int, timeout time.Duration) (net.Conn, error) {
	return net.DialTimeout("tcp", net.JoinHostPort(host, itoa(port)), timeout)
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

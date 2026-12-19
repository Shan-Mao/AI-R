//go:build !windows

package winproc

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

// Package winproc hides console windows for child processes spawned by the
// GUI on Windows (so Rscript / python / winget / taskkill never flash a black
// terminal window when the app is built as a windows GUI binary).
package winproc

import "os/exec"

// HideWindow makes cmd start without creating a visible console window.
func HideWindow(cmd *exec.Cmd) {
	hideWindow(cmd)
}

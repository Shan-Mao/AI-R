// Package tray implements a minimal Windows system-tray icon (no cgo, pure Go
// via golang.org/x/sys/windows) so the GUI can minimize to the tray and be
// restored by clicking the tray icon.
package tray

// Callbacks are invoked from the tray message loop.
type Callbacks struct {
	OnShow func() // left-click / "显示主窗口"
	OnExit func() // "退出"
}

// Start creates the tray icon and runs its message loop in a goroutine.
// Call Stop to remove the icon and exit the loop.
func Start(iconBytes []byte, tooltip string, cb Callbacks) *Tray {
	return start(iconBytes, tooltip, cb)
}

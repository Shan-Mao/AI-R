//go:build !windows

package tray

// Tray is a no-op placeholder on non-Windows platforms.
type Tray struct{}

func start(iconBytes []byte, tooltip string, cb Callbacks) *Tray { return &Tray{} }

func (t *Tray) Stop() {}

func (t *Tray) SetTooltip(tooltip string) {}

func (t *Tray) Notify(title, text string) {}

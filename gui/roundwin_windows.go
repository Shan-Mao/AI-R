//go:build windows

package main

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Small rounded corners for the frameless window (Windows 10/11):
// apply a rounded window region via SetWindowRgn, refreshed when the window
// is resized or maximized/restored. Maximized windows get a rectangular
// region so they fill the screen edge-to-edge.
var (
	u32win                      = windows.NewLazySystemDLL("user32.dll")
	g32win                      = windows.NewLazySystemDLL("gdi32.dll")
	procEnumWindows             = u32win.NewProc("EnumWindows")
	procGetWindowThreadProcessID = u32win.NewProc("GetWindowThreadProcessId")
	procIsWindowVisibleWin      = u32win.NewProc("IsWindowVisible")
	procGetWindowRectWin        = u32win.NewProc("GetWindowRect")
	procIsZoomedWin             = u32win.NewProc("IsZoomed")
	procSetWindowRgn            = u32win.NewProc("SetWindowRgn")
	procCreateRoundRectRgn      = g32win.NewProc("CreateRoundRectRgn")
)

type winRect struct{ Left, Top, Right, Bottom int32 }

// roundedCornerRadius is the corner radius in physical pixels (small, subtle).
const roundedCornerRadius = 6

// findOwnWindowHWND enumerates top-level windows and returns our process's visible window.
func findOwnWindowHWND() uintptr {
	pid := uint32(windows.GetCurrentProcessId())
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var wpid uint32
		procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if wpid == pid {
			vis, _, _ := procIsWindowVisibleWin.Call(hwnd)
			if vis != 0 {
				found = hwnd
				return 0 // stop enumeration
			}
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

// applyRoundedRegion applies (or clears, when maximized) the rounded window region.
func applyRoundedRegion(hwnd uintptr) (w, h int32, zoomed bool) {
	var r winRect
	procGetWindowRectWin.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w = r.Right - r.Left
	h = r.Bottom - r.Top
	z, _, _ := procIsZoomedWin.Call(hwnd)
	zoomed = z != 0
	if zoomed || w <= 0 || h <= 0 {
		procSetWindowRgn.Call(hwnd, 0, 1) // clear region
		return
	}
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w)+1, uintptr(h)+1, roundedCornerRadius*2, roundedCornerRadius*2)
	// SetWindowRgn takes ownership of the region handle on success
	procSetWindowRgn.Call(hwnd, rgn, 1)
	return
}

var roundInit sync.Once

// startRoundedWindow watches the window and keeps the rounded region in sync.
func startRoundedWindow() {
	roundInit.Do(func() {
		go func() {
			var hwnd uintptr
			for hwnd == 0 {
				hwnd = findOwnWindowHWND()
				if hwnd == 0 {
					time.Sleep(150 * time.Millisecond)
				}
			}
			lastW, lastH := int32(-1), int32(-1)
			lastZoomed := false
			for {
				w, h, zoomed := applyRoundedRegion(hwnd)
				if w != lastW || h != lastH || zoomed != lastZoomed {
					lastW, lastH, lastZoomed = w, h, zoomed
					// after a resize/maximize transition, re-apply once more
					time.Sleep(60 * time.Millisecond)
					applyRoundedRegion(hwnd)
				}
				time.Sleep(120 * time.Millisecond)
			}
		}()
	})
}

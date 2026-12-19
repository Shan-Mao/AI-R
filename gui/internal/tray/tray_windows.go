//go:build windows

package tray

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenuW      = user32.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procSetForegroundWin = user32.NewProc("SetForegroundWindow")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procLoadIconW        = user32.NewProc("LoadIconW")
	procLoadImageW       = user32.NewProc("LoadImageW")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy     = 0x0002
	wmCommand     = 0x0111
	wmUser        = 0x0400
	wmTrayMsg     = wmUser + 20
	wmLeftUp      = 0x0202
	wmRightUp     = 0x0205
	nimAdd        = 0x00000000
	nimModify     = 0x00000001
	nimDelete     = 0x00000002
	nifMessage    = 0x00000001
	nifIcon       = 0x00000002
	nifTip        = 0x00000004
	nifInfo       = 0x00000010
	imageIcon     = 1
	lrLoadFile    = 0x0010
	lrDefaultSize = 0x0040
	mfString      = 0x00000000
	tpmRightBtn   = 0x0002
	tpmReturnCmd  = 0x0100
	cmdShow       = 1001
	cmdExit       = 1002
)

// NOTIFYICONDATAW (Windows 10+ layout: cbSize with hBalloonIcon = 976 bytes/0x3D0 on x64).
type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type wndClassExW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

// Tray is a running tray icon.
type Tray struct {
	hwnd uintptr
	hicon uintptr
	data notifyIconDataW
	tooltip string
	cb Callbacks
	once sync.Once
	done chan struct{}
}

var (
	liveMu sync.Mutex
	live   = map[uintptr]*Tray{}
	cbProc = syscall.NewCallback(trayWndProc)
)

func utf16Ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func copyUTF16(dst []uint16, s string) {
	for i := range dst { dst[i] = 0 }
	u, _ := windows.UTF16FromString(s)
	if len(u) >= len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func start(iconBytes []byte, tooltip string, cb Callbacks) *Tray {
	t := &Tray{tooltip: tooltip, cb: cb, done: make(chan struct{})}
	go t.run(iconBytes)
	return t
}

func (t *Tray) run(iconBytes []byte) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className := utf16Ptr("AIR_TRAY_ICON_WND")
	wc := wndClassExW{
		Size:      uint32(unsafe.Sizeof(wndClassExW{})),
		WndProc:   cbProc,
		Instance:  hInst,
		ClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	const hwndMessage = ^uintptr(2) // (HWND)-3
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("AI-R Tray"))),
		0, 0, 0, 0, 0,
		hwndMessage,
		0, hInst, 0,
	)
	t.hwnd = hwnd

	t.hicon = loadTrayIcon(iconBytes)
	if t.hicon == 0 {
		t.hicon, _, _ = procLoadIconW.Call(0, 32512) // IDI_APPLICATION
	}
	t.data = notifyIconDataW{
		CbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:             hwnd,
		UID:              1,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmTrayMsg,
		HIcon:            t.hicon,
	}
	copyUTF16(t.data.SzTip[:], t.tooltip)
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&t.data)))

	liveMu.Lock()
	live[hwnd] = t
	liveMu.Unlock()

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	liveMu.Lock()
	delete(live, hwnd)
	liveMu.Unlock()
	close(t.done)
}

func loadTrayIcon(iconBytes []byte) uintptr {
	if len(iconBytes) == 0 {
		return 0
	}
	path := filepath.Join(os.TempDir(), "ai-r-tray.ico")
	if err := os.WriteFile(path, iconBytes, 0o644); err != nil {
		return 0
	}
	h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(path))), imageIcon, 20, 20, lrLoadFile|lrDefaultSize)
	return h
}

func trayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	liveMu.Lock()
	t := live[hwnd]
	liveMu.Unlock()
	switch message {
	case wmTrayMsg:
		switch lParam & 0xFFFF {
		case wmLeftUp:
			if t != nil && t.cb.OnShow != nil {
				go t.cb.OnShow()
			}
		case wmRightUp:
			if t != nil {
				t.showMenu()
			}
		}
		return 0
	case wmCommand:
		cmd := uint32(wParam & 0xFFFF)
		if t != nil {
			switch cmd {
			case cmdShow:
				if t.cb.OnShow != nil {
					go t.cb.OnShow()
				}
			case cmdExit:
				if t.cb.OnExit != nil {
					go t.cb.OnExit()
				}
			}
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func (t *Tray) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	procAppendMenuW.Call(menu, mfString, cmdShow, uintptr(unsafe.Pointer(utf16Ptr("显示主窗口"))))
	procAppendMenuW.Call(menu, mfString, cmdExit, uintptr(unsafe.Pointer(utf16Ptr("退出 AI-R"))))
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	procSetForegroundWin.Call(t.hwnd)
	r, _, _ := procTrackPopupMenu.Call(menu, tpmRightBtn|tpmReturnCmd, uintptr(p.X), uintptr(p.Y), 0, t.hwnd, 0)
	procDestroyMenu.Call(menu)
	switch r {
	case cmdShow:
		if t.cb.OnShow != nil {
			go t.cb.OnShow()
		}
	case cmdExit:
		if t.cb.OnExit != nil {
			go t.cb.OnExit()
		}
	}
}

// Stop removes the tray icon and closes the message loop.
func (t *Tray) Stop() {
	t.once.Do(func() {
		if t.hwnd != 0 {
			procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&t.data)))
			procPostMessageW.Call(t.hwnd, 0x0012 /* WM_QUIT */, 0, 0)
			procDestroyWindow.Call(t.hwnd)
		}
	})
}

// SetTooltip updates the hover tooltip text.
func (t *Tray) SetTooltip(tooltip string) {
	t.tooltip = tooltip
	copyUTF16(t.data.SzTip[:], tooltip)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&t.data)))
}

// Notify shows a balloon notification.
func (t *Tray) Notify(title, text string) {
	d := t.data
	d.UFlags = nifInfo
	copyUTF16(d.SzInfoTitle[:], title)
	copyUTF16(d.SzInfo[:], text)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
}

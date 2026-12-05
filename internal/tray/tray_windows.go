//go:build windows

package tray

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Callbacks defines actions invoked from the Windows system tray icon and context menu.
type Callbacks struct {
	IsConnected   func() bool
	OnShow        func()
	OnToggleProxy func()
	OnEmergency   func()
	OnQuit        func()
}

// Manager controls the native Windows notification area (system tray) icon.
type Manager struct {
	mu      sync.Mutex
	hwnd    syscall.Handle
	started bool
	stopped bool
	theme   string
	cb      Callbacks
}

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procLoadImageW            = user32.NewProc("LoadImageW")
	procLoadIconW             = user32.NewProc("LoadIconW")
	procCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	procAppendMenuW           = user32.NewProc("AppendMenuW")
	procDestroyMenu           = user32.NewProc("DestroyMenu")
	procTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procRegisterWindowMessage    = user32.NewProc("RegisterWindowMessageW")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procSendMessageW             = user32.NewProc("SendMessageW")
	procShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmNull           = 0x0000
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmSetIcon        = 0x0080
	iconSmall        = 0
	iconBig          = 1
	resIconLight     = 3
	resIconDark      = 4
	wmApp            = 0x8000
	wmTrayCallback   = wmApp + 1
	wmTrayUpdateTip  = wmApp + 2
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203
	wmRButtonUp      = 0x0205
	nimAdd           = 0x00000000
	nimModify        = 0x00000001
	nimDelete        = 0x00000002
	nifMessage       = 0x00000001
	nifIcon          = 0x00000002
	nifTip           = 0x00000004
	imageIcon        = 1
	lrDefaultColor   = 0x00000000
	idiApplication   = 32512
	mfString         = 0x00000000
	mfSeparator      = 0x00000800
	tpmRightAlign    = 0x0008
	tpmBottomAlign   = 0x0020
	tpmReturnCmd     = 0x0100
	tpmNonotify      = 0x0080

	cmdShow      = 1001
	cmdToggle    = 1002
	cmdEmergency = 1003
	cmdQuit      = 1004
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     syscall.Handle
	HIcon         syscall.Handle
	HCursor       syscall.Handle
	HbrBackground syscall.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       syscall.Handle
}

type point struct {
	X int32
	Y int32
}

type msg struct {
	HWnd    syscall.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             syscall.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            syscall.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     syscall.Handle
}

var (
	globalMgr            *Manager
	globalIcon           syscall.Handle
	wmTaskbarCreated     uint32
	wndProcCallbackOnce  sync.Once
	wndProcCallbackPtr   uintptr
)

func New(cb Callbacks) *Manager {
	return &Manager{cb: cb}
}

// Start launches the dedicated Win32 message loop goroutine and installs the tray icon.
func (m *Manager) Start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.stopped = false
	globalMgr = m
	m.mu.Unlock()

	go m.runLoop()
}

// Stop removes the tray icon cleanly and exits the tray message loop.
func (m *Manager) Stop() {
	m.mu.Lock()
	if m.stopped || !m.started {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	hwnd := m.hwnd
	m.mu.Unlock()

	if hwnd != 0 {
		removeTrayIcon(hwnd)
		_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmClose, 0, 0)
	}
}

// SetTheme switches the Windows taskbar icon, main window icon, and system tray icon between light (#3 default) and dark (#4).
func (m *Manager) SetTheme(theme string) {
	m.mu.Lock()
	m.theme = theme
	hwnd := m.hwnd
	m.mu.Unlock()

	resID := uintptr(resIconLight)
	if theme == "dark" {
		resID = uintptr(resIconDark)
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	bigIcon, _, _ := procLoadImageW.Call(hInst, resID, imageIcon, 48, 48, lrDefaultColor)
	if bigIcon == 0 {
		bigIcon, _, _ = procLoadImageW.Call(hInst, resID, imageIcon, 32, 32, lrDefaultColor)
	}
	smallIcon, _, _ := procLoadImageW.Call(hInst, resID, imageIcon, 16, 16, lrDefaultColor)
	if smallIcon == 0 {
		smallIcon = bigIcon
	}
	trayIcon, _, _ := procLoadImageW.Call(hInst, resID, imageIcon, 32, 32, lrDefaultColor)
	if trayIcon == 0 {
		trayIcon = bigIcon
	}

	if trayIcon != 0 {
		globalIcon = syscall.Handle(trayIcon)
		if hwnd != 0 {
			modifyTrayIcon(hwnd, globalIcon)
		}
	}

	if bigIcon != 0 {
		applyMainWindowIcons(bigIcon, smallIcon)
	}
}

func modifyTrayIcon(hwnd syscall.Handle, icon syscall.Handle) {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifIcon
	nid.HIcon = icon
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func applyMainWindowIcons(bigIcon, smallIcon uintptr) {
	targetPID := uint32(os.Getpid())
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var pid uint32
		_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != targetPID {
			return 1
		}
		var titleBuf [128]uint16
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
		if n == 0 {
			return 1
		}
		title := syscall.UTF16ToString(titleBuf[:n])
		if title == "ElevenBox" {
			_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, bigIcon)
			_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, smallIcon)
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
}

func (m *Manager) runLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("ElevenBoxTrayWindowClass")
	winTitle, _ := syscall.UTF16PtrFromString("ElevenBoxTray")
	tbMsg, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	rMsg, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(tbMsg)))
	wmTaskbarCreated = uint32(rMsg)

	// Load embedded app icon resource (#3 light default, #4 dark)
	m.mu.Lock()
	curTheme := m.theme
	m.mu.Unlock()
	resID := uintptr(resIconLight)
	if curTheme == "dark" {
		resID = uintptr(resIconDark)
	}
	icon, _, _ := procLoadImageW.Call(hInst, resID, imageIcon, 32, 32, lrDefaultColor)
	if icon == 0 {
		icon, _, _ = procLoadIconW.Call(0, uintptr(idiApplication))
	}
	globalIcon = syscall.Handle(icon)

	wndProcCallbackOnce.Do(func() {
		wndProcCallbackPtr = syscall.NewCallback(trayWndProc)
	})

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   wndProcCallbackPtr,
		HInstance:     syscall.Handle(hInst),
		HIcon:         globalIcon,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winTitle)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}

	m.mu.Lock()
	m.hwnd = syscall.Handle(hwnd)
	alreadyStopped := m.stopped
	m.mu.Unlock()

	if alreadyStopped {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return
	}

	addTrayIcon(syscall.Handle(hwnd), globalIcon, "ElevenBox — 后台运行中")

	var message msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}

func addTrayIcon(hwnd syscall.Handle, icon syscall.Handle, tip string) {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = icon
	copyUTF16(nid.SzTip[:], tip)
	_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func removeTrayIcon(hwnd syscall.Handle) {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func copyUTF16(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	copy(dst, u)
}

func showContextMenu(hwnd syscall.Handle, mgr *Manager) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	connected := false
	if mgr.cb.IsConnected != nil {
		connected = mgr.cb.IsConnected()
	}

	appendMenuItem(menu, mfString, cmdShow, "显示 ElevenBox 主窗口")
	if connected {
		appendMenuItem(menu, mfString, cmdToggle, "断开当前代理")
	} else {
		appendMenuItem(menu, mfString, cmdToggle, "一键开启代理")
	}
	appendMenuItem(menu, mfString, cmdEmergency, "一键网络急救")
	appendMenuItem(menu, mfSeparator, 0, "")
	appendMenuItem(menu, mfString, cmdQuit, "退出 ElevenBox")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(uintptr(hwnd))

	cmdID, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightAlign|tpmBottomAlign|tpmReturnCmd|tpmNonotify,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(hwnd),
		0,
	)
	_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmNull, 0, 0)

	switch cmdID {
	case cmdShow:
		if mgr.cb.OnShow != nil {
			go mgr.cb.OnShow()
		}
	case cmdToggle:
		if mgr.cb.OnToggleProxy != nil {
			go mgr.cb.OnToggleProxy()
		}
	case cmdEmergency:
		if mgr.cb.OnEmergency != nil {
			go mgr.cb.OnEmergency()
		}
	case cmdQuit:
		if mgr.cb.OnQuit != nil {
			go mgr.cb.OnQuit()
		}
	}
}

func appendMenuItem(menu uintptr, flags uintptr, id uintptr, text string) {
	if text == "" {
		_, _, _ = procAppendMenuW.Call(menu, flags, id, 0)
		return
	}
	p, _ := syscall.UTF16PtrFromString(text)
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
}

func trayWndProc(hwnd uintptr, umsg uint32, wparam uintptr, lparam uintptr) uintptr {
	if wmTaskbarCreated != 0 && umsg == wmTaskbarCreated {
		addTrayIcon(syscall.Handle(hwnd), globalIcon, "ElevenBox — 后台运行中")
		return 0
	}

	switch umsg {
	case wmTrayCallback:
		mgr := globalMgr
		if mgr != nil {
			switch uint32(lparam) {
			case wmLButtonUp, wmLButtonDblClk:
				if mgr.cb.OnShow != nil {
					go mgr.cb.OnShow()
				}
			case wmRButtonUp:
				showContextMenu(syscall.Handle(hwnd), mgr)
			}
		}
		return 0
	case wmClose:
		removeTrayIcon(syscall.Handle(hwnd))
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
	return ret
}

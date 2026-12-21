package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32Desktop = windows.NewLazySystemDLL("user32.dll")
	wtsDesktop    = windows.NewLazySystemDLL("wtsapi32.dll")
)

//go:uintptrescapes
func winCall(name string, args ...uintptr) uintptr {
	r, _, _ := user32Desktop.NewProc(name).Call(args...)
	return r
}

type desktopClass struct {
	size, style                                               uint32
	proc                                                      uintptr
	classExtra, windowExtra                                   int32
	instance, icon, cursor, background, menu, name, smallIcon uintptr
}
type desktopMessage struct {
	hwnd           uintptr
	message        uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	private        uint32
}
type winDriver struct {
	hwnd uintptr
	jobs chan func()
	done chan struct{}
}

const (
	wmHotkey  = 0x0312
	wmSession = 0x02b1
	wmPower   = 0x0218
	wmJob     = 0x8002
)

func newDesktopDriver(a *App) hotkeyDriver {
	w := &winDriver{jobs: make(chan func(), 1), done: make(chan struct{})}
	ready := make(chan bool)
	go w.loop(a, ready)
	if !<-ready {
		return nil
	}
	return w
}
func (w *winDriver) call(fn func() bool) bool {
	result := make(chan bool, 1)
	w.jobs <- func() { result <- fn() }
	if winCall("PostMessageW", w.hwnd, wmJob, 0, 0) == 0 {
		<-w.jobs
		return false
	}
	select {
	case ok := <-result:
		return ok
	case <-w.done:
		return false
	}
}
func (w *winDriver) register(id, mod, key uintptr) bool {
	return w.call(func() bool { return winCall("RegisterHotKey", w.hwnd, id, mod, key) != 0 })
}
func (w *winDriver) unregister(id uintptr) {
	w.call(func() bool { return winCall("UnregisterHotKey", w.hwnd, id) != 0 })
}
func (w *winDriver) close() {
	w.call(func() bool { winCall("PostQuitMessage", 0); return true })
	<-w.done
}

// Find only our Wails top-level window, never a second instance.
func mainVisibility() (bool, bool) {
	title, _ := windows.UTF16PtrFromString("ElevenBox")
	var h uintptr
	for {
		h = winCall("FindWindowExW", 0, h, 0, uintptr(unsafe.Pointer(title)))
		if h == 0 {
			return false, false
		}
		var pid uint32
		winCall("GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
		if pid == uint32(os.Getpid()) {
			return winCall("IsWindowVisible", h) != 0 && winCall("IsIconic", h) == 0, true
		}
	}
}
func (w *winDriver) loop(a *App, ready chan bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.done)
	var visible, known bool
	wndProc := syscall.NewCallback(func(h, msg, p, l uintptr) uintptr {
		var state string
		switch msg {
		case wmSession:
			state = map[uintptr]string{7: "locked", 8: "unlocked"}[p]
		case wmPower:
			state = map[uintptr]string{4: "suspended", 7: "resumed", 18: "resumed"}[p]
		case wmHotkey:
			go a.triggerHotkey(p)
			return 0
		case 0x0113: // WebView2 visibility may lag a native minimize.
			if now, ok := mainVisibility(); ok && (!known || visible != now) {
				known, visible = true, now
				a.emit("system:visibility", now)
			}
			return 0
		}
		if state != "" {
			a.emit("system:power", map[string]string{"state": state})
			return 1
		}
		return winCall("DefWindowProcW", h, msg, p, l)
	})
	name, _ := windows.UTF16PtrFromString("ElevenBoxPowerEvents")
	instance, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	cls := desktopClass{proc: wndProc, instance: instance, name: uintptr(unsafe.Pointer(name))}
	cls.size = uint32(unsafe.Sizeof(cls))
	atom := winCall("RegisterClassExW", uintptr(unsafe.Pointer(&cls)))
	runtime.KeepAlive(name)
	if atom == 0 {
		ready <- false
		return
	}
	defer winCall("UnregisterClassW", atom, instance)
	// Hidden top-level windows receive broadcast power changes (HWND_MESSAGE does not).
	h := winCall("CreateWindowExW", 0, atom, 0, 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if h == 0 {
		ready <- false
		return
	}
	defer winCall("DestroyWindow", h)
	w.hwnd = h
	if ok, _, _ := wtsDesktop.NewProc("WTSRegisterSessionNotification").Call(h, 0); ok != 0 {
		defer wtsDesktop.NewProc("WTSUnRegisterSessionNotification").Call(h)
	}
	winCall("SetTimer", h, 1, 500, 0)
	ready <- true
	var m desktopMessage

	for int32(winCall("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if m.message == wmJob {
			select {
			case job := <-w.jobs:
				job()
			default:
			}
			continue
		}
		winCall("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		winCall("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	runtime.KeepAlive(&m)
}

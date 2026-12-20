//go:build darwin

package tray

/*
#cgo darwin LDFLAGS: -framework Cocoa
#include "tray_darwin.h"
*/
import "C"

import (
	_ "embed"
	"sync"
	"unsafe"
)

//go:embed icon_light.png
var embeddedLightIcon []byte

//go:embed icon_dark.png
var embeddedDarkIcon []byte

// Callbacks defines actions invoked from the macOS menu bar status item.
type Callbacks struct {
	IsConnected   func() bool
	OnShow        func()
	OnToggleProxy func()
	OnEmergency   func()
	OnQuit        func()
}

// Manager controls the native macOS NSStatusBar item and menu.
type Manager struct {
	mu      sync.Mutex
	started bool
	stopped bool
	theme   string
	cb      Callbacks
}

var (
	globalMgrMu sync.RWMutex
	globalMgr   *Manager
)

func New(cb Callbacks) *Manager {
	return &Manager{cb: cb}
}

// Start installs the native macOS menu bar status item on the main AppKit thread.
func (m *Manager) Start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.stopped = false
	theme := m.theme
	m.mu.Unlock()

	globalMgrMu.Lock()
	globalMgr = m
	globalMgrMu.Unlock()

	icon := iconForTheme(theme)
	if len(icon) > 0 {
		C.ebTrayStart(unsafe.Pointer(&icon[0]), C.int(len(icon)))
	} else {
		C.ebTrayStart(nil, 0)
	}
}

// Stop removes the macOS menu bar status item cleanly.
func (m *Manager) Stop() {
	m.mu.Lock()
	if m.stopped || !m.started {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	m.started = false
	m.mu.Unlock()

	C.ebTrayStop()
}

// SetTheme switches the macOS menu bar icon between light and dark theme assets.
func (m *Manager) SetTheme(theme string) {
	m.mu.Lock()
	m.theme = theme
	started := m.started && !m.stopped
	m.mu.Unlock()

	if !started {
		return
	}

	icon := iconForTheme(theme)
	if len(icon) > 0 {
		C.ebTrayUpdateIcon(unsafe.Pointer(&icon[0]), C.int(len(icon)))
	}
}

func iconForTheme(theme string) []byte {
	if theme == "dark" && len(embeddedDarkIcon) > 0 {
		return embeddedDarkIcon
	}
	return embeddedLightIcon
}

//export ebTrayIsConnected
func ebTrayIsConnected() C.int {
	globalMgrMu.RLock()
	mgr := globalMgr
	globalMgrMu.RUnlock()

	if mgr != nil && mgr.cb.IsConnected != nil && mgr.cb.IsConnected() {
		return 1
	}
	return 0
}

//export ebTrayOnAction
func ebTrayOnAction(action C.int) {
	globalMgrMu.RLock()
	mgr := globalMgr
	globalMgrMu.RUnlock()
	if mgr == nil {
		return
	}

	switch int(action) {
	case C.EB_TRAY_SHOW:
		if mgr.cb.OnShow != nil {
			go mgr.cb.OnShow()
		}
	case C.EB_TRAY_TOGGLE:
		if mgr.cb.OnToggleProxy != nil {
			go mgr.cb.OnToggleProxy()
		}
	case C.EB_TRAY_EMERGENCY:
		if mgr.cb.OnEmergency != nil {
			go mgr.cb.OnEmergency()
		}
	case C.EB_TRAY_QUIT:
		if mgr.cb.OnQuit != nil {
			go mgr.cb.OnQuit()
		}
	}
}

// SetBackground changes Dock visibility independently of the menu bar item.
func SetBackground(background bool) {
	if background {
		C.ebTraySetBackground(1)
	} else {
		C.ebTraySetBackground(0)
	}
}

func SetConnected(connected bool) {
	if connected {
		C.ebTraySetConnected(1)
	} else {
		C.ebTraySetConnected(0)
	}
}

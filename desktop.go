package main

import (
	"strings"
	"sync"

	"elevenbox/internal/model"
)

type HotkeyActionStatus struct {
	Accelerator string `json:"accelerator"`
	Registered  bool   `json:"registered"`
	Error       string `json:"error,omitempty"`
}
type HotkeyStatusResult struct {
	Supported        bool               `json:"supported"`
	ToggleConnect    HotkeyActionStatus `json:"toggleConnect"`
	CycleRoutingMode HotkeyActionStatus `json:"cycleRoutingMode"`
}
type hotkeyDriver interface {
	register(id, mod, key uintptr) bool
	unregister(id uintptr)
	close()
}
type desktopState struct {
	mu     sync.Mutex
	driver hotkeyDriver
	status HotkeyStatusResult
	ids    [2]uintptr
	action sync.Mutex
}

func parseAccelerator(value string) (uintptr, uintptr) {
	parts := strings.Split(value, "+")
	var mod uintptr
	for _, s := range parts[:len(parts)-1] {
		bit := map[string]uintptr{"Alt": 1, "Ctrl": 2, "Shift": 4, "Win": 8}[s]
		if bit == 0 || mod&bit != 0 {
			return 0, 0
		}
		mod |= bit
	}
	key := parts[len(parts)-1]
	if mod == 0 || len(key) != 1 || !strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", key) {
		return 0, 0
	}
	return mod | 0x4000, uintptr(key[0])
}
func (a *App) startDesktop() {
	d := &a.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	d.driver = newDesktopDriver(a)
	if d.driver != nil {
		a.bindSavedKeys()
	}
}
func (a *App) stopDesktop() {
	d := &a.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.driver != nil {
		d.driver.close()
		d.driver = nil
	}
	d.status = HotkeyStatusResult{}
}
func (a *App) bindSavedKeys() {
	var keys model.HotkeySettings
	if saved := a.store.GetState().Settings.Hotkeys; saved != nil {
		keys = *saved
	}
	a.setKeys(keys, false)
}
func (a *App) GetHotkeyStatus() HotkeyStatusResult {
	d := &a.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status
}
func (a *App) UpdateHotkeys(keys model.HotkeySettings) HotkeyStatusResult {
	d := &a.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.driver == nil {
		return HotkeyStatusResult{}
	}
	return a.setKeys(keys, true)
}

// Stage replacements with spare IDs. Keep old registrations live until
// the successful subset has been persisted.
func (a *App) setKeys(keys model.HotkeySettings, persist bool) HotkeyStatusResult {
	d := &a.desktop
	next := d.status
	next.Supported = true
	ids := d.ids
	actions := []*HotkeyActionStatus{&next.ToggleConnect, &next.CycleRoutingMode}
	for i, key := range []string{keys.ToggleConnect, keys.CycleRoutingMode} {
		s := actions[i]
		s.Error = ""
		if key == s.Accelerator && s.Registered {
			continue
		}
		if key == "" {
			ids[i] = 0
			*s = HotkeyActionStatus{}
			continue
		}
		id := uintptr(i + 1)
		if ids[i] == id {
			id += 2
		}
		mod, vk := parseAccelerator(key)
		if vk == 0 {
			s.Error = "请录制修饰键加字母或数字"
		} else if !d.driver.register(id, mod, vk) {
			s.Error = "快捷键已被占用，请更换组合"
		} else {
			ids[i] = id
			*s = HotkeyActionStatus{Accelerator: key, Registered: true}
		}
	}
	if persist {
		saved := model.HotkeySettings{ToggleConnect: next.ToggleConnect.Accelerator, CycleRoutingMode: next.CycleRoutingMode.Accelerator}
		if err := a.store.SaveHotkeys(saved); err != nil {
			for i, id := range ids {
				if id != 0 && id != d.ids[i] {
					d.driver.unregister(id)
				}
			}
			d.status.ToggleConnect.Error = "保存失败，已保留原快捷键"
			d.status.CycleRoutingMode.Error = d.status.ToggleConnect.Error
			return d.status
		}
	}
	for i, id := range d.ids {
		if id != 0 && id != ids[i] {
			d.driver.unregister(id)
		}
	}
	d.ids, d.status = ids, next
	return next
}
func (a *App) triggerHotkey(id uintptr) {
	d := &a.desktop
	if !d.action.TryLock() {
		return
	}
	defer d.action.Unlock()
	d.mu.Lock()
	ids := d.ids
	d.mu.Unlock()
	if id == 0 {
		return
	}
	var err error
	event := map[string]string{}
	switch id {
	case ids[0]:
		event["action"] = "toggleConnect"
		if a.runner.IsRunning() {
			err = a.Disconnect()
			event["result"] = "已断开代理"
		} else {
			err = a.Connect()
			event["result"] = "已开启代理"
		}
	case ids[1]:
		event["action"] = "cycleRoutingMode"
		next := map[model.RoutingMode]string{"rule": "global", "global": "direct", "direct": "rule"}[a.store.GetState().Routing.Mode]
		err = a.SetRoutingMode(next)
		event["result"] = "已切换至" + map[string]string{"rule": "智能分流", "global": "全局代理", "direct": "仅直连"}[next]
	default:
		return
	}
	if err != nil {
		delete(event, "result")
		event["error"] = "快捷键操作失败，请检查节点与运行状态"
	}
	a.emit("hotkey:triggered", event)
}

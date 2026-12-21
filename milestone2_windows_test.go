package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"elevenbox/internal/model"
	"golang.org/x/sys/windows"
)

func TestRestoreDeniedReplace(t *testing.T) {
	a := backupFixture(t)
	path := filepath.Join(t.TempDir(), "test"+backupSuffix)
	a.exportTo(path, BackupExportOptions{"full", false})
	if err := a.store.Update(func(st *model.AppState) { st.Settings.Theme = "dark" }); err != nil {
		t.Fatal(err)
	}
	if !a.previewFile(path).Valid {
		t.Fatal("preview failed")
	}
	file := a.GetDataDirInfo().StateFilePath
	prior, _ := os.ReadFile(file)
	before, _ := a.store.Snapshot(true)
	ptr, _ := windows.UTF16PtrFromString(file)
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	result := a.RestoreBackup(path, "full")
	after, _ := a.store.Snapshot(true)
	disk, _ := os.ReadFile(file)
	bak, err := os.ReadFile(file + ".pre-restore.bak")
	if err != nil || result.Success || !bytes.Equal(before, after) || !bytes.Equal(prior, disk) || !bytes.Equal(prior, bak) {
		t.Fatal(result, err)
	}
	t.Log("Windows denied replace after rollback backup; disk and memory identical")
}
func TestWindowsHotkeyConflictAndClear(t *testing.T) {
	a := isolatedApp(t)
	a.startDesktop()
	defer a.stopDesktop()
	keys := model.HotkeySettings{ToggleConnect: "Ctrl+Shift+Alt+J", CycleRoutingMode: "Ctrl+Shift+Alt+K"}
	status := a.UpdateHotkeys(keys)
	if !status.ToggleConnect.Registered || !status.CycleRoutingMode.Registered {
		t.Fatal(status)
	}
	keys.ToggleConnect = keys.CycleRoutingMode
	status = a.UpdateHotkeys(keys)
	if status.ToggleConnect.Error == "" || status.ToggleConnect.Accelerator != "Ctrl+Shift+Alt+J" || !status.ToggleConnect.Registered {
		t.Fatal(status)
	}
	for _, mode := range []model.RoutingMode{"global", "direct", "rule"} {
		a.triggerHotkey(a.desktop.ids[1])
		if a.GetState().Routing.Mode != mode {
			t.Fatal(mode)
		}
	}
	status = a.UpdateHotkeys(model.HotkeySettings{})
	if status.ToggleConnect.Registered || status.CycleRoutingMode.Registered {
		t.Fatal(status)
	}
}

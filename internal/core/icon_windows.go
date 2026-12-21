package core

import (
	"bytes"
	"container/list"
	"encoding/base64"
	"golang.org/x/sys/windows"
	"image"
	"image/png"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

var (
	iconMu     sync.Mutex
	icons      = list.New()
	extracting bool
	extract    = windows.NewLazySystemDLL("shell32.dll").NewProc("ExtractIconExW")
	user       = windows.NewLazySystemDLL("user32.dll")
	gdi        = windows.NewLazySystemDLL("gdi32.dll")
)

type cachedIcon struct{ path, data string }

// Bound both memory and outstanding shell work. A miss returns immediately.
func processIcon(path string) string {
	if len(path) > 260 || len(filepath.VolumeName(path)) != 2 || !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return ""
	}
	iconMu.Lock()
	defer iconMu.Unlock()
	for e := icons.Front(); e != nil; e = e.Next() {
		item := e.Value.(cachedIcon)
		if strings.EqualFold(item.path, path) {
			icons.MoveToFront(e)
			return item.data
		}
	}
	if !extracting {
		extracting = true
		go func() {
			data := extractPNG(path)
			iconMu.Lock()
			defer iconMu.Unlock()
			extracting = false
			icons.PushFront(cachedIcon{path, data})
			if icons.Len() > 64 {
				icons.Remove(icons.Back())
			}
		}()
	}
	return ""
}

func extractPNG(path string) string {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + "\\")
	if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return ""
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var icon uintptr
	count, _, _ := extract.Call(uintptr(unsafe.Pointer(file)), 0, 0, uintptr(unsafe.Pointer(&icon)), 1)
	if count != 1 || icon == 0 {
		return ""
	}
	defer user.NewProc("DestroyIcon").Call(icon)
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return ""
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	// BITMAPINFOHEADER, top-down 16x16 BGRA.
	header := [10]uint32{40, 16, 0xfffffff0, 0x00200001}
	var bits unsafe.Pointer
	bitmap, _, _ := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return ""
	}
	defer gdi.NewProc("DeleteObject").Call(bitmap)
	selectObj := gdi.NewProc("SelectObject")
	old, _, _ := selectObj.Call(dc, bitmap)
	if old == 0 {
		return ""
	}
	defer selectObj.Call(dc, old)
	ok, _, _ := user.NewProc("DrawIconEx").Call(dc, 0, 0, icon, 16, 16, 0, 0, 3)
	if ok == 0 || bits == nil {
		return ""
	}
	gdi.NewProc("GdiFlush").Call()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	copy(img.Pix, unsafe.Slice((*byte)(bits), len(img.Pix)))
	visible := false
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		visible = visible || img.Pix[i+3] != 0
	}
	var out bytes.Buffer
	if !visible || png.Encode(&out, img) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}

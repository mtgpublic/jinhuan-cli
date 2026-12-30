package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"image"
	"runtime"
	"time"
	"unsafe"
)

func clipboardMedia(paths *[]string) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	open := user.NewProc("OpenClipboard")
	for i := 0; ; i++ {
		if ok, _, _ := open.Call(0); ok != 0 {
			break
		}
		if i == 7 {
			return nil, errors.New("剪贴板正被占用，请重试")
		}
		time.Sleep(12 * time.Millisecond)
	}
	defer user.NewProc("CloseClipboard").Call()
	get := user.NewProc("GetClipboardData")
	name, _ := windows.UTF16PtrFromString("PNG")
	pngID, _, _ := user.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
	// A copied file in Explorer (CF_HDROP).
	if drop, _, _ := get.Call(15); drop != 0 {
		query := windows.NewLazySystemDLL("shell32.dll").NewProc("DragQueryFileW")
		count, _, _ := query.Call(drop, 0xffffffff, 0, 0)
		if count < 1 || count > maxAttachments {
			return nil, errors.New("一次可复制 1 到 12 个附件")
		}
		var path [32768]uint16
		for i := uintptr(0); i < count; i++ {
			if n, _, _ := query.Call(drop, i, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path))); n == 0 || n >= uintptr(len(path)) {
				return nil, noPicture
			}
			*paths = append(*paths, windows.UTF16ToString(path[:]))
		}
		return nil, nil
	}
	// Prefer an encoded PNG. CF_DIB is widely available for screenshots.
	copyMemory := windows.NewLazySystemDLL("msvcrt.dll").NewProc("memcpy")
	if err := copyMemory.Find(); err != nil {
		return nil, errors.New("系统不支持读取剪贴板位图")
	}
	for _, id := range []uintptr{pngID, 8, 17} {
		if id == 0 {
			continue
		}
		handle, _, _ := get.Call(id)
		if handle == 0 {
			continue
		}
		size, _, _ := kernel.NewProc("GlobalSize").Call(handle)
		if size == 0 || size > 200<<20 {
			continue
		}
		if id == pngID && size > 20<<20 {
			continue
		}
		ptr, _, _ := kernel.NewProc("GlobalLock").Call(handle)
		if ptr == 0 {
			continue
		}
		data := make([]byte, int(size))
		// Copy while the clipboard owns the locked handle; no pointers escape.
		copyMemory.Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
		kernel.NewProc("GlobalUnlock").Call(handle)
		if id == pngID {
			return data, nil
		}
		return dibPNG(data)
	}
	return nil, noPicture
}

// EmptyClipboard needs an actual owner window before SetClipboardData can
// transfer ownership. Keep the message-only window on the calling OS thread.
func writeClipboardImage(im image.Image, png []byte) error {
	dib, err := clipboardDIB(im)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	class, _ := windows.UTF16PtrFromString("STATIC")
	owner, _, _ := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if owner == 0 {
		return errors.New("无法创建剪贴板窗口")
	}
	defer user.NewProc("DestroyWindow").Call(owner)
	name, _ := windows.UTF16PtrFromString("PNG")
	format, _, _ := user.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
	memcopy := windows.NewLazySystemDLL("msvcrt.dll").NewProc("memcpy")
	if e := memcopy.Find(); e != nil {
		return e
	}
	type entry struct{ format, handle uintptr }
	var entries []entry
	defer func() {
		for _, e := range entries {
			if e.handle != 0 {
				kernel.NewProc("GlobalFree").Call(e.handle)
			}
		}
	}()
	for _, item := range []struct {
		id uintptr
		b  []byte
	}{{format, png}, {8, dib}} {
		if item.id == 0 {
			continue
		}
		size := uintptr(len(item.b))
		h, _, _ := kernel.NewProc("GlobalAlloc").Call(0x42, size)
		if h == 0 {
			continue
		}
		ptr, _, _ := kernel.NewProc("GlobalLock").Call(h)
		if ptr == 0 {
			kernel.NewProc("GlobalFree").Call(h)
			continue
		}
		memcopy.Call(ptr, uintptr(unsafe.Pointer(&item.b[0])), size)
		kernel.NewProc("GlobalUnlock").Call(h)
		entries = append(entries, entry{item.id, h})
	}
	if len(entries) == 0 {
		return errors.New("剪贴板内存不足")
	}
	for i := 0; ; i++ {
		if ok, _, _ := user.NewProc("OpenClipboard").Call(owner); ok != 0 {
			break
		}
		if i == 7 {
			return errors.New("剪贴板正被占用，请重试")
		}
		time.Sleep(12 * time.Millisecond)
	}
	defer user.NewProc("CloseClipboard").Call()
	if ok, _, _ := user.NewProc("EmptyClipboard").Call(); ok == 0 {
		return errors.New("无法写入剪贴板")
	}
	saved := false
	for i, e := range entries {
		if ok, _, _ := user.NewProc("SetClipboardData").Call(e.format, e.handle); ok != 0 {
			entries[i].handle = 0
			saved = true
		}
	}
	if !saved {
		return errors.New("复制图片失败")
	}
	return nil
}

package main

import (
	"context"
	"golang.org/x/sys/windows"
	"runtime"
	"time"
	"unsafe"
)

// Register the restore chord only while hidden. The message queue and
// RegisterHotKey must belong to the same OS thread.
func hideTerminal(ctx context.Context) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u := windows.NewLazySystemDLL("user32.dll")
	win, _, _ := u.NewProc("GetForegroundWindow").Call()
	var class [128]uint16
	u.NewProc("GetClassNameW").Call(win, uintptr(unsafe.Pointer(&class[0])), 128)
	switch windows.UTF16ToString(class[:]) {
	case "CASCADIA_HOSTING_WINDOW_CLASS", "ConsoleWindowClass", "PseudoConsoleWindow":
	default:
		return "请在 Windows Terminal 或控制台中使用隐藏键"
	}
	show := u.NewProc("ShowWindowAsync")
	ok, _, _ := u.NewProc("RegisterHotKey").Call(0, 1, 0x4003, 'J')
	if ok == 0 {
		show.Call(win, 6)
		return "恢复快捷键被占用，窗口已最小化"
	}
	defer u.NewProc("UnregisterHotKey").Call(0, 1)
	if ok, _, _ := show.Call(win, 0); ok == 0 {
		return "无法隐藏窗口"
	}
	defer func() {
		show.Call(win, 9)
		u.NewProc("SetForegroundWindow").Call(win)
	}()
	peek := u.NewProc("PeekMessageW")
	ticker := time.NewTicker(45 * time.Millisecond)
	defer ticker.Stop()
	var msg [10]uintptr
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-ticker.C:
			if ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0x312, 0x312, 1); ok != 0 {
				return ""
			}
		}
	}
}

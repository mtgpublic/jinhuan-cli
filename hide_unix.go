//go:build !windows

package main

import (
	"context"
	"os/exec"
	"runtime"
)

func hideTerminal(ctx context.Context) string {
	if runtime.GOOS == "darwin" {
		if exec.CommandContext(ctx, "osascript", "-e", `tell application "System Events" to set visible of first process whose frontmost is true to false`).Run() == nil {
			return ""
		}
	} else if exec.CommandContext(ctx, "xdotool", "getactivewindow", "windowminimize").Run() == nil {
		return ""
	}
	return "终端不支持隐藏窗口"
}

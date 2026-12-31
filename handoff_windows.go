package main

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
)

func inheritKeyboard(cmd *exec.Cmd) {}
func takeKeyboard() (*os.File, error) {
	f, e := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if e != nil {
		return nil, e
	}
	if e = windows.SetStdHandle(windows.STD_INPUT_HANDLE, windows.Handle(f.Fd())); e != nil {
		f.Close()
		return nil, e
	}
	if e = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(os.Stdout.Fd())); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}

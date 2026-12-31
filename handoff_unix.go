//go:build !windows

package main

import (
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
)

func inheritKeyboard(cmd *exec.Cmd) { cmd.ExtraFiles = []*os.File{os.Stdin} }
func takeKeyboard() (*os.File, error) {
	unix.CloseOnExec(3)
	f := os.NewFile(3, "terminal")
	if f == nil {
		return nil, os.ErrInvalid
	}
	return f, nil
}

package main

import (
	"github.com/erikgeiser/coninput"
	"golang.org/x/sys/windows"
	"os"
	"strings"
)

func queryTerminal(query func(func() string)) {
	in, out := windows.Handle(os.Stdin.Fd()), windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(out, &mode) != nil || windows.SetConsoleMode(out, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return
	}
	defer windows.SetConsoleMode(out, mode)
	query(func() string {
		n, err := coninput.GetNumberOfConsoleInputEvents(in)
		if err != nil || n == 0 {
			return ""
		}
		events, err := coninput.ReadNConsoleInputs(in, min(n, 256))
		if err != nil {
			return ""
		}
		var b strings.Builder
		for _, event := range events {
			if k, ok := event.Unwrap().(coninput.KeyEventRecord); ok && k.KeyDown && k.Char != 0 {
				b.WriteRune(k.Char)
			}
		}
		return b.String()
	})
}

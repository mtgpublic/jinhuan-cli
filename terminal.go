package main

import (
	"bytes"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"os"
)

// Bubble Tea's alternate-screen diff skips unchanged rows with LF. Some
// consoles also wrap wide glyphs at the right edge, shifting every later
// change down. Anchor each changed row explicitly and erase its previous text.
type terminalOutput struct{ *os.File }

func absoluteRows(frame []byte) []byte {
	if !bytes.HasPrefix(frame, []byte(ansi.CursorHomePosition)) || !bytes.Contains(frame, []byte{'\n'}) {
		return frame
	}
	var out bytes.Buffer
	out.Grow(len(frame))
	out.WriteString("\x1b[?7l")
	for i, row := range bytes.Split(frame[len(ansi.CursorHomePosition):], []byte{'\n'}) {
		row = bytes.Trim(row, "\r")
		if len(row) == 0 {
			continue
		}
		// The renderer always restores the cursor on the final line, even if skipped.
		if i > 0 && bytes.Equal(row, []byte(ansi.CursorPosition(0, i+1))) {
			continue
		}
		fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K", i+1)
		out.Write(row)
	}
	out.WriteString("\x1b[?7h")
	return out.Bytes()
}
func (t terminalOutput) Write(b []byte) (int, error) {
	_, err := t.File.Write(absoluteRows(b))
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

func windowBounds(w, h int) (int, int) { return min(1000, max(1, w)), min(500, max(1, h)) }

func validWindow(_ tea.Model, msg tea.Msg) tea.Msg {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		size.Width, size.Height = windowBounds(size.Width, size.Height)
		return size
	}
	return msg
}

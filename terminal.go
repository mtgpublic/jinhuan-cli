package main

import (
	"bytes"
	"fmt"
	"os"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Bubble Tea's alternate-screen diff skips unchanged rows with LF. Some
// consoles also wrap wide glyphs at the right edge, shifting every later
// change down. Anchor each changed row explicitly and erase its previous text.
type terminalOutput struct {
	*os.File
	mu      sync.Mutex
	layouts map[int]string
}

// paint attaches a complete opaque Sixel image to its last occupied row.
// Erasing that row or reprinting its padding before every frame exposes a
// black strip while the terminal parses the image. Keep only the placement
// and raster dimensions, never the frame pixels.
func (t *terminalOutput) replacement(i int, row []byte) []byte {
	previous := t.layouts[i]
	delete(t.layouts, i)
	start := bytes.Index(row, []byte("\x1b7\x1b["))
	if start < 0 {
		return nil
	}
	graphic := bytes.TrimSuffix(row[start:], []byte(ansi.EraseLineRight))
	if !bytes.HasSuffix(graphic, []byte("\x1b\\\x1b8")) || bytes.Count(graphic, []byte("\x1b7")) != 1 {
		return nil
	}
	header := bytes.Index(graphic, []byte("\x1bP0;1q\""))
	if header < 0 {
		return nil
	}
	palette := bytes.IndexByte(graphic[header:], '#')
	if palette < 0 {
		return nil
	}
	layout := string(row[:start+header+palette])
	if t.layouts == nil {
		t.layouts = make(map[int]string)
	}
	t.layouts[i] = layout
	if previous == layout {
		return graphic
	}
	return nil
}

func (t *terminalOutput) absoluteRows(frame []byte) []byte {
	if !bytes.HasPrefix(frame, []byte(ansi.CursorHomePosition)) || !bytes.Contains(frame, []byte{'\n'}) {
		clear(t.layouts)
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
		if graphic := t.replacement(i, row); graphic != nil {
			out.Write(graphic)
			continue
		}
		fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K", i+1)
		out.Write(row)
	}
	out.WriteString("\x1b[?7h")
	return out.Bytes()
}
func (t *terminalOutput) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, err := t.File.Write(t.absoluteRows(b))
	if err != nil {
		clear(t.layouts)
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

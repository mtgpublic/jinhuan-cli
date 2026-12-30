package main

import (
	"image"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

const bodyIndent = "     "

// A visual row is identified by its message and position within the block.
// Keep soft wraps out of the clipboard, but preserve explicit line breaks.
type bodyLine struct {
	id, row int
	text    string
	wrapped bool
}

func (line bodyLine) contains(x int) bool {
	return x >= len(bodyIndent) && x < len(bodyIndent)+ansi.StringWidth(line.text)
}

type textSelection struct {
	rows     []bodyLine
	start    image.Point
	dragging bool
	spans    map[bodyLine][2]int
	text     string
}

// Snap either half of a wide character to the entire grapheme.
func (line bodyLine) cluster(x int) (int, int) {
	col := len(bodyIndent)
	g := uniseg.NewGraphemes(line.text)
	for g.Next() {
		col += g.Width()
		if x < col {
			return g.Positions()
		}
	}
	return len(line.text), len(line.text)
}

func (s *textSelection) extend(pt image.Point) {
	s.spans = make(map[bodyLine][2]int)
	s.text = ""
	a, b := s.start, pt
	if a == b {
		return
	}
	if a.Y > b.Y || a.Y == b.Y && a.X > b.X {
		a, b = b, a
	}
	var out strings.Builder
	for y := max(0, a.Y); y <= b.Y && y < len(s.rows); y++ {
		line := s.rows[y]
		if line.id == 0 {
			continue
		}
		from, to := 0, len(line.text)
		if y == a.Y {
			from, _ = line.cluster(a.X)
		}
		if y == b.Y {
			if b.X < len(bodyIndent) {
				break
			}
			_, to = line.cluster(b.X)
		}
		if from == to && line.text != "" {
			continue
		}
		if out.Len() > 0 && !line.wrapped {
			out.WriteByte('\n')
		}
		out.WriteString(line.text[from:to])
		s.spans[line] = [2]int{from, to}
	}
	s.text = out.String()
}

func (s *textSelection) highlight(line bodyLine) string {
	span, ok := s.spans[line]
	if !ok {
		return bodyIndent + light(line.text)
	}
	i, j := span[0], span[1]
	return bodyIndent + light(line.text[:i]) + active(line.text[i:j]) + light(line.text[j:])
}

func (m *model) selectionMouse(v tea.MouseMsg) (bool, tea.Cmd) {
	s := m.selection
	if s.dragging && (v.Action == tea.MouseActionMotion || v.Action == tea.MouseActionRelease) {
		s.extend(image.Pt(v.X, v.Y-m.feedTop()))
		if v.Action == tea.MouseActionRelease {
			s.dragging = false
			if s.text == "" {
				m.selection = nil
			}
		}
		return true, nil
	}
	if v.Action == tea.MouseActionPress {
		if v.Button == tea.MouseButtonRight && s.text != "" {
			return true, m.copySelection()
		}
		if v.Button == tea.MouseButtonLeft && m.hit(v.X, v.Y).action == "copySelection" {
			m.down = target{action: "copySelection"}
			m.origin = image.Pt(v.X, v.Y)
			return true, nil
		}
		m.selection = nil
	}
	if v.Action == tea.MouseActionRelease && m.down.action == "copySelection" {
		m.down = target{}
		if m.origin == image.Pt(v.X, v.Y) && m.hit(v.X, v.Y).action == "copySelection" {
			return true, m.copySelection()
		}
		return true, nil
	}
	return false, nil
}

func (m *model) copySelection() tea.Cmd {
	text := m.selection.text
	m.selection = nil
	return m.copyText(text)
}

func (m *model) canCopyBody() bool {
	for _, msg := range m.room().messages {
		if msg.ID == m.contextID {
			return !msg.Deleted && msg.Body != ""
		}
	}
	return false
}

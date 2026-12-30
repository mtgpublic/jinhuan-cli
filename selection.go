package main

import (
	"image"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

const bodyIndent = "     "

// A visual row is identified by its message and position within the block.
// Keep soft wraps out of the clipboard, but preserve explicit line breaks.
type bodyLine struct {
	id, row, offset, left int
	text                  string
	wrapped               bool
}

func (line bodyLine) contains(x int) bool {
	return x >= line.left && x < line.left+ansi.StringWidth(line.text)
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
	col := line.left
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
			if b.X < line.left {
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
		return strings.Repeat(" ", line.left) + light(line.text)
	}
	i, j := span[0], span[1]
	return strings.Repeat(" ", line.left) + light(line.text[:i]) + active(line.text[i:j]) + light(line.text[j:])
}

type bodyClick struct {
	line   bodyLine
	column int
	count  int
	at     time.Time
}

// Keep letters and numbers together, and select a continuous CJK phrase
// without swallowing adjacent punctuation or a Latin username.
func wordClass(r rune) int {
	switch {
	case unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana):
		return 1
	case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_':
		return 2
	case unicode.IsSpace(r):
		return 3
	}
	return 0
}

func (line bodyLine) word(x int) (int, int) {
	start, end := line.cluster(x)
	r, _ := utf8.DecodeRuneInString(line.text[start:])
	class := wordClass(r)
	if class == 0 {
		return start, end
	}
	g := uniseg.NewGraphemes(line.text)
	left := 0
	for g.Next() {
		i, j := g.Positions()
		r, _ := utf8.DecodeRuneInString(g.Str())
		if wordClass(r) != class {
			if i >= end {
				break
			}
			left = j
		} else if i >= start {
			end = j
		}
	}
	return left, end
}

func (m *model) bodyClickReleased(s *textSelection) {
	row := s.rows[s.start.Y]
	m.focusID = row.id
	last := m.lastClick
	start, end := row.cluster(s.start.X)
	count := 1
	if last.line == row && last.column == start && time.Since(last.at) < 400*time.Millisecond {
		count = last.count%3 + 1
	}
	m.lastClick = bodyClick{row, start, count, time.Now()}
	switch count {
	case 1:
		m.selection = nil
		return
	case 2:
		start, end = row.word(s.start.X)
	case 3:
		start, end = 0, len(row.text)
	}
	s.text = row.text[start:end]
	s.spans[row] = [2]int{start, end}
}

func (s *textSelection) contains(x, y int) bool {
	if y < 0 || y >= len(s.rows) {
		return false
	}
	row := s.rows[y]
	span, ok := s.spans[row]
	if !ok || !row.contains(x) {
		return false
	}
	start, _ := row.cluster(x)
	return start >= span[0] && start < span[1]
}

func (m *model) selectionMouse(v tea.MouseMsg) (bool, tea.Cmd) {
	s := m.selection
	if s.dragging && (v.Action == tea.MouseActionMotion || v.Action == tea.MouseActionRelease) {
		s.extend(image.Pt(v.X, v.Y-m.feedTop()))
		if v.Action == tea.MouseActionRelease {
			s.dragging = false
			if image.Pt(v.X, v.Y-m.feedTop()) == s.start {
				m.bodyClickReleased(s)
			} else {
				m.lastClick = bodyClick{}
				if s.text == "" {
					m.selection = nil
				}
			}
		}
		return true, nil
	}
	if v.Action == tea.MouseActionPress {
		if v.Button == tea.MouseButtonRight && s.text != "" && s.contains(v.X, v.Y-m.chatTop) {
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

package main

import (
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"
)

func (m *model) draftHeight() int {
	if m.h < 16 {
		return 1
	}
	return 3
}

type draftRow struct {
	text  string
	start int // rune position in the original textinput
}

// Keep the existing single-message editor and wrap by grapheme for display.
// The final empty row is needed when the cursor follows an exactly full line.
func (m *model) wrappedDraft() ([]draftRow, int) {
	value := simple(m.input.Value())
	width := max(4, m.w-7)
	rows := []draftRow{{}}
	g := uniseg.NewGraphemes(value)
	x, pos, current := 0, 0, 0
	for g.Next() {
		part := g.Str()
		if x+g.Width() > width || part == "\n" {
			if part == "\n" {
				pos++
			}
			rows = append(rows, draftRow{start: pos})
			x = 0
			if part == "\n" {
				continue
			}
		}
		rows[len(rows)-1].text += part
		x += g.Width()
		pos += utf8.RuneCountInString(part)
	}
	if x == width {
		rows = append(rows, draftRow{start: pos})
	}
	for i, r := range rows {
		if r.start <= m.input.Position() {
			current = i
		}
	}
	first := max(0, current-m.draftHeight()+1)
	return rows[first:min(first+m.draftHeight(), len(rows))], current - first
}

var draftCursor = lipgloss.NewStyle().Reverse(true).Render

func (m *model) draftRows() []string {
	if m.draftHeight() == 1 {
		return []string{m.draftLine()}
	}
	rows, current := m.wrappedDraft()
	out := make([]string, m.draftHeight())
	for i, r := range rows {
		prefix := line("  │ ")
		if i == 0 {
			prefix = "  " + sky("› ")
		}
		if m.input.Value() == "" {
			out[i] = m.draftLine()

			break
		}
		if i != current || !m.typing {
			out[i] = prefix + light(r.text)
			continue
		}
		pos := m.input.Position() - r.start
		g := uniseg.NewGraphemes(r.text)
		cursor := draftCursor(" ")
		for g.Next() {
			pos -= utf8.RuneCountInString(g.Str())
			if pos < 0 {
				before, after := g.Positions()
				cursor = light(r.text[:before]) + draftCursor(g.Str()) + light(r.text[after:])
				break
			}
		}
		if pos >= 0 {
			cursor = light(r.text) + cursor
		}
		out[i] = prefix + cursor
	}
	for i := len(rows); i < len(out); i++ {
		out[i] = line("  │")
	}
	return out
}
func (m *model) draftClick(x, y int) {
	if m.draftHeight() == 1 {
		return
	}
	rows, _ := m.wrappedDraft()
	if y >= len(rows) {
		m.input.CursorEnd()
		return
	}
	row := rows[y]
	pos := row.start
	g := uniseg.NewGraphemes(row.text)
	for g.Next() {
		if x < g.Width() {
			break
		}
		x -= g.Width()
		pos += utf8.RuneCountInString(g.Str())
	}
	m.input.SetCursor(pos)
}

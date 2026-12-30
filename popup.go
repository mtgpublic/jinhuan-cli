package main

import (
	"image"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Render the conversation and the sheet in one terminal frame. Sixel coordinates
// are absolute, so resolve the reserved image rows only after composition.
func (m *model) popup(p *panel) bool {
	return p != nil && (m.mode == "chat" || m.mode == "demo") && !m.zoom && p.editor == nil
}
func (m *model) panelHeight(p *panel) int {
	if !m.popup(p) {
		return m.h
	}
	h := min(max(7, m.h/2), max(6, len(p.rows)+4))
	if p.field != nil {
		h = 6
	}
	if p.pack != nil || p.grid != nil || p.image != nil || p.previewKey != "" {
		h = max(10, m.h*3/5)
	}
	if p.grid != nil && !p.grid.list {
		h = min(h, 4+4*m.gridRows(p))
	}
	return min(h, max(7, m.h-m.popupFooter()-3))
}
func (m *model) popupFooter() int {
	if m.h < 14 {
		return 0
	}
	return 2
}
func (m *model) panelTop() int {
	if !m.popup(m.page) {
		return 0
	}
	return m.h - m.popupFooter() - m.panelHeight(m.page)
}
func (m *model) aboveSheet(top int) []string {
	var lines []string
	if top > 0 {
		if top >= 5 {
			lines = append(lines, m.header())
		}
		lines = append(lines, m.feed(m.w, top-len(lines))...)
		// The history is scrollable, but clicks must not activate links behind the popup.
		m.targets = nil
		for len(lines) < top {
			lines = append(lines, "")
		}
	}
	return lines
}

func (m *model) panelTitle(p *panel, title string) string {
	if m.popup(p) {
		return active(fit(title, m.w-15)) + sky("[关闭] [返回] ")
	}
	return between(title, sky("[返回] "), m.w-1)
}

func (m *model) panelView() string {
	top := m.panelTop()
	lines := m.aboveSheet(top)
	lines = append(lines, m.panelRows()...)
	if top > 0 && m.popupFooter() > 0 {
		lines = append(lines, m.composerBar(len(lines), "", true), m.draftLine())
	}
	m.paint(lines)
	return screen(lines, m.w, m.h)
}
func (m *model) draftLine() string {
	if m.typing {
		return " " + mint(">") + " " + m.input.View()
	}
	if m.input.Value() != "" {
		return " " + muted(">  ") + light(simple(m.input.Value()))
	}
	return " " + muted(">  写点什么…")
}

func (m *model) composerBar(y int, label string, popup bool) string {
	w := m.w - 1
	r := m.room()
	hasDraft := !popup && (m.input.Value() != "" || r.file != nil)
	right := ""
	addRight := func(text, key string) {
		end := w - ansi.StringWidth(right)
		x := end - ansi.StringWidth(text)
		m.targets = append(m.targets, region{image.Rect(x, y, end, y+1), target{action: key}})
		right = " " + text + right
	}
	if !popup && m.selection != nil && m.selection.text != "" {
		addRight(active("[复制]"), "copySelection")
		label = "Ctrl+C 或右键"
	} else if hasDraft {
		addRight(mint("[发送]"), "send")
	}
	if !popup && m.readingHistory() {
		addRight(active("[回到底部]"), "latest")
	}
	available := w - ansi.StringWidth(right)
	left := ""
	add := func(name, key string) {
		x := ansi.StringWidth(left)
		button := "[" + name + "]"
		end := x + ansi.StringWidth(button)
		if end > available {
			return
		}
		m.targets = append(m.targets, region{image.Rect(x, y, end, y+1), target{action: key}})
		if popup && m.sheetAction == key {
			left += active(button)
		} else {
			left += sky(button)
		}
	}
	add("菜单", "more")
	if !popup && r.file != nil && r.file.source == nil {
		add("附件", "draftMenu")
	}
	add("表情", "emojiPicker")
	if available-ansi.StringWidth(left) >= 10 && m.w >= 64 {
		add("收藏表情", "stickerList")
	} else {
		add("收藏", "stickerList")
	}
	if m.w >= 80 {
		add("我的表情", "savedEmoji")
	}
	space := available - ansi.StringWidth(left)
	mid := ""
	if space > 0 {
		if m.status != "" && !popup {
			mid = gold(" " + simple(m.status) + " ")
		} else if label != "" {
			if ansi.StringWidth(label) >= space-1 {
				mid = muted(label)
			} else {
				mid = muted(" " + label + " ")
			}
		}
		mid = fit(mid+line(strings.Repeat("─", max(0, space-ansi.StringWidth(mid)))), space)
	}
	return left + mid + right
}

func (m *model) shortcut(key string) tea.Cmd {
	closeOnly := m.page != nil && m.sheetAction == key
	m.page = nil
	m.sheetAction = ""
	if closeOnly || key == "closeSheet" {
		return nil
	}
	m.sheetAction = key
	switch key {
	case "more":
		return m.mainMenu()
	case "emojiPicker":
		return m.emojiMenu(message{})
	case "savedEmoji":
		return m.myEmoji()
	case "stickerList":
		return m.stickerList()
	}
	return nil
}

func (m *model) popupMouse(v tea.MouseMsg) tea.Cmd {
	top := m.panelTop()
	if top == 0 {
		return m.panelMouse(v)
	}
	y := v.Y - top
	if v.X < 0 || v.X >= m.w || v.Y < 0 || v.Y >= m.h || m.h < 10 || m.w < 38 {
		return nil
	}
	if y < 0 {
		if v.Button == tea.MouseButtonWheelUp {
			return m.moveRows(3)
		}
		if v.Button == tea.MouseButtonWheelDown {
			return m.moveRows(-3)
		}
	}
	if y < 0 || y >= m.panelHeight(m.page) || y == 0 && v.X >= m.w-15 && v.X < m.w-9 {
		action := "closeSheet"
		if hit := m.hit(v.X, v.Y); hit.action != "" {
			action = hit.action
		}
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			m.pressedPanel = nil
			m.down = target{action: action}
			m.origin = image.Pt(v.X, v.Y)
		} else if v.Action == tea.MouseActionRelease {
			same := m.down.action == action && m.origin == image.Pt(v.X, v.Y)
			m.down = target{}
			m.pressedPanel = nil
			if same {
				return m.shortcut(action)
			}
		}
		return nil
	}
	m.down = target{}
	v.Y = y
	return m.panelMouse(v)
}

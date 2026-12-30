package main

import (
	"context"
	"image"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func mouseAt(t *testing.T, m *model, point image.Point, action tea.MouseAction, button tea.MouseButton) {
	t.Helper()
	_, cmd := m.Update(tea.MouseMsg{X: point.X, Y: point.Y, Action: action, Button: button})
	runCmd(t, m, cmd)
}

func TestBodySelection(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.w, m.h = 38, 22
	m.input.SetValue("保留草稿")
	first := "中👩‍💻" + strings.Repeat("长句", 10) + "\n\n下一行"
	m.room().messages = []message{{ID: 1, Body: first}, {ID: 2, Body: "终点abc"}}
	m.View()
	var a, b image.Point
	for i, line := range m.bodyRows {
		if strings.HasPrefix(line.text, "中") {
			a = image.Pt(6, i+m.feedTop())
		}
		if line.id == 2 {
			b = image.Pt(7, i+m.feedTop())
		}
	}
	for _, pair := range [][2]image.Point{{a, b}, {b, a}} {
		mouseAt(t, m, pair[0], tea.MouseActionPress, tea.MouseButtonLeft)
		mouseAt(t, m, pair[1], tea.MouseActionMotion, tea.MouseButtonLeft)
		m.View()
		mouseAt(t, m, pair[1], tea.MouseActionRelease, tea.MouseButtonLeft)
		if m.selection == nil || m.selection.text != first+"\n终点" || m.scroll != 0 || !strings.Contains(m.View(), "[复制]") {
			t.Fatalf("selection: %+v", m.selection)
		}
		m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if m.input.Value() != "保留草稿" || m.selection != nil {
			t.Fatal("cancelled selection affected draft")
		}
	}
}

func TestSheetClicks(t *testing.T) {
	for _, wh := range [][2]int{{38, 10}, {48, 18}, {100, 40}} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.w, m.h = wh[0], wh[1]
		m.input.SetValue("草稿")
		click := func(pt image.Point) {
			t.Helper()
			mouseAt(t, m, pt, tea.MouseActionPress, tea.MouseButtonLeft)
			mouseAt(t, m, pt, tea.MouseActionRelease, tea.MouseButtonLeft)
			m.View()
		}
		m.View()
		click(findButton(t, m, "more", 0, 0))
		menu := m.page
		if menu == nil || !strings.Contains(m.View(), "壁纸") {
			t.Fatal("missing conversation above sheet", m.View())
		}
		mouseAt(t, m, image.Pt(2, 1), tea.MouseActionPress, tea.MouseButtonWheelUp)
		if !m.readingHistory() || menu != m.page {
			t.Fatal("wheel did not move chat")
		}
		m.searchBox()
		m.View()
		click(image.Pt(m.w-5, m.panelTop()))
		if m.page != menu {
			t.Fatal("back")
		}
		if m.popupFooter() > 0 {
			click(findButton(t, m, "stickerList", 0, 0))
			if m.page == nil || m.page.back != nil || !strings.HasPrefix(m.page.title, "收藏的表情") {
				t.Fatal("switch sheet")
			}
		}
		click(image.Pt(m.w-13, m.panelTop()))
		if m.page != nil || m.input.Value() != "草稿" {
			t.Fatal("close")
		}
		m.room().messages = nil
		m.mainMenu()
		rows := strings.Split(m.View(), "\n")
		if !strings.Contains(rows[m.panelTop()], "[关闭]") {
			t.Fatal("misaligned empty room")
		}
		click(image.Pt(1, 0))
		if m.page != nil {
			t.Fatal("outside click")
		}
	}
}

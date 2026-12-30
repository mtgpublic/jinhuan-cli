package main

import (
	"context"
	"image"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestSlashCommands(t *testing.T) {
	for _, q := range []string{"g", "G", "group", "切换群聊", "切群", "群聊选择", "换群"} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.typing = true
		m.key(letter("/"))
		if frame := ansi.Strip(m.View()); !strings.Contains(frame, "/g") || !strings.Contains(frame, "/h") || !strings.Contains(frame, "壁纸") {
			t.Fatal(frame)
		}
		m.key(letter(q))
		m.key(tea.KeyMsg{Type: tea.KeyEnter})
		if !m.menu || m.slash != nil || m.sending || m.input.Value() != "" {
			t.Fatal(q)
		}
		m.key(letter("2"))
		if m.g != 2 {
			t.Fatal("group")
		}
	}
	for _, q := range []string{"/h", "/帮助", "/help"} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.key(letter(q))
		m.key(tea.KeyMsg{Type: tea.KeyEnter})
		if !m.help || m.sending {
			t.Fatal(q)
		}
	}
}
func TestSlashNavigation(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.input.SetValue("草稿")
	m.room().reply = 119446
	m.key(letter("/"))
	m.key(tea.KeyMsg{Type: tea.KeyDown})
	m.key(tea.KeyMsg{Type: tea.KeyTab})
	if m.slash.field.Value() != "h" {
		t.Fatal("completion")
	}
	m.key(tea.KeyMsg{Type: tea.KeyEsc})
	if m.slash != nil || m.input.Value() != "草稿" || m.room().reply != 119446 {
		t.Fatal("draft lost")
	}
	m.key(letter("/"))
	m.key(letter("b"))
	if m.masked || m.slash == nil {
		t.Fatal("shortcut leak")
	}
	m.key(tea.KeyMsg{Type: tea.KeyBackspace})
	m.key(letter("无此命令"))
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.sending || !strings.Contains(m.View(), "无匹配命令") {
		t.Fatal("sent unknown command")
	}
	m.key(tea.KeyMsg{Type: tea.KeyEsc})
	m.key(letter("/search"))
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.page == nil || m.page.field == nil || m.input.Value() != "草稿" {
		t.Fatal("search")
	}
}
func TestSlashMouse(t *testing.T) {
	for _, w := range []int{38, 64, 120} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.key(letter("/"))
		m.Update(tea.WindowSizeMsg{Width: w, Height: 10})
		m.View()
		top, _, _ := m.slashRange(len(m.slashItems()))
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Y: top})
		if m.slash.pick != 1 {
			t.Fatal("wheel")
		}
		clickAt(m, image.Pt(6, top+1))
		if !m.help || m.slash != nil {
			t.Fatal(w)
		}
	}
}
func TestSlashLiteral(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		bot       bool
	}{{"今天/明天", "今天/明天", false}, {"//g", "/g", false}, {"/img /tmp/a.png", "/img /tmp/a.png", false}, {"/help", "/help", true}, {"/ping", "/ping", true}} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.bot = tc.bot
		for _, r := range tc.raw {
			m.key(letter(string(r)))
		}
		if m.slash != nil || m.input.Value() != tc.want {
			t.Fatalf("%s -> %s", tc.raw, m.input.Value())
		}
	}
}

func TestAuthorAndComposer(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.Update(tea.WindowSizeMsg{Width: 44, Height: 32})
	m.typing = true
	m.input.SetValue(strings.Repeat("消息", 18) + "完成")
	m.input.CursorEnd()
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "@island") || strings.Contains(view, "#11944") || !strings.Contains(view, "完成") {
		t.Fatal(view)
	}
	if m.draftHeight() != 3 {
		t.Fatal("composer height")
	}
	clickAt(m, image.Pt(4, m.inputRow()+1))
	if m.input.Position() != 18 {
		t.Fatal("cursor", m.input.Position())
	}
	m.key(letter("插入"))
	if !strings.HasPrefix(m.input.Value(), strings.Repeat("消息", 9)+"插入") {
		t.Fatal(m.input.Value())
	}
}

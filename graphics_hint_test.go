package main

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestStartupGraphicsHint(t *testing.T) {
	for _, tc := range []struct {
		reply, mode string
		want        bool
	}{
		{"", "", true}, {"\x1b[?1;2c", "", true}, {"\x1b[?62;4;6c", "", false},
		{"", "blocks", false}, {"", "sixel", false},
	} {
		if needsGraphicsHint(capabilities(tc.reply, tc.mode == "sixel"), tc.mode) != tc.want {
			t.Fatalf("%+v", tc)
		}
	}
	for _, mode := range []string{"start", "login", "name", "demo"} {
		m := newModel(context.Background(), defaultSite, mode)
		m.w, m.h = 38, 10
		m.graphicsHint = true
		m.announcement = true
		m.Update(tea.WindowSizeMsg{Width: 38, Height: 10})
		if !m.graphicsHint || strings.Contains(m.View(), graphicsAdvice) {
			t.Fatal(mode)
		}
		m.announcement = false
		frame := ansi.Strip(m.View())
		if !strings.Contains(frame, "升级或换用支持 Sixel 的终端") || !strings.Contains(frame, "高清图") {
			t.Fatal(frame)
		}
		if mode == "start" {
			m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 4, Y: 4})
			if m.mode != "name" {
				t.Fatal(m.mode)
			}
		} else {
			m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
			if mode == "name" && m.input.Value() != "a" {
				t.Fatal("lost first key")
			}
		}
		m.Update(tea.WindowSizeMsg{Width: 90, Height: 26})
		if m.graphicsHint || strings.Contains(m.View(), graphicsAdvice) {
			t.Fatal(m.View())
		}
	}
}

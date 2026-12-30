package main

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func rightMessage(t *testing.T, m *model, id int) {
	t.Helper()
	m.View()
	for y, got := range m.hits {
		if got != id {
			continue
		}
		x := 5
		for _, r := range m.targets {
			if r.id == id && r.Min.Y == y+m.feedTop() {
				x = r.Min.X
				break
			}
		}
		for _, a := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
			_, cmd := m.Update(tea.MouseMsg{Action: a, Button: tea.MouseButtonRight, X: x, Y: y + m.feedTop()})
			runCmd(t, m, cmd)
		}
		if m.page == nil {
			t.Fatal("no context menu", id, m.status)
		}
		return
	}
	t.Fatal("message not visible", id)
}

func TestChatSides(t *testing.T) {
	for _, w := range []int{38, 52, 100} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.w, m.h = w, 42
		frame := ansi.Strip(m.View())
		if !strings.Contains(frame, "晴川 @me") || strings.Contains(frame, "你 @me") || strings.Contains(frame, "+1") {
			t.Fatal(frame)
		}
		if findButton(t, m, "mention", 119449, 0).X <= w/2 || findButton(t, m, "mention", 119448, 0).X != 2 {
			t.Fatal(frame)
		}
		y := len(m.bodyRows) - 1
		l := m.bodyRows[y]
		if l.left != w-2-ansi.StringWidth(l.text) {
			t.Fatal(l)
		}
		for i, action := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionMotion, tea.MouseActionRelease} {
			m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: action, X: l.left + []int{0, 7, 7}[i], Y: m.feedTop() + y})
		}
		if m.selection == nil || m.selection.text != "这张我想" {
			t.Fatal("selection", m.selection)
		}
		m.selection = nil
		m.cell = cellSize{8, 16}
		m.room().messages[2].Mine = true
		m.View()
		clickAt(m, findButton(t, m, "photo", 119448, 1))
		if !m.zoom || m.index != 1 {
			t.Fatal("album")
		}
	}
}

func TestLocalOwnMenu(t *testing.T) {
	a, b := localParticipant(t, "testuser"), localParticipant(t, "testpeer")
	msg, err := a.s.post(8, "编辑之前", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.w, a.h = 38, 14
	a.input.SetValue("保留草稿")
	clickMessage(t, b, "menu", msg.ID)
	for _, item := range b.page.rows {
		if item.label == "编辑消息" || item.label == "撤回" {
			t.Fatal("peer action", item.label)
		}
	}
	clickMessage(t, a, "menu", msg.ID)
	choose(t, a, "编辑消息")
	if a.page.field.Value() != msg.Body {
		t.Fatal("missing initial text")
	}
	fieldClick(t, a, "编辑之后")
	check := func(deleted bool) {
		h, e := b.s.read(8, 0, 0, 0)
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range h.Items {
			if v.ID == msg.ID {
				if v.Deleted != deleted || !deleted && v.Body != "编辑之后" {
					t.Fatal(v)
				}
				return
			}
		}
		if !deleted {
			t.Fatal("missing edit")
		}
	}
	check(false)
	rightMessage(t, a, msg.ID)
	choose(t, a, "撤回")
	choose(t, a, "取消")
	check(false)
	choose(t, a, "撤回")
	choose(t, a, "确认")
	check(true)
	if !strings.Contains(a.View(), "消息已撤回") || a.input.Value() != "保留草稿" {
		t.Fatal(a.View())
	}
}

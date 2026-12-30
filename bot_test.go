package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func clickControl(t *testing.T, m *model, action string, id int) {
	t.Helper()
	m.View()
	runCmd(t, m, clickAt(m, findButton(t, m, action, id, 0)))
}

func checkBot(t *testing.T, a, b *model) {
	for _, m := range []*model{a, b} {
		m.w, m.h = 108, 38
		m.input.SetValue("主群草稿")
		clickControl(t, m, "more", 0)
		choose(t, m, "BOT 空间")
		panelContains(t, m, "返回群聊")
		if !m.bot || m.input.Value() != "" {
			t.Fatal("draft leaked")
		}
	}
	path := filepath.Join(t.TempDir(), "群聊 图片.png")
	if e := os.WriteFile(path, dusk, 0600); e != nil {
		t.Fatal(e)
	}
	a.typing = true
	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path), Paste: true})
	runCmd(t, a, cmd)
	if a.room().file == nil || a.input.Value() != "" {
		t.Fatal(a.status, a.input.Value())
	}
	a.input.SetValue("机器人图片")
	clickControl(t, a, "send", 0)
	if len(a.room().messages) == 0 {
		t.Fatal(a.status)
	}
	first := a.room().messages[a.room().current()]
	if !first.BotSpace || len(first.pics()) != 1 || first.Body != "机器人图片" {
		t.Fatal(first)
	}
	b.lastRead = time.Time{}
	runCmd(t, b, b.refresh(0))
	clickControl(t, b, "photo", first.ID)
	if !b.zoom {
		t.Fatal("photo")
	}
	b.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	rightMessage(t, b, first.ID)
	choose(t, b, "回复")
	b.input.SetValue("机器人回复")
	clickControl(t, b, "send", 0)
	reply := b.room().messages[b.room().current()]
	if reply.Reply == nil || reply.Reply.ID != first.ID || !reply.BotSpace {
		t.Fatal(b.status, reply)
	}
	a.lastRead = time.Time{}
	runCmd(t, a, a.refresh(0))
	rightMessage(t, a, reply.ID)
	choose(t, a, "+1 复读")
	if len(a.room().messages) < 3 {
		t.Fatal(a.status)
	}
	clickControl(t, a, "more", 0)
	choose(t, a, "查看机器人指令")
	if a.input.Value() != "/help" {
		t.Fatal("help draft")
	}
	clickControl(t, a, "send", 0)
	if a.help || a.input.Value() != "" {
		t.Fatal("help not sent")
	}
	clickControl(t, a, "more", 0)
	choose(t, a, "BOT 成员与操作记录")
	choose(t, a, "标记成员")
	for _, item := range a.page.rows {
		if strings.Contains(item.label, "fixture-704") {
			choose(t, a, item.label)
			break
		}
	}
	choose(t, a, "标记 BOT")
	choose(t, a, "确认")
	clickControl(t, a, "more", 0)
	choose(t, a, "BOT 成员与操作记录")
	panelContains(t, a, "标记 @fixture-704")
	choose(t, a, "移回群聊 @fixture-704")
	choose(t, a, "确认")
	panelContains(t, a, "移回 @fixture-704")
	if strings.Contains(a.View(), "移回群聊 @fixture-704") {
		t.Fatal("still marked")
	}
	a.page = nil
	a.input.SetValue("空间草稿")
	runCmd(t, a, clickAt(a, image.Pt(3, 0)))
	if a.bot || a.input.Value() != "主群草稿" {
		t.Fatal(a.View())
	}
	for _, msg := range a.room().messages {
		if msg.ID == first.ID || msg.ID == reply.ID || msg.Body == "机器人回复" {
			t.Fatal("message leaked", msg)
		}
	}
	clickControl(t, a, "more", 0)
	choose(t, a, "BOT 空间")
	if a.input.Value() != "空间草稿" || len(a.room().messages) < 3 {
		t.Fatal(a.View())
	}
	clickControl(t, a, "more", 0)
	choose(t, a, "返回群聊")
	if a.bot {
		t.Fatal("menu return")
	}
}

package main

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestReplyPreview(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.Update(tea.WindowSizeMsg{Width: 38, Height: 16})
	r := m.room()
	r.messages = []message{{ID: 1, Body: strings.Repeat("这是一段长消息", 20) + "末尾", User: user{Name: "小明"}}}
	m.key(letter("r"))
	m.key(letter("草稿"))
	m.status = "发送失败"
	if frame := ansi.Strip(m.View()); !strings.Contains(frame, "回复 小明") || !strings.Contains(frame, "这是一段长消息") || !strings.Contains(frame, "草稿") {
		t.Fatal(frame)
	}
	clickAt(m, findButton(t, m, "showReply", 1, 0))
	if m.page == nil || !strings.Contains(m.page.rows[len(m.page.rows)-1].label, "末尾") {
		t.Fatal(m.View())
	}
	m.backPanel()
	m.View()
	clickAt(m, findButton(t, m, "cancelReply", 1, 0))
	if r.reply != 0 || m.input.Value() != "草稿" {
		t.Fatal("cancel")
	}
	m.typing = false
	m.key(letter("r"))
	runCmd(t, m, m.submit())
	if r.reply != 0 || r.messages[1].Reply == nil {
		t.Fatal("demo reply")
	}
	frame := ansi.Strip(m.View())
	if !strings.Contains(frame, "│ 回复 小明") || !strings.Contains(frame, "│ 这是一段长消息") {
		t.Fatal(frame)
	}
	clickAt(m, findButton(t, m, "jump", 1, 0))
	if r.selected != 1 {
		t.Fatal("jump")
	}
}
func TestReplyAttachmentAndRemoval(t *testing.T) {
	for _, tc := range []struct {
		ref   replyRef
		label string
	}{
		{replyRef{Image: true}, "[图片]"},
		{replyRef{File: "报价.pdf"}, "[文件] 报价.pdf"},
		{replyRef{Expired: true}, "已过期"},
		{replyRef{Deleted: true, Text: "旧内容"}, "已撤回"},
	} {
		if s := tc.ref.content(); !strings.Contains(s, tc.label) || strings.Contains(s, "旧内容") {
			t.Fatal(s)
		}
	}
	m := newModel(context.Background(), defaultSite, "demo")
	r := m.room()
	r.beginReply(r.messages[0])
	r.merge([]message{{ID: r.reply, Deleted: true}})
	r.messages = nil
	if !strings.Contains(m.View(), "原消息已撤回") {
		t.Fatal(m.View())
	}
}

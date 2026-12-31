package main

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestLocalExile(t *testing.T) {
	admin := localParticipant(t, "testpeer")
	target := localParticipant(t, "voter705")
	actor := localParticipant(t, "voter706")
	msg, e := target.s.post(8, "放逐投票目标", 0, nil)
	if e != nil {
		t.Fatal(e)
	}
	clickMessage(t, admin, "menu", msg.ID)
	choose(t, admin, "发起放逐投票")
	choose(t, admin, "确认")
	var id int
	for _, v := range admin.room().messages {
		if v.Exile != nil {
			id = v.ID
		}
	}
	if id == 0 {
		t.Fatal(admin.status, admin.View())
	}
	clickMessage(t, target, "exileNo", id)
	if !strings.Contains(ansi.Strip(target.View()), "已投不同意") {
		t.Fatal(target.View())
	}
	for i, m := range []*model{admin, actor, localParticipant(t, "voter707"), localParticipant(t, "voter708")} {
		clickMessage(t, m, "exileYes", id)
		frame := ansi.Strip(m.View())
		if !strings.Contains(frame, "已投同意") || strings.Contains(frame, "[不同意]") || i == 3 && !strings.Contains(frame, "已通过") {
			t.Fatal(i, frame)
		}
	}
	if _, e = target.s.post(8, "验证禁言", 0, nil); e == nil || !strings.Contains(e.Error(), "禁言") {
		t.Fatal(e)
	}
	clickMessage(t, actor, "menu", msg.ID)
	choose(t, actor, "狱印 · 直接放逐")
	choose(t, actor, "取消")
	if actor.activeGrant().Remaining != 2 {
		t.Fatal("spent before confirmation")
	}
	choose(t, actor, "狱印 · 直接放逐")
	choose(t, actor, "确认")
	if actor.activeGrant() == nil || actor.activeGrant().Remaining != 1 {
		t.Fatal(actor.status, actor.View())
	}
	actor.openSlash("/exile")
	runCmd(t, actor, actor.slashKey(tea.KeyMsg{Type: tea.KeyEnter}))
	choose(t, actor, "fixture-710")
	choose(t, actor, "确认")
	if actor.activeGrant() != nil {
		t.Fatal("grant still visible")
	}
	var list struct{ Groups []group }
	if e := actor.s.call("GET", "/api/chat/groups", nil, &list); e != nil {
		t.Fatal(e)
	}
	actor.groups = list.Groups
	if actor.exileGroup() == nil || actor.activeGrant() != nil {
		t.Fatal(actor.status, actor.View())
	}
}
func TestExilePermissions(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.s = &session{}
	m.groups = []group{{ID: m.g}}
	msg := message{ID: 22, User: user{Name: "小明"}}
	check := func(vote, seal bool) {
		p := &panel{}
		m.exileActions(p, msg)
		var a, b bool
		for _, r := range p.rows {
			a = a || strings.Contains(r.label, "发起放逐")
			b = b || strings.Contains(r.label, "直接放逐")
		}
		if a != vote || b != seal {
			t.Fatal(p.rows)
		}
	}
	check(false, false)
	m.s.manage = true
	grant := &exileGrant{Remaining: 1, Expires: time.Now().Unix() + 600}
	m.groups[0].Grant = grant
	check(true, true)
	msg.Mine = true
	check(false, false)
	msg.Mine = false
	msg.System = "chat_poll"
	check(false, false)
	msg.System = ""
	m.bot = true
	check(false, false)
	m.bot = false
	m.dm = &dmThread{}
	check(false, false)
	m.dm = nil
	m.groups[0].Abyss = &abyssInfo{}
	check(false, false)
	m.groups[0].Abyss = nil
	grant.Expires = 1
	check(true, false)
	msg.System = "chat_exile"
	msg.Exile = &exileVote{State: "open", Expires: 1}
	lines, _, _ := m.messageLines(msg, 36, 20, false)
	if s := strings.Join(lines, ""); !strings.Contains(s, "已结束") || strings.Contains(s, "[同意]") {
		t.Fatal(s)
	}
}

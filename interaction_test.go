package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestContextAndMention(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.h = 40
	m.View()
	right := func() {
		for j, id := range m.hits {
			if id == 119448 {
				m.mouse(tea.MouseMsg{Button: tea.MouseButtonRight, Y: j + m.feedTop()})
				if !strings.Contains(m.View(), "@发送者") {
					t.Fatal("menu missing")
				}
				return
			}
		}
		t.Fatal("missing image hit")
	}
	right()
	m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Y: m.menuY, X: 2})
	if !m.typing || m.room().reply != 119448 {
		t.Fatal("reply target")
	}
	right()
	m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Y: m.menuY, X: 14})
	if m.input.Value() != "@island " {
		t.Fatal(m.input.Value())
	}
	m.key(letter("@"))
	m.key(letter("空"))
	if !strings.Contains(m.View(), "@mountain") {
		t.Fatal("no match")
	}
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.input.Value() != "@island @mountain " || m.sending {
		t.Fatal(m.input.Value())
	}
	m.room().messages[2].Body = "/img private.png"
	m.room().file, _ = preparePaste(dusk)
	m.View()
	right()
	cmd := m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Y: m.menuY, X: 25})
	m.Update(cmd())
	if m.room().messages[4].Body != "/img private.png" || m.room().reply != 119448 || m.input.Value() == "" || m.room().file == nil {
		t.Fatal("repeat touched draft")
	}
}

func TestScrollAndDrag(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.View()
	m.mouse(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Y: 8})
	m.View()
	m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Y: 8})
	m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion, Y: 12})
	if m.room().selected != 119448 || m.scroll != 2 {
		t.Fatal(m.room().selected, m.scroll)
	}
	m.mouse(tea.MouseMsg{Action: tea.MouseActionRelease})
	m.moveRows(-7)
	if m.room().selected != 0 || m.scroll != 0 {
		t.Fatal("not at latest")
	}
}
func TestRestoreHistory(t *testing.T) {
	testLocalDir(t)
	dir := t.TempDir()
	for _, k := range []string{"XDG_CONFIG_HOME", "AppData", "HOME"} {
		t.Setenv(k, dir)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("around") == "42":
			w.Write([]byte(`{"items":[{"id":41},{"id":42},{"id":43}],"more_after":true}`))
		case q.Get("after") == "43":
			w.Write([]byte(`{"items":[{"id":44},{"id":51}]}`))
		case q.Get("view") == "mention":
			w.Write([]byte(`{"members":[{"username":"cat","name":"猫"}]}`))
		default:
			w.Write([]byte(`{"items":[{"id":51}]}`))
		}
	}))
	defer srv.Close()
	start := func(account string) *model {
		m := newModel(context.Background(), srv.URL, "chat")
		m.s = &session{account: account, ctx: m.ctx, origin: srv.URL, native: &nativeClient{client: srv.Client()}}
		m.groups = []group{{ID: 1}, {ID: 2}}
		m.g = 1
		m.openPositions()
		return m
	}
	a := start("a")
	a.g = 2
	a.room().messages = []message{{ID: 42}, {ID: 44}}
	a.room().selected = 42
	a.scroll = 1
	a.remember()
	b := start("a")
	if b.g != 2 || b.scroll != 1 || start("b").g != 1 {
		t.Fatal("wrong account/group")
	}
	b.Update(b.refresh(0)())
	if b.room().current() != 1 || !b.room().ahead || b.room().after != 43 {
		t.Fatal("wrong anchor")
	}
	b.Update(b.refresh(0)())
	if b.room().ahead || len(b.room().messages) != 5 || b.room().selected != 42 {
		t.Fatal("pagination")
	}
	b.Update(b.fetchMembers()())
	b.key(letter("@"))
	b.key(letter("猫"))
	b.key(tea.KeyMsg{Type: tea.KeyTab})
	if b.input.Value() != "@cat " {
		t.Fatal(b.input.Value())
	}
}

func TestSendWhileReading(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	r := m.room()
	m.View()
	m.moveRows(7)
	id, off := r.selected, m.scroll
	if id == 0 || off == 0 {
		t.Fatal("expected a partial message")
	}
	check := func() {
		t.Helper()
		if r.selected != id || m.scroll != off || !strings.Contains(m.View(), "[回到底部]") {
			t.Fatal("lost position", r.selected, m.scroll)
		}
	}
	m.input.SetValue("普通消息")
	runCmd(t, m, m.submit())
	check()
	m.input.SetValue("保留草稿")
	runCmd(t, m, m.repeat(r.current()))
	check()
	if m.input.Value() != "保留草稿" {
		t.Fatal("repeat erased draft")
	}
	r.ahead = true
	before := len(r.messages)
	r.reply = id
	r.file, _ = preparePaste(dusk)
	runCmd(t, m, m.submit())
	check()
	if !r.ahead || len(r.messages) != before || r.file != nil || r.reply != 0 || m.input.Value() != "" {
		t.Fatal("changed distant history or retained draft")
	}
}

func TestLocalHistoryReply(t *testing.T) {
	m, peer := localParticipant(t, "testuser"), localParticipant(t, "testpeer")
	r := m.room()
	post := func(text string) message {
		t.Helper()
		msg, err := peer.s.post(8, text, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return msg
	}
	older := post("正在阅读的历史消息")
	r.merge([]message{older, post("后续消息")})
	m.View()
	runCmd(t, m, m.moveRows(5))
	if r.selected != older.ID {
		t.Fatal("scroll", r.selected, m.scroll)
	}
	m.View()
	runCmd(t, m, clickAt(m, findButton(t, m, "r", older.ID, 0)))
	if r.reply != older.ID {
		t.Fatal("no reply")
	}
	if frame := m.View(); !strings.Contains(frame, "取消回复") || !strings.Contains(strings.Split(frame, "取消回复")[1], older.Body) {
		t.Fatal("missing quote before sending", frame)
	}
	m.input.SetValue("爬楼中回复")
	m.View()
	send := clickAt(m, findButton(t, m, "send", 0, 0))
	incoming := post("其他人发的新消息")
	m.Update(update{serial: m.serial, read: true, h: history{Items: []message{incoming}}})
	runCmd(t, m, send)
	last := r.messages[len(r.messages)-1]
	if last.Reply == nil || last.Reply.ID != older.ID || last.Body != "爬楼中回复" || r.selected != older.ID || m.scroll != 0 || r.reply != 0 {
		t.Fatal("reply moved history", last, r.selected, m.scroll)
	}
	if last.Reply.Text != older.Body {
		t.Fatalf("missing server quote: %+v", last.Reply)
	}
	lines, _, _ := m.block(last, 80, 32, false)
	if frame := strings.Join(lines, "\n"); !strings.Contains(frame, older.Body) || !strings.Contains(frame, older.User.label()) {
		t.Fatal("quote missing in reply", frame)
	}
	m.input.SetValue("爬楼中发消息")
	runCmd(t, m, m.submit())
	if r.selected != older.ID || !strings.Contains(m.View(), "[回到底部]") {
		t.Fatal("message moved history")
	}
	runCmd(t, m, clickAt(m, findButton(t, m, "latest", 0, 0)))
	if r.selected != 0 || !strings.Contains(m.View(), "爬楼中发消息") || strings.Contains(m.View(), "[回到底部]") {
		t.Fatal("return to bottom", m.View())
	}
	m.input.SetValue("底部发消息")
	runCmd(t, m, m.submit())
	if r.selected != 0 || !strings.Contains(m.View(), "底部发消息") {
		t.Fatal("lost live follow")
	}
}

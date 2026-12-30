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

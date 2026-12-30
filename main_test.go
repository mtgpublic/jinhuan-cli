package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestDemo(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	for _, w := range []int{38, 72, 84, 100, 166} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 32})
		text := m.View()
		if !strings.Contains(text, "▀") || !strings.Contains(text, "38;2;") {
			t.Fatal("inline image missing")
		}
		for _, line := range strings.Split(text, "\n") {
			if ansi.StringWidth(line) > w {
				t.Fatalf("overflow at %d columns", w)
			}
		}
	}
	m.key(tea.KeyMsg{Type: tea.KeyF2})
	if !m.zoom || !strings.Contains(m.View(), "▀") {
		t.Fatal("zoom missing")
	}
	m.key(tea.KeyMsg{Type: tea.KeyEsc})
	m.input.SetValue("草稿")
	m.change(1)
	m.change(0)
	if m.input.Value() != "草稿" {
		t.Fatal("lost draft")
	}
	_, _ = m.Update(m.submit()())
	if m.input.Value() != "" || m.room().messages[4].Body != "草稿" {
		t.Fatal("demo send")
	}
}
func TestBounds(t *testing.T) {
	for _, v := range []string{"https://evil.invalid/image", "/img/../api/me", "/img/%2e%2e/x", "/img/a?x=1"} {
		if safeImage(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"http://example.com", "https://a@b.com", "https://x/api"} {
		if _, err := originOf(v); err == nil {
			t.Fatal(v)
		}
	}
	if strings.Contains(simple("A\033[31m\r\x07B"), "\033") {
		t.Fatal("escape")
	}
	r := room{}
	r.merge([]message{{ID: 4}, {ID: 1}})
	r.merge([]message{{ID: 4, Body: "edit"}})
	if len(r.messages) != 2 || r.messages[1].Body != "edit" {
		t.Fatal("merge")
	}
}

// Opt-in only. The local fixture provides an isolated, already authenticated test account in group 8.
func TestLocalSite(t *testing.T) {
	site := os.Getenv("JH_TEST_LOCAL_SITE")
	if site == "" {
		t.Skip("no local fixture")
	}
	if !strings.HasPrefix(site, "http://127.0.0.1:") {
		t.Fatal("requires loopback fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	s, groups, e := login(ctx, site, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	verifyChat(t, s, groups)
}
func TestLocalNative(t *testing.T) {
	site := os.Getenv("JH_TEST_NATIVE_SITE")
	if site == "" {
		t.Skip("no native fixture")
	}
	if !strings.HasPrefix(site, "http://127.0.0.1:") {
		t.Fatal("local fixtures only")
	}
	c := passwordLogin(context.Background(), site, "testuser", "demo-local-pass")
	if c.err != nil {
		t.Fatal(c.err)
	}
	defer c.s.close()
	verifyChat(t, c.s, c.groups)
}
func verifyChat(t *testing.T, s *session, groups []group) {
	if len(groups) == 0 {
		t.Fatal("no groups")
	}
	h, e := s.read(8, 0, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if h.Cursor != nil {
		if e = s.call("subscribe", "", map[string]any{"group": 8, "cursor": *h.Cursor, "generation": h.Generation}, nil); e != nil {
			t.Fatal(e)
		}
	}
	msg, e := s.post(8, "终端图文测试", 0, dusk)
	if e != nil {
		t.Fatal(e)
	}
	pics := msg.pics()
	if len(pics) != 1 {
		t.Fatalf("missing image: %+v", msg)
	}
	p := loadPicture(s, pics[0].U)().(picture)
	if p.err != nil || len(p.lines(48, 14)) == 0 {
		t.Fatalf("image read: %v", p.err)
	}
	reply, e := s.post(8, "回复测试", msg.ID, nil)
	if e != nil || reply.Reply == nil {
		t.Fatalf("reply: %v %+v", e, reply)
	}
	delta, e := s.read(8, msg.ID, h.Now, 0)
	if e != nil || len(delta.Items) < 1 {
		t.Fatalf("increment: %v", e)
	}
	if h.Cursor != nil {
		for i := 0; i < 12; i++ {
			var state socketState
			s.call("state", "", nil, &state)
			if state.Live && state.Dirty {
				t.Log("WebSocket OK")
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Fatal("websocket notification missing")
	}
}

func TestImageRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "temporary", 503)
			return
		}
		w.Write(dusk)
	}))
	defer server.Close()
	s := session{ctx: context.Background(), origin: server.URL, native: &nativeClient{client: server.Client()}}
	p := loadPicture(&s, "/img/test.png")().(picture)
	if p.img == nil || calls.Load() != 2 {
		t.Fatal("retry failed", p.err)
	}
}
func TestLoginScreen(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "start")
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	m.input.SetValue("reader")
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	m.input.SetValue("test-password-123")
	if strings.Contains(m.View(), "test-password-123") {
		t.Fatal("password visible")
	}
	m.key(tea.KeyMsg{Type: tea.KeyEsc})
	if m.input.Value() != "" {
		t.Fatal("input wasn't cleared")
	}
}

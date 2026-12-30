package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPReadOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	m := newModel(ctx, defaultSite, "demo")
	if m.bridge != nil {
		t.Fatal("active by default")
	}
	m.sendUI = func(v tea.Msg) { m.Update(v) }
	m.openSlash("/mcp")
	m.slashKey(tea.KeyMsg{Type: tea.KeyEnter})
	choose(t, m, "开启当前群只读共享")
	defer m.stopBridge()
	b := m.bridge
	if b == nil || !strings.HasPrefix(b.endpoint, "http://127.0.0.1:") || strings.Contains(m.View(), b.token) {
		t.Fatal("unexpected setup")
	}
	for _, origin := range []string{"", "https://example.org"} {
		req, _ := http.NewRequestWithContext(ctx, "POST", b.endpoint, nil)
		want := 401
		if origin != "" {
			req.Header.Set("Origin", origin)
			req.Header.Set("Authorization", "Bearer "+b.token)
			want = 403
		}
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatal(resp.Status)
		}
	}
	transport := &mcp.StreamableClientTransport{Endpoint: b.endpoint, DisableStandaloneSSE: true, HTTPClient: &http.Client{Transport: manifestTransport(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+b.token)
		return http.DefaultTransport.RoundTrip(r)
	})}}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, e := client.Connect(ctx, transport, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer session.Close()
	tools, e := session.ListTools(ctx, nil)
	if e != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != "read_messages" || !tools.Tools[0].Annotations.ReadOnlyHint {
		t.Fatal(tools, e)
	}
	m.input.SetValue("secret")
	m.room().messages = append(m.room().messages, message{ID: 119450, Body: "secret", Deleted: true}, message{ID: 119451, Body: "secret", ViewOnly: true})
	read := func(args dict) string {
		result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_messages", Arguments: args})
		if e != nil || result.IsError {
			t.Fatal(e, result)
		}
		return result.Content[0].(*mcp.TextContent).Text
	}
	if got := read(dict{"limit": 1}); !strings.Contains(got, "壁纸") || strings.Contains(got, "secret") || strings.Contains(got, "风景画") {
		t.Fatal(got)
	}
	m.room().messages = append(m.room().messages, message{ID: 119452, Body: "刚刚收到"})
	if got := read(dict{"after_id": 119449}); !strings.Contains(got, "刚刚收到") || strings.Contains(got, "secret") || strings.Contains(got, "壁纸") {
		t.Fatal(got)
	}
	m.page = nil
	m.View()
	clickAt(m, findButton(t, m, "mcp", 0, 0))
	choose(t, m, "关闭共享")
	if m.bridge != nil {
		t.Fatal("still open")
	}
	if resp, e := http.Get(b.endpoint); e == nil {
		resp.Body.Close()
		t.Fatal("endpoint active")
	}
	m.bridgeMenu()
	choose(t, m, "开启当前群只读共享")
	if b.token == m.bridge.token {
		t.Fatal("reused token")
	}
	m.switchRoom(2, false)
	if m.bridge != nil {
		t.Fatal("group changed")
	}
}

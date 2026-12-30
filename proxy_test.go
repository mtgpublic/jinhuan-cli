package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	cd "github.com/chromedp/chromedp"
	"github.com/gorilla/websocket"
)

func TestCLIProxySettings(t *testing.T) {
	dir := testLocalDir(t)
	for _, s := range []string{"", "http://user:pass@x:8080", "bad:0", "socks5://x:65536", "ftp://host:10", "x:123/abc", "a:22?x", "http://:12", "http://direct://"} {
		if _, e := parseProxy(s); e == nil {
			t.Fatal(s)
		}
	}
	if p, e := parseProxy("socks5://[::1]:1080"); p != "socks5://[::1]:1080" || e != nil {
		t.Fatal(p, e)
	}
	m := newModel(context.Background(), defaultSite, "start")
	m.w, m.h = 38, 10
	m.View()
	clickAt(m, findButton(t, m, "7", 0, 0))
	choose(t, m, "设置代理")
	m.page.field.SetValue("127.0.0.1:7890")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.View(), "127.0.0.1:7890") || readProxy() != "http://127.0.0.1:7890" || route(m.ctx).value != readProxy() {
		t.Fatal(m.View())
	}
	b, e := os.ReadFile(filepath.Join(dir, proxyFile))
	if e != nil || strings.Contains(string(b), "127.0.0.1") {
		t.Fatal("plaintext address", e)
	}
	old := m.ctx
	choose(t, m, "直连")
	if readProxy() != directMode || route(m.ctx).transport.Proxy != nil {
		t.Fatal(m.View())
	}
	m.Update(releaseCheck{source: route(old), release: &releaseInfo{Tag: "stale"}})
	if m.release != nil {
		t.Fatal("stale update")
	}
	choose(t, m, "恢复默认")
	if readProxy() != "" || route(m.ctx).clientTransport() != nil {
		t.Fatal(m.View())
	}
	m.page = nil
	m.demo()
	m.openSlash("/proxy")
	m.slashKey(tea.KeyMsg{Type: tea.KeyEnter})
	choose(t, m, "直连")
	if readProxy() != directMode {
		t.Fatal(m.View())
	}
	os.WriteFile(filepath.Join(dir, proxyFile), []byte("bad"), 0600)
	if readProxy() != blockedMode {
		t.Fatal("silent fallback")
	}
	if e := clearFiles(dir); e != nil || readProxy() != "" {
		t.Fatal(e)
	}
}
func TestCLIHTTPProxy(t *testing.T) {
	var connects, images, updates atomic.Int32
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		c, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		_, _, _ = c.ReadMessage()
	}))
	defer ws.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "CONNECT" {
			if r.Host != "chat.invalid:80" {
				updates.Add(1)
				w.WriteHeader(502)
				return
			}
			connects.Add(1)
			upstream, e := net.Dial("tcp", ws.Listener.Addr().String())
			if e != nil {
				t.Error(e)
				return
			}
			defer upstream.Close()
			c, _, _ := w.(http.Hijacker).Hijack()
			defer c.Close()
			fmt.Fprint(c, "HTTP/1.1 200 OK\r\n\r\n")
			go io.Copy(upstream, c)
			io.Copy(c, upstream)
			return
		}
		switch r.URL.Path {
		case "/api/auth/password-login":
			fmt.Fprint(w, `{"ok":true}`)
		case "/api/chat/groups":
			fmt.Fprint(w, `{"groups":[{"id":1}]}`)
		case "/api/me":
			fmt.Fprint(w, `{"user":{"username":"test"}}`)
		case "/img":
			images.Add(1)
			w.Write(dusk)
		case "/emoji-search.json":
			fmt.Fprint(w, "{}")
		default:
			w.WriteHeader(404)
		}
	}))
	ctx := networkContext(context.Background(), proxy.URL)
	a := passwordLogin(ctx, "http://chat.invalid", "local", "test")
	if a.err != nil {
		proxy.Close()
		t.Fatal(a.err)
	}
	defer a.s.close()
	var b []byte
	if e := a.s.call("image", "/img", nil, &b); e != nil || images.Load() != 1 {
		t.Fatal(e)
	}
	if _, e := getPublicSticker(ctx, "http://chat.invalid", "/emoji-search.json"); e != nil {
		t.Fatal(e)
	}
	if e := a.s.listen(map[string]any{"group": 1}); e != nil || connects.Load() != 1 {
		t.Fatal(e)
	}
	if checkRelease(ctx, version).err == nil || updates.Load() != 2 {
		t.Fatal("both update channels must use proxy", updates.Load())
	}
	proxy.Close()
	if e := a.s.call("image", "/img", nil, &b); e == nil {
		t.Fatal("closed proxy")
	}
}
func TestCLISocksProxy(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	go func() {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		b := bufio.NewReader(c)
		hdr := make([]byte, 2)
		if _, e = io.ReadFull(b, hdr); e != nil {
			return
		}
		b.Discard(int(hdr[1]))
		c.Write([]byte{5, 0})
		h := make([]byte, 5)
		io.ReadFull(b, h)
		if h[3] != 3 {
			return
		}
		domain := make([]byte, int(h[4]))
		io.ReadFull(b, domain)
		if string(domain) != "chat.invalid" {
			return
		}
		b.Discard(2)
		c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80})
		if _, e := http.ReadRequest(b); e == nil {
			fmt.Fprint(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")
		}
	}()
	ctx := networkContext(context.Background(), "socks5://"+ln.Addr().String())
	if _, err := getPublicSticker(ctx, "http://chat.invalid", "/emoji-search.json"); err != nil {
		t.Fatal(err)
	}
}

func TestCLIProxyConnectionButton(t *testing.T) {
	testLocalDir(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" || r.Host != "chat.invalid" || r.Header.Get("Cookie") != "" {
			t.Errorf("bad probe %v", r)
		}
		w.WriteHeader(200)
	}))
	defer proxy.Close()
	m := newModel(context.Background(), "http://chat.invalid", "start")
	m.memoryOnly = true
	m.proxyMenu()
	choose(t, m, "设置代理")
	m.page.field.SetValue(proxy.URL)
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	choose(t, m, "测试当前配置")
	if !strings.Contains(m.page.info, "已连接") || readProxy() != "" {
		t.Fatal(m.View())
	}
}

func TestCLIProxyBrowser(t *testing.T) {
	if os.Getenv("JH_TEST_PROXY_BROWSER") == "" {
		t.Skip("requires Chromium")
	}
	var hit atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "chat.invalid" {
			w.WriteHeader(403)
			return
		}
		hit.Store(true)
		fmt.Fprint(w, "<html><body>proxy ok</body></html>")
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	alloc, stop := browserAllocator(networkContext(ctx, srv.URL), cd.Headless, cd.NoFirstRun, cd.NoDefaultBrowserCheck)
	defer stop()
	tab, end := cd.NewContext(alloc)
	defer end()
	if e := cd.Do(tab, cd.Navigate("http://chat.invalid/")); e != nil || !hit.Load() {
		t.Fatal("browser proxy", e)
	}
}

package main

import (
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	cd "github.com/chromedp/chromedp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSiteModalClicks(t *testing.T) {
	if !strings.HasPrefix(os.Getenv("JH_TEST_LOCAL_SITE"), "http://127.0.0.1:") {
		t.Skip("local browser fixture only")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset=utf-8><style>body{margin:0}button,a{display:block;height:60px;width:300px}</style>
 <button onclick="window.answer=confirm('移除这个自己添加的表情？')">删除</button>
 <button onclick="window.word=prompt('输入短句','');alert('已返回')">输入</button>
 <button onclick="const a=document.createElement('a');a.href=window.URL.createObjectURL(new Blob(['群聊记录']));a.download='记录.json';document.body.append(a);a.click();a.remove();window.URL.revokeObjectURL(a.href)">导出</button>`)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	m := newModel(ctx, srv.URL, "chat")
	m.cell = cellSize{10, 20}
	m.w, m.h = 62, 18
	m.s = &session{ctx: ctx, origin: srv.URL}
	p := m.s.newScreen()
	m.siteView = p
	defer p.cancel()
	frame := func(c tea.Cmd) {
		t.Helper()
		if c == nil {
			return
		}
		v := c().(pageFrame)
		if v.err != nil {
			t.Fatal(v.err)
		}
		_, next := m.Update(v)
		if p.busy && next != nil {
			m.Update(next())
		}
		m.View()
	}
	frame(m.siteInput(cd.Navigate(srv.URL), cd.Func(func(ctx context.Context, t *cd.Target) error {
		_, e := cd.Evaluate[any](fmt.Sprintf("%s(%q,false,false)", sourceBridge, srv.URL))(ctx, t)
		return e
	})))
	click := func(x, y int) {
		t.Helper()
		for _, a := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
			_, c := m.Update(tea.MouseMsg{Action: a, Button: tea.MouseButtonLeft, X: x, Y: y})
			frame(c)
		}
	}
	assert := func(expr string) {
		t.Helper()
		if p.modal != nil {
			t.Fatal("dialog still open", p.modal.text)
		}
		ok, e := cd.Run(p.ctx, cd.Evaluate[bool](expr))
		if e != nil || !ok {
			t.Fatal(expr, e)
		}
	}
	click(5, 2)
	panelContains(t, m, "移除这个自己添加的表情", "确认", "取消")
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: 13, Y: 16})
	m.Update(tea.WindowSizeMsg{Width: 64, Height: 18})
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, X: 13, Y: 16})
	if p.modal == nil {
		t.Fatal("resize confirmed dialog")
	}
	click(3, 16)
	assert("window.answer===false")
	click(5, 2)
	panelContains(t, m, "移除这个自己添加的表情")
	click(14, 16)
	assert("window.answer===true")
	click(5, 5)
	panelContains(t, m, "输入短句")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("测试"), Paste: true})
	click(14, 16)
	panelContains(t, m, "已返回")
	click(14, 16)
	assert("window.word==='测试'")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	click(5, 8)
	panelContains(t, m, "记录.json", "保存文件")
	click(3, 16)
	if _, err := os.Stat(filepath.Join(home, "Downloads")); !os.IsNotExist(err) {
		t.Fatal("wrote without confirmation")
	}
	click(5, 8)
	panelContains(t, m, "记录.json")
	click(13, 16)
	files, _ := filepath.Glob(filepath.Join(home, "Downloads", "*.json"))
	if len(files) != 1 {
		t.Fatal(files, p.notice)
	}
	body, e := os.ReadFile(files[0])
	if e != nil || string(body) != "群聊记录" {
		t.Fatal(e, string(body))
	}
	assert("window.jhState().download==null")
}

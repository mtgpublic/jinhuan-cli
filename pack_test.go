package main

import (
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func packClick(t *testing.T, m *model, x, y int, b tea.MouseButton) {
	t.Helper()
	m.View()
	for _, act := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
		_, cmd := m.Update(tea.MouseMsg{Action: act, Button: b, X: x, Y: y})
		runCmd(t, m, cmd)
	}
}
func packButton(t *testing.T, m *model, key string) {
	t.Helper()
	m.View()
	for _, b := range m.page.pack.buttons {
		if b.action == key {
			packClick(t, m, b.Min.X+1, 1, tea.MouseButtonLeft)
			return
		}
	}
	t.Fatal("no pack button", key)
}
func packPick(t *testing.T, m *model, k string, btn tea.MouseButton) {
	t.Helper()
	g := m.page.pack
	i := slices.Index(g.keys, k)
	for _, r := range g.visible() {
		if i >= r.first && i < r.end {
			packClick(t, m, 1+(i-r.first)*g.width+g.width/2, r.y+r.height/2, btn)
			return
		}
	}
	t.Fatal("not visible", k)
}

func TestPackGrid(t *testing.T) {
	var calls atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !strings.HasPrefix(r.URL.Path, "/stickers/paiju/") {
			t.Error("bad URL")
			http.NotFound(w, r)
			return
		}
		w.Write(dusk)
	}))
	defer site.Close()
	for _, cell := range []cellSize{{}, {8, 16}} {
		m := newModel(context.Background(), site.URL, "chat")
		m.s = &session{ctx: m.ctx, origin: site.URL, native: &nativeClient{client: site.Client()}}
		m.emojis = &emojiCatalog{}
		m.cell = cell
		var keys []string
		for i := range 65 {
			keys = append(keys, fmt.Sprintf("paiju:key_%d", i))
		}
		m.w, m.h = 60, 20
		first := m.showPack(message{}, "测试", keys)
		next := m.packKey("d")
		runCmd(t, m, first)
		runCmd(t, m, next)
		if m.page.pack.page != 1 || m.packImage(keys[m.page.top]) == nil {
			t.Fatal("late results broke paging", m.page.top)
		}
		packButton(t, m, "a")
		before := calls.Load()
		packButton(t, m, "d")
		if calls.Load() != before {
			t.Fatal("lost cached page")
		}
		packButton(t, m, "a")
		packPick(t, m, keys[2], tea.MouseButtonRight)
		if m.page.image == nil {
			t.Fatal("missing preview")
		}
		choose(t, m, "收藏到我的表情")
		packButton(t, m, "s")
		if !slices.Equal(m.page.pack.keys, keys[2:3]) {
			t.Fatal("local collection")
		}
		runCmd(t, m, m.packKey("b"))
		if strings.Contains(m.View(), "\x1bP") {
			t.Fatal("mask leak")
		}
		packPick(t, m, keys[2], tea.MouseButtonLeft)
		if m.page == nil || !m.page.pack.revealed[keys[2]] {
			t.Fatal("mask inserted emoji")
		}
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: 3, Y: 4})
		_, cmd := m.Update(tea.WindowSizeMsg{Width: 38, Height: 10})
		runCmd(t, m, cmd)
		m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: 3, Y: 4})
		if m.page == nil {
			t.Fatal("click survived resize")
		}
		m.input.SetValue("前后")
		m.input.SetCursor(1)
		packPick(t, m, keys[2], tea.MouseButtonLeft)
		if m.input.Value() != "前[paiju:key_2]后" || m.sending {
			t.Fatal("insert", m.input.Value())
		}
	}
}
func testBuiltInPack(t *testing.T, m *model) {
	t.Helper()
	m.w, m.h = 80, 32
	m.cell = cellSize{12, 24}
	packButton(t, m, "tab:表情包 · 牌局小人")
	g := m.page.pack
	if len(g.keys) < 161 {
		t.Fatal(len(g.keys))
	}
	frame := m.View()
	if !strings.Contains(frame, "\x1bP0;1q") || strings.Contains(frame, "[paiju:") || strings.Contains(frame, "加载失败") {
		t.Fatal("missing rendered pack")
	}
	if path := os.Getenv("JH_PACK_CAPTURE"); path != "" {
		if err := os.WriteFile(path, []byte(frame), 0600); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for {
		for _, r := range g.visible() {
			for _, k := range g.keys[r.first:r.end] {
				im := m.packImage(k)
				if im == nil || im.Bounds().Size() != image.Pt(200, 200) {
					t.Fatal(k, "missing image")
				}
				count++
			}
		}
		if g.page == len(g.pages)-1 {
			break
		}
		_, cmd := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 4, Y: 5})
		runCmd(t, m, cmd)
	}
	if count != len(g.keys) {
		t.Fatal("skipped stickers")
	}
	t.Log("verified built-in thumbnails", count, "pages", len(g.pages))
	runCmd(t, m, m.packKey("home"))
	packPick(t, m, "paiju:kick", tea.MouseButtonRight)
	if m.page.image == nil {
		t.Fatal("no preview")
	}
	choose(t, m, "置顶到常用")
	packButton(t, m, "f")
	if m.page.pack.keys[0] != "paiju:kick" {
		t.Fatal("pin failed")
	}
	packButton(t, m, "/")
	fieldClick(t, m, "吃瓜")
	packPick(t, m, "paiju:eat_melon", tea.MouseButtonLeft)
	if m.input.Value() != "[paiju:eat_melon]" || m.sending {
		t.Fatal("unexpected submission")
	}
	m.input.Reset()
	m.typing = false
	runCmd(t, m, m.emojiMenu(message{}))
}

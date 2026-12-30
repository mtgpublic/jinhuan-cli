package main

import (
	"bytes"
	"context"
	"encoding/base64"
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
		_, cmd := m.Update(tea.MouseMsg{Action: act, Button: b, X: x, Y: m.panelTop() + y})
		runCmd(t, m, cmd)
	}
}
func packButton(t *testing.T, m *model, key string) {
	t.Helper()
	m.View()
	for _, b := range m.page.pack.buttons {
		if b.action == key {
			packClick(t, m, b.Min.X+1, b.Min.Y, tea.MouseButtonLeft)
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
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: 3, Y: m.panelTop() + 4})
		_, cmd := m.Update(tea.WindowSizeMsg{Width: 38, Height: 10})
		runCmd(t, m, cmd)
		m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: 3, Y: m.panelTop() + 4})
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
	packButton(t, m, "g")
	choose(t, m, "表情包 · 牌局手牌")
	verifyPackPages(t, m, 240)
	packPick(t, m, "paijuka:jueying_s5", tea.MouseButtonRight)
	if m.page.image == nil {
		t.Fatal("missing card preview")
	}
	choose(t, m, "插入输入框")
	if m.input.Value() != "[paijuka:jueying_s5]" || m.sending {
		t.Fatal("unexpected card draft")
	}
	m.input.Reset()
	m.typing = false
	runCmd(t, m, m.emojiMenu(message{}))
	packButton(t, m, "tab:表情包 · 牌局小人")
	verifyPackPages(t, m, 200)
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

func verifyPackPages(t *testing.T, m *model, size int) {
	t.Helper()
	g := m.page.pack
	if len(g.keys) < 161 {
		t.Fatal(len(g.keys))
	}
	frame := m.View()
	if !strings.Contains(frame, "\x1bP0;1q") || stickerTags.MatchString(frame) || strings.Contains(frame, "加载失败") {
		t.Fatal("missing rendered pack")
	}
	if path := os.Getenv("JH_PACK_CAPTURE"); path != "" && size == 200 {
		if err := os.WriteFile(path, []byte(frame), 0600); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for {
		for _, r := range g.visible() {
			for _, k := range g.keys[r.first:r.end] {
				im := m.packImage(k)
				if im == nil || im.Bounds().Size() != image.Pt(size, size) {
					t.Fatal(k, "missing image")
				}
				count++
			}
		}
		if g.page == len(g.pages)-1 {
			break
		}
		_, cmd := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 4, Y: m.panelTop() + 5})
		runCmd(t, m, cmd)
	}
	if count != len(g.keys) {
		t.Fatal("skipped stickers")
	}
	t.Log("verified built-in thumbnails", m.page.title, count, "pages", len(g.pages))
	runCmd(t, m, m.packKey("home"))
}

// Synthetic two-frame samples, with transparent margins and a cropped first frame.
func TestOtherEmojiPacks(t *testing.T) {
	decode := func(s string) []byte {
		b, e := base64.StdEncoding.DecodeString(s)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	lossless := decode("UklGRoYAAABXRUJQVlA4WAoAAAASAAAACwAACQAAQU5JTQYAAAAAAAAAAABBTk1GKgAAAAIAAAEAAAcAAAcAAGQAAAJWUDhMEQAAAC8HwAEQB9CQevemtIGI6H8AAEFOTUYoAAAAAAAAAAAACwAACQAAZAAAAFZQOEwPAAAALwtAAgAHUMCI/gciov8BAA==")
	lossy := decode("UklGRtQAAABXRUJQVlA4WAoAAAASAAAACwAACQAAQU5JTQYAAAAAAAAAAABBTk1GWAAAAAIAAAEAAAcAAAcAAGQAAAJBTFBICgAAAAEHUNqICERE/wNWUDggLgAAADABAJ0BKggACAABQCYloAADcAD+7/3D/8b++ryqQf//79pf/4E7//gTv+hgAABBTk1GSAAAAAAAAAAAAAsAAAkAAGQAAABWUDggMAAAADQBAJ0BKgwACgAAACYloAADcAD+82mX//mwP/IP/kH3+///TSP/6aR//TSPlNAAAA==")
	gif := decode("R0lGODlhDAAKAIEAAN4hNwAAAAAAAAAAACH5BAEKAAEALAAAAAAMAAoAAAgjAAMIHEiwoMGDABIqTEhw4cKGDhkOjChRIEUAECNmdLhxYUAAIfkEAQoAAQAsAAAAAAwACgCBAIAAAAAAAAAAAAAACBQAAQgcSLCgwYMIEypcyLChw4cBAQA7")
	for _, b := range [][]byte{lossless, lossy} {
		a, err := preparePaste(b)
		if err != nil || !bytes.Equal(b, a.data) || a.width != 12 || a.height != 10 {
			t.Fatal("animated WebP", err)
		}
		_, _, _, alpha := a.thumb.img.At(5, 4).RGBA()
		_, _, _, margin := a.thumb.img.At(0, 0).RGBA()
		if alpha == 0 || margin != 0 {
			t.Fatal("missing first frame or offset", alpha, margin)
		}
		for i := 0; i < len(b); i++ {
			if _, _, err := decodePreview(b[:i]); err == nil {
				t.Fatal("accepted truncated WebP", i)
			}
		}
	}
	assets := map[string][]byte{
		"/stickers/heartgif/thumbs/heartgif_001.webp": dusk,
		"/stickers/touhou/touhou_001.webp":            lossless,
		"/stickers/muscle/sample.webp":                lossy,
		"/stickers/qq/1.gif":                          gif,
	}
	keys := []string{"heartgif:heartgif_001", "touhou:touhou_001", "muscle:sample", "qq:1"}
	for _, pack := range strings.Fields("bb bm tieba weibo alu ld nga") {
		assets["/stickers/"+pack+"/sample.png"] = dusk
		keys = append(keys, pack+":sample")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if data, ok := assets[r.URL.Path]; ok {
			w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	defer site.Close()
	m := newModel(context.Background(), site.URL, "chat")
	m.s = &session{ctx: m.ctx, origin: site.URL, native: &nativeClient{client: site.Client()}}
	m.emojis = &emojiCatalog{}
	m.w, m.h = 80, 32
	m.cell = cellSize{12, 24}
	runCmd(t, m, m.showPack(message{}, "测试", keys))
	for _, key := range keys {
		if m.packImage(key) == nil {
			t.Fatal(key)
		}
		packPick(t, m, key, tea.MouseButtonRight)
		if m.page.image == nil {
			t.Fatal("missing preview", key)
		}
		runCmd(t, m, m.backPanel())
	}
	t.Log("previewed using local fixtures", keys)
	m.emojis = nil
	lines, links, _ := m.block(message{ID: 7, Reactions: []reaction{{Emoji: "paiju:kick", Count: 2}}}, 80, 32, false)
	if !strings.Contains(strings.Join(lines, ""), "踢 2") || len(links[2]) < 1 || links[2][0].action != "rx:paiju:kick" {
		t.Fatal(lines, links)
	}
}

func TestCompactPackTabs(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.input.SetValue("保留草稿")
	m.emojiMenu(message{})
	m.emojis.Groups = append(m.emojis.Groups, emojiGroup{Label: "表情包 · 长长长长长长的分类", Items: []string{"🍊"}})
	for _, wh := range [][2]int{{38, 16}, {80, 32}, {175, 70}} {
		m.Update(tea.WindowSizeMsg{Width: wh[0], Height: wh[1]})
		for _, tab := range m.packCategories() {
			frame := m.View()
			if m.page.pack.category != tab.Label || !strings.Contains(frame, "保留草稿") || !strings.Contains(frame, "壁纸") || m.panelHeight(m.page) > 13 || m.page.pack.width > 10 {
				t.Fatal(tab.Label, frame)
			}
			for _, row := range m.page.pack.visible() {
				if row.height > 4 {
					t.Fatal(row)
				}
			}
			packButton(t, m, "nextcategory")
		}
		m.packKey("shift+tab")
		if m.page.pack.keys[0] != "🍊" {
			t.Fatal("previous")
		}
		m.packKey("tab")
		if m.page.back != nil || m.page.title != "常用" {
			t.Fatal("stacked tabs")
		}
	}
}

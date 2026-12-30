package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	cd "github.com/chromedp/chromedp"
)

func TestTerminalSite(t *testing.T) {
	site := os.Getenv("JH_TEST_NATIVE_SITE")
	if !strings.HasPrefix(site, "http://127.0.0.1:") {
		t.Skip("local fixture only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	c := passwordLogin(ctx, site, "testuser", "demo-local-pass")
	if c.err != nil {
		t.Fatal(c.err)
	}
	defer c.s.close()
	long := fmt.Sprint(time.Now().UnixNano()) + strings.Repeat("验证收藏全文", 100) + "末尾"
	original, e := c.s.post(8, long, 0, nil)
	if e != nil {
		t.Fatal(e)
	}
	fav := msgPath(original.ID) + "/favorite"
	if e = c.s.call("POST", fav, dict{}, nil); e != nil {
		t.Fatal(e)
	}
	defer c.s.call("DELETE", fmt.Sprintf("/api/chat/favorites/%d", original.ID), nil, nil)
	var fileID, stickerID int
	if os.Getenv("JH_TEST_PEER_SITE") == site {
		image, err := c.s.post(8, "收藏点击测试", 0, dusk)
		if err != nil {
			t.Fatal(err)
		}
		stickerID = image.ID
		if e := c.s.call("POST", msgPath(stickerID)+"/sticker", dict{"index": 0}, nil); e != nil {
			t.Fatal(e)
		}
		file, err := c.s.postFile(8, "", 0, []byte("group download test"), "下载测试.txt", false)
		if err != nil {
			t.Fatal(err)
		}
		fileID = file.ID
	}
	m := newModel(ctx, site, "chat")
	m.g = 8
	m.groups = c.groups
	m.s = c.s
	m.cell = cellSize{10, 20}
	m.w = 120
	m.h = 40
	frame := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no command")
		}
		result := cmd().(pageFrame)
		if result.err != nil {
			t.Fatal(result.err)
		}
		_, next := m.Update(result)
		if result.downloadNotice != "" && next != nil {
			v := next().(pageFrame)
			if v.err != nil {
				t.Fatal(v.err)
			}
			m.Update(v)
		}
	}
	frame(m.key(letter("w")))
	p := m.siteView
	defer p.cancel()
	eval := func(script string) string {
		t.Helper()
		s, e := cd.Run(p.ctx, cd.Evaluate[string](script))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	wait := func(check string) {
		t.Helper()
		stop := time.Now().Add(4 * time.Second)
		for eval("String(!!("+check+"))") != "true" {
			if time.Now().After(stop) {
				t.Fatalf("missing %s: %s", check, eval("document.body.innerText.slice(-450)"))
			}
			time.Sleep(60 * time.Millisecond)
		}
	}
	button := tea.MouseButtonLeft
	click := func(selector string) {
		t.Helper()
		wait(fmt.Sprintf("document.querySelector(%q)", selector))
		time.Sleep(300 * time.Millisecond)
		frame(m.siteInput())
		m.View()
		var point []int
		expr := fmt.Sprintf(`(()=>{const el=document.querySelector(%q);const r=el.getBoundingClientRect();let best=1e9,hit=[];for(let y=Math.floor(r.top/20);y<=r.bottom/20;y++)for(let x=Math.floor(r.left/10);x<=r.right/10;x++){const px=x*10+5,py=y*20+10,d=Math.hypot(px-r.x-r.width/2,py-r.y-r.height/2);if(el.contains(document.elementFromPoint(px,py))&&d<best){hit=[x,y+1];best=d}}return JSON.stringify(hit)})()`, selector)
		if e := json.Unmarshal([]byte(eval(expr)), &point); e != nil || len(point) != 2 {
			t.Fatalf("no cell for %s, %s", selector, eval("document.body.innerText.slice(-300)"))
		}
		t.Log("click", selector, point)
		for _, action := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
			_, cmd := m.Update(tea.MouseMsg{Button: button, Action: action, X: point[0], Y: point[1]})
			if cmd != nil {
				frame(cmd)
			}
		}
	}
	wait("document.querySelector('.chat-head')")
	click(".guide-foot .btn-text")
	time.Sleep(3 * time.Second) // Site schedules its optional password reminder at 2.5 s.
	frame(m.siteInput())
	if eval("String(!!document.querySelector('.alp-wrap .later'))") == "true" {
		click(".alp-wrap .later")
	}
	time.Sleep(250 * time.Millisecond)
	frame(m.siteInput())
	if path := os.Getenv("JH_CAPTURE"); path != "" {
		os.WriteFile(path, p.shot.frame, 0600)
	}
	click(".cm-more-btn")
	wait("document.querySelector('.cm-more.open')")
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	modalClick := func(accept bool) {
		t.Helper()
		if p.modal == nil {
			t.Fatal("expected terminal dialog")
		}
		x := 3
		if accept {
			x = 13
		}
		for _, a := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
			_, cmd := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: a, X: x, Y: m.h - 2})
			if cmd != nil {
				frame(cmd)
			}
		}
	}
	click("[data-embed-action=search]")
	wait("document.querySelector('.cms-list')")
	click("[aria-label=关闭搜索]")
	click("[data-embed-action=notify]")
	wait("document.querySelector('.notify-menu')")
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	click("[data-embed-action=members]")
	wait("document.querySelector('.group-panel')")
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	click(".cm-compose [title=消息收藏]")
	wait("document.querySelector('.cm-favorites .cm-favorite-row')")
	click(".cm-favorite-row .jh-preview, .cm-favorite-row .cm-favorite-preview")
	wait("document.querySelector('.cm-favorite-row').innerText.includes('末尾')")
	click(".cm-favorite-row button[data-draft], .cm-favorite-row button[title*=填入]")
	wait("document.querySelector('.cm-compose .rich-input').value.endsWith('末尾')")
	messages, err := c.s.read(8, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range messages.Items {
		if msg.Body == long && msg.ID > original.ID {
			t.Fatal("favorite sent immediately")
		}
	}
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyCtrlA}))
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyBackspace}))
	wait("!document.querySelector('.cm-compose .rich-input').value")
	click(".cm-compose [title=表情]")
	wait("document.querySelector('.pop-stk')")
	if stickerID != 0 {
		click(".eb-tab[data-tab='p:💗']")
		for _, accept := range []bool{false, true} {
			button = tea.MouseButtonRight
			click(".eb-favorite")
			button = tea.MouseButtonLeft
			panelContains(t, m, "移除这个自己添加的表情")
			modalClick(accept)
			if accept {
				wait("!document.querySelector('.eb-favorite')")
			}
			var out struct{ Items []sticker }
			if err := c.s.call("GET", "/api/chat/stickers", nil, &out); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, item := range out.Items {
				if item.ID == stickerID {
					found = true
				}
			}
			if found == accept {
				t.Fatal("wrong sticker removal result", accept)
			}
		}
	}
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	click(".cm-compose [title=发红包]")
	wait("document.querySelector('.rpk-dialog')")
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	click(".cm-compose [title=抽卡]")
	wait("document.querySelector('.ic-dialog')")
	if os.Getenv("JH_TEST_PEER_SITE") == site {
		before := walletBalance(t, m)
		click(".ic-dialog .ic-card-back")
		wait("document.querySelector('.ic-result-grid')")
		after := walletBalance(t, m)
		if after >= before || after < before-100 {
			t.Fatal("unexpected site draw cost", before, after)
		}
		click(".ic-tabs button:nth-child(4)")
		wait("document.querySelector('.ic-record-controls')")
	}
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	// Reopening the group can restore a read position above newer messages.
	if eval("String(!!document.querySelector('.cm-fab-down:not([hidden])')?.getClientRects().length)") == "true" {
		click(".cm-fab-down")
		wait("!document.querySelector('.cm-fab-down:not([hidden]):not(.back)')")
	}
	if fileID != 0 {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		sel := fmt.Sprintf("#msg-%d .cm-file", fileID)
		click(sel)
		panelContains(t, m, "下载测试.txt")
		modalClick(false)
		if _, err := os.Stat(filepath.Join(home, "Downloads")); !os.IsNotExist(err) {
			t.Fatal("download after cancel")
		}
		click(sel)
		modalClick(true)
		files, _ := filepath.Glob(filepath.Join(home, "Downloads", "*.txt"))
		if len(files) != 1 {
			t.Fatal(p.notice)
		}
		b, err := os.ReadFile(files[0])
		if err != nil || string(b) != "group download test" {
			t.Fatal("bad file", err)
		}
	}
	click(".cm-compose [contenteditable=true]")
	body := fmt.Sprintf("点击测试%d", time.Now().UnixNano())
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(body)}))
	path := filepath.Join(t.TempDir(), "粘贴 图片.png")
	if err := os.WriteFile(path, dusk, 0600); err != nil {
		t.Fatal(err)
	}
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path), Paste: true}))
	wait(fmt.Sprintf("document.querySelector('.cm-compose [contenteditable=true]').textContent===%q", body))
	click(".cm-compose [title=发送]")
	wait("document.querySelector('.cm-compose [contenteditable=true]').textContent===''")
	h, err := c.s.read(8, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	id := 0
	for _, msg := range h.Items {
		if msg.Body == body && len(msg.pics()) == 1 {
			id = msg.ID
			t.Log("receipt", msg.ID)
		}
	}
	if id == 0 {
		t.Fatal("missing image or body")
	}
	img := fmt.Sprintf("#msg-%d .cm-img", id)
	time.Sleep(350 * time.Millisecond)
	if eval("String(!!document.querySelector('.cm-fab-down:not([hidden]):not(.back)')?.getClientRects().length)") == "true" {
		click(".cm-fab-down:not(.back)")
	}
	t.Log("message tail", eval("JSON.stringify(Array.from(document.querySelectorAll('[id^=msg-]')).slice(-5).map(x=>x.id))"))
	button = tea.MouseButtonRight
	click(img)
	wait("document.querySelector('.cm-menu')")
	wait("document.querySelector('.cm-menu').innerText.includes('添加表情')")
	button = tea.MouseButtonLeft
	click(".cm-menu > .menu-item")
	wait("document.querySelector('.cm-reply:not([hidden])')")
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	click(img)
	wait("document.querySelector('.viewer')")
	frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	click(`.cm-compose [title="发图片 / 视频"]`)
	frame(m.siteInput())
	if p.picker == nil {
		t.Fatal("no file picker")
	}
	pick2 := filepath.Join(t.TempDir(), "第二张 图片.png")
	if err := os.WriteFile(pick2, moon, 0600); err != nil {
		t.Fatal(err)
	}
	m.siteKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path + "\n" + pick2), Paste: true})
	panelContains(t, m, "[上传]")
	for _, a := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
		_, cmd := m.Update(tea.MouseMsg{Action: a, Button: tea.MouseButtonLeft, X: 20, Y: 0})
		if cmd != nil {
			frame(cmd)
		}
	}
	wait("document.querySelectorAll('.cm-compose .tray-it').length===2")
	wait("document.querySelector('.cm-compose .tray:not([hidden])')")
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 109, Height: 36})
	frame(cmd)
	click("[data-embed-action=search]")
	wait("document.querySelector('.cms-list')")
	if !strings.Contains(m.View(), "\x1bP0;1q") || eval("String(!!document.querySelector('.chat-head'))") != "true" {
		t.Fatal("no chat")
	}

	for _, tool := range [][2]string{
		{"群红包袋", ".rpk-dialog"},
		{"接龙", ".ca-panel[aria-label=群接龙]:not([hidden])"},
		{"投票", ".ca-panel[aria-label=群投票]:not([hidden])"},
		{"人生得意需尽欢 / 分屏", ".cm-bot-open[aria-expanded=true]"},
		{"闺me 杀", `[title="闺me 杀"][aria-expanded=true]`},
		{"恶魔轮盘", ".roulette-window[open]"},
		{"草饲高塔", "dialog[aria-label=草饲高塔][open]"},
		{"躲避52D", ".dodge52-window[open]"},
		{"SHIP IT! 弹球", ".ship-it-window[open]"},
	} {
		frame(m.siteInput(cd.Navigate(site + "/chat/8")))
		wait("document.querySelector('.cm-more-btn')")
		if eval("String(!localStorage.loginPasswordSnooze && !localStorage.loginPasswordSet)") == "true" {
			time.Sleep(3 * time.Second)
		}
		time.Sleep(300 * time.Millisecond)
		if eval("String(!!document.querySelector('.alp-wrap .later'))") == "true" {
			click(".alp-wrap .later")
		}
		sel := fmt.Sprintf("button[title=%q]", tool[0])
		if eval(fmt.Sprintf("String(!!document.querySelector(%q)?.closest('.cm-more-menu'))", sel)) == "true" {
			click(".cm-more-btn")
		}
		click(sel)
		wait(fmt.Sprintf("document.querySelector(%q)", tool[1]))
		if strings.Contains(tool[1], "cm-bot-open") {
			click(".bs-input")
			frame(m.siteKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("网页机器人贴图")}))
			second := filepath.Join(t.TempDir(), "另一张.png")
			if err := os.WriteFile(second, moon, 0600); err != nil {
				t.Fatal(err)
			}
			frame(m.siteKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path + "\n" + second), Paste: true}))
			wait("document.querySelector('.bs-compose .tray:not([hidden])')")
			click(".bs-compose [type=submit]")
			wait("document.querySelector('.bs-input').value===''")
			var h history
			if e := c.s.call("GET", m.groupPath("bot-space"), nil, &h); e != nil || len(h.Items) == 0 {
				t.Fatal(e)
			}
			sent := h.Items[len(h.Items)-1]
			if sent.Body != "网页机器人贴图" || len(sent.pics()) != 2 || !sent.BotSpace {
				t.Fatal(sent)
			}
			click(".bs-help")
			wait("document.querySelector('.bs-input').value==='/help'")
		}
		frame(m.siteKey(tea.KeyMsg{Type: tea.KeyEsc}))
	}
}

func TestWebLoginTerminalSite(t *testing.T) {
	site := os.Getenv("JH_TEST_LOCAL_SITE")
	if !strings.HasPrefix(site, "http://127.0.0.1:") {
		t.Skip("loopback fixture only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	s, _, e := login(ctx, site, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	p := s.newScreen()
	defer p.cancel()
	if e := cd.Do(p.ctx, s.siteStart(8, true, true)...); e != nil {
		t.Fatal(e)
	}
	if cd.FromContext(s.ctx).Browser == cd.FromContext(p.ctx).Browser {
		t.Fatal("expected separate browser")
	}
	if e := cd.Do(p.ctx, cd.WaitVisible(".chat-head")); e != nil {
		t.Fatal(e)
	}
	masked, e := cd.Run(p.ctx, cd.Evaluate[bool]("document.documentElement.hasAttribute('data-blur-all')"))
	if e != nil || !masked {
		t.Fatal("mask lost", e)
	}
}

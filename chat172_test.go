package main

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/sixel"
)

func TestTitleMenu(t *testing.T) {
	testLocalDir(t)
	open := func() *model {
		m := newModel(context.Background(), defaultSite, "demo")
		m.s = &session{account: "test", ctx: m.ctx}
		m.openPositions()
		return m
	}
	m := open()
	m.openSlash("/title")
	m.key(tea.KeyMsg{Type: tea.KeyEnter})
	for _, p := range titlePresets[1:] {
		choose(t, m, p.name)
		for _, w := range []int{38, 60, 100} {
			m.w = w
			for _, cell := range []cellSize{{}, {10, 20}} {
				m.cell = cell
				row := strings.Split(m.View(), "\n")[0]
				if !strings.Contains(row, p.name) || !strings.Contains(row, "迷友") || ansi.StringWidth(row) >= w {
					t.Fatal(w, row)
				}
				if cell.w > 0 {
					_, data, ok := strings.Cut(row, "\x1bP0;1q")
					if !ok {
						t.Fatal("missing logo", row)
					}
					data, _, _ = strings.Cut(data, "\x1b\\")
					im, e := new(sixel.Decoder).Decode(strings.NewReader(data))
					if e != nil || im.Bounds().Size() != image.Pt(20, 20) {
						t.Fatal(e, im.Bounds())
					}
				} else if !strings.Contains(row, p.symbol) {
					t.Fatal("missing fallback", row)
				}
			}
		}
		clickAt(m, findButton(t, m, "title", 0, 0))
	}
	choose(t, m, "自定义文字")
	fieldClick(t, m, "自定义标题")
	m = open()
	if m.book.Title.Text != "自定义标题" || m.book.Title.Logo != "deepseek" {
		t.Fatal(m.book.Title)
	}
	m.titleMenu()
	choose(t, m, "单独更换图标")
	choose(t, m, "不显示图标")
	if !strings.Contains(m.View(), "自定义标题") || m.book.Title.Logo != "" {
		t.Fatal(m.book.Title)
	}
	m.titleMenu()
	choose(t, m, "尽欢")
	if open().book.Title != (titleSettings{}) {
		t.Fatal("not reset")
	}
}

func TestMessageRightGaps(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.w, m.h = 90, 36
	m.View()
	y := findButton(t, m, "mention", 119449, 0).Y + 1
	right := func(x, y int) {
		for _, act := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
			_, cmd := m.Update(tea.MouseMsg{Button: tea.MouseButtonRight, Action: act, X: x, Y: y})
			runCmd(t, m, cmd)
		}
	}
	right(75, y)
	if m.page == nil || !strings.Contains(m.page.title, "119449") {
		t.Fatal("gap")
	}
	m.View()
	found := false
	for j, id := range m.hits {
		if id == 119448 {
			right(5, j+m.chatTop)
			if m.page == nil || !strings.Contains(m.page.title, "119448") || m.page.back != nil {
				t.Fatal("above sheet")
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no previous message")
	}
	m.page = nil
	m.View()
	m.selection = &textSelection{text: "selected", rows: m.bodyRows}
	right(72, y+1)
	if m.page == nil || m.selection != nil {
		t.Fatal("outside selection")
	}
}

func TestLocalAlerts(t *testing.T) {
	a, b := localParticipant(t, "testuser"), localParticipant(t, "testpeer")
	a.w, a.h = 38, 18
	// Other integration tests may have created mentions in this disposable group.
	var previous struct{ Items []chatAlert }
	if err := a.s.call("GET", a.groupPath("mentions"), nil, &previous); err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, item := range previous.Items {
		ids = append(ids, item.ID)
	}
	if err := a.s.call("POST", a.groupPath("seen"), dict{"ids": ids, "rx": true}, nil); err != nil {
		t.Fatal(err)
	}
	post := func(m *model, text string, reply int) message {
		msg, e := m.s.post(8, text, reply, nil)
		if e != nil {
			t.Fatal(e)
		}
		return msg
	}
	base := post(a, "收到回复的原消息", 0)
	r := a.room()
	r.merge([]message{base})
	r.after = base.ID
	r.selected = base.ID
	a.input.SetValue("保留草稿")
	first := post(b, "第一条回复", base.ID)
	at := post(b, "@"+a.s.account+" 快来看", 0)
	a.Update(update{serial: a.serial, read: true, h: history{Items: []message{first, at}}})
	a.View()
	runCmd(t, a, a.syncGroups())
	t.Log(a.s.account, r.alerts)
	if len(r.alerts) < 2 {
		t.Fatal(r.alerts, a.groups)
	}
	a.View()
	runCmd(t, a, clickAt(a, findButton(t, a, "replies", base.ID, 0)))
	if r.selected != first.ID || a.page != nil {
		t.Fatal("one reply", r.selected)
	}
	a.View()
	if len(r.alerts) != 1 || r.alerts[0].ID != at.ID {
		t.Fatal("reply should clear without clicking the alert", r.alerts)
	}
	runCmd(t, a, a.syncGroups())
	runCmd(t, a, clickAt(a, findButton(t, a, "alert", at.ID, 0)))
	if r.selected != at.ID || a.input.Value() != "保留草稿" {
		t.Fatal("jump failed")
	}
	a.View()
	if len(r.alerts) != 0 {
		t.Fatal("mention still counted", r.alerts)
	}
	runCmd(t, a, a.syncGroups())
	second := post(b, "第二条回复", base.ID)
	a.Update(update{serial: a.serial, read: true, h: history{Items: []message{second}}})
	a.jump(base.ID)
	a.View()
	runCmd(t, a, clickAt(a, findButton(t, a, "replies", base.ID, 0)))
	if a.page == nil || len(a.page.rows) != 2 {
		t.Fatal("reply list")
	}
	choose(t, a, a.page.rows[1].label)
	if r.selected != second.ID {
		t.Fatal("wrong reply")
	}
	runCmd(t, b, b.mutate(base, "reactions", "👍"))
	a.View()
	a.lastGroups = time.Time{}
	runCmd(t, a, a.syncGroups())
	a.lastGroups = time.Time{}
	runCmd(t, a, a.syncGroups())
	t.Log("rx", r.alerts)
	h, err := a.s.read(8, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.merge(h.Items)
	a.jump(base.ID)
	a.View()
	if len(r.openedRX) != 1 || r.openedRX[0].ID != base.ID {
		t.Fatal("visible reaction not queued", r.alerts, a.View())
	}
	a.latest()
	runCmd(t, a, a.syncGroups())
	if len(r.openedRX) != 0 {
		t.Fatal(r.openedRX)
	}
	a.lastGroups = time.Time{}
	runCmd(t, a, a.syncGroups())
	for _, n := range r.alerts {
		if n.Kind == "chat_rx" && n.ID == base.ID {
			t.Fatal("acknowledged reaction returned", n)
		}
	}
	runCmd(t, b, b.mutate(base, "boosts", "回应短句"))
	a.lastGroups = time.Time{}
	runCmd(t, a, a.syncGroups())
	for _, notice := range r.alerts {
		if notice.Kind == "chat_rx" && notice.ID == base.ID {
			return
		}
	}
	t.Fatal("missing short response", r.alerts)
}

func TestAltVPasteWhileTyping(t *testing.T) {
	for _, kind := range []string{"alt", "split", "mention", "slash"} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.typing = true
		m.input.SetValue("配文")
		r := m.room()
		r.beginReply(r.messages[0])
		r.file, _ = preparePaste(dusk)
		key := tea.KeyMsg{Type: tea.KeyRunes, Alt: true, Runes: []rune{'v'}}
		switch kind {
		case "split":
			m.Update(tea.KeyMsg{Type: tea.KeyEsc})
			key.Alt = false
		case "mention":
			m.mention = true
		case "slash":
			m.openSlash("/")
		}
		_, cmd := m.Update(key)
		if cmd == nil || !m.pasting || m.mention || m.slash != nil || !m.escAt.IsZero() {
			t.Fatal(kind, m.status)
		}
		next, _ := preparePaste(moon)
		m.Update(pasteResult{file: next})
		if !m.typing || len(r.file.items()) != 2 || r.reply != r.messages[0].ID || m.input.Value() != "配文" || m.sending {
			t.Fatal(kind, m.status)
		}
	}
}

func TestVisibleAlertsOnly(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	r := m.room()
	r.messages = []message{{ID: 8, Mine: true, Body: strings.Repeat("内容\n", 35) + "结尾", Reactions: []reaction{{Emoji: "👍", Count: 1}}}, {ID: 9, Body: "下一条"}}
	r.selected = 8
	rx := chatAlert{ID: 8, Kind: "chat_rx", At: 10}
	r.alerts = []chatAlert{rx, {ID: 9, Kind: "at", At: 11}}
	m.scroll = 5
	m.View()
	if len(r.alerts) != 2 {
		t.Fatal("reaction below viewport")
	}
	m.scroll = 0
	m.help = true
	m.View()
	if len(r.alerts) != 2 {
		t.Fatal("help obscures messages")
	}
	m.help = false
	m.View()
	if len(r.alerts) != 1 || len(r.openedRX) != 1 {
		t.Fatal(r.alerts)
	}
	m.synced(groupSync{source: r, group: m.g, checked: true, alerts: []chatAlert{rx}, revision: 0})
	if len(r.alerts) != 1 || r.alerts[0].ID != 9 {
		t.Fatal("stale sync restored read alert", r.alerts)
	}
	m.synced(groupSync{source: r, group: m.g, checked: true, alerts: []chatAlert{rx, {ID: 8, Kind: "chat_rx", At: 15}}, revision: r.alertRevision})
	if len(r.alerts) != 1 || r.alerts[0].At != 15 {
		t.Fatal("later reaction suppressed", r.alerts)
	}
}

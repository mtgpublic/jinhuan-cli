package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLocalAbyss(t *testing.T) {
	index := func(m *model) int {
		for i, g := range m.groups {
			if g.Abyss != nil {
				return i
			}
		}
		t.Fatal("no daily group", m.groups)
		return -1
	}
	denied := localParticipant(t, "testpeer")
	runCmd(t, denied, denied.change(index(denied)))
	if !strings.Contains(denied.View(), "基础 3 级") {
		t.Fatal(denied.View())
	}
	a := localParticipant(t, "testuser")
	i := index(a)
	if !a.groups[i].needsJoin {
		t.Fatal(a.groups)
	}
	a.menu = true
	if !strings.Contains(a.View(), "今日加入") {
		t.Fatal(a.View())
	}
	runCmd(t, a, a.change(i))
	panelContains(t, a, "申请加入今日房间")
	choose(t, a, "申请加入今日房间")
	choose(t, a, "取消")
	if !a.groups[i].needsJoin || a.refresh(0) != nil {
		t.Fatal("joined without confirmation")
	}
	choose(t, a, "申请加入今日房间")
	choose(t, a, "确认")
	if a.groups[i].needsJoin || a.groups[i].Abyss.Identity == "" || a.page != nil || a.lastRead.IsZero() {
		t.Fatal(a.View(), a.status)
	}
	b := localParticipant(t, "testuser")
	if b.groups[index(b)].needsJoin {
		t.Fatal("joined status lost")
	}
}
func TestAbyssExpiry(t *testing.T) {
	code := 403
	m := newPreviewTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat/abyss" {
			w.Write([]byte(`{"id":8,"day":2,"open":true,"login_days":20,"messages":300}`))
			return
		}
		w.WriteHeader(code)
	})
	m.groups = []group{{ID: 8, Abyss: &abyssInfo{Day: 1}}}
	m.book.Rooms = map[int]position{8: {ID: 45, Day: 1}}
	m.room().merge([]message{{ID: 45, Body: "昨天"}})
	m.input.SetValue("未发送")
	runCmd(t, m, m.refresh(0))
	if !m.groups[0].needsJoin || m.page == nil || m.book.Rooms[8].ID != 0 || len(m.room().messages) > 0 || m.input.Value() != "未发送" {
		t.Fatal(m.View())
	}
	choose(t, m, "返回群聊列表")
	m.menu = false
	m.groups[0].needsJoin = false
	m.groups[0].Abyss.ResetsAt = time.Now().Unix() - 1
	_, cmd := m.Update(tick(time.Now()))
	batch := cmd().(tea.BatchMsg)
	runCmd(t, m, batch[0])
	if m.page == nil || !m.groups[0].needsJoin {
		t.Fatal(m.View())
	}
	m.page = nil
	m.groups[0].needsJoin = false
	code = 401
	runCmd(t, m, m.refresh(0))
	if m.page != nil || m.status != errLogin.Error() {
		t.Fatal(m.status)
	}
}

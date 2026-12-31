package main

import (
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type abyssInfo struct {
	ID, Day, Visits, Messages int
	LoginDays                 int   `json:"login_days"`
	ResetsAt                  int64 `json:"resets_at"`
	Identity                  string
	Joined, Open              bool
}
type groupList struct {
	Groups, Gone []group
	Manage       bool `json:"can_manage"`
}

// The site lists today's unjoined room under gone alongside unrelated groups
// that the account has left or cannot access.
func (s *session) groupsList() (groupList, error) {
	var list groupList
	err := s.call("GET", "/api/chat/groups", nil, &list)
	for _, g := range list.Gone {
		if g.Abyss != nil {
			g.needsJoin = true
			list.Groups = append(list.Groups, g)
		}
	}
	return list, err
}
func (m *model) abyssGroup() *group {
	if m.dm == nil && !m.bot {
		for i := range m.groups {
			if g := &m.groups[i]; g.ID == m.g && g.Abyss != nil {
				return g
			}
		}
	}
	return nil
}
func (g *group) expired() bool {
	return g != nil && g.Abyss != nil && g.Abyss.ResetsAt > 0 && time.Now().Unix() >= g.Abyss.ResetsAt
}
func (m *model) enterHistory() tea.Cmd {
	if g := m.abyssGroup(); g != nil && (g.needsJoin || g.expired()) {
		return m.checkAbyss()
	}
	return m.refresh(0)
}

func (m *model) checkAbyss() tea.Cmd { return m.inspectAbyss(false) }
func (m *model) inspectAbyss(denied bool) tea.Cmd {
	g := m.abyssGroup()
	if g == nil || m.s == nil || m.pending {
		return nil
	}
	id := g.ID
	g.needsJoin = true
	m.stopBridge()
	m.stopPlayback()
	m.serial++
	m.loading, m.live, m.zoom, m.menu, m.mention = false, false, false, false, false
	m.page, m.slash, m.selection = nil, nil, nil
	m.hits, m.bodyRows, m.shown = nil, nil, nil
	m.cache = map[string]*picture{}
	m.scroll, m.focusID = 0, 0
	m.lastRead = time.Time{}
	r := m.room()
	// Drop yesterday's transcript, reply and receipts before checking today.
	// Keep unsent text available, but never submit it on re-entry.
	m.rooms[id] = &room{draft: r.draft, file: r.file}
	delete(m.book.Rooms, id)
	m.status = "正在检查今日入群资格…"
	var info abyssInfo
	return m.request("GET", "/api/chat/abyss", nil, &info, func() tea.Cmd {
		if info.ID != id {
			return m.report(errors.New("房间已变更，请重新选择群聊"))
		}
		g.Abyss = &info
		if info.Joined {
			if denied {
				return m.report(errors.New("今日已加入，但暂时无法读取，请按 g 重新选择"))
			}
			return m.joinedAbyss(info)
		}
		m.status = ""
		p := m.show("地狱修罗 · 今日加入")
		p.add("返回群聊列表", func() tea.Cmd { m.finish(""); m.menu = true; return nil })
		p.add("北京时间每天 00:00 清空成员和消息", nil)
		p.add(fmt.Sprintf("登录 %d/15 天 · 群发言 %d/252 条", info.LoginDays, info.Messages), nil)
		switch {
		case !info.Open:
			p.info = "今日暂未开放申请"
		case info.LoginDays < 15 || info.Messages < 252:
			p.info = "需达到基础 3 级才能加入"
		default:
			p.add("申请加入今日房间", func() tea.Cmd {
				return m.confirm("我已成年，了解每日清空规则，自愿加入", func() tea.Cmd {
					if g.expired() {
						return m.checkAbyss()
					}
					var out abyssInfo
					return m.request("POST", m.groupPath("join-req"), dict{"adult_content_ack": true}, &out, func() tea.Cmd {
						if !out.Joined {
							return m.report(errors.New("入群尚未确认，请重新检查"))
						}
						info.Identity, info.Visits = out.Identity, out.Visits
						return m.joinedAbyss(info)
					})
				})
			})
		}
		p.add("重新检查资格", m.checkAbyss)
		return nil
	})
}

func (m *model) joinedAbyss(info abyssInfo) tea.Cmd {
	g := m.abyssGroup()
	if g == nil || g.ID != info.ID {
		return nil
	}
	info.Joined = true
	g.needsJoin, g.Abyss = false, &info
	g.Unread, g.LastRead, g.Latest = 0, 0, nil
	m.lastGroups = time.Time{}
	m.finish(fmt.Sprintf("已加入今日房间 · %s Lv.%d", simple(info.Identity), info.Visits))
	return m.refresh(0)
}

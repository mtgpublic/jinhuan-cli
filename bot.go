package main

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Group IDs are positive. The negative key is local to the draft and history cache.
func (m *model) roomKey() int {
	if m.bot {
		return -m.g
	}
	return m.g
}

func (m *model) refreshBot(before int) tea.Cmd {
	if before == 0 && time.Since(m.lastRead) < 2*time.Second {
		m.loading = false
		return nil
	}
	path, s, n, after := m.groupPath("bot-space"), m.s, m.serial, m.room().after
	return func() tea.Msg {
		v := update{serial: n, older: before > 0, read: true}
		url := path
		if before > 0 {
			url += fmt.Sprintf("?before=%d", before)
		}
		v.err = s.call("GET", url, nil, &v.h)
		// Re-read the visible tail for edits, then fill gaps created by bursts.
		if before == 0 && after > 0 {
			for v.err == nil && v.h.More && len(v.h.Items) > 0 && v.h.Items[0].ID > after {
				var chunk history
				v.err = s.call("GET", fmt.Sprintf("%s?before=%d", path, v.h.Items[0].ID), nil, &chunk)
				if len(chunk.Items) == 0 || chunk.Items[0].ID >= v.h.Items[0].ID {
					break
				}
				v.h.Items = append(chunk.Items, v.h.Items...)
				v.h.More = chunk.More
			}
		}
		return v
	}
}
func (m *model) botMembers() tea.Cmd {
	var out struct {
		Members []struct {
			ID       int
			Username string
			By       string `json:"marked_by_username"`
		}
		Log []struct {
			Action, Username string
			Actor            string `json:"actor_username"`
			At               int64
		}
	}
	return m.request("GET", m.groupPath("bot-space/members"), nil, &out, func() tea.Cmd {
		p := m.show("BOT 成员与操作记录")
		p.add("标记成员", func() tea.Cmd { return m.manageUsers(0, "") })
		for _, u := range out.Members {
			p.add("移回群聊 @"+u.Username+" · 标记人 @"+u.By, func() tea.Cmd {
				return m.confirm("将 @"+u.Username+" 移回群聊？", func() tea.Cmd {
					return m.request("DELETE", m.groupPath(fmt.Sprintf("bot-space/members/%d", u.ID)), dict{}, nil, func() tea.Cmd {
						m.page = p.back
						return m.botMembers()
					})
				})
			})
		}
		for _, l := range out.Log {
			action := "标记"
			if l.Action == "unmark" {
				action = "移回"
			}
			p.add(time.Unix(l.At, 0).Format("01-02 15:04")+" @"+l.Actor+" "+action+" @"+l.Username, nil)
		}
		return nil
	})
}

package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type groupSync struct {
	groups      []group
	group, read int
	seen        []int
}

func (m *model) syncGroups() tea.Cmd {
	if m.s == nil || m.syncing || m.siteView != nil || m.hidden || m.menu || m.page != nil || m.help || m.zoom || m.loading || m.lastRead.IsZero() {
		return nil
	}
	r := m.room()
	var result groupSync
	result.group = m.g
	if time.Since(m.lastGroups) > 25*time.Second {
		result.groups = []group{}
	}
	if !m.bot && time.Since(m.lastReceipt) > 3*time.Second {
		for _, id := range m.hits {
			if id == 0 {
				continue
			}
			result.read = max(id, result.read)
			if !r.seen[id] && (len(result.seen) == 0 || result.seen[len(result.seen)-1] != id) {
				result.seen = append(result.seen, id)
			}
		}
		if result.read <= r.receipt {
			result.read = 0
		}
	}
	if result.groups == nil && result.read == 0 && len(result.seen) == 0 {
		return nil
	}
	m.syncing = true
	s := m.s
	read, seen := m.groupPath("read"), m.groupPath("seen")
	if result.groups != nil {
		m.lastGroups = time.Now()
	}
	if len(result.seen) > 0 || result.read > 0 {
		m.lastReceipt = time.Now()
	}
	return func() tea.Msg {
		if result.read > 0 && s.call("POST", read, dict{"id": result.read}, nil) != nil {
			result.read = 0
		}
		if len(result.seen) > 0 && s.call("POST", seen, dict{"ids": result.seen}, nil) != nil {
			result.seen = nil
		}
		if result.groups != nil {
			var d struct{ Groups []group }
			if s.call("GET", "/api/chat/groups", nil, &d) == nil {
				result.groups = d.Groups
			}
		}
		return result
	}
}
func (m *model) synced(v groupSync) {
	m.syncing = false
	if r := m.rooms[v.group]; r != nil {
		r.receipt = max(r.receipt, v.read)
		if r.seen == nil {
			r.seen = map[int]bool{}
		}
		for _, id := range v.seen {
			r.seen[id] = true
		}
	}
	if m.menu || m.page != nil || m.pending {
		return
	}
	for _, g := range v.groups {
		for i, old := range m.groups {
			if g.ID == old.ID {
				m.groups[i] = g
				break
			}
		}
	}
}

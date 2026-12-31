package main

import (
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type groupSync struct {
	alerts      []chatAlert
	checked     bool
	revision    int
	reacted     []chatAlert
	groups      []group
	group, read int
	seen        []int
}

func (m *model) syncGroups() tea.Cmd {
	if m.dm != nil || m.s == nil || m.syncing || m.siteView != nil || m.hidden || m.menu || m.page != nil || m.help || m.zoom || m.loading || m.lastRead.IsZero() {
		return nil
	}
	r := m.room()
	var result groupSync
	result.group = m.g
	result.revision = r.alertRevision
	if time.Since(m.lastGroups) > 12*time.Second || r.dirtyAlerts && time.Since(m.lastGroups) > 2*time.Second {
		r.dirtyAlerts = false
		result.groups = []group{}
	}
	if !m.bot && !r.dirtyAlerts && time.Since(m.lastReceipt) > 3*time.Second {
		for _, a := range r.openedRX {
			if slices.Contains(m.hits, a.ID) {
				result.reacted = append(result.reacted, a)
			}
		}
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
	if result.groups == nil && result.read == 0 && len(result.seen) == 0 && len(result.reacted) == 0 {
		return nil
	}
	m.syncing = true
	s, bot := m.s, m.bot
	read, seen := m.groupPath("read"), m.groupPath("seen")
	if result.groups != nil {
		m.lastGroups = time.Now()
	}
	if len(result.seen) > 0 || result.read > 0 || len(result.reacted) > 0 {
		m.lastReceipt = time.Now()
	}
	return func() tea.Msg {
		if result.groups != nil {
			var d struct{ Groups []group }
			if s.call("GET", "/api/chat/groups", nil, &d) == nil {
				result.groups = d.Groups
				for _, g := range d.Groups {
					if g.ID == result.group && !bot {
						alerts, err := s.groupAlerts(g)
						result.alerts = alerts
						result.checked = err == nil || len(alerts) > 0
						break
					}
				}
			}
		}
		var acknowledged []chatAlert
		for _, a := range result.reacted {
			item := dict{"kind": "chat_rx", "meme_id": a.ID, "at": a.At}
			if s.call("POST", "/api/notifs/read", dict{"item": item}, nil) == nil {
				acknowledged = append(acknowledged, a)
			}
		}
		result.reacted = acknowledged
		if result.read > 0 && s.call("POST", read, dict{"id": result.read}, nil) != nil {
			result.read = 0
		}
		if len(result.seen) > 0 && s.call("POST", seen, dict{"ids": result.seen}, nil) != nil {
			result.seen = nil
		}
		return result
	}
}
func (m *model) synced(v groupSync) {
	m.syncing = false
	if r := m.rooms[v.group]; r != nil {
		if v.checked && r.alertRevision == v.revision {
			r.alerts = slices.DeleteFunc(v.alerts, func(a chatAlert) bool { return slices.Contains(r.openedRX, a) })
		}
		r.openedRX = slices.DeleteFunc(r.openedRX, func(a chatAlert) bool { return slices.Contains(v.reacted, a) })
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

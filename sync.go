package main

import (
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type groupSync struct {
	source      *room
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
	result.source = r
	result.group = m.g
	result.revision = r.alertRevision
	if time.Since(m.lastGroups) > 12*time.Second || r.dirtyAlerts && time.Since(m.lastGroups) > 2*time.Second {
		r.dirtyAlerts = false
		result.groups = []group{}
	}
	if !m.bot && time.Since(m.lastReceipt) > 3*time.Second {
		result.reacted = slices.Clone(r.openedRX)
		for id := range r.pendingSeen {
			if len(result.seen) < 200 {
				result.seen = append(result.seen, id)
			}
		}
		for _, id := range m.hits {
			if id == 0 {
				continue
			}
			result.read = max(id, result.read)
			if !m.mention && len(result.seen) < 200 && !r.pendingSeen[id] && !r.seen[id] && (len(result.seen) == 0 || result.seen[len(result.seen)-1] != id) {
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
			if d, e := s.groupsList(); e == nil {
				result.groups = d.Groups
				for _, g := range d.Groups {
					if g.ID == result.group && !bot && !g.needsJoin {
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
	if r := m.rooms[v.group]; r != nil && r == v.source {
		if v.checked && r.alertRevision == v.revision {
			r.alerts = slices.DeleteFunc(v.alerts, func(a chatAlert) bool {
				if a.Kind == "chat_rx" {
					return slices.Contains(r.openedRX, a)
				}
				return r.pendingSeen[a.ID] || slices.Contains(v.seen, a.ID)
			})
		}
		r.openedRX = slices.DeleteFunc(r.openedRX, func(a chatAlert) bool { return slices.Contains(v.reacted, a) })
		r.receipt = max(r.receipt, v.read)
		if r.seen == nil {
			r.seen = map[int]bool{}
		}
		for _, id := range v.seen {
			r.seen[id] = true
			delete(r.pendingSeen, id)
		}
	}
	if m.menu || m.page != nil || m.pending {
		return
	}
	for _, g := range v.groups {
		found := false
		for i, old := range m.groups {
			if g.ID == old.ID {
				found = true
				if old.Abyss != nil && g.Abyss != nil {
					if g.Abyss.Day < old.Abyss.Day || (g.ID == m.g && (old.needsJoin != g.needsJoin || g.Abyss.Day != old.Abyss.Day)) {
						break
					}
					if g.Abyss.Day != old.Abyss.Day {
						delete(m.book.Rooms, g.ID)
						if prev := m.rooms[g.ID]; prev != nil {
							m.rooms[g.ID] = &room{draft: prev.draft, file: prev.file}
						}
					}
				}
				m.groups[i] = g
				break
			}
		}
		if !found && g.Abyss != nil {
			m.groups = append(m.groups, g)
		}
	}
}

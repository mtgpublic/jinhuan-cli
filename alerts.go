package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type chatAlert struct {
	ID   int
	Kind string
	At   int64
}
type alertState struct {
	alerts        []chatAlert
	dirtyAlerts   bool
	alertRevision int
	openedRX      []chatAlert
	pendingSeen   map[int]bool
}

// Read the site's own relevance list. It handles anonymous aliases, edits,
// notification preferences, and exclusions such as quoted @ usernames.
func (s *session) groupAlerts(g group) ([]chatAlert, error) {
	var notices []chatAlert
	if g.AtMe > 0 {
		var list struct{ Items []chatAlert }
		if err := s.call("GET", fmt.Sprintf("/api/chat/groups/%d/mentions?after=0", g.ID), nil, &list); err != nil {
			return nil, err
		}
		for _, a := range list.Items {
			if a.ID > 0 {
				notices = append(notices, a)
			}
		}
	}
	if g.RxMe > 0 {
		var list struct {
			Items []struct {
				GID     int
				Message int `json:"meme_id"`
				Kind    string
				At      int64
				Unread  bool
			}
		}
		if err := s.call("GET", "/api/notifs", nil, &list); err != nil {
			return notices, err
		}
		for _, n := range list.Items {
			if n.GID == g.ID && n.Kind == "chat_rx" && n.Unread && n.Message > 0 && n.At > 0 {
				notices = append(notices, chatAlert{n.Message, n.Kind, n.At})
			}
		}
	}
	slices.SortStableFunc(notices, func(a, b chatAlert) int {
		if a.At < b.At {
			return -1
		}
		if a.At > b.At {
			return 1
		}
		return a.ID - b.ID
	})
	return notices, nil
}

func (a chatAlert) label() string {
	switch a.Kind {
	case "reply":
		return "回复我"
	case "chat_rx":
		return "回应"
	default:
		return "@我"
	}
}

// Only acknowledge rows the user could see. In particular, the sender
// heading of a tall photo may be visible long before its reactions are.
func (m *model) readVisibleAlerts() {
	r := m.room()
	if m.bot || m.dm != nil || m.mention || len(r.alerts) == 0 {
		return
	}
	r.alerts = slices.DeleteFunc(r.alerts, func(a chatAlert) bool {
		if !slices.Contains(m.hits, a.ID) {
			return false
		}
		if a.Kind == "chat_rx" {
			if !slices.ContainsFunc(m.targets, func(v region) bool {
				return v.id == a.ID && (v.action == "boost" || strings.HasPrefix(v.action, "rx:"))
			}) {
				return false
			}
			r.openedRX = append(r.openedRX, a)
		} else {
			if r.pendingSeen == nil {
				r.pendingSeen = map[int]bool{}
			}
			r.pendingSeen[a.ID] = true
		}
		r.alertRevision++
		m.lastReceipt = time.Time{}
		return true
	})
}

func (m *model) nextAlert(id int) tea.Cmd {
	r := m.room()
	if m.bot || len(r.alerts) == 0 || r.alerts[0].ID != id {
		return nil
	}
	return m.jump(id)
}

// Live replies are incremental unless the server also supplied the parent
// in this batch. History pages already carry absolute reply counts.
func (r *room) liveCounts(items, changed []message) {
	fresh := map[int]bool{}
	for _, batch := range [][]message{items, changed} {
		for _, msg := range batch {
			fresh[msg.ID] = true
		}
	}
	for _, batch := range [][]message{items, changed} {
		for _, msg := range batch {
			old, exists := r.replySource(msg.ID)
			mayMention := !msg.Mine && (msg.Reply != nil || strings.Contains(msg.Body, "@"))
			receivedReaction := msg.Mine && (len(msg.Reactions) > 0 || len(msg.Boosts) > 0)
			if mayMention || receivedReaction {
				r.dirtyAlerts = true
			}
			var delta, parent int
			if exists && !old.Deleted && msg.Deleted && old.Reply != nil {
				delta, parent = -1, old.Reply.ID
			} else if !exists && msg.ID > r.after && !msg.Deleted && msg.Reply != nil {
				delta, parent = 1, msg.Reply.ID
			}
			if parent == 0 || fresh[parent] {
				continue
			}
			i, found := slices.BinarySearchFunc(r.messages, parent, func(m message, id int) int { return m.ID - id })
			if found {
				r.messages[i].ReplyCount = max(0, r.messages[i].ReplyCount+delta)
			}
		}
	}
}

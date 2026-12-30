package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"time"
)

type position struct{ ID, Scroll int }
type reading struct {
	Pinned, Recent, EmojiOrder, SavedEmoji []string
	EmojiHits                              map[string]emojiUsage
	Mask                                   bool
	Last                                   int
	Rooms                                  map[int]position
	path                                   string
	saved                                  string
}

func (m *model) openPositions() {
	dir, err := os.UserConfigDir()
	if err != nil || m.s.account == "" || m.memoryOnly {
		return
	}
	key := sha256.Sum256([]byte(m.site + "\x00" + m.s.account))
	m.s.disk = &stickerDisk{dir: filepath.Join(dir, "jinhuan-cli", stickerFolder), scope: fmt.Sprintf("%x", key)}
	p := &m.book
	p.path = filepath.Join(dir, "jinhuan-cli", fmt.Sprintf("%x.json", key[:16]))
	if data, e := os.ReadFile(p.path); e == nil {
		_ = json.Unmarshal(data, p)
	}
	m.masked = p.Mask
	if p.Rooms == nil {
		p.Rooms = map[int]position{}
	}
	for _, g := range m.groups {
		if g.ID == p.Last {
			m.g = g.ID
		}
	}
	m.restore()
}
func (m *model) restore() {
	pos := m.book.Rooms[m.g]
	m.room().selected = pos.ID
	m.scroll = max(0, pos.Scroll)
}
func (m *model) remember() {
	p := &m.book
	if p.path == "" {
		return
	}
	r := m.room()
	p.Last = m.g
	if i := r.current(); !m.bot && i >= 0 {
		p.Rooms[m.g] = position{r.messages[i].ID, m.scroll}
	}
	data, e := json.Marshal(p)
	if e != nil || string(data) == p.saved {
		return
	}
	dir := filepath.Dir(p.path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(dir, ".reading-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if f.Close() == nil && e == nil && os.Rename(f.Name(), p.path) == nil {
		p.saved = string(data)
	}
}

func (m *model) readingHistory() bool {
	r := m.room()
	return r.ahead || m.scroll > 0 || r.selected != 0 && r.current() < len(r.messages)-1
}

// Keep the reading anchor, even if the message arrived over the socket
// before the send completed. Never splice a new message into a distant page.
func (m *model) mergeSent(msg message) {
	r := m.room()
	if r.ahead || msg.BotSpace && !m.bot {
		return
	}
	if !m.readingHistory() {
		r.selected = 0
	}
	r.merge([]message{msg})
}

// While browsing a distant bookmark, page forward on demand. Jumping to
// latest discards the historical window instead of joining disjoint ranges.
func (m *model) latest() tea.Cmd {
	r := m.room()
	r.selected = 0
	m.scroll = 0
	if r.ahead {
		r.ahead = false
		r.messages = nil
		r.after, r.since = 0, 0
		m.serial++
		m.loading = false
		m.lastRead = time.Time{}
		return m.refresh(0)
	}
	return m.images()
}

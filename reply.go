package main

import (
	"image"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type replyRef struct {
	ID                                int
	Name, Username, Text, File, Thumb string
	Deleted, Image                    bool
	Expired                           bool `json:"media_expired"`
}

func reference(msg message) replyRef {
	ref := replyRef{ID: msg.ID, Name: msg.User.Name, Username: msg.User.Username, Deleted: msg.Deleted, Expired: msg.Expired}
	if msg.Deleted {
		return ref
	}
	ref.Text = msg.Body
	ref.Image = msg.Image != ""
	if len(msg.Media) > 0 {
		first := msg.Media[0]
		if first.K == "f" {
			ref.File = first.N
			if ref.File == "" {
				ref.File = "文件"
			}
		} else {
			ref.Image = true
		}
	}
	return ref
}
func (r *room) beginReply(msg message) {
	r.reply = msg.ID
	r.replyDraft = reference(msg)
}
func (r *room) clearReply() {
	r.reply = 0
	r.replyDraft = replyRef{}
}
func (r *room) replySource(id int) (message, bool) {
	i := sort.Search(len(r.messages), func(i int) bool { return r.messages[i].ID >= id })
	if i < len(r.messages) && r.messages[i].ID == id {
		return r.messages[i], true
	}
	return message{}, false
}
func (r *room) draftRef() replyRef {
	if r.reply == 0 {
		return replyRef{}
	}
	if msg, ok := r.replySource(r.reply); ok {
		return reference(msg)
	}
	if r.replyDraft.ID == r.reply {
		return r.replyDraft
	}
	return replyRef{ID: r.reply}
}

func (r replyRef) author() string {
	name := simple(user{Name: r.Name, Username: r.Username}.label())
	if name == "" {
		return "原消息"
	}
	return name
}
func (r replyRef) content() string {
	if r.Deleted {
		return "原消息已撤回"
	}
	text := strings.TrimSpace(simple(r.Text))
	switch {
	case r.Expired:
		text = "[附件已过期] " + text
	case r.File != "":
		text = "[文件] " + simple(r.File) + " " + text
	case r.Image || r.Thumb != "":
		text = "[图片] " + text
	}
	if text == "" {
		return "暂无摘要，点击查看原消息"
	}
	return strings.TrimSpace(text)
}
func (r replyRef) snippet() string {
	return strings.Join(strings.Fields(r.content()), " ")
}

func (m *model) replyBar(y int, ref replyRef) []string {
	right := m.w - 1
	cancel := "[取消回复]"
	x := right - ansi.StringWidth(cancel)
	m.targets = append(m.targets, region{image.Rect(x, y, right, y+1), target{ref.ID, 0, "cancelReply"}})
	m.targets = append(m.targets, region{image.Rect(0, y, x, y+1), target{ref.ID, 0, "showReply"}}, region{image.Rect(0, y+1, right, y+2), target{ref.ID, 0, "showReply"}})
	return []string{fit("  "+sky("回复 "+ref.author()), x) + muted(cancel), "  " + sky("│ ") + light(fit(ref.snippet(), right-4))}
}
func (m *model) showReply(ref replyRef) tea.Cmd {
	p := m.show("回复 " + ref.author())
	p.add("定位原消息", func() tea.Cmd { return m.jump(ref.ID) })
	m.detailRows(p, ref.content())
	return nil
}

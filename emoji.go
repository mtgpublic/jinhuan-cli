package main

import (
	"cmp"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type emojiGroup struct {
	Label string
	Items []string
}
type emojiPack struct {
	Key, Label, Tab, Ext string
	Items                []string
	Hidden               bool
}
type emojiCatalog struct {
	Groups            []emojiGroup
	Names, Words, Ext map[string]string
	Partial           bool
}

var platformKey = regexp.MustCompile("^[a-z]+:[a-z0-9_]+$")

func emojiText(k string) string {
	if platformKey.MatchString(k) {
		return "[" + k + "]"
	}
	return k
}

type emojiUsage struct {
	Score float64
	At    int64
}

func (u emojiUsage) score(now int64) float64 {
	return u.Score * math.Exp2(-float64(max(0, now-u.At))/(14*86400))
}
func (b *reading) ranked(now int64) []string {
	var keys []string
	for k, u := range b.EmojiHits {
		if u.score(now) >= 0.05 {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, c string) int {
		x, y := b.EmojiHits[a], b.EmojiHits[c]
		return cmp.Or(cmp.Compare(y.score(now), x.score(now)), cmp.Compare(y.At, x.At), cmp.Compare(a, c))
	})
	return keys
}
func (m *model) usedEmoji(k string) {
	b := &m.book
	b.Recent = append([]string{k}, slices.DeleteFunc(b.Recent, func(x string) bool { return x == k })...)
	b.Recent = b.Recent[:min(100, len(b.Recent))]
	now := time.Now().Unix()
	if b.EmojiHits == nil {
		b.EmojiHits = map[string]emojiUsage{}
	}
	b.EmojiHits[k] = emojiUsage{b.EmojiHits[k].score(now) + 1, now}
	ranked := b.ranked(now)
	keep := ranked[:min(80, len(ranked))]
	for key := range b.EmojiHits {
		if !slices.Contains(keep, key) {
			delete(b.EmojiHits, key)
		}
	}
	m.remember()
}
func (s *session) loadEmoji() *emojiCatalog {
	c := &emojiCatalog{Names: map[string]string{}, Words: map[string]string{}, Ext: map[string]string{"qq": "gif", "muscle": "webp", "touhou": "webp", "heartgif": "webp"}}
	var me struct {
		Emojis []struct{ Key, Label string }
		Groups []emojiGroup `json:"emoji_groups"`
	}
	var base, extra []emojiPack
	var dup map[string]any
	if s != nil {
		if s.call("GET", "/api/me", nil, &me) != nil {
			c.Partial = true
		}
		if s.call("GET", "/emoji-search.json", nil, &c.Words) != nil {
			c.Partial = true
		}
		if s.call("GET", "/stickers/packs.json", nil, &base) != nil {
			c.Partial = true
		}
		_ = s.call("GET", "/stickers/extra-packs.json", nil, &extra)
		_ = s.call("GET", "/stickers/dupes.json", nil, &dup)
	}
	var featured []string
	for _, e := range me.Emojis {
		featured = append(featured, e.Key)
		c.Names[e.Key] = e.Label
	}
	if len(featured) == 0 {
		featured = strings.Fields("❤️ 👍 😆 😮 👏 🎊 🤗 😳 🥲 🦃 😺 😂 🤣 😭 🔥 🤔 👀 🤝 😍 😅 😘 😎 🥳 🥰 😢 🙏 💯 🎉")
	}
	c.Groups = append([]emojiGroup{{"精选", featured}}, me.Groups...)
	seen := map[string]bool{}
	merged := map[string]string{"ld-bili": "B站", "bb": "B站", "bm": "B站", "ld-tieba": "贴吧", "tieba": "贴吧", "ld-lark": "飞书", "ld-xhs": "小红书"}
	for _, p := range append(base, extra...) {
		if seen[p.Key] || p.Hidden {
			continue
		}
		seen[p.Key] = true
		if slices.Contains([]string{"png", "gif", "webp"}, p.Ext) {
			c.Ext[p.Key] = p.Ext
		}
		if p.Tab == "" {
			p.Tab = p.Key
		}
		label := merged[p.Tab]
		if label == "" {
			label = strings.TrimPrefix(p.Label, "L站·")
		}
		if p.Key == "muscle" {
			label = "💗"
			slices.Reverse(p.Items)
		}
		label = "表情包 · " + label
		i := slices.IndexFunc(c.Groups, func(g emojiGroup) bool { return g.Label == label })
		for _, name := range p.Items {
			k := p.Key + ":" + name
			if _, ok := dup[k]; ok || !platformKey.MatchString(k) {
				continue
			}
			if i < 0 {
				i = len(c.Groups)
				c.Groups = append(c.Groups, emojiGroup{Label: label})
			}
			c.Groups[i].Items = append(c.Groups[i].Items, k)
		}
	}
	return c
}
func (m *model) emojiMenu(msg message) tea.Cmd {
	if m.emojis == nil {
		s := m.s
		if s != nil {
			var c *emojiCatalog
			return m.work(func() error { c = s.loadEmoji(); return nil }, func() tea.Cmd { m.emojis = c; return m.emojiMenu(msg) })
		}
		m.emojis = s.loadEmoji()
	}
	c := m.emojis
	p := m.show("表情 · 右键或 P 置顶")
	p.add("搜索表情", func() tea.Cmd {
		return m.ask("搜索表情 · 中文 / 英文 / 编号", "", func(q string) tea.Cmd {
			var results []string
			tokens := strings.Fields(strings.ToLower(strings.ReplaceAll(q, "️", "")))
			seen := map[string]bool{}
			for _, g := range c.Groups {
				for _, k := range g.Items {
					if seen[k] {
						continue
					}
					text := strings.ToLower(strings.ReplaceAll(strings.Join([]string{k, c.Names[k], c.Words[k], g.Label}, " "), "️", ""))
					if !slices.ContainsFunc(tokens, func(t string) bool { return !strings.Contains(text, t) }) {
						results = append(results, k)
						seen[k] = true
					}
				}
			}
			return m.emojiRows(msg, "搜索结果", results)
		})
	})
	if msg.ID == 0 {
		p.add("收藏的表情", m.stickerList)
	}
	p.add("常用", func() tea.Cmd {
		keys := slices.DeleteFunc(m.book.ranked(time.Now().Unix()), func(k string) bool { return slices.Contains(m.book.Pinned, k) })
		all := slices.Concat(m.book.Pinned, keys[:min(32, len(keys))], strings.Fields("⬆️ ⬇️ ⬅️ ➡️"), c.Groups[0].Items)
		return m.emojiRows(msg, "常用", all)
	})
	p.add("最近使用", func() tea.Cmd { return m.emojiRows(msg, "最近使用", m.book.Recent) })
	p.add("已置顶", func() tea.Cmd { return m.emojiRows(msg, "已置顶", m.book.Pinned) })
	groups := slices.Clone(c.Groups)
	rank := func(k string) int {
		i := slices.Index(m.book.EmojiOrder, k)
		if i < 0 {
			return len(m.book.EmojiOrder)
		}
		return i
	}
	slices.SortStableFunc(groups, func(a, b emojiGroup) int { return rank(a.Label) - rank(b.Label) })
	start := len(p.rows)
	for _, g := range groups {
		p.add(fmt.Sprintf("%s  ·  %d", g.Label, len(g.Items)), func() tea.Cmd { return m.emojiRows(msg, g.Label, g.Items) })
	}
	p.alternate = func(i int) tea.Cmd {
		if i < start || i >= start+len(groups) {
			return nil
		}
		label := groups[i-start].Label
		m.book.EmojiOrder = append([]string{label}, slices.DeleteFunc(m.book.EmojiOrder, func(x string) bool { return x == label })...)
		m.remember()
		m.page = p.back
		return m.emojiMenu(msg)
	}
	if c.Partial {
		p.add("重新加载缺失的表情包", func() tea.Cmd { m.emojis = nil; m.page = p.back; return m.emojiMenu(msg) })
		p.info = "部分资源未加载，可在列表末尾重试"
	}
	return nil
}
func (m *model) emojiRows(msg message, title string, items []string) tea.Cmd {
	p := m.show(title + " · 右键或 P 置顶 / 取消")
	var keys []string
	seen := map[string]bool{}
	for _, k := range items {
		if seen[k] {
			continue
		}
		seen[k] = true
		keys = append(keys, k)
		name := m.emojis.Names[k]
		if fields := strings.Fields(m.emojis.Words[k]); name == "" && len(fields) > 0 {
			name = fields[0]
		}
		label := emojiText(k) + "  " + name
		if slices.Contains(m.book.Pinned, k) {
			label += "  ★"
		}
		for _, r := range msg.Reactions {
			if r.Emoji == k {
				label += fmt.Sprintf("  %d", r.Count)
				if r.Mine {
					label += " ✓"
				}
			}
		}
		p.add(label, func() tea.Cmd {
			pick := func() tea.Cmd {
				if msg.ID != 0 {
					return m.mutate(msg, "reactions", k)
				}
				m.usedEmoji(k)
				return m.insert(emojiText(k))
			}
			if !platformKey.MatchString(k) {
				return pick()
			}
			d := m.show(label)
			action := "插入输入框"
			if msg.ID != 0 {
				action = "切换回应"
			}
			d.add(action, pick)
			s, ext := m.s, m.stickerExt(k)
			var pic picture
			return m.work(func() error { pic = s.platformPicture(k, ext); return pic.err }, func() tea.Cmd { d.image = &pic; return nil })
		})
	}
	p.alternate = func(i int) tea.Cmd {
		k := keys[i]
		b := &m.book
		if j := slices.Index(b.Pinned, k); j >= 0 {
			b.Pinned = slices.Delete(b.Pinned, j, j+1)
		} else {
			b.Pinned = append(b.Pinned, k)
			b.Pinned = b.Pinned[max(0, len(b.Pinned)-40):]
		}
		m.remember()
		m.page = p.back
		if title == "已置顶" {
			items = b.Pinned
		}
		m.emojiRows(msg, title, items)
		m.page.pick = max(0, min(i, len(m.page.rows)-1))
		return nil
	}
	return nil
}

func (m *model) shortReply(msg message) tea.Cmd {
	initial := ""
	for _, b := range msg.Boosts {
		if b.Mine {
			initial = b.Text
		}
	}
	return m.ask("短句回应 · 最多 12 字 · 清空撤销", initial, func(v string) tea.Cmd {
		text := strings.Join(strings.Fields(v), " ")
		if utf8.RuneCountInString(text) > 12 {
			return m.report(fmt.Errorf("最多 12 个字"))
		}
		return m.mutate(msg, "boosts", text)
	})
}
func (m *model) readers(id int) tea.Cmd {
	var result struct{ Reads map[int]map[string]bool }
	return m.request("GET", m.groupPath(fmt.Sprintf("reads?ids=%d", id)), nil, &result, func() tea.Cmd {
		p := m.show(fmt.Sprintf("#%d · @ 已读情况", id))
		for _, name := range slices.Sorted(maps.Keys(result.Reads[id])) {
			state := "未读"
			if result.Reads[id][name] {
				state = "已读"
			}
			p.add("@"+name+"  "+state, nil)
		}
		return nil
	})
}

// Only fetch well-formed same-origin sticker assets, with a bounded number
// of requests per message. Keep the original text visible if an asset is absent.
var stickerTags = regexp.MustCompile(`\[([a-z]{1,32}:[a-z0-9_]{1,80})\]`)

func (msg message) platformKeys() []string {
	if msg.Deleted || msg.hasPacket() || !strings.Contains(msg.Body, "[") {
		return nil
	}
	var keys []string
	for _, match := range stickerTags.FindAllStringSubmatch(msg.Body, 3) {
		keys = append(keys, match[1])
	}
	return keys
}
func (m *model) stickerExt(key string) string {
	pack, _, _ := strings.Cut(key, ":")
	if m.emojis != nil && m.emojis.Ext[pack] != "" {
		return m.emojis.Ext[pack]
	}
	switch pack {
	case "qq":
		return "gif"
	case "muscle", "touhou", "heartgif", "paiju", "paijuka":
		return "webp"
	}
	return "png"
}
func (s *session) platformPicture(k, ext string) picture {
	p := picture{url: k, err: fmt.Errorf("站点未提供预览，仍可使用表情代码")}
	if s == nil || !platformKey.MatchString(k) {
		return p
	}
	pack, name, _ := strings.Cut(k, ":")
	tried := map[string]bool{}
	for _, suffix := range []string{ext, "png", "gif", "webp"} {
		if tried[suffix] || !slices.Contains([]string{"png", "gif", "webp"}, suffix) {
			continue
		}
		tried[suffix] = true
		var b []byte
		if s.call("raw", "/stickers/"+pack+"/"+name+"."+suffix, nil, &b) == nil {
			if f, e := preparePaste(b); e == nil {
				p.img = f.thumb.img
				p.err = nil
				break
			}
		}
	}
	return p
}

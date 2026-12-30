package main

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"image"
	"strings"
	"time"
)

var (
	mint   = lipgloss.NewStyle().Foreground(lipgloss.Color("#65E6C5")).Bold(true).Render
	sky    = lipgloss.NewStyle().Foreground(lipgloss.Color("#92BDFF")).Bold(true).Render
	muted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8294A8")).Render
	line   = lipgloss.NewStyle().Foreground(lipgloss.Color("#344659")).Render
	gold   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD098")).Render
	light  = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3EBF4")).Render
	active = lipgloss.NewStyle().Background(lipgloss.Color("#17433F")).Foreground(lipgloss.Color("#92F3D9")).Bold(true).Render
)

func fit(s string, w int) string {
	s = ansi.Truncate(strings.ReplaceAll(s, "\n", " "), max(w, 1), "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
func between(a, b string, w int) string { return fit(a, max(1, w-ansi.StringWidth(b))) + b }
func screen(lines []string, w, h int) string {
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, s := range lines {
		lines[i] = strings.TrimRight(fit(strings.ReplaceAll(s, "\x00", ""), max(1, w-1)), " ")
	}
	return strings.Join(lines[:h], "\n")
}
func (m *model) welcome() string {
	lines := make([]string, max(0, (m.h-15)/2))
	start := strings.Repeat(" ", max(2, (m.w-54)/2))
	lines = append(lines, start+mint("尽欢")+"  "+light("JINHUAN")+"   "+muted("terminal  /  v"+version), "", start+line(strings.Repeat("─", min(52, m.w-5))), "")
	if m.mode == "name" || m.mode == "password" {
		label := "登录名"
		if m.mode == "password" {
			label = "密码 · " + simple(m.loginName)
		}
		lines = append(lines, start+mint(label)+"   "+muted(m.site), "", start+mint("> ")+m.input.View(), "", start+muted("Enter 继续    Esc 返回    登录信息仅在本次使用"))
	} else if m.mode == "signing" {
		lines = append(lines, start+"正在登录…")
	} else if m.mode == "login" {
		lines = append(lines, start+mint("●  等待登录")+"   "+muted(m.site), "", start+"请在新打开的独立窗口登录，成功后自动进入群聊。", start+"聊天时请保持窗口打开，可以最小化。", "", start+muted("Esc 退出"))
	} else {
		lines = append(lines, start+active(" 1 ")+"  登录名和密码    "+muted(m.site), "", start+sky(" 2 ")+"  离线体验    "+muted("预览界面和图片，不会向群里发送消息"), "", start+sky(" 3 ")+"  独立网页登录    "+muted("使用 Edge 或 Chrome"), "", start)
		update := "4 更新"
		if m.release != nil {
			update = "4 " + m.release.Tag
		}
		if m.installing {
			update = "4 更新中"
		}
		if m.installed {
			update = "4 已更新"
		}
		mode := "6 不保存"
		if m.memoryOnly {
			mode += " ✓"
		}
		y := len(lines) - 1
		for i, label := range []string{update, "5 清除数据", mode} {
			x := ansi.StringWidth(lines[y])
			m.targets = append(m.targets, region{image.Rect(x, y, x+ansi.StringWidth(label), y+1), target{action: fmt.Sprint(i + 4)}})
			lines[y] += sky(label) + "  "
		}
	}
	if m.status != "" {
		lines = append(lines, "", gold(" "+simple(m.status)))
	}
	return screen(lines, m.w, m.h)
}
func (m *model) menuPage() (int, int) {
	limit := min(9, max(1, m.h-7))
	start := m.choice / limit * limit
	return start, min(limit, len(m.groups)-start)
}
func (m *model) groupMenu() string {
	w, h := m.w, m.h
	width := min(54, w-6)
	start, count := m.menuPage()
	margin := strings.Repeat(" ", (w-width)/2)
	lines := make([]string, max(0, (h-count-6)/2))
	lines = append(lines, margin+between(mint("选择群聊"), muted(fmt.Sprintf("%d / %d", m.choice+1, len(m.groups))), width), margin+line(strings.Repeat("─", width)), "")
	for idx := start; idx < start+count; idx++ {
		g := m.groups[idx]
		mark := "   "
		if idx == m.choice {
			mark = " > "
		}
		state := ""
		if g.ID == m.g {
			state = "当前  "
		} else if g.Unread > 0 {
			state = fmt.Sprintf("%d 未读  ", g.Unread)
		}
		item := between(mark+fmt.Sprintf("%d   ", idx-start+1)+simple(g.Name), state, width)
		if idx == m.choice {
			item = active(item)
		} else {
			item = light(item)
		}
		lines = append(lines, margin+item)
	}
	lines = append(lines, "", margin+muted("数字进入   j/k 选择   b/n 翻页   g 返回"))
	return screen(lines, w, h)
}

func (m *model) photo(pic media, w, h int) []string {
	if pic.B != 0 {
		return []string{muted("已模糊 · 请在网站查看")}
	}
	p := m.displayPicture(pic)
	if p == nil {
		return []string{muted("图片 · 选中查看")}
	}
	if p.err != nil {
		return []string{gold(simple(p.err.Error())), muted("v 查看 · r 重试 · o 打开原图")}
	}
	if p.img == nil {
		return []string{muted("正在读取图片…")}
	}
	if m.cell.w > 0 && !m.blocks {
		return m.reserve(p, w, h)
	}
	return p.lines(w, h)
}
func (m *model) block(msg message, w, h int, selected bool) ([]string, map[int][]region) {
	links := map[int][]region{}
	name := simple(msg.User.label())
	if name == "" {
		name = "群消息"
	}
	author := sky(name)
	if msg.Mine {
		author = mint("你")
	} else if []rune(name)[0]%2 == 1 {
		author = gold(name)
	}
	meta := muted(fmt.Sprintf("#%-6d  %s", msg.ID, time.Unix(msg.Created, 0).Local().Format("15:04:05")))
	prefix := "  "
	if selected {
		prefix = mint("> ")
	}
	lines := []string{prefix + meta + "   " + author, ""}
	left := ansi.StringWidth(prefix+meta) + 3
	links[0] = []region{{image.Rect(left, 0, left+ansi.StringWidth(author), 1), target{msg.ID, 0, "mention"}}}
	if !msg.Deleted {
		for _, button := range []struct{ label, key string }{{"[回复]", "r"}, {"[+1]", "1"}, {"[表情]", "emoji"}, {"[短句]", "boost"}} {
			if button.key == "1" && strings.TrimSpace(msg.Body) == "" {
				continue
			}
			x := ansi.StringWidth(lines[0]) + 2
			end := x + ansi.StringWidth(button.label)
			if end >= w-1 {
				break
			}
			links[0] = append(links[0], region{image.Rect(x, 0, end, 1), target{msg.ID, 0, button.key}})
			lines[0] += "  " + muted(button.label)
		}
	}
	body := "     "
	if msg.Deleted {
		return append(lines, body+muted("消息已撤回"), "", ""), links
	}
	if msg.Reply != nil {
		if msg.Reply.ID > 0 {
			links[len(lines)] = []region{{image.Rect(5, 0, w-3, 1), target{msg.Reply.ID, 0, "jump"}}}
		}
		lines = append(lines, body+muted(fit("回复  "+simple(msg.Reply.Text), w-8)))
	}
	if msg.hasPacket() {
		links[len(lines)] = []region{{image.Rect(5, 0, w-3, 1), target{msg.ID, 0, "packet"}}}
		lines = append(lines, body+gold(fit("[查看红包] "+simple(msg.packetTitle()), w-8)))
	} else if msg.Body != "" {
		text := func(part string) {
			if strings.TrimSpace(part) == "" {
				return
			}
			for _, s := range strings.Split(ansi.Hardwrap(simple(part), w-8, true), "\n") {
				lines = append(lines, body+light(s))
			}
		}
		start := 0
		if m.s != nil {
			for i, match := range stickerTags.FindAllStringSubmatchIndex(msg.Body, 3) {
				k := msg.Body[match[2]:match[3]]
				t := target{msg.ID, i, "sticker:" + k}
				var rows []string
				if m.masked && !m.shown[t] {
					rows = []string{muted("[表情已遮罩 · 点击揭开]")}
				} else if p := m.cache[k]; p != nil && p.img != nil {
					rows = m.photo(media{U: k}, min(18, w-7), max(2, min(7, h/3)))
				} else {
					continue
				}
				text(msg.Body[start:match[0]])
				start = match[1]
				for _, row := range rows {
					links[len(lines)] = []region{{image.Rect(5, 0, 5+m.lineWidth(row), 1), t}}
					lines = append(lines, body+row)
				}
			}
		}
		text(msg.Body[start:])
	}
	if msg.System == "chat_poll" || msg.System == "chat_rollcall" {
		label, kind := "[参与投票]", "polls"
		if msg.System == "chat_rollcall" {
			label, kind = "[查看接龙]", "rollcalls"
		}
		links[len(lines)] = []region{{image.Rect(5, 0, 5+ansi.StringWidth(label), 1), target{msg.ID, 0, kind}}}
		lines = append(lines, body+sky(label))
	}
	if msg.Expired {
		lines = append(lines, body+muted("附件已过期"))
	}
	for i, a := range msg.Media {
		if a.K == "f" {
			links[len(lines)] = []region{{image.Rect(5, 0, w-3, 1), target{msg.ID, i, "file"}}}
			lines = append(lines, body+sky("文件  ")+simple(a.N))
		}
	}
	pics := msg.pics()
	if len(pics) > 0 {
		pw, ph := m.previewBounds(w-4, h)
		if msg.Body != "" {
			lines = append(lines, "")
		}
		rows := []string{muted("[图片已遮罩 · 点击揭开]")}
		if !m.covered(msg.ID, 0) {
			first := pics[0]
			first.B = 0
			rows = m.photo(first, pw, ph)
			if first.playURL() != "" {
				label := "[播放" + first.kindLabel() + "]"
				links[len(lines)] = []region{{image.Rect(5, 0, 5+ansi.StringWidth(label), 1), target{msg.ID, 0, "play"}}}
				lines = append(lines, body+sky(label))
			}
		}
		for _, s := range rows {
			links[len(lines)] = []region{{image.Rect(5, 0, 5+m.lineWidth(s), 1), target{msg.ID, 0, "photo"}}}
			lines = append(lines, body+s)
		}
		if len(pics) > 1 {
			for j := 0; j < len(pics); {
				row := body
				for ; j < len(pics); j++ {
					label := fmt.Sprintf("[%d] ", j+1)
					left := ansi.StringWidth(row)
					if j > 0 && left > len(body) && left+len(label) >= w-1 {
						break
					}
					links[len(lines)] = append(links[len(lines)], region{image.Rect(left, 0, left+len(label)-1, 1), target{msg.ID, j, "photo"}})
					row += sky(label)
				}
				lines = append(lines, row)
			}
		}
	}
	if len(msg.Reactions) > 0 {
		row := body
		chip := func(label, action string) {
			label = ansi.Truncate(simple(label), max(1, w-7), "…")
			x := ansi.StringWidth(row)
			if x+ansi.StringWidth(label) > w-2 {
				lines = append(lines, row)
				row = body
				x = 5
			}
			links[len(lines)] = append(links[len(lines)], region{image.Rect(x, 0, x+ansi.StringWidth(label), 1), target{msg.ID, 0, action}})
			row += gold(label) + " "
		}
		for _, rx := range msg.Reactions {
			mark := ""
			if rx.Mine {
				mark = "✓ "
			}
			chip(fmt.Sprintf("[%s%s %d]", mark, m.reactionLabel(rx.Emoji), rx.Count), "rx:"+rx.Emoji)
		}
		chip("[谁回应了]", "responders")
		lines = append(lines, row)
	}
	for _, b := range msg.Boosts {
		text := simple(b.Username + " · " + b.Text)
		if b.Mine {
			text = "[编辑] " + text
		}
		for _, line := range strings.Split(ansi.Hardwrap(text, max(1, w-7), true), "\n") {
			links[len(lines)] = []region{{image.Rect(5, 0, 5+ansi.StringWidth(line), 1), target{msg.ID, 0, "boost"}}}
			lines = append(lines, body+sky(line))
		}
	}
	if msg.ReplyCount > 0 {
		links[len(lines)] = []region{{image.Rect(5, 0, 18, 1), target{msg.ID, 0, "replies"}}}
		lines = append(lines, body+muted(fmt.Sprintf("%d 条回复", msg.ReplyCount)))
	}
	if len(lines) == 2 {
		lines = append(lines, body+muted("此消息请在网页端查看"))
	}
	return append(lines, "", ""), links
}
func (m *model) feed(w, h int) []string {
	m.hits = make([]int, h)
	r := m.room()
	if len(r.messages) == 0 {
		label := "还没有消息"
		if m.loading {
			label = "正在同步消息…"
		}
		return []string{"", muted("  " + label)}
	}
	var lines []string
	end := h
	trim := 0
	current := r.current()
	for i := current; i >= 0 && end > 0; i-- {
		msg := r.messages[i]
		block, links := m.block(msg, w, h, i == current || msg.ID == m.contextID)
		if i == current {
			// Include the separator while moving between adjacent messages.
			endRow := len(block) - 2 - min(m.scroll, len(block)-1)
			if endRow <= 0 {
				trim = -endRow
				continue
			}
			block = block[:endRow]
		} else if trim > 0 {
			block = block[:len(block)-trim]
			trim = 0
		}
		start := max(0, len(block)-end)
		visible := block[start:]
		if start > 0 && end >= 3 {
			visible[0] = block[0]
		}
		for n, row := range visible {
			j := end - len(visible) + n
			original := start + n
			if start > 0 && end >= 3 && n == 0 {
				original = 0
			}
			if row != "" {
				m.hits[j] = msg.ID
			}
			for _, link := range links[original] {
				link.Rectangle = link.Add(image.Pt(0, j+m.feedTop()))
				m.targets = append(m.targets, link)
			}
		}
		block = visible
		end -= len(block)
		lines = append(block, lines...)
	}
	return append(make([]string, end), lines...)
}
func (m *model) compact() bool { return m.w < 92 || m.h < 28 }
func (m *model) feedTop() int {
	if m.compact() {
		return 1
	}
	return 3
}
func (m *model) View() string {
	m.frames = nil
	m.targets = nil
	w, h := m.w, m.h
	if m.hidden {
		m.hits = nil
		return screen(nil, w, h)
	}
	if w < 38 || h < 10 {
		m.hits = nil
		return screen([]string{"请放大终端窗口（至少 38 × 10）"}, w, h)
	}
	if m.mode == "start" && m.page != nil {
		return m.panelView()
	}
	if m.mode != "demo" && m.mode != "chat" {
		return m.welcome()
	}
	if m.siteView != nil {
		return m.sitePage()
	}
	if m.page != nil {
		return m.panelView()
	}
	if m.menu {
		return m.groupMenu()
	}
	if m.help {
		return screen([]string{"", mint("  尽欢 CLI  /  快捷键"), "",
			"  m / e     群聊菜单 / 消息操作",
			"  f / s     消息收藏 / 收藏的表情",
			"  /         搜索 · 双击 Esc 隐藏终端",
			"  i         输入文字，Enter 发送，Esc 回到浏览",
			"  g         群聊菜单，数字直接进入，b/n 翻页",
			"  j / k     选择下一条 / 上一条消息",
			"  PgUp/Dn   翻页，B 遮罩图片",
			"  r         回复选中消息",
			"  1 / +     直接复读正文，@ 搜索成员",
			"  鼠标      点击看图、点击昵称 @、右键菜单",
			"  y         粘贴图片，也可用 Ctrl+V",
			"  u         输入本地图片路径",
			"  v         预览图片，a/d 切图，o 打开原图",
			"  看图      双击或滚轮缩放，拖动平移，点空白关闭",
			"  t         缩略图大小：自动 / 小 / 大",
			"  x         取消回复、移除图片或回到最新",
			"  l         刷新整个界面",
			"  q         退出程序", "", muted("  按任意键返回")}, w, h)
	}
	r := m.room()
	if m.zoom {
		if i := m.photoMessage(); i >= 0 {
			msg := r.messages[i]
			pics := msg.pics()
			if m.index < len(pics) {
				return m.viewer(msg, pics)
			}
		}
		m.stopPlayback()
		m.zoom = false
		m.followID = 0
		m.resetScale()
	}
	rule := func(title string) string {
		return line("── ") + muted(title) + line(" "+strings.Repeat("─", max(0, w-ansi.StringWidth(title)-6)))
	}
	lines := []string{m.header()}
	if !m.compact() {
		lines = append(lines, rule("消息流"), "")
	}
	var preview []string
	if r.file != nil && r.file.source == nil {
		if m.masked && m.draftShown != r.file {
			preview = []string{muted("[待发图片已遮罩 · 点击揭开]")}
		} else if h >= 17 {
			pw, ph := m.previewBounds(w-4, h-6)
			if m.cell.w > 0 && !m.blocks {
				preview = m.reserve(&r.file.thumb, pw, min(5, ph))
			} else {
				preview = r.file.thumb.lines(pw, min(5, ph))
			}
		}
	}
	// Keep the composer on the last row. Compact windows reclaim both
	// the feed heading and shortcut bar for messages.
	hint := ""
	if !m.compact() && !m.typing {
		hint = " i 输入   g 群聊   j/k 选消息   v 看图   1 复读   @ 提及   y 贴图   r 回复   h 帮助   q 退出"
	}
	footer := 2 + len(preview)
	if hint != "" {
		footer++
	}
	bodyH := h - len(lines) - footer
	lines = append(lines, m.feed(w, bodyH)...)
	for len(lines) < h-footer {
		lines = append(lines, "")
	}
	m.overlay(lines, len(lines))
	label := ""
	if !m.compact() {
		label = "发送消息"
	}
	if !m.typing && r.selected != 0 {
		label = fmt.Sprintf("已选 #%d", r.selected)
	}
	if r.reply != 0 {
		label = fmt.Sprintf("回复 #%d", r.reply)
	}
	if r.file != nil {
		if r.reply == 0 {
			label = ""
		} else {
			label += " · "
		}
		if r.file.source != nil {
			label += fmt.Sprintf("收藏附件 × %d", len(r.file.source.Media))
		} else {
			label += "待发送" + r.file.label()
			if n := len(r.file.items()); n > 1 {
				label = fmt.Sprintf("待发送 %d 个附件", n)
				if r.file.car {
					label += " · 轮播"
				}
				for _, item := range r.file.items() {
					if item.original != nil {
						label += " · 含原图"
						break
					}
				}
			}
		}
	}
	if r.file != nil && r.file.source == nil {
		label = "      " + label
	}
	divider := line("──────") + muted(" "+label+" ") + line(strings.Repeat("─", max(0, w-9-ansi.StringWidth(label))))
	if label == "" {
		divider = line(strings.Repeat("─", w-1))
	}
	if m.status != "" {
		padding := "       "
		if r.file != nil && r.file.source == nil {
			padding += "      "
		}
		divider = gold(padding + simple(m.status))
	}
	hasDraft := m.input.Value() != "" || r.file != nil
	if m.readingHistory() {
		const label = "[回到底部]"
		width := ansi.StringWidth(label)
		x := w - 3 - width
		if hasDraft {
			x -= 8
		}
		m.targets = append(m.targets, region{image.Rect(x, len(lines), x+width, len(lines)+1), target{action: "latest"}})
		divider = fit(divider, x) + active(label)
	}
	if hasDraft {
		x := w - 9
		m.targets = append(m.targets, region{image.Rect(x, len(lines), x+6, len(lines)+1), target{action: "send"}})
		divider = fit(divider, x) + mint("[发送]")
	}
	m.targets = append(m.targets, region{image.Rect(0, len(lines), 6, len(lines)+1), target{action: "more"}})
	divider = sky("[菜单]") + ansi.Cut(divider, 6, w-1)
	if r.file != nil && r.file.source == nil {
		m.targets = append(m.targets, region{image.Rect(6, len(lines), 12, len(lines)+1), target{action: "draftMenu"}})
		divider = sky("[菜单][附件]") + ansi.Cut(divider, 12, w-1)
	}
	lines = append(lines, divider)
	if m.masked && r.file != nil && r.file.source == nil && m.draftShown != r.file {
		m.targets = append(m.targets, region{image.Rect(3, len(lines), 31, len(lines)+1), target{action: "draftReveal"}})
	}
	for _, s := range preview {
		lines = append(lines, "   "+s)
	}
	m.paint(lines)
	if hint != "" {
		lines = append(lines, muted(hint))
	}
	draft := " " + muted(">  写点什么…")
	if m.typing {
		draft = " " + mint(">") + " " + m.input.View()
	} else if m.input.Value() != "" {
		draft = " " + muted(">  ") + light(simple(m.input.Value()))
	}
	return screen(append(lines, draft), w, h)
}

func (m *model) header() string {
	var g group
	for _, item := range m.groups {
		if item.ID == m.g {
			g = item
			break
		}
	}
	badge := mint("● 同步中")
	if m.mode == "demo" {
		badge = gold("● 离线演示")
	} else if m.live {
		badge = mint("● WS实时")
	} else if !m.lastRead.IsZero() {
		badge = mint("● 轮询")
	}
	if m.masked {
		badge = gold("遮罩")
	}
	title := " " + light("尽欢 CLI") + "  " + badge + line("  │  ") + sky("# "+simple(g.Name))
	if m.bot {
		title = sky(" [返回群聊] BOT 空间 · "+simple(g.Name)) + "  " + badge
	}
	if g.Members > 0 {
		title += muted(fmt.Sprintf("  在线 %d/%d", g.Online, g.Members))
	}
	if g.Notice != "" && m.w > 72 {
		title += muted("  ·  公告  " + simple(g.Notice))
	}
	access := muted("   g 群聊   h 帮助 ")
	if m.compact() || m.typing || m.zoom {
		access = ""
	}
	if !m.zoom {
		type button struct{ label, action string }
		buttons := []button{{"表情", "emojiPicker"}, {"收藏表情", "stickerList"}}
		if m.w < 64 {
			buttons[1].label = "收藏"
			title = sky("# "+simple(g.Name)) + " " + badge
		}
		if m.w >= 80 {
			buttons = append(buttons, button{"我的表情", "savedEmoji"})
		}
		if m.installed {
			buttons = append(buttons, button{"已更新", "updateClient"})
		} else if m.release != nil {
			label := "更新"
			if m.installing {
				label = "更新中"
			}
			buttons = append(buttons, button{label, "updateClient"})
		}
		for i := len(buttons) - 1; i >= 0; i-- {
			item := buttons[i]
			label := "[" + item.label + "]"
			end := m.w - 1 - ansi.StringWidth(access)
			x := end - ansi.StringWidth(label)
			m.targets = append(m.targets, region{image.Rect(x, 0, end, 1), target{action: item.action}})
			access = sky(label) + access
		}
	}
	return between(title, access, m.w-1)
}

func (m *model) viewer(msg message, pics []media) string {
	w, h := m.w, m.h
	pic := pics[m.index]
	if m.rawPhoto {
		pic.U = pic.originalURL()
	}
	author := msg.User.label()
	if msg.Mine {
		author = "你"
	}
	album, pos := m.album()
	caption := fmt.Sprintf(" %s预览  [%d/%d]  ·  %s  ·  #%d ", pic.kindLabel(), pos+1, len(album), simple(author), msg.ID)
	title := ansi.Truncate(strings.ReplaceAll(caption, "\n", " "), w-8, "…")
	lines := []string{m.header(), line(" ╭─") + light(title) + line(strings.Repeat("─", max(0, w-5-ansi.StringWidth(title)))+"╮")}
	body := []string{muted("[图片已遮罩 · 点击揭开]")}
	if !m.covered(msg.ID, m.index) {
		pic.B = 0
		body = m.preview(pic, w-10, h-7)
	}
	rows := h - 5
	gap := max(0, (rows-len(body))/2)
	width := 0
	for _, s := range body {
		width = max(width, m.lineWidth(s))
	}
	left := (w - width) / 2
	m.bounds = image.Rect(left, gap+2, left+width, gap+2+len(body))
	for j := 0; j < rows; j++ {
		s := ""
		if j >= gap && j-gap < len(body) {
			s = body[j-gap]
		}
		if s != "" && !strings.HasPrefix(s, "\x00") {
			s = strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
		}
		lines = append(lines, s)
	}
	m.paint(lines)
	for i := 2; i < len(lines); i++ {
		lines[i] = line(" │") + strings.TrimPrefix(strings.TrimPrefix(fit(lines[i], w-3), " "), " ") + line("│")
	}
	protocol := "彩色字符"
	if m.cell.w > 0 && !m.blocks {
		protocol = "Sixel"
	}
	info := ""
	if p := m.cache[pic.U]; p != nil && pic.B == 0 {
		info = p.info
	}
	if safeImage(pic.O) {
		if m.rawPhoto {
			info = "原图 · " + info
		} else {
			info = "已打码 · " + info
		}
	}
	if m.player != nil {
		info = m.player.label()
	}
	detail := between(" "+info, fmt.Sprintf("%s  %.0f%% ", protocol, max(1.0, m.scale)*100), w-5)
	if m.status != "" {
		detail = fit(" "+simple(m.status), w-5)
	}
	lines = append(lines, line(" │")+muted(detail)+line("│"), line(" ╰"+strings.Repeat("─", w-5)+"╯"), m.tools(len(album), pic, msg.ViewOnly))
	return screen(lines, w, h)
}

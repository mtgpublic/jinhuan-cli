package main

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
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
		lines[i] = strings.TrimRight(fit(s, w), " ")
	}
	return strings.Join(lines[:h], "\n")
}
func (m *model) welcome() string {
	lines := make([]string, max(1, (m.h-15)/2))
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
		lines = append(lines, start+active(" 1 ")+"  登录名和密码    "+muted(m.site), "", start+sky(" 2 ")+"  离线体验    "+muted("预览界面和图片，不会向群里发送消息"), "", start+sky(" 3 ")+"  独立网页登录    "+muted("使用 Edge 或 Chrome"), "", start+muted("Enter 密码登录    2 体验    3 网页登录    Q 退出"))
	}
	if m.status != "" {
		lines = append(lines, "", gold(" "+simple(m.status)))
	}
	return screen(lines, m.w, m.h)
}
func (m *model) groupsView(w, h int) []string {
	lines := []string{muted("  我的群聊"), ""}
	start := min(max(0, m.choice-(h-3)/2), max(0, len(m.groups)-h+2))
	for j := start; j < len(m.groups) && len(lines) < h; j++ {
		g := m.groups[j]
		name := simple(g.Name)
		prefix := "  "
		if g.ID == m.g {
			prefix = "● "
		}
		count := ""
		if g.Unread > 0 {
			count = fmt.Sprintf(" %d ", g.Unread)
		}
		s := between(" "+prefix+name, count, w)
		if m.side && j == m.choice {
			s = active(s)
		} else if g.ID == m.g {
			s = mint(s)
		} else {
			s = light(s)
		}
		lines = append(lines, s)
	}
	return lines
}
func (m *model) photo(pic media, w, h int) []string {
	if pic.B != 0 {
		return []string{muted("已模糊 · 请在网站查看")}
	}
	p := m.cache[pic.U]
	if p == nil {
		return []string{muted("图片 · 选中查看")}
	}
	if p.err != nil {
		return []string{gold(simple(p.err.Error())), muted("F2 查看 · R 重试 · O 打开原图")}
	}
	if p.img == nil {
		return []string{muted("正在读取图片…")}
	}
	return p.lines(w, h)
}
func (m *model) block(msg message, w, h int, selected bool) []string {
	name := msg.User.label()
	if msg.Mine {
		name = "你"
	}
	author := sky(simple(name))
	if msg.Mine {
		author = mint("你")
	} else if msg.ID%2 == 1 {
		author = gold(simple(name))
	}
	meta := muted(fmt.Sprintf("#%-6d  %s", msg.ID, time.Unix(msg.Created, 0).Local().Format("15:04:05"))) + "  " + author
	prefix := "  "
	if selected {
		prefix = mint("> ")
	}
	lines := []string{prefix + meta}
	if msg.Deleted {
		return append(lines, "  "+muted("消息已撤回"), "")
	}
	if msg.Reply != nil {
		lines = append(lines, "  "+muted(fit("↳ "+simple(msg.Reply.Text), w-3)))
	}
	if msg.Body != "" {
		for _, s := range strings.Split(ansi.Hardwrap(simple(msg.Body), w-4, true), "\n") {
			lines = append(lines, "  "+light(s))
		}
	}
	if msg.Expired {
		lines = append(lines, "  "+muted("附件已过期"))
	}
	for _, a := range msg.Media {
		if a.K == "f" {
			lines = append(lines, "  "+sky("文件  ")+simple(a.N))
		}
	}
	pics := msg.pics()
	if len(pics) > 0 {
		for _, s := range m.photo(pics[0], min(48, w-4), min(12, max(4, (h-4)/2))) {
			lines = append(lines, "  "+s)
		}
		if len(pics) > 1 {
			lines = append(lines, muted(fmt.Sprintf("  %d 张图片 · F2 查看全部", len(pics))))
		}
	}
	return append(lines, "")
}
func (m *model) feed(w, h int) []string {
	r := m.room()
	if len(r.messages) == 0 {
		label := "还没有消息"
		if m.loading {
			label = "正在同步消息…"
		}
		return []string{"", muted("  " + label)}
	}
	var lines []string
	for i := r.current(); i >= 0 && len(lines) < h+m.scroll; i-- {
		b := m.block(r.messages[i], w, h, i == r.current())
		lines = append(b, lines...)
	}
	end := max(min(h, len(lines)), len(lines)-m.scroll)
	return lines[max(0, end-h):end]
}
func (m *model) View() string {
	w, h := m.w, m.h
	if w < 38 || h < 10 {
		return "请放大终端窗口（至少 38 × 10）"
	}
	if m.mode != "demo" && m.mode != "chat" {
		return m.welcome()
	}
	if m.help {
		return screen([]string{"", mint("  尽欢  /  快捷键"), "", "  Tab          群聊列表，↑↓ 选择，Enter 进入", "  ↑ ↓          选择消息，Esc 回到最新", "  PgUp PgDn    滚动长消息", "  Ctrl+R       回复选中消息", "  Ctrl+U       填入 /img 后输入本地路径", "  F2 / Ctrl+G  查看选中或最近的图片", "  ← →          切换同一消息中的图片", "  O / R        原图 / 重试（看图时）", "  Ctrl+C       退出", "", muted("  按任意键返回")}, w, h)
	}
	r := m.room()
	if m.zoom && r.current() >= 0 {
		pics := r.messages[r.current()].pics()
		if m.index < len(pics) {
			lines := []string{mint(fmt.Sprintf("  图片  %d / %d", m.index+1, len(pics))), ""}
			img := m.photo(pics[m.index], w-4, h-6)
			for _, s := range img {
				lines = append(lines, strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2))+s)
			}
			hint := "  ← → 切换   Esc 返回"
			if m.s != nil {
				hint += "   R 重试   O 打开原图"
			}
			return screen(append(lines, "", muted(hint), gold("  "+simple(m.status))), w, h)
		}
	}
	gname := ""
	for _, g := range m.groups {
		if g.ID == m.g {
			gname = g.Name
		}
	}
	badge := mint("● 同步中 ")
	if m.mode == "demo" {
		badge = gold("● 离线演示 ")
	} else if m.live {
		badge = mint("● 实时 ")
	} else if !m.lastRead.IsZero() {
		badge = mint("● 轮询 ")
	}
	rule := line(strings.Repeat("─", w))
	lines := []string{between(" "+mint("尽欢")+muted("  /  ")+light(simple(gname)), badge, w), rule}
	bodyH := h - 6
	sideW := 0
	if w >= 84 {
		sideW = 21
	}
	if m.side && sideW == 0 {
		sideW = w - 1
	}
	left := m.groupsView(sideW, bodyH)
	var right []string
	if sideW < w-2 {
		right = m.feed(w-sideW-1, bodyH)
	}
	for i := 0; i < bodyH; i++ {
		l, b := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			b = right[i]
		}
		if sideW > 0 {
			b = fit(l, sideW) + line("│") + b
		}
		lines = append(lines, b)
	}
	hint := " Tab 群聊   ↑↓ 选消息   F2 看图   Ctrl+R 回复   Ctrl+U 发图   F1 帮助   Ctrl+C 退出"
	if w < 84 {
		hint = " Tab 群聊   F2 看图   F1 帮助   Ctrl+C 退出"
	}
	if m.side {
		hint = " ↑↓ 选择群聊   Enter 进入   Esc 取消"
	}
	action := muted(" Enter 发送")
	if m.mode == "demo" {
		action = muted(" 离线演示 · 输入仅在本机显示")
	}
	if r.selected != 0 {
		action = muted(fmt.Sprintf(" 已选 #%d   Esc 回到最新", r.selected))
	}
	if r.reply != 0 {
		action = sky(fmt.Sprintf(" 回复 #%d   Esc 取消", r.reply))
	}
	if m.status != "" {
		action = gold(" " + simple(m.status))
	}
	return screen(append(lines, rule, action, " "+mint(">")+" "+m.input.View(), muted(hint)), w, h)
}

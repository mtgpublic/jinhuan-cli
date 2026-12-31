package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Ship the notes with the binary so manual replacements and offline starts
// show the changes for the running version, even if another release exists.
var releaseNotes = []string{
	"群聊放逐投票可直接点同意或不同意",
	"显示票数、截止时间和自己的选择",
	"管理员右键群消息可发起放逐投票",
	"持狱印右键或用 /exile 选人",
}

// Only this release includes the retrospective. Future versions use releaseNotes alone.
func announcementSections(v string) [][]string {
	if v != "0.17.3" {
		return [][]string{append([]string{"v" + v}, releaseNotes...)}
	}
	current := []string{"v0.17.3  高清图片检测", "启动时检查终端的高清图片支持", "未检测到 Sixel 时提示更换终端", "预览时仍可按 o 打开原图"}
	current = append(current, "翻页回顾至 v0.13.0，Esc 关闭")
	return [][]string{
		current,
		{"v0.17.2  回应跳转与预加载",
			"输入时按 Alt+V 粘图，保留配文",
			"点提醒看回应，点回复数看跟帖",
			"按翻阅方向预载最多 16 条消息的图",
			"/title 换标题图标，修复右键失灵"},
		{"v0.17.1  消息布局与操作",
			"自己靠右，群友靠左，都显示昵称",
			"当天显示时间，跨天补上日期",
			"右键自己的消息可编辑或撤回",
			"更新后首次启动可查看公告"},
		{"v0.17.0  收藏与多图",
			"右键收藏消息，/f 看全文或填草稿",
			"多图并排，点缩略图查看大图",
			"修复粘贴后只留下图片路径的问题",
			"登录后自动缓存表情包和收藏表情"},
		{"v0.16.2  原位播放",
			"点视频封面直接播放，再点暂停",
			"支持开声和前后跳转 5 秒",
			"GIF 也能在消息里播放",
			"图片缩略图宽高减半，点击看大图"},
		{"v0.16.1  引用预览",
			"回复时显示原作者和消息摘要",
			"点引用内容可定位到原消息",
			"取消回复保留草稿和附件",
			"提示附件过期或原消息已撤回"},
		{"v0.16.0  命令与表情",
			"输入 / 找功能，/g 切群，/h 帮助",
			"三行输入框，表情面板可切分类",
			"更新支持备用下载通道和系统代理",
			"安装完成后会提示重启"},
		{"v0.15.0  阅读与选取",
			"配色可跟随终端的明暗背景",
			"双击选词，三击选行，点昵称 @",
			"爬楼时发消息或回复保留原位置",
			"点回到底部继续跟随新消息"},
		{"v0.14.0  复制与缓存",
			"跨消息拖选，按 Ctrl+C 或右键复制",
			"菜单和表情从输入框上方弹出",
			"收藏表情优先读缓存，可自建缓存站",
			"本地阅读记录和表情缓存加密保存"},
		{"v0.13.0  自动更新",
			"启动检查更新，按 4 可开自动安装",
			"下载后校验文件，重启生效",
			"表情支持整包缓存",
			"启动页 5 清数据，6 本次不保存"},
	}
}

func announcementText() string {
	var blocks []string
	for _, section := range announcementSections(version) {
		blocks = append(blocks, strings.Join(section, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

const seenRelease = "seen-release"

func noticePath() string {
	dir, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "jinhuan-cli", seenRelease)
}

func needsAnnouncement(mode string) bool {
	if mode == "demo" {
		return false
	}
	path := noticePath()
	if path == "" {
		return false
	}
	b, e := readRecord(path, 128)
	return os.IsNotExist(e) || e == nil && newer("v"+version, strings.TrimSpace(string(b)))
}

func markAnnounced() error {
	path := noticePath()
	if path == "" {
		return os.ErrInvalid
	}
	dir := filepath.Dir(path)
	if e := privateDir(dir); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".reading-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(version)
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

func (m *model) closeAnnouncement() tea.Cmd {
	m.announcement = false
	m.down = target{}
	if e := markAnnounced(); e != nil {
		m.status = "无法保存公告已读状态"
	}
	if m.mode == "login" {
		return m.connect()
	}
	return nil
}

func (m *model) turnAnnouncement(delta int) {
	m.noticeIndex = max(0, min(len(announcementSections(version))-1, m.noticeIndex+delta))
}

func (m *model) announcementView() string {
	w := min(50, m.w-2)
	x := (m.w - w) / 2
	pad := strings.Repeat(" ", x)
	edge := line("│")
	sections := announcementSections(version)
	count := len(sections)
	page := sections[m.noticeIndex]
	lines := make([]string, max(0, (m.h-10)/2))
	row := func(s string) { lines = append(lines, pad+edge+fit(" "+s, w-2)+edge) }
	lines = append(lines, pad+line("╭"+strings.Repeat("─", w-2)+"╮"))
	title := "尽欢 CLI  ·  更新公告"
	if count > 1 {
		title = fmt.Sprintf("更新公告 · 版本合集  %d/%d", m.noticeIndex+1, count)
	}
	row(mint(title))
	row(sky(page[0]))
	for _, note := range page[1:] {
		row(light(note))
	}
	for len(lines) < max(0, (m.h-10)/2)+7 {
		row("")
	}
	y := len(lines)
	button := func(offset, width int, action string) {
		m.targets = append(m.targets, region{image.Rect(x+2+offset, y, x+2+offset+width, y+1), target{action: action}})
	}
	button(0, 10, "acknowledge")
	controls := muted("  Enter / Esc 关闭")
	if count > 1 {
		prev, next := muted("[上页]"), muted("[下页]")
		if m.noticeIndex > 0 {
			button(11, 6, "prevNotice")
			prev = sky("[上页]")
		}
		if m.noticeIndex+1 < count {
			button(18, 6, "nextNotice")
			next = sky("[下页]")
		}
		controls = " " + prev + " " + next + muted(" 滚轮/↑↓")
	}
	row(sky("[我知道了]") + controls)
	lines = append(lines, pad+line("╰"+strings.Repeat("─", w-2)+"╯"))
	return screen(lines, m.w, m.h)
}

func (m *model) announcementMouse(v tea.MouseMsg) tea.Cmd {
	if v.Button == tea.MouseButtonWheelUp || v.Button == tea.MouseButtonWheelDown {
		if v.Button == tea.MouseButtonWheelUp {
			m.turnAnnouncement(-1)
		} else {
			m.turnAnnouncement(1)
		}
		return nil
	}
	if v.Button != tea.MouseButtonLeft {
		return nil
	}
	hit := m.hit(v.X, v.Y)
	if v.Action == tea.MouseActionPress {
		m.down = hit
	}
	if v.Action == tea.MouseActionRelease {
		down := m.down
		m.down = target{}
		if hit == down {
			switch down.action {
			case "acknowledge":
				return m.closeAnnouncement()
			case "prevNotice":
				m.turnAnnouncement(-1)
			case "nextNotice":
				m.turnAnnouncement(1)
			}
		}
	}
	return nil
}

package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Ship the notes with the binary so manual replacements and offline starts
// show the changes for the running version, even if another release exists.
var releaseNotes = []string{
	"自己的消息靠右，显示本人昵称",
	"右键消息可回复、复读和收藏",
	"右键自己的消息可编辑或撤回",
	"当天只显示时间，跨天加日期",
	"更新公告可在更新菜单里重看",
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
	b, e := os.ReadFile(path)
	return os.IsNotExist(e) || e == nil && newer("v"+version, strings.TrimSpace(string(b)))
}

func markAnnounced() error {
	path := noticePath()
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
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

func (m *model) announcementView() string {
	w := min(50, m.w-2)
	x := (m.w - w) / 2
	pad := strings.Repeat(" ", x)
	edge := line("│")
	lines := make([]string, (m.h-len(releaseNotes)-4)/2)
	row := func(s string) { lines = append(lines, pad+edge+fit(" "+s, w-2)+edge) }
	lines = append(lines, pad+line("╭"+strings.Repeat("─", w-2)+"╮"))
	row(mint("尽欢 CLI  ·  更新公告  v" + version))
	for _, note := range releaseNotes {
		row(muted("· ") + light(note))
	}
	y := len(lines)
	m.targets = append(m.targets, region{image.Rect(x+2, y, x+12, y+1), target{action: "acknowledge"}})
	row(sky("[我知道了]") + muted("  Enter / Esc 关闭"))
	lines = append(lines, pad+line("╰"+strings.Repeat("─", w-2)+"╯"))
	return screen(lines, m.w, m.h)
}

func (m *model) announcementMouse(v tea.MouseMsg) tea.Cmd {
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
		if down.action == "acknowledge" && hit == down {
			return m.closeAnnouncement()
		}
	}
	return nil
}

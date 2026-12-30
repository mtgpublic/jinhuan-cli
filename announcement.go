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
	"输入 /title 更换标题和图标",
	"输入框上方可跳到提及与回应",
	"点原消息下的回复可跳转查看",
	"修复空行和弹窗上方右键失效",
	"历史图片预载，Alt+V 粘贴图片",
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

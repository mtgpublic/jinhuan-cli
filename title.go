package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/png"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/disintegration/imaging"
)

//go:embed assets/brands/*.png
var titleAssets embed.FS

type titlePreset struct {
	key, name, symbol string
}

var titlePresets = []titlePreset{
	{"", "尽欢", ""},
	{"openai", "OpenAI ChatGPT", "◎"},
	{"claude", "Anthropic Claude", "☀"},
	{"deepseek", "DeepSeek", "≈"},
}

type titleSettings struct {
	Text, Logo string
}

func (s titleSettings) text() string {
	text := strings.Join(strings.Fields(simple(s.Text)), " ")
	if text == "" || ansi.StringWidth(text) == 0 {
		return "尽欢"
	}
	return text
}

func (m *model) setTitle(s titleSettings) tea.Cmd {
	m.book.Title = s
	m.remember()
	m.finish("标题已切换 · " + s.text())
	return tea.ClearScreen
}

func (m *model) titleMenu() tea.Cmd {
	p := m.show("聊天标题 · 文字与图标")
	current := m.book.Title
	for _, preset := range titlePresets {
		label := preset.name
		if preset.key == "" {
			label += " · 恢复默认"
		}
		if current.text() == preset.name && current.Logo == preset.key {
			p.pick = len(p.rows)
		}
		p.add(label, func() tea.Cmd {
			if preset.key == "" {
				return m.setTitle(titleSettings{})
			}
			return m.setTitle(titleSettings{Text: preset.name, Logo: preset.key})
		})
	}
	p.add("自定义文字 · 保留图标", func() tea.Cmd {
		return m.ask("聊天标题 · 最多 32 列", current.Text, func(v string) tea.Cmd {
			text := strings.Join(strings.Fields(simple(v)), " ")
			if w := ansi.StringWidth(text); w < 1 || w > 32 {
				return m.report(fmt.Errorf("请输入 1 到 32 列的文字"))
			}
			return m.setTitle(titleSettings{Text: text, Logo: current.Logo})
		})
	})
	p.add("单独更换图标", func() tea.Cmd {
		icons := m.show("标题图标 · 保留文字")
		for _, preset := range titlePresets {
			name := preset.name
			if preset.key == "" {
				name = "不显示图标"
			}
			if current.Logo == preset.key {
				icons.pick = len(icons.rows)
			}
			icons.add(name, func() tea.Cmd { return m.setTitle(titleSettings{Text: current.Text, Logo: preset.key}) })
		}
		return nil
	})
	p.info = "当前 · " + current.text()
	return nil
}

// The header is redrawn on every chat event. Cache the encoded logo for
// the current font metrics and theme, separately from chat attachments.
type titleRaster struct {
	file    string
	size    int
	payload string
}

func (m *model) titleLogo() (string, string) {
	for _, preset := range titlePresets[1:] {
		if preset.key != m.book.Title.Logo {
			continue
		}
		if m.cell.w > 0 && m.cell.h > 0 && !m.blocks {
			file := preset.key
			if file == "openai" && !lipgloss.HasDarkBackground() {
				file += "-light"
			}
			size := min(96, m.cell.h, 2*m.cell.w)
			if m.logo.file != file || m.logo.size != size {
				m.logo = titleRaster{file: file, size: size}
				data, _ := titleAssets.ReadFile("assets/brands/" + file + ".png")
				if img, err := png.Decode(bytes.NewReader(data)); err == nil {
					r := raster{pixels: imaging.Resize(img, size, size, imaging.Lanczos)}
					m.logo.payload = r.encode(0, size)
				}
			}
			if m.logo.payload != "" {
				return "   ", "\x1b7\x1b[1;2H" + m.logo.payload + "\x1b8"
			}
		}
		color := mint
		switch preset.key {
		case "claude":
			color = gold
		case "deepseek":
			color = sky
		}
		return color(preset.symbol) + "  ", ""
	}
	return "", ""
}

func (m *model) chatHeading(g group, badge, access string) string {
	available := m.w - 1 - ansi.StringWidth(access)
	groupText := "# " + simple(g.Name)
	if m.bot {
		return between(sky(" [返回群聊] BOT 空间 · "+simple(g.Name))+"  "+badge, access, m.w-1)
	}
	s := m.book.Title
	if s == (titleSettings{}) && available < 63 {
		return between(" "+bold(groupText)+"   "+badge, access, m.w-1)
	}
	icon, payload := m.titleLogo()
	// Reserve a readable group label even on the 38-column minimum screen.
	space := available - 1 - ansi.StringWidth(icon) - 2 - min(10, ansi.StringWidth(groupText))
	if space < 1 {
		return between(" "+bold(groupText), access, m.w-1)
	}
	label := ansi.Truncate(s.text(), space, "…")
	title := " " + icon + bold(label)
	if !m.zoom {
		m.targets = append(m.targets, region{image.Rect(1, 0, ansi.StringWidth(title), 1), target{action: "title"}})
	}
	if available < 63 {
		title += "  " + bold(groupText)
		if ansi.StringWidth(title)+2+ansi.StringWidth(badge) <= available {
			title += "  " + badge
		}
	} else {
		title += "   " + badge + "    " + bold(groupText)
		if g.Members > 0 {
			title += muted(fmt.Sprintf("  %d/%d 在线", g.Online, g.Members))
		}
		if g.Notice != "" && m.w > 72 {
			title += muted("  ·  公告  " + simple(g.Notice))
		}
	}
	return between(title, access, m.w-1) + payload
}

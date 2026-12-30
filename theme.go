package main

import (
	"regexp"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Use the terminal's own foreground for prose. Only controls and status
// indicators need an explicit color.
var (
	accent    = lipgloss.AdaptiveColor{Light: "#00665E", Dark: "#67DCC5"}
	secondary = lipgloss.AdaptiveColor{Light: "#505E70", Dark: "#9AA7B9"}
	mint      = lipgloss.NewStyle().Foreground(accent).Bold(true).Render
	sky       = lipgloss.NewStyle().Foreground(accent).Render
	muted     = lipgloss.NewStyle().Foreground(secondary).Render
	line      = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#C2CDD5", Dark: "#3D4958"}).Render
	gold      = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#854B04", Dark: "#F2BF79"}).Render
	failure   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#AB2737", Dark: "#FF929E"}).Render
	bold      = lipgloss.NewStyle().Bold(true).Render
	light     = lipgloss.NewStyle().Render
	active    = lipgloss.NewStyle().
			Background(lipgloss.AdaptiveColor{Light: "#CBEFE8", Dark: "#164640"}).
			Foreground(lipgloss.AdaptiveColor{Light: "#00453F", Dark: "#C1FFF1"}).Bold(true).Render
)

var backgroundReply = regexp.MustCompile("\x1b\\]11;rgb:([a-fA-F0-9]{1,4})/([a-fA-F0-9]{1,4})/([a-fA-F0-9]{1,4})")

func darkBackground(reply, colors string) bool {
	if parts := backgroundReply.FindStringSubmatch(reply); parts != nil {
		var brightness float64
		for i, weight := range []float64{0.299, 0.587, 0.114} {
			channel := parts[i+1]
			n, _ := strconv.ParseUint(channel, 16, 16)
			maxValue := uint64(1)<<(4*len(channel)) - 1
			brightness += weight * float64(n) / float64(maxValue)
		}
		return brightness < 0.55
	}
	switch colors[strings.LastIndex(colors, ";")+1:] {
	case "7", "15":
		return false
	}
	return true
}

func (m *model) applyTheme() {
	dark := m.terminalDark
	switch m.book.Theme {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	lipgloss.SetHasDarkBackground(dark)
}

func (m *model) themeMenu() tea.Cmd {
	p := m.show("界面配色")
	for _, option := range []struct{ key, label string }{{"", "跟随终端"}, {"dark", "深色背景"}, {"light", "浅色背景"}} {
		if m.book.Theme == option.key {
			p.pick = len(p.rows)
		}
		p.add(option.label, func() tea.Cmd {
			m.book.Theme = option.key
			m.applyTheme()
			m.remember()
			m.finish("配色已切换 · " + option.label)
			return tea.ClearScreen
		})
	}
	return nil
}

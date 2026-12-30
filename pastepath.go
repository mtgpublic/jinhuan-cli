package main

import (
	"errors"
	"github.com/atotto/clipboard"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

var drivePath = regexp.MustCompile(`^[a-zA-Z]:[\\/]`)
var embeddedPath = regexp.MustCompile(`(?i)(?:[a-z]:(?:\\|/[^/])|file:///|\\\\)[^\r\n]*\.(png|jpe?g|gif|webp|bmp|heic|avif|tiff?|jfif|svg)\b`)
var imageSuffix = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|bmp|heic|avif|tiff?|jfif|svg)$`)

func pastedPath(raw string) (string, bool, error) {
	path := strings.Trim(strings.TrimSpace(raw), "\"'")
	if strings.HasPrefix(strings.ToLower(path), "file:") {
		u, err := url.Parse(path)
		if err != nil || u.Host != "" && u.Host != "localhost" {
			return "", true, errors.New("请粘贴本机图片")
		}
		path = u.Path
		if runtime.GOOS == "windows" && drivePath.MatchString(strings.TrimPrefix(path, "/")) {
			path = strings.TrimPrefix(path, "/")
		}
	}
	if strings.HasPrefix(path, "/img ") {
		return "", false, nil
	}
	if !imageSuffix.MatchString(path) || !(drivePath.MatchString(path) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\\`)) {
		return "", false, nil
	}
	if strings.HasPrefix(path, "//") || strings.HasPrefix(path, `\\`) || strings.ContainsAny(path, "\r\n\x00") || strings.Contains(path, `" "`) {
		return "", true, errors.New("请一次粘贴一张本机图片")
	}
	if !filepath.IsAbs(path) {
		return "", true, errors.New("图片路径不属于当前系统")
	}
	return strings.ReplaceAll(path, `\ `, " "), true, nil
}
func (m *model) stagePath(raw string, replace bool) (tea.Cmd, bool) {
	path, ok, err := pastedPath(raw)
	if !ok {
		return nil, false
	}
	if err != nil {
		m.status = err.Error()
		return nil, true
	}
	if m.room().file != nil {
		m.status = "请先移除原附件"
		return nil, true
	}
	m.pasting = true
	m.status = "正在读取本地图片…"
	return func() tea.Msg {
		b, e := localFile(path)
		if e != nil {
			return pasteResult{err: e}
		}
		f, e := preparePaste(b)
		return pasteResult{file: f, err: e, replace: replace}
	}, true
}

// Windows console hosts can deliver a paste one character at a time.
// Wait for a complete suffix, then compare against the clipboard so typing
// a path manually cannot trigger a file read while it is still being edited.
type pathCandidate struct {
	value, raw string
	group      int
}

func (m *model) checkPastedPath() tea.Cmd {
	value := m.input.Value()
	if !imageSuffix.MatchString(strings.TrimRight(value, " \"'")) || m.room().file != nil || (!embeddedPath.MatchString(value) && !strings.Contains(value, "/")) {
		return nil
	}
	group := m.roomKey()
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg {
		raw, _ := clipboard.ReadAll()
		return pathCandidate{value, raw, group}
	})
}
func (m *model) acceptCandidate(c pathCandidate) tea.Cmd {
	if c.group != m.roomKey() || m.sending || m.pasting || m.pending || m.page != nil || m.menu || m.zoom || m.hidden || m.input.Value() != c.value {
		return nil
	}
	raw := strings.TrimSpace(c.raw)
	if raw == "" || !strings.HasSuffix(c.value, raw) {
		return nil
	}
	if cmd, ok := m.stagePath(raw, false); ok {
		if m.pasting {
			m.input.SetValue(strings.TrimSuffix(c.value, raw))
			m.input.CursorEnd()
		}
		return cmd
	}
	return nil
}

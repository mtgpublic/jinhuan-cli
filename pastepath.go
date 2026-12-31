package main

import (
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
)

var drivePath = regexp.MustCompile(`^[a-zA-Z]:[\\/]`)
var embeddedPath = regexp.MustCompile(`(?i)(?:[a-z]:(?:\\|/[^/])|file:///|\\\\)[^\r\n]*\.(png|jpe?g|gif|webp|bmp|heic|avif|tiff?|jfif|svg|mp4|webm|mov|m4v)\b`)
var imageSuffix = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|bmp|heic|avif|tiff?|jfif|svg|mp4|webm|mov|m4v)$`)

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

var pathSeparator = regexp.MustCompile(`(?:["'][ \t]+["']|[\r\n]+)`)

func pastedPaths(raw string) ([]string, bool, error) {
	var paths []string
	for _, part := range pathSeparator.Split(strings.TrimSpace(raw), -1) {
		path, ok, e := pastedPath(part)
		if e != nil {
			return nil, true, e
		}
		if !ok {
			if len(paths) > 0 {
				return nil, true, errors.New("请只粘贴图片或视频路径")
			}
			return nil, false, nil
		}
		paths = append(paths, path)
	}
	return paths, len(paths) > 0, nil
}
func (m *model) stagePath(raw string, replace bool) (tea.Cmd, bool) {
	paths, ok, err := pastedPaths(raw)
	if !ok {
		return nil, false
	}
	if err != nil {
		m.status = err.Error()
		return nil, true
	}
	f := m.room().file
	if f != nil && f.source != nil {
		m.status = "请先移除收藏附件"
		return nil, true
	}
	if len(f.items())+len(paths) > maxAttachments {
		m.status = "一条消息最多 12 个附件"
		return nil, true
	}
	m.pasting = true
	m.status = "正在读取本地附件…"
	ctx := m.ctx
	return func() tea.Msg { return readAttachments(ctx, paths, replace) }, true
}

// Windows console hosts can deliver a paste one character at a time.
// Wait for a complete suffix. A terminal can synthesize a file path from
// CF_HDROP even when the clipboard has no text representation.
type pathCandidate struct {
	value, raw string
	serial     int
}

func mediaSuffix(value string) string {
	v := strings.TrimRight(value, " \"'\t")
	if !imageSuffix.MatchString(v) || strings.HasPrefix(strings.TrimSpace(v), "/img ") {
		return ""
	}
	if loc := embeddedPath.FindStringIndex(v); loc != nil && loc[1] == len(v) {
		start := loc[0]
		if start > 0 && (v[start-1] == '"' || v[start-1] == '\'') {
			start--
		}
		return value[start:]
	}
	if strings.HasPrefix(strings.TrimLeft(v, " \"'"), "/") {
		return value
	}
	return ""
}

func (m *model) checkPastedPath() tea.Cmd {
	value := m.input.Value()
	if !imageSuffix.MatchString(strings.TrimRight(value, " \"'")) || (!embeddedPath.MatchString(value) && !strings.Contains(value, "/")) {
		return nil
	}
	serial := m.serial
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg {
		raw := mediaSuffix(value)
		if raw == "" {
			raw, _ = clipboard.ReadAll()
		}
		return pathCandidate{value, raw, serial}
	})
}
func (m *model) acceptCandidate(c pathCandidate) tea.Cmd {
	serial := m.serial
	if c.serial != serial || m.sending || m.pasting || m.pending || m.page != nil || m.menu || m.zoom || m.hidden || m.input.Value() != c.value {
		return nil
	}
	raw := c.raw
	if raw == "" || !strings.HasSuffix(c.value, raw) {
		raw = mediaSuffix(c.value)
		if raw == "" {
			return nil
		}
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

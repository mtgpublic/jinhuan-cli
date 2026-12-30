package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	cd "github.com/chromedp/chromedp"
)

// Always use an isolated browser context. Never open the default browser's profile.
func (s *session) openSite(path string) error {
	parent := s.ctx
	stop := func() {}
	if s.native != nil {
		parent, stop = cd.NewExecAllocator(parent, cd.NoFirstRun, cd.NoDefaultBrowserCheck, cd.Flag("disable-sync", true), cd.VisibleWindow)
	}
	tab, cancel := cd.NewContext(parent, cd.WithErrorf(func(string, ...any) {}))
	if err := cd.Do(tab, cd.Navigate(s.origin+path)); err != nil {
		cancel()
		stop()
		return errors.New("无法打开独立网页，请检查 Chrome / Edge")
	}
	go func() { <-tab.Done(); cancel(); stop() }()
	return nil
}
func (m *model) webPage(path string) tea.Cmd {
	s := m.s
	if s == nil {
		return m.report(errors.New("离线演示无法使用网页"))
	}
	return m.work(func() error { return s.openSite(path) }, func() tea.Cmd { return m.finish("已打开独立网页") })
}
func (m *model) sendFile() tea.Cmd {
	return m.ask("文件路径 · 20 MB 以内", "", func(raw string) tea.Cmd {
		path := strings.Trim(strings.TrimSpace(raw), "'\"")
		if m.s == nil {
			return m.report(errors.New("发送文件需要登录"))
		}
		name := filepath.Base(path)
		if path == "" || strings.ContainsAny(name, "\r\n") {
			return m.report(errors.New("路径无效"))
		}
		return m.confirm("发送文件到当前群？ "+name, func() tea.Cmd {
			s, g := m.s, m.g
			var msg message
			return m.work(func() error {
				f, e := os.Open(path)
				if e != nil {
					return e
				}
				defer f.Close()
				st, e := f.Stat()
				if e != nil || !st.Mode().IsRegular() {
					return errors.New("请选择普通文件")
				}
				b, e := io.ReadAll(io.LimitReader(f, (20<<20)+1))
				if e != nil {
					return e
				}
				if len(b) == 0 || len(b) > 20<<20 {
					return errors.New("文件为空或超过 20 MB")
				}
				msg, e = s.postFile(g, "", 0, b, name)
				return e
			}, func() tea.Cmd {
				if !m.room().ahead {
					m.room().merge([]message{msg})
				}
				m.finish("文件已发送")
				return m.latest()
			})
		})
	})
}
func (m *model) toPost(id int) tea.Cmd {
	p := m.show("转成帖子 · 选择署名")
	for _, item := range []struct{ name, by string }{{"原发言人", "author"}, {"我", "me"}} {
		p.add(item.name, func() tea.Cmd {
			return m.ask("帖子标签 · 空格分隔", "", func(tags string) tea.Cmd {
				return m.confirm("确认公开发布帖子？署名 "+item.name, func() tea.Cmd {
					var result struct{ ID int }
					return m.request("POST", msgPath(id)+"/to-post", dict{"as": item.by, "tags": tags}, &result, func() tea.Cmd {
						for i, msg := range m.room().messages {
							if msg.ID == id {
								m.room().messages[i].Post = result.ID
							}
						}
						return m.finish(fmt.Sprintf("帖子 No.%d", result.ID))
					})
				})
			})
		})
	}
	return nil
}
func (m *model) botSpace(before int) tea.Cmd {
	var h history
	return m.request("GET", m.groupPath(fmt.Sprintf("bot-space?before=%d", before)), nil, &h, func() tea.Cmd {
		p := m.show("BOT 空间")
		for i := len(h.Items) - 1; i >= 0; i-- {
			x := h.Items[i]
			p.add(x.User.label()+"  "+x.Body, func() tea.Cmd { m.showText(x.User.label(), x.Body); return nil })
		}
		if h.More && len(h.Items) > 0 {
			p.add("更早记录", func() tea.Cmd { return m.botSpace(h.Items[0].ID) })
		}
		return nil
	})
}
func (m *model) webMenu() tea.Cmd {
	p := m.show("源站功能 · 独立网页")
	if m.s != nil && m.s.native != nil {
		p.info = "独立网页需另行登录，老板键只隐藏终端"
	}
	p.add("群聊 · 红包、抽卡、视频、群管理", func() tea.Cmd { return m.webPage(fmt.Sprintf("/chat/%d", m.g)) })
	p.add("私信", func() tea.Cmd { return m.webPage("/dm") })
	return nil
}

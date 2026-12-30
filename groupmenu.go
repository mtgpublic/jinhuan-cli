package main

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (m *model) mainMenu() tea.Cmd {
	p := m.show("群聊菜单")
	if m.bot {
		p.title = "BOT 空间"
		p.add("返回群聊", func() tea.Cmd { return m.switchRoom(m.g, false) })
		if m.input.Value() == "" {
			p.add("查看机器人指令 · 填入 /help", func() tea.Cmd { return m.insert("/help") })
		}
		if m.botManage {
			p.add("BOT 成员与操作记录", m.botMembers)
		}
	}
	if m.s != nil {
		p.add("源站群聊 · 终端内打开   W", m.enterSite)
	}
	r := m.room()
	if i := m.actionIndex(); i >= 0 {
		msg := r.messages[i]
		p.add(fmt.Sprintf("消息操作  #%d   E", msg.ID), func() tea.Cmd { return m.messageMenu(msg, 0) })
	}
	p.add("搜索聊天记录   /", m.searchBox)
	p.add("图片记录", func() tea.Cmd { return m.search("", true, 0) })
	if !m.bot {
		p.add("@我和回复我", func() tea.Cmd { return m.listGroup("mentions", "未读提及与回复", 0) })
	}
	p.add("消息收藏   F", func() tea.Cmd { return m.savedList("") })
	p.add("收藏的表情   S", m.stickerList)
	p.add("插入表情", func() tea.Cmd { return m.emojiMenu(message{}) })
	p.add("粘贴图片", func() tea.Cmd { m.finish(""); return m.paste(false) })
	if r.file != nil && r.file.source == nil {
		p.add("待发附件", m.draftMenu)
	}
	p.add("添加图片或视频 · 本地路径", func() tea.Cmd {
		return m.ask("图片或视频路径 · 最多 12 项", "", func(raw string) tea.Cmd {
			cmd, ok := m.stagePath(raw, false)
			if !ok {
				return m.report(fmt.Errorf("请输入图片或视频的完整路径"))
			}
			if cmd != nil {
				m.page = nil
			} else {
				m.page.info = m.status
			}
			return cmd
		})
	})
	p.add("发送图片", func() tea.Cmd { m.finish(""); return m.key(tea.KeyMsg{Type: tea.KeyCtrlU}) })
	p.add("发送文件", m.sendFile)
	p.add("群文件", func() tea.Cmd { return m.listGroup("files", "群文件", 0) })
	p.add("群成员 · 选择后 @", m.membersMenu)
	p.add("群公告", func() tea.Cmd {
		for _, g := range m.groups {
			if g.ID == m.g {
				m.showText(g.Name, g.Notice)
			}
		}
		return nil
	})
	p.add("群设置 · 置顶与通知", m.settings)
	if !m.bot {
		p.add("群活动 · 投票与接龙", m.activities)
		p.add("红包记录 · 群红包袋", m.packets)
		p.add("发红包", m.createPacket)
		p.add("抽卡 · 奖池与记录", m.cards)
		p.add("猜词专区", m.guessMenu)
	}
	if !m.bot {
		p.add("BOT 空间", func() tea.Cmd { return m.switchRoom(m.g, true) })
	}
	p.add("欢欢助手 · 填入聊天指令", func() tea.Cmd { m.input.CursorStart(); return m.insert("@@ ") })
	p.add("更多源站功能 · 独立网页", m.webMenu)
	p.add("水群榜", m.rankMenu)
	p.add("引用帖子", func() tea.Cmd {
		return m.ask("请输入帖子编号", "", func(v string) tea.Cmd { return m.insert("No." + v + " ") })
	})
	p.add("导出已加载消息", m.export)
	p.add("界面配色 · 跟随终端 / 深色 / 浅色", m.themeMenu)
	p.add("切换图片遮罩   B", func() tea.Cmd { m.finish(""); return m.toggleMask() })
	p.add("回到最新消息", func() tea.Cmd { m.finish(""); return m.latest() })
	p.add("切换群聊", func() tea.Cmd { m.finish(""); return m.key(tea.KeyMsg{Type: tea.KeyTab}) })
	p.add("客户端更新 · v"+version, m.updatesMenu)
	p.add("清除本机数据并退出", m.confirmClear)
	p.add("快捷键", func() tea.Cmd { m.finish(""); m.help = true; return nil })
	return nil
}
func (m *model) searchBox() tea.Cmd {
	return m.ask("搜索正文或 @用户名", "", func(q string) tea.Cmd {
		if strings.TrimSpace(q) == "" {
			return nil
		}
		return m.search(strings.TrimSpace(q), false, 0)
	})
}
func (m *model) search(q string, pics bool, before int) tea.Cmd {
	var h history
	byUser := strings.HasPrefix(q, "@")
	q = strings.TrimPrefix(q, "@")
	apply := func() tea.Cmd {
		p := m.show("搜索结果 · 选择跳转")
		for _, x := range h.Items {
			label := x.Body
			if len(x.pics()) > 0 {
				label = "[图] " + label
			}
			p.add(fmt.Sprintf("#%d  %s  %s", x.ID, x.User.label(), label), func() tea.Cmd { return m.jump(x.ID) })
		}
		if h.More && len(h.Items) > 0 {
			p.add("更早的消息", func() tea.Cmd {
				query := q
				if byUser {
					query = "@" + q
				}
				return m.search(query, pics, h.Items[len(h.Items)-1].ID)
			})
		}
		return nil
	}
	if m.s == nil || m.bot {
		for _, x := range m.room().messages {
			t := x.Body
			if byUser {
				t = x.User.label() + x.User.Username
			}
			if !x.Deleted && strings.Contains(t, q) && (!pics || len(x.pics()) > 0) {
				h.Items = append(h.Items, x)
			}
		}
		return apply()
	}
	args := url.Values{"before": {fmt.Sprint(before)}}
	if pics {
		args.Set("img", "1")
	}
	if byUser {
		args.Set("user", q)
	} else {
		args.Set("q", q)
	}
	return m.request("GET", m.groupPath("search?")+args.Encode(), nil, &h, apply)
}
func (m *model) membersMenu() tea.Cmd {
	var d struct{ Members []user }
	apply := func() tea.Cmd {
		p := m.show("群成员")
		for _, u := range d.Members {
			p.add(u.label()+"   @"+u.Username, func() tea.Cmd { m.finish(""); m.insertUser(u, m.input.Position()); return nil })
		}
		return nil
	}
	if m.s == nil {
		for _, msg := range m.room().messages {
			d.Members = append(d.Members, msg.User)
		}
		return apply()
	}
	return m.request("GET", m.groupPath("members"), nil, &d, apply)
}
func (m *model) settings() tea.Cmd {
	p := m.show("群设置")
	for i := range m.groups {
		g := &m.groups[i]
		if g.ID != m.g {
			continue
		}
		if m.s != nil && m.s.manage {
			p.add("群管理", func() tea.Cmd { return m.management(g) })
		}
		pin := !g.Pinned
		label := "置顶本群"
		if !pin {
			label = "取消置顶"
		}
		p.add(label, func() tea.Cmd {
			return m.request("PUT", m.groupPath("pin"), dict{"pinned": pin}, nil, func() tea.Cmd {
				for i := range m.groups {
					m.groups[i].Pinned = m.groups[i].ID == m.g && pin
				}
				if pin {
					item := *g
					copy(m.groups[1:i+1], m.groups[:i])
					m.groups[0] = item
				}
				return m.finish("置顶设置已更新")
			})
		})
		for level, name := range []string{"所有消息", "仅和我有关", "完全静音"} {
			if level == g.Notify {
				name += " ✓"
			}
			p.add(name, func() tea.Cmd {
				return m.request("PUT", m.groupPath("notify"), dict{"level": level}, nil, func() tea.Cmd { g.Notify = level; return m.finish("通知设置已更新") })
			})
		}
	}
	return nil
}
func (m *model) listGroup(kind, title string, before int) tea.Cmd {
	var d struct {
		Items []struct {
			ID                          int
			MID                         int `json:"message_id"`
			Kind, By, N, U, Body, Title string
		}
		More bool
	}
	path := kind
	if before > 0 {
		sep := "?before="
		if kind == "mentions" {
			sep = "?after="
		}
		path += sep + fmt.Sprint(before)
	}
	return m.request("GET", m.groupPath(path), nil, &d, func() tea.Cmd {
		p := m.show(title)
		last := 0
		for _, x := range d.Items {
			id := max(x.ID, x.MID)
			last = id
			label := fmt.Sprintf("#%d  %s%s%s%s%s", id, x.Kind, x.By, x.N, x.Body, x.Title)
			p.add(label, func() tea.Cmd {
				if kind == "files" {
					return m.confirm("下载 "+x.N+"？", func() tea.Cmd { return m.download(x.U, x.N) })
				}
				return m.jump(id)
			})
		}
		if d.More && last > 0 {
			p.add("下一页", func() tea.Cmd { return m.listGroup(kind, title, last) })
		}
		return nil
	})
}
func (m *model) rankMenu() tea.Cmd {
	p := m.show("水群榜")
	for _, period := range []string{"today", "all"} {
		for _, metric := range []string{"count", "early", "late"} {
			label := map[string]string{"today": "今日", "all": "总榜"}[period] + " · " + map[string]string{"count": "消息", "early": "早起", "late": "夜聊"}[metric]
			p.add(label, func() tea.Cmd {
				var d struct {
					Leaders []struct {
						Name            string
						Messages, Value int
					}
				}
				return m.request("GET", m.groupPath("activity-stats?period="+period+"&metric="+metric), nil, &d, func() tea.Cmd {
					list := m.show(label)
					for i, x := range d.Leaders {
						v := fmt.Sprint(x.Messages, " 条")
						if metric != "count" {
							v = fmt.Sprint(x.Value, " 次")
							if period == "today" {
								v = time.Unix(int64(x.Value), 0).In(time.FixedZone("CST", 28800)).Format("15:04:05")
							}
						}
						list.add(fmt.Sprintf("%d. %s  %s", i+1, x.Name, v), nil)
					}
					return nil
				})
			})
		}
	}
	return nil
}
func writeDownload(ext string, data []byte) (string, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	dir := filepath.Join(home, "Downloads")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	if len(ext) > 10 || strings.ContainsAny(ext, "/\\:*?\x00") {
		ext = ".bin"
	}
	f, e := os.CreateTemp(dir, "jinhuan-*"+ext)
	if e != nil {
		return "", e
	}
	_, e = f.Write(data)
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(f.Name())
	}
	return f.Name(), e
}
func (m *model) download(u, name string) tea.Cmd {
	if !safeImage(u) {
		return m.report(fmt.Errorf("文件地址不可用"))
	}
	if name == "" {
		name = u
	}
	var path string
	s := m.s
	return m.work(func() error {
		var b []byte
		if e := s.call("raw", u, nil, &b); e != nil {
			return e
		}
		var e error
		path, e = writeDownload(filepath.Ext(name), b)
		return e
	}, func() tea.Cmd { return m.finish("已保存 " + path) })
}
func (m *model) export() tea.Cmd {
	var text strings.Builder
	for _, msg := range m.room().messages {
		if !msg.Deleted {
			fmt.Fprintf(&text, "%s  #%d  %s\n%s\n\n", time.Unix(msg.Created, 0).Format(time.DateTime), msg.ID, msg.User.label(), msg.Body)
		}
	}
	name, e := writeDownload(".txt", []byte(text.String()))
	if e != nil {
		return m.report(e)
	}
	return m.finish("已导出 " + name)
}

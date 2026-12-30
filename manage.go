package main

import (
	"fmt"
	"net/url"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) management(g *group) tea.Cmd {
	p := m.show("群管理 · " + g.Name)
	for _, item := range []struct{ title, field, initial, method, path string }{
		{"修改群名", "name", g.Name, "PATCH", ""}, {"编辑公告", "notice", g.Notice, "PUT", "notice"},
	} {
		p.add(item.title, func() tea.Cmd {
			return m.ask(item.title, item.initial, func(value string) tea.Cmd {
				return m.confirm("确认"+item.title+"？", func() tea.Cmd {
					path := strings.TrimSuffix(m.groupPath(item.path), "/")
					return m.request(item.method, path, dict{item.field: value}, nil, func() tea.Cmd {
						if item.field == "name" {
							g.Name = value
						} else {
							g.Notice = value
						}
						return m.finish("已更新")
					})
				})
			})
		})
	}
	p.add("邀请成员", func() tea.Cmd {
		return m.ask("用户名 · 多人用空格分隔", "", func(v string) tea.Cmd {
			names := strings.Fields(v)
			if len(names) == 0 {
				return nil
			}
			return m.confirm("邀请 "+strings.Join(names, "、")+"？", func() tea.Cmd {
				var d struct {
					Added   int
					Missing []string
				}
				return m.request("POST", m.groupPath("members"), dict{"usernames": names}, &d, func() tea.Cmd {
					return m.finish(fmt.Sprintf("加入 %d 人，未找到 %d 人", d.Added, len(d.Missing)))
				})
			})
		})
	})
	p.add("入群申请", m.requests)
	p.add("管理成员", func() tea.Cmd { return m.manageUsers(0, "") })
	p.add("搜索成员", func() tea.Cmd {
		return m.ask("用户名或昵称", "", func(q string) tea.Cmd { return m.manageUsers(0, q) })
	})
	return nil
}
func (m *model) requests() tea.Cmd {
	var data struct {
		Users []struct {
			ID                     int
			Name, Username, Reason string
			Key                    string `json:"review_key"`
		}
	}
	return m.request("GET", m.groupPath("outside?view=membership&kind=req"), nil, &data, func() tea.Cmd {
		p := m.show("入群申请")
		for _, x := range data.Users {
			id := fmt.Sprint(x.ID)
			if m.g == 1 {
				id = x.Key
			}
			if id == "" {
				continue
			}
			p.add(x.Name+" @"+x.Username+" "+x.Reason, func() tea.Cmd {
				d := m.show(x.Username)
				for _, allow := range []bool{true, false} {
					label := "同意"
					if !allow {
						label = "拒绝"
					}
					d.add(label, func() tea.Cmd {
						return m.confirm(label+"该申请？", func() tea.Cmd {
							return m.action("POST", m.groupPath("join-req/"+url.PathEscape(id)), dict{"ok": allow}, "已处理")
						})
					})
				}
				m.detailRows(d, x.Reason)
				return nil
			})
		}
		return nil
	})
}
func (m *model) manageUsers(page int, q string) tea.Cmd {
	var data struct {
		Members []struct {
			ID             int
			Name, Username string
		}
		More bool
	}
	return m.request("GET", m.groupPath(fmt.Sprintf("members?view=manage&page=%d&q=%s", page, url.QueryEscape(q))), nil, &data, func() tea.Cmd {
		p := m.show("管理成员")
		for _, u := range data.Members {
			p.add(u.Name+" @"+u.Username, func() tea.Cmd {
				d := m.show(u.Username)
				for _, op := range []struct{ title, verb, path string }{{"标记 BOT", "PUT", "bot-space/members/"}, {"取消 BOT", "DELETE", "bot-space/members/"}, {"移出本群", "DELETE", "members/"}} {
					d.add(op.title, func() tea.Cmd {
						return m.confirm(op.title+" @"+u.Username+"？", func() tea.Cmd { return m.action(op.verb, m.groupPath(op.path+fmt.Sprint(u.ID)), dict{}, "已处理") })
					})
				}
				return nil
			})
		}
		if data.More {
			p.add("下一页", func() tea.Cmd { return m.manageUsers(page+1, q) })
		}
		return nil
	})
}

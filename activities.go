package main

import (
	"crypto/rand"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) activities() tea.Cmd {
	p := m.show("群活动")
	for _, kind := range []string{"polls", "rollcalls"} {
		name := "投票"
		if kind == "rollcalls" {
			name = "接龙"
		}
		p.add(name+"列表", func() tea.Cmd { return m.listGroup("activities?kind="+kind, name, 0) })
		p.add("发起"+name, func() tea.Cmd {
			title := "接龙主题 · 24 小时"
			if kind == "polls" {
				title = "匿名投票 · 24 小时 · 问题|选项1|选项2"
			}
			return m.ask(title, "", func(v string) tea.Cmd {
				var b [16]byte
				rand.Read(b[:])
				data := dict{"minutes": 1440, "request_id": fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])}
				if kind == "polls" {
					a := strings.Split(v, "|")
					if len(a) < 3 {
						return m.report(fmt.Errorf("请用 | 分隔问题和至少两个选项"))
					}
					data["question"] = a[0]
					data["options"] = a[1:]
					data["anonymous"] = true
				} else {
					data["topic"] = v
				}
				return m.confirm("确认发到当前群聊？", func() tea.Cmd { return m.action("POST", m.groupPath(kind), data, "已发起"+name) })
			})
		})
	}
	return nil
}
func (m *model) activity(kind string, id int) tea.Cmd {
	path := fmt.Sprintf("/api/chat/%s/%d", kind, id)
	var d struct {
		Question, Topic string
		Count           int
		CanVote         bool `json:"can_vote"`
		Change          bool `json:"can_change_vote"`
		MyVote          *int `json:"my_vote"`
		Join            bool `json:"can_join"`
		Leave           bool `json:"can_leave"`
		End             bool `json:"can_end"`
		Options         []struct {
			Name  string
			Count *int
		}
		Entries []struct {
			Name, Username string
			Position       int
		}
	}
	return m.request("GET", path, nil, &d, func() tea.Cmd {
		p := m.show(d.Question + d.Topic)
		for i, x := range d.Options {
			label := x.Name
			if x.Count != nil {
				label += fmt.Sprintf("  %d 票", *x.Count)
			}
			if d.MyVote != nil && *d.MyVote == i {
				label += " ✓"
			}
			if d.CanVote || d.Change {
				p.add(label, func() tea.Cmd {
					verb := "POST"
					if d.MyVote != nil {
						verb = "PATCH"
					}
					return m.confirm("确认投票给 "+x.Name+"？", func() tea.Cmd { return m.action(verb, path+"/vote", dict{"choice": i}, "已投票") })
				})
			} else {
				p.add(label, nil)
			}
		}
		if d.Join || d.Leave {
			label, verb := "参加接龙", "POST"
			if d.Leave {
				label, verb = "退出接龙", "DELETE"
			}
			p.add(label, func() tea.Cmd {
				return m.confirm(label+"？", func() tea.Cmd { return m.action(verb, path+"/join", dict{}, "已更新接龙") })
			})
		}
		if d.End {
			p.add("结束活动", func() tea.Cmd {
				return m.confirm("提前结束活动？", func() tea.Cmd { return m.action("POST", path+"/end", dict{}, "已结束") })
			})
		}
		for _, x := range d.Entries {
			p.add(fmt.Sprintf("%d. %s %s", x.Position, x.Name, x.Username), nil)
		}
		p.add("定位消息", func() tea.Cmd { return m.jump(id) })
		return nil
	})
}

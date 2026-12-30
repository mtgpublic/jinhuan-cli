package main

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func requestID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func activityTime(ts int64) string {
	if ts == 0 {
		return "无截止时间"
	}
	return time.Unix(ts, 0).Local().Format("01-02 15:04") + " 截止"
}

type activitiesResponse struct {
	AnonymousOnly bool `json:"anonymous_only"`
	InProgress    bool `json:"rollcall_in_progress"`
	Items         []struct {
		ID     int
		Title  string
		Closed int
		Ends   int64 `json:"ends_at"`
	}
}

func (m *model) activities() tea.Cmd {
	p := m.show("群活动")
	for _, kind := range []string{"polls", "rollcalls"} {
		name := "投票"
		if kind == "rollcalls" {
			name = "接龙"
		}
		for _, create := range []bool{false, true} {
			label := name + "列表"
			if create {
				label = "发起" + name
			}
			p.add(label, func() tea.Cmd {
				var data activitiesResponse
				return m.request("GET", m.groupPath("activities?kind="+kind), nil, &data, func() tea.Cmd {
					if create {
						if data.InProgress {
							return m.report(fmt.Errorf("群内已有进行中的接龙"))
						}
						return m.createActivity(kind, data.AnonymousOnly)
					}
					list := m.show(name + "列表")
					for _, a := range data.Items {
						state := activityTime(a.Ends)
						if a.Closed != 0 {
							state = "已结束"
						}
						list.add(fmt.Sprintf("#%d  %s  ·  %s", a.ID, a.Title, state), func() tea.Cmd { return m.activity(kind, a.ID) })
					}
					return nil
				})
			})
		}
	}
	return nil
}
func (m *model) createActivity(kind string, anonymousOnly bool) tea.Cmd {
	poll := kind == "polls"
	hint := "接龙主题"
	if poll {
		hint = "投票 · 问题|选项1|选项2 · 最多 10 项"
	}
	return m.ask(hint, "", func(raw string) tea.Cmd {
		title := strings.TrimSpace(raw)
		var options []string
		if poll {
			a := strings.Split(title, "|")
			if len(a) < 3 || len(a) > 11 {
				return m.report(fmt.Errorf("请用 | 分隔问题和 2–10 个选项"))
			}
			title = strings.TrimSpace(a[0])
			for _, s := range a[1:] {
				s = strings.TrimSpace(s)
				if s == "" || len([]rune(s)) > 60 {
					return m.report(fmt.Errorf("每个选项需填写 1–60 个字"))
				}
				options = append(options, s)
			}
		}
		if title == "" || len([]rune(title)) > 120 {
			return m.report(fmt.Errorf("主题需填写 1–120 个字"))
		}
		p := m.show(title)
		minutes, capacity, anonymous := 60, 0, true
		if poll {
			minutes = 10
		}
		var draw func()
		draw = func() {
			p.rows = nil
			nonce := requestID()
			duration := fmt.Sprintf("%d 分钟", minutes)
			if minutes == 0 {
				duration = "无截止时间"
			}
			p.add("截止时间 · "+duration, func() tea.Cmd {
				label := "分钟数 · 1–10080"
				if !poll {
					label += " · 0 不限"
				}
				return m.ask(label, strconv.Itoa(minutes), func(v string) tea.Cmd {
					n, e := strconv.Atoi(strings.TrimSpace(v))
					if e != nil || n < 0 || n > 10080 || poll && n == 0 {
						return m.report(fmt.Errorf("请填写有效分钟数，最长 7 天"))
					}
					minutes = n
					m.page = p
					draw()
					return nil
				})
			})
			if poll {
				label := "匿名投票"
				if !anonymous {
					label = "实名投票 · 结果显示投票人"
				}
				if anonymousOnly {
					p.add("本群仅支持匿名投票", nil)
				} else {
					p.add("投票方式 · "+label+" · 点击切换", func() tea.Cmd { anonymous = !anonymous; draw(); return nil })
				}
				for i, s := range options {
					p.add(fmt.Sprintf("%d. %s", i+1, s), nil)
				}
			} else {
				limit := "不限"
				if capacity > 0 {
					limit = strconv.Itoa(capacity)
				}
				p.add("人数上限 · "+limit, func() tea.Cmd {
					return m.ask("人数上限 · 1–10000 · 留空不限", "", func(v string) tea.Cmd {
						v = strings.TrimSpace(v)
						n, e := strconv.Atoi(v)
						if v != "" && (e != nil || n < 1 || n > 10000) {
							return m.report(fmt.Errorf("请填写 1–10000 或留空"))
						}
						capacity = n
						m.page = p
						draw()
						return nil
					})
				})
			}
			p.add("确认发布到本群", func() tea.Cmd {
				payload := dict{"request_id": nonce}
				if minutes > 0 {
					payload["minutes"] = minutes
				}
				if poll {
					payload["question"] = title
					payload["options"] = options
					payload["anonymous"] = anonymous
				} else {
					payload["topic"] = title
					if capacity > 0 {
						payload["capacity"] = capacity
					}
				}
				var out struct {
					ID int `json:"message_id"`
				}
				return m.request("POST", m.groupPath(kind), payload, &out, func() tea.Cmd {
					if out.ID == 0 {
						return m.report(fmt.Errorf("未收到活动编号，请核对群消息"))
					}
					m.page = p.back.back
					return m.activity(kind, out.ID)
				})
			})
		}
		draw()
		return nil
	})
}
func (m *model) activity(kind string, id int) tea.Cmd { return m.activityPage(kind, id, 0, m.page) }
func (m *model) activityPage(kind string, id, offset int, back *panel) tea.Cmd {
	path := fmt.Sprintf("/api/chat/%s/%d", kind, id)
	var d struct {
		Question, Topic, Kind string
		Tag                   string `json:"tag_state"`
		Count, Capacity       int
		Next, Prev            *int
		Closed, Anonymous     bool
		Ends                  int64 `json:"ends_at"`
		Early                 bool  `json:"ended_early"`
		Order                 int   `json:"my_order"`
		CanVote               bool  `json:"can_vote"`
		Change                bool  `json:"can_change_vote"`
		MyVote                *int  `json:"my_vote"`
		Join                  bool  `json:"can_join"`
		Leave                 bool  `json:"can_leave"`
		End                   bool  `json:"can_end"`
		Options               []struct {
			Name   string
			Count  *int
			Voters []user
		}
		Entries []struct {
			Name, Text     string
			Position, Mine int
		}
	}
	return m.request("GET", fmt.Sprintf("%s?offset=%d", path, offset), nil, &d, func() tea.Cmd {
		m.page = back
		p := m.show(d.Question + d.Topic)
		reload := func(n int) tea.Cmd { return m.activityPage(kind, id, n, back) }
		change := func(verb, suffix string, body dict) tea.Cmd {
			return m.request(verb, path+suffix, body, nil, func() tea.Cmd {
				m.page = p
				p.rows = nil
				p.add("刷新结果", func() tea.Cmd { return reload(0) })
				p.pick, p.top = 0, 0
				return reload(0)
			})
		}
		state := "进行中"
		if d.Closed {
			state = "已结束"
		}
		if d.Early {
			state = "已提前结束"
		}
		p.add(state+" · "+activityTime(d.Ends), nil)
		if kind == "polls" {
			mode := "匿名投票"
			if !d.Anonymous {
				mode = "实名投票"
			}
			if d.MyVote != nil && d.Change {
				mode += " · 选择另一项可改票一次"
			}
			p.add(mode, nil)
			if d.Kind == "autumn_tag" {
				p.add("标签审核 · "+map[string]string{"approved": "通过", "rejected": "未通过", "deleted": "已删除", "pending": "至少四票赞成，且赞成多于反对"}[d.Tag], nil)
			}
			total := 0
			for i, x := range d.Options {
				label := x.Name
				if x.Count != nil {
					total += *x.Count
					label += fmt.Sprintf("  %d 票", *x.Count)
				}
				mine := d.MyVote != nil && *d.MyVote == i
				if mine {
					label += " ✓"
				}
				if !mine && (d.CanVote || d.Change) {
					p.add(label, func() tea.Cmd {
						verb, prompt := "POST", "确认投票给 "
						if d.MyVote != nil {
							verb, prompt = "PATCH", "仅可改一次，确认改投 "
						}
						return m.confirm(prompt+x.Name+"？", func() tea.Cmd { return change(verb, "/vote", dict{"choice": i}) })
					})
				} else {
					p.add(label, nil)
				}
				for _, v := range x.Voters {
					p.add("  "+v.label()+"  @"+v.Username, nil)
				}
			}
			if len(d.Options) > 0 && d.Options[0].Count != nil {
				p.add(fmt.Sprintf("共 %d 票", total), nil)
			} else if !d.CanVote {
				p.add("当前不可投票，结束后可查看结果", nil)
			}
		} else {
			count := fmt.Sprint(d.Count)
			if d.Capacity > 0 {
				count += fmt.Sprintf(" / %d", d.Capacity)
			}
			count += " 人"
			if d.Order > 0 {
				count += fmt.Sprintf(" · 你是第 %d 位", d.Order)
			}
			p.add(count, nil)
			if d.Join {
				join := func(note string) tea.Cmd {
					return m.confirm("确认参加接龙？ "+note, func() tea.Cmd { return change("POST", "/join", dict{"text": note}) })
				}
				p.add("参加接龙", func() tea.Cmd { return join("") })
				p.add("填写备注并参加", func() tea.Cmd { return m.ask("报名备注 · 最多 100 字", "", join) })
			} else if d.Leave {
				p.add("退出接龙", func() tea.Cmd {
					return m.confirm("确认退出接龙？", func() tea.Cmd { return change("DELETE", "/join", nil) })
				})
			} else if !d.Closed {
				p.add("人数已满", nil)
			}
			for _, x := range d.Entries {
				label := fmt.Sprintf("%d. %s", x.Position, x.Name)
				if x.Mine != 0 {
					label += "（你）"
				}
				if x.Text != "" {
					label += "  " + x.Text
				}
				p.add(label, func() tea.Cmd { m.showText("接龙内容", label); return nil })
			}
			if d.Prev != nil {
				p.add("上一页", func() tea.Cmd { return reload(*d.Prev) })
			}
			if d.Next != nil {
				p.add("下一页", func() tea.Cmd { return reload(*d.Next) })
			}
		}
		if d.End {
			p.add("结束活动", func() tea.Cmd {
				return m.confirm("提前结束活动？", func() tea.Cmd { return change("POST", "/end", dict{}) })
			})
		}
		p.add("刷新结果", func() tea.Cmd { return reload(offset) })
		p.add("定位消息", func() tea.Cmd { return m.jump(id) })
		return nil
	})
}

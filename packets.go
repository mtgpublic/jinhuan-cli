package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type packet struct {
	LDC                                          *rewardView
	Provider, Game, Mode, Prompt, Phrase, Secret string
	Opened, Attempts                             int
	Solved, Unavailable                          bool
	Clue                                         struct {
		Text  string
		Tiles []string
		Rows  [][]string
	}
	Coin *struct {
		Total, Count, Remaining int
		Mine                    *int
		State, Mode             string
		Owner                   bool
		Expires                 int64 `json:"expires_at"`
		Recipients              []struct {
			user
			Amount int
		}
	} `json:"coin52"`
}

func (msg message) hasPacket() bool { return len(msg.Redpack) > 0 && string(msg.Redpack) != "null" }
func (msg message) packetTitle() string {
	var p packet
	_ = json.Unmarshal(msg.Redpack, &p)
	label := p.Prompt
	if label == "" {
		label = msg.User.label() + "的红包"
	}
	return label
}
func (m *model) packets() tea.Cmd {
	p := m.show("群红包袋")
	for _, v := range [][2]string{{"pending", "待拆"}, {"check", "待确认"}, {"puzzle", "猜谜"}, {"mine", "我发的"}, {"history", "历史"}} {
		p.add(v[1], func() tea.Cmd { return m.packetList(v[0], v[1], 0) })
	}
	p.add("发红包", m.createPacket)
	p.add("发包榜", m.packetRank)
	p.add("源站红包与猜词专区", m.enterSite)
	return nil
}
func (m *model) packetList(view, label string, before int) tea.Cmd {
	var out struct {
		Items []message
		More  bool
		Next  int
	}
	path := "redpacks?view=" + view
	if before > 0 {
		path += fmt.Sprintf("&before=%d", before)
	}
	return m.request("GET", m.groupPath(path), nil, &out, func() tea.Cmd {
		p := m.show("群红包袋 · " + label)
		for _, msg := range out.Items {
			if msg.Deleted {
				p.add("已撤回", nil)
				continue
			}
			p.add(fmt.Sprintf("#%d  %s", msg.ID, msg.packetTitle()), func() tea.Cmd { return m.openPacket(msg.ID) })
		}
		if out.More && out.Next > 0 {
			p.add("下一页", func() tea.Cmd { return m.packetList(view, label, out.Next) })
		}
		return nil
	})
}
func (m *model) packetRank() tea.Cmd {
	p := m.show("发包榜 · 站内 LDC 红包")
	for _, period := range [][2]string{{"today", "今日"}, {"all", "总榜"}} {
		for _, metric := range [][2]string{{"count", "发包次数"}, {"paid", "确认发放"}, {"declared", "创建奖池"}} {
			label := period[1] + " · " + metric[1]
			p.add(label, func() tea.Cmd {
				var out struct {
					Mine     struct{ Value int }
					MineRank int
					Leaders  []struct {
						Name  string
						Value int
					}
				}
				return m.request("GET", m.groupPath("sender-stats?period="+period[0]+"&metric="+metric[0]), nil, &out, func() tea.Cmd {
					value := func(n int) string {
						if metric[0] == "count" {
							return fmt.Sprintf("%d 次", n)
						}
						return fmt.Sprintf("%.2f LDC", float64(n)/100)
					}
					d := m.show(label)
					mine := "我 · " + value(out.Mine.Value)
					if out.MineRank > 0 {
						mine += fmt.Sprintf(" · 第 %d 名", out.MineRank)
					}
					d.add(mine, nil)
					for i, l := range out.Leaders {
						d.add(fmt.Sprintf("%d. %s  %s", i+1, l.Name, value(l.Value)), nil)
					}
					return nil
				})
			})
		}
	}
	return nil
}
func (m *model) createPacket() tea.Cmd {
	p := m.show("发红包")
	p.add("站内红包与限时抽奖", m.rewardComposer)
	for _, mode := range [][2]string{{"fixed", "等额"}, {"random", "拼手气"}} {
		p.add(mode[1]+" D币红包", func() tea.Cmd {
			return m.ask("总额|份数|有效分钟|祝福（可省略）", "", func(raw string) tea.Cmd {
				parts := strings.SplitN(raw, "|", 4)
				if len(parts) < 3 {
					return m.report(fmt.Errorf("请填写总额、份数和分钟，用 | 分隔"))
				}
				amount, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
				count, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
				minutes, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
				if amount < 1 || amount > 5000000 || count < 1 || count > 100 || count > amount || minutes < 1 || minutes > 1440 {
					return m.report(fmt.Errorf("总额 1–5000000，1–100 份，每份至少 1 币，有效期 1–1440 分钟"))
				}
				if mode[0] == "fixed" && amount%count != 0 {
					return m.report(fmt.Errorf("等额红包总额需能整除份数"))
				}
				prompt := ""
				if len(parts) > 3 {
					prompt = strings.TrimSpace(parts[3])
				}
				if len([]rune(prompt)) > 120 {
					return m.report(fmt.Errorf("祝福最多 120 字"))
				}
				return m.confirmPacket(fmt.Sprintf("扣除 %d D币 · %s %d 份 · %d 分钟", amount, mode[1], count, minutes), dict{"provider": "coin52", "kind": mode[0], "amount": amount, "count": count, "minutes": minutes, "prompt": prompt})
			})
		})
	}
	for _, item := range [][2]string{{"open", "直接拆"}, {"phrase", "群聊口令"}, {"reverse", "倒序"}, {"pairs", "相邻交换"}, {"tiles", "字块"}, {"rails", "双轨"}, {"stairs", "阶梯"}, {"radio", "电台"}} {
		p.add("文字红包 · "+item[1], func() tea.Cmd {
			hint := "内容（6–18 字）|提示"
			if item[0] == "phrase" {
				hint = "内容（6–18 字）|群聊口令|提示"
			}
			return m.ask(hint, "", func(raw string) tea.Cmd {
				parts := strings.SplitN(raw, "|", 3)
				secret := strings.TrimSpace(parts[0])
				if len([]rune(secret)) < 6 || len([]rune(secret)) > 18 {
					return m.report(fmt.Errorf("红包内容需为 6–18 个字符"))
				}
				body := dict{"provider": "native", "secret": secret, "mode": item[0]}
				if item[0] == "phrase" {
					if len(parts) < 2 || strings.TrimSpace(parts[1]) == "" {
						return m.report(fmt.Errorf("请填写群聊口令"))
					}
					body["phrase"] = parts[1]
					if len(parts) == 3 {
						body["prompt"] = parts[2]
					}
				} else {
					if item[0] != "open" {
						body["mode"] = "cipher"
						body["game"] = item[0]
					}
					if len(parts) > 1 {
						body["prompt"] = parts[1]
					}
				}
				return m.confirmPacket("发送文字红包 · "+item[1], body)
			})
		})
	}
	return nil
}
func (m *model) confirmPacket(title string, body dict) tea.Cmd {
	body["nonce"] = requestID()
	dest := fmt.Sprintf("群 #%d", m.g)
	for _, g := range m.groups {
		if g.ID == m.g {
			dest = g.Name
		}
	}
	p := m.show("确认发送红包")
	p.add("取消", func() tea.Cmd { m.page = p.back; return nil })
	m.detailRows(p, title+"\n发送到 "+dest)
	if prompt, ok := body["prompt"].(string); ok && prompt != "" {
		m.detailRows(p, prompt)
	}
	p.add("确认发送", func() tea.Cmd {
		var out struct{ Message message }
		return m.request("POST", m.groupPath("redpacks"), body, &out, func() tea.Cmd {
			if out.Message.ID == 0 {
				return m.report(fmt.Errorf("未收到回执，请核对群聊"))
			}
			m.finish("红包已发送")
			if !m.room().ahead {
				m.room().merge([]message{out.Message})
			}
			return m.openPacket(out.Message.ID)
		})
	})
	return nil
}
func (m *model) openPacket(id int) tea.Cmd {
	return m.packetAction(id, "GET", "", nil, m.page)
}
func (m *model) packetAction(id int, verb, suffix string, body dict, back *panel) tea.Cmd {
	var out struct {
		Packet  packet
		Message message
	}
	return m.request(verb, msgPath(id)+"/redpack"+suffix, body, &out, func() tea.Cmd {
		if out.Message.ID == id && !m.room().ahead {
			m.room().merge([]message{out.Message})
		}
		d := out.Packet
		m.page = back
		p := m.show(fmt.Sprintf("红包 #%d", id))
		if d.Prompt != "" {
			m.detailRows(p, d.Prompt)
		}
		post := func(path, answer string) tea.Cmd {
			return m.packetAction(id, "POST", path, dict{"answer": answer}, back)
		}
		if c := d.Coin; c != nil {
			mode := "等额"
			if c.Mode == "random" {
				mode = "拼手气"
			}
			p.add(fmt.Sprintf("%s · %d D币 · 已领 %d/%d 份", mode, c.Total, len(c.Recipients), c.Count), nil)
			p.add(activityTime(c.Expires), nil)
			switch {
			case c.Mine != nil:
				p.add(fmt.Sprintf("已领取 %d D币", *c.Mine), nil)
			case c.State == "expired":
				p.add("已过期", nil)
			case c.State == "exhausted":
				p.add("已领完", nil)
			case c.Owner:
				p.add("自己发出的红包", nil)
			case c.State == "active":
				p.add("领取 D币", func() tea.Cmd {
					return m.confirm("确认领取？", func() tea.Cmd { return post("/coin52-claim", "") })
				})
			}
			for _, r := range c.Recipients {
				p.add(fmt.Sprintf("%s  %d D币", r.label(), r.Amount), nil)
			}
		} else if d.LDC != nil {
			if d.LDC.Mode == "guess" || d.LDC.Mode == "clues" {
				m.page = back
				return m.guessRoom(id)
			}
			m.rewardPanel(p, id, d.LDC)
		} else if d.Provider != "native" || d.Game == "ldc" || d.Game == "free_guess" || d.Mode == "image" {
			p.add("进入源站群聊查看与参与", m.enterSite)
		} else if d.Solved {
			p.add(fmt.Sprintf("已拆开 · 共 %d 人拆开", d.Opened), nil)
			if d.Secret != "" {
				m.detailRows(p, d.Secret)
				p.add("复制内容", func() tea.Cmd { return m.copyText(d.Secret) })
			}
		} else if !d.Unavailable {
			if d.Mode == "cipher" {
				m.detailRows(p, d.Clue.Text+strings.Join(d.Clue.Tiles, " "))
				for _, row := range d.Clue.Rows {
					p.add(strings.Join(row, " "), nil)
				}
				p.add("输入谜底", func() tea.Cmd {
					return m.ask("输入谜底", "", func(answer string) tea.Cmd { return post("/open", answer) })
				})
			} else {
				if d.Phrase != "" {
					m.detailRows(p, "先在群内发送口令 "+d.Phrase)
					p.add("填入口令", func() tea.Cmd { return m.insert(d.Phrase) })
				}
				p.add("拆开红包", func() tea.Cmd { return post("/open", "") })
			}
		}
		p.add("刷新状态", func() tea.Cmd { return m.packetAction(id, "GET", "", nil, back) })
		p.add("定位消息", func() tea.Cmd { return m.jump(id) })
		return nil
	})
}

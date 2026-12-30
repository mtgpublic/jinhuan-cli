package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type rewardView struct {
	Mode, State, Total, Currency string
	Count                        int
	Claimed                      int   `json:"claimed_count"`
	Ends                         int64 `json:"ends_at"`
	Play                         bool  `json:"can_play"`
	Owner                        bool
	Draw                         *struct {
		At           int64 `json:"draw_at"`
		Settled      int64 `json:"settled_at"`
		Joined       bool
		Count        int `json:"participant_count"`
		Participants []user
	}
	Exclusive  *user
	Mine       *struct{ Amount, State, Receipt, Error string }
	Recipients []struct{ Name, Amount, State string }
}

func (m *model) rewardPanel(p *panel, id int, r *rewardView) {
	p.add(fmt.Sprintf("%s %s · 已领 %d/%d", r.Total, r.Currency, r.Claimed, r.Count), nil)
	p.add(activityTime(r.Ends), nil)
	if r.Exclusive != nil {
		p.add("专属 · "+r.Exclusive.label(), nil)
	}
	action, label := "claim", "领取 "+r.Currency
	eligible := r.Play
	if d := r.Draw; d != nil {
		p.add(fmt.Sprintf("限时抽奖 · %d 人参与 · %s", d.Count, activityTime(d.At)), nil)
		action, label = "enter", "参与抽奖"
		if d.Settled > 0 {
			eligible = false
			p.add("已结算", nil)
		}
		if d.Joined {
			p.add("已参与", nil)
			eligible = false
		}
		p.add("查看参与者", func() tea.Cmd {
			q := m.show("参与者")
			for _, u := range d.Participants {
				q.add(u.label(), nil)
			}
			return nil
		})
	}
	if x := r.Mine; x != nil {
		m.detailRows(p, "我的奖励 "+x.Amount+" "+r.Currency+" · "+x.State+" "+x.Receipt+" "+x.Error)
	} else if r.State != "open" {
		p.add("已结束", nil)
	} else if eligible {
		p.add(label, func() tea.Cmd {
			nonce := requestID()
			return m.confirm("确认"+label+"？", func() tea.Cmd {
				return m.request("POST", msgPath(id)+"/ldc/"+action, dict{"nonce": nonce}, nil, func() tea.Cmd { m.page = p.back; return m.openPacket(id) })
			})
		})
	}
	for _, x := range r.Recipients {
		p.add(x.Name+"  "+x.Amount+" "+r.Currency+" · "+x.State, nil)
	}
}

type guessRound struct {
	Vote *struct {
		Status          string
		Eligible        bool
		Yes, No, Needed int
		Choice          *int
	} `json:"close_vote"`
	rewardView
	ID                  int      `json:"message_id"`
	Author              string   `json:"owner_name"`
	OwnerAnswers        []string `json:"owner_answers"`
	Answer, Explanation string
	Hints               []string
	Guesses             int `json:"guess_count"`
	Questions           int `json:"question_count"`
	People              int `json:"participant_count"`
	Length              int `json:"answer_length"`
}

func (m *model) guessMenu() tea.Cmd {
	p := m.show("猜词专区")
	p.add("进入当前轮次", func() tea.Cmd { return m.guessRoom(0) })
	p.add("出题 · 无奖励", m.newGuess)
	p.add("出题队列与草稿", m.guessQueue)
	p.add("历史轮次", func() tea.Cmd { return m.guessHistory("") })
	for _, period := range [][2]string{{"today", "今日榜"}, {"all", "总榜"}} {
		p.add(period[1], func() tea.Cmd {
			var out struct {
				Mine, MineRank int
				Leaders        []struct {
					Name string
					Wins int
				}
				Totals map[string]struct{ Wins, Rounds int }
			}
			return m.request("GET", m.groupPath("guess-stats?period="+period[0]), nil, &out, func() tea.Cmd {
				q := m.show("猜词 · " + period[1])
				n := out.Totals[period[0]]
				q.add(fmt.Sprintf("全群 %d 轮 · 猜中 %d 轮", n.Rounds, n.Wins), nil)
				q.add(fmt.Sprintf("我猜中 %d 次", out.Mine), nil)
				for i, x := range out.Leaders {
					q.add(fmt.Sprintf("%d. %s · %d 次", i+1, x.Name, x.Wins), nil)
				}
				return nil
			})
		})
	}
	return nil
}
func (m *model) guessHistory(cursor string) tea.Cmd {
	var out struct {
		Items []guessRound
		Next  string
	}
	return m.request("GET", m.groupPath("guess-room?view=history&cursor="+url.QueryEscape(cursor)), nil, &out, func() tea.Cmd {
		p := m.show("猜词历史")
		for _, x := range out.Items {
			p.add(fmt.Sprintf("#%d · %s · %d 次猜测", x.ID, x.Author, x.Guesses), func() tea.Cmd { return m.guessRoom(x.ID) })
		}
		if out.Next != "" {
			p.add("下一页", func() tea.Cmd { return m.guessHistory(out.Next) })
		}
		return nil
	})
}
func (m *model) guessRoom(id int) tea.Cmd {
	var out struct{ Round *guessRound }
	path := "guess-room?view=overview"
	if id > 0 {
		path += fmt.Sprintf("&message_id=%d", id)
	}
	return m.request("GET", m.groupPath(path), nil, &out, func() tea.Cmd {
		p := m.show("猜词专区")
		r := out.Round
		refresh := func() tea.Cmd { m.page = p.back; return m.guessRoom(id) }
		if r == nil {
			p.add("暂时没有进行中的猜词", nil)
			p.add("刷新", refresh)
			p.add("出题 · 无奖励", m.newGuess)
			return nil
		}
		id = r.ID
		p.title = fmt.Sprintf("猜词 #%d · %s", id, r.Author)
		p.add(fmt.Sprintf("%d 人 · 猜测 %d 次 · 提问 %d 次", r.People, r.Guesses, r.Questions), nil)
		if r.Currency != "" {
			p.add("奖励 "+r.Total+" "+r.Currency, nil)
		}
		if r.Length > 0 {
			p.add(fmt.Sprintf("答案 %d 字", r.Length), nil)
		}
		if r.State == "open" {
			p.add(activityTime(r.Ends), nil)
			if r.Play {
				for _, x := range [][2]string{{"猜答案", "! "}, {"提问", "? "}, {"专区发言", ""}} {
					p.add(x[0], func() tea.Cmd {
						return m.ask(x[0], "", func(raw string) tea.Cmd {
							value := strings.TrimSpace(raw)
							if value == "" {
								return nil
							}
							data := dict{"nonce": requestID(), "body": x[1] + value}
							var result struct{ Entry struct{ ID int } }
							return m.confirm("发送到猜词专区？ "+x[1]+value, func() tea.Cmd {
								return m.request("POST", msgPath(id)+"/guess-room", data, &result, func() tea.Cmd {
									if result.Entry.ID == 0 {
										return m.report(fmt.Errorf("未收到发言回执"))
									}
									m.page = p
									return m.guessChat(id, 0)
								})
							})
						})
					})
				}
			}
			if v := r.Vote; v != nil && v.Status == "open" {
				p.add(fmt.Sprintf("流局投票 · 赞成 %d · 反对 %d · 需 %d", v.Yes, v.No, v.Needed), nil)
				if v.Eligible && v.Choice == nil {
					for _, agree := range []bool{true, false} {
						label := "反对流局"
						if agree {
							label = "同意流局"
						}
						p.add(label, func() tea.Cmd {
							return m.confirm("确认"+label+"？", func() tea.Cmd {
								return m.request("POST", msgPath(id)+"/guess-close", dict{"action": "vote", "agree": agree}, nil, refresh)
							})
						})
					}
				}
			} else if r.Owner {
				p.add("申请流局", func() tea.Cmd {
					return m.confirm("确认申请流局？本轮可能立即结束或进入投票", func() tea.Cmd {
						return m.request("POST", msgPath(id)+"/guess-close", dict{"action": "request"}, nil, refresh)
					})
				})
			}
			if r.Owner {
				if len(r.OwnerAnswers) > 0 {
					p.add("查看答案 · 仅自己可见", func() tea.Cmd { m.showText("本轮答案", strings.Join(r.OwnerAnswers, " / ")); return nil })
				}
				p.add("追加线索", func() tea.Cmd {
					return m.ask("线索 · 公开给所有人", "", func(text string) tea.Cmd {
						data := dict{"text": text, "nonce": requestID()}
						return m.confirm("公开线索？ "+text, func() tea.Cmd { return m.request("POST", msgPath(id)+"/guess-hints", data, nil, refresh) })
					})
				})
			}
		} else {
			p.add("本轮已结束", nil)
		}
		p.add("刷新状态", refresh)
		p.add("专区记录", func() tea.Cmd { return m.guessChat(id, 0) })
		p.add("参与名单", func() tea.Cmd { return m.guessParticipants(id, 0) })
		p.add("猜测与问答汇总", func() tea.Cmd {
			q := m.show("猜测与问答汇总")
			for _, v := range [][2]string{{"guesses", "猜测记录"}, {"facts", "肯定回答"}, {"negative", "否定回答"}, {"unknown", "无法判断"}, {"not_question", "其他发言"}} {
				q.add(v[1], func() tea.Cmd { return m.guessSummary(id, v[0], v[1], "") })
			}
			return nil
		})
		if r.Answer != "" {
			m.detailRows(p, "答案 · "+r.Answer)
			if r.Explanation != "" {
				m.detailRows(p, r.Explanation)
			}
		}
		for _, h := range r.Hints {
			m.detailRows(p, "线索 · "+h)
		}
		for _, x := range r.Recipients {
			p.add("猜中 · "+x.Name+" "+x.Amount+" "+r.Currency, nil)
		}
		p.add("定位消息", func() tea.Cmd { return m.jump(id) })
		return nil
	})
}
func (m *model) guessChat(id, before int) tea.Cmd {
	var out struct {
		Next  int
		Items []struct {
			User    user
			Body    string
			Deleted bool
			Reply   *struct{ Text, Status string }
		}
	}
	return m.request("GET", m.groupPath(fmt.Sprintf("guess-room?view=chat&message_id=%d&before=%d", id, before)), nil, &out, func() tea.Cmd {
		p := m.show("猜词专区记录")
		p.add("刷新记录", func() tea.Cmd { m.page = p.back; return m.guessChat(id, 0) })
		p.add("查看轮次", func() tea.Cmd {
			m.page = p.back
			if m.page != nil {
				m.page = m.page.back
			}
			return m.guessRoom(id)
		})
		for i := len(out.Items) - 1; i >= 0; i-- {
			x := out.Items[i]
			if x.Deleted {
				continue
			}
			m.detailRows(p, x.User.label()+" · "+x.Body)
			if x.Reply != nil {
				v := x.Reply.Text
				if v == "" {
					v = x.Reply.Status
				}
				m.detailRows(p, "  ↳ "+v)
			}
		}
		if out.Next > 0 {
			p.add("更早发言", func() tea.Cmd { return m.guessChat(id, out.Next) })
		}
		return nil
	})
}
func (m *model) newGuess() tea.Cmd {
	p := m.show("无奖励猜词 · 手动出题")
	for _, mode := range [][2]string{{"similarity", "相关度"}, {"yesno", "是非"}} {
		p.add(mode[1], func() tea.Cmd {
			return m.ask("答案（多个用 | 分隔）", "", func(answer string) tea.Cmd {
				if strings.TrimSpace(answer) == "" {
					return nil
				}
				return m.ask("预设线索（可省略，多个用 | 分隔）", "", func(hints string) tea.Cmd {
					cfg := dict{"provider": "free_guess", "mode": "guess", "response_mode": mode[0], "answers": strings.ReplaceAll(answer, "|", "\n"), "minutes": 30, "hints": strings.ReplaceAll(hints, "|", "\n"), "hint_source": "preset"}
					q := m.show("无奖励猜词 · " + mode[1] + " · 30 分钟")
					q.add("立即发起", func() tea.Cmd { return m.confirmPacket("无奖励猜词 · "+mode[1]+" · 30 分钟", cfg) })
					for _, op := range [][2]string{{"draft", "存为草稿"}, {"queue", "加入排队"}} {
						q.add(op[1], func() tea.Cmd {
							data := dict{"action": op[0], "config": cfg, "nonce": requestID()}
							return m.confirm("确认"+op[1]+"？", func() tea.Cmd {
								return m.request("POST", m.groupPath("guess-queue"), data, nil, func() tea.Cmd { m.page = p.back; return m.guessQueue() })
							})
						})
					}
					return nil
				})
			})
		})
	}
	return nil
}
func (m *model) guessQueue() tea.Cmd {
	type row struct {
		ID, State, Error string
		Mine             bool
		Name             string `json:"owner_name"`
	}
	var out struct{ Queue, Mine []row }
	return m.request("GET", m.groupPath("guess-queue"), nil, &out, func() tea.Cmd {
		p := m.show("出题队列与草稿")
		p.add("刷新队列", func() tea.Cmd { m.page = p.back; return m.guessQueue() })
		for i, x := range append(out.Queue, out.Mine...) {
			label := fmt.Sprintf("排队 %d · %s", i+1, x.Name)
			if i >= len(out.Queue) {
				label = "我的草稿 · " + x.State + " " + x.Error
			}
			if !x.Mine && i < len(out.Queue) {
				p.add(label, nil)
				continue
			}
			path := m.groupPath("guess-queue/" + url.PathEscape(x.ID))
			p.add(label, func() tea.Cmd {
				var d struct{ Config dict }
				return m.request("GET", path, nil, &d, func() tea.Cmd {
					q := m.show(label)
					if d.Config["provider"] == "free_guess" && x.State == "draft" && d.Config["answer_source"] != "auto" {
						q.add("使用草稿发起", func() tea.Cmd { return m.confirmPacket("无奖励猜词", d.Config) })
					}
					q.add("取消这条配置", func() tea.Cmd {
						return m.confirm("确认取消？", func() tea.Cmd {
							return m.request("DELETE", path, dict{}, nil, func() tea.Cmd { m.page = p.back; return m.guessQueue() })
						})
					})
					for _, k := range []string{"answers", "hints", "minutes"} {
						if v, ok := d.Config[k]; ok {
							m.detailRows(q, fmt.Sprint(v))
						}
					}
					return nil
				})
			})
		}
		return nil
	})
}

var rewardAmount = regexp.MustCompile(`^[0-9]{1,7}(\.[0-9]{1,2})?$`)

func (m *model) rewardComposer() tea.Cmd {
	p := m.show("站内红包 · 选择发放渠道")
	for _, channel := range [][3]string{{"coin52", "站内 D币", "D币"}, {"fish", "Fish", "LDC"}, {"credit", "Credit", "LDC"}} {
		p.add(channel[1], func() tea.Cmd {
			q := m.show("发放渠道 · " + channel[1])
			for _, mode := range [][3]string{{"fixed", "等额", ""}, {"random", "拼手气", ""}, {"random", "限时抽奖", "draw"}} {
				q.add(mode[1], func() tea.Cmd {
					hint := "有效分钟"
					if mode[2] == "draw" {
						hint = "开奖倒计时（2–1440 分钟）"
					}
					return m.ask("总额（"+channel[2]+"）|份数|"+hint+"|祝福", "", func(raw string) tea.Cmd {
						fields := strings.SplitN(raw, "|", 4)
						if len(fields) < 3 {
							return m.report(fmt.Errorf("请用 | 分隔金额、份数和分钟"))
						}
						amount := strings.TrimSpace(fields[0])
						count, _ := strconv.Atoi(strings.TrimSpace(fields[1]))
						minutes, _ := strconv.Atoi(strings.TrimSpace(fields[2]))
						if !rewardAmount.MatchString(amount) || count < 1 || count > 100 || minutes < 1 || minutes > 1440 || mode[2] == "draw" && minutes < 2 || channel[0] == "coin52" && strings.Contains(amount, ".") {
							return m.report(fmt.Errorf("请检查金额、份数和分钟，D币需为整数"))
						}
						body := dict{"provider": "ldc", "payment_provider": channel[0], "mode": mode[0], "amount": amount, "count": count, "minutes": minutes}
						if len(fields) == 4 {
							body["prompt"] = fields[3]
						}
						when := fmt.Sprintf("有效 %d 分钟", minutes)
						if mode[2] == "draw" {
							at := time.Now().Add(time.Duration(minutes) * time.Minute)
							body["draw_at"] = at.Unix()
							when = at.Format("01-02 15:04 开奖")
						}
						return m.confirmPacket(fmt.Sprintf("%s · %s · 共 %s %s · %d 份 · %s", channel[1], mode[1], amount, channel[2], count, when), body)
					})
				})
			}
			return nil
		})
	}
	return nil
}

func (m *model) guessParticipants(id, offset int) tea.Cmd {
	var d struct {
		Items       []user
		Total, Next int
	}
	return m.request("GET", m.groupPath(fmt.Sprintf("guess-room?view=participants&message_id=%d&offset=%d", id, offset)), nil, &d, func() tea.Cmd {
		p := m.show(fmt.Sprintf("参与名单 · %d 人", d.Total))
		for _, u := range d.Items {
			p.add(u.label(), nil)
		}
		if d.Next > 0 {
			p.add("下一页", func() tea.Cmd { return m.guessParticipants(id, d.Next) })
		}
		return nil
	})
}
func (m *model) guessSummary(id int, view, label, cursor string) tea.Cmd {
	var d struct {
		Items []struct {
			Question string
			Score    *int
			Users    []user
		}
		Next string
	}
	return m.request("GET", m.groupPath(fmt.Sprintf("guess-room?view=%s&message_id=%d&cursor=%s", view, id, url.QueryEscape(cursor))), nil, &d, func() tea.Cmd {
		p := m.show(label)
		for _, x := range d.Items {
			names := []string{}
			for _, u := range x.Users {
				names = append(names, u.label())
			}
			title := x.Question
			if x.Score != nil {
				title = fmt.Sprintf("%d · %s", *x.Score, title)
			}
			m.detailRows(p, title+"  "+strings.Join(names, "、"))
		}
		if d.Next != "" {
			p.add("下一页", func() tea.Cmd { return m.guessSummary(id, view, label, d.Next) })
		}
		return nil
	})
}

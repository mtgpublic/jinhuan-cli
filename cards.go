package main

import (
	"fmt"
	"net/url"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const cardBase = "/api/instant-cards"

type cardPool struct {
	Title              string
	Active, Revision   int
	Owned              int `json:"owned_level"`
	Enabled, Available bool
}
type cardTitle struct {
	ID, Name, Rarity, Mood string
	Limited                bool
}
type cardState struct {
	Pools                       []cardPool
	Titles                      []cardTitle
	Balance, Price, Level, Pity int
	Chance                      float64
	NextPrice                   *int `json:"next_price"`
	LimitedPity                 int  `json:"limited_pity"`
	PityLimit                   int  `json:"pity_limit"`
	Newcomer                    struct{ Eligible, Claimed int }
	Exhibit                     struct {
		Ends int64 `json:"ends_at"`
	}
}
type cardReceipt struct {
	Title, Kind, Name, Username string
	Price, Won, Guaranteed      int
	Level                       int    `json:"finger_level"`
	Reward                      string `json:"reward_kind"`
	Item                        string `json:"reward_id"`
	Amount                      int    `json:"reward_amount"`
	At                          int64  `json:"created_at"`
}

func (s *cardState) title(id string) cardTitle {
	for _, t := range s.Titles {
		if t.ID == id {
			return t
		}
	}
	return cardTitle{ID: id, Name: id}
}
func (s *cardState) result(r cardReceipt) string {
	if r.Kind == "finger" {
		return fmt.Sprintf("金手指 Lv%d", r.Level)
	}
	name := s.title(r.Item).Name
	if r.Item == "" {
		name = s.title(r.Title).Name
	}
	switch r.Reward {
	case "coin":
		return fmt.Sprintf("%d D币", r.Amount)
	case "trial":
		return fmt.Sprintf("%s · 等级 %d 体验卡 · 1 天", name, r.Amount)
	case "seed":
		return fmt.Sprintf("%s 种子 × %d", r.Item, r.Amount)
	}
	if r.Reward == "title" || r.Won != 0 {
		return fmt.Sprintf("%s +%d 级", name, max(1, r.Amount))
	}
	return "未中奖"
}
func (m *model) cards() tea.Cmd {
	var s cardState
	return m.request("GET", cardBase, nil, &s, func() tea.Cmd {
		p := m.show(fmt.Sprintf("抽卡 · 余额 %d D币", s.Balance))
		p.add(fmt.Sprintf("金手指 Lv%d · 称号率 %g%%", s.Level, s.Chance), nil)
		for _, limited := range []bool{false, true} {
			label, pity := "常驻星匣", s.Pity
			if limited {
				label, pity = "限定巡展", s.LimitedPity
			}
			p.add(fmt.Sprintf("%s · 保底进度 %d/%d", label, pity, s.PityLimit), func() tea.Cmd {
				poolList := m.show(label)
				if limited && s.Exhibit.Ends > 0 {
					poolList.add(activityTime(s.Exhibit.Ends), nil)
				}
				n := 0
				for _, pool := range s.Pools {
					t := s.title(pool.Title)
					if t.Limited != limited || limited && !pool.Available {
						continue
					}
					n++
					label := fmt.Sprintf("%s · %s · Lv%d", t.Name, t.Rarity, pool.Owned)
					if pool.Active != 1 || !pool.Enabled || !pool.Available {
						poolList.add(label+" · 暂停", nil)
						continue
					}
					poolList.add(label, func() tea.Cmd { return m.cardOptions(&s, pool) })
				}
				if n == 0 {
					poolList.add("暂无开放奖池", nil)
				}
				return nil
			})
		}
		if s.Newcomer.Eligible != 0 && s.Newcomer.Claimed == 0 {
			p.add("领取新人称号", func() tea.Cmd {
				return m.confirm("领取新人称号？", func() tea.Cmd { return m.action("POST", cardBase+"/newcomer", dict{}, "已领取新人称号") })
			})
		}
		p.add("限定气泡", m.bubbles)
		p.add("我的体验卡", m.trials)
		p.add("角色卡收藏", m.collectibles)
		p.add("我的记录", func() tea.Cmd { return m.cardRecords(&s, true, "", 0) })
		p.add("全部记录", func() tea.Cmd { return m.cardRecords(&s, false, "", 0) })
		p.add("源站抽卡与装扮", m.enterSite)
		return nil
	})
}
func (m *model) cardOptions(s *cardState, pool cardPool) tea.Cmd {
	title := s.title(pool.Title)
	p := m.show(title.Name)
	p.add(title.Mood, nil)
	p.add(fmt.Sprintf("余额 %d D币 · 称号率 %g%%", s.Balance, s.Chance), nil)
	offer := func(label, kind string, count, cost int) {
		if cost <= 0 {
			return
		}
		label += fmt.Sprintf(" · %d D币", cost)
		if s.Balance < cost {
			p.add(label+" · 余额不足", nil)
			return
		}
		p.add(label, func() tea.Cmd {
			// Bind retries to this confirmation, including its original pool revision.
			payload := dict{"id": requestID(), "title": pool.Title, "kind": kind, "count": count, "level": s.Level, "revision": pool.Revision}
			return m.confirm(title.Name+" · "+label+"？", func() tea.Cmd {
				var out struct {
					Receipts []cardReceipt
					Receipt  cardReceipt
					Unspent  int
				}
				return m.request("POST", cardBase+"/settle", payload, &out, func() tea.Cmd {
					if len(out.Receipts) == 0 && out.Receipt.Kind != "" {
						out.Receipts = []cardReceipt{out.Receipt}
					}
					if len(out.Receipts) == 0 {
						return m.report(fmt.Errorf("未收到结算结果，请核对我的记录"))
					}
					m.page = nil
					result := m.show("结算完成 · " + title.Name)
					total := 0
					for _, r := range out.Receipts {
						total += r.Price
					}
					result.add(fmt.Sprintf("已支付 %d D币 · 未花费 %d D币", total, out.Unspent), nil)
					result.add("返回抽卡并更新余额", func() tea.Cmd { m.page = nil; return m.cards() })
					result.add("我的记录", func() tea.Cmd { return m.cardRecords(s, true, "", 0) })
					for i, r := range out.Receipts {
						label := s.result(r)
						if r.Guaranteed == 1 {
							label += " · 保底"
						}
						result.add(fmt.Sprintf("%d. %s", i+1, label), nil)
					}
					return nil
				})
			})
		})
	}
	for _, count := range []int{1, 10, 60, 100, 200} {
		offer(fmt.Sprintf("抽 %d 张", count), "draw", count, count*s.Price)
	}
	if s.NextPrice != nil {
		offer(fmt.Sprintf("升级金手指至 Lv%d", s.Level+1), "finger", 1, *s.NextPrice)
	}
	p.add("本池记录", func() tea.Cmd { return m.cardRecords(s, false, pool.Title, 0) })
	return nil
}
func (m *model) cardRecords(s *cardState, mine bool, title string, before int) tea.Cmd {
	values := url.Values{}
	if mine {
		values.Set("mine", "1")
	}
	if title != "" {
		values.Set("title", title)
	}
	if before > 0 {
		values.Set("before", fmt.Sprint(before))
	}
	var out struct {
		Records []cardReceipt
		Next    int
	}
	return m.request("GET", cardBase+"/records?"+values.Encode(), nil, &out, func() tea.Cmd {
		p := m.show("抽卡记录")
		for _, r := range out.Records {
			who := r.Name
			if who == "" {
				who = r.Username
			}
			label := fmt.Sprintf("%s  %s · %s · %d D币 · %s", time.Unix(r.At, 0).Local().Format("01-02 15:04"), who, s.title(r.Title).Name, r.Price, s.result(r))
			p.add(label, func() tea.Cmd { m.showText("抽卡详情", label); return nil })
		}
		if out.Next > 0 {
			p.add("下一页", func() tea.Cmd { return m.cardRecords(s, mine, title, out.Next) })
		}
		return nil
	})
}

func (m *model) trials() tea.Cmd {
	var data struct {
		Titles []struct {
			Name    string
			Enabled bool
			Level   int   `json:"trial_level"`
			Expires int64 `json:"expires_at"`
		}
	}
	return m.request("GET", "/api/me/raffle-titles", nil, &data, func() tea.Cmd {
		p := m.show("我的体验卡")
		sort.SliceStable(data.Titles, func(i, j int) bool { return data.Titles[i].Expires < data.Titles[j].Expires })
		for _, t := range data.Titles {
			if t.Enabled && t.Level > 0 && t.Expires > time.Now().Unix() {
				p.add(fmt.Sprintf("%s · Lv%d · %s", t.Name, t.Level, activityTime(t.Expires)), nil)
			}
		}
		return nil
	})
}

type collectible struct {
	ID, Name, Rarity, Description string
	Count                         int
}

func (m *model) collectibles() tea.Cmd {
	var data struct {
		Packs []struct {
			Name         string
			Owned, Total int
			Cards        []collectible
		}
	}
	return m.request("GET", "/api/me/owner52b-cards", nil, &data, func() tea.Cmd {
		p := m.show("角色卡收藏")
		for _, pack := range data.Packs {
			p.add(fmt.Sprintf("%s  %d / %d", pack.Name, pack.Owned, pack.Total), nil)
			for _, c := range pack.Cards {
				label := fmt.Sprintf("%s  %s  × %d", c.Rarity, c.Name, c.Count)
				p.add(label, func() tea.Cmd { m.showText(label, c.Description); return nil })
			}
		}
		return nil
	})
}

type bubbleReceipt struct {
	Item                       string `json:"item_id"`
	Card                       string `json:"card_id"`
	Duplicate, Won, Guaranteed bool
	CardDuplicate              bool `json:"card_duplicate"`
	Refund, Reward             int
}

func (m *model) bubbles() tea.Cmd {
	var pool struct {
		Items []struct {
			ID, Name, Author string
			Owned            bool
		}
		Cards                []collectible
		Chance               float64
		Price, Balance, Pity int
		Limit                int `json:"pity_limit"`
	}
	return m.request("GET", "/api/community-bubbles/pool", nil, &pool, func() tea.Cmd {
		p := m.show(fmt.Sprintf("限定气泡 · 余额 %d D币", pool.Balance))
		p.add(fmt.Sprintf("命中率 %g%% · 保底进度 %d/%d", pool.Chance, pool.Pity, pool.Limit), nil)
		names := map[string]string{}
		for _, item := range pool.Items {
			names[item.ID] = item.Name
			label := item.Name + " · " + item.Author
			if item.Owned {
				label += " · 已拥有"
			}
			p.add(label, nil)
		}
		if len(pool.Items) == 0 || pool.Price <= 0 {
			p.add("暂无开放奖池", nil)
			return nil
		}
		for _, n := range []int{1, 60} {
			price := n * pool.Price
			label := fmt.Sprintf("抽 %d 次 · %d D币", n, price)
			if pool.Balance < price {
				p.add(label+" · 余额不足", nil)
				continue
			}
			p.add(label, func() tea.Cmd {
				var result struct {
					Receipts              []bubbleReceipt
					Refund, Reward, Price int
				}
				req := dict{"id": requestID(), "count": n}
				return m.confirm("确认抽取限定气泡 · "+label+"？", func() tea.Cmd {
					return m.request("POST", "/api/community-bubbles/draw", req, &result, func() tea.Cmd {
						if len(result.Receipts) != n {
							return m.report(fmt.Errorf("回执不完整，请核对余额"))
						}
						m.page = nil
						r := m.show(fmt.Sprintf("限定气泡 · 已支付 %d D币", result.Price))
						r.add(fmt.Sprintf("返还 %d D币 · 补偿 %d D币", result.Refund, result.Reward), nil)
						r.add("角色卡收藏", m.collectibles)
						r.add("返回气泡池并更新余额", func() tea.Cmd { m.page = nil; return m.bubbles() })
						for i, x := range result.Receipts {
							label := "未命中"
							if x.Won {
								label = names[x.Item]
							}
							if x.Guaranteed {
								label += " · 保底"
							}
							if x.Duplicate {
								label += " · 重复"
							}
							for _, card := range pool.Cards {
								if card.ID == x.Card {
									label += " · " + card.Rarity + " " + card.Name
									if !x.CardDuplicate {
										label += "（新卡）"
									}
								}
							}
							label = fmt.Sprintf("%d. %s", i+1, label)
							r.add(label, func() tea.Cmd {
								m.showText("本次结果", fmt.Sprintf("%s\n返还 %d D币 · 补偿 %d D币", label, x.Refund, x.Reward))
								return nil
							})
						}
						return nil
					})
				})
			})
		}
		return nil
	})
}

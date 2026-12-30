package main

import (
	"strings"
	"testing"
	"time"
)

func checkGuess(t *testing.T, a, b *model) {
	for _, m := range []*model{a, b} {
		m.rooms = map[int]*room{}
		m.bot = false
		m.input.Reset()
		m.page = nil
		m.w, m.h = 90, 28
		clickControl(t, m, "more", 0)
		choose(t, m, "猜词专区")
	}
	choose(t, a, "出题 · 无奖励")
	choose(t, a, "相关度")
	fieldClick(t, a, "苹果")
	fieldClick(t, a, "水果")
	choose(t, a, "存为草稿")
	choose(t, a, "确认")
	choose(t, a, "我的草稿")
	panelContains(t, a, "苹果", "水果")
	choose(t, a, "使用草稿发起")
	choose(t, a, "确认发送")
	panelContains(t, a, "追加线索")
	choose(t, a, "追加线索")
	fieldClick(t, a, "可以榨汁")
	choose(t, a, "确认")
	panelContains(t, a, "可以榨汁")
	choose(t, b, "进入当前轮次")
	panelContains(t, b, "可以榨汁", "猜答案")
	if strings.Contains(b.View(), "苹果") {
		t.Fatal("secret leaked")
	}
	choose(t, b, "猜答案")
	fieldClick(t, b, "苹果")
	choose(t, b, "确认")
	panelContains(t, b, "苹果")
	choose(t, b, "查看轮次")
	for i := 0; i < 15 && !strings.Contains(b.View(), "本轮已结束"); i++ {
		time.Sleep(150 * time.Millisecond)
		choose(t, b, "刷新状态")
	}
	panelContains(t, b, "本轮已结束", "答案 · 苹果")
	choose(t, b, "参与名单")
	panelContains(t, b, "fixture-702")
	b.page = b.page.back
	choose(t, b, "猜测与问答汇总")
	choose(t, b, "猜测记录")
	panelContains(t, b, "苹果")
	choose(t, a, "刷新状态")
	panelContains(t, a, "本轮已结束")
	a.page = nil
	a.guessMenu()
	choose(t, a, "历史轮次")
	choose(t, a, "#")
	panelContains(t, a, "答案 · 苹果")
	a.page = nil
	a.guessMenu()
	choose(t, a, "出题队列与草稿")
	choose(t, a, "我的草稿")
	choose(t, a, "取消这条配置")
	choose(t, a, "确认")
	if strings.Contains(a.View(), "我的草稿") {
		t.Fatal("draft not removed")
	}
	b.page = nil
	b.guessMenu()
	choose(t, b, "今日榜")
	panelContains(t, b, "我猜中 1 次")
	a.page = nil
	a.guessMenu()
	choose(t, a, "出题 · 无奖励")
	choose(t, a, "是非")
	fieldClick(t, a, "苹果")
	fieldClick(t, a, "")
	choose(t, a, "立即发起")
	choose(t, a, "确认发送")
	choose(t, a, "申请流局")
	choose(t, a, "确认")
	panelContains(t, a, "本轮已结束")
	b.page = nil
	b.guessMenu()
	choose(t, b, "出题 · 无奖励")
	choose(t, b, "相关度")
	fieldClick(t, b, "苹果")
	fieldClick(t, b, "水果")
	choose(t, b, "加入排队")
	choose(t, b, "确认")
	choose(t, b, "排队 1")
	choose(t, b, "取消这条配置")
	choose(t, b, "确认")
	if strings.Contains(b.View(), "排队 1") {
		t.Fatal("queued configuration remained")
	}
	a.page = nil
	b.page = nil
}

func checkReward(t *testing.T, a, b *model) {
	for _, mode := range []string{"等额", "限时抽奖"} {
		a.createPacket()
		choose(t, a, "站内红包与限时抽奖")
		choose(t, a, "站内 D币")
		choose(t, a, mode)
		fieldClick(t, a, "12|1|10|测试奖励")
		choose(t, a, "确认发送")
		msgs := a.room().messages
		id := msgs[len(msgs)-1].ID
		clickMessage(t, b, "packet", id)
		if mode == "等额" {
			choose(t, b, "领取 D币")
			choose(t, b, "确认")
			panelContains(t, b, "我的奖励")
			choose(t, b, "刷新状态")
			panelContains(t, b, "我的奖励")
			if strings.Contains(b.View(), "领取 D币") {
				t.Fatal("second claim")
			}
		} else {
			choose(t, b, "参与抽奖")
			choose(t, b, "确认")
			panelContains(t, b, "已参与")
			choose(t, a, "刷新状态")
			choose(t, a, "查看参与者")
			panelContains(t, a, "fixture-703")
		}
	}
}

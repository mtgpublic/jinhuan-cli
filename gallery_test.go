package main

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"image"
	"strings"
	"testing"
)

func clickAt(m *model, p image.Point) tea.Cmd {
	cmd := m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, X: p.X, Y: p.Y})
	release := m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, X: p.X, Y: p.Y})
	if cmd != nil {
		return cmd
	}
	return release
}
func findButton(t *testing.T, m *model, key string, id, index int) image.Point {
	t.Helper()
	for _, r := range m.targets {
		if r.action == key && r.id == id && r.index == index {
			return r.Min
		}
	}
	t.Fatalf("missing %s #%d/%d", key, id, index)
	return image.Point{}
}
func TestClickGallery(t *testing.T) {
	for _, cell := range []cellSize{{}, {8, 16}} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.cell = cell
		m.h = 44
		r := m.room()
		r.messages[1].Media = []media{{U: "/img/earlier"}}
		r.messages[2].Media = append(r.messages[2].Media[:1], media{U: "/img/second"}, media{U: "/img/blur", B: 1})
		m.cache["/img/second"] = &picture{img: m.cache["/img/demo"].img}
		m.cache["/img/earlier"] = &picture{img: m.cache["/img/demo"].img}
		r.selected = 119449
		m.scroll = 1
		m.input.SetValue("草稿")
		m.typing = true
		m.View()
		p := findButton(t, m, "photo", 119448, 0)
		clickAt(m, image.Pt(4, p.Y))
		if m.zoom {
			t.Fatal("outside thumbnail")
		}
		clickAt(m, p)
		if !m.zoom || !strings.Contains(m.View(), "[2/3]") {
			t.Fatal("open from clicked message")
		}
		center := m.bounds.Min.Add(m.bounds.Max).Div(2)
		clickAt(m, center)
		if m.scale != 1 || !m.zoom {
			t.Fatal("single click")
		}
		clickAt(m, center)
		if m.scale != 2 {
			t.Fatal("double click")
		}
		m.View()
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, X: center.X, Y: center.Y})
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, X: center.X + 3, Y: center.Y, Action: tea.MouseActionMotion})
		m.View()
		if m.pan.X == 0 {
			t.Fatal("pan")
		}
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, X: center.X, Y: center.Y})
		if m.scale >= 2 {
			t.Fatal("wheel")
		}
		for _, want := range []string{"[3/3]", "[1/3]"} {
			clickAt(m, findButton(t, m, "j", 0, 0))
			if !strings.Contains(m.View(), want) || m.scale != 1 {
				t.Fatal(want)
			}
		}
		clickAt(m, image.Pt(1, 2))
		if m.zoom || r.selected != 119449 || m.scroll != 1 || m.input.Value() != "草稿" || !m.typing {
			t.Fatal("lost reading position or draft")
		}
		m.View()
		clickAt(m, findButton(t, m, "photo", 119448, 1))
		if !m.zoom || m.index != 1 {
			t.Fatal("second photo")
		}
		m.View()
		clickAt(m, findButton(t, m, "v", 0, 0))
		if m.zoom {
			t.Fatal("close")
		}
		m.View()
		p = findButton(t, m, "photo", 119448, 0)
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, X: p.X, Y: p.Y})
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion, X: p.X + 1, Y: p.Y})
		m.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, X: p.X, Y: p.Y})
		if m.zoom {
			t.Fatal("drag opened photo")
		}
		clickAt(m, findButton(t, m, "mention", 119448, 0))
		if !strings.Contains(m.input.Value(), "@island") {
			t.Fatal("name click")
		}
		clickAt(m, findButton(t, m, "focus", 119448, 0))
		m.View()
		rightMessage(t, m, 119448)
		choose(t, m, "回复")
		if r.reply != 119448 {
			t.Fatal("reply click")
		}
	}
}
func TestPreviewArrivalAndSend(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.View()
	clickAt(m, findButton(t, m, "photo", 119448, 0))
	m.room().merge([]message{{ID: 119450, Body: "new"}})
	m.View()
	clickAt(m, findButton(t, m, "v", 0, 0))
	if m.room().selected != 119449 {
		t.Fatal("position changed")
	}
	m.input.SetValue("draft")
	m.View()
	cmd := clickAt(m, findButton(t, m, "send", 0, 0))
	if cmd == nil {
		t.Fatal("send")
	}
	m.Update(cmd())
	if m.room().messages[5].Body != "draft" {
		t.Fatal("missing draft")
	}
}
func TestDemoPhotoNavigation(t *testing.T) {
	for _, w := range []int{38, 118} {
		m := newModel(context.Background(), defaultSite, "demo")
		m.w = w
		m.key(letter("v"))
		view := m.View()
		if !strings.Contains(view, "[A 上一张]") || !strings.Contains(view, "[D 下一张]") {
			t.Fatal(w, view)
		}
		for _, s := range []struct {
			key  string
			want int
		}{{"a", 2}, {"D", 0}, {"d", 1}, {"A", 0}, {"j", 1}, {"k", 0}} {
			m.key(letter(s.key))
			if m.index != s.want {
				t.Fatal(s)
			}
		}
		clickAt(m, image.Pt(17, m.h-1))
		if m.index != 1 || !strings.Contains(m.View(), "[2/3]") {
			t.Fatal("mouse next")
		}
		clickAt(m, image.Pt(6, m.h-1))
		if m.index != 0 {
			t.Fatal("mouse previous")
		}
		m.room().messages[2].Media = m.room().messages[2].Media[:1]
		if strings.Contains(m.View(), "上一张") || strings.Contains(m.View(), "下一张") {
			t.Fatal("single image controls")
		}
		m.key(letter("d"))
		if !strings.Contains(m.View(), "仅有一张") {
			t.Fatal("missing feedback")
		}
	}
}

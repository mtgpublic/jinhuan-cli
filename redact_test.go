package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func gifFixture(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	g := gif.GIF{}
	for _, c := range []color.Color{color.White, color.Black, color.White} {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 48, 36), color.Palette{c, color.Transparent}))
		g.Delay = append(g.Delay, 8)
		g.Disposal = append(g.Disposal, gif.DisposalPrevious)
	}
	if e := gif.EncodeAll(&data, &g); e != nil {
		t.Fatal(e)
	}
	return data.Bytes()
}
func TestGIFBudget(t *testing.T) {
	b := gifFixture(t)
	if !gifWithinBudget(b) {
		t.Fatal("rejected valid GIF")
	}
	for i := range b {
		if gifWithinBudget(b[:i]) {
			t.Fatal("accepted truncated GIF")
		}
	}
	b[6], b[7], b[8], b[9] = 255, 255, 255, 255
	if gifWithinBudget(b) {
		t.Fatal("accepted oversized GIF")
	}
}
func markCenter(t *testing.T, m *model, keep bool) {
	t.Helper()
	choose(t, m, "局部打码")
	m.View()
	rect := m.page.editor.bounds
	if rect.Empty() {
		t.Fatal(m.View())
	}
	center := rect.Min.Add(rect.Max).Div(2)
	for _, action := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionMotion, tea.MouseActionRelease} {
		pos := center
		if action == tea.MouseActionPress {
			pos = rect.Min
		}
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: action, X: pos.X, Y: pos.Y})
	}
	if len(m.page.editor.marks) != 1 {
		t.Fatal("no drag selection")
	}
	if keep {
		choose(t, m, "保留原图")
		choose(t, m, "确认")
	}
	choose(t, m, "应用打码")
}
func checkRedaction(t *testing.T, a, b *model) {
	dir := t.TempDir()
	path := filepath.Join(dir, "静态.png")
	anim := filepath.Join(dir, "动态.gif")
	if os.WriteFile(path, moon, 0600) != nil || os.WriteFile(anim, gifFixture(t), 0600) != nil {
		t.Fatal("fixtures")
	}
	for _, m := range []*model{a, b} {
		m.w, m.h = 116, 35
		m.page = nil
		m.input.Reset()
		m.rooms = map[int]*room{}
		m.bot = false
		m.cell = cellSize{10, 20}
	}
	pasteFiles(t, a, path, path, anim)
	clickControl(t, a, "draftMenu", 0)
	choose(t, a, "1 ·")
	markCenter(t, a, false)
	choose(t, a, "2 ·")
	markCenter(t, a, true)
	choose(t, a, "1 ·")
	choose(t, a, "发出去先模糊")
	choose(t, a, "合成轮播")
	choose(t, a, "继续输入")
	clickControl(t, a, "send", 0)
	if len(a.room().messages) == 0 {
		t.Fatal(a.status)
	}
	sent := a.room().messages[a.room().current()]
	runCmd(t, b, b.refresh(0))
	if len(b.room().messages) == 0 {
		t.Fatal("receiver did not load history", b.status)
	}
	b.room().selected = sent.ID
	pics := b.room().messages[b.room().current()].pics()
	if len(pics) != 3 || pics[0].O != "" || pics[0].B != 1 || pics[0].C != 1 || !safeImage(pics[1].O) || !pics[2].animated() {
		t.Fatal(pics)
	}
	if b.cache[pics[0].U] != nil || b.cache[pics[1].O] != nil {
		t.Fatal("masked payload fetched")
	}
	clickControl(t, b, "photo", sent.ID)
	if b.cache[pics[0].U].img.At(2, 2) != (color.RGBA{0, 0, 0, 255}) {
		r, g, bl, _ := b.cache[pics[0].U].img.At(2, 2).RGBA()
		if r+g+bl != 0 {
			t.Fatal("redaction absent")
		}
	}
	b.View()
	runCmd(t, b, clickAt(b, findButton(t, b, "photo", sent.ID, 1)))
	panelContains(t, b, "已打码")
	clickControl(t, b, "o", 0)
	if !b.rawPhoto || b.cache[pics[1].O] == nil || b.cache[pics[1].O].img == nil {
		t.Fatal("original missing")
	}
	clickControl(t, b, "o", 0)
	if b.rawPhoto {
		t.Fatal("did not restore mask")
	}
	clickControl(t, b, "j", 0)
	panelContains(t, b, "动图预览")
	b.View()
	cmd := clickAt(b, findButton(t, b, "t", 0, 0))
	if cmd == nil {
		t.Fatal("no playback command")
	}
	_, tick := b.Update(cmd())
	if b.player == nil || tick == nil {
		t.Fatal("animation missing", b.status)
	}
	panelContains(t, b, "GIF 1/3")
	b.Update(tick())
	panelContains(t, b, "GIF 2/3")
	clickControl(t, b, "t", 0)
	if !b.player.paused {
		t.Fatal("pause")
	}
	clickControl(t, b, "v", 0)
	if b.player != nil {
		t.Fatal("still playing")
	}
	a.cell, b.cell = cellSize{}, cellSize{}
}

func TestRedactionTools(t *testing.T) {
	for _, size := range []cellSize{{}, {9, 18}} {
		m := newModel(t.Context(), defaultSite, "demo")
		m.cell = size
		a, e := preparePaste(dusk)
		if e != nil {
			t.Fatal(e)
		}
		m.room().file = a
		m.draftMenu()
		choose(t, m, "1 ·")
		choose(t, m, "局部打码")
		for i := 0; i < 3; i++ {
			m.View()
			editor := m.page.editor
			if editor.mode != i {
				t.Fatal("wrong tool")
			}
			box := editor.bounds
			if box.Empty() {
				t.Fatal("no preview")
			}
			start := box.Min.Add(image.Pt(1, 1))
			end := box.Max.Sub(image.Pt(2, 2))
			mouse := func(pt image.Point, action tea.MouseAction) {
				m.Update(tea.MouseMsg{X: pt.X, Y: pt.Y, Button: tea.MouseButtonLeft, Action: action})
			}
			mouse(start, tea.MouseActionPress)
			m.Update(tea.WindowSizeMsg{Width: m.w, Height: m.h})
			mouse(end, tea.MouseActionRelease)
			if len(editor.marks) != 0 {
				t.Fatal("drag survived resize")
			}
			mouse(end, tea.MouseActionPress)
			mouse(start, tea.MouseActionRelease)
			if len(editor.marks) != 1 {
				t.Fatal("reverse selection failed")
			}
			base := editor.base
			changed := m.page.image.img
			pixels := 0
			for y := 0; y < base.Bounds().Dy(); y += 4 {
				for x := 0; x < base.Bounds().Dx(); x += 4 {
					p := image.Pt(x, y)
					if color.NRGBAModel.Convert(base.At(x, y)) != color.NRGBAModel.Convert(changed.At(x, y)) {
						if !p.In(editor.marks[0].area) {
							t.Fatal("modified outside selection")
						}
						pixels++
					}
				}
			}
			if pixels < 10 {
				t.Fatal("empty edit", i)
			}
			choose(t, m, "撤销上一步")
			if len(editor.marks) != 0 {
				t.Fatal("undo")
			}
			choose(t, m, "切换方式")
		}
		choose(t, m, "保留原图")
		choose(t, m, "取消")
		panelContains(t, m, "保留原图 · 关")
		m.key(letter("q"))
		if !bytes.Equal(a.data, dusk) || a.original != nil {
			t.Fatal("cancelled edit touched draft")
		}
	}
}

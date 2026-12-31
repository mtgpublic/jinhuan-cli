package main

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestMultilinePaste(t *testing.T) {
	for _, sep := range []string{"\n", "\r\n", "\r"} {
		m := newModel(context.Background(), defaultSite, "demo")
		body := "第一行\n\n  第三行🙂\n最后一行"
		raw := strings.ReplaceAll(body, "\n", sep)
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(raw), Paste: true})
		if m.input.Value() != body || m.sending {
			t.Errorf("separator %q draft %q", sep, m.input.Value())
			continue
		}
		for _, size := range [][2]int{{38, 10}, {38, 16}, {98, 32}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			rows := strings.Split(ansi.Strip(m.View()), "\n")
			if len(rows) != m.h || !strings.Contains(rows[m.inputRow()+m.draftHeight()-1], "最后一行") {
				t.Fatal(rows)
			}
		}
		m.Update(m.submit()())
		r := m.room()
		if got := r.messages[len(r.messages)-1].Body; got != body {
			t.Fatalf("sent %q", got)
		}
		rows := strings.Split(ansi.Strip(m.View()), "\n")
		for i, row := range rows {
			if strings.Contains(row, "第一行") && i+3 < len(rows) && strings.TrimSpace(rows[i+1]) == "" && strings.Contains(rows[i+2], "第三行🙂") && strings.Contains(rows[i+3], "最后一行") {
				goto ok
			}
		}
		t.Fatal(rows)
	ok:
	}
}

func TestLocalMultiline(t *testing.T) {
	a, b := localParticipant(t, "testuser"), localParticipant(t, "testpeer")
	const want = "第一行\n\n  第三行🙂\n末行"
	runCmd(t, a, a.finishPaste(pasteResult{text: true, raw: strings.ReplaceAll(want, "\n", "\r\n")}))
	runCmd(t, a, a.key(tea.KeyMsg{Type: tea.KeyEnter}))
	read := func(text string) {
		h, e := b.s.read(8, 0, 0, 0)
		if e != nil || len(h.Items) == 0 || h.Items[len(h.Items)-1].Body != text {
			t.Fatal(h.Items, e)
		}
	}
	read(want)
	rightMessage(t, a, a.room().messages[a.room().current()].ID)
	choose(t, a, "编辑消息")
	if a.page.field.Value() != want {
		t.Fatal(a.page.field.Value())
	}
	a.key(tea.KeyMsg{Type: tea.KeyCtrlJ})
	a.key(letter("补一行"))
	runCmd(t, a, a.key(tea.KeyMsg{Type: tea.KeyEnter}))
	read(want + "\n补一行")
}

func TestMultilineDraftMovement(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.input.SetValue("头尾")
	m.input.SetCursor(1)
	m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("部\r\n中\n末"), Paste: true})
	const want = "头部\n中\n末尾"
	if m.input.Value() != want || m.input.Position() != 6 {
		t.Fatal(m.input.Value(), m.input.Position())
	}
	m.key(tea.KeyMsg{Type: tea.KeyUp})
	if m.input.Position() != 4 {
		t.Fatal(m.input.Position())
	}
	m.key(tea.KeyMsg{Type: tea.KeyDown})
	if m.input.Position() != 6 {
		t.Fatal(m.input.Position())
	}
	m.change(1)
	m.change(0)
	if m.input.Value() != want {
		t.Fatal(m.input.Value())
	}
	m.input.CursorEnd()
	m.key(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	if m.sending || m.input.Value() != want+"\n" {
		t.Fatal(m.input.Value())
	}
	m.key(tea.KeyMsg{Type: tea.KeyBackspace})
	if m.input.Value() != want {
		t.Fatal(m.input.Value())
	}
}

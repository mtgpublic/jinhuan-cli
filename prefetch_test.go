package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestHistoryLookAhead(t *testing.T) {
	var loads, older, newer atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/img/") {
			loads.Add(1)
			w.Write(dusk)
			return
		}
		if r.URL.Query().Get("before") == "1" {
			older.Add(1)
			fmt.Fprint(w, `{"items":[]}`)
			return
		}
		if r.URL.Query().Get("after") == "60" {
			newer.Add(1)
			fmt.Fprint(w, `{"items":[{"id":61,"body":"more"}]}`)
			return
		}
		t.Error(r.URL.String())
	}))
	defer site.Close()
	m := newModel(context.Background(), site.URL, "chat")
	m.s = &session{ctx: m.ctx, origin: site.URL, native: &nativeClient{client: site.Client()}}
	m.g = 8
	r := m.room()
	for i := 1; i <= 60; i++ {
		r.messages = append(r.messages, message{ID: i, Image: fmt.Sprintf("/img/%d", i)})
	}
	r.after = 60
	r.selected = 30
	m.h = 20
	m.lastRead = time.Now()
	m.input.SetValue("keep")
	runCmd(t, m, m.browse(-1))
	if loads.Load() != 21 || m.cache["/img/10"] == nil || m.cache["/img/9"] != nil || m.cache["/img/31"] != nil {
		t.Fatal(loads.Load())
	}
	runCmd(t, m, m.key(tea.KeyMsg{Type: tea.KeyDown}))
	if m.cache["/img/47"] == nil || m.cache["/img/48"] != nil || r.selected != 31 || m.active != 0 {
		t.Fatal("down", r.selected, loads.Load())
	}
	m.masked = true
	r.selected = 12
	n := loads.Load()
	runCmd(t, m, m.browse(-1))
	runCmd(t, m, m.browse(-1))
	if loads.Load() != n || older.Load() != 1 || r.selected != 12 {
		t.Fatal("masked or repeated", loads.Load(), older.Load())
	}
	r.ahead = true
	r.selected = 44
	runCmd(t, m, m.browse(1))
	if newer.Load() != 1 || r.selected != 44 || r.ahead || m.input.Value() != "keep" || len(r.messages) != 61 {
		t.Fatal("ahead", newer.Load(), r.selected)
	}
	m.latest()
	if r.direction != 0 || m.prefetchHistory() != nil {
		t.Fatal("still preloading history")
	}
}

func TestPrefetchLeavesTransferSlot(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "chat")
	m.s = &session{}
	r := m.room()
	r.selected = 3
	r.direction = 1
	for i := 1; i <= 25; i++ {
		msg := message{ID: i, Body: "history"}
		if i > 3 {
			msg.Image = fmt.Sprintf("/img/%d", i)
		}
		r.messages = append(r.messages, msg)
	}
	m.images()
	if m.active != 2 || m.cache["/img/4"] == nil || m.cache["/img/5"] == nil {
		t.Fatal(m.active)
	}
	r.selected = 15
	m.images()
	if m.active != 3 || m.cache["/img/15"] == nil {
		t.Fatal("visible image delayed")
	}
}

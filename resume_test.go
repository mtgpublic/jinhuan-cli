package main

import (
	"net/http"
	"testing"
)

func TestResumeBoundary(t *testing.T) {
	attempts := 0
	m := newPreviewTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("around") {
		case "70":
			attempts++
			if attempts == 1 {
				w.WriteHeader(503)
				return
			}
			w.Write([]byte(`{"last_read":70,"items":[{"id":65},{"id":71},{"id":78}]}`))
		case "78":
			w.Write([]byte(`{"items":[{"id":71},{"id":78}]}`))
		default:
			t.Error(r.RequestURI)
		}
	})
	m.memoryOnly = true
	m.groups = []group{{ID: 8, LastRead: 70, Unread: 2}}
	m.openPositions()
	if m.room().selected != 70 {
		t.Fatal("no server bookmark")
	}
	m.book.Rooms = map[int]position{8: {ID: 12, Scroll: 2, Tail: 69}}
	m.restore()
	m.Update(m.refresh(0)())
	m.remember()
	if m.room().selected != 70 || m.book.Rooms[8].ID != 12 || m.scroll != 0 {
		t.Fatal("lost position during outage")
	}
	m.Update(m.refresh(0)())
	if m.room().selected != 71 {
		t.Fatal(m.room().selected, m.status)
	}
	m.scroll = 1
	m.remember()
	m.switchRoom(9, false)
	m.switchRoom(8, false)
	if m.room().selected != 71 || m.scroll != 1 || m.book.path != "" {
		t.Fatal("in-memory bookmark")
	}
	m.loading = false
	m.book.Rooms[8] = position{ID: 78, Tail: 78}
	m.restore()
	m.Update(m.refresh(0)())
	if m.room().selected != 0 || m.readingHistory() {
		t.Fatal("stuck at previous tail")
	}
}

func TestLocalResumeLogin(t *testing.T) {
	reader, peer := localParticipant(t, "testuser"), localParticipant(t, "testpeer")
	send := func(text string) int {
		msg, err := peer.s.post(8, text, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return msg.ID
	}
	id := send("读到这里")
	if err := reader.s.call("POST", "/api/chat/groups/8/read", dict{"id": id}, nil); err != nil {
		t.Fatal(err)
	}
	next := send("下一条未读")
	again := localParticipant(t, "testuser")
	again.memoryOnly = true
	again.openPositions()
	r := again.room()
	if r.selected != id {
		t.Fatalf("want %d, got %d, groups %+v", id, r.selected, again.groups)
	}
	again.Update(again.refresh(0)())
	if r.current() < 0 || r.messages[r.current()].ID != id || r.after != next {
		t.Fatal(r.selected, r.after, again.status)
	}
	again.View()
	for _, hit := range again.hits {
		if hit == next {
			t.Fatal("unread below bookmark marked visible")
		}
	}
	again.latest()
	if r.messages[r.current()].ID != next {
		t.Fatal("jump to latest")
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"testing"
)

func TestWorkspaceTransfer(t *testing.T) {
	m := newModel(context.Background(), defaultSite, "demo")
	m.input.SetValue("草稿\n下一行")
	m.input.SetCursor(2)
	m.typing = true
	m.room().selected = 119448
	m.room().reply = 119447
	m.scroll = 2
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	m.room().file = &attachment{data: img.Bytes(), blur: true}
	m.dmRooms = map[int]*room{3: {draft: "私信"}}
	m.savedLogin = loginPair{"person", "never-transfer-this"}
	b, e := json.Marshal(m.snapshot())
	if e != nil || bytes.Contains(b, []byte("never-transfer-this")) {
		t.Fatal("invalid snapshot")
	}
	var h handoff
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	n := newModel(context.Background(), defaultSite, "start")
	if err := n.restoreHandoff(&h); err != nil {
		t.Fatal(err)
	}
	r := n.room()
	if n.input.Value() != m.input.Value() || n.input.Position() != 2 || !n.typing || r.selected != 119448 || n.scroll != 2 || r.reply != 119447 || r.file == nil || !r.file.blur || !bytes.Equal(r.file.data, img.Bytes()) || n.dmRooms[3].draft != "私信" {
		t.Fatal("incomplete transfer")
	}
	n = newModel(context.Background(), defaultSite, "chat")
	n.s = &session{account: "another"}
	h.Account = "first"
	if n.restoreWorkspace(&h) == nil || n.input.Value() != "" {
		t.Fatal("cross-account restore")
	}
}
func TestLocalUpgradeSession(t *testing.T) {
	testLocalDir(t)
	m := localParticipant(t, "testuser")
	m.input.SetValue("未发送")
	h := m.snapshot()
	h.SID, _ = m.s.sessionID()
	n := newModel(m.ctx, m.site, "start")
	if e := n.restoreHandoff(&h); e != nil {
		t.Fatal(e)
	}
	defer n.s.close()
	if n.s.account != m.s.account || n.initialHistory == nil || n.g != 8 || n.input.Value() != "未发送" {
		t.Fatal("could not resume")
	}
	h.SID = ""
	if newModel(m.ctx, m.site, "start").restoreHandoff(&h) == nil {
		t.Fatal("accepted empty session")
	}
}

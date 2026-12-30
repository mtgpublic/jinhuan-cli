package main

import (
	"bytes"
	tea "github.com/charmbracelet/bubbletea"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestClipboardDIB(t *testing.T) {
	original, e := png.Decode(bytes.NewReader(dusk))
	if e != nil {
		t.Fatal(e)
	}
	// Odd width exercises the scanline padding required by CF_DIB.
	crop := original.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(image.Rect(1, 3, 158, 91))
	dib, e := clipboardDIB(crop)
	if e != nil {
		t.Fatal(e)
	}
	data, e := dibPNG(dib)
	if e != nil {
		t.Fatal(e)
	}
	got, e := png.Decode(bytes.NewReader(data))
	if e != nil || got.Bounds().Size() != crop.Bounds().Size() {
		t.Fatal(e)
	}
	for y := range got.Bounds().Dy() {
		for x := range got.Bounds().Dx() {
			a, b, c, _ := got.At(x, y).RGBA()
			r, g, h, _ := crop.At(x+1, y+3).RGBA()
			if a != r || b != g || c != h {
				t.Fatal("changed DIB pixel", x, y)
			}
		}
	}
}
func checkClipboard(t *testing.T, a, b *model) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux xclip pipe fixture")
	}
	dir := t.TempDir()
	// Never replace the developer's real clipboard during integration tests.
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("JH_CLIP", filepath.Join(dir, "selection"))
	if err := os.WriteFile(filepath.Join(dir, "xclip"), []byte(`#!/bin/sh
case "$*" in
 "-selection clipboard -t image/png -i") cat > "$JH_CLIP";;
 "-selection clipboard -t image/png -o") cat "$JH_CLIP";;
 *) exit 1;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	msg, e := a.s.post(8, "复制源", 0, dusk)
	if e != nil {
		t.Fatal(e)
	}
	b.w, b.h = 143, 38
	b.room().merge([]message{msg})
	b.input.SetValue("保留配文")
	b.masked = true
	if cmd := b.copyImage(msg, 0, false); cmd != nil || !strings.Contains(b.status, "揭开") {
		t.Fatal("copied masked image")
	}
	b.masked = false
	b.messageMenu(msg, 0)
	choose(t, b, "复制原图")
	if !strings.Contains(b.status, "已复制图片") {
		t.Fatal(b.status)
	}
	runCmd(t, b, b.openPhoto(msg.ID, 0))
	clickControl(t, b, "c", 0)
	if !strings.Contains(b.status, "已复制图片") {
		t.Fatal(b.status)
	}
	runCmd(t, b, b.closePhoto())
	runCmd(t, b, b.key(tea.KeyMsg{Type: tea.KeyCtrlV}))
	if b.room().file == nil || b.input.Value() != "保留配文" || len(b.room().messages) != 1 {
		t.Fatal("paste did not stage attachment", b.status)
	}
	b.room().file = nil
	b.typing = true
	_, cmd := b.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}, Alt: true})
	runCmd(t, b, cmd)
	if b.room().file == nil || b.input.Value() != "保留配文" || !b.typing {
		t.Fatal("Alt+V did not preserve caption")
	}
	clickControl(t, b, "send", 0)
	history, e := a.s.read(8, msg.ID, 0, 0)
	if e != nil || len(history.Items) != 1 {
		t.Fatal(e, len(history.Items), b.status)
	}
	got := history.Items[0]
	if got.Body != "保留配文" || len(got.pics()) != 1 {
		t.Fatal("expected attachment with caption")
	}
	var payload []byte
	if e := a.s.call("raw", got.pics()[0].U, nil, &payload); e != nil {
		t.Fatal(e)
	}
	im, _, err := image.Decode(bytes.NewReader(payload))
	if err != nil || im.Bounds().Size() != image.Pt(600, 320) {
		t.Fatal("invalid received image", err)
	}
	t.Log("received 600x320 image and exact caption via isolated xclip pipe")
}

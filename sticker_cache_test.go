package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/zalando/go-keyring"
)

func TestEncryptedMigration(t *testing.T) {
	root := testLocalDir(t)
	dir := filepath.Join(root, stickerFolder)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, strings.Repeat("a", 32)+".json")
	thumb := filepath.Join(dir, strings.Repeat("b", 64)+".png")
	raw := []byte(`{"Rooms":{"8":{"ID":456}}}`)
	for path, data := range map[string][]byte{old: raw, thumb: dusk} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	key, err := localCipher(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrateLocal(key, root); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{old, thumb} {
		if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(path, err)
		}
	}
	path := old + ".enc"
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("Rooms")) {
		t.Fatal("plaintext settings", err)
	}
	if plain, err := openFileData(key, path, data); err != nil || !bytes.Equal(raw, plain) {
		t.Fatal("migration", err)
	}
	data[0] ^= 1
	if _, err = openFileData(key, path, data); err == nil {
		t.Fatal("corrupt record accepted")
	}
	if err = keyring.Delete(keyService, keyAccount); err != nil {
		t.Fatal(err)
	}
	if _, err = localCipher(root); err == nil {
		t.Fatal("lost key silently replaced")
	}
	m := newModel(context.Background(), defaultSite, "chat")
	m.s = &session{account: "a"}
	m.openPositions()
	if !m.memoryOnly || m.s.disk != nil || m.book.path != "" {
		t.Fatal("did not fall back to memory")
	}
}

func TestWarmSavedStickers(t *testing.T) {
	root := testLocalDir(t)
	var images, lists, uploads atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/img/test":
			images.Add(1)
			w.Write(dusk)
		case "/api/chat/stickers":
			lists.Add(1)
			fmt.Fprint(w, `{"items":[{"message_id":5,"index":0,"url":"/img/test"}]}`)
		case "/api/chat/stickers/5/0":
			fmt.Fprint(w, `{"item":{"message_id":5,"index":0,"url":"/img/changed"}}`)
		default:
			uploads.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	open := func() *model {
		m := newModel(context.Background(), site.URL, "chat")
		m.s = &session{origin: site.URL, ctx: m.ctx, account: "a", native: &nativeClient{client: site.Client()}}
		m.openPositions()
		return m
	}
	a := open()
	runCmd(t, a, a.stickerList())
	if images.Load() != 1 || lists.Load() != 1 || a.page.grid.thumbs[0] == nil {
		t.Fatal("cold cache")
	}
	d := a.s.disk
	for k, ext := range map[string]string{"favorites": "json", "original:/img/test": "media", "saved:/img/test": "png"} {
		data, e := os.ReadFile(d.path(k, ext))
		if e != nil || bytes.Contains(data, []byte("/img/test")) || bytes.HasPrefix(data, dusk[:8]) {
			t.Fatal("missing or plaintext", k, e)
		}
	}
	b := open()
	batch := b.stickerList()().(tea.BatchMsg)
	runCmd(t, b, batch[0])
	if b.page.grid.thumbs[0] == nil {
		t.Fatal("cached page missing")
	}
	choose(t, b, "#5 ")
	choose(t, b, "放入输入框")
	if images.Load() != 1 || lists.Load() != 1 || b.room().file == nil {
		t.Fatal("warm preview made a request")
	}
	runCmd(t, b, batch[1])
	if lists.Load() != 2 {
		t.Fatal("missing background refresh")
	}
	if _, err := b.s.postAttachments(8, "", 0, b.room().file, false); err == nil || uploads.Load() != 0 {
		t.Fatal("stale sticker uploaded")
	}
	b.updateSticker(sticker{ID: 5, URL: "/img/test"}, false)
	if len(d.savedList()) != 0 || d.image("saved:/img/test") != nil || d.read("original:/img/test", "media", time.Hour) != nil {
		t.Fatal("removed sticker cached")
	}
	if err := clearLocal(root); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(keyService, keyAccount); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("secret left behind")
	}
}

func TestPublicStickerServer(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials forwarded")
		}
		calls.Add(1)
		switch r.URL.Path {
		case "/stickers/packs.json":
			fmt.Fprint(w, "[]")
		case "/stickers/bb/a.png":
			w.Write(dusk)
		default:
			http.NotFound(w, r)
		}
	}))
	defer origin.Close()
	server := newStickerServer(origin.URL)
	cache := httptest.NewServer(server)
	defer cache.Close()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			b, e := getPublicSticker(context.Background(), cache.URL, "/stickers/bb/a.png")
			if e != nil || !bytes.Equal(b, dusk) {
				t.Error("image", e)
			}
		})
	}
	wg.Wait()
	for _, path := range []string{"/api/me", "/api/chat/stickers", "/img/test", "/stickers/bb/a.png?query"} {
		res := httptest.NewRecorder()
		server.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != 404 {
			t.Fatal(path)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("origin calls", calls.Load())
	}
	s := &session{origin: origin.URL, cacheOrigin: cache.URL, ctx: context.Background(), native: &nativeClient{client: origin.Client()}}
	var packs []string
	for range 2 {
		if err := s.stickerResource("GET", "/stickers/packs.json", &packs); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("catalog not cached")
	}
	cache.Close()
	if err := s.stickerResource("GET", "/stickers/packs.json", &packs); err != nil || calls.Load() != 3 {
		t.Fatal("origin fallback", err)
	}
}

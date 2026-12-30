package main

import (
	"bytes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zalando/go-keyring"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/disintegration/imaging"
)

const cacheLimit = 128 << 20
const stickerFolder = "stickers-v1"

type stickerDisk struct {
	aead       cipher.AEAD
	mu         sync.Mutex
	dir, scope string
	stopped    bool
	written    int64
}

func (d *stickerDisk) path(key, ext string) string {
	return filepath.Join(d.dir, fmt.Sprintf("%x.%s.enc", sha256.Sum256([]byte(d.scope+"\x00"+key)), ext))
}
func (d *stickerDisk) read(key, ext string, age time.Duration) []byte {
	if d == nil || d.aead == nil {
		return nil
	}
	f, e := os.Open(d.path(key, ext))
	if e != nil {
		return nil
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > (20<<20)+64 || time.Since(info.ModTime()) > age {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(f, (20<<20)+64))
	if e != nil {
		return nil
	}
	plain, _ := openFileData(d.aead, d.path(key, ext), b)
	return plain
}
func (d *stickerDisk) write(key, ext string, b []byte) {
	if d == nil || d.aead == nil || len(b) == 0 || len(b) > 20<<20 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped || os.MkdirAll(d.dir, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(d.dir, ".sticker-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	b = sealFile(d.aead, d.path(key, ext), b)
	_, e = f.Write(b)
	if f.Close() != nil || e != nil || os.Rename(f.Name(), d.path(key, ext)) != nil {
		return
	}
	// Scan only periodically. Leave space for another batch of thumbnails.
	if d.written == 0 || d.written+int64(len(b)) >= 4<<20 {
		d.trim()
		d.written = 0
	}
	d.written += int64(len(b))
}

var cacheName = regexp.MustCompile(`^[a-f0-9]{64}\.(png|json|media)(\.enc)?$`)
var settingsName = regexp.MustCompile(`^([a-f0-9]{32}\.json(\.enc)?|\.reading-[0-9]+)$`)

func (d *stickerDisk) trim() {
	entries, _ := os.ReadDir(d.dir)
	var files []os.FileInfo
	var size int64
	for _, entry := range entries {
		if !cacheName.MatchString(entry.Name()) {
			continue
		}
		if st, e := entry.Info(); e == nil && st.Mode().IsRegular() {
			files = append(files, st)
			size += st.Size()
		}
	}
	slices.SortFunc(files, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, f := range files {
		if size <= cacheLimit-(4<<20) && time.Since(f.ModTime()) < 30*24*time.Hour {
			break
		}
		if os.Remove(filepath.Join(d.dir, f.Name())) == nil {
			size -= f.Size()
		}
	}
}
func (d *stickerDisk) image(key string) image.Image {
	b := d.read(key, "png", 30*24*time.Hour)
	if len(b) == 0 {
		return nil
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width > 640 || cfg.Height > 640 {
		return nil
	}
	im, _ := png.Decode(bytes.NewReader(b))
	return im
}
func (d *stickerDisk) storeImage(key string, im image.Image) {
	if d == nil || im == nil {
		return
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, im) == nil {
		d.write(key, "png", buf.Bytes())
	}
}
func (s *session) catalog(force bool) *emojiCatalog {
	if s == nil {
		return s.loadEmoji()
	}
	var c emojiCatalog
	if !force && json.Unmarshal(s.disk.read("catalog", "json", 12*time.Hour), &c) == nil && len(c.Groups) > 0 {
		return &c
	}
	fresh := s.loadEmoji()
	if fresh.Partial {
		if json.Unmarshal(s.disk.read("catalog", "json", 30*24*time.Hour), &c) == nil && len(c.Groups) > 0 {
			c.Partial = true
			return &c
		}
	} else if b, e := json.Marshal(fresh); e == nil {
		s.disk.write("catalog", "json", b)
	}
	return fresh
}
func (s *session) savedThumb(url string) image.Image {
	key := "saved:" + url
	if im := s.disk.image(key); im != nil {
		return im
	}
	f, e := s.stickerFile(url)
	if e != nil {
		return nil
	}
	im := imaging.Fit(f.thumb.img, 256, 192, imaging.Linear)
	s.disk.storeImage(key, im)
	return im
}

func (m *model) confirmClear() tea.Cmd {
	p := m.show("清除本机数据并退出？")
	p.add("取消", m.backPanel)
	p.add("确认清除所有账号的本机数据并退出", func() tea.Cmd { m.clearOnExit = true; return tea.Quit })
	m.detailRows(p, "删除本机阅读位置、偏好、置顶、使用记录、本地表情收藏和缓存。\n保留下载、导出文件和站点上的数据。")
	return nil
}

// Remove only files owned by this client. Leave unknown files and links alone.
func clearLocal(dir string) error {
	if err := clearFiles(dir); err != nil {
		return err
	}
	if e := keyring.Delete(keyService, keyAccount); e != nil && !errors.Is(e, keyring.ErrNotFound) {
		return errors.New("本机文件已清除，系统密钥服务不可用")
	}
	return nil
}
func clearFiles(dir string) error {
	root, e := os.Lstat(dir)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	if !root.IsDir() {
		return errors.New("配置目录不是普通目录")
	}
	for _, path := range []string{filepath.Join(dir, stickerFolder), dir} {
		st, e := os.Lstat(path)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		if !st.IsDir() {
			return errors.New("缓存目录不是普通目录")
		}
		entries, e := os.ReadDir(path)
		if e != nil {
			return e
		}
		for _, f := range entries {
			ok := settingsName.MatchString(f.Name()) || f.Name() == "automatic-updates"
			if path != dir {
				ok = cacheName.MatchString(f.Name()) || tempCacheName.MatchString(f.Name())
			}
			if ok && f.Type().IsRegular() {
				if e = os.Remove(filepath.Join(path, f.Name())); e != nil && !errors.Is(e, os.ErrNotExist) {
					return e
				}
			}
		}
		if left, e := os.ReadDir(path); e == nil && len(left) == 0 {
			_ = os.Remove(path)
		}
	}
	return nil
}

var tempCacheName = regexp.MustCompile(`^\.sticker-[0-9]+$`)

// One background fetch at a time so the open page stays responsive.
type packDownload struct {
	keys         []string
	done, failed int
}
type packProgress struct {
	job *packDownload
	ok  bool
}

func (m *model) cachePack() tea.Cmd {
	if m.preload != nil {
		m.preload = nil
		m.page.info = "已停止缓存，已下载的表情会保留"
		return nil
	}
	if m.s == nil || m.s.disk == nil {
		return nil
	}
	job := &packDownload{}
	for _, k := range m.page.pack.keys {
		if platformKey.MatchString(k) {
			job.keys = append(job.keys, k)
		}
	}
	if len(job.keys) == 0 {
		return nil
	}
	m.preload = job
	return m.nextSticker()
}
func (m *model) nextSticker() tea.Cmd {
	job, s := m.preload, m.s
	if job.done == len(job.keys) {
		m.preload = nil
		result := fmt.Sprintf("已缓存 %d 张，失败 %d 张", job.done-job.failed, job.failed)
		if m.page != nil && m.page.pack != nil {
			m.page.info = result
		} else {
			m.status = result
		}
		return nil
	}
	k := job.keys[job.done]
	ext := m.stickerExt(k)
	return func() tea.Msg {
		if s.ctx.Err() != nil {
			return packProgress{job, false}
		}
		pic := s.platformPicture(k, ext)
		_, e := os.Stat(s.disk.path(k, "png"))
		return packProgress{job, pic.img != nil && e == nil}
	}
}

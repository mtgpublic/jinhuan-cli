package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	cd "github.com/chromedp/chromedp"
	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

//go:embed assets/dusk.png
var dusk []byte

type picture struct {
	url           string
	img           image.Image
	err           error
	width, height int
	rendered      []string
}

func (p *picture) lines(w, h int) []string {
	if p.img == nil {
		return nil
	}
	if p.width == w && p.height == h {
		return p.rendered
	}
	b := p.img.Bounds()
	scale := min(float64(w)/float64(b.Dx()), float64(h*2)/float64(b.Dy()))
	thumb := imaging.Resize(p.img, max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale)), imaging.Linear)
	var lines []string
	for y := 0; y < thumb.Bounds().Dy(); y += 2 {
		var line strings.Builder
		for x := 0; x < thumb.Bounds().Dx(); x++ {
			a, c := thumb.NRGBAAt(x, y), thumb.NRGBAAt(x, min(y+1, thumb.Bounds().Dy()-1))
			fmt.Fprintf(&line, "\033[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", a.R, a.G, a.B, c.R, c.G, c.B)
		}
		lines = append(lines, line.String()+"\033[0m")
	}
	p.width, p.height, p.rendered = w, h, lines
	return lines
}

func localFile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > 20<<20 {
		return nil, errors.New("请选择 20 MB 以内的图片文件")
	}
	b, e := io.ReadAll(io.LimitReader(f, 20<<20+1))
	if e != nil {
		return nil, e
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 50000000 {
		return nil, errors.New("请使用 PNG、JPG、GIF 或 WebP 图片，最多 5000 万像素")
	}
	return b, nil
}

func loadPicture(s *session, u string) tea.Cmd {
	return func() tea.Msg {
		p := picture{url: u}
		var b []byte
		if s == nil {
			b = dusk
		} else if safeImage(u) {
			for i := 0; i < 2; i++ {
				p.err = s.call("image", u, nil, &b)
				if p.err == nil {
					break
				}
				if i == 0 {
					time.Sleep(500 * time.Millisecond)
				}
			}
		}
		if p.err == nil {
			cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
			if e != nil || int64(cfg.Width)*int64(cfg.Height) > 50000000 {
				p.err = errors.New("图片无法解码或过大，请按 O 查看原图")
			} else {
				p.img, _, p.err = image.Decode(bytes.NewReader(b))
				if p.err == nil && (cfg.Width > 640 || cfg.Height > 640) {
					p.img = imaging.Fit(p.img, 640, 640, imaging.Linear)
				}
			}
		}
		return p
	}
}

func (s *session) original(path string) error {
	if !safeImage(path) {
		return errors.New("图片路径无效")
	}
	if s.native != nil {
		return s.viewNative(path)
	}
	tab, cancel := cd.NewContext(s.ctx)
	// Keep only this tab alive until the user closes it or the session ends.
	if err := cd.Do(tab, cd.Navigate(s.origin+path)); err != nil {
		cancel()
		return errors.New("无法打开原图")
	}
	go func() { <-tab.Done(); cancel() }()
	return nil
}

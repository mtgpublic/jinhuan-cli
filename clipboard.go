package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/disintegration/imaging"
	"golang.org/x/image/bmp"
)

var noPicture = errors.New("剪贴板里没有可用图片，请先复制图片或截图")

type attachment struct {
	savedSticker  *sticker
	blur, car     bool
	original      []byte
	next          *attachment
	poster        []byte
	source        *message
	data          []byte
	thumb         picture
	width, height int
}
type pasteResult struct {
	file    *attachment
	err     error
	text    bool
	raw     string
	replace bool
}

func preparePaste(data []byte) (*attachment, error) {
	if len(data) == 0 {
		return nil, noPicture
	}
	if len(data) > 20<<20 {
		return nil, errors.New("剪贴板图片超过 20 MB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 50000000/cfg.Height {
		return nil, errors.New("无法读取剪贴板图片或尺寸过大")
	}
	if !strings.Contains(" png jpeg gif webp ", " "+format+" ") {
		return nil, errors.New("仅支持 PNG、JPEG、GIF 和 WebP")
	}
	im, _, err := decodePreview(data)
	if err != nil {
		return nil, err
	}
	if cfg.Width > 640 || cfg.Height > 640 {
		im = imaging.Fit(im, 640, 640, imaging.Lanczos)
	}
	return &attachment{data: data, thumb: picture{img: im}, width: cfg.Width, height: cfg.Height}, nil
}

// CF_DIB omits the BMP file header. Restore it before decoding Windows screenshots.
func dibPNG(dib []byte) ([]byte, error) {
	if len(dib) < 40 {
		return nil, noPicture
	}
	le := binary.LittleEndian
	header := le.Uint32(dib)
	if header != 40 && header != 108 && header != 124 || int(header) > len(dib) {
		return nil, noPicture
	}
	colors := le.Uint32(dib[32:])
	if colors > 256 {
		return nil, noPicture
	}
	offset := header + 4*colors
	if offset >= uint32(len(dib)) {
		return nil, noPicture
	}
	var file [14]byte
	copy(file[:], "BM")
	le.PutUint32(file[2:], uint32(len(dib)+14))
	le.PutUint32(file[10:], offset+14)
	payload := append(file[:], dib...)
	reader := func() *bytes.Reader { return bytes.NewReader(payload) }
	cfg, err := bmp.DecodeConfig(reader())
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 50000000/cfg.Height {
		return nil, errors.New("无法转换剪贴板位图")
	}
	im, err := bmp.Decode(reader())
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err = png.Encode(&out, im); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func imagePasteKey(k tea.KeyMsg) bool {
	return k.Type == tea.KeyRunes && !k.Paste && k.Alt && len(k.Runes) == 1 && (k.Runes[0] == 'v' || k.Runes[0] == 'V')
}

func (m *model) paste(allowText bool) tea.Cmd {
	if m.room().file != nil && m.room().file.source != nil {
		m.status = "请先移除已有附件"
		return nil
	}
	ctx := m.ctx
	m.pasting = true
	m.status = "正在读取剪贴板…"
	return func() tea.Msg {
		var paths []string
		b, err := clipboardMedia(&paths)
		if err == nil && len(paths) > 0 {
			return readAttachments(ctx, paths, false)
		}
		if err != nil {
			if errors.Is(err, noPicture) {
				if raw, e := clipboard.ReadAll(); e == nil && raw != "" {
					if _, ok, _ := pastedPaths(raw); ok || allowText {
						return pasteResult{text: true, raw: raw}
					}
				}
			}
			return pasteResult{err: err}
		}
		f, err := preparePaste(b)
		return pasteResult{file: f, err: err}
	}
}
func (m *model) finishPaste(v pasteResult) tea.Cmd {
	m.pasting = false
	m.status = ""
	if v.text {
		m.typing = true
		return m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(v.raw), Paste: true})
	}
	if v.err != nil {
		m.status = v.err.Error()
		return nil
	}
	if v.file == nil {
		return nil
	}
	r := m.room()
	if r.file != nil && r.file.source != nil {
		m.status = "请先移除收藏附件"
		return nil
	}
	if len(r.file.items())+len(v.file.items()) > maxAttachments {
		m.status = "一条消息最多 12 个附件"
		return nil
	}
	m.typing = true
	if v.replace {
		m.input.Reset()
	}
	next := &r.file
	for *next != nil {
		next = &(*next).next
	}
	if r.file != nil && r.file.car {
		for _, a := range v.file.items() {
			a.car = true
		}
	}
	*next = v.file
	return nil
}

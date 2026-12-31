package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	cd "github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

//go:embed source_bridge.js
var sourceBridge string

type pageState struct {
	Download                     *siteDownload
	Picker, Mask, Guide, Blocked bool
	Group, Favorite              int
}
type siteScreen struct {
	pickerDown   int
	dialogs      chan page.EventJavascriptDialogOpening
	modal        *siteModal
	picker       *textinput.Model
	group        int
	ctx          context.Context
	cancel       context.CancelFunc
	w, h         int
	shot         *picture
	busy         bool
	queue        []cd.Action[cd.Void]
	status       string
	ready        bool
	cols, rows   int
	generation   uint64
	held         tea.MouseButton
	lastClick    time.Time
	lastX, lastY int
	clicks       int64
	notice       string
}
type pageFrame struct {
	downloadNotice string
	modal          *siteModal
	state          *pageState
	screen         *siteScreen
	pic            *picture
	err            error
	w, h           int
}
type pageTick struct {
	screen     *siteScreen
	generation uint64
}

func (s *session) newScreen() *siteScreen {
	parent, stop := browserAllocator(s.ctx, cd.NoFirstRun, cd.NoDefaultBrowserCheck, cd.Flag("disable-sync", true), cd.Headless)
	dialogs := make(chan page.EventJavascriptDialogOpening, 1)
	ctx, cancel := cd.NewContext(parent, cd.WithErrorf(func(string, ...any) {}), cd.WithListener(func(ev any) {
		if dialog, ok := ev.(*page.EventJavascriptDialogOpening); ok {
			select {
			case dialogs <- *dialog:
			default:
			}
		}
	}))
	return &siteScreen{dialogs: dialogs, ctx: ctx, cancel: func() { cancel(); stop() }}
}

// Only the session created by this client is eligible for transfer.
func (s *session) sessionID() (string, error) {
	origin, _ := url.Parse(s.origin)
	var sid string
	if s.native != nil {
		for _, c := range s.native.client.Jar.Cookies(origin) {
			if c.Name == "sid" {
				sid = c.Value
			}
		}
	} else {
		err := cd.Do(s.ctx, cd.Func(func(ctx context.Context, t *cd.Target) error {
			cookies, e := cdp.Call(ctx, t, network.GetCookies, network.GetCookiesParams{URLs: []string{s.origin + "/"}})
			if e != nil {
				return e
			}
			for _, c := range cookies.Cookies {
				if c.Name == "sid" {
					sid = c.Value
				}
			}
			return nil
		}))
		if err != nil {
			return "", err
		}
	}
	if sid == "" {
		return "", errAccess
	}
	return sid, nil
}
func (s *session) siteStart(g int, mask, guide bool) []cd.Action[cd.Void] {
	var steps []cd.Action[cd.Void]
	steps = append(steps, cd.Func(func(ctx context.Context, t *cd.Target) error {
		origin, _ := url.Parse(s.origin)
		sid, err := s.sessionID()
		if err != nil {
			return err
		}
		cookie := &network.CookieParam{Name: "sid", Value: sid, URL: s.origin + "/", HTTPOnly: true, Secure: origin.Scheme == "https", Path: "/"}
		_, e := cdp.Call(ctx, t, network.SetCookies, network.SetCookiesParams{Cookies: []*network.CookieParam{cookie}})
		return e
	}))
	steps = append(steps, cd.Func(func(ctx context.Context, t *cd.Target) error {
		_, e := cdp.Call(ctx, t, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: fmt.Sprintf("%s(%q,%t,%t)", sourceBridge, s.origin, mask, guide)})
		return e
	}))
	return append(steps, cd.Navigate(fmt.Sprintf("%s/chat/%d", s.origin, g)))
}
func (m *model) enterSite() tea.Cmd {
	if m.s == nil {
		return m.report(errors.New("请先登录再进入源站模式"))
	}
	if m.cell.w == 0 || m.blocks {
		return m.report(errors.New("源站模式需使用 Sixel 终端"))
	}
	m.finish("")
	m.down = target{}
	m.stopBridge()
	m.siteView = m.s.newScreen()
	return m.siteInput(m.s.siteStart(m.g, m.masked, m.siteGuide)...)
}
func (m *model) exitSite() tea.Cmd {
	old := m.siteView
	m.siteView = nil
	m.lastGroups = time.Time{}
	go old.cancel()
	for i, g := range m.groups {
		if g.ID == old.group && m.g != g.ID {
			return tea.Batch(tea.ClearScreen, m.change(i))
		}
	}
	return tea.ClearScreen
}
func (m *model) siteSize() (int, int) {
	return min(1920, max(1, m.w-1)*m.cell.w), min(1200, max(1, m.h-1)*m.cell.h)
}
func (m *model) siteInput(actions ...cd.Action[cd.Void]) tea.Cmd {
	p := m.siteView
	if p == nil {
		return nil
	}
	p.queue = append(p.queue, actions...)
	if p.busy || m.hidden || p.modal != nil {
		return nil
	}
	w, h := m.siteSize()
	if w < 240 || h < 160 {
		return nil
	}
	steps := p.queue
	p.queue = nil
	if w != p.w || h != p.h {
		steps = append([]cd.Action[cd.Void]{cd.EmulateViewport(int64(w), int64(h))}, steps...)
	}
	p.busy = true
	p.generation++
	ready := p.ready
	prev := p.shot
	cell, cols, rows := m.cell, m.w-1, m.h-1
	return func() tea.Msg {
		if !ready {
			if err := cd.Do(p.ctx); err != nil {
				return pageFrame{screen: p, err: err}
			}
		}
		ctx, cancel := context.WithCancel(p.ctx)
		task := &siteTask{result: make(chan pageFrame, 1), cancel: cancel, timeout: 8 * time.Second}
		if !ready {
			task.timeout = 45 * time.Second
		}
		go func() {
			task.result <- func() pageFrame {
				result := pageFrame{screen: p, w: w, h: h}
				if len(steps) > 0 {
					if e := cd.Do(ctx, steps...); e != nil {
						result.err = e
						return result
					}
				}
				result.state, _ = cd.Run(ctx, cd.Evaluate[*pageState](`window.jhState?.() || null`))
				data, e := cd.Run(ctx, cd.CaptureScreenshot())
				if e != nil {
					result.err = e
					return result
				}
				if prev != nil && bytes.Equal(data, prev.frame) {
					result.pic = prev
					return result
				}
				im, _, e := image.Decode(bytes.NewReader(data))
				result.err = e
				if e == nil {
					result.pic = &picture{img: im, frame: data}
					// Quantize on the command worker to keep keyboard and mouse input responsive.
					raster := result.pic.prepare(max(1, cols), max(1, rows), cell)
					raster.encode(0, raster.pixels.Bounds().Dy())
				}
				return result
			}()
		}()
		return p.waitSiteTask(task)
	}
}
func (m *model) frameReady(f pageFrame) tea.Cmd {
	p := m.siteView
	if p == nil || p != f.screen {
		return nil
	}
	p.busy = false
	if f.downloadNotice != "" {
		p.notice = f.downloadNotice
		p.queue = nil
		return m.siteInput()
	}
	if f.modal != nil {
		p.modal = f.modal
		p.queue = nil
		p.held = tea.MouseButtonNone
		return nil
	}
	if errors.Is(f.err, noPicture) {
		p.notice = "粘贴失败，请点群聊输入框并检查本机图片"
		if p.picker != nil {
			p.notice = "请检查本机路径和文件数量，单个文件最大 20 MB"
		}
	} else if f.err != nil {
		p.status = "源站页面不可用，请检查 Edge / Chrome 或网络"
		if !p.ready || p.ctx.Err() != nil {
			return nil
		}
	} else {
		if st := f.state; st != nil {
			p.group = st.Group
			m.siteGuide = st.Guide
			if m.masked != st.Mask {
				m.masked = st.Mask
				m.book.Mask = st.Mask
				m.shown = nil
				m.draftShown = nil
				m.remember()
			}
			if st.Favorite > 0 {
				if st.Group == m.g && m.room().file == nil && m.input.Value() == "" {
					id := st.Favorite
					var data struct {
						Media    []media
						Body     string
						Favorite struct {
							ID      int
							Version string
						}
					}
					back := m.exitSite()
					return tea.Batch(back, m.request("POST", fmt.Sprintf("/api/chat/favorites/%d/prepare", id), dict{"nonce": rand.Text()}, &data, func() tea.Cmd {
						if data.Favorite.ID != id || data.Favorite.Version == "" {
							return m.report(errors.New("收藏内容已变化"))
						}
						m.room().file = &attachment{source: &message{ID: id, Media: data.Media, Version: data.Favorite.Version, Body: data.Body, fixedCaption: true}}
						return m.insert(data.Body)
					}))
				}
				p.notice = "请先返回终端处理草稿，并核对群聊"
			}
			if st.Blocked {
				p.notice = "已拦截图片路径，请删除路径后点击发图片"
			}
			if st.Picker && p.picker == nil {
				field := textinput.New()
				field.Focus()
				field.SetCursorMode(textinput.CursorStatic)
				p.picker = &field
			}
			if !st.Picker {
				p.picker = nil
				p.pickerDown = 0
			}
		}
		p.ready = true
		p.w, p.h = f.w, f.h
		p.shot = f.pic
		p.status = ""
		if f.state != nil && f.state.Download != nil && f.state.Download.ID != "" {
			file := f.state.Download
			p.modal = &siteModal{title: "保存文件", text: "将文件保存到本机 Downloads 文件夹？\n" + file.Name, download: file}
			p.queue = nil
			p.held = tea.MouseButtonNone
			return nil
		}
	}
	w, h := m.siteSize()
	if len(p.queue) > 0 || w != f.w || h != f.h {
		return m.siteInput()
	}
	generation := p.generation
	return tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg { return pageTick{p, generation} })
}
func (m *model) sitePage() string {
	p := m.siteView
	if p.modal != nil {
		return m.modalView(p.modal)
	}
	hint := muted("Ctrl+G  ·  源站群聊  ·  双击 Esc 隐藏")
	if p.notice != "" {
		hint = gold(p.notice)
	}
	if p.picker != nil {
		p.picker.Width = max(4, m.w-32)
		p.picker.SetCursor(p.picker.Position())
		hint = sky("[取消] ") + mint("[上传] ") + p.picker.View()
		if p.notice != "" {
			hint = sky("[取消] ") + mint("[上传] ") + gold(p.notice)
		}
	}
	lines := []string{sky("[返回终端] ") + hint}
	if p.status != "" {
		lines = append(lines, gold(p.status))
	}
	w, h := m.siteSize()
	p.cols, p.rows = 0, 0
	if w < 240 || h < 160 {
		lines = append(lines, " 请放大终端窗口")
	} else if p.shot != nil && p.w == w && p.h == h && p.status == "" {
		rows := m.reserve(p.shot, m.w-1, m.h-1)
		p.cols, p.rows = p.shot.hd.cols, len(rows)
		lines = append(lines, rows...)
		m.paint(lines)
	} else if p.status == "" {
		lines = append(lines, " 正在加载源站群聊…")
	}
	return screen(lines, m.w, m.h)
}
func (m *model) siteMouse(v tea.MouseMsg) tea.Cmd {
	p := m.siteView
	if v.Y == 0 && v.X < 10 && v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
		return m.exitSite()
	}
	if p.modal != nil {
		return m.modalMouse(p.modal, v)
	}
	if p.picker != nil {
		prev := p.pickerDown
		p.pickerDown = 0
		if v.Y != 0 || m.w < 38 || m.h < 10 {
			return nil
		}
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			p.pickerDown = v.X
		}
		if v.Action == tea.MouseActionRelease && v.X == prev {
			if v.X >= 11 && v.X < 17 {
				return m.chooseSiteFile("")
			}
			if v.X >= 18 && v.X < 24 && p.picker.Value() != "" {
				return m.chooseSiteFile(p.picker.Value())
			}
		}
		return nil
	}
	outside := v.X < 0 || v.Y < 1 || v.X >= p.cols || v.Y > p.rows
	if outside && (p.held == tea.MouseButtonNone || v.Action != tea.MouseActionRelease) {
		return nil
	}
	x := min(float64(p.w-1), (float64(v.X)+.5)*float64(m.cell.w))
	y := min(float64(p.h-1), (float64(v.Y)-.5)*float64(m.cell.h))
	if outside {
		x, y = -1, -1
	}
	q := input.DispatchMouseEventParams{X: x, Y: y}
	if v.Ctrl {
		q.Modifiers |= 2
	}
	if v.Alt {
		q.Modifiers |= 1
	}
	if v.Shift {
		q.Modifiers |= 8
	}
	switch {
	case v.Button == tea.MouseButtonWheelUp || v.Button == tea.MouseButtonWheelDown:
		q.Type = cd.MouseWheel
		q.DeltaY = 96
		if v.Button == tea.MouseButtonWheelUp {
			q.DeltaY = -96
		}
	case v.Action == tea.MouseActionPress:
		if v.Button != tea.MouseButtonLeft && v.Button != tea.MouseButtonRight {
			return nil
		}
		p.held = v.Button
		p.clicks = 1
		if time.Since(p.lastClick) < 350*time.Millisecond && v.X == p.lastX && v.Y == p.lastY && v.Button == tea.MouseButtonLeft {
			p.clicks = 2
		}
		p.lastClick, p.lastX, p.lastY = time.Now(), v.X, v.Y
		q.Type = cd.MousePressed
	case v.Action == tea.MouseActionRelease:
		if p.held == tea.MouseButtonNone {
			return nil
		}
		q.Type = cd.MouseReleased
	case v.Action == tea.MouseActionMotion:
		if p.held == tea.MouseButtonNone {
			return nil
		}
		q.Type = cd.MouseMoved
	default:
		return nil
	}
	if p.held == tea.MouseButtonLeft {
		q.Button = "left"
		q.Buttons = 1
	}
	if p.held == tea.MouseButtonRight {
		q.Button = "right"
		q.Buttons = 2
	}
	if q.Type == cd.MouseReleased || q.Type == cd.MousePressed {
		q.ClickCount = p.clicks
	}
	if q.Type == cd.MouseReleased {
		p.held = tea.MouseButtonNone
		q.Buttons = 0
	}
	return m.siteInput(cd.Func(func(ctx context.Context, t *cd.Target) error {
		_, e := cdp.Call(ctx, t, input.DispatchMouseEvent, q)
		return e
	}))
}

func (m *model) sitePaste(text string, fromClipboard bool) tea.Cmd {
	origin := m.s.origin
	return m.siteInput(cd.Func(func(ctx context.Context, t *cd.Target) error {
		var data []byte
		var paths []string
		var err error
		if fromClipboard {
			data, err = clipboardMedia(&paths)
			if errors.Is(err, noPicture) {
				text, err = clipboard.ReadAll()
			}
			if err != nil {
				return noPicture
			}
		}
		if len(data) == 0 && len(paths) == 0 {
			var ok bool
			paths, ok, err = pastedPaths(text)
			if err != nil {
				return noPicture
			}
			if !ok {
				if embeddedPath.MatchString(text) {
					return noPicture
				}
				_, e := cdp.Call(ctx, t, input.InsertText, input.InsertTextParams{Text: text})
				return e
			}
		}
		if len(paths) > maxAttachments {
			return noPicture
		}
		// Build the FileList one attachment at a time so a large album does not
		// exceed DevTools' per-message size limit. Only dispatch a complete batch.
		defer func() { _, _ = cd.Evaluate[bool]("delete window.jhPasteFiles")(ctx, t) }()
		for i := 0; i < max(1, len(paths)); i++ {
			if len(paths) > 0 {
				data, err = readMedia(paths[i])
				if err != nil {
					return noPicture
				}
			}
			mime := clipType(data)
			if mime == "" {
				if _, err = preparePaste(data); err != nil {
					return noPicture
				}
				mime = http.DetectContentType(data)
			}
			script := fmt.Sprintf(`(()=>{if(location.origin!==%q)return false;
 if(%d===0)window.jhPasteFiles={el:document.activeElement,dt:new DataTransfer()};
 const f=window.jhPasteFiles,type=%q;
 if(!f||!f.el.matches('.cm-compose [contenteditable=true],.cm-compose textarea,.bs-compose .bs-input'))return false;
 f.dt.items.add(new File([Uint8Array.from(atob(%q),c=>c.charCodeAt(0))],'media-%d.'+type.split('/')[1],{type}));
 return true})()`, origin, i, mime, base64.StdEncoding.EncodeToString(data), i)
			if ok, e := cd.Evaluate[bool](script)(ctx, t); e != nil || !ok {
				return noPicture
			}
		}
		script := fmt.Sprintf(`(()=>{const f=window.jhPasteFiles;if(location.origin!==%q||!f||f.el!==document.activeElement)return false;
 return !f.el.dispatchEvent(new ClipboardEvent('paste',{clipboardData:f.dt,bubbles:true,cancelable:true}))})()`, origin)
		ok, e := cd.Evaluate[bool](script)(ctx, t)
		if e != nil || !ok {
			return noPicture
		}
		return nil
	}))
}
func (m *model) siteKey(k tea.KeyMsg) tea.Cmd {
	if k.Type == tea.KeyCtrlG {
		return m.exitSite()
	}
	if d := m.siteView.modal; d != nil {
		return m.modalKey(d, k)
	}
	if !m.siteView.ready {
		return nil
	}
	m.siteView.notice = ""
	if field := m.siteView.picker; field != nil {
		m.siteView.pickerDown = 0
		if k.Paste && k.Type == tea.KeyRunes {
			parts := pathSeparator.Split(strings.TrimSpace(string(k.Runes)), -1)
			if len(parts) > 1 {
				for i, part := range parts {
					parts[i] = "\"" + strings.Trim(strings.TrimSpace(part), "'\"") + "\""
				}
				k.Runes = []rune(strings.Join(parts, " "))
			}
		}
		switch k.Type {
		case tea.KeyEsc:
			return m.chooseSiteFile("")
		case tea.KeyEnter:
			if field.Value() != "" {
				return m.chooseSiteFile(field.Value())
			}
			return nil
		default:
			var cmd tea.Cmd
			*field, cmd = field.Update(k)
			return cmd
		}
	}
	if k.Type == tea.KeyCtrlC {
		return m.siteInput(cd.Func(func(ctx context.Context, t *cd.Target) error {
			text, e := cd.Evaluate[string](`String(window.getSelection())`)(ctx, t)
			if e != nil {
				return e
			}
			if text != "" {
				return clipboard.WriteAll(text)
			}
			return nil
		}))
	}
	if k.Type == tea.KeyCtrlV || imagePasteKey(k) {
		return m.sitePaste("", true)
	}
	if k.Type == tea.KeyRunes && (k.Paste || len(k.Runes) > 1) {
		return m.sitePaste(string(k.Runes), false)
	}
	key := k.String()
	mapping := map[string]string{"up": kb.ArrowUp, "down": kb.ArrowDown, "left": kb.ArrowLeft, "right": kb.ArrowRight, "enter": kb.Enter, "esc": kb.Escape, "tab": kb.Tab, "backspace": kb.Backspace, "delete": kb.Delete, "home": kb.Home, "end": kb.End, "pgup": kb.PageUp, "pgdown": kb.PageDown}
	if seq, ok := mapping[key]; ok {
		return m.siteInput(cd.KeyEvent(seq))
	}
	if k.Type == tea.KeyRunes || k.Type == tea.KeySpace {
		return m.siteInput(cd.KeyEvent(key))
	}
	if strings.HasPrefix(key, "ctrl+") && len(key) == 6 {
		return m.siteInput(cd.KeyEvent(key[5:], cd.KeyModifiers(cd.ModifierCtrl)))
	}
	return nil
}

func (m *model) chooseSiteFile(raw string) tea.Cmd {
	origin := m.s.origin
	return m.siteInput(cd.Func(func(ctx context.Context, t *cd.Target) error {
		if raw == "" {
			_, e := cd.Evaluate[bool](`window.jhChoose(null)`)(ctx, t)
			return e
		}
		paths := pathSeparator.Split(strings.TrimSpace(raw), -1)
		if len(paths) > maxAttachments {
			return noPicture
		}
		defer func() { _, _ = cd.Evaluate[bool]("delete window.jhSelected")(ctx, t) }()
		for i, part := range paths {
			path := strings.Trim(strings.TrimSpace(part), "'\"")
			if !filepath.IsAbs(path) {
				return noPicture
			}
			b, e := readMedia(path)
			if e != nil {
				return noPicture
			}
			mime := clipType(b)
			if mime == "" {
				mime = http.DetectContentType(b)
			}
			script := fmt.Sprintf(`(()=>{if(location.origin!==%q)return false;
 if(%d===0)window.jhSelected=new DataTransfer();
 window.jhSelected.items.add(new File([Uint8Array.from(atob(%q),c=>c.charCodeAt(0))],%q,{type:%q}));
 return true})()`, origin, i, base64.StdEncoding.EncodeToString(b), filepath.Base(path), mime)
			if ok, e := cd.Evaluate[bool](script)(ctx, t); e != nil || !ok {
				return noPicture
			}
		}
		script := fmt.Sprintf(`location.origin===%q&&window.jhChoose(window.jhSelected)`, origin)
		if ok, e := cd.Evaluate[bool](script)(ctx, t); e != nil || !ok {
			return noPicture
		}
		return nil
	}))
}

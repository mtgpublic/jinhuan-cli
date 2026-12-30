package main

import (
	"context"
	"fmt"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	cd "github.com/chromedp/chromedp"
	"image"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// JS dialogs block the command that triggered them. Keep that command alive
// until the user explicitly responds. Never replay the initiating click.
type siteTask struct {
	result  chan pageFrame
	cancel  context.CancelFunc
	timeout time.Duration
}
type siteModal struct {
	download    *siteDownload
	task        *siteTask
	title, text string
	field       *textinput.Model
	down, top   int
	at          image.Point
}

func (p *siteScreen) waitSiteTask(task *siteTask) pageFrame {
	select {
	case ev := <-p.dialogs:
		d := &siteModal{task: task, text: ev.Message, title: "网页确认"}
		if u, e := url.Parse(ev.URL); e == nil {
			d.title += " · " + u.Host
		}
		switch ev.Type {
		case page.DialogTypePrompt:
			f := textinput.New()
			f.SetCursorMode(textinput.CursorStatic)
			f.SetValue(simple(ev.DefaultPrompt))
			f.CursorEnd()
			f.Focus()
			d.field = &f
		case page.DialogTypeAlert:
			d.title = "网页提示" + strings.TrimPrefix(d.title, "网页确认")
		}
		return pageFrame{screen: p, modal: d}
	case f := <-task.result:
		task.cancel()
		return f
	case <-time.After(task.timeout):
		task.cancel()
		return pageFrame{screen: p, err: context.DeadlineExceeded}
	case <-p.ctx.Done():
		task.cancel()
		return pageFrame{screen: p, err: p.ctx.Err()}
	}
}
func (m *model) modalView(d *siteModal) string {
	w, h := m.w, m.h
	lines := []string{sky("[返回终端] ") + mint(simple(d.title)), ""}
	body := strings.Split(ansi.Hardwrap(simple(d.text), w-5, true), "\n")
	n := h - 5
	d.top = min(max(0, d.top), max(0, len(body)-n))
	for _, row := range body[d.top:min(len(body), d.top+n)] {
		lines = append(lines, "  "+row)
	}
	for len(lines) < h-3 {
		lines = append(lines, "")
	}
	field := ""
	if d.field != nil {
		d.field.Width = w - 7
		d.field.SetCursor(d.field.Position())
		field = "  " + d.field.View()
	}
	hint := "  Esc 取消    Enter 确认"
	if len(body) > n {
		hint = "  ↑↓ 阅读    Esc 取消    Enter 确认"
	}
	return screen(append(lines, field, "  "+sky("[取消]")+"    "+mint("[确认]"), muted(hint)), w, h)
}
func (m *model) modalMouse(d *siteModal, v tea.MouseMsg) tea.Cmd {
	prev := d.down
	d.down = 0
	if v.Button == tea.MouseButtonWheelUp {
		d.top = max(0, d.top-2)
		return nil
	}
	if v.Button == tea.MouseButtonWheelDown {
		d.top += 2
		return nil
	}
	if v.Y != m.h-2 || m.w < 38 || m.h < 10 {
		return nil
	}
	hit := 0
	if v.X >= 2 && v.X < 8 {
		hit = 1
	}
	if v.X >= 12 && v.X < 18 {
		hit = 2
	}
	if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
		d.down = hit
		d.at = image.Pt(v.X, v.Y)
	}
	if v.Action == tea.MouseActionRelease && prev == hit && hit != 0 && d.at == image.Pt(v.X, v.Y) {
		return m.answerSite(d, hit == 2)
	}
	return nil
}
func (m *model) modalKey(d *siteModal, k tea.KeyMsg) tea.Cmd {
	d.down = 0
	switch k.Type {
	case tea.KeyEsc:
		return m.answerSite(d, false)
	case tea.KeyEnter:
		if m.h >= 10 && m.w >= 38 {
			return m.answerSite(d, true)
		}
	case tea.KeyUp:
		d.top = max(0, d.top-1)
	case tea.KeyDown:
		d.top++
	default:
		if d.field != nil {
			var cmd tea.Cmd
			*d.field, cmd = d.field.Update(k)
			return cmd
		}
	}
	return nil
}
func (m *model) answerSite(d *siteModal, accept bool) tea.Cmd {
	p := m.siteView
	p.modal = nil
	p.busy = true
	if d.download != nil {
		return m.siteSave(d.download, accept)
	}
	args := page.HandleJavaScriptDialogParams{Accept: accept}
	if accept && d.field != nil {
		args.PromptText = d.field.Value()
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(p.ctx, 5*time.Second)
		defer cancel()
		err := cd.Do(ctx, cd.Func(func(ctx context.Context, t *cd.Target) error {
			_, e := cdp.Call(ctx, t, page.HandleJavaScriptDialog, args)
			return e
		}))
		if err != nil {
			d.task.cancel()
			return pageFrame{screen: p, err: err}
		}
		return p.waitSiteTask(d.task)
	}
}

type siteDownload struct{ ID, Name string }

func (m *model) siteSave(file *siteDownload, accept bool) tea.Cmd {
	p, origin := m.siteView, m.s.origin
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(p.ctx, 35*time.Second)
		defer cancel()
		f := pageFrame{screen: p, downloadNotice: "已取消保存"}
		expr := fmt.Sprintf("location.origin===%q ? window.jhDownload(%q,%t) : null", origin, file.ID, accept)
		out, err := cd.Run(ctx, cd.Evaluate[*struct{ Data []byte }](expr, cd.EvalAwaitPromise))
		if !accept {
			return f
		}
		if err != nil || out == nil || len(out.Data) > 20<<20 {
			f.downloadNotice = "保存失败，请检查文件是否可用或超过 20 MB"
			return f
		}
		path, err := writeDownload(filepath.Ext(simple(file.Name)), out.Data)
		if err != nil {
			f.downloadNotice = "保存失败，请检查 Downloads 文件夹权限"
			return f
		}
		f.downloadNotice = "已保存 " + path
		return f
	}
}

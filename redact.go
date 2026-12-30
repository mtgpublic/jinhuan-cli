package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/disintegration/imaging"
)

type redaction struct {
	area image.Rectangle
	mode int
}
type editor struct {
	bounds   image.Rectangle
	start    image.Point
	dragging bool
	mode     int
	marks    []redaction
	base     image.Image
}

func (m *model) editImage(a *attachment, finish func() tea.Cmd) tea.Cmd {
	p := m.show("局部打码 · 在图片上拖出矩形")
	ed := &editor{base: a.thumb.img}
	p.editor = ed
	p.image = &picture{img: ed.base}
	modes := []string{"涂黑", "马赛克", "模糊"}
	modeLabel := func() string { return "切换方式 · " + modes[ed.mode] }
	p.add(modeLabel(), func() tea.Cmd {
		ed.mode = (ed.mode + 1) % len(modes)
		p.rows[0].label = modeLabel()
		return nil
	})
	p.add("撤销上一步", func() tea.Cmd {
		if len(ed.marks) > 0 {
			ed.marks = ed.marks[:len(ed.marks)-1]
			ed.preview(p)
		}
		return nil
	})
	keep := false
	p.add("保留原图 · 关", func() tea.Cmd {
		if keep {
			keep = false
			p.rows[2].label = "保留原图 · 关"
			return nil
		}
		return m.confirm("上传打码前的图片？群成员可查看原图", func() tea.Cmd {
			keep = true
			p.rows[2].label = "保留原图 · 开，群成员可查看"
			m.page = p
			return nil
		})
	})
	p.add("应用打码", func() tea.Cmd {
		if len(ed.marks) == 0 {
			p.info = "请先在图片上拖出矩形"
			return nil
		}
		var result *attachment
		data := a.data
		return m.work(func() error {
			im, _, e := image.Decode(bytes.NewReader(data))
			if e != nil {
				return e
			}
			var buf bytes.Buffer
			if e = png.Encode(&buf, ed.render(im)); e != nil {
				return e
			}
			result, e = preparePaste(buf.Bytes())
			return e
		}, func() tea.Cmd {
			if keep {
				result.original = data
			}
			result.blur, result.car, result.next = a.blur, a.car, a.next
			*a = *result
			return finish()
		})
	})
	return nil
}
func (ed *editor) render(im image.Image) image.Image {
	dst := imaging.Clone(im)
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	bw, bh := ed.base.Bounds().Dx(), ed.base.Bounds().Dy()
	for _, mark := range ed.marks {
		a := mark.area
		box := image.Rect(a.Min.X*w/bw, a.Min.Y*h/bh, (a.Max.X*w+bw-1)/bw, (a.Max.Y*h+bh-1)/bh).Intersect(dst.Bounds())
		if box.Empty() {
			continue
		}
		if mark.mode == 0 {
			draw.Draw(dst, box, image.Black, image.Point{}, draw.Src)
			continue
		}
		filter := imaging.NearestNeighbor
		if mark.mode == 2 {
			filter = imaging.Linear
		}
		part := dst.SubImage(box)
		tiny := imaging.Resize(part, max(1, a.Dx()/12), max(1, a.Dy()/12), imaging.Box)
		masked := imaging.Resize(tiny, box.Dx(), box.Dy(), filter)
		draw.Draw(dst, box, masked, image.Point{}, draw.Src)
	}
	return dst
}
func (ed *editor) preview(p *panel) {
	p.image = &picture{img: ed.render(ed.base)}
	p.info = fmt.Sprintf("已标记 %d 处 · 应用后再发送", len(ed.marks))
}
func (ed *editor) mouse(p *panel, v tea.MouseMsg) bool {
	pt := image.Pt(v.X, v.Y)
	if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft && pt.In(ed.bounds) {
		ed.dragging = true
		ed.start = pt
		return true
	}
	if !ed.dragging {
		return false
	}
	if v.Action == tea.MouseActionMotion {
		return true
	}
	ed.dragging = false
	if v.Action != tea.MouseActionRelease || !pt.In(ed.bounds) || !ed.start.In(ed.bounds) {
		return true
	}
	a, b := ed.start.Sub(ed.bounds.Min), pt.Sub(ed.bounds.Min)
	w, h := ed.base.Bounds().Dx(), ed.base.Bounds().Dy()
	cols, rows := ed.bounds.Dx(), ed.bounds.Dy()
	area := image.Rect(min(a.X, b.X)*w/cols, min(a.Y, b.Y)*h/rows, ((max(a.X, b.X)+1)*w+cols-1)/cols, ((max(a.Y, b.Y)+1)*h+rows-1)/rows)
	ed.marks = append(ed.marks, redaction{area, ed.mode})
	ed.preview(p)
	return true
}

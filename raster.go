package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/sixel"
	"github.com/disintegration/imaging"
)

type raster struct {
	pixels     *image.NRGBA
	cols, rows int
	top, end   int
	encoded    string
}

func (p *picture) prepare(w, h int, cell cellSize) *raster {
	return p.scaledRaster(w, h, cell, 1)
}
func (p *picture) scaledRaster(w, h int, cell cellSize, factor float64) *raster {
	b := p.img.Bounds()
	scale := factor * min(1.0, float64(w*cell.w)/float64(b.Dx()), float64(h*cell.h)/float64(b.Dy()))
	width, height := max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))
	if p.hd != nil && p.hd.pixels.Bounds().Size() == image.Pt(width, height) {
		return p.hd
	}
	pixels := imaging.Resize(p.img, width, height, imaging.Lanczos)
	if !pixels.Opaque() {
		bg := imaging.New(width, height, color.NRGBA{16, 24, 32, 255})
		draw.Draw(bg, bg.Bounds(), pixels, image.Point{}, draw.Over)
		pixels = bg
	}
	p.hd = &raster{pixels: pixels, cols: (width + cell.w - 1) / cell.w, rows: (height + cell.h - 1) / cell.h}
	return p.hd
}

func (r *raster) encode(top, end int) string {
	if r.encoded != "" && r.top == top && r.end == end {
		return r.encoded
	}
	var buf bytes.Buffer
	crop := r.pixels.SubImage(image.Rect(0, top, r.pixels.Bounds().Dx(), end))
	if err := new(sixel.Encoder).Encode(&buf, imaging.Clone(crop)); err != nil {
		return ""
	}
	r.top, r.end = top, end
	r.encoded = ansi.SixelGraphics(0, 1, 0, buf.Bytes())
	return r.encoded
}

// Layout uses row tokens until the viewport has been cropped and the sidebar added.
// The final visible row paints the raster after all its rows have been cleared.
func (m *model) reserve(p *picture, w, h int) []string {
	return m.reserveRaster(p.prepare(w, h, m.cell))
}
func (m *model) reserveRaster(r *raster) []string {
	index := len(m.frames)
	m.frames = append(m.frames, r)
	rows := make([]string, r.rows)
	for i := range rows {
		rows[i] = fmt.Sprintf("\x00%d/%d;", index, i)
	}
	return rows
}

// Resolve every visible strip independently. A row can contain several
// images, plain text, or the cropped ends of images of different heights.
func (m *model) paint(lines []string) {
	if len(m.frames) == 0 {
		return
	}
	type strip struct{ first, last, offset, col int }
	strips := make([]strip, len(m.frames))
	for y, row := range lines {
		if !strings.Contains(row, "\x00") {
			continue
		}
		var out strings.Builder
		col := 0
		for {
			before, rest, found := strings.Cut(row, "\x00")
			out.WriteString(before)
			if !found {
				break
			}
			col += ansi.StringWidth(before)
			token, tail, ok := strings.Cut(rest, ";")
			if !ok {
				break
			}
			row = tail
			var idx, offset int
			if _, err := fmt.Sscanf(token, "%d/%d", &idx, &offset); err != nil || idx < 0 || idx >= len(m.frames) {
				continue
			}
			r := m.frames[idx]
			if offset < 0 || offset >= r.rows {
				continue
			}
			if m.zoom {
				pad := max(0, (m.w-r.cols)/2)
				out.WriteString(strings.Repeat(" ", pad))
				col += pad
			}
			st := &strips[idx]
			if st.last == 0 {
				st.first, st.offset, st.col = y, offset, col
			}
			st.last = y + 1
			out.WriteString(strings.Repeat(" ", r.cols))
			fmt.Fprintf(&out, "\x1b[38;5;%dm\x1b[0m", offset%256)
			col += r.cols
		}
		lines[y] = out.String()
	}
	for idx, st := range strips {
		if st.last == 0 {
			continue
		}
		r := m.frames[idx]
		end := min((st.offset+st.last-st.first)*m.cell.h, r.pixels.Bounds().Dy())
		payload := r.encode(st.offset*m.cell.h, end)
		lines[st.last-1] += fmt.Sprintf("\x1b7\x1b[%d;%dH%s\x1b8", st.first+1, st.col+1, payload)
	}
}
func (m *model) previewBounds(w, h int) (int, int) {
	switch m.size {
	case 1:
		return min(24, w-4), max(2, min(6, h/4))
	case 2:
		return min(52, w-4), max(3, min(14, h/2))
	default:
		return min(36, (w-4)*2/3), max(2, min(9, h/3))
	}
}

// A terminal cell can represent four samples with two colors. Pick the
// partition with the smallest squared error instead of always splitting up/down.
var quadrants = []rune(" ▘▝▀▖▌▞▛▄▚▐▜▄▙▟█")

func splitCell(px [4]color.NRGBA) (rune, color.NRGBA, color.NRGBA) {
	best := math.MaxFloat64
	var fg, bg color.NRGBA
	glyph := '▀'
	for _, mask := range [...]int{3, 5, 1, 7, 11, 13, 9} {
		var sums [2][3]int
		var counts [2]int
		for i, c := range px {
			k := (mask >> i) & 1
			counts[k]++
			sums[k][0] += int(c.R)
			sums[k][1] += int(c.G)
			sums[k][2] += int(c.B)
		}
		// Total squared intensity is constant across partitions.
		loss := 0.0
		for k := range 2 {
			for _, s := range sums[k] {
				loss -= float64(s*s) / float64(counts[k])
			}
		}
		if loss < best {
			best = loss
			avg := func(k int) color.NRGBA {
				v, n := sums[k], counts[k]
				return color.NRGBA{uint8(v[0] / n), uint8(v[1] / n), uint8(v[2] / n), 255}
			}
			fg, bg, glyph = avg(1), avg(0), quadrants[mask]
		}
	}
	return glyph, fg, bg
}

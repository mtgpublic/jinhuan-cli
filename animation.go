package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"time"
)

// DecodeAll retains every frame. Bound the decoded area before allocating,
// including local palettes, subframes and malformed input with huge dimensions.
func gifWithinBudget(b []byte) bool {
	if len(b) < 13 || !(string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a") {
		return false
	}
	area := func(i int) int64 {
		return int64(binary.LittleEndian.Uint16(b[i:])) * int64(binary.LittleEndian.Uint16(b[i+2:]))
	}
	if area(6) > 4000000 {
		return false
	}
	palette := func(p byte) int {
		if p&128 == 0 {
			return 0
		}
		return 6 << (p & 7)
	}
	count := 0
	var pixels int64
	for i := 13 + palette(b[10]); i < len(b); {
		switch b[i] {
		case 0x3b:
			return count > 0
		case 0x21:
			i += 2
		case 0x2c:
			if i+10 > len(b) {
				return false
			}
			count++
			pixels += area(i + 5)
			if count > 1200 || pixels > 48000000 {
				return false
			}
			i += 11 + palette(b[i+9])
		default:
			return false
		}
		for i < len(b) {
			n := int(b[i])
			i += 1 + n
			if n == 0 {
				break
			}
		}
	}
	return false
}

type gifPlayer struct {
	frames           *gif.GIF
	canvas, previous *image.RGBA
	index, loops     int
}

func openGIF(b []byte) (*gifPlayer, error) {
	if !gifWithinBudget(b) {
		return nil, errors.New("动图过大或格式异常，请保存后查看")
	}
	f, e := gif.DecodeAll(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	if len(f.Image) < 2 {
		return nil, errors.New("这张 GIF 只有一帧")
	}
	return &gifPlayer{frames: f, canvas: image.NewRGBA(image.Rect(0, 0, f.Config.Width, f.Config.Height))}, nil
}
func (g *gifPlayer) advance() (*picture, time.Duration, bool) {
	f := g.frames
	if g.index == len(f.Image) {
		if f.LoopCount < 0 || f.LoopCount > 0 && g.loops >= f.LoopCount {
			return nil, 0, true
		}
		g.index = 0
		g.loops++
	}
	if g.index == 0 {
		clear(g.canvas.Pix)
	} else {
		prev := f.Image[g.index-1]
		switch f.Disposal[g.index-1] {
		case gif.DisposalBackground:
			draw.Draw(g.canvas, prev.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(g.canvas.Pix, g.previous.Pix)
		}
	}
	if f.Disposal[g.index] == gif.DisposalPrevious {
		if g.previous == nil {
			g.previous = image.NewRGBA(g.canvas.Bounds())
		}
		copy(g.previous.Pix, g.canvas.Pix)
	}
	frame := f.Image[g.index]
	draw.Draw(g.canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
	delay := max(4, f.Delay[g.index])
	g.index++
	return &picture{img: g.canvas}, time.Duration(delay) * 10 * time.Millisecond, false
}

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
)

// Show a still frame without changing the original attachment sent to chat.
// The static WebP decoder understands the image chunks contained inside ANMF.
func decodePreview(b []byte) (image.Image, string, error) {
	if len(b) < 30 || string(b[:4]) != "RIFF" || string(b[8:16]) != "WEBPVP8X" || b[20]&2 == 0 {
		return image.Decode(bytes.NewReader(b))
	}
	bad := errors.New("无法读取 WebP 动图首帧")
	u24 := func(d []byte) int { return int(d[0]) | int(d[1])<<8 | int(d[2])<<16 }
	w, h := 1+u24(b[24:]), 1+u24(b[27:])
	if uint64(binary.LittleEndian.Uint32(b[4:])) > uint64(len(b)-8) {
		return nil, "webp", bad
	}
	end := 8 + int(binary.LittleEndian.Uint32(b[4:]))
	if w > 50000000/h || binary.LittleEndian.Uint32(b[16:]) != 10 {
		return nil, "webp", bad
	}
	for pos := 30; pos+8 <= end; {
		tag := string(b[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(b[pos+4:]))
		pos += 8
		if n < 0 || n > end-pos {
			break
		}
		if tag != "ANMF" {
			pos += n + n%2
			continue
		}
		if n < 24 || n > 20<<20 {
			break
		}
		f := b[pos : pos+n]
		x, y := 2*u24(f), 2*u24(f[3:])
		fw, fh := 1+u24(f[6:]), 1+u24(f[9:])
		if x+fw > w || y+fh > h {
			break
		}
		frame := make([]byte, 30+n-16)
		copy(frame, b[:30])
		binary.LittleEndian.PutUint32(frame[4:], uint32(len(frame)-8))
		frame[20] = 0
		if string(f[16:20]) == "ALPH" {
			frame[20] = 16
		}
		copy(frame[24:30], f[6:12])
		copy(frame[30:], f[16:])
		im, _, err := image.Decode(bytes.NewReader(frame))
		if err != nil || im.Bounds().Size() != image.Pt(fw, fh) {
			break
		}
		if fw == w && fh == h {
			return im, "webp", nil
		}
		canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(canvas, image.Rect(x, y, x+fw, y+fh), im, im.Bounds().Min, draw.Src)
		return canvas, "webp", nil
	}
	return nil, "webp", bad
}

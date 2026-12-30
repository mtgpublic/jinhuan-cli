//go:build !windows

package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"
)

func clipboardMedia(_ *[]string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if runtime.GOOS == "darwin" {
		// Convert NSImage to PNG without writing clipboard contents to disk.
		return clipCommand(ctx, "osascript", "-l", "JavaScript", "-e", `ObjC.import('AppKit')
const im=$.NSImage.alloc.initWithPasteboard($.NSPasteboard.generalPasteboard)
if (!im.isNil()) {
 const rep=$.NSBitmapImageRep.imageRepWithData(im.TIFFRepresentation)
 const png=rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG,$.NSDictionary.dictionary)
 $.NSFileHandle.fileHandleWithStandardOutput.writeData(png)
}`)
	}
	for _, mime := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
		var b []byte
		var err error
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			b, err = clipCommand(ctx, "wl-paste", "--no-newline", "--type", mime)
			if !errors.Is(err, noPicture) {
				return b, err
			}
		}
		b, err = clipCommand(ctx, "xclip", "-selection", "clipboard", "-t", mime, "-o")
		if !errors.Is(err, noPicture) {
			return b, err
		}
	}
	return nil, noPicture
}

func clipCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	r, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if cmd.Start() != nil {
		return nil, noPicture
	}
	b, e := io.ReadAll(io.LimitReader(r, (20<<20)+1))
	r.Close()
	if cmd.Wait() != nil || e != nil || len(b) == 0 {
		return nil, noPicture
	}
	return b, nil
}

func writeClipboardImage(_ image.Image, png []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	write := func(name string, args ...string) bool {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Stdin = bytes.NewReader(png)
		return cmd.Run() == nil
	}
	if runtime.GOOS == "darwin" {
		if write("osascript", "-l", "JavaScript", "-e", `ObjC.import('AppKit')
const data=$.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
const board=$.NSPasteboard.generalPasteboard
board.clearContents
if (!board.setDataForType(data,$.NSPasteboardTypePNG)) throw Error('copy failed')`) {
			return nil
		}
	} else {
		if os.Getenv("WAYLAND_DISPLAY") != "" && write("wl-copy", "--type", "image/png") {
			return nil
		}
		if write("xclip", "-selection", "clipboard", "-t", "image/png", "-i") {
			return nil
		}
	}
	return errors.New("无法写入系统图片剪贴板，请使用保存图片")
}

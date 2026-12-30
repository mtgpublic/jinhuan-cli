package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
)

type cellSize struct{ w, h int }

var deviceReply = regexp.MustCompile("\x1b\\[\\?([0-9;]+)c")
var sizeReply = regexp.MustCompile("\x1b\\[6;([0-9]+);([0-9]+)t")

func capabilities(reply string, force bool) cellSize {
	device := deviceReply.FindStringSubmatch(reply)
	if !force && (device == nil || !strings.Contains(";"+device[1]+";", ";4;")) {
		return cellSize{}
	}
	if parts := sizeReply.FindStringSubmatch(reply); parts != nil {
		h, _ := strconv.Atoi(parts[1])
		w, _ := strconv.Atoi(parts[2])
		if w >= 3 && w <= 100 && h >= 6 && h <= 200 {
			return cellSize{w, h}
		}
	}
	// Conservative fallback for emulators reporting Sixel but no font metrics.
	return cellSize{7, 14}
}

// Probe once before the TUI starts, so replies can't end up in a login field.
func detectTerminal() (cellSize, bool) {
	colors := os.Getenv("COLORFGBG")
	mode := os.Getenv("JINHUAN_GRAPHICS")
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return cellSize{}, darkBackground("", colors)
	}
	raw, err := term.MakeRaw(os.Stdin.Fd())
	if err != nil {
		return cellSize{}, darkBackground("", colors)
	}
	defer term.Restore(os.Stdin.Fd(), raw)
	var reply string
	queryTerminal(func(read func() string) {
		// Background and cell metrics first, then primary device attributes as the end marker.
		os.Stdout.WriteString("\x1b]11;?\x1b\\\x1b[16t\x1b[c")
		stop := time.Now().Add(180 * time.Millisecond)
		for time.Now().Before(stop) && len(reply) < 256 {
			reply += read()
			if deviceReply.MatchString(reply) {
				break
			}
			time.Sleep(3 * time.Millisecond)
		}
	})
	dark := darkBackground(reply, colors)
	if mode == "blocks" {
		return cellSize{}, dark
	}
	return capabilities(reply, mode == "sixel"), dark
}

func needsGraphicsHint(cell cellSize, mode string) bool {
	return cell.w == 0 && mode != "blocks" && mode != "sixel"
}

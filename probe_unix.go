//go:build !windows

package main

import (
	"golang.org/x/sys/unix"
	"os"
)

func queryTerminal(query func(func() string)) {
	query(func() string {
		fd := int(os.Stdin.Fd())
		events := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		if _, err := unix.Poll(events, 0); err != nil || events[0].Revents&unix.POLLIN == 0 {
			return ""
		}
		var buf [256]byte
		n, err := unix.Read(fd, buf[:])
		if err != nil {
			return ""
		}
		return string(buf[:n])
	})
}

package main

import (
	"context"
	"os/exec"
	"time"
)

func systemUpdateProxy(parent context.Context) string {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if e != nil {
		return ""
	}
	return macProxyAddress(string(b))
}

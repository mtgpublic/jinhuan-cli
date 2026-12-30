package main

import (
	"context"
	"golang.org/x/sys/windows/registry"
)

func systemUpdateProxy(context.Context) string {
	k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if e != nil {
		return ""
	}
	defer k.Close()
	enabled, _, _ := k.GetIntegerValue("ProxyEnable")
	if enabled == 0 {
		return ""
	}
	s, _, _ := k.GetStringValue("ProxyServer")
	return windowsProxyAddress(s)
}

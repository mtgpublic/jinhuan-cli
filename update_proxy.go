package main

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Restrict system proxy discovery to update requests. Explicit shell settings
// (including NO_PROXY) take precedence over desktop settings.
func releaseTransport(ctx context.Context) http.RoundTripper {
	if t := route(ctx).transport; t != nil {
		return t
	}
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok || os.Getenv("HTTPS_PROXY")+os.Getenv("https_proxy")+os.Getenv("NO_PROXY")+os.Getenv("no_proxy") != "" {
		return http.DefaultTransport
	}
	raw := systemUpdateProxy(ctx)
	if raw == "" {
		return t
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	proxy, err := url.Parse(raw)
	if err != nil || proxy.Hostname() == "" || proxy.User != nil || proxy.Path != "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
		return t
	}
	clone := t.Clone()
	clone.Proxy = http.ProxyURL(proxy)
	clone.DisableKeepAlives = true
	return clone
}

func windowsProxyAddress(s string) string {
	if !strings.Contains(s, "=") {
		return strings.TrimSpace(s)
	}
	for _, item := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(item, "=")
		if strings.EqualFold(strings.TrimSpace(k), "https") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func macProxyAddress(s string) string {
	fields := map[string]string{}
	for _, row := range strings.Split(s, "\n") {
		if k, v, ok := strings.Cut(row, " : "); ok {
			fields[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	for _, kind := range []string{"HTTPS", "SOCKS"} {
		host, port := fields[kind+"Proxy"], fields[kind+"Port"]
		if fields[kind+"Enable"] != "1" || host == "" || port == "" {
			continue
		}
		address := net.JoinHostPort(host, port)
		if kind == "SOCKS" {
			return "socks5://" + address
		}
		return address
	}
	return ""
}

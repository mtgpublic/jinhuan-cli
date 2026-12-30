//go:build !darwin && !windows

package main

import "context"

func systemUpdateProxy(context.Context) string { return "" }

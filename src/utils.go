package main

import (
	"net"
	"strings"
)

// looksLikeURL checks if the argument is a URL or host:port rather than a directory path
func looksLikeURL(arg string) bool {
	if strings.Contains(arg, "://") {
		return true
	}
	// host:port pattern — but not Windows drive letters like C:\
	if host, port, err := net.SplitHostPort(arg); err == nil && host != "" && port != "" {
		return true
	}
	return false
}

package main

import (
	"fmt"
	"net"
	"strconv"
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

func humanFileSize(sizeBytes int64) string {
	const unit = 1024
	if sizeBytes < unit {
		return fmt.Sprintf("%d B", sizeBytes)
	}
	div, exp := int64(unit), 0
	for val := sizeBytes / unit; val >= unit; val /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(sizeBytes)/float64(div), "KMGTPE"[exp])
}

func formatInt(num int) string {
	str := strconv.Itoa(num)
	if len(str) <= 3 {
		return str
	}
	var buf strings.Builder
	remainder := len(str) % 3
	if remainder > 0 {
		buf.WriteString(str[:remainder])
		buf.WriteByte(',')
	}
	for i := remainder; i < len(str); i += 3 {
		if i > remainder {
			buf.WriteByte(',')
		}
		buf.WriteString(str[i : i+3])
	}
	return buf.String()
}

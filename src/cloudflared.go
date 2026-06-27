package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func startTunnel(ctx context.Context, port int, cfArgs []string) (string, error) {
	tmpDir, err := os.MkdirTemp("", "tunserv-*")
	if err != nil {
		return "", err
	}

	cfPath := filepath.Join(tmpDir, cloudflaredName)
	if err := os.WriteFile(cfPath, cloudflaredBin, 0o755); err != nil {
		return "", err
	}

	args := []string{
		"tunnel", "--url", fmt.Sprintf("http://127.0.0.1:%d", port),
	}
	args = append(args, cfArgs...)

	cmd := commandContext(ctx, cfPath, args...)
	// cloudflared logs to stderr
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("stderr pipe: %w", err)
	}
	cmd.Stdout = io.Discard

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start cloudflared: %w", err)
	}

	// Parse tunnel URL from cloudflared output
	urlCh := make(chan string, 1)
	re := regexp.MustCompile(`https://[a-zA-Z0-9-]+\.trycloudflare\.com`)

	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			if match := re.FindString(line); match != "" {
				select {
				case urlCh <- match:
				default:
				}
			}
			// Print cloudflared log lines that contain useful info
			if strings.Contains(line, "ERR") || strings.Contains(line, "error") {
				fmt.Fprintf(os.Stderr, "[cloudflared] %s\n", line)
			}
		}
	}()

	go func() {
		cmd.Wait()
		os.RemoveAll(tmpDir)
	}()

	select {
	case url := <-urlCh:
		return url, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <directory>\n", os.Args[0])
		os.Exit(1)
	}

	dir, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatalf("invalid path: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		log.Fatalf("%s is not a valid directory", dir)
	}

	// Extract cloudflared binary to a temp file
	tmpDir, err := os.MkdirTemp("", "cf-tunnel-serv-*")
	if err != nil {
		log.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	cfPath := filepath.Join(tmpDir, cloudflaredName)
	if err := os.WriteFile(cfPath, cloudflaredBin, 0o755); err != nil {
		log.Fatalf("failed to extract cloudflared: %v", err)
	}

	// Find a free port for the file server
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("failed to find free port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port

	// Start the file server
	server := &http.Server{
		Handler: http.FileServer(http.Dir(dir)),
	}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()
	fmt.Printf("Serving %s on http://127.0.0.1:%d\n", dir, port)

	// Set up context with signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\nShutting down...")
		cancel()
	}()

	// Start cloudflared tunnel
	tunnelURL, err := startTunnel(ctx, cfPath, port)
	if err != nil {
		log.Fatalf("tunnel failed: %v", err)
	}
	fmt.Printf("\n  Tunnel URL: %s\n\n", tunnelURL)

	// Wait for context cancellation
	<-ctx.Done()

	server.Shutdown(context.Background())
}

func startTunnel(ctx context.Context, cfPath string, port int) (string, error) {
	args := []string{
		"tunnel", "--url", fmt.Sprintf("http://127.0.0.1:%d", port),
	}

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
	}()

	select {
	case url := <-urlCh:
		return url, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

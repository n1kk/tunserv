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

	"github.com/urfave/cli/v3"
)

// holds arguments after "--" to pass to cloudflared
var extraArgs []string

func main() {
	// Split os.Args at "--" to separate our args from cloudflared args
	appArgs := os.Args
	for i, arg := range os.Args {
		if arg == "--" {
			appArgs = os.Args[:i]
			extraArgs = os.Args[i+1:]
			break
		}
	}

	app := &cli.Command{
		Name:      "tunserv",
		Usage:     "Serve a directory over a Cloudflare quick tunnel",
		UsageText: "tunserv [options] <directory> [-- cloudflared args...]",
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:      "directory",
				UsageText: "path to the directory to serve",
			},
		},
		Action: run,
	}

	if err := app.Run(context.Background(), appArgs); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, cmd *cli.Command) error {
	dir, err := filepath.Abs(cmd.Args().First())
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a valid directory", dir)
	}

	// Extract cloudflared binary to a temp file
	tmpDir, err := os.MkdirTemp("", "tunserv-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	cfPath := filepath.Join(tmpDir, cloudflaredName)
	if err := os.WriteFile(cfPath, cloudflaredBin, 0o755); err != nil {
		return fmt.Errorf("failed to extract cloudflared: %w", err)
	}

	// Find a free port for the file server
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("failed to find free port: %w", err)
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
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\nShutting down...")
		cancel()
	}()

	// Start cloudflared tunnel
	tunnelURL, err := startTunnel(ctx, cfPath, port, extraArgs)
	if err != nil {
		return fmt.Errorf("tunnel failed: %w", err)
	}
	fmt.Printf("\n  Tunnel URL: %s\n\n", tunnelURL)

	// Wait for context cancellation
	<-ctx.Done()

	server.Shutdown(context.Background())
	return nil
}

func startTunnel(ctx context.Context, cfPath string, port int, cfArgs []string) (string, error) {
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
	}()

	select {
	case url := <-urlCh:
		return url, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

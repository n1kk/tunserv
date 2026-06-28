package main

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/urfave/cli/v3"
)

// set via -ldflags at build time
var version = "dev"
var commit = "unknown"
var buildMode = "debug"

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

	// Reorder so flags come before positional args (urfave/cli requires this)
	var flags, positional []string
	flags = append(flags, appArgs[0])
	for i := 1; i < len(appArgs); i++ {
		if strings.HasPrefix(appArgs[i], "-") {
			flags = append(flags, appArgs[i])
			// consume next element as flag value if it's not another flag
			if i+1 < len(appArgs) && !strings.HasPrefix(appArgs[i+1], "-") {
				i++
				flags = append(flags, appArgs[i])
			}
		} else {
			positional = append(positional, appArgs[i])
		}
	}
	appArgs = append(flags, positional...)

	app := &cli.Command{
		Name:      "tunserv",
		Version:   version + " (" + commit + ")",
		Usage:     "Serve a directory over a Cloudflare tunnel",
		UsageText: "tunserv [options] [directory] [-- cloudflared args...]",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "auth",
				Usage: "basic auth credentials (user:password)",
			},
			&cli.BoolFlag{
				Name:  "quiet",
				Usage: "suppress server access logs",
			},
			&cli.BoolFlag{
				Name:    "tunnel",
				Aliases: []string{"t"},
				Usage:   "start a Cloudflare tunnel (quick tunnel by default, configure with args after --)",
			},
			&cli.IntFlag{
				Name:  "port",
				Usage: "port for the local server (default: random free port)",
			},
			&cli.StringFlag{
				Name:  "host",
				Value: "127.0.0.1",
				Usage: "host interface to bind to",
			},
			&cli.StringFlag{
				Name:  "list-template",
				Usage: "custom listing page template file",
			},
			&cli.StringFlag{
				Name:  "error-template",
				Usage: "custom error page template file",
			},
			&cli.BoolFlag{
				Name:  "list",
				Usage: "enable directory listing",
			},
			&cli.StringSliceFlag{
				Name:  "proxy",
				Usage: "reverse proxy a path to a backend (e.g. /api=http://localhost:3000)",
			},
		},
		Commands: []*cli.Command{
			{
				Name:      "export-templates",
				Usage:     "Export built-in templates to files for customization",
				UsageText: "tunserv export-templates [directory]",
				Action:    exportTemplates,
			},
		},
		Action: run,
	}

	if err := app.Run(context.Background(), appArgs); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, cmd *cli.Command) error {
	if path := cmd.String("list-template"); path != "" {
		templateOverrides["listing-page"] = path
	}
	if path := cmd.String("error-template"); path != "" {
		templateOverrides["error-page"] = path
	}

	arg := cmd.Args().First()
	if arg == "" {
		arg = "."
	}

	// Start listening
	host := cmd.String("host")
	port := int(cmd.Int("port"))
	addr := fmt.Sprintf("%s:%d", host, port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	port = listener.Addr().(*net.TCPAddr).Port

	var handler http.Handler
	var primaryDir string

	args := cmd.Args().Slice()
	if len(args) == 0 {
		args = []string{"."}
	}

	if looksLikeURL(args[0]) {
		// proxy mode: forward everything to the target
		proxyTarget := args[0]
		if !strings.Contains(proxyTarget, "://") {
			proxyTarget = "http://" + proxyTarget
		}
		targetURL, err := url.Parse(proxyTarget)
		if err != nil {
			return fmt.Errorf("invalid proxy target URL %q: %w", proxyTarget, err)
		}
		handler = httputil.NewSingleHostReverseProxy(targetURL)
		primaryDir, _ = filepath.Abs(".")
		fmt.Printf("Proxying / -> %s\n", proxyTarget)
	} else {
		// file server mode with multiple roots
		var roots []string
		for _, arg := range args {
			dir, err := filepath.Abs(arg)
			if err != nil {
				return fmt.Errorf("invalid path: %w", err)
			}
			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("%s is not a valid directory", dir)
			}
			roots = append(roots, dir)
		}
		primaryDir = roots[0]

		fsHandler, sizeCache := fileServer(roots, cmd.Bool("list"))
		handler = fsHandler

		if proxies := cmd.StringSlice("proxy"); len(proxies) > 0 {
			mux := http.NewServeMux()
			for _, proxyArg := range proxies {
				prefix, target, ok := strings.Cut(proxyArg, "=")
				if !ok {
					return fmt.Errorf("--proxy must be in /path=http://host:port format, got: %s", proxyArg)
				}
				if !strings.Contains(target, "://") {
					target = "http://" + target
				}
				targetURL, err := url.Parse(target)
				if err != nil {
					return fmt.Errorf("invalid proxy target URL %q: %w", target, err)
				}
				proxy := httputil.NewSingleHostReverseProxy(targetURL)
				stripped := http.StripPrefix(prefix, proxy)
				mux.Handle(prefix+"/", stripped)
				mux.Handle(prefix, stripped)
				fmt.Printf("Proxying %s -> %s\n", prefix, target)
			}
			mux.Handle("/", handler)
			handler = mux
		}

		handler = withSystemRoutes(handler, primaryDir, sizeCache)
	}

	if !cmd.Bool("quiet") {
		handler = accessLog(handler)
	}

	if auth := cmd.String("auth"); auth != "" {
		colonPos := strings.Index(auth, ":")
		if colonPos < 0 {
			return fmt.Errorf("--auth must be in user:password format")
		}
		handler = basicAuth(auth[:colonPos], auth[colonPos+1:], handler)
	}

	server := &http.Server{
		Handler: handler,
	}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()
	fmt.Printf("Serving %s on http://%s:%d\n", primaryDir, host, port)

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

	if cmd.Bool("tunnel") {
		fmt.Println("Starting tunnel...")
		tunnelURL, err := startTunnel(ctx, port, extraArgs)
		if err != nil {
			return fmt.Errorf("tunnel failed: %w", err)
		}
		fmt.Printf("\n  Tunnel URL: %s\n\n", tunnelURL)
	}

	// Wait for context cancellation
	<-ctx.Done()

	server.Shutdown(context.Background())
	return nil
}

func accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		rec := &statusRecorder{ResponseWriter: writer, status: 200}
		next.ServeHTTP(rec, req)
		// Skip internal system routes from logs
		if strings.HasPrefix(req.URL.Path, "/~") {
			return
		}
		addr := req.Header.Get("Cf-Connecting-Ip")
		if addr == "" {
			addr = req.RemoteAddr
		}
		fmt.Printf("%s [%d] <%s> %s\n", req.Method, rec.status, addr, req.URL.Path)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(code int) {
	recorder.status = code
	recorder.ResponseWriter.WriteHeader(code)
}

func basicAuth(user, pass string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		reqUser, reqPass, ok := req.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(reqUser), []byte(user)) != 1 || subtle.ConstantTimeCompare([]byte(reqPass), []byte(pass)) != 1 {
			writer.Header().Set("WWW-Authenticate", `Basic realm="tunserv"`)
			renderError(writer, http.StatusUnauthorized, "Valid credentials are required to access this server.")
			return
		}
		next.ServeHTTP(writer, req)
	})
}

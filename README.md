# tunserv

A single-binary CLI tool that serves a local directory over a [Cloudflare Quick Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/). It embeds the `cloudflared` binary, extracts it at runtime, starts a local file server, and connects it to a public Cloudflare tunnel — no installation of cloudflared required.

## Usage

```
tunserv [options] [directory] [-- cloudflared args...]
```

The directory argument defaults to the current working directory if omitted.

### Basic

Serve the current directory:

```sh
tunserv
```

Serve a specific folder:

```sh
tunserv ./public
```

The tool will print the public tunnel URL once it's ready:

```
Serving /path/to/public on http://127.0.0.1:54321

  Tunnel URL: https://some-random-words.trycloudflare.com
```

Press `Ctrl+C` to stop — this will shut down both the web server and the tunnel.

### Options

| Flag | Description | 
|------|-------------|
| `--auth user:password` | Protect the server with basic authentication |
| `--port, -p <port>` | Set a specific port (default: random free port) |
| `--host <addr>` | Bind to a specific interface (default: `127.0.0.1`) |
| `--quiet, -q` | Suppress server access logs |
| `--no-tun` | Skip tunnel and only start the local server |
| `--proxy /path=http://host:port` | Reverse proxy a subpath to a backend (repeatable) |
| `--template <file>` | Use a custom listing page template |
| `--error-template <file>` | Use a custom error page template |

### Basic authentication

Protect the served directory with basic auth using `--auth`:

```sh
tunserv --auth user:password ./public
```

Visitors will be prompted for credentials before accessing any files.

### Local-only server

To skip the Cloudflare tunnel and just run a local file server:

```sh
tunserv --no-tun ./public
tunserv --no-tun -p 8080 ./public
tunserv --no-tun --host 0.0.0.0 -p 8080 ./public
```

### Reverse proxy

Proxy API requests to a local backend while serving static files:

```sh
tunserv --proxy /api=http://localhost:3000 ./public
```

Multiple proxies can be configured by repeating the flag:

```sh
tunserv --proxy /api=http://localhost:3000 --proxy /auth=http://localhost:4000 ./public
```

Requests to `/api/*` are forwarded to the backend with the `/api` prefix stripped. All other requests are served from the static file directory. This is intended for proxying your own local services (e.g. API servers, websocket backends) — proxying to external websites won't work correctly due to absolute redirects and domain-specific headers.

### Custom templates

Export the built-in templates for customization:

```sh
tunserv export-templates ./my-templates
```

Then use your modified templates:

```sh
tunserv --template ./my-templates/template.html --error-template ./my-templates/error.html ./public
```

### Passing arguments to cloudflared

Any arguments after `--` are forwarded directly to the `cloudflared tunnel` command:

```sh
tunserv ./public -- --protocol http2
```

```sh
tunserv ./public -- --edge-ip-version 4
```

#### Using a named tunnel with a token

To use a named Cloudflare tunnel instead of a quick tunnel, pass the `--token` flag:

```sh
tunserv ./public -- --token <TUNNEL_TOKEN>
```

You can combine multiple cloudflared arguments:

```sh
tunserv ./public -- --token <TUNNEL_TOKEN> --protocol http2 --edge-ip-version 4
```

## Building

Build for all supported platforms:

```sh
./build.sh
```

Build for a specific target:

```sh
./build.sh mac
./build.sh linux
./build.sh win
```

Binaries are output to the `build/` directory.

### Downloading cloudflared binaries

Before building, download the latest cloudflared binaries:

```sh
./download-cloudflared.sh
```

This fetches the latest release from GitHub and places the binaries in `src/bin-cloudflared/`.

## Supported platforms

| Platform       | Architecture |
|----------------|--------------|
| macOS          | ARM64        |
| Linux          | x86_64       |
| Windows        | x86_64       |

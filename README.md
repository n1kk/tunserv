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

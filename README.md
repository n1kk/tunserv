# tunserv

A single-binary CLI tool that serves a local directory over a [Cloudflare Quick Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/). It embeds the `cloudflared` binary, extracts it at runtime, starts a local file server, and connects it to a public Cloudflare tunnel — no installation of cloudflared required.

## Usage

```
tunserv <directory> [-- cloudflared args...]
```

### Basic

Serve the current directory:

```sh
tunserv .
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

### Basic authentication

Protect the served directory with basic auth using `--auth`:

```sh
tunserv --auth user:password ./public
```

Visitors will be prompted for credentials before accessing any files.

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

Build for your current platform:

```sh
./build.sh
```

Build for all supported platforms (darwin/arm64, linux/amd64, windows/amd64):

```sh
./build-all.sh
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

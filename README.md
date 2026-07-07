# serv

A single-binary CLI tool that serves a local directory over a [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/). It starts a local file server and connects it to a public Cloudflare tunnel giving you an instant public secure URL for your project from anywhere, as long as you have internet connection.

By default it will use [Cloudflare Quick Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/) giving you a random URL like `https://some-random-words.trycloudflare.com` but it can be configured to use a token to connect to your tunnel on your domain.

## Usage

```
serv [options] [directory|url] [-- cloudflared args...]
```

### Basic

```sh
# Serve current directory
serv

# Serve a specific folder
serv ./public

# Start a Cloudflare tunnel to share publicly
serv -t ./my-project

# Serve with directory listing enabled
serv ./files --list

# Protect access with basic auth
serv ./my-project --auth user:password

# Serve your app with a proxy to your API on /api subpath
serv ./dist --proxy /api=localhost:3000
```

### Proxy mode

If the first argument looks like a URL or `host:port`, serv runs as a reverse proxy instead of a file server:

```sh
# Proxy to a local dev server
serv localhost:5173

# With explicit protocol
serv http://localhost:3000

# Proxy and share over tunnel
serv localhost:5173 -t
```

### Directory listing features

When `--list` is enabled:

- **Folder download** - click the download button to stream a folder as a zip archive, with resume support
- **Folder sizes** - click a folder's size to compute its total size and file count (results are cached with LRU eviction)
- **Symlinks toggle** - toggle to follow symlinks when calculating sizes and display symlink targets in listings
- **TypeScript transform** - `.ts` files are automatically bundled and served as JavaScript via esbuild
- **File watching** - file system changes automatically invalidate cached folder sizes

### Options

| Flag                     | Description                                                                         |
| ------------------------ | ----------------------------------------------------------------------------------- |
| `--tunnel`, `-t`         | Start a Cloudflare tunnel (quick tunnel by default, configure with args after `--`) |
| `--auth <user:password>` | Protect the server with basic authentication                                        |
| `--port`, `-p <port>`    | Set a specific port (default: random free port)                                     |
| `--host`, `-h <addr>`    | Bind to a specific interface (default: `127.0.0.1`)                                 |
| `--list`, `-l`           | Enable directory listing                                                            |
| `--quiet`, `-q`          | Suppress server access logs                                                         |
| `--proxy`, `-x </path=addr>` | Reverse proxy a subpath to a backend (repeatable)                               |

### Passing arguments to cloudflared

Any arguments after `--` are forwarded directly to the `cloudflared tunnel` command:

```sh
serv ./public -t -- --protocol http2
```

```sh
serv ./public -t -- --edge-ip-version 4
```

#### Using a named tunnel with a token

```sh
serv ./public -t -- --token <TUNNEL_TOKEN>
```

You can combine multiple cloudflared arguments:

```sh
serv ./public -t -- --token <TUNNEL_TOKEN> --protocol http2 --edge-ip-version 4
```

## Building

Run `./download-cloudflared.sh` before building to get latest `cloudflared` binaries.

```sh
./build.sh [target] [mode]
# target: mac, linux, win, all. Default: current platform
# mode: debug, release. Default: debug

# Build debug for current OS
./build.sh

# Build release binaries for all platforms
./build.sh all release

# Symlink the built binary to ~/.local/bin for easy access
./build.sh symlink
```

In debug mode, templates are loaded from disk on every request for live editing. In release mode, templates are embedded in the binary and cached.

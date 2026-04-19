# tunserv

A single-binary CLI tool that serves a local directory over a [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/). It starts a local file server and connects it to a public Cloudflare tunnel giving you an instant public secure URL for your project from anywhere, as long as you have internet connection.

By default it will use [Cloudflare Quick Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/) giving you a random URL like `https://some-random-words.trycloudflare.com` but it can be configured to use a token to connect to your tunnel on your domain.

## Usage

```
tunserv [options] [directory] [-- cloudflared args...]
```

### Basic

```sh
# Serve your project in current directory
tunserv
# Serve a specific folder
tunserv ./public
# Serve folder of files with directory listing enabled
tunserv ./files --list
# Protect access with basic auth
tunserv ./my-project --auth user:password
# Serve your app with a proxy to your API on /api subpath
tunserv ./dist --proxy /api=localhost:3000
```

It will print the public tunnel URL once it's ready:

Directory listing has folder download mode that packs the content of the folder into a zip archive and streams it into the browser download.

```
Serving /path/to/public on http://127.0.0.1:54321
Starting tunnel...

  Tunnel URL: https://some-random-words.trycloudflare.com
```

### Options

| Flag                      | Description                                         |
| ------------------------- | --------------------------------------------------- |
| `--auth <user:password>`  | Protect the server with basic authentication        |
| `--port <port>`           | Set a specific port (default: random free port)     |
| `--host <addr>`           | Bind to a specific interface (default: `127.0.0.1`) |
| `--list`                  | Enable directory listing                            |
| `--quiet`                 | Suppress server access logs                         |
| `--no-tunnel`             | Skip tunnel and only start the local server         |
| `--proxy </path=addr>`    | Reverse proxy a subpath to a backend (repeatable)   |
| `--list-template <file>`  | Use a custom directory listing page template        |
| `--error-template <file>` | Use a custom error page template                    |

If you want to modify listing/error templates you can export current ones with this command: `tunserv export-templates [directory]`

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

Run `./download-cloudflared.sh` before building to get latest `cloudflared` binaries.

```sh
./build.sh [target] [mode]
# target: all, mac, linux, win. Default: detects current platform
# mode: debug, release. Default: debug

# Build debug for current OS
./build.sh
# Build release binaries for all platforms
./build.sh all release
```

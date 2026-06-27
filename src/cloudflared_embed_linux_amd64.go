//go:build linux && amd64

package main

import _ "embed"

//go:embed bin-cloudflared/cloudflared-linux-amd64
var cloudflaredBin []byte

const cloudflaredName = "cloudflared"

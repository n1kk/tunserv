//go:build darwin && arm64

package main

import _ "embed"

//go:embed bin-cloudflared/cloudflared-darwin-arm64
var cloudflaredBin []byte

const cloudflaredName = "cloudflared"

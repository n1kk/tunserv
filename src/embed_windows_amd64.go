//go:build windows && amd64

package main

import _ "embed"

//go:embed bin-cloudflared/cloudflared-windows-amd64.exe
var cloudflaredBin []byte

const cloudflaredName = "cloudflared.exe"

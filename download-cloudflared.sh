#!/usr/bin/env bash
set -euo pipefail

DEST="src/cloudflared-bin"
REPO="https://github.com/cloudflare/cloudflared"

# Resolve latest release URL from redirect
LATEST_URL=$(curl -sI "$REPO/releases/latest" | grep -i '^location:' | tr -d '\r' | awk '{print $2}')
TAG=$(basename "$LATEST_URL")
BASE="$REPO/releases/download/$TAG"

echo "Downloading cloudflared $TAG ..."
mkdir -p "$DEST"

# Linux amd64
echo "  linux-amd64"
curl -sL "$BASE/cloudflared-linux-amd64" -o "$DEST/cloudflared-linux-amd64"
chmod +x "$DEST/cloudflared-linux-amd64"

# Windows amd64
echo "  windows-amd64"
curl -sL "$BASE/cloudflared-windows-amd64.exe" -o "$DEST/cloudflared-windows-amd64.exe"

# Darwin arm64 (comes as .tgz)
echo "  darwin-arm64"
curl -sL "$BASE/cloudflared-darwin-arm64.tgz" -o "$DEST/cloudflared-darwin-arm64.tgz"
tar -xzf "$DEST/cloudflared-darwin-arm64.tgz" -C "$DEST"
rm "$DEST/cloudflared-darwin-arm64.tgz"
mv "$DEST/cloudflared" "$DEST/cloudflared-darwin-arm64"
chmod +x "$DEST/cloudflared-darwin-arm64"

echo "Done. Binaries saved to $DEST/"

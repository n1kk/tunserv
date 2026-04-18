#!/usr/bin/env bash
set -euo pipefail

OUT="build"
mkdir -p "$OUT"

GOOS=$(go env GOOS)
GOARCH=$(go env GOARCH)

EXT=""
if [ "$GOOS" = "windows" ]; then
  EXT=".exe"
fi

TARGET="tunserv-${GOOS}-${GOARCH}${EXT}"

echo "Building $TARGET ..."
GOOS="$GOOS" GOARCH="$GOARCH" go build -o "$OUT/$TARGET" ./src

echo "Done: $OUT/$TARGET"

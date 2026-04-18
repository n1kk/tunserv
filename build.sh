#!/usr/bin/env bash
set -euo pipefail

GOOS=$(go env GOOS)
GOARCH=$(go env GOARCH)

EXT=""
if [ "$GOOS" = "windows" ]; then
  EXT=".exe"
fi

DIR="build/${GOOS}-${GOARCH}"
mkdir -p "$DIR"

echo "Building ${GOOS}-${GOARCH} ..."
GOOS="$GOOS" GOARCH="$GOARCH" go build -o "$DIR/tunserv${EXT}" ./src

echo "Done: $DIR/tunserv${EXT}"

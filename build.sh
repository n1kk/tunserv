#!/usr/bin/env bash
set -euo pipefail

OUT="build"
mkdir -p "$OUT"

resolve_target() {
  case "$1" in
    mac)   echo "darwin arm64" ;;
    linux) echo "linux amd64" ;;
    win)   echo "windows amd64" ;;
    *)     echo ""; return 1 ;;
  esac
}

build_target() {
  local OS="$1"
  local ARCH="$2"
  local EXT=""
  if [ "$OS" = "windows" ]; then
    EXT=".exe"
  fi

  local TARGET="tunserv-${OS}-${ARCH}${EXT}"
  echo "Building $TARGET ..."
  GOOS="$OS" GOARCH="$ARCH" go build -o "$OUT/$TARGET" ./src
}

TARGET="${1:-all}"
ALL=(mac linux win)

if [ "$TARGET" = "all" ]; then
  for t in "${ALL[@]}"; do
    build_target $(resolve_target "$t")
  done
else
  resolved=$(resolve_target "$TARGET") || {
    echo "Unknown target: $TARGET"
    echo "Available targets: ${ALL[*]} all"
    exit 1
  }
  build_target $resolved
fi

echo "Done."
ls -lh "$OUT/"

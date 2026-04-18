#!/usr/bin/env bash
set -euo pipefail

OUT="build"
mkdir -p "$OUT"

TARGETS=(
  "darwin arm64"
  "linux amd64"
  "windows amd64"
)

for entry in "${TARGETS[@]}"; do
  OS=$(echo "$entry" | cut -d' ' -f1)
  ARCH=$(echo "$entry" | cut -d' ' -f2)

  EXT=""
  if [ "$OS" = "windows" ]; then
    EXT=".exe"
  fi

  TARGET="tunserv-${OS}-${ARCH}${EXT}"
  echo "Building $TARGET ..."
  GOOS="$OS" GOARCH="$ARCH" go build -o "$OUT/$TARGET" ./src
done

echo "Done. Binaries in $OUT/"
ls -lh "$OUT/"

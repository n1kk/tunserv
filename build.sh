#!/usr/bin/env bash
set -euo pipefail

OUT="build"
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo "dev")}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")"
mkdir -p "$OUT"

TARGETS=(mac linux win)

resolve_target() {
  case "$1" in
    mac)   echo "darwin arm64" ;;
    linux) echo "linux amd64" ;;
    win)   echo "windows amd64" ;;
    all)  echo "all" ;;
    *)     return 1 ;;
  esac
}

current_target() {
  echo "$(go env GOOS) $(go env GOARCH)"
}

build_target() {
  local OS="$1"
  local ARCH="$2"
  local EXT=""
  if [ "$OS" = "windows" ]; then
    EXT=".exe"
  fi

  local TARGET="tunserv-${OS}-${ARCH}${EXT}"
  echo "Building $TARGET ($MODE) ..."
  GOOS="$OS" GOARCH="$ARCH" go build "${BUILD_ARGS[@]}" -o "$OUT/$TARGET" ./src
}

# Args
TARGET_ARG="${1:-}"
MODE="${2:-debug}"

# Build mode
case "$MODE" in
  debug)
    BUILD_ARGS=(-gcflags "all=-N -l" -ldflags "-X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildMode=debug")
    ;;
  release)
    BUILD_ARGS=(-ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildMode=release")
    ;;
  *)
    echo "Unknown mode: $MODE"
    echo "Usage: ./build.sh [mac|linux|win|all] [debug|release]"
    exit 1
    ;;
esac

# Target
case "$TARGET_ARG" in
  symlink)
    read -r OS ARCH <<< "$(current_target)"
    BIN="tunserv-${OS}-${ARCH}"
    SRC="$(cd "$OUT" && pwd)/$BIN"
    DEST="$HOME/.local/bin/tunserv"
    mkdir -p "$HOME/.local/bin"
    if [ ! -f "$SRC" ]; then
      echo "Binary not found: $SRC"
      echo "Run ./build.sh first"
      exit 1
    fi
    echo "Linking $DEST -> $SRC"
    ln -sf "$SRC" "$DEST"
    echo "Done."
    ;;
  "")
    build_target $(current_target)
    echo "Done."
    ls -lh "$OUT/"
    ;;
  all)
    for t in "${TARGETS[@]}"; do
      build_target $(resolve_target "$t")
    done
    echo "Done."
    ls -lh "$OUT/"
    ;;
  *)
    resolved=$(resolve_target "$TARGET_ARG") || {
      echo "Unknown target: $TARGET_ARG"
      echo "Usage: ./build.sh [mac|linux|win|all|symlink] [debug|release]"
      exit 1
    }
    build_target $resolved
    echo "Done."
    ls -lh "$OUT/"
    ;;
esac

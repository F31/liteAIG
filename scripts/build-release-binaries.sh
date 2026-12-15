#!/usr/bin/env bash
# Cross-compile self-contained liteaig binaries for Linux, macOS, and Windows.
# Usage: scripts/build-release-binaries.sh <version> [output-dir]
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
VERSION="${1:?usage: $0 <version> [output-dir]}"
OUT_DIR="${2:-$ROOT/dist/release}"
case "$OUT_DIR" in
  /*) ;;
  *) OUT_DIR="$ROOT/$OUT_DIR" ;;
esac

# The Console is embedded with //go:embed and its dist directory is untracked.
bash "$ROOT/scripts/build-console.sh"

mkdir -p "$OUT_DIR"
rm -f "$OUT_DIR"/liteaig-"$VERSION"-* "$OUT_DIR/SHA256SUMS"

TMP_DIR="$(mktemp -d)"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  goos="${target%/*}"
  goarch="${target#*/}"
  binary="liteaig"
  if [ "$goos" = "windows" ]; then
    binary="liteaig.exe"
  fi
  echo "== build $target =="
  (cd "$ROOT" && CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" \
    -o "$TMP_DIR/$binary" ./cmd/liteaig)
  if [ "$target" = "linux/amd64" ]; then
    "$TMP_DIR/$binary" --version | grep -q "liteaig $VERSION"
  fi

  base="liteaig-${VERSION}-${goos}-${goarch}"
  if [ "$goos" = "windows" ]; then
    (cd "$TMP_DIR" && zip -q "$OUT_DIR/${base}.zip" "$binary")
  else
    tar -C "$TMP_DIR" -czf "$OUT_DIR/${base}.tar.gz" "$binary"
  fi
  rm -f "$TMP_DIR/$binary"
done

(cd "$OUT_DIR" && sha256sum liteaig-"$VERSION"-* > SHA256SUMS)
echo "release binaries written to $OUT_DIR"
ls -lh "$OUT_DIR"

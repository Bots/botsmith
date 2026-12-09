#!/usr/bin/env sh
# Installs the latest (or a pinned) botsmith release binary for this
# machine's OS/arch. No sudo, no package manager -- just a single
# binary dropped into a directory on PATH.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Bots/botsmith/main/install.sh | sh
#
# Override the install location or version:
#   BOTSMITH_INSTALL_DIR=/usr/local/bin BOTSMITH_VERSION=v0.1.0 sh install.sh
set -eu

REPO="Bots/botsmith"
INSTALL_DIR="${BOTSMITH_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${BOTSMITH_VERSION:-latest}"

os="$(uname -s)"
arch="$(uname -m)"

case "$os" in
  Linux) goos=linux ;;
  Darwin) goos=darwin ;;
  *)
    echo "botsmith: unsupported OS: $os (only Linux and macOS are supported by this script;" >&2
    echo "Windows users should download botsmith-windows-amd64.exe directly from" >&2
    echo "https://github.com/$REPO/releases)" >&2
    exit 1
    ;;
esac

case "$arch" in
  x86_64|amd64) goarch=amd64 ;;
  aarch64|arm64) goarch=arm64 ;;
  *)
    echo "botsmith: unsupported architecture: $arch" >&2
    exit 1
    ;;
esac

asset="botsmith-${goos}-${goarch}"
if [ "$VERSION" = "latest" ]; then
  url="https://github.com/${REPO}/releases/latest/download/${asset}"
else
  url="https://github.com/${REPO}/releases/download/${VERSION}/${asset}"
fi

mkdir -p "$INSTALL_DIR"
tmpfile="$(mktemp)"
trap 'rm -f "$tmpfile"' EXIT

echo "botsmith: downloading $url"
if ! curl -fsSL "$url" -o "$tmpfile"; then
  echo "botsmith: download failed. Check that a release exists at" >&2
  echo "https://github.com/${REPO}/releases" >&2
  exit 1
fi

chmod +x "$tmpfile"
mv "$tmpfile" "${INSTALL_DIR}/botsmith"

echo "botsmith: installed to ${INSTALL_DIR}/botsmith"

case ":${PATH:-}:" in
  *":${INSTALL_DIR}:"*)
    echo "botsmith: ${INSTALL_DIR} is already on PATH. Run: botsmith --help"
    ;;
  *)
    echo "botsmith: ${INSTALL_DIR} is not on your PATH. Add this to your shell profile:"
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac

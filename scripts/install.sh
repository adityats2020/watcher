#!/usr/bin/env sh
set -eu

REPO="adityats2020/watcher"
INSTALL_DIR="${WATCHER_INSTALL_DIR:-$HOME/.local/bin}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$OS" in
  darwin) OS="darwin" ;;
  linux)  OS="linux" ;;
  *)
    echo "Unsupported OS: $OS (download manually from https://github.com/$REPO/releases)"
    exit 1
    ;;
esac

case "$ARCH" in
  x86_64|amd64)  ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH"
    exit 1
    ;;
esac

TAG="${WATCHER_VERSION:-}"
if [ -z "$TAG" ]; then
  TAG="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name":' | head -n 1 | sed -E 's/.*"([^"]+)".*/\1/')"
fi

if [ -z "$TAG" ]; then
  echo "Could not resolve latest release tag. Set WATCHER_VERSION=v0.1.0 or install via 'go install github.com/$REPO/cmd/watcher@latest'."
  exit 1
fi

ARCHIVE="watcher-${TAG}-${OS}-${ARCH}.tar.gz"
URL="https://github.com/$REPO/releases/download/${TAG}/${ARCHIVE}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Downloading Watcher ${TAG} (${OS}/${ARCH})..."
curl -fsSL "$URL" -o "$TMP_DIR/$ARCHIVE"
tar -xzf "$TMP_DIR/$ARCHIVE" -C "$TMP_DIR"

mkdir -p "$INSTALL_DIR"
mv "$TMP_DIR/watcher" "$INSTALL_DIR/watcher"
chmod +x "$INSTALL_DIR/watcher"

echo "Installed watcher to $INSTALL_DIR/watcher"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "Add to PATH: export PATH=\"$INSTALL_DIR:\$PATH\"" ;;
esac
echo "Try it safely now: watcher demo"

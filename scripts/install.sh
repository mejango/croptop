#!/bin/sh
# Installs the latest croptop release for macOS or Linux.
#   curl -fsSL https://crop.top/install.sh | sh
set -eu
REPO=mejango/croptop
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in x86_64|amd64) ARCH=amd64 ;; arm64|aarch64) ARCH=arm64 ;; *) echo "unsupported architecture: $ARCH" >&2; exit 1 ;; esac
case "$OS" in darwin|linux) ;; *) echo "this script is for macOS and Linux; on Windows use install.ps1" >&2; exit 1 ;; esac
TAG='@TAG@'
case "${OS}_${ARCH}" in
  darwin_arm64) WANT='@darwin_arm64@' ;;
  darwin_amd64) WANT='@darwin_amd64@' ;;
  linux_arm64) WANT='@linux_arm64@' ;;
  linux_amd64) WANT='@linux_amd64@' ;;
esac
[ "${#WANT}" = 64 ] || { echo "Use the verified installer at https://crop.top/install.sh" >&2; exit 1; }
VER=${TAG#v}
FILE="croptop_${VER}_${OS}_${ARCH}.tar.gz"
DEST=${CROPTOP_INSTALL_DIR:-/usr/local/bin}
[ -w "$DEST" ] || [ -n "${CROPTOP_INSTALL_DIR:-}" ] || DEST="$HOME/.local/bin"
mkdir -p "$DEST"
TMP=$(mktemp -d)
trap 'rm -f "$TMP/croptop" "$TMP/$FILE"; rmdir "$TMP"' EXIT
echo "downloading croptop $VER for $OS/$ARCH"
curl --proto "=https" -fsSL "https://github.com/$REPO/releases/download/$TAG/$FILE" -o "$TMP/$FILE"
if command -v sha256sum >/dev/null 2>&1; then SUM=$(sha256sum "$TMP/$FILE" | cut -d' ' -f1); else SUM=$(shasum -a 256 "$TMP/$FILE" | cut -d' ' -f1); fi
[ "$SUM" = "$WANT" ] || { echo "checksum mismatch" >&2; exit 1; }
tar -xzf "$TMP/$FILE" -C "$TMP" croptop
install -m 755 "$TMP/croptop" "$DEST/croptop"
echo "installed $DEST/croptop"
case ":$PATH:" in *":$DEST:"*) ;; *) echo "add $DEST to your PATH, then" ;; esac
echo "run: croptop"

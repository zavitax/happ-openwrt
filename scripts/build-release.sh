#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
ARCH="${1:-arm64}"
VERSION="${VERSION:-dev}"
case "$ARCH" in arm64|amd64) ;; *) echo "Use arm64 or amd64" >&2; exit 1 ;; esac
DEST="dist/happ-openwrt-linux-$ARCH"
mkdir -p "$DEST/root/usr/bin"
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o "$DEST/root/usr/bin/happ-proxy" ./cmd/happ-proxy
cp -R openwrt/happ-proxy/files/. "$DEST/root/"
cp -R openwrt/luci-app-happ-proxy/root/. "$DEST/root/"
mkdir -p "$DEST/root/www"
cp -R openwrt/luci-app-happ-proxy/htdocs/. "$DEST/root/www/"
cp scripts/install.sh scripts/install-hpwnr.sh "$DEST/"
cp README.md "$DEST/"
chmod 755 "$DEST/root/usr/bin/happ-proxy" "$DEST/root/etc/init.d/happ-proxy" "$DEST/root/usr/libexec/rpcd/happ-proxy" "$DEST/root/etc/uci-defaults/90-happ-proxy" "$DEST/"*.sh
tar -czf "$DEST.tar.gz" -C dist "$(basename "$DEST")"
echo "$DEST.tar.gz"

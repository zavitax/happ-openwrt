#!/bin/sh
set -eu
VERSION=v1.0.3
DEST="${1:-/usr/bin/hpwnr}"
case "${HPWNR_ARCH:-$(uname -m)}" in
	aarch64|arm64)
		ASSET=hpwnr-linux-arm64
		HASH=70690e11184ab89ac117d5d1a11b40206c7ce633bff32860c18112f1a1dfcf06
		;;
	x86_64|amd64)
		ASSET=hpwnr-linux-x86_64
		HASH=57e448bf9d2a3e6db09378943770f85006b0efb41ef7581e14f17e4eaf331486
		;;
	armv7l|armv7)
		ASSET=hpwnr-linux-armv7
		HASH=eef71dba3c74396d38e778bc2df6a5216e25d25fc5ebe13ad129b59e965dc1c3
		;;
	*) echo "Supported targets: aarch64, x86_64 and ARMv7 with hardware floating point" >&2; exit 1 ;;
esac
WORK="$(mktemp -d "${TMPDIR:-/tmp}/happ-hpwnr.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fLsS --connect-timeout 15 --max-time 120 --retry 2 "$1" -o "$2"
	elif command -v uclient-fetch >/dev/null 2>&1; then
		uclient-fetch -q -T 120 -O "$2" "$1"
	else
		wget -q -T 120 -O "$2" "$1"
	fi
}
BASE="https://github.com/Omegaplexx/hpwnr/releases/download/$VERSION"
download "$BASE/$ASSET" "$WORK/$ASSET"
(cd "$WORK" && printf '%s  %s\n' "$HASH" "$ASSET" | sha256sum -c -)
mkdir -p "$(dirname "$DEST")"
cp "$WORK/$ASSET" "$DEST.new"
chmod 755 "$DEST.new"
mv -f "$DEST.new" "$DEST"
echo "Installed hpwnr $VERSION ($ASSET)"

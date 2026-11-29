#!/bin/sh
set -eu
VERSION=v1.0.3
DEST="${1:-/usr/bin/hpwnr}"
architecture="${HPWNR_ARCH:-}"
if [ -z "$architecture" ] && [ -r /etc/openwrt_release ]; then
	architecture="$(. /etc/openwrt_release; printf '%s' "${DISTRIB_ARCH:-}")"
fi
case "${architecture:-$(uname -m)}" in
	aarch64|aarch64_*|arm64)
		ASSET=hpwnr-linux-arm64
		HASH=70690e11184ab89ac117d5d1a11b40206c7ce633bff32860c18112f1a1dfcf06
		;;
	x86_64|amd64)
		ASSET=hpwnr-linux-x86_64
		HASH=57e448bf9d2a3e6db09378943770f85006b0efb41ef7581e14f17e4eaf331486
		;;
	i386_pentium4|i686)
		ASSET=hpwnr-linux-x86
		HASH=300c66a6186c7bd07109aa1a21a8f80cf2dcd7ebb50e0e35297a4d1a0f3bc356
		;;
	armv7l|armv7|arm_cortex-a7_neon-vfpv4|arm_cortex-a15_neon-vfpv4|arm_cortex-a9_vfpv3-d16)
		ASSET=hpwnr-linux-armv7
		HASH=eef71dba3c74396d38e778bc2df6a5216e25d25fc5ebe13ad129b59e965dc1c3
		;;
	arm_xscale|armv5*|arm_arm1176jzf-s_vfp|armv6*)
		# This full, statically linked ARMv5 binary also runs on ARMv6.
		ASSET=hpwnr-linux-armv5
		HASH=de71f191bb8aedf6030a94d052cbc88dac2ab316d5148415a2f8196cdf755211
		;;
	mips_24kc|mipsel_24kc|mips|mipsel)
		echo "No upstream hpwnr binary for this target. Build it on Linux using the SDK instructions in the happ-openwrt README, then copy it to $DEST." >&2
		exit 1
		;;
	riscv64|riscv64_generic|riscv64_riscv64)
		ASSET=hpwnr-linux-riscv64
		HASH=5d3c33d7dc9d73087de158bdaca84937f31ff7ce845139065db1a577c8693c5c
		;;
	*) echo "No supported full hpwnr build for ${architecture:-$(uname -m)}" >&2; exit 1 ;;
esac
WORK="$(mktemp -d "${TMPDIR:-/tmp}/happ-hpwnr.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fLsS --connect-timeout 15 --max-time 120 --retry 2 --retry-all-errors "$1" -o "$2"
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

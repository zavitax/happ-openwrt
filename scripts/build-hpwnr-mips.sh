#!/bin/sh
# Build the full upstream helper against an extracted OpenWrt MIPS SDK.
set -eu
[ "$#" -eq 3 ] || {
	echo "Usage: $0 SDK_DIR mips_24kc|mipsel_24kc OUTPUT_BINARY" >&2
	exit 2
}
sdk="$(realpath "$1")"
arch="$2"
case "$arch" in
	mips_24kc) family=mips ;;
	mipsel_24kc) family=mipsel ;;
	*) echo "Unsupported MIPS package architecture: $arch" >&2; exit 2 ;;
esac
output="$(realpath -m "$3")"
rust_toolchain=nightly-2026-11-12
target="$family-unknown-linux-musl"
target_env="$(printf '%s' "$target" | tr - _)"
target_upper="$(printf '%s' "$target_env" | tr '[:lower:]' '[:upper:]')"

set -- "$sdk"/staging_dir/toolchain-*/bin/"$family"-openwrt-linux-musl-gcc
[ "$#" -eq 1 ] && [ -x "$1" ] || {
	echo "No unique matching $family OpenWrt compiler found in $sdk" >&2
	exit 1
}
cc=$1
export PATH="$(dirname "$cc"):$PATH"
export STAGING_DIR="${STAGING_DIR:-$sdk/staging_dir}"

work="$(mktemp -d "${SDK_WORK_PARENT:-$(dirname "$output")}/hpwnr-build.XXXXXX")"
trap 'rm -rf "$work"' EXIT
archive="$work/source.tar.gz"
if [ -n "${HPWNR_SOURCE_ARCHIVE:-}" ]; then
	cp "$HPWNR_SOURCE_ARCHIVE" "$archive"
else
	curl --proto '=https' --proto-redir '=https' -fLsS --retry 3 --retry-all-errors --connect-timeout 20 --max-time 120 \
		https://codeload.github.com/Omegaplexx/hpwnr/tar.gz/refs/tags/v1.0.3 -o "$archive"
fi
printf '%s  %s\n' b06f6f94a80fcc5bff1c0eb08f3fb6501c63bccb8dc9ea063ff258a214168e0b "$archive" | sha256sum -c -
mkdir "$work/source"
tar -xzf "$archive" --strip-components=1 -C "$work/source"
cd "$work/source"

# Use the SDK's musl startup files, loader and libraries, rather than a host
# musl or glibc. Match the soft-float MIPS32r2/O32 ABI of these OpenWrt targets.
env \
	"CARGO_TARGET_${target_upper}_LINKER=$cc" \
	"CARGO_TARGET_${target_upper}_RUSTFLAGS=-C target-cpu=mips32r2 -C target-feature=-crt-static -C link-self-contained=no" \
	"CC_${target_env}=$cc" \
	"AR_${target_env}=${cc%-gcc}-ar" \
	"CFLAGS_${target_env}=-mabi=32 -march=mips32r2 -msoft-float -mno-mips16" \
	cargo "+$rust_toolchain" build --locked --release --bin hpwnr --target "$target" \
		-Z build-std=std,panic_abort
install -m 0755 "target/$target/release/hpwnr" "$output"
echo "Full helper built for $arch: $output"

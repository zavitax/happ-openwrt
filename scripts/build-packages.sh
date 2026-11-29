#!/bin/sh
# Usage: build-packages.sh OPENWRT_VERSION TARGET/SUBTARGET PACKAGE_ARCH apk|ipk
set -eu

[ "$#" -eq 4 ] || { echo "Usage: $0 OPENWRT_VERSION TARGET/SUBTARGET PACKAGE_ARCH apk|ipk" >&2; exit 2; }
release=$1
target=$2
arch=$3
extension=$4
case "$extension" in apk|ipk) ;; *) exit 2 ;; esac
version=${HAPP_VERSION:-0.2.1}
printf '%s\n' "$version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' ||
	{ echo "HAPP_VERSION must be a numeric version such as 1.2.3" >&2; exit 2; }
export HAPP_VERSION="$version"
export HAPP_SOURCE_DIR
HAPP_SOURCE_DIR="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)"
out="$HAPP_SOURCE_DIR/dist/openwrt-$release-$arch-$version"
helper_output="${HAPP_HELPER_OUTPUT:-}"
if [ -n "$helper_output" ]; then
	case "$arch" in mips_24kc|mipsel_24kc) ;; *) echo "HAPP_HELPER_OUTPUT applies only to MIPS builds" >&2; exit 2 ;; esac
	helper_output="$(realpath -m "$helper_output")"
	mkdir -p "$(dirname "$helper_output")"
fi
mkdir -p "$HAPP_SOURCE_DIR/temp" "$out"
work="$(mktemp -d "${SDK_WORK_PARENT:-$HAPP_SOURCE_DIR/temp}/sdk.XXXXXX")"
trap 'rm -rf "$work"' EXIT
cd "$work"
base="https://downloads.openwrt.org/releases/$release/targets/$target"
fetch() { curl --proto '=https' --proto-redir '=https' -fLsS --retry 3 --retry-all-errors --connect-timeout 20 --max-time 240 "$@"; }
fetch "$base/sha256sums" -o checksums
sdk_prefix="*openwrt-sdk-$release-$(printf '%s' "$target" | tr / -)_"
awk -v prefix="$sdk_prefix" 'index($2, prefix) == 1 && $2 ~ /Linux-x86_64\.tar\.(zst|xz)$/ {print}' checksums > sdk.sha256
[ "$(wc -l < sdk.sha256)" -eq 1 ] || { echo "Could not identify a unique SDK for $release/$target" >&2; exit 1; }
archive="$(awk '{sub(/^\*/, "", $2); print $2}' sdk.sha256)"
if [ -n "${SDK_CACHE_DIR:-}" ] && [ -f "$SDK_CACHE_DIR/$archive" ]; then
	ln -s "$(realpath "$SDK_CACHE_DIR/$archive")" "$archive"
else
	fetch "$base/$archive" -o "$archive"
fi
sha256sum -c sdk.sha256
mkdir sdk
tar --strip-components=1 -xf "$archive" -C sdk
cd sdk

# The SDK supplies base-package metadata and binary packaging tools. No feeds
# or target dependency builds are needed: dependencies are resolved on install.
mkdir -p package/happ-openwrt
cp -R "$HAPP_SOURCE_DIR/openwrt/happ-proxy" "$HAPP_SOURCE_DIR/openwrt/luci-app-happ-proxy" package/happ-openwrt/
printf '%s\n' 'CONFIG_PACKAGE_happ-proxy=m' 'CONFIG_PACKAGE_luci-app-happ-proxy=m' >> .config
make defconfig
grep -qx 'CONFIG_PACKAGE_happ-proxy=m' .config
grep -qx 'CONFIG_PACKAGE_luci-app-happ-proxy=m' .config
grep -Fx "CONFIG_TARGET_ARCH_PACKAGES=\"$arch\"" .config
for package in happ-proxy luci-app-happ-proxy; do
	echo "Building $package for $release/$arch"
	make -j2 "package/happ-openwrt/$package/compile" V=s > "$work/$package.log" 2>&1 ||
		{ tail -n 80 "$work/$package.log" >&2; exit 1; }
done

for package in happ-proxy luci-app-happ-proxy; do
	pkg_arch=$arch
	[ "$package" != luci-app-happ-proxy ] || pkg_arch=all
	case "$extension" in
		apk) filename="$package-$version-r1.apk" ;;
		ipk) filename="${package}_${version}-r1_${pkg_arch}.ipk" ;;
	esac
	src="$(find bin -type f -name "$filename")"
	[ -f "$src" ] || { echo "SDK did not produce $filename" >&2; exit 1; }
	cp "$src" "$out/"
done
helper=
case "$arch" in
	mips_24kc|mipsel_24kc)
		if [ "${HAPP_ARCH_SMOKE:-0}" = 1 ] || [ -n "$helper_output" ]; then
			helper="$work/hpwnr"
			sh "$HAPP_SOURCE_DIR/scripts/build-hpwnr-mips.sh" "$PWD" "$arch" "$helper"
		fi
		;;
esac
if [ "${HAPP_ARCH_SMOKE:-0}" = 1 ]; then
	daemon="$(find staging_dir/target-* -path '*/usr/bin/happ-proxy' -type f)"
	[ -x "$daemon" ] || { echo "Could not find the staged daemon" >&2; exit 1; }
	sysroot=
	case "$arch" in
		riscv64_*) sysroot="$(find "$PWD"/staging_dir/toolchain-* -path '*/lib/ld-musl-riscv64.so.1' -print | sed 's|/lib/ld-musl-riscv64\.so\.1$||')" ;;
		mips_24kc|mipsel_24kc)
			loader="$(find "$PWD"/staging_dir/toolchain-* -path '*/lib/ld-musl-mips*.so.1' -print)"
			[ -r "$loader" ] || { echo "Could not find the SDK's MIPS musl loader" >&2; exit 1; }
			sysroot="$(dirname "$(dirname "$loader")")"
			;;
	esac
	sh "$HAPP_SOURCE_DIR/scripts/smoke-test-architecture.sh" "$arch" "$PWD/$daemon" "$sysroot" "$helper"
fi
if [ -n "$helper_output" ]; then
	install -m 0755 "$helper" "$helper_output"
	echo "Helper for personal installation: $helper_output"
fi
( cd "$out" && sha256sum *."$extension" > SHA256SUMS.txt )
echo "Packages: $out"

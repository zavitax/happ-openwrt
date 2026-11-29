#!/bin/sh
# Run the SDK's staged daemon and the pinned helper against a mock provider.
set -eu
cd "$(dirname "$0")/.."
daemon="${2:?path to the SDK-built daemon required}"
sysroot="${3:-}"
helper="${4:-}"
qemu=
cpu=
case "${1:-}" in
	arm_xscale) emu=qemu-arm; cpu=pxa270 ;;
	arm_arm1176jzf-s_vfp) emu=qemu-arm; cpu=arm1176 ;;
	arm_cortex-a9_vfpv3-d16) emu=qemu-arm; cpu=cortex-a9 ;;
	i386_pentium4) emu= ;; # Linux x86-64 can run this natively with IA32 support.
	mips_24kc|mipsel_24kc)
		case "$1" in mips_24kc) emu=qemu-mips ;; *) emu=qemu-mipsel ;; esac
		cpu=24Kc
		[ -x "$helper" ] || { echo "MIPS smoke test requires a locally built hpwnr" >&2; exit 2; }
		;;
	riscv64_generic|riscv64_riscv64)
		emu=qemu-riscv64
		[ -r "$sysroot/lib/ld-musl-riscv64.so.1" ] || {
			echo "RISC-V smoke test requires the OpenWrt SDK's musl sysroot" >&2
			exit 2
		}
		;;
	*) echo "Unknown emulated smoke-test architecture: ${1:-}" >&2; exit 2 ;;
esac

[ -z "$emu" ] || qemu="$(command -v "$emu" || command -v "$emu-static")"
mkdir -p temp
work="$(mktemp -d "$(pwd)/temp/arch-smoke.XXXXXX")"
trap 'rm -rf "$work"' EXIT
cp "$daemon" "$work/happ-proxy.bin"
chmod 755 "$work/happ-proxy.bin"
if [ -n "$helper" ]; then
	cp "$helper" "$work/hpwnr.bin"
	chmod 755 "$work/hpwnr.bin"
else
	HPWNR_ARCH="$1" sh scripts/install-hpwnr.sh "$work/hpwnr.bin"
fi

for program in happ-proxy hpwnr; do
	{
		echo '#!/bin/sh'
		printf 'exec '
		[ -z "$qemu" ] || printf '"%s" ' "$qemu"
		[ -z "$cpu" ] || printf -- '-cpu "%s" ' "$cpu"
		[ -z "$sysroot" ] || printf -- '-L "%s" ' "$sysroot"
		printf '"%s/%s.bin" "$@"\n' "$work" "$program"
	} > "$work/$program"
	chmod 755 "$work/$program"
done

python3 scripts/smoke-test.py --daemon "$work/happ-proxy" --hpwnr "$work/hpwnr"

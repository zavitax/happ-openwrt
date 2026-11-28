#!/bin/sh
set -eu
[ -f /etc/openwrt_release ] || { echo "Run this installer on OpenWrt." >&2; exit 1; }
[ "$(id -u)" = 0 ] || { echo "Run as root." >&2; exit 1; }
HERE="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)"
[ -x "$HERE/root/usr/bin/happ-proxy" ] || { echo "Extract a release bundle first." >&2; exit 1; }

if command -v apk >/dev/null 2>&1; then
	apk add ca-bundle ucode ucode-mod-uci ucode-mod-ubus rpcd jsonfilter jshn luci curl
elif command -v opkg >/dev/null 2>&1; then
	opkg update
	opkg install ca-bundle ucode ucode-mod-uci ucode-mod-ubus rpcd jsonfilter jshn luci curl
else
	echo "No OpenWrt package manager found." >&2
	exit 1
fi
sh "$HERE/install-hpwnr.sh"
[ ! -x /etc/init.d/happ-proxy ] || /etc/init.d/happ-proxy stop
find "$HERE/root" -type f | while IFS= read -r source; do
	target="${source#"$HERE/root"}"
	if [ "$target" = /etc/config/happ ] && [ -e "$target" ]; then continue; fi
	mkdir -p "$(dirname "$target")"
	cp "$source" "$target"
done
chmod 755 /usr/bin/happ-proxy /usr/libexec/rpcd/happ-proxy /etc/init.d/happ-proxy
umask 077
if [ ! -e /etc/machine-id ]; then
	cat /proc/sys/kernel/random/uuid > /etc/machine-id
fi
chmod 600 /etc/config/happ
rm -f /etc/uci-defaults/90-happ-proxy
/etc/init.d/happ-proxy enable
/etc/init.d/rpcd restart
rm -f /tmp/luci-indexcache
rm -rf /tmp/luci-modulecache
/etc/init.d/happ-proxy restart
echo "Installed. Open LuCI > Services > HAPP Subscriptions."

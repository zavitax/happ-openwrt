# happ-openwrt — Encrypted HAPP subscriptions for OpenWrt

**Use HAPP subscription links in Re:HomeProxy, sing-box-extended, and other router-side clients.** `happ-proxy` takes a provider's encrypted `happ://crypt…` link or ordinary `https://` subscription URL and serves the resulting node list at a stable local URL. Add, edit, and refresh subscriptions through LuCI.

This project is a **subscription adapter**, not a VPN client or provider. It does not tunnel traffic, configure router routing, or supply VPN accounts. You need a subscription you're authorized to use and a separate client to connect to its nodes. The provider may still enforce device registration or limits.

## Quick start

1. [Install the daemon and LuCI packages](#install-on-the-router), then [install the `hpwnr` helper](#install-the-helper).
2. Open **LuCI → Services → HAPP Subscriptions**. Click **Add**, give the entry a name, and paste the provider URL into **Source subscription URL**. Turn on **Enabled**, then **Save & Apply**.
3. Check **Subscription status** for a successful fetch. **Refresh** queues a new fetch; the status updates when it finishes.
4. Click **Subscription links** beside the entry. Copy the **Localhost** URL if the consuming client runs on this router, or the **LAN** URL for a client on another trusted LAN device.
5. Import that URL in your client and select a working node. Start with [Raw for Re:HomeProxy](#rehomeproxy) or [sing-box configuration for sing-box-extended](#sing-box-extended).

For example, a subscription with ID `provider1` is available on the router at `http://127.0.0.1:8089/sub/provider1`. Copy the actual URL from LuCI: entries created there typically have an ID like `cfg…`. The Localhost URL remains valid if the router's LAN address changes.

## Install on the router

Check your router's OpenWrt version and package architecture, then download the matching native bundle from [Releases](https://github.com/zavitax/happ-openwrt/releases). If a native release isn't available, open a successful [OpenWrt packages](https://github.com/zavitax/happ-openwrt/actions/workflows/openwrt-packages.yml) run and download the matching artifact. Unzip the GitHub Actions artifact on your workstation first. Each `.tar.gz` bundle contains the daemon package, the LuCI package, and their SHA-256 checksums.

| OpenWrt series | Package format | Check package architecture with |
| --- | --- | --- |
| 25.12 | `.apk` | `apk --print-arch` |
| 24.10 | `.ipk` | `opkg print-architecture` |

| Architecture | SDK target / example |
| --- | --- |
| `aarch64_cortex-a53` | MediaTek Filogic, including the Cudy TR3000 |
| `aarch64_cortex-a72` | Raspberry Pi 4 |
| `aarch64_cortex-a76` | Raspberry Pi 5 |
| `aarch64_generic` | Rockchip ARM64 |
| `x86_64` | x86-64 routers and VMs |
| `i386_pentium4` | 32-bit x86 with SSE2 |
| `arm_cortex-a7_neon-vfpv4` | Qualcomm IPQ40xx |
| `arm_cortex-a15_neon-vfpv4` | Qualcomm IPQ806x |
| `arm_cortex-a9_vfpv3-d16` | Marvell Armada 38x |
| `arm_arm1176jzf-s_vfp` | Raspberry Pi 1 / original Pi Zero (ARMv6) |
| `arm_xscale` | Marvell Kirkwood (ARMv5 soft-float); check free flash and RAM |
| `mips_24kc` | Atheros ath79 (big-endian MIPS32r2, soft-float) |
| `mipsel_24kc` | MediaTek MT7621 (little-endian MIPS32r2, soft-float) |
| `riscv64_riscv64` (24.10), `riscv64_generic` (25.12) | StarFive VisionFive 2 |

Match the exact package architecture, not just the CPU family. Check free space on `/overlay` before installing on older devices.

Copy the `.tar.gz` to the router and extract it into an empty directory. For example, when installing a release tagged `v1.2.3` on a Cudy TR3000 running OpenWrt 25.12:

```sh
mkdir -p /tmp/happ-install
cd /tmp/happ-install
tar -xzf /tmp/happ-openwrt-v1.2.3-openwrt-25.12.6-aarch64_cortex-a53.tar.gz
sha256sum -c SHA256SUMS.txt
```

Use your actual downloaded filename. Stop if checksum verification fails. Back up `/etc/config/happ` first if migrating from the old unpack-and-run installer.

```sh
# OpenWrt 25.12
apk add --allow-untrusted ./happ-proxy-*.apk ./luci-app-happ-proxy-*.apk

# OpenWrt 24.10 (instead)
opkg update
opkg install ./happ-proxy_*.ipk ./luci-app-happ-proxy_*.ipk
```

The APKs are not signed by the OpenWrt project; `--allow-untrusted` is scoped to the local install command.

### Install the helper

If `/usr/bin/hpwnr` already contains a working **full** build, skip installing it. For ARM, x86, and RISC-V, use the supplied installer:

```sh
/usr/share/happ-proxy/install-hpwnr
/etc/init.d/happ-proxy restart
```

This installs the full **hpwnr v1.0.3** from its upstream release and verifies a pinned SHA-256. ARMv6 uses the upstream static ARMv5 binary, tested on an emulated ARM1176. The packages do not redistribute the helper or download it automatically.

**MIPS and MIPSEL:** The upstream release has no binary for these targets. Build the full helper on an x86-64 Linux workstation, not on the router. Install Go and the [OpenWrt SDK prerequisites](https://openwrt.org/docs/guide-developer/toolchain/install-buildsystem), then run the following in this repository:

```sh
rustup toolchain install nightly-2026-11-12 --profile minimal --component rust-src

# OpenWrt 25.12, big-endian MIPS (ath79)
HAPP_HELPER_OUTPUT="$PWD/dist/hpwnr-mips_24kc" \
  sh scripts/build-packages.sh 25.12.6 ath79/generic mips_24kc apk

# OpenWrt 25.12, little-endian MIPS (MT7621)
HAPP_HELPER_OUTPUT="$PWD/dist/hpwnr-mipsel_24kc" \
  sh scripts/build-packages.sh 25.12.6 ramips/mt7621 mipsel_24kc apk
```

For OpenWrt 24.10, use `24.10.8` and `ipk` instead. The script verifies the SDK and pinned `hpwnr` source, builds using the target SDK's musl toolchain, and saves the helper separately from the packages. Copy only the binary matching your router to `/tmp/hpwnr`, then run on the router:

```sh
cp /tmp/hpwnr /usr/bin/hpwnr
chmod 755 /usr/bin/hpwnr
/etc/init.d/happ-proxy restart
```

## Connect a client

### Re:HomeProxy

1. In **Services → Re:HomeProxy → Node Settings → Subscriptions**, add the **Localhost → Raw provider configuration** URL from HAPP Subscriptions. For example: `http://127.0.0.1:8089/sub/provider1`.
2. Save the subscription settings and click **Update nodes from subscriptions**. Leave **Update via proxy** off for the localhost feed.
3. In **Client Settings → Routing Settings**, choose an imported **Main node**, then **Save & Apply**. Importing a subscription does not start routing through it.

Re:HomeProxy `2026.06.29-r1` can import raw Xray subscription JSON. An imported profile called “Auto” can still be a single node; choose **URLTest** and configure its node pool separately if you want automatic selection.

### sing-box-extended

For an Xray subscription, use **Localhost → sing-box configuration**. In versions of sing-box-extended that support remote outbound providers, add a provider like this:

```json
{
  "providers": [
    {
      "type": "remote",
      "tag": "happ-provider1",
      "url": "http://127.0.0.1:8089/sub/provider1?format=singbox",
      "update_interval": "1h",
      "download_detour": "direct"
    }
  ]
}
```

This is a fragment, not a complete configuration. Define the `direct` outbound and reference this provider from a selector or URLTest group. Conversion is **not lossless**: Xray-specific options such as `finalmask`, advanced XHTTP settings, proxy chains, and provider routing may not translate. Check the converted configuration against your core and test the nodes you intend to use.

## Endpoints and security

| Endpoint | What it returns | Access |
| --- | --- | --- |
| `/sub/<id>` | Original provider payload after decryption, if needed | Localhost and enabled LAN addresses |
| `/sub/<id>?format=uri` | Share links, when `hpwnr` can convert the payload | Same |
| `/sub/<id>?format=singbox` | sing-box JSON, when `hpwnr` can convert the payload | Same |
| `/healthz` | Daemon liveness, not provider or VPN connectivity | Same |
| `/status` | Fetch and cache status, node counts, and HWID | Localhost only |
| `POST /refresh?id=<id>` | Queue a refresh | Localhost only |

The default port is `8089`. The service binds to `127.0.0.1` and the addresses of interfaces in the OpenWrt `lan` firewall zone by default, not to a wildcard address. Set **Listen on LAN addresses** off if only router-side clients need access. If you set **LAN interfaces**, it overrides the default zone selection.

**LAN subscription URLs serve credentials over unauthenticated HTTP.** Use them only on a trusted LAN. Do not forward port `8089` from the WAN or publish the URLs. LuCI uses authenticated RPC calls for service controls; `/status` and `/refresh` are not exposed to LAN clients.

## How it works

```text
Provider URL → hpwnr (decrypt/fetch using router HWID)
             → validate and cache → local subscription URL → VPN client
```

- The daemon handles fetching on a schedule, validates that the response contains usable-looking nodes, and preserves the last successful payload after a failed refresh. The displayed count is **node occurrences**, not unique servers or working connections. The daemon does not forward provider metadata such as quota and expiry.
- Source URLs live in `/etc/config/happ` with mode `0600`. Encrypted links stay encrypted in that file; plain HTTPS links are stored as provided. The service does not save a separate decrypted source URL.
- The HWID is read from `/etc/machine-id`. Installation preserves an existing file or creates one from `/proc/sys/kernel/random/uuid` if absent. Do not regenerate an existing ID to troubleshoot; it can be tied to a registered device.
- Cache files are under `/var/cache/happ-proxy`, normally RAM-backed on OpenWrt. A service restart can reuse the cache, but it typically does not survive a router reboot.

### Configure without LuCI

Example `/etc/config/happ`:

```uci
config settings 'main'
    option port '8089'
    option listen_lan '1'
    option user_agent 'Happ/4.8.3'
    option ttl_seconds '3600'
    option timeout_seconds '60'

config subscription 'provider1'
    option name 'My provider'
    option enabled '1'
    option url 'happ://crypt4/REPLACE_WITH_ENCRYPTED_PAYLOAD'
```

The section name `provider1` determines the local URL. Renaming the display `name` does not change it. The source can also be an ordinary `https://` URL, such as `https://provider.example/sub/token`.

If using `uci set`, run `uci commit happ` to save the changes. After editing, restart the service:

```sh
/etc/init.d/happ-proxy restart
```

## Troubleshooting

```sh
/etc/init.d/happ-proxy start
/etc/init.d/happ-proxy stop
/etc/init.d/happ-proxy restart
/etc/init.d/happ-proxy enable
/etc/init.d/happ-proxy disable
happ-proxy ctl status
happ-proxy ctl refresh provider1
logread -e happ-proxy
```

| Symptom | Check |
| --- | --- |
| Daemon is stopped or LuCI says `hpwnr` is missing | [Install the full helper for your architecture](#install-the-helper), restart the service, and check `logread -e happ-proxy`. |
| “No usable servers” or “App not supported” | Check subscription expiry, device registration, router HWID, and any User-Agent requirement with the provider. Placeholder responses do not replace the cache. |
| HTTP 502 | Check **Last error** in LuCI. There may be no usable cache, or the requested conversion may have failed. Try Raw to distinguish a conversion error from a fetch error. |
| Old nodes are still returned | An unsuccessful refresh preserves the last good response. When serving an expired cache after a failed refresh, the endpoint adds `X-Happ-Cache: stale` and reports the original fetch time in `X-Happ-Fetched-At`. |
| Client can't open a localhost URL | `127.0.0.1` addresses the device making the request. Use it from the router; use the LAN URL from another device. |
| Node list loads but the VPN doesn't work | Verify the client selected a node and supports its protocol and transport. Subscription retrieval does not test VPN connectivity. |
| Fetch works only when a VPN is already up | The router needs an independent path to the provider to bootstrap that VPN after a reboot. A RAM-backed cache won't solve this across reboots. |

When sharing diagnostics, redact source URLs, node credentials, and HWIDs.

## Build and test

Go 1.21+; CI builds with Go 1.26. No Go module dependencies.

```sh
go test -race ./...
go vet ./...
VERSION=0.1.0 sh scripts/build-release.sh arm64
```

CI also runs `scripts/smoke-test.py` against the real hpwnr binary and a local mock provider, covering encrypted-link import, HWID/User-Agent forwarding, format conversion and preservation of good cache after a restriction response.

Development outside OpenWrt accepts a JSON configuration:

```json
{
  "port": 8089,
  "listen_interfaces": [],
  "hpwnr": "/path/to/hpwnr",
  "machine_id_file": "/path/to/test-machine-id",
  "cache_dir": "/path/to/cache",
  "ttl_seconds": 3600,
  "timeout_seconds": 60,
  "user_agent": "Happ/4.8.3",
  "subscriptions": [
    {
      "id": "provider1",
      "name": "My provider",
      "enabled": true,
      "url": "happ://crypt4/REPLACE_WITH_ENCRYPTED_PAYLOAD"
    }
  ]
}
```

```sh
go run ./cmd/happ-proxy -config config.local.json
go run ./cmd/happ-proxy ctl -config config.local.json status
```

Keep real subscriptions in the ignored `config.local.json` or `temp/` directory.

## Build and publish OpenWrt packages

The **OpenWrt packages** workflow tests the service and builds both package formats for all supported architectures. Branch and pull-request builds upload CI artifacts. An exact numeric `vMAJOR.MINOR.PATCH` tag builds packages with that version and publishes a GitHub Release only after all builds and tests pass. For example:

```sh
git tag v1.2.3
git push origin v1.2.3
```

To build locally on x86-64 Linux with Go and the [OpenWrt SDK prerequisites](https://openwrt.org/docs/guide-developer/toolchain/install-buildsystem), run:

```sh
HAPP_VERSION=1.2.3 sh scripts/build-packages.sh 25.12.6 mediatek/filogic aarch64_cortex-a53 apk
```

The script verifies the matching official SDK against OpenWrt's published checksum and writes native packages under `dist/`. It can reuse a local SDK archive via `SDK_CACHE_DIR`. The target list lives in `openwrt/targets.json`. CI runs the daemon and helper end to end on 32-bit x86 and under QEMU for selected ARM targets, RISC-V, MIPS, and MIPSEL. RISC-V and the locally built MIPS helpers use OpenWrt's musl loader and `libgcc`. CI does not publish the third-party helper binaries.

The old unpack-and-run installer is available in earlier releases; prefer native packages on supported systems.

## Project layout

- `cmd/happ-proxy`: daemon and localhost control client.
- `internal/proxy`: config validation, hpwnr subprocess adapter, cache, HTTP endpoints and tests.
- `openwrt/happ-proxy`: UCI, ucode exporter, procd, rpcd and SDK recipe.
- `openwrt/luci-app-happ-proxy`: LuCI view, menu and ACLs.
- `scripts`: release bundling and router installation.

This project is independent of HAPP and hpwnr. hpwnr remains a separate upstream dependency and is downloaded from its official releases; its source and terms are maintained upstream.

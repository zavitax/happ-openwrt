# HAPP subscriptions for OpenWrt

A LAN/localhost HTTP subscription proxy and LuCI application. Store encrypted HAPP links or ordinary HTTPS subscription URLs, then give proxy managers stable subscription URLs.

Target: **OpenWrt, Linux aarch64** (including the supplied Linux 6.12.112 system). Also builds for x86_64. The Go service is statically linked with `CGO_ENABLED=0`; it does not require glibc.

## How it works

```text
/etc/config/happ                  /etc/machine-id
HAPP links / HTTPS URLs               HWID
          \                            /
           happ-proxy → hpwnr → provider
                        decrypt + fetch
                            |
                   validated last-good cache
                            |
             http://127.0.0.1:8089/sub/<id>
                            |
                  router-side proxy manager
```

- **[hpwnr](https://github.com/Omegaplexx/hpwnr)** handles HAPP URL cryptography, HTTP fetching, encrypted response bodies and optional conversion. No HAPP cryptography or embedded keys are reimplemented here.
- **LuCI → Services → HAPP Subscriptions** manages the service, boot startup, source URLs, refreshes and matching localhost/LAN URLs. Source URLs are edited in the Edit dialog. The table shows a width-limited URL preview with ellipsis. **Subscription links**, available in both the table and Edit, opens a separate popup containing the full localhost and LAN endpoints without discarding unsaved edits.
- **UCI file:** `/etc/config/happ`, mode `0600`. Each subscription has a stable section ID and optional User-Agent override.
- **HWID:** trimmed contents of `/etc/machine-id`. Installation creates it **only if it does not exist**, using:

  ```sh
  cat /proc/sys/kernel/random/uuid > /etc/machine-id
  ```

  An existing file is preserved. An empty/invalid existing file is reported as an error. Provider registration and device limits still determine whether that identifier is accepted.
- **Cache:** `/var/cache/happ-proxy`, normally RAM-backed on OpenWrt. A failed fetch or dummy “App not supported” response preserves the last successful response. Cached credentials are stored with restrictive permissions. Rebooting a typical OpenWrt router clears this RAM cache; the source URLs and machine ID persist.
- Encrypted inputs are stored as encrypted links; HTTPS inputs are stored as provided. No additional decrypted source URL file is written. hpwnr receives the source URL as an argument; privileged process inspection can see arguments.

## Install on the router

Download `happ-openwrt-linux-arm64.tar.gz` from this private repository's [Releases](https://github.com/zavitax/happ-openwrt/releases) page. Development builds are also available under **Actions → Build and test**. GitHub authentication is needed; download on your workstation and copy the bundle to the router.

```sh
tar -xzf happ-openwrt-linux-arm64.tar.gz
cd happ-openwrt-linux-arm64
sh install.sh
```

The installer supports `apk` and `opkg`, installs LuCI/runtime dependencies, downloads **hpwnr v1.0.3 full** for the router's architecture, verifies its pinned upstream SHA-256 checksum, installs the service, initializes machine ID if absent, and starts it. It preserves an existing `/etc/config/happ`.

The installer is the supported initial deployment path. It copies files directly rather than registering an IPK/APK; the package recipes below are available for SDK-based deployment.

Open **Services → HAPP Subscriptions**, add an entry, open **Edit** to enter its encrypted HAPP link or `https://` source URL, then **Save & Apply**. **Subscription links** displays raw, URI and sing-box endpoints for localhost and each LAN listening address. “Refresh” queues a fetch and status updates automatically.

## Subscription endpoints

| URL | Response |
| --- | --- |
| `/sub/<id>` | Original decrypted provider payload; default and highest fidelity |
| `/sub/<id>?format=uri` | hpwnr-converted share links |
| `/sub/<id>?format=singbox` | hpwnr-converted sing-box JSON |
| `/healthz` | Process liveness, not upstream connectivity |
| `/status` | Cache status, node occurrence counts, current HWID |
| `POST /refresh?id=<id>` | Queue an immediate refresh; errors appear in status |

By default on OpenWrt, the service binds **127.0.0.1 plus every IPv4/IPv6 address on the networks in the `lan` firewall zone**. It binds specific addresses, not `0.0.0.0` or `::`, so WAN addresses are excluded. The `lan_interfaces` UCI list optionally overrides logical interface selection. Set `listen_lan` to `0` for localhost only. Interface events and network/firewall configuration changes reload the listeners.

For example, a LAN client can use `http://192.168.1.1:8089/sub/provider1`, while a router-side client can use `http://127.0.0.1:8089/sub/provider1`. IPv6 URLs use brackets, e.g. `http://[fd00::1]:8089/sub/provider1`. Link-local IPv6 addresses are bound but omitted from the displayed URL list because their interface zone is client-specific.

Subscription and health endpoints are available on LAN. **`/status` and `/refresh` remain localhost-only**, checking the connecting peer as well as Host. LuCI uses authenticated `rpcd` calls for these operations. No CORS headers are enabled; Host/Origin values must match a listening address. LAN subscription URLs are intended for trusted LAN clients.

### Example configuration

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

Its URL is `http://127.0.0.1:8089/sub/provider1`. UI-created sections use UCI-generated IDs such as `cfg...`, displayed in their URLs. Rename the display name freely; deleting/recreating a section changes its URL.

The source `url` may also be an ordinary HTTPS subscription, for example `https://provider.example/sub/token`. It uses the same User-Agent, HWID, fetching and conversion pipeline.

After CLI edits:

```sh
uci commit happ
/etc/init.d/happ-proxy restart
```

### sing-box-extended integration

A provider returning Xray JSON needs conversion before sing-box-extended's subscription parser can consume it:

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

This is a configuration fragment; your main configuration must define the `direct` outbound and a selector/urltest using this provider.

**Conversion is not a lossless Xray-to-sing-box translation.** hpwnr can skip unsupported outbounds/settings. In particular, advanced XHTTP options, Xray `finalmask`, chains and provider routing require checking with your exact sing-box-extended version. The raw endpoint preserves the complete source configuration. The UI counts raw proxy outbound occurrences, including repetitions inside automatic-selection profiles; counts are not unique endpoints or connectivity tests.

Upstream hpwnr controls HTTP headers/transport and body decryption. This wrapper validates usable-node content rather than trusting hpwnr's exit status alone. It does not forward provider response headers such as traffic quota/expiry, because hpwnr's CLI does not expose them.

## Operations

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

Configuration changes restart the service through a `procd` UCI reload trigger. Provider failures do not replace good cache entries. Stale responses carry `X-Happ-Cache: stale`, a Warning header and their original `X-Happ-Fetched-At` time. If there is no good cache, fetching returns HTTP 502.

An upstream network path must be available for refresh. A circular dependency where the only working VPN itself needs a fresh subscription cannot bootstrap without a usable cache or independent route.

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

## OpenWrt SDK packages

The `openwrt/hpwnr`, `openwrt/happ-proxy` and `openwrt/luci-app-happ-proxy` recipes support an SDK with the packages/golang and LuCI feeds installed. Keep the repository's layout intact when linking it into the SDK:

```sh
ln -s /path/to/happ-openwrt/openwrt sdk/package/happ-openwrt
cd sdk
make menuconfig
make package/happ-openwrt/happ-proxy/compile V=s
make package/happ-openwrt/luci-app-happ-proxy/compile V=s
```

The SDK package depends on the included `hpwnr` package, which downloads the pinned upstream aarch64/x86_64 binary with a fixed SHA-256. Use the **full** hpwnr build, not lite (lite has no subscription HTTP/body-decryption support).

## Project layout

- `cmd/happ-proxy`: daemon and localhost control client.
- `internal/proxy`: config validation, hpwnr subprocess adapter, cache, HTTP endpoints and tests.
- `openwrt/happ-proxy`: UCI, ucode exporter, procd, rpcd and SDK recipe.
- `openwrt/luci-app-happ-proxy`: LuCI view, menu and ACLs.
- `scripts`: release bundling and router installation.

This project is independent of HAPP and hpwnr. hpwnr remains a separate upstream dependency and is downloaded from its official releases; its source and terms are maintained upstream.

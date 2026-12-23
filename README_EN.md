# SmartPingNext

[简体中文](./README.md) · [Quick start](#quick-start) · [Monitoring and node order](#monitoring-and-node-order) · [Build from source](#build-from-source) · [Technical reference](./docs/reference-en.md)

[![GitHub Release](https://img.shields.io/github/v/release/Antman2023/SmartPingNext)](https://github.com/Antman2023/SmartPingNext/releases/latest)
[![CI](https://github.com/Antman2023/SmartPingNext/actions/workflows/build.yml/badge.svg?branch=master)](https://github.com/Antman2023/SmartPingNext/actions/workflows/build.yml)
[![Docker Hub](https://img.shields.io/docker/pulls/pathletboy/smartping-next)](https://hub.docker.com/r/pathletboy/smartping-next)
[![Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](./LICENSE)

SmartPingNext tracks latency and packet loss across IPv4 and IPv6 networks. View outbound Ping charts from one node or switch to Reverse to compare paths back to that node from other probes. Each node stores its own data in SQLite. The web UI and default configuration ship in a single executable.

![Compact dashboard with latency and packet loss for 12 targets using simulated data](./assets/dashboard-en.png)

Set latency and packet loss thresholds for topology alerts and run MTR when an alert fires. The China latency map groups results by province and carrier. Run diagnostics from multiple probes and sort by average latency or packet loss.

Switch between English and Chinese or light and dark themes in the UI. Use **Settings** to export or import a configuration. Save imported changes to apply them.

## Quick Start

Choose Docker or a release archive. Once the service starts, open **[http://127.0.0.1:8899/](http://127.0.0.1:8899/)** on the host.

> The default configuration password is `smartping`. It authorizes actions such as saving settings. Restrict access to the web UI. To change the password, stop the service, edit `Password` in `conf/config.json`, then restart. If only `conf/config-base.json` exists before the first save, copy it to `conf/config.json` first.

### Docker

The image supports `linux/amd64`, `linux/arm64` and `linux/arm/v7`. This example binds the port to localhost and persists configuration, history and logs in named volumes.

```bash
docker run -d \
  --name smartping \
  -p 127.0.0.1:8899:8899 \
  -v smartping-conf:/app/conf \
  -v smartping-db:/app/db \
  -v smartping-logs:/app/logs \
  --restart unless-stopped \
  pathletboy/smartping-next:latest
```

To pin a version, replace `latest` with [`v1.9.2`](https://github.com/Antman2023/SmartPingNext/releases/tag/v1.9.2). Alternatively, run `docker compose up -d` from the repository root. The included [Compose file](./docker-compose.yml) publishes port 8899 on all host interfaces by default.

To build a local image, run `docker build -t smartping-next:local .` from the repository root and replace the image name in the run command with `smartping-next:local`.

For IPv6 targets, see [Docker dual-stack networking](#docker-dual-stack-networking).

### Download Release

| Platform | Arch | File |
|------|------|------|
| Linux | amd64 | [smartping-linux-amd64.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-linux-amd64.tar.gz) |
| Linux | arm64 | [smartping-linux-arm64.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-linux-arm64.tar.gz) |
| Linux | armv7 | [smartping-linux-armv7.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-linux-armv7.tar.gz) |
| Windows | amd64 | [smartping-windows-amd64.zip](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-windows-amd64.zip) |
| macOS | arm64 | [smartping-darwin-arm64.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-darwin-arm64.tar.gz) |

On Linux and macOS, extract and run the program in a writable directory. Replace the Linux amd64 filename below with your archive name.

```bash
tar -xzf smartping-linux-amd64.tar.gz
./smartping
```

On Windows, extract the ZIP and run `smartping.exe`. The program creates `conf/`, `db/` and `logs/` beside the executable. If Ping fails, check raw socket permissions and whether the network allows ICMP echo traffic.

## Add your first target

1. In **Settings**, select **Add Node** and enter a name and IP address. Leave **Probe** unchecked for an ordinary Ping target.
2. In the **local node’s row**, open **Ping Config**, select the target and confirm.
3. Enter the configuration password, save and return to **Dashboard**. After the first sampling round, open the target card to view its history.

Select **Probe** for a node that already runs SmartPing and can initiate checks. The checkbox does not install the service.

## Monitoring and node order

Edit the local node name in **Settings** and save it to identify the server in browser tabs, for example `Dashboard - Hong Kong`. The default node name keeps the SmartPingNext suffix. Switching remote probes leaves the server name in the tab unchanged.

Open the gear in the top right and choose **Standard** or **Compact** under **Interface Settings → Monitor layout**. Dashboard and Reverse share your page size and layout preferences in this browser. Search by name or IP, or select **SmartPingNext** in the top left to return to Dashboard.

| Task | Suggested settings |
| --- | --- |
| Everyday monitoring | The default is **Auto**. For a fixed page size, choose 10, 12, 16, 20, 24, 30, 36, 40, 48, 50 or 96 targets per page |
| Fit the window | Choose **Auto** to fit complete rows. The page size adjusts as you resize the window, toggle the sidebar or switch compact mode |
| Compare charts side by side | Try 16 per page. With **Compact** and 24 per page, a 1708 × 1311 viewport can fit four columns and six rows. Zoom and available space affect the layout |
| Scroll through matches | Choose **All**. When the page contains more than 48 targets, only charts near the viewport render |

Dots indicate loading status. Blue means loading, green means loaded, orange means the last chart remains after a failed refresh, and red means loading failed. Use the latency and loss curves to assess link quality.

The **Load Failed** count appears only when chart data fails to load or refresh. A valid result with 100% packet loss still counts as loaded.

Switching probes keeps the list and addresses configured on the server you opened. The selected probe stays highlighted even if it reports its own address as `127.0.0.1`. For checks between hosts, use addresses reachable from the other probes. Loopback always refers to the host originating the check.

In Settings, drag the handle beside a node number, use the number menu to move a node or sort by name or IP. Save with the configuration password. Nodes appear in ascending order of the optional positive integer `Network[address].Order`, followed by unranked nodes. Reset removes ranks. Display order leaves the `Ping` array and topology rules intact. Forward monitoring, reverse monitoring and Ping target selection group addresses by node, with IPv4 before IPv6 even when IPv6 is primary. Existing selections need no changes.

### Investigating IPv4 loss on the dashboard

For a scheduled Ping round with failures, search the probe's `logs/info.log` for `[ping-round]` and the minute on the chart. The chart still reports the fraction of failed checks, which can include local errors.

- `timeouts` counts missing matching replies before the deadline. `unreachable` and `not_reached` distinguish unreachable destinations from non-final responses.
- `local_errors` includes socket and send errors. Check `first_local_error` for details. DNS failures appear separately as `resolve_error`.
- To compare packets, temporarily set `SMARTPING_LOG_LEVEL=debug`, restart the probe and look for `[ping-probe]` in `logs/debug.log`. Compare target, time, ICMP `id` and `seq` on the same side of NAT, which may rewrite identifiers. Restore the default log level afterwards and redact sensitive addresses before sharing logs.

IPv4 probes reuse an ICMP identifier until the sequence wraps to reduce potential connection tracking overhead. IPv6 behavior is unchanged.

## Dual-stack nodes and custom networks

### Two addresses on one server

Add or edit a node in Settings. Enter either IPv4 or IPv6 as the primary IP and use **Other IP family** for the second reachable address on that server. Leave it blank for single-stack nodes. Each address must be unique. Avoid loopback placeholders for missing public addresses.

These two entries in `Network` let A and B probe each other over both protocols.

```json
{
  "192.0.2.1": {
    "Name": "A", "Addr": "192.0.2.1", "AlternateAddr": "2001:db8::1",
    "Smartping": true, "Ping": ["192.0.2.2", "2001:db8::2"], "Topology": []
  },
  "192.0.2.2": {
    "Name": "B", "Addr": "192.0.2.2", "AlternateAddr": "2001:db8::2",
    "Smartping": true, "Ping": ["192.0.2.1", "2001:db8::1"], "Topology": []
  }
}
```

- Switch between IPv4 and IPv6 in the Ping editor to select each set of targets. The editor keeps both selections in the existing `Ping` list. The destination determines ICMPv4 or ICMPv6. The operating system selects the source address.
- Forward monitoring filters by destination. Reverse monitoring looks for the selected node’s corresponding address in other nodes’ `Ping` lists. Remote probes need a reachable web service on the selected protocol. The local entry remains available to switch back.
- Managed mode matches the configured local IP against either `Addr` or `AlternateAddr` and uses the matched node’s primary address as its identity. It does not scan interfaces. Topology rules still reference the primary address.
- **Back up your configuration and upgrade all probes before migrating.** Single-address configurations continue to work. For servers previously split into two entries, combine and deduplicate their `Ping` lists in the exported file, move the second address into `AlternateAddr`, remove the duplicate record and review topology references before importing or distributing the file. Preserve the original IPv6 spelling to keep historical samples accessible.

### Latency map

Open a province in Settings, enter a network name such as `CN2` or `CERNET`, select **Add network** and enter one IPv4 or IPv6 address per line. Use the same name across provinces to show them together. Custom keys take the form `line:CN2`. The three built-in keys stay unchanged.

The live map shows the latest usable sample from the last five minutes with its actual timestamp. If no recent sample is available, the map displays a notice. Historical queries use only the selected minute.

The map defaults to **All networks**. Each province is colored by the lowest average latency among its networks. Hover for per-network averages, select a province for a persistent comparison, or switch to one network. The source list includes the local node. The browser remembers the protocol, network and province.

The protocol selector’s **All** shows the combined result. New measurements also store per-family results. Historical samples without protocol information appear only under **All**.

### Check tools

Ping and MTR support target address family selection. Auto prefers IPv4 and falls back to IPv6 when no IPv4 address is available. Selecting IPv4 or IPv6 requires a matching address and leaves the probe management connection unchanged. Upgrade remote probes as older versions may ignore this setting.

The local server appears as a probe even in subscriber mode. Local checks run directly without proxying a loopback address.

### Manual MTR

In Diagnostics, select MTR, enter a target and start a check from upgraded probes. Each probe returns hop addresses, packets sent, loss and latency when finished. You can stop a check at any time. Intermediate routers may ignore ICMP, so loss at one hop does not necessarily indicate loss at the destination.

Manual MTR shares Ping access controls and rate limits. Each probe runs up to two manual MTR checks at once. Discovery stops after 32 hops or six consecutive unresponsive hops. The probe timeout for a check is 50 seconds.

## IPv6 configuration

- Enter a bare address such as `2001:db8::1`. Use the same spelling for the `Network` key, `Addr`, and corresponding Ping and topology references. Map probes also accept IPv6. Omit brackets, ports, zone identifiers and IPv4-mapped addresses.
- Use brackets in browser URLs, for example `http://[2001:db8::1]:8899/`. The UI adds them automatically for remote requests.
- Replace the documentation address with a reachable host. The host or container needs IPv6 connectivity, raw socket privileges, and a network that permits ICMPv6 echo and error messages.

### Docker dual-stack networking

The default bridge typically assigns IPv4 only. Publishing the web port does not add an outbound IPv6 route. Confirm the host can reach the target over IPv6, then choose one of the following options.

**Dual-stack bridge** (Docker Engine 27+). The [IPv6 override](./docker-compose.ipv6.yml) enables IPv6 on the project network while keeping IPv4, ports and volumes. For a new deployment, run these commands in the repository root.

```bash
docker compose -f docker-compose.yml -f docker-compose.ipv6.yml config
docker compose -f docker-compose.yml -f docker-compose.ipv6.yml up -d
docker exec smartping ip -6 addr
docker exec smartping ip -6 route
```

If an existing IPv4 network needs recreation, back up your data and plan for downtime. Run `docker compose down` in the original project without `-v` to retain named volumes, then run the commands above. Specify both files for future updates.

For `docker run`, first run `docker network create --ipv6 smartping-dual`. Add `--network smartping-dual` to the quick start command and keep its port mapping.

**Linux host networking**. Alternatively, replace `-p 127.0.0.1:8899:8899` in the quick start command with `--network host`. The container shares the host network and port mappings no longer apply. Check that port 8899 is free and restrict access to the management interface.

**Troubleshooting**. Check for a non-loopback IPv6 address and a default route inside the container. If bridge creation fails because the `ip6tables` filter table is unavailable, check IPv6 support in the host kernel and Docker firewall backend. If probes still fail, check IPv6 forwarding, routing or NAT, ICMPv6 rules and the container’s `NET_RAW` capability.

## Cloud configuration

Choose Settings → Cloud, select a role, enter the HTTPS configuration URL and your local configuration password, then save. The first save downloads, validates and applies the configuration. Failure leaves the previous configuration intact. Test connection is optional and does not save changes.

| Role | Intended devices | Defaults |
|---|---|---|
| Managed | Registered peers | The local IP must match a primary or alternate address. A mismatch reports an error without changing roles. Advanced options are collapsed and all three local overrides are off. |
| Subscriber | Unregistered public devices or private routers that initiate probes | No template required. All three local overrides are on. Use Managed for a registered non-loopback IP. |

For a home router using `127.0.0.1`, choose Subscriber and leave the template blank. The initial selection includes non-loopback addresses of the publisher and other probes, even when the publisher does not ping itself. External targets are available in the local row’s Ping settings. Subscribing does not register the router as a remote probe.

Both roles require access to the configuration URL. Subscribers retain the local access list. Managed devices use the published list. Sync preserves the local name, port, version and password. Existing configurations without a role retain their original matching and template behavior.

Sync runs every minute. Use Sync now or Refresh status as needed. Switch to Local and save to stop synchronization. Configuration responses omit the URL. When `Mode.EndpointConfigured` is the string `"true"`, leaving the URL blank keeps the stored address. Browser exports omit the URL.

### Switch from Subscriber to Managed

1. Register this device on the publisher and enable it as a probe. Put both addresses of a dual-stack device on one row. Wait for that row to sync or choose Sync now while still in Subscriber mode.
2. Choose Managed on the subscriber. Under Local node, select the device and check its name and addresses.
3. Enter the local configuration password once and save. The server verifies the probe against the latest published configuration and applies both addresses. There is no need to switch to Local or delete a duplicate row. Failed verification leaves the subscription active.

Advanced options start collapsed in both roles. Switching to Managed turns off all three overrides by default. Expand the section before saving to keep selected settings. Retained Ping targets exclude the device’s new primary and alternate addresses.

### Probe templates for private devices

To share a target list, create a template under Settings → Probe templates on the publisher and select IPv4 or IPv6 targets. Subscribers can enter the template name directly or use Test connection to discover names. Entering a name turns off the local Ping override by default to follow template updates. Switch subscribers before renaming or deleting their template.

### Keep local settings in Cloud mode

Select options under Advanced options → Keep local, edit the node table, enter your password and save. Turn an option off and save to restore the cloud setting on the next successful sync.

- **Node order** preserves the order set by dragging, moving or sorting nodes. The first subscription inherits the publisher’s order if no local order exists. Later syncs retain local adjustments. New nodes follow ranked nodes.
- **Ping targets** lets you edit Ping targets on the local row. Clearing all targets stops local probes. Removed addresses drop out automatically. Select new addresses manually.
- **Topology Config** keeps local targets and alert thresholds. Target names follow cloud updates. Rules are removed when their primary addresses disappear. Other nodes still use the published rules.

Choose **Edit** on the local row to rename this device. Both addresses are read-only in Cloud mode to preserve node matching.

Reverse monitoring skips loopback addresses (127.0.0.0/8 and ::1). Dual-stack, LAN and VPN addresses remain available. On a loopback-only device the page tries the last working probe in this tab before checking the list in order. The first chart with samples appears while the others continue loading. You can choose another probe at any time. Use forward monitoring for local results.

## Build from Source

Requires Go 1.24+ and Node.js 20.x (20.19 or later), 22.x (22.13 or later), or version 24 and above.

```bash
# Frontend
cd web
npm ci
npm run build:embed

# Backend
cd ..
go build -o smartping ./src
```

`build:embed` works on Windows, Linux, and macOS. After a successful frontend build, it replaces the generated files in `src/static/html`, avoiding nested copies and stale bundled assets. Use `npm run build` when you only need the frontend output.

### Local Development and Validation

After building the frontend as above, start the built executable: `./smartping` on Linux/macOS, or build with `go build -o smartping.exe ./src` and run `.\smartping.exe` on Windows. In another terminal, enter `web` and run `npm run dev`. Open the development URL printed in the terminal (port 3000 by default); API requests are proxied to `http://localhost:8899`.

Runtime configuration, databases, and logs are stored beside the executable. Use a build at a fixed location to retain development data instead of a temporary `go run` executable.

Override these settings in `web/.env.development.local` and restart the development server:

| Variable | Default | Purpose |
|----------|---------|---------|
| `VITE_PROXY_TARGET` | `http://localhost:8899` | Backend address for the development proxy |
| `VITE_API_BASE_URL` | `/api` | Browser API prefix, including configuration and password verification |
| `VITE_API_TIMEOUT` | `15000` | Ordinary API timeout in milliseconds; remote node proxy requests allow additional response time |
| `VITE_DEFAULT_TIME_RANGE` | `6` | Default hours in forward and reverse details, from 1 minute to 31 days; invalid values fall back to 6 hours |

When using the development proxy, keep the `/api` prefix and change only `VITE_PROXY_TARGET`. The proxy preserves the browser's `Host` and `Origin` headers for the backend's configuration request origin checks. `VITE_` variables are included in frontend code and must not contain passwords. Changes for production require rebuilding both the frontend and the Go executable.

```bash
# From web: tests and lint, including local proxy integration tests
npm test
npm run lint

# From the project root: backend tests and static analysis
go test ./src/...
go vet ./src/...
```

On Windows, install Go and Zig on PATH, then run `pwsh -File scripts/test-race-windows.ps1` from the project root for Go race detection. The helper uses `zig cc`, adds the Windows synchronization library and a fixed loading mode for race test executables, and restores environment variables on exit. Release builds still do not require CGO. This workflow was verified with Go 1.27.1, Zig 0.16.0, and Windows amd64.

Synchronization completes a temporary copy before replacing the previous build. Copy failures leave the previous build intact, and replacement failures trigger a rollback. If rollback also fails, the command reports the retained backup path for manual recovery.

For deployment under a path such as `/smartping/`, set `VITE_API_BASE_URL=/smartping/api` in `web/.env.local`, then run from `web/`:

```bash
npm run build -- --base=/smartping/
node scripts/sync-embed.mjs
```

Rebuild the backend afterward. Configure your reverse proxy to forward requests under `/smartping/` to SmartPing with that prefix removed (for example, `/smartping/api/config.json` becomes `/api/config.json`). Frontend routes and static assets use the base path specified at build time.

## API Endpoints

| Endpoint | Method | Description |
|------|------|------|
| `/api/config.json` | GET | Get configuration |
| `/api/ping.json` | GET | Get PING data |
| `/api/topology.json` | GET | Get topology status |
| `/api/alert.json` | GET | Get alert logs |
| `/api/mapping.json` | GET | Get map latency data |
| `/api/tools.json` | GET | ICMP Ping |
| `/api/mtr.json` | GET | Manual MTR with target parameter `t` |
| `/api/cloud.json` | POST | Password-protected cloud check or sync (form fields `password`, `action=test/sync`, optional `endpoint` for tests) |
| `/api/verify-password.json` | POST | Verify configuration password |
| `/api/saveconfig.json` | POST | Save configuration |
| `/api/proxy.json` | GET | Proxy access to remote nodes |

See the [technical reference](./docs/reference-en.md) for project structure, log rotation, validation, sampling and API response details.

## Contributing

Contributions are welcome. Feel free to open a PR for bug fixes, or create an [Issue](https://github.com/Antman2023/SmartPingNext/issues/) for feature discussions.

## Acknowledgements

SmartPingNext builds on [smartping/smartping](https://github.com/smartping/smartping). Thank you to the original authors and everyone who contributes code, reports issues or shares screenshots.

Special thanks to the users whose suggestions shaped SmartPingNext.

- [@mouyuemoyu](https://github.com/mouyuemoyu) suggested sorting diagnostic results by average latency or packet loss and selecting multiple Ping targets at once ([#3](https://github.com/Antman2023/SmartPingNext/issues/3)).
- [@lloyd18](https://github.com/lloyd18) requested IPv6 support, cloud configuration in the web interface, custom node ordering and adjustable page sizes. They also shared screenshots, retested the mobile layout and reported display issues in dark mode ([#10](https://github.com/Antman2023/SmartPingNext/issues/10), [#12](https://github.com/Antman2023/SmartPingNext/issues/12), [#14](https://github.com/Antman2023/SmartPingNext/issues/14)).

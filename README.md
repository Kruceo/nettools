# Net Tools

Three network tools in one native desktop app ([Wails](https://wails.io) — own
window, system webview, no browser) plus a static CLI binary for servers and
automation. Go rewrite of the original `net-tools.pyw` / `net_claude.py` /
`net_claude_cli.py` Python scripts.

| Tool | What it does |
|---|---|
| **TCP Ping** | TCP connect to N hosts × M ports, K attempts each, with interval, timeout and concurrency. Live attempt streaming, min/avg/max/loss summary, CSV export. |
| **ICMP Discovery** | Splits a CIDR into /24 subnets and finds the first IP answering ping on each one, with progress, cancellation and CSV export. |
| **Diagnostics** | Full report for a target: local interfaces, DNS servers, resolution + reverse DNS, 20-packet ping, TCP probe on a given port, traceroute (`mtr` → `tracepath` → `traceroute`/`tracert`) and port 80/443 tests. Saves to `.txt`. |

## CLI

The CLI does the same without a UI:

```bash
nettools-cli diag example.com:443
nettools-cli diag 8.8.8.8 --save report.txt
nettools-cli tcp 8.8.8.8,1.1.1.1 443,80 --count 5 --interval 1s
nettools-cli discovery 192.168.0.0/22 --workers 50 --csv hosts.csv
```

## Install

Grab the latest assets from [Releases](../../releases). Every push to `main`
with semantic commits bumps the version (via
[Pipoca](https://github.com/Kruceo/Pipoca)), builds all platforms and publishes
a GitHub Release:

- `nettools-vX.Y.Z-darwin-arm64.zip` — macOS `.app` + CLI
- `nettools-vX.Y.Z-linux-amd64.tar.gz` — Linux app + CLI (needs `libwebkit2gtk-4.1`)
- `nettools-vX.Y.Z-windows-amd64.zip` — Windows app + CLI (WebView2 ships with Windows 10/11)
- Standalone CLI, 100% static (`CGO_ENABLED=0`): `darwin/arm64`, `linux/amd64`, `windows/amd64`

> Only the **CLI** is fully static. The GUI cannot be: Wails links against the
> system webview/toolkit (AppKit / WebKitGTK / Win32), so the app is built
> natively on each OS by CI.

## Build

```bash
make test          # go test ./...
make lint          # vet + gofmt
make cli           # static CLI binary (CGO_ENABLED=0) into build/bin/nettools-cli
make gui           # desktop app for the host machine (needs the wails CLI)
make package       # app + CLI packaged into dist/
make dev           # app with live frontend reload
```

## Versioning & releases

Every push to `main` runs the **Version Updater** workflow:

1. [Pipoca](https://github.com/Kruceo/Pipoca) scans the commit history since
   the last `v*` tag and computes the next semver from the commit prefixes.
2. The workflow tags the release, then a reusable build workflow compiles the
   app on macOS/Linux/Windows runners, cross-compiles the static CLI and
   publishes everything as a GitHub Release.

Commit prefixes (configured in `pipoca.config.json`):

| Commit prefix | Bump |
|---|---|
| `fix:`, `docs:`, `style:`, `refactor:`, `perf:` | patch — `0.0.**x**` |
| `feat:`/`feature:`, `update:` | minor — `0.**x**.0` |
| `release:`/`breaking:` | major — `**x**.0.0` |

Example: `release: first public version` → `v1.0.0`. Pushes without a semantic
prefix don't bump anything (tests still run).

## Project layout

```
main.go                 Wails app (window, binds, events)
discovery_bind.go       ICMP discovery + TCP ping binds
diag_bind.go            diagnostics bind
platform.go             OS name for the header
internal/netx/          ICMP (via system ping), TCP ping, CIDR split
internal/diag/          cross-OS diagnostics report
internal/execx/         exec with timeout, no window on Windows
cmd/nettools-cli/       CLI
frontend/dist/          UI (plain HTML/CSS/JS, no frontend build step)
scripts/                packaging and browser UI preview
```

## UI preview without the app

```bash
python3 scripts/preview.py   # http://127.0.0.1:8777 with a fake backend
```

Handy for layout work: injects a mock of `window.go`/`window.runtime` and
simulates TCP ping, discovery and diagnostics results.

## Notes

- Ping uses the system `ping` utility, with per-OS flags: `-W` is
  milliseconds on macOS and seconds on Linux; `-w` caps the total time.
- On Windows, helper processes run with `HideWindow` so no console flashes.
- ICMP Discovery is IPv4 only; Diagnostics accepts IPv6 (including `[::1]:443`).

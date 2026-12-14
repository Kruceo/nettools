# Net Tools

Four network tools in one native desktop app ([Wails](https://wails.io) — own
window, system webview, no browser). Go rewrite of the original
`net-tools.pyw` / `net_claude.py` scripts.

| Tool | What it does |
|---|---|
| **TCP Ping** | TCP connect to N hosts × M ports (both accept comma-separated lists), K attempts each, with interval, timeout and concurrency. Live attempt streaming, min/avg/max/loss summary, CSV export. |
| **MTR** | WinMTR-style live path trace: rounds repeat every second and fold into accumulated per-hop statistics (loss, sent/recv, best/avg/worst, stdev, last). Uses `mtr` when usable, falling back to `traceroute` and `tracepath` (on Windows: `mtr`, then `pathping`). |
| **ICMP Discovery** | Splits a CIDR into /24 subnets and finds the first IP answering ping on each one, with progress, cancellation and CSV export. || **Diagnostics** | Full report for a target: local interfaces, DNS servers, resolution + reverse DNS, 20-packet ping, TCP probe on a given port, traceroute and port 80/443 tests. Saves to `.txt`. |

The interface ships in **English (US)** and **Brazilian Portuguese**. The
language picker sits in the title bar, defaults to the system language and is
remembered between runs. It switches the UI *and* the diagnostic report.

## Install

Grab the latest assets from [Releases](../../releases). Every push to `main`
with semantic commits bumps the version (via
[Pipoca](https://github.com/Kruceo/Pipoca)), builds all platforms and publishes
a GitHub Release:

- `nettools-vX.Y.Z-darwin-arm64.zip` — macOS `.app`
- `nettools-vX.Y.Z-linux-amd64.tar.gz` — Linux app (needs `libwebkit2gtk-4.1`)
- `nettools-vX.Y.Z-windows-amd64.zip` — Windows app (WebView2 ships with Windows 10/11)

The app is built natively on each OS by CI: Wails links against the system
webview/toolkit (AppKit / WebKitGTK / Win32) and cannot be cross-compiled.

## Build

```bash
make test          # go test ./...
make lint          # vet + gofmt
make gui           # desktop app for the host machine (needs the wails CLI)
make package       # app packaged into dist/
make dev           # app with frontend live reload
```

### Build args

The version label in the title bar and its update check are configured at build
time — no code change needed. `scripts/ldflags.sh` turns these variables into
`-ldflags` (the Makefile and both CI workflows use it):

| Variable | Default | Meaning |
|---|---|---|
| `VERSION` | `git describe` | Version shown in the title bar |
| `UPDATES_API` | `https://api.github.com/repos/Kruceo/nettools/releases` | Releases endpoint polled for `/latest` |
| `NEW_VERSION_URL` | `.../releases/tag/{version}` | Opened when the label is clicked; `{version}` is the newest tag |
| `UPDATE_CHECK_MINUTES` | `360` | Re-check interval; `0` disables it |
| `APP_NAME` | `Net Tools` | Product name |

```bash
VERSION=v1.4.0 \
UPDATES_API=https://api.github.com/repos/me/nettools/releases \
NEW_VERSION_URL='https://example.com/download/{version}' \
make gui
```

When the running build is older than the latest published release, the label
turns orange and pulses; clicking it opens `NEW_VERSION_URL`. A build without a
semver version (a plain `dev`) never reports an update.

## Versioning & releases

Every push to `main` runs the **Version Updater** workflow:

1. [Pipoca](https://github.com/Kruceo/Pipoca) scans the commit history since
   the last `v*` tag and computes the next semver from the commit prefixes.
2. The workflow tags the release, then a reusable build workflow compiles the
   app on macOS/Linux/Windows runners and publishes everything as a GitHub
   Release.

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
main.go                 Wails app (window, binds, events, dialogs)
platform.go             OS name for the header
discovery_bind.go       ICMP discovery + TCP ping binds
diag_bind.go            diagnostics bind
mtr_bind.go             MTR bind
internal/netx/          ICMP (via system ping), TCP ping, CIDR split
internal/diag/          cross-OS diagnostics report
internal/mtr/           path trace + output parsers
internal/i18n/          translations (UI strings shared with the frontend)
internal/execx/         exec with timeout, streaming and a hidden window on Windows
frontend/dist/          UI (HTML/CSS/JS, no frontend build step)
scripts/                packaging and browser UI preview
```

`internal/i18n` holds the strings the Go side needs (error messages, save
dialogs and the whole diagnostic report); `frontend/dist/i18n.js` holds the UI
catalog. Adding a language means adding one entry to each.

## UI preview without the app

```bash
python3 scripts/preview.py   # http://127.0.0.1:8777 with a fake backend
```

Handy for layout and translation work: it injects a mock of
`window.go`/`window.runtime` and simulates TCP ping, MTR, discovery and
diagnostics results.

## Notes

- Ping uses the system `ping` utility, with per-OS flags: `-W` is
  milliseconds on macOS and seconds on Linux; `-w` caps the total time.
- MTR needs a privileged helper for its own probing. Without `mtr` installed
  (or without its permissions) the app transparently uses `traceroute` /
  `tracepath` / `pathping`, one round at a time.
- Input labels carry a small `i` icon; hover or focus it for the hint (comma
  separated lists, CIDR form, accepted targets).
- On Windows, helper processes run with `HideWindow` so no console flashes.
- ICMP Discovery is IPv4 only; Diagnostics accepts IPv6 (including `[::1]:443`).

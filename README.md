# Net Tools

Four network tools in one native desktop app ([Wails](https://wails.io) — own
window, system webview, no browser). Go rewrite of the original
`net-tools.pyw` / `net_claude.py` scripts.

| Tool | What it does |
|---|---|
| **TCP Ping** | TCP connect to N hosts × M ports (both accept comma-separated lists), K attempts each, with interval, timeout and concurrency. Live attempt streaming, min/avg/max/loss summary, CSV export. |
| **MTR** | WinMTR-style live path trace: rounds repeat every second and fold into accumulated per-hop statistics (loss, sent/recv, best/avg/worst, stdev, last). Fully builtin ICMP engine — no external tools. |
| **ICMP Discovery** | Splits a CIDR into /24 subnets and finds the first IP answering ICMP ping on each one, with progress, cancellation and CSV export. || **Diagnostics** | Full report for a target: local interfaces, DNS servers, resolution + reverse DNS, 20-packet ping, TCP probe on a given port, traceroute and port 80/443 tests. Saves to `.txt`. |

The interface ships in **English (US)** and **Brazilian Portuguese**. The
language picker sits in the title bar, defaults to the system language and is
remembered between runs. It switches the UI *and* the diagnostic report.

## Install

Grab the latest assets from [Releases](../../releases). No external network
tools are required — ICMP probing is built in (see Notes for the per-OS
permission details). Releases are cut by hand:
push a `v*` tag and CI builds every platform and publishes the GitHub Release:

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

Releases are **manual**: you pick the version, tag it and push the tag. The tag
push is what triggers CI.

```bash
git tag -a v1.4.0 -m v1.4.0
git push origin v1.4.0
```

The `build` workflow then runs the tests, compiles the app on macOS/Linux/Windows
runners and publishes the artifacts as a GitHub Release. Pushes to `main` and
pull requests only run the tests (no build, no release).

The tag is also written back into `version.go` (`version = "v1.4.0"`) and
committed to `main` as `chore: version v1.4.0`, so a plain `wails build` from
`main` reports the last released version. The release itself always bakes in the
pushed tag via `-ldflags`, so a failed write-back never affects the artifacts.

Tags follow [SemVer](https://semver.org/), and the commits leading to a release
follow [Conventional Commits](https://www.conventionalcommits.org/) so the
history itself explains the bump:

| Commit prefix | Bump |
|---|---|
| `fix:`, `perf:`, `refactor:`, `docs:`, `style:` | patch — `0.0.**x**` |
| `feat:` | minor — `0.**x**.0` |
| `feat!:`, `fix!:` (any `type!:`) or a `BREAKING CHANGE:` footer | major — `**x**.0.0` |
| `chore:`, `ci:`, `test:`, `build:` | no bump |

Scopes are allowed everywhere (`feat(mtr): ...`).

## Project layout

```
main.go                 Wails app (window, binds, events, dialogs)
platform.go             OS name for the header
discovery_bind.go       ICMP discovery + TCP ping binds
diag_bind.go            diagnostics bind
mtr_bind.go             MTR bind
internal/netx/          ICMP ping (pro-bing), TCP ping, CIDR split
internal/diag/          cross-OS diagnostics report
internal/mtr/           builtin path-trace engine + WinMTR-style session
internal/i18n/          translations (UI strings shared with the frontend)
internal/execx/         exec with timeout, streaming and a hidden window on Windows
frontend/dist/          UI (HTML/CSS/JS, no frontend build step)
scripts/                packaging, version bump and browser UI preview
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

- ICMP (ping, discovery, MTR, diagnostics traceroute) is built in, with no
  fallback to system tools, so behavior is identical on macOS, Linux and
  Windows. The engines: `pro-bing` for echo ping/discovery, a raw ICMP socket
  engine for path trace on macOS/Linux, and `IcmpSendEcho2` (iphlpapi, no
  administrator required) on Windows.
- ICMP privileges by OS: macOS and Windows work out of the box for a normal
  user; Linux needs a raw socket for the path trace — either
  `sudo setcap cap_net_raw=+ep <binary>` or run it once with sudo. Without
  permission the panel shows a hint instead of failing silently (and the
  installer planned for a future release will grant the capability
  automatically).
- Input labels carry a small `i` icon; hover or focus it for the hint (comma
  separated lists, CIDR form, accepted targets).
- Environment probes in Diagnostics (interfaces, DNS, OS version) still use
  the OS commands (`ipconfig`, `scutil`, `ipconfig`/`/etc/resolv.conf`) — they
  are always present, so there is nothing to install.
- ICMP Discovery is IPv4 only; MTR and Diagnostics accept IPv6 (including
  `[::1]:443`).

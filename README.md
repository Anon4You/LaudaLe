<p align="center">
  <img src="logo/laudale.png" alt="LaudaLe" width="420">
</p>

<p align="center">
  <b>SMS, call and WhatsApp bomber for Termux.</b><br>
  An OTP flood console for stress-testing numbers you own — one Go binary, no
  runtime dependencies, a phone-sized TUI that also runs on Linux and macOS.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/version-1.0-informational?style=flat-square" alt="version">
  <img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="license">
  <img src="https://img.shields.io/badge/go-1.27%2B-00add8?style=flat-square&logo=go&logoColor=white" alt="go">
  <img src="https://img.shields.io/badge/binary-~8%20MB-8b5cf6?style=flat-square" alt="size">
  <img src="https://img.shields.io/badge/platform-Termux%20%7C%20Linux%20%7C%20macOS-3ddc84?style=flat-square&logo=android&logoColor=white" alt="platforms">
</p>

> Use LaudaLe only on numbers you own or have written permission to test.
> Pointing it at anyone else is abuse, is illegal in most jurisdictions, and
> gets that number blocked. See [SECURITY.md](SECURITY.md).

## Overview

LaudaLe is an SMS, call and WhatsApp bomber. One number in, and every endpoint
in the bank fires that number an OTP or verification call of its own — 212
request configurations with different methods, headers, body templates and
pacing, so the flood arrives from every direction at once.

It is built for a phone first: every control is a tap target, the layout
reflows instead of scrolling sideways, and the whole thing is one statically
linked binary. Point it at a number you own to see which verification flows are
still alive and how hard you can push before the carrier throttles you.

## Highlights

**Bank**

- 212 endpoints that each send a code: 149 SMS, 52 call, 11 WhatsApp, 24 relay.
- Four modes — `sms`, `call`, `whatsapp`, `mix` — switchable without leaving the
  screen.
- Multiple targets at once, one worker pool per number, up to 64 workers each.
- Endpoints that keep failing are parked and revived on a timer instead of being
  hammered.

**Interface**

- Phone-shaped TUI: tappable controls, wheel scrolling, layout tiers at 76 and
  110 columns.
- Fifteen themes with live preview — the screen repaints as you move, nothing is
  written until you commit.
- Per-endpoint request / accepted / failed counters, acceptance gauge and
  throughput sparkline, so the honest picture is always on screen.

**Behaviour**

- Country detected from your IP at every launch; a manual pick overrides it for
  the session and is not stored.
- Optional proxy rotation and JSONL logging.
- Headless mode for scripted runs.

## Install

### Termux / Android (recommended)

LaudaLe is available from the [TermuxVoid repository](https://termuxvoid.github.io):

```sh
pkg install laudale
```

Or install the latest release binary directly:

```sh
pkg install curl tar
curl -fsSL https://raw.githubusercontent.com/Anon4You/LaudaLe/main/install.sh | sh
laudale --version
```

The installer picks the right Android ABI (aarch64, armv7, x86_64, i686),
verifies the release checksum, and installs into `$PREFIX/bin` without `sudo`.

### Linux and macOS

The same one-liner works there. Prebuilt assets cover Linux x86_64/aarch64 and
macOS arm64; anything else falls back to a source build. Pin a release with
`LAUDALE_VERSION=vX.Y.Z`, or set `FORCE_BUILD=1` to skip the prebuilts.

```sh
curl -fsSL https://raw.githubusercontent.com/Anon4You/LaudaLe/main/install.sh | sh
```

### Build from source

```sh
git clone https://github.com/Anon4You/LaudaLe.git
cd LaudaLe
go build -trimpath -ldflags "-s -w" -o laudale .
```

## Usage

```sh
laudale                                                      # interactive TUI
laudale --list                                               # print the endpoint bank
laudale --dry-run --category sms                             # show the requests it would build
laudale --targets 9876543210 --category call --duration 60s   # headless run
```

### Interface

Four screens, reached from the bottom bar with `tab`, `shift+tab`, `←` or `→`
(and by tapping):

| screen | contents |
|---|---|
| **FIRE** | country chip, target field, mode chips with live counts, workers, relay toggle, fire button, recent log |
| **LIVE** | requests sent / accepted / failed, dead endpoints, acceptance gauge, throughput sparkline, per-target totals, request log with latency |
| **APIS** | every endpoint with its counters; type to filter, tap a row to inspect |
| **HELP** | controls and bank summary |

The version line in the header is a button: tapping it opens **About**, with the
build, the endpoint counts and the repository address. A disclaimer is shown on
launch — `enter` or a tap on **accept** continues, **cancel and quit** (`esc`,
`q`) exits.

### Keys

| key | action |
|---|---|
| type digits | target(s), space or comma separated for several |
| `enter` | fire |
| `s` `c` `w` `m` | sms / call / whatsapp / mix |
| `[` `]` | workers per target (1–64) |
| `r` | include relay endpoints |
| `tab` / `shift+tab` / `→` / `←` | next / previous screen |
| `C` | country picker |
| `t` | theme picker |
| `?` / `h` | help screen |
| `x` | stop everything (asks first) |
| `↑` `↓` `pgup` `pgdown` | scroll the current list |
| `esc` | close a dialog, clear the APIS filter, revert an uncommitted theme |
| `ctrl+u` | clear the target field |
| `ctrl+l` | clear the request log |
| `q` | quit (asks first while targets run) |

### Flags

| flag | default | meaning |
|---|---|---|
| `--targets` | – | numbers to fire headless |
| `--category` | `sms` | `sms` `call` `whatsapp` `mix` |
| `--workers` | `15` | concurrent workers per target |
| `--duration` | `0` | headless run time (`60s`); `0` runs until ctrl-c |
| `--refill` | `30s` | wait before reviving dead endpoints |
| `--dead-threshold` | `2` | failed hits before an endpoint is parked |
| `--relay` | off | include relay endpoints |
| `--proxies` | – | file of `ip:port`, rotated per request |
| `--log` | – | append results as JSONL |
| `--country` | IP lookup | ISO code, dial code or name, for headless runs |
| `--theme` | `mocha` | `mocha` `nord` `dracula` `rosepine` `latte` `hacker` `amber` `macchiato` `tokyo` `kanagawa` `everforest` `solarized` `onedark` `synthwave` `mono` |
| `--dry-run` | off | print the built requests, send nothing |
| `--list` | off | print the endpoint bank and exit |
| `--version` | off | print the version and exit |

The theme choice is saved to `$HOME/.config/laudale/theme`
(`$XDG_CONFIG_HOME` wins when set).

## Security

What LaudaLe writes, what leaves the device, and how releases are verified is in
[SECURITY.md](SECURITY.md).

## License

MIT — see [LICENSE](LICENSE). © 2026 Alienkrishn [Anon4You].

Endpoints belong to their operators; removal requests go through
[NOTICE.md](NOTICE.md).

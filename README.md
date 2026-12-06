# 🪑 orro — control your standing desk from the terminal

![orro logo](.github/orro-logo.png)

> A snappy CLI for Orro and other Tuya-based standing desks. Move up, down, hit a preset, or drive to an exact height — all without leaving your shell.

[![Go](https://img.shields.io/badge/go-1.22+-00ADD8?logo=go)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/yashiels/orro-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/yashiels/orro-cli/actions)

---

## Features

- **Single static binary** — no Python runtime, virtualenv, or pip required; ships via Homebrew
- **LAN-first control** — native Tuya protocol with Smart Life app API fallback
- **Tuya v3.3 + v3.4 native** — implements AES-128-ECB and HMAC-SHA256 session negotiation directly; no tinytuya dependency
- **Exact height targeting** — `orro height 110` drives the desk to 110 cm and stops; no manual hold required
- **Memory presets** — `orro sit` / `orro stand` recall named slots; `orro goto mem2` hits any slot directly
- **1Password integration** — reads all credentials from your vault when the `op` CLI is present; no plain-text secrets needed
- **Machine-readable output** — every command supports `--output json` for scripting and status bars
- **Zero-friction setup** — `orro config init` walks you through credentials interactively

---

## Install

### Homebrew (recommended)

```bash
brew install yashiels/tap/orro
```

This auto-taps `yashiels/tap` and keeps `orro` updated with `brew upgrade`.

### Pre-built binary

Download from [Releases](https://github.com/yashiels/orro-cli/releases):

```bash
# Replace VERSION with the release tag (e.g. 0.2.0)
VERSION=0.2.0

# macOS Apple Silicon
curl -LO "https://github.com/yashiels/orro-cli/releases/download/v${VERSION}/orro_${VERSION}_darwin_arm64.tar.gz"
tar xzf "orro_${VERSION}_darwin_arm64.tar.gz"
sudo mv orro /usr/local/bin/

# macOS Intel
curl -LO "https://github.com/yashiels/orro-cli/releases/download/v${VERSION}/orro_${VERSION}_darwin_amd64.tar.gz"
tar xzf "orro_${VERSION}_darwin_amd64.tar.gz"
sudo mv orro /usr/local/bin/

# Linux amd64
curl -LO "https://github.com/yashiels/orro-cli/releases/download/v${VERSION}/orro_${VERSION}_linux_amd64.tar.gz"
tar xzf "orro_${VERSION}_linux_amd64.tar.gz"
sudo mv orro /usr/local/bin/
```

### From source

```bash
git clone https://github.com/yashiels/orro-cli.git
cd orro-cli
go install ./cmd/orro/
```

---

## Quick Start

```bash
# First-time setup — follow the prompts
orro config init

# Check connection and current height
orro status

# Go to your standing position
orro stand

# Go to your sitting position
orro sit

# Drive to an exact height
orro height 110
```

---

## Commands

### Desk control

| Command              | Description                                                     |
|----------------------|-----------------------------------------------------------------|
| `orro status`        | Show desk height, connection path, and protocol in use         |
| `orro up`            | Move desk up continuously (send `orro stop` to halt)           |
| `orro down`          | Move desk down continuously (send `orro stop` to halt)         |
| `orro stop`          | Stop any in-progress desk movement                             |
| `orro sit`           | Recall the configured sit preset (default: `mem1`)             |
| `orro stand`         | Recall the configured stand preset (default: `mem3`)           |
| `orro goto <slot>`   | Recall a specific memory slot — `mem1`, `mem2`, `mem3`, `mem4` |
| `orro height <cm>`   | Drive desk to an exact height in centimetres, then stop        |
| `orro presets`       | Show preset mapping and the heights stored in each device slot |

### Configuration

| Command               | Description                                                    |
|-----------------------|----------------------------------------------------------------|
| `orro login`          | Scan a Smart Life QR code and sync desk credentials |
| `orro config init`    | Interactive first-time setup wizard; prints a template if not a TTY |
| `orro config show`    | Print current resolved config (secrets redacted)              |
| `orro config path`    | Print the config file path in use                             |
| `orro config set`     | Write individual config values (see flags below)              |

`orro config set` flags:

```
--device-id       Tuya device ID
--local-key       Device local encryption key (required for LAN)
--lan-ip          Device LAN IP address
--lan-version     Tuya LAN protocol version (e.g. 3.4)
```

### Global flags

| Flag                    | Description                                               |
|-------------------------|-----------------------------------------------------------|
| `--output table\|json`  | Output format — `table` (human) or `json` (machine)      |
| `--json`                | Shorthand alias for `--output json`                       |
| `--verbose`, `-v`       | Print debug information (connection steps, raw responses) |
| `--quiet`, `-q`         | Suppress informational banners                            |
| `--config <path>`       | Use a custom config file path                             |
| `--version`             | Print version and exit                                    |

---

## Configuration

### Priority order

Settings are resolved in this order (highest wins):

1. CLI flags (`--config`, etc.)
2. Environment variables (`ORRO_*`)
3. TOML config file (`~/.config/orro/config.toml`)
4. 1Password vault (`OpenClaw` → `Tuya IoT Platform`)
5. Built-in defaults

### Config file

Default location: `~/.config/orro/config.toml` (created with `0600` permissions).
Override with `ORRO_CONFIG` or `--config <path>`.

Smart Life sessions are stored separately at `os.UserConfigDir()/orro/session.json` with `0600` permissions: `~/Library/Application Support/orro/session.json` on macOS, or `$XDG_CONFIG_HOME/orro/session.json` (default `~/.config/orro/session.json`) on Linux. The installation ID is reused across logins. Sessions are not stored in 1Password; on expiry, run `orro login` again.

```toml
device_id = "your_device_id"

# Required for LAN control
local_key = "your_local_key"
lan_ip = "192.168.10.95"
lan_version = "3.4"

[presets]
sit = "mem1"
stand = "mem3"
```

### Environment variables

| Variable             | Config field     |
|----------------------|------------------|
| `ORRO_DEVICE_ID`     | `device_id`      |
| `ORRO_LOCAL_KEY`     | `local_key`      |
| `ORRO_LAN_IP`        | `lan_ip`         |
| `ORRO_LAN_VERSION`   | `lan_version`    |
| `ORRO_CONFIG`        | config file path |

Advanced JSON overrides: `ORRO_LAN_DP_MAP` (JSON object of DP codes), `ORRO_PRESETS` (JSON object of preset mappings).

### 1Password integration

When the `op` CLI is installed and signed in, `orro` reads credentials automatically from `OpenClaw` → `Tuya IoT Platform`. Expected field names:

| 1Password field  | Config field     |
|------------------|------------------|
| `Device ID`      | `device_id`      |
| `Local Key`      | `local_key`      |
| `LAN IP`         | `lan_ip`         |
| `LAN Version`    | `lan_version`    |
| `LAN DP Map`     | `lan_dps` (JSON) |
| `Presets`        | `presets` (JSON) |

No config file is needed when 1Password is configured.

---

## Getting device credentials

Run `orro login`, scan the terminal QR code with Smart Life, and confirm in the app. Login saves the session and syncs only `device_id`, `local_key`, and `product_id` to the effective TOML file, preserving unrelated settings.

With `product_id` configured, exactly one device must match it across all homes. Without it, the account must contain exactly one device. Ambiguous recovery lists device names, IDs and product IDs, returns an error, and leaves the TOML file unchanged. Login does not move the desk.

You can also set a device ID and local key with `orro config init`. Desk commands require a device ID; the local key is required only for LAN control. Keep these credentials private.

---

## How It Works

### LAN control

`orro` connects directly to the desk on TCP port 6668 using its device ID and local key. If LAN fails, it uses the session created by `orro login` to call the Smart Life Android app API. A successful LAN operation does not load the session. `orro presets` reads app DP 159/155 when LAN does not provide device memory heights or the selected memory slot.

### Tuya LAN protocol

The LAN path implements the Tuya binary protocol directly:

- **v3.3** — AES-128-ECB encrypted JSON with CRC32 packet checksum
- **v3.4** — session key negotiation (3-message exchange), then AES-128-ECB with HMAC-SHA256 packet authentication
- **UDP discovery** — listens on ports 6666/6667 for device broadcasts when no `lan_ip` is configured

### Height targeting

`orro height <cm>` issues a move command then polls `height_display` (DP 152 by default) at 500 ms intervals until the desk reaches the target within ±5 mm, then sends stop. The initial status chooses the transport for movement, every poll and the deferred stop.

### DP codes

Default DP codes are tuned for Orro desks (Tuya category `sjz`). Most Tuya-based standing desks use the same codes. Override via `ORRO_LAN_DP_MAP` (JSON) or a `[lan_dps]` section in the config file.

---

## Development

```bash
git clone https://github.com/yashiels/orro-cli.git
cd orro-cli

go build ./cmd/orro/         # build
go test ./...                # test
go vet ./...                 # vet
make build                   # build with version ldflags
make release                 # cross-compile all targets
```

### Release process

Merge both the IoT-cloud removal (#27) and app API fallback (#28) before creating a release tag.

Push a `v*` tag. The release workflow cross-compiles for Darwin (amd64/arm64), Linux (amd64/arm64), and Windows (amd64), creates a GitHub release with tarballs, then dispatches a tap update to `yashiels/homebrew-tap`.

---

## Supported Desks

Tested with **Orro** standing desks. Should work with any Tuya-based standing desk that exposes standard movement and height DPs. Not affiliated with Orro or Tuya.

---

## License

MIT — [Yashiel Sookdeo](https://github.com/yashiels)

The Smart Life signer and wire protocol are ported from tuya-mobile 1.2.0 (MIT). See [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).

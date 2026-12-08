# Tradebird CLI

Manage your Tradebird workspace from a terminal or coding assistant. Sign in to inspect company settings and agents, manage agent projects, or use typed API commands in scripts.

## Install

### Windows PowerShell

```powershell
irm https://github.com/tradebird-ai/tradebird-cli/releases/latest/download/install.ps1 | iex
```

### macOS or Linux

```sh
curl -fsSL https://github.com/tradebird-ai/tradebird-cli/releases/latest/download/install.sh | sh
```

The installer selects the binary for your machine, verifies its SHA-256
checksum, and installs it for your user account. On macOS or Linux, follow the
installer’s PATH instructions if the command is unavailable in your current
terminal.

```sh
tradebird --version
```

For a manual install, download the archive from [GitHub Releases](https://github.com/tradebird-ai/tradebird-cli/releases),
verify it against `SHA256SUMS`, and extract the executable to a directory on your
`PATH`.

## Sign in

```sh
tradebird login
tradebird workspace
tradebird agents list
```

Sign-in opens a browser to choose your company and approve permissions. Allow
agent read access to list your agents. The CLI stores credentials in your
operating system's credential store. Use `tradebird logout` to disconnect.

Use a separate profile if you work with more than one company.

```sh
tradebird login --profile second-company
tradebird workspace --profile second-company
```

By default, the CLI connects to `https://api.tradebird.ai`. To override the API
URL, use `--api-url` or set `TRADEBIRD_API_URL`. The flag takes priority, followed
by the environment variable and the URL saved in your profile.

Local Python agent projects also require the separate `tradebird-agents` runtime. Follow the project starter’s README for the wheels it needs.

## Install for scripts and coding agents

Pin the release with `TRADEBIRD_VERSION`, set `TRADEBIRD_INSTALL_DIR` to an
explicit directory, and set `TRADEBIRD_NO_MODIFY_PATH=1` to leave PATH settings
alone. The installer prints the executable’s path.

```sh
curl -fsSL https://github.com/tradebird-ai/tradebird-cli/releases/download/v0.1.1/install.sh |
  env TRADEBIRD_VERSION=0.1.1 TRADEBIRD_INSTALL_DIR="$PWD/bin" TRADEBIRD_NO_MODIFY_PATH=1 sh
./bin/tradebird --version
```

```powershell
$env:TRADEBIRD_VERSION = '0.1.1'
$env:TRADEBIRD_INSTALL_DIR = Join-Path $PWD 'bin'
$env:TRADEBIRD_NO_MODIFY_PATH = '1'
irm https://github.com/tradebird-ai/tradebird-cli/releases/download/v0.1.1/install.ps1 | iex
.\bin\tradebird.exe --version
```

The install step runs without sign-in. For workspace access, ask the user to
complete the browser sign-in, or use an authorized API key supplied through
`TRADEBIRD_API_KEY` in your environment.

## Build from source

With Go 1.26.1 or newer, run `go build ./cmd/tradebird`. On Windows the executable is `tradebird.exe`.

Run `go test ./...` for the CLI tests. To build release archives and checksums, run `python scripts/build-release.py --version VERSION`.

[Tradebird developer docs](https://tradebird.ai/en/docs) · [Contact Tradebird](https://tradebird.ai/en/contact)

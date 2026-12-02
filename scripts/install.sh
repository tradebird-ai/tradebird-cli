#!/bin/sh
# Install a Tradebird CLI release from GitHub.
set -eu

fail() {
    printf 'Tradebird: %s\n' "$*" >&2
    exit 1
}

case "$(uname -s)" in
    Darwin) system=darwin ;;
    Linux) system=linux ;;
    *) fail "Use install.ps1 on Windows. This installer supports macOS and Linux." ;;
esac
case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) fail "This CPU architecture has no Tradebird CLI release." ;;
esac
command -v curl >/dev/null 2>&1 || fail "Install curl and try again."

repository=https://github.com/tradebird-ai/tradebird-cli/releases
version_pattern='[0-9]+[.][0-9]+[.][0-9]+(-[A-Za-z0-9.-]+)?'
version=${TRADEBIRD_VERSION:-}
version=${version#v}
if [ -n "$version" ]; then
    printf '%s\n' "$version" | grep -Eq "^$version_pattern\$" ||
        fail "Set TRADEBIRD_VERSION to a release version such as 0.1.0."
    checksums_url="$repository/download/v$version/SHA256SUMS"
else
    checksums_url="$repository/latest/download/SHA256SUMS"
fi
checksums=$(curl -fsSL "$checksums_url") || fail "Could not download the release checksums."
suffix="_${system}_${arch}.tar.gz"
record=$(printf '%s\n' "$checksums" | awk -v suffix="$suffix" -v version="$version" -v pattern="$version_pattern" '
    NF == 2 && length($1) == 64 && $1 ~ /^[[:xdigit:]]+$/ {
        filename = $2
        if (substr(filename, 1, 10) != "tradebird_" ||
            substr(filename, length(filename) - length(suffix) + 1) != suffix) next
        release = substr(filename, 11, length(filename) - length(suffix) - 10)
        if (release ~ ("^" pattern "$") && (version == "" || release == version)) {
            row = tolower($1) " " filename " " release
            count++
        }
    }
    END { if (count != 1) exit 1; print row }
') || fail "Could not find one release archive for $system/$arch."
# These fields contain only the validated checksum, asset name and release version.
expected=${record%% *}
asset_and_version=${record#* }
asset=${asset_and_version%% *}
version=${asset_and_version#* }

install_dir=${TRADEBIRD_INSTALL_DIR:-"$HOME/.local/bin"}
mkdir -p -- "$install_dir"
install_dir=$(cd -- "$install_dir" && pwd -P)
[ ! -d "$install_dir/tradebird" ] || fail "Choose an install directory without a tradebird subdirectory."
work_dir=$(mktemp -d "$install_dir/.tradebird-install.XXXXXXXX")
cleanup() {
    rm -f -- "$work_dir/$asset" "$work_dir/tradebird" "$work_dir/LICENSE" "$work_dir/THIRD_PARTY_NOTICES"
    rmdir -- "$work_dir"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
curl -fsSL "$repository/download/v$version/$asset" -o "$work_dir/$asset" ||
    fail "Could not download Tradebird CLI $version."
if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum < "$work_dir/$asset")
elif command -v shasum >/dev/null 2>&1; then
    actual=$(shasum -a 256 < "$work_dir/$asset")
else
    fail "Install sha256sum or shasum and try again."
fi
[ "${actual%% *}" = "$expected" ] || fail "The download failed SHA-256 verification."

tar -xzf "$work_dir/$asset" -C "$work_dir" tradebird LICENSE THIRD_PARTY_NOTICES
chmod 0755 "$work_dir/tradebird"
mkdir -p -- "$install_dir/tradebird-licenses"
mv -f -- "$work_dir/LICENSE" "$work_dir/THIRD_PARTY_NOTICES" "$install_dir/tradebird-licenses/"
mv -f -- "$work_dir/tradebird" "$install_dir/tradebird"
printf 'Installed Tradebird CLI %s to %s\n' "$version" "$install_dir/tradebird"

if [ "${TRADEBIRD_NO_MODIFY_PATH:-}" = 1 ]; then
    exit 0
fi
case ":${PATH}:" in
    *":$install_dir:"*) exit 0 ;;
esac
# Quote the path for a shell profile, including spaces or single quotes.
quoted_dir=$(printf '%s' "$install_dir" | sed "s/'/'\\\\''/g")
path_line="export PATH='$quoted_dir':\"\$PATH\""
shell=${SHELL:-sh}
case "${shell##*/}" in
    bash)
        profile="$HOME/.bashrc"
        if [ "$system" = darwin ]; then
            profile="$HOME/.bash_profile"
        fi
        ;;
    zsh) profile="${ZDOTDIR:-$HOME}/.zshrc" ;;
    sh|dash|ksh) profile="$HOME/.profile" ;;
    fish)
        printf "Run this in fish to use Tradebird now and in new terminals:\n  fish_add_path '%s'\n" "$quoted_dir"
        exit 0
        ;;
    *) profile= ;;
esac
if [ -n "$profile" ]; then
    if grep -Fqx -- "$path_line" "$profile" 2>/dev/null ||
        printf '\n# Tradebird CLI\n%s\n' "$path_line" >> "$profile"; then
        printf 'Tradebird will be on your PATH the next time your shell reads %s.\n' "$profile"
    fi
fi
printf 'To use Tradebird in this terminal, run:\n  %s\n' "$path_line"

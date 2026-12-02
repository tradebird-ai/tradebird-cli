#!/bin/sh
# Smoke-test the shipped CLI installer against local release assets.
set -eu

assets=$(cd "${1:?Pass the CLI release asset directory}" && pwd -P)
version=${2:?Pass the expected release version}
temporary_parent=$(cd "${TMPDIR:-/tmp}" && pwd -P)
temporary=$(mktemp -d "$temporary_parent/tradebird-install-test.XXXXXXXX")
trap 'rm -rf -- "$temporary"' EXIT
mkdir "$temporary/mock" "$temporary/profile"
cat > "$temporary/mock/curl" <<'MOCK'
#!/bin/sh
set -eu
[ "$1" = -fsSL ]
repository=https://github.com/tradebird-ai/tradebird-cli/releases
case "$2" in
    "$repository"/*) printf '%s\n' "${2#"$repository"}" >> "$TEST_REQUESTS" ;;
    *) exit 1 ;;
esac
asset=${2##*/}
if [ "$#" = 2 ]; then
    cat "$TEST_ASSETS/$asset"
elif [ "$3" = -o ]; then
    if [ "${TEST_CORRUPT:-}" = 1 ]; then
        printf 'corrupted download\n' > "$4"
    else
        cp "$TEST_ASSETS/$asset" "$4"
    fi
else
    exit 1
fi
MOCK
chmod +x "$temporary/mock/curl"
export PATH="$temporary/mock:$PATH"
export TEST_ASSETS="$assets" TEST_REQUESTS="$temporary/requests"
export TRADEBIRD_INSTALL_DIR="$temporary/Tradebird's tools"
export SHELL=/bin/zsh ZDOTDIR="$temporary/profile"
unset TRADEBIRD_VERSION TRADEBIRD_NO_MODIFY_PATH

sh < "$assets/install.sh"
binary="$TRADEBIRD_INSTALL_DIR/tradebird"
[ "$("$binary" --version)" = "tradebird version $version" ]
[ -s "$TRADEBIRD_INSTALL_DIR/tradebird-licenses/THIRD_PARTY_NOTICES" ]
[ "$(sed -n '1p' "$TEST_REQUESTS")" = /latest/download/SHA256SUMS ]
[ "$(sh -c '. "$ZDOTDIR/.zshrc"; tradebird --version')" = "tradebird version $version" ]

export TRADEBIRD_VERSION="v$version" TRADEBIRD_NO_MODIFY_PATH=1
cp "$ZDOTDIR/.zshrc" "$temporary/zshrc-before"
cp "$binary" "$temporary/binary-before"
sh "$assets/install.sh"
[ "$(sed -n '3p' "$TEST_REQUESTS")" = "/download/v$version/SHA256SUMS" ]
cmp "$ZDOTDIR/.zshrc" "$temporary/zshrc-before"
if TEST_CORRUPT=1 sh "$assets/install.sh" > "$temporary/error" 2>&1; then
    echo 'The installer accepted a corrupt archive.' >&2
    exit 1
fi
grep -Fq 'failed SHA-256 verification' "$temporary/error"
cmp "$binary" "$temporary/binary-before"
echo 'Shell installer passed latest, pinned reinstall, PATH setup and bad checksum tests.'

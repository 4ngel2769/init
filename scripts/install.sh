#!/bin/sh
# install.sh — fetch and run the latest init release binary.
#
#   curl -fsSL https://raw.githubusercontent.com/4ngel2769/init/master/scripts/install.sh | sh
#   wget -qO- https://raw.githubusercontent.com/4ngel2769/init/master/scripts/install.sh | sh
#
# Downloads the matching linux binary, verifies it against checksums.txt and
# runs it. Pass arguments through after the script, e.g. `| sh -- --cli`.
set -eu

repo="4ngel2769/init"
base="https://github.com/$repo/releases/latest/download"
work="${TMPDIR:-/tmp}/init-install.$$"
mkdir -p "$work"
trap 'rm -rf "$work"' EXIT INT TERM

dl() {
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$1" -o "$2"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$2" "$1"
    else
        echo "install.sh: need curl or wget" >&2
        exit 1
    fi
}

case "$(uname -m)" in
    x86_64|amd64)  asset="init-linux-amd64" ;;
    aarch64|arm64) asset="init-linux-arm64" ;;
    *) echo "install.sh: unsupported architecture $(uname -m)" >&2; exit 1 ;;
esac

dl "$base/$asset" "$work/$asset"
dl "$base/checksums.txt" "$work/checksums.txt"

# Verify before running. checksums.txt holds "<sha256>  <name>" lines.
expected=$(awk -v f="$asset" '$2 == f { print $1 }' "$work/checksums.txt")
if [ -z "$expected" ]; then
    echo "install.sh: $asset not listed in checksums.txt" >&2
    exit 1
fi
actual=$(sha256sum "$work/$asset" | awk '{ print $1 }')
if [ "$actual" != "$expected" ]; then
    echo "install.sh: checksum mismatch for $asset" >&2
    exit 1
fi

chmod +x "$work/$asset"
exec "$work/$asset" "$@"

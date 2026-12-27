#!/bin/sh
# install-pwsh.sh - install PowerShell from the official release tarball.
#
# Installs the latest stable release under ~/.local/share/powershell and links
# ~/.local/bin/pwsh, so no root access or distribution package repo is needed.
set -eu

if command -v pwsh >/dev/null 2>&1; then
    echo "PowerShell is already installed: $(command -v pwsh)"
    exit 0
fi

case "$(uname -m)" in
    x86_64|amd64) arch=x64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "install-pwsh.sh: unsupported architecture $(uname -m)" >&2; exit 1 ;;
esac

dl() {
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$1" -o "$2"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$2" "$1"
    else
        echo "install-pwsh.sh: need curl or wget" >&2
        exit 1
    fi
}

if command -v curl >/dev/null 2>&1; then
    version=$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
        https://github.com/PowerShell/PowerShell/releases/latest |
        sed -n 's#.*/tag/v\{0,1\}##p')
else
    version=$(wget -qO- https://api.github.com/repos/PowerShell/PowerShell/releases/latest |
        sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)
fi
if [ -z "$version" ]; then
    echo "install-pwsh.sh: could not find the latest PowerShell release" >&2
    exit 1
fi

url="https://github.com/PowerShell/PowerShell/releases/download/v$version/powershell-$version-linux-$arch.tar.gz"
dest="${XDG_DATA_HOME:-$HOME/.local/share}/powershell/$version"
bin="$HOME/.local/bin"
work="${TMPDIR:-/tmp}/init-pwsh.$$"
mkdir -p "$work" "$dest" "$bin"
trap 'rm -rf "$work"' EXIT INT TERM

echo "Downloading PowerShell $version for linux-$arch"
dl "$url" "$work/pwsh.tar.gz"
tar -xzf "$work/pwsh.tar.gz" -C "$dest"
chmod +x "$dest/pwsh"
ln -sf "$dest/pwsh" "$bin/pwsh"
echo "Installed PowerShell $version to $bin/pwsh"

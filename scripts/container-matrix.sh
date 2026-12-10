#!/usr/bin/env bash
# Runs the init binary inside one container per first-class distro family and
# checks that detection agrees with the image.
#
# This is a smoke test of the real binary, not of the Go packages: the unit
# tests already run on the host. What only a container can prove is that
# /etc/os-release parsing, package-manager detection and the catalog load work
# on a machine that actually is Arch, Debian, Ubuntu, Fedora or Alpine.
#
# Usage:
#   scripts/container-matrix.sh            # every family
#   scripts/container-matrix.sh arch alpine
#   ENGINE=podman scripts/container-matrix.sh
set -euo pipefail

cd "$(dirname "$0")/.."

ENGINE="${ENGINE:-}"
if [[ -z "$ENGINE" ]]; then
    if command -v docker >/dev/null 2>&1; then
        ENGINE=docker
    elif command -v podman >/dev/null 2>&1; then
        ENGINE=podman
    else
        echo "container-matrix: docker or podman is required" >&2
        exit 1
    fi
fi

# image|expected distro id|expected family|expected package manager
CASES=(
    "archlinux:latest|arch|arch|pacman"
    "debian:stable-slim|debian|debian|apt"
    "ubuntu:24.04|ubuntu|debian|apt"
    "fedora:latest|fedora|fedora|dnf"
    "alpine:latest|alpine|alpine|apk"
)

if [[ $# -gt 0 ]]; then
    selected=()
    for want in "$@"; do
        for c in "${CASES[@]}"; do
            image="${c%%|*}"
            if [[ "$image" == *"$want"* ]]; then
                selected+=("$c")
            fi
        done
    done
    CASES=("${selected[@]}")
fi

if [[ ${#CASES[@]} -eq 0 ]]; then
    echo "container-matrix: no matching image" >&2
    exit 1
fi

mkdir -p dist
echo "==> building linux binary"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/init-linux-amd64 ./cmd/init

failures=0
for c in "${CASES[@]}"; do
    IFS='|' read -r image distro family pm <<<"$c"
    echo
    echo "==> $image"
    out=$("$ENGINE" run --rm -v "$(pwd)/dist/init-linux-amd64:/usr/local/bin/init:ro" "$image" \
        sh -c 'init --detect; init --version; init --no-bank --list >/dev/null')
    echo "$out"
    for want in "($distro)" "family   $family" "package  " ; do
        if [[ "$want" == "package  " ]]; then
            if ! grep -q "package .*($pm)" <<<"$out"; then
                echo "  !! expected package manager $pm" >&2
                failures=$((failures + 1))
            fi
            continue
        fi
        if ! grep -qF "$want" <<<"$out"; then
            echo "  !! expected $want" >&2
            failures=$((failures + 1))
        fi
    done
done

echo
if [[ $failures -gt 0 ]]; then
    echo "container-matrix: $failures mismatch(es)" >&2
    exit 1
fi
echo "container-matrix: all families passed"

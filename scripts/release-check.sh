#!/usr/bin/env bash
# The release gate. Nothing is tagged until this is green.
#
# Usage:
#   scripts/release-check.sh          # checks + cross builds
#   scripts/release-check.sh --full   # also runs the container matrix
#   scripts/release-check.sh --tag v0.2.0   # checks, then tags if green
#
# The tag step is deliberately last and refuses to run when any check failed,
# so a tag always names a commit that passed every gate.
set -euo pipefail

cd "$(dirname "$0")/.."

if ! command -v go >/dev/null 2>&1; then
    echo "release-check: go is not on PATH" >&2
    exit 1
fi

full=0
tag=""
while [[ $# -gt 0 ]]; do
    case "$1" in
    --full) full=1 ;;
    --tag)
        tag="${2:-}"
        if [[ -z "$tag" ]]; then
            echo "release-check: --tag needs a name" >&2
            exit 2
        fi
        shift
        ;;
    *)
        echo "release-check: unknown argument $1" >&2
        exit 2
        ;;
    esac
    shift
done

fail=0
step() {
    local name="$1"
    shift
    echo "==> $name"
    if ! "$@"; then
        echo "  !! $name failed" >&2
        fail=1
    fi
}

step "gofmt" bash -c 'test -z "$(gofmt -l .)" || { gofmt -l .; false; }'
step "go vet" go vet ./...
step "go test" go test ./...
step "build linux/amd64" env GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/init-linux-amd64 ./cmd/init
step "build linux/arm64" env GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o dist/init-linux-arm64 ./cmd/init
step "build windows/amd64 (dev machines)" env GOOS=windows GOARCH=amd64 go build -trimpath -o dist/init-windows-amd64.exe ./cmd/init

if [[ $full -eq 1 ]]; then
    step "container matrix" scripts/container-matrix.sh
fi

if [[ $fail -ne 0 ]]; then
    echo "release-check: NOT ready" >&2
    exit 1
fi

if [[ -n "$tag" ]]; then
    if [[ -n "$(git status --porcelain)" ]]; then
        echo "release-check: working tree is dirty, refusing to tag" >&2
        exit 1
    fi
    git tag -a "$tag" -m "init $tag"
    echo "release-check: tagged $tag"
fi

echo "release-check: ready"

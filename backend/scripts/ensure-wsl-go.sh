#!/usr/bin/env bash
set -euo pipefail

GO_ROOT="${GO_ROOT:-$HOME/.local/go}"
GO_BIN="$GO_ROOT/bin/go"

if [[ -x "$GO_BIN" ]]; then
  "$GO_BIN" version
  exit 0
fi

if command -v go >/dev/null 2>&1; then
  go version
  exit 0
fi

echo "Installing Go 1.25.0 to $GO_ROOT (no sudo)..."
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/go.tgz" https://go.dev/dl/go1.25.0.linux-amd64.tar.gz
rm -rf "$GO_ROOT"
mkdir -p "$(dirname "$GO_ROOT")"
tar -C "$(dirname "$GO_ROOT")" -xzf "$tmp/go.tgz"
"$GO_BIN" version

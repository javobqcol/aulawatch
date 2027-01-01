#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Cross-compile aulawatch-agent-win.exe from Linux (zero external Go deps).
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
mkdir -p "${DIR}/dist"

cd "$DIR"
echo "==> Running unit tests..."
go test -v ./...

echo "==> Building Windows amd64 binary (GUI subsystem, stripped)..."
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w -H=windowsgui" \
    -o "${DIR}/dist/aulawatch-agent-win.exe" .

ls -lh "${DIR}/dist/aulawatch-agent-win.exe"
echo "✔ Built ${DIR}/dist/aulawatch-agent-win.exe"

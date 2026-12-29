#!/usr/bin/env bash
# Build release binaries into dist/. Usage: ./build.sh v0.1.0
set -euo pipefail
cd "$(dirname "$0")"
version="${1:?version required, for example v0.1.0}"
rm -rf dist && mkdir dist
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$version" -o "dist/duet-linux-$arch" .
done
(cd dist && sha256sum duet-linux-* >checksums.txt)

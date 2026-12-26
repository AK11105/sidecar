#!/usr/bin/env sh
# Builds release archives for every supported platform into dist/.
# Usage: scripts/build-release.sh v0.1.0
set -eu
VERSION="${1:?usage: build-release.sh <version>}"
rm -rf dist && mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  name="sidecar_${os}_${arch}"
  work="dist/$name"; mkdir -p "$work"
  exe=sidecar; [ "$os" = windows ] && exe=sidecar.exe
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X github.com/AK11105/sidecar/internal/api.Version=$VERSION" \
    -o "$work/$exe" ./cmd/sidecar
  cp README.md CHANGELOG.md "$work/"
  [ -f LICENSE ] && cp LICENSE "$work/"
  if [ "$os" = windows ]; then
    (cd "$work" && zip -qr "../$name.zip" .)
  else
    tar -C "$work" -czf "dist/$name.tar.gz" .
  fi
  rm -rf "$work"
done
cp install.sh install.ps1 dist/
(cd dist && sha256sum * > checksums.txt)
ls -l dist

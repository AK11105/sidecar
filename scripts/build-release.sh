#!/usr/bin/env sh
# Builds Sidecar's command-line archives into dist/: one for each system
# that the install scripts, Homebrew and Scoop use. scripts/build-installers.sh
# then builds the downloads most people want from these.
# Usage: scripts/build-release.sh v0.2.0
set -eu
VERSION="${1:?usage: build-release.sh <version>}"
rm -rf dist && mkdir -p dist
bin="$(mktemp -d)"; trap 'rm -rf "$bin"' EXIT
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  os="${target%/*}"; arch="${target#*/}"
  exe=sidecar; [ "$os" = windows ] && exe=sidecar.exe
  mkdir -p "$bin/${os}_$arch"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X github.com/AK11105/sidecar/internal/api.Version=$VERSION" \
    -o "$bin/${os}_$arch/$exe" ./cmd/sidecar
done
# One Mac binary for Apple silicon and Intel.
mkdir -p "$bin/darwin_universal"
python3 scripts/macos-universal.py "$bin/darwin_universal/sidecar" "$bin/darwin_arm64/sidecar" "$bin/darwin_amd64/sidecar"

for name in linux_amd64 linux_arm64 darwin_universal windows_amd64; do
  work="$bin/pkg_$name"; mkdir -p "$work"
  cp "$bin/$name"/* README.md LICENSE "$work/"
  if [ "$name" = windows_amd64 ]; then
    (cd "$work" && zip -qr "$OLDPWD/dist/sidecar_$name.zip" .)
  else
    tar -C "$work" -czf "dist/sidecar_$name.tar.gz" .
  fi
done
(cd dist && sha256sum -- * > checksums.txt)
ls -l dist

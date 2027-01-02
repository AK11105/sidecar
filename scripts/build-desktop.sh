#!/usr/bin/env sh
# Builds sidecar-app, Sidecar's desktop window, from desktop/.
# Usage: scripts/build-desktop.sh windows|linux|darwin <output file> [version]
#   windows  builds anywhere, with no C compiler.
#   linux    needs gcc and libwebkit2gtk-4.1-dev, for x86-64.
#   darwin   needs a Mac with Xcode's command line tools; the result is
#            universal, for Apple silicon and Intel.
set -eu
os="${1:?usage: build-desktop.sh windows|linux|darwin <output> [version]}"
out="${2:?usage: build-desktop.sh windows|linux|darwin <output> [version]}"
V="${3:-0.0.0}"; V="${V#v}"; num="${V%%-*}"
mkdir -p "$(dirname "$out")"
out="$(cd "$(dirname "$out")" && pwd)/$(basename "$out")"
cd desktop
case "$os" in
  windows)
    # The icon, version and manifest that Windows shows for the program.
    (cd winres && go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --out ../rsrc --arch amd64 \
      --product-version "$num.0" --file-version "$num.0")
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$out" .
    ;;
  linux)
    GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o "$out" .
    ;;
  darwin)
    t="$(mktemp -d)"
    export MACOSX_DEPLOYMENT_TARGET=12.0 CGO_CFLAGS="-mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0"
    trap 'rm -rf "$t"' EXIT
    GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 CC="clang -arch arm64" go build -trimpath -ldflags "-s -w" -o "$t/arm64" .
    GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 CC="clang -arch x86_64" go build -trimpath -ldflags "-s -w" -o "$t/amd64" .
    lipo -create -output "$out" "$t/arm64" "$t/amd64"
    ;;
  *)
    echo "build-desktop.sh: unknown system $os" >&2; exit 2
    ;;
esac

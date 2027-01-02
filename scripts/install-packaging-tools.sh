#!/usr/bin/env sh
# Installs what scripts/build-installers.sh needs, on Ubuntu (used in CI).
set -eu
sudo apt-get update -qq
# libwebkit2gtk-4.1-dev and libgtk-3-dev build the Linux window.
sudo apt-get install -y -qq nsis genisoimage zip unzip libwebkit2gtk-4.1-dev libgtk-3-dev >/dev/null
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.43.0
echo "$(go env GOPATH)/bin" >> "${GITHUB_PATH:-/dev/null}"
# Pinned with their hashes: these run in the release, and the runtime ends up inside the AppImage.
fetch() { # fetch <url> <sha256> <path>
  sudo curl -fsSL -o "$3" "$1"
  echo "$2  $3" | sha256sum -c -
}
fetch https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage \
  ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0 /usr/local/bin/appimagetool
fetch https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 \
  2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d /usr/local/lib/appimage-runtime
sudo chmod +x /usr/local/bin/appimagetool
echo "APPIMAGE_RUNTIME=/usr/local/lib/appimage-runtime" >> "${GITHUB_ENV:-/dev/null}"

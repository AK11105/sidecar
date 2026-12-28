#!/usr/bin/env sh
# Installs what scripts/build-installers.sh needs, on Ubuntu (used in CI).
set -eu
sudo apt-get update -qq
sudo apt-get install -y -qq nsis genisoimage zip unzip >/dev/null
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.43.0
echo "$(go env GOPATH)/bin" >> "${GITHUB_PATH:-/dev/null}"
sudo curl -fsSL -o /usr/local/bin/appimagetool https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage
sudo chmod +x /usr/local/bin/appimagetool

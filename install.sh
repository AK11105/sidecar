#!/usr/bin/env sh
# Installs the latest Sidecar on macOS or Linux.
#   curl -fsSL https://raw.githubusercontent.com/AK11105/sidecar/main/install.sh | sh
# Set SIDECAR_VERSION=v0.1.0 to pick a version, or SIDECAR_INSTALL_DIR to pick a folder.
set -eu
REPO="AK11105/sidecar"
say() { printf '%s\n' "$*"; }
fail() { printf 'sidecar install: %s\n' "$*" >&2; exit 1; }

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "this script is for macOS and Linux. On Windows, use install.ps1 (see the README)." ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported processor $(uname -m). You can build from source: go install github.com/$REPO/cmd/sidecar@latest" ;;
esac
command -v curl >/dev/null 2>&1 || fail "curl is needed to download Sidecar."

if [ -n "${SIDECAR_DOWNLOAD_BASE:-}" ]; then
  base="$SIDECAR_DOWNLOAD_BASE"
elif [ -n "${SIDECAR_VERSION:-}" ]; then
  base="https://github.com/$REPO/releases/download/$SIDECAR_VERSION"
else
  base="https://github.com/$REPO/releases/latest/download"
fi
asset="sidecar_${os}_${arch}.tar.gz"
# From 0.2.0, one Mac download works on Apple silicon and Intel.
[ "$os" = darwin ] && asset="sidecar_darwin_universal.tar.gz"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

say "Downloading $asset..."
if ! curl -fsSL "$base/$asset" -o "$tmp/$asset"; then
  # Versions before 0.2.0 had a Mac download for each processor.
  [ "$os" = darwin ] && asset="sidecar_${os}_${arch}.tar.gz" && curl -fsSL "$base/$asset" -o "$tmp/$asset" ||
    fail "download failed from $base/$asset. Check your connection, or that the version exists."
fi
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" || fail "could not download checksums.txt."
want="$(grep " $asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
if command -v sha256sum >/dev/null 2>&1; then got="$(sha256sum "$tmp/$asset" | cut -d' ' -f1)"
else got="$(shasum -a 256 "$tmp/$asset" | cut -d' ' -f1)"; fi
[ -n "$want" ] && [ "$want" = "$got" ] || fail "the download's checksum didn't match, so nothing was installed. Please try again."
tar -xzf "$tmp/$asset" -C "$tmp"

dir="${SIDECAR_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$dir"
mv "$tmp/sidecar" "$dir/sidecar"
chmod +x "$dir/sidecar"
say "Installed $("$dir/sidecar" version) to $dir/sidecar"

"$dir/sidecar" shortcut install >/dev/null 2>&1 && say "Added Sidecar to your apps."

case ":$PATH:" in
  *":$dir:"*) next="sidecar app" ;;
  *)
    next="$dir/sidecar app"
    say ""
    say "$dir isn't on your PATH yet. Add this line to your shell profile (~/.zshrc or ~/.bashrc):"
    say "  export PATH=\"$dir:\$PATH\""
    ;;
esac
say ""
say "Next, open the app to connect your providers:"
say "  $next"
say "Or set it up in the terminal with: sidecar setup"

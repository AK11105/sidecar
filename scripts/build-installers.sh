#!/usr/bin/env sh
# Builds the installers from the archives scripts/build-release.sh left in
# dist/: a Windows setup.exe, a macOS disk image, a Linux AppImage, and .deb
# and .rpm packages. Then it rewrites dist/checksums.txt.
# Usage: scripts/build-installers.sh v0.2.0
# Needs: makensis (nsis), genisoimage, nfpm, and appimagetool (or $APPIMAGETOOL).
set -eu
VERSION="${1:?usage: build-installers.sh <version>}"
V="${VERSION#v}"
root="$(pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp" "$root/.pkg"' EXIT
icons="$root/internal/shortcut/icons"
appimagetool="${APPIMAGETOOL:-appimagetool}"

unpack() { # unpack <os> <arch> -> prints folder holding the binary
  d="$tmp/$1_$2"; mkdir -p "$d"
  if [ "$1" = windows ]; then unzip -qo "dist/sidecar_$1_$2.zip" -d "$d"; else tar -xzf "dist/sidecar_$1_$2.tar.gz" -C "$d"; fi
  echo "$d"
}

# Windows: a per-user setup.exe made with NSIS.
for arch in amd64 arm64; do
  src="$(unpack windows $arch)"
  cp "$icons/sidecar.ico" "$src/"
  makensis -V2 -DVERSION="$V" -DNUMVER="${V%%-*}" -DARCH="$arch" -DSRC="$src" -DOUT="$root/dist/Sidecar-Setup-windows-$arch.exe" packaging/windows/sidecar.nsi
done

# macOS: Sidecar.app on a disk image, next to a link to Applications.
for arch in arm64 amd64; do
  src="$(unpack darwin $arch)"
  stage="$tmp/dmg-$arch"; app="$stage/Sidecar.app/Contents"
  mkdir -p "$app/MacOS" "$app/Resources/bin"
  sed "s/@VERSION@/$V/g" packaging/macos/Info.plist > "$app/Info.plist"
  printf 'APPL????' > "$app/PkgInfo"
  cp packaging/macos/Sidecar "$app/MacOS/Sidecar"
  cp "$src/sidecar" "$app/Resources/bin/sidecar"
  cp "$icons/Sidecar.icns" "$app/Resources/Sidecar.icns"
  chmod 755 "$app/MacOS/Sidecar" "$app/Resources/bin/sidecar"
  cp "packaging/macos/Install Sidecar.txt" "$stage/"
  ln -s /Applications "$stage/Applications"
  genisoimage -quiet -V Sidecar -D -R -apple -no-pad -o "dist/Sidecar-macos-$arch.dmg" "$stage"
done

# Linux: an AppImage, and .deb and .rpm packages.
for arch in amd64 arm64; do
  src="$(unpack linux $arch)"
  case $arch in amd64) ai=x86_64 ;; arm64) ai=aarch64 ;; esac
  appdir="$tmp/AppDir-$arch"
  mkdir -p "$appdir/usr/bin"
  cp "$src/sidecar" "$appdir/usr/bin/sidecar"
  cp packaging/linux/AppRun "$appdir/AppRun"
  cp packaging/linux/sidecar.desktop "$appdir/sidecar.desktop"
  cp "$icons/sidecar.png" "$appdir/sidecar.png"
  ln -s sidecar.png "$appdir/.DirIcon"
  chmod 755 "$appdir/AppRun" "$appdir/usr/bin/sidecar"
  ARCH=$ai "$appimagetool" --no-appstream "$appdir" "dist/Sidecar-linux-$ai.AppImage" >/dev/null 2>&1 || {
    echo "appimagetool failed for $ai:"; ARCH=$ai "$appimagetool" --no-appstream "$appdir" "dist/Sidecar-linux-$ai.AppImage"; exit 1; }
  mkdir -p .pkg && cp "$src/sidecar" .pkg/sidecar
  for pkg in deb rpm; do
    VERSION="$V" ARCH="$arch" nfpm package --config packaging/linux/nfpm.yaml --packager $pkg --target "$tmp/out.$pkg" >"$tmp/nfpm.log" 2>&1 || { cat "$tmp/nfpm.log"; exit 1; }
    case $pkg in deb) name="sidecar_linux_$arch.deb" ;; rpm) name="sidecar_linux_$ai.rpm" ;; esac
    mv "$tmp/out.$pkg" "dist/$name"
  done
done

(cd dist && rm -f checksums.txt && sha256sum -- * > checksums.txt)
ls -l dist

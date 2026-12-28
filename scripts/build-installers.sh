#!/usr/bin/env sh
# Builds the installers from the archives scripts/build-release.sh left in
# dist/: a Windows setup, a macOS disk image, and a Linux AppImage and .deb.
# Then it rewrites dist/checksums.txt.
# Usage: scripts/build-installers.sh v1.0.0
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

# Windows: a per-user setup.exe made with NSIS. Windows on ARM runs it too.
src="$(unpack windows amd64)"
cp "$icons/sidecar.ico" "$src/"
makensis -V2 -DVERSION="$V" -DNUMVER="${V%%-*}" -DSRC="$src" -DOUT="$root/dist/Sidecar-Windows-Setup.exe" packaging/windows/sidecar.nsi

# macOS: Sidecar.app on a disk image, next to a link to Applications. One
# image for Apple silicon and Intel, as the binary inside is universal.
src="$(unpack darwin universal)"
stage="$tmp/dmg"; app="$stage/Sidecar.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources/bin"
sed "s/@VERSION@/$V/g" packaging/macos/Info.plist > "$app/Info.plist"
printf 'APPL????' > "$app/PkgInfo"
cp packaging/macos/Sidecar "$app/MacOS/Sidecar"
cp "$src/sidecar" "$app/Resources/bin/sidecar"
cp "$icons/Sidecar.icns" "$app/Resources/Sidecar.icns"
chmod 755 "$app/MacOS/Sidecar" "$app/Resources/bin/sidecar"
cp "packaging/macos/Install Sidecar.txt" "$stage/"
ln -s /Applications "$stage/Applications"
genisoimage -quiet -V Sidecar -D -R -apple -no-pad -o dist/Sidecar-macOS.dmg "$stage"

# Linux (x86-64): an AppImage for any distribution, and a .deb.
# ARM Linux uses the install script.
src="$(unpack linux amd64)"
appdir="$tmp/AppDir"
mkdir -p "$appdir/usr/bin"
cp "$src/sidecar" "$appdir/usr/bin/sidecar"
cp packaging/linux/AppRun "$appdir/AppRun"
cp packaging/linux/sidecar.desktop "$appdir/sidecar.desktop"
cp "$icons/sidecar.png" "$appdir/sidecar.png"
ln -s sidecar.png "$appdir/.DirIcon"
chmod 755 "$appdir/AppRun" "$appdir/usr/bin/sidecar"
ARCH=x86_64 "$appimagetool" --no-appstream "$appdir" dist/Sidecar-Linux.AppImage >"$tmp/ai.log" 2>&1 || { cat "$tmp/ai.log"; exit 1; }
mkdir -p .pkg && cp "$src/sidecar" .pkg/sidecar
VERSION="$V" ARCH=amd64 nfpm package --config packaging/linux/nfpm.yaml --packager deb --target dist/Sidecar-Linux.deb >"$tmp/nfpm.log" 2>&1 || { cat "$tmp/nfpm.log"; exit 1; }

(cd dist && rm -f checksums.txt && sha256sum -- * > checksums.txt)
ls -l dist

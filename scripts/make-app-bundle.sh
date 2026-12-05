#!/bin/sh
# Assemble a macOS application bundle (Asagao.app) around a built
# asagao binary (Issue #405).
#
# Usage: scripts/make-app-bundle.sh <binary> <icns> <version> <output.app>
#
# The bundle is a plain directory tree; this script runs on any
# POSIX host so the layout can be checked without a Mac. Signing and
# notarization are out of scope: the bundle is meant to be opened
# from a release archive on the user's own machine.
set -eu

bin=${1:?usage: make-app-bundle.sh <binary> <icns> <version> <output.app>}
icns=${2:?usage: make-app-bundle.sh <binary> <icns> <version> <output.app>}
version=${3:?usage: make-app-bundle.sh <binary> <icns> <version> <output.app>}
app=${4:?usage: make-app-bundle.sh <binary> <icns> <version> <output.app>}

[ -f "$bin" ] || { echo "make-app-bundle: no such binary: $bin" >&2; exit 1; }
[ -f "$icns" ] || { echo "make-app-bundle: no such icon: $icns" >&2; exit 1; }

# The output is removed recursively below; refuse anything that does
# not plainly name an application bundle.
case "$app" in
"" | "/" | "." | "..") echo "make-app-bundle: unsafe output path: $app" >&2; exit 2 ;;
*.app) ;;
*) echo "make-app-bundle: output must end in .app: $app" >&2; exit 2 ;;
esac

# The plist carries the version as text; drop a leading "v" for the
# short version string and strip characters that would break the XML.
short=$(printf '%s' "$version" | sed 's/^v//' | tr -d '<>&"')

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$bin" "$app/Contents/MacOS/asagao"
chmod +x "$app/Contents/MacOS/asagao"
cp "$icns" "$app/Contents/Resources/asagao.icns"
printf 'APPL????' >"$app/Contents/PkgInfo"
cat >"$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>Asagao</string>
	<key>CFBundleDisplayName</key>
	<string>Asagao</string>
	<key>CFBundleIdentifier</key>
	<string>com.kujirahand.asagao</string>
	<key>CFBundleVersion</key>
	<string>$short</string>
	<key>CFBundleShortVersionString</key>
	<string>$short</string>
	<key>CFBundleExecutable</key>
	<string>asagao</string>
	<key>CFBundleIconFile</key>
	<string>asagao</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>LSMinimumSystemVersion</key>
	<string>11.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF
echo "make-app-bundle: wrote $app"

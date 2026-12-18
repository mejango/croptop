#!/bin/sh
# Builds Croptop.app (universal) and Croptop.dmg from the two darwin archives
# of a release. Usage: installer/macos.sh <version> <dir with the tar.gz files> <out dir>
#
# The app is the native SwiftUI client in apps/macos. The Go engine lives in
# Contents/Resources/croptop (a different directory from the executable, since
# the file system is case-insensitive), the brand fonts in Resources/fonts.
set -eu
VER=$1; IN=$2; OUT=$3
if [ -e "$OUT/Croptop.app" ] || [ -e "$OUT/Croptop.dmg" ]; then
  echo "Use a fresh output directory; a previous Croptop build exists in $OUT" >&2
  exit 2
fi
HERE=$(cd "$(dirname "$0")" && pwd)
BUILD=${CROPTOP_BUILD_NUMBER:-$(cat "$HERE/macos-build-number")}
PUBLIC_KEY=$(cat "$HERE/sparkle-public-key.txt")
case "$BUILD" in *[!0-9]*|"") echo "Build number must be numeric" >&2; exit 2;; esac
WORK=$(mktemp -d)
for a in amd64 arm64; do mkdir -p "$WORK/$a"; tar -xzf "$IN/croptop_${VER}_darwin_${a}.tar.gz" -C "$WORK/$a" croptop; done
APP="$WORK/Croptop.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
swift build --disable-keychain --disable-netrc -c release --arch arm64 --arch x86_64 --package-path "$HERE/../apps/macos" --scratch-path "$WORK/swift"
cp "$WORK/swift/apple/Products/Release/Croptop" "$APP/Contents/MacOS/Croptop"
cp -R "$WORK/swift/apple/Products/Release/Croptop_Croptop.bundle" "$APP/Contents/Resources/"
mkdir -p "$APP/Contents/Frameworks"
ditto "$WORK/swift/apple/Products/Release/Sparkle.framework" "$APP/Contents/Frameworks/Sparkle.framework"
# Seal the CPU runtime with the same identity as the hardened engine.
ORT=onnxruntime-osx-universal2-1.23.2
curl -fsSL --retry 3 --max-time 600 "https://github.com/microsoft/onnxruntime/releases/download/v1.23.2/$ORT.tgz" -o "$WORK/$ORT.tgz"
(cd "$WORK" && echo "49ae8e3a66ccb18d98ad3fe7f5906b6d7887df8a5edd40f49eb2b14e20885809  $ORT.tgz" | shasum -a 256 -c -)
tar -xzf "$WORK/$ORT.tgz" -C "$WORK"
LIB="$APP/Contents/Frameworks/libonnxruntime.1.23.2.dylib"
cp "$WORK/$ORT/lib/libonnxruntime.1.23.2.dylib" "$LIB"
lipo "$LIB" -verify_arch arm64 x86_64
mkdir -p "$APP/Contents/Resources/onnxruntime"
cp "$WORK/$ORT/LICENSE" "$WORK/$ORT/ThirdPartyNotices.txt" "$APP/Contents/Resources/onnxruntime/"
mkdir -p "$APP/Contents/Resources/fonts"
cp "$HERE/fonts/SimplonNorm-Regular-WebXL.ttf" "$HERE/fonts/SimplonNorm-Bold-WebXL.ttf" "$APP/Contents/Resources/fonts/"
lipo -create -output "$APP/Contents/Resources/croptop" "$WORK/amd64/croptop" "$WORK/arm64/croptop"
chmod +x "$APP/Contents/MacOS/Croptop" "$APP/Contents/Resources/croptop"
lipo -info "$APP/Contents/Resources/croptop"
cp "$HERE/Croptop.icns" "$APP/Contents/Resources/Croptop.icns"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Croptop</string>
  <key>CFBundleDisplayName</key><string>Croptop</string>
  <key>CFBundleIdentifier</key><string>top.crop.croptop</string>
  <key>CFBundleVersion</key><string>$BUILD</string>
  <key>SUFeedURL</key><string>https://github.com/mejango/croptop/releases/latest/download/appcast.xml</string>
  <key>SUPublicEDKey</key><string>$PUBLIC_KEY</string>
  <key>SUEnableAutomaticChecks</key><true/>
  <key>SUAllowsAutomaticUpdates</key><false/>
  <key>SUVerifyUpdateBeforeExtraction</key><true/>
  <key>SURequireSignedFeed</key><true/>
  <key>CFBundleShortVersionString</key><string>$VER</string>
  <key>CFBundleExecutable</key><string>Croptop</string>
  <key>CFBundleIconFile</key><string>Croptop</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
  <key>CFBundleURLTypes</key><array><dict>
    <key>CFBundleURLName</key><string>top.crop.croptop.follow</string>
    <key>CFBundleURLSchemes</key><array><string>croptop</string></array>
  </dict></array>
  <key>CFBundleDocumentTypes</key><array><dict>
    <key>CFBundleTypeName</key><string>Media</string>
    <key>CFBundleTypeRole</key><string>Viewer</string>
    <key>LSHandlerRank</key><string>Alternate</string>
    <key>LSItemContentTypes</key><array>
      <string>public.image</string><string>public.movie</string><string>public.audio</string><string>public.data</string>
    </array>
  </dict></array>
</dict></plist>
PLIST
plutil -lint "$APP/Contents/Info.plist"

# Signing. With MACOS_SIGN_IDENTITY set (a "Developer ID Application" identity),
# sign for distribution with hardened runtime and a secure timestamp; otherwise
# ad-hoc sign so dev builds still run locally. Sign the nested Go engine first,
# then seal the app bundle (no --deep, which is deprecated).
ENTITLEMENTS="$HERE/Croptop.entitlements"
if [ -n "${MACOS_SIGN_IDENTITY:-}" ]; then
  codesign --force --options runtime --timestamp --sign "$MACOS_SIGN_IDENTITY" "$LIB"
  SPARKLE="$APP/Contents/Frameworks/Sparkle.framework/Versions/B"
  for component in "$SPARKLE/XPCServices/Installer.xpc" "$SPARKLE/XPCServices/Downloader.xpc" "$SPARKLE/Autoupdate" "$SPARKLE/Updater.app"; do
    codesign --force --options runtime --timestamp --sign "$MACOS_SIGN_IDENTITY" "$component"
  done
  codesign --force --options runtime --timestamp --sign "$MACOS_SIGN_IDENTITY" "$APP/Contents/Frameworks/Sparkle.framework"
  codesign --force --options runtime --timestamp --entitlements "$ENTITLEMENTS" --sign "$MACOS_SIGN_IDENTITY" "$APP/Contents/Resources/croptop"
  codesign --force --options runtime --timestamp --entitlements "$ENTITLEMENTS" --sign "$MACOS_SIGN_IDENTITY" "$APP"
  codesign --verify --deep --strict --verbose=2 "$APP"
else
  codesign --force --deep -s - "$APP"
fi

mkdir -p "$OUT"
# a dmg with the app and a link to Applications
DMGDIR="$WORK/dmg"; mkdir -p "$DMGDIR"; cp -R "$APP" "$DMGDIR/"; ln -s /Applications "$DMGDIR/Applications"
hdiutil create -volname Croptop -srcfolder "$DMGDIR" -ov -format UDZO "$OUT/Croptop.dmg" >/dev/null

# Notarization. notarytool authenticates with either an App Store Connect API
# key (AC_API_KEY_PATH/AC_API_KEY_ID/AC_API_ISSUER_ID) or a stored keychain
# profile (NOTARY_PROFILE). Notarize the app first and staple it (so first
# launch works offline), then notarize and staple the dmg wrapper.
notarize() { # $1 = file to submit
  if [ -n "${AC_API_KEY_PATH:-}" ]; then
    xcrun notarytool submit "$1" --key "$AC_API_KEY_PATH" --key-id "$AC_API_KEY_ID" --issuer "$AC_API_ISSUER_ID" --wait
  else
    xcrun notarytool submit "$1" --keychain-profile "$NOTARY_PROFILE" --wait
  fi
}
if [ -n "${MACOS_SIGN_IDENTITY:-}" ] && { [ -n "${AC_API_KEY_PATH:-}" ] || [ -n "${NOTARY_PROFILE:-}" ]; }; then
  ditto -c -k --keepParent "$APP" "$WORK/Croptop.zip"
  notarize "$WORK/Croptop.zip"
  xcrun stapler staple "$APP"
  # rebuild the dmg from the now-stapled app, then notarize and staple the dmg
  rm -rf "$DMGDIR"; mkdir -p "$DMGDIR"; cp -R "$APP" "$DMGDIR/"; ln -s /Applications "$DMGDIR/Applications"
  hdiutil create -volname Croptop -srcfolder "$DMGDIR" -ov -format UDZO "$OUT/Croptop.dmg" >/dev/null
  notarize "$OUT/Croptop.dmg"
  xcrun stapler staple "$OUT/Croptop.dmg"
  xcrun stapler validate "$OUT/Croptop.dmg"
  echo "signed and notarized $OUT/Croptop.dmg (Gatekeeper: Notarized Developer ID)"
else
  echo "built unsigned $OUT/Croptop.dmg (set MACOS_SIGN_IDENTITY and notary credentials to sign)"
fi
cp -R "$APP" "$OUT/Croptop.app"
echo "built $OUT/Croptop.app and $OUT/Croptop.dmg"

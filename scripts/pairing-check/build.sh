#!/bin/sh
# Local evaluation only. No phone app or Worker loads these outputs.
set -eu
: "${WASI_SDK_PATH:?Set WASI_SDK_PATH to the absolute WASI SDK 35 directory}"
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1"
cd "$1"
rev=4d69d6b0358e678e3a694ea1bb8404a41770f68e
if [ ! -f kem.tar.gz ]; then
  curl -fsSL --max-time 90 "https://codeload.github.com/pq-code-package/mlkem-native/tar.gz/$rev" -o kem.tar.gz
fi
echo "679a75ea434f5fde5bbb5ff6e08a17bda13d7bfbb0b89220c0a721b6832b70b7  kem.tar.gz" | shasum -a 256 -c -
src=$(mktemp -d "$PWD/src.XXXXXX")
tar -xzf kem.tar.gz --strip-components 1 -C "$src" "mlkem-native-$rev/mlkem" "mlkem-native-$rev/LICENSE"
cp "$src/LICENSE" LICENSE.mlkem-native
# Force the same configuration into both the library and Swift's Clang importer.
cat > config.h <<'HEADER'
#define MLK_CONFIG_PARAMETER_SET 768
#define MLK_CONFIG_NAMESPACE_PREFIX mlkem
#define MLK_CONFIG_NO_KEYPAIR_API
#define MLK_CONFIG_NO_DECAPS_API
#define MLK_CONFIG_NO_RANDOMIZED_API
HEADER
set -- -Oz -std=c99 -include config.h -I"$src/mlkem" "$src/mlkem/mlkem_native.c"
"$WASI_SDK_PATH/bin/clang" "$@" -nostartfiles \
  -Wl,--no-entry,--export=mlkem_enc_derand,--export=__heap_base,--initial-heap=65536,--strip-all -o kem.wasm
shasum -a 256 -c "$here/kem.sha256"
if [ "$(uname)" = Darwin ]; then
  printf '#include "config.h"\n#include "mlkem_native.h"\n' > bridge.h
  for sdk in macosx iphoneos; do
    if [ "$sdk" = iphoneos ]; then
      target=arm64-apple-ios17.0
    else
      target="$(uname -m)-apple-macosx13.0"
    fi
    sysroot=$(xcrun --sdk "$sdk" --show-sdk-path)
    xcrun --sdk "$sdk" clang -target "$target" -isysroot "$sysroot" "$@" -c -o "$sdk.o"
    xcrun --sdk "$sdk" swiftc -sdk "$sysroot" -target "$target" -import-objc-header bridge.h \
      -I "$src/mlkem" "$here/Fixture.swift" "$sdk.o" -o "$sdk-check"
    xcrun --sdk "$sdk" swiftc -sdk "$sysroot" -target "$target" -import-objc-header bridge.h \
      -I "$src/mlkem" -D CROPTOP_PAIRING_CHECK -parse-as-library "$here/../../apps/ios/Core/"*.swift \
      "$here/LoopbackReceiver.swift" "$sdk.o" -o "$sdk-receiver"
  done
  xcrun vtool -show-build iphoneos-check
  ./macosx-check "$here/../../testdata/mobile-pairing-v2.json"
fi

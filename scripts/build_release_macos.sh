#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="${GO_BIN:-go}"
NODE_BIN="${NODE_BIN:-node}"
RELEASE_DIR="$ROOT/build/release"
APP="$RELEASE_DIR/知行股析.app"
CONTENTS="$APP/Contents"

cd "$ROOT"
rm -rf "$RELEASE_DIR"
mkdir -p "$CONTENTS/MacOS" "$CONTENTS/Resources/analysis" "$CONTENTS/Resources/migrations" "$CONTENTS/Resources/frontend"

VITE_DISABLE_MOCK=1 "$NODE_BIN" ./node_modules/vite/bin/vite.js build

cp -R dist/. "$CONTENTS/Resources/frontend/"
cp migrations/*.sql "$CONTENTS/Resources/migrations/"
cp analysis/sidecar.py "$CONTENTS/Resources/analysis/"
cp packaging/macos/Info.plist "$CONTENTS/Info.plist"

GOCACHE="$ROOT/.gocache" \
"$GO_BIN" build -trimpath -ldflags="-s -w" -o "$CONTENTS/MacOS/stock-analysis-backend" ./cmd/backend

mkdir -p "$ROOT/.clang-module-cache"
CLANG_MODULE_CACHE_PATH="$ROOT/.clang-module-cache" \
clang -fobjc-arc -framework Cocoa -framework WebKit packaging/macos/main.m -o "$CONTENTS/MacOS/知行股析"
codesign --force --deep --sign - "$APP" >/dev/null
ditto -c -k --sequesterRsrc --keepParent "$APP" "$RELEASE_DIR/知行股析-0.1.0-macos-arm64.zip"

echo "Release app: $APP"
echo "Release zip: $RELEASE_DIR/知行股析-0.1.0-macos-arm64.zip"

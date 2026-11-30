#!/bin/sh
# Builds the GitHub Pages site into dist/ (or the folder given):
# the page, the shared style and theme script, and the generator as WebAssembly.
set -eu
cd "$(dirname "$0")/.."
out=${1:-dist}

rm -rf "$out"
mkdir -p "$out/assets"
cp site/index.html site/app.js "$out/"
cp web/assets/* "$out/assets/"
touch "$out/.nojekyll"

GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$out/app.wasm" ./cmd/wasm

# wasm_exec.js must come from the same Go version that built app.wasm.
root=$(go env GOROOT)
if [ -f "$root/lib/wasm/wasm_exec.js" ]; then
  cp "$root/lib/wasm/wasm_exec.js" "$out/"
else
  cp "$root/misc/wasm/wasm_exec.js" "$out/"
fi

echo "built $out/ ($(du -sh "$out/app.wasm" | cut -f1) app.wasm)"

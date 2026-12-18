#!/bin/sh
# Build da demonstração na Vercel: copia o frontend estático para ./dist.
# Localiza a pasta frontend pela raiz do Git, funcionando qualquer que seja o Root Directory.
set -e
echo "build em: $(pwd)"
ROOT=$(git rev-parse --show-toplevel 2>/dev/null || pwd)
SRC="$ROOT/frontend"
[ -f "$SRC/index.html" ] || SRC="$(pwd)"
echo "copiando de: $SRC"
TMP=$(mktemp -d)
cp "$SRC/index.html" "$SRC/app.js" "$SRC/style.css" "$SRC/abi.js" "$TMP/"
rm -rf dist
mkdir -p dist
cp -R "$TMP/." dist/
ls -la dist

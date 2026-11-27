#!/bin/sh
# Build the web app and package what gets deployed:
#   dist/gfpvlink-server-<version>.tar.gz   server/ with the built web app, without config/logs/tests
#   dist/gfpvlink-plugin-<version>.zip      plugin/gfpvlink/ for RotorHazard (Format: unzip into plugins/)
# Uses the local npm when there is one, else Docker (node:22-alpine).
set -eu
cd "$(dirname "$0")/.."
ROOT=$PWD
VERSION=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' plugin/gfpvlink/manifest.json | head -1)
[ -n "$VERSION" ] || { echo "No version in plugin/gfpvlink/manifest.json" >&2; exit 1; }

echo "== Building web app ($VERSION)"
if command -v npm >/dev/null 2>&1; then
  (cd web && npm ci --no-fund --no-audit && npm test && npm run build)
else
  docker run --rm --tmpfs /tmp -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$ROOT:/r" -w /r/web node:22-alpine \
    sh -c 'npm ci --no-fund --no-audit && npm test && npm run build'
fi
[ -f server/public/app/index.html ] || { echo "Build output missing" >&2; exit 1; }

mkdir -p dist
SERVER="dist/gfpvlink-server-$VERSION.tar.gz"
PLUGIN="dist/gfpvlink-plugin-$VERSION.zip"
rm -f "$SERVER" "$PLUGIN"

echo "== Packaging $SERVER"
tar -czf "$SERVER" --exclude='server/config.php' --exclude='server/var/*' --exclude='server/tests' server

echo "== Packaging $PLUGIN"
python3 - "$PLUGIN" <<'PY'
import os, sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_DEFLATED) as z:
    for root, dirs, files in os.walk("plugin/gfpvlink"):
        dirs[:] = [d for d in dirs if d != "__pycache__"]
        for f in files:
            if not f.endswith(".pyc"):
                path = os.path.join(root, f)
                z.write(path, os.path.relpath(path, "plugin"))
PY

ls -l dist/

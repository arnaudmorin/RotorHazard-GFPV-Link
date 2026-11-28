#!/bin/sh
# Package a release:
#   dist/gfpvlink-plugin-<version>.zip   plugin/gfpvlink/ for RotorHazard (unzip into plugins/)
#   image gfpvlink:<version>             the server, after its tests pass (docker build --target test)
set -eu
cd "$(dirname "$0")/.."
VERSION=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' plugin/gfpvlink/manifest.json | head -1)
[ -n "$VERSION" ] || { echo "No version in plugin/gfpvlink/manifest.json" >&2; exit 1; }

echo "== Testing server and web app ($VERSION)"
docker build --target test -q . >/dev/null

echo "== Building image gfpvlink:$VERSION"
docker build -q -t "gfpvlink:$VERSION" -t gfpvlink:latest .

mkdir -p dist
PLUGIN="dist/gfpvlink-plugin-$VERSION.zip"
rm -f "$PLUGIN"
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

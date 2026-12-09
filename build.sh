#!/usr/bin/env bash
# Build helper exe (Windows amd64) and assemble the delivery ZIP.
# lang/*.lang at the project root is the single source for UI strings;
# this script syncs it into extension/lang/ and helper/langdata/
# (embedded into the helper) and ships it at the package root as lang/.
set -euo pipefail
cd "$(dirname "$0")"
VERSION="0.2.0"
GO="${GO:-$HOME/workspace/tools/go/bin/go}"
DIST="dist/gmail-custom-from-v$VERSION"
OUT="$HOME/workspace/your_files/gmail-custom-from/gmail-custom-from-v$VERSION.zip"

echo "== sync lang files from single source =="
mkdir -p extension/lang helper/langdata
cp lang/*.lang extension/lang/
cp lang/*.lang helper/langdata/

echo "== lang checks (key parity, placeholders, no hardcoded Japanese) =="
python3 check-lang.py

echo "== helper unit tests =="
(cd helper && "$GO" test ./...)

echo "== JS syntax check =="
for f in extension/i18n.js extension/background.js extension/content.js extension/options.js extension/popup.js; do
  node --check "$f"
done
python3 -m json.tool extension/manifest.json > /dev/null
python3 -m json.tool extension/_locales/ja/messages.json > /dev/null
python3 -m json.tool extension/_locales/en/messages.json > /dev/null

echo "== cross-compile helper (windows/amd64) =="
mkdir -p helper/dist
(cd helper && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 "$GO" build -trimpath -ldflags "-s -w" -o dist/gmail-custom-from-helper.exe .)

echo "== assemble dist =="
rm -rf dist
mkdir -p "$DIST/helper" "$DIST/lang"
cp README.md README.ja.md README.en.md "$DIST/"
cp -r extension "$DIST/"
cp lang/*.lang "$DIST/lang/"
cp helper/dist/gmail-custom-from-helper.exe "$DIST/helper/"
cp install/install.bat install/install.ps1 install/uninstall.bat install/uninstall.ps1 "$DIST/"
# PowerShell 5.1 needs a BOM to read Japanese correctly.
python3 - "$DIST/install.ps1" "$DIST/uninstall.ps1" <<'PYEOF'
import sys
for path in sys.argv[1:]:
    data = open(path, "rb").read()
    if not data.startswith(b"\xef\xbb\xbf"):
        open(path, "wb").write(b"\xef\xbb\xbf" + data)
PYEOF

mkdir -p "$(dirname "$OUT")"
rm -f "$OUT"
(cd dist && zip -r -q "$OUT" "gmail-custom-from-v$VERSION")
echo "ZIP: $OUT"
sha256sum "$OUT"
ls -l "$OUT"
unzip -l "$OUT"

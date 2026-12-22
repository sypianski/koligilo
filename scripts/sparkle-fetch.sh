#!/bin/bash
# Downloads Sparkle (framework + sign_update/generate_appcast/generate_keys tools) into
# .cache/sparkle/<version>/ and prints that directory's path to stdout. The version and the sha256 of the
# archive are pinned below: a mismatch = error, nothing gets unpacked.
# Bumping the version: change SPARKLE_VERSION and SPARKLE_SHA256 (the sum: `gh api
# repos/sparkle-project/Sparkle/releases/tags/<version> --jq '.assets[]|[.name,.digest]|@tsv'`,
# then verify on the downloaded file) and the number in THIRD_PARTY_LICENSES.
# Used by scripts/mac-app.sh and scripts/appcast.sh (on the Mac); messages go to stderr.
set -euo pipefail
SPARKLE_VERSION=2.10.1
SPARKLE_SHA256=1a856d2a9edb8e628de88121d7be04cf0e2167f8641650b78fca00b14244cf27
URL="https://github.com/sparkle-project/Sparkle/releases/download/$SPARKLE_VERSION/Sparkle-$SPARKLE_VERSION.tar.xz"

cd "$(dirname "$0")/.."
DIR="$PWD/.cache/sparkle/$SPARKLE_VERSION"
if [ -d "$DIR/Sparkle.framework" ] && [ -x "$DIR/bin/sign_update" ] && [ -f "$DIR/LICENSE" ]; then
  echo "$DIR"; exit 0
fi

sha256() { if command -v shasum >/dev/null; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }

echo "== Sparkle $SPARKLE_VERSION: pobieranie" >&2
mkdir -p "$PWD/.cache/sparkle"
TMP=$(mktemp -d "$PWD/.cache/sparkle/.fetch.XXXXXX")
trap 'rm -rf "$TMP"' EXIT
curl -fsSL --proto '=https' --tlsv1.2 -o "$TMP/sparkle.tar.xz" "$URL"
GOT=$(sha256 "$TMP/sparkle.tar.xz")
if [ "$GOT" != "$SPARKLE_SHA256" ]; then
  echo "Suma sha256 Sparkle $SPARKLE_VERSION nie zgadza się (jest $GOT, ma być $SPARKLE_SHA256) — przerywam." >&2
  exit 1
fi
mkdir "$TMP/x"
# only what we use (the rest of the archive is debug symbols and a test app)
tar -xf "$TMP/sparkle.tar.xz" -C "$TMP/x" ./Sparkle.framework ./bin ./LICENSE
rm -rf "$DIR"
mv "$TMP/x" "$DIR"
echo "$DIR"

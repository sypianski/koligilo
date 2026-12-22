#!/bin/bash
# Builds dist/koligilo.app and dist/koligilo-<version>.dmg -- run ON THE MAC
# (swiftc, lipo, iconutil, hdiutil). The Go binary inside is universal
# (arm64 + x86_64).
#   make mac-app                 ad hoc signature -- works only on this computer
#   make mac-app NOTARIZE=1        Developer ID + notarization + appending the version to the Sparkle appcast
#                                (for a release); only from Terminal.app, because over SSH the keychain
#                                is locked. notarytool profile as in diktilo:
#                                xcrun notarytool store-credentials diktilo-notary ...
#   NO_NOTARY=1                  together with NOTARIZE=1: Developer ID signature, but no notarization,
#                                stapler or appcast (for update trials on your own Mac)
# Sparkle (TASK-76, stage 2): the framework from scripts/sparkle-fetch.sh is always linked and embedded
# (NO_SPARKLE=1 disables it -- ad hoc only). It runs, however, only when the plist has the feed URL
# and the public key: we add them with NOTARIZE=1 (key from macapp/sparkle_ed_public.txt; without it the
# script refuses) or in a trial build when you pass SPARKLE_FEED_URL (+ optionally
# SPARKLE_PUBLIC_KEY_FILE). Without that the app runs without Sparkle, and the banner from the panel stays.
# NOTARY_KEY_FILE/NOTARY_KEY_ID/NOTARY_ISSUER: notarization with an API key instead of a keychain profile.
# Variables: VERSION, BUILD (default: version from main.go and a timestamp; a VERSION different from main.go's
# also goes into the Go binary via -X main.Version), SIGN_KEYCHAIN, NOTARY_PROFILE, RELEASE_NOTES
# (file with "- ..." lines for the appcast; passed by scripts/mac-release.sh).
set -euo pipefail
cd "$(dirname "$0")/.."
die() { echo "$*" >&2; exit 1; }
[ ! -e .git ] || scripts/version-guard.sh || exit 1 # without .git (git archive) check earlier: make version-guard
GO_VERSION=$(grep -o 'Version = "[^"]*"' main.go | cut -d'"' -f2)
VERSION=${VERSION:-$GO_VERSION}
BUILD=${BUILD:-$(date +%Y%m%d%H%M)}
LDVER=""; [ "$VERSION" = "$GO_VERSION" ] || LDVER="-X main.Version=$VERSION"
OUT=dist
APP=$OUT/koligilo.app
NOTARIZE=${NOTARIZE:-}
NO_NOTARY=${NO_NOTARY:-}

# Sparkle: public key and feed URL. For a release the key is mandatory -- we check it
# before the long build, so we do not ship an app that will never update itself.
SPARKLE_FEED=${SPARKLE_FEED_URL:-https://sypian.ski/koligilo/appcast.xml}
SPARKLE_KEY_FILE=${SPARKLE_PUBLIC_KEY_FILE:-macapp/sparkle_ed_public.txt}
SPARKLE_KEY=""
if [ -s "$SPARKLE_KEY_FILE" ]; then
  SPARKLE_KEY=$(tr -d '[:space:]' < "$SPARKLE_KEY_FILE")
  KEYLEN=$( (printf %s "$SPARKLE_KEY" | base64 -D 2>/dev/null || printf %s "$SPARKLE_KEY" | base64 -d 2>/dev/null) | wc -c | tr -d ' ')
  [ "$KEYLEN" = 32 ] || die "Klucz publiczny Sparkle w $SPARKLE_KEY_FILE jest niepoprawny (ma być 32 bajty w base64, jest $KEYLEN)."
fi
SPARKLE_ON=""
if [ -n "$NOTARIZE" ]; then
  [ -z "${NO_SPARKLE:-}" ] || die "NOTARIZE=1 wymaga Sparkle — nie łącz z NO_SPARKLE=1."
  [ -n "$SPARKLE_KEY" ] || die "Brak klucza publicznego Sparkle ($SPARKLE_KEY_FILE).
Wydanie bez niego nie miałoby jak się aktualizować. Wygeneruj parę kluczy (w Terminal.app na Macu,
nie przez SSH): scripts/sparkle-fetch.sh podaje katalog z bin/generate_keys; opis w CLAUDE.md
(sekcja Sparkle). Klucz publiczny zapisz w $SPARKLE_KEY_FILE, prywatny trzymaj poza repo."
  SPARKLE_ON=1
elif [ -n "${SPARKLE_FEED_URL:-}" ] && [ -n "$SPARKLE_KEY" ] && [ -z "${NO_SPARKLE:-}" ]; then
  SPARKLE_ON=1 # trial build: channel given explicitly
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$OUT"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

SPARKLE_DIR=""
SWIFT_SPARKLE=()
if [ -z "${NO_SPARKLE:-}" ]; then
  SPARKLE_DIR=$(scripts/sparkle-fetch.sh)
  SWIFT_SPARKLE=(-DSPARKLE -F "$SPARKLE_DIR" -framework Sparkle -Xlinker -rpath -Xlinker @executable_path/../Frameworks)
fi

echo "== binarka Go (uniwersalna)"
for a in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$a go build -trimpath -ldflags "-s -w $LDVER" -o "$TMP/koligilo-$a" .
done
lipo -create -output "$APP/Contents/Resources/koligilo" "$TMP/koligilo-arm64" "$TMP/koligilo-amd64"

echo "== nakładka Swift (uniwersalna)"
for t in arm64 x86_64; do
  swiftc -O -swift-version 5 -target $t-apple-macos13 ${SWIFT_SPARKLE[@]+"${SWIFT_SPARKLE[@]}"} -o "$TMP/app-$t" macapp/main.swift
done
lipo -create -output "$APP/Contents/MacOS/koligilo-app" "$TMP/app-arm64" "$TMP/app-x86_64"

echo "== ikona"
# macapp/icon.png is the output of `python3 macapp/icon.py macapp/icon.png` (numpy/scipy, which the Mac lacks)
cp macapp/icon.png "$TMP/icon.png"
ICONSET="$TMP/AppIcon.iconset"
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s "$TMP/icon.png" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) "$TMP/icon.png" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns"

sed -e "s/@VERSION@/$VERSION/" -e "s/@BUILD@/$BUILD/" macapp/Info.plist > "$APP/Contents/Info.plist"

if [ -n "$SPARKLE_DIR" ]; then
  echo "== Sparkle (framework wbudowany$([ -n "$SPARKLE_ON" ] && echo ", kanał $SPARKLE_FEED" || echo ", bez kanału: nieaktywny"))"
  mkdir -p "$APP/Contents/Frameworks"
  ditto "$SPARKLE_DIR/Sparkle.framework" "$APP/Contents/Frameworks/Sparkle.framework"
  cp "$SPARKLE_DIR/LICENSE" "$APP/Contents/Resources/Sparkle-LICENSE.txt"
  if [ -n "$SPARKLE_ON" ]; then
    /usr/libexec/PlistBuddy -c "Add :SUFeedURL string $SPARKLE_FEED" -c "Add :SUPublicEDKey string $SPARKLE_KEY" "$APP/Contents/Info.plist"
  fi
fi

NOTARY_PROFILE=${NOTARY_PROFILE:-diktilo-notary}
# notarytool authentication: App Store Connect API key (NOTARY_KEY_FILE + NOTARY_KEY_ID + NOTARY_ISSUER,
# no keychain -- the most reliable) or a stored profile (NOTARY_PROFILE).
if [ -n "${NOTARY_KEY_FILE:-}" ]; then
  [ -f "$NOTARY_KEY_FILE" ] && [ -n "${NOTARY_KEY_ID:-}" ] && [ -n "${NOTARY_ISSUER:-}" ] ||
    die "NOTARY_KEY_FILE wymaga istniejącego pliku .p8 oraz NOTARY_KEY_ID i NOTARY_ISSUER."
  NOTARY_AUTH=(--key "$NOTARY_KEY_FILE" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER")
else
  NOTARY_AUTH=(--keychain-profile "$NOTARY_PROFILE")
fi
if [ -n "$NOTARIZE" ]; then
  # SIGN_KEYCHAIN: a separate keychain with the certificate (e.g. ~/Library/Keychains/koligilo-signing.keychain-db, password in 1Password),
  # unlocked before running; without it we search the default keychains.
  KCARGS=(); [ -n "${SIGN_KEYCHAIN:-}" ] && KCARGS=("$SIGN_KEYCHAIN")
  IDENTITY=$(security find-identity -v -p codesigning "${KCARGS[@]}" | grep -o '"Developer ID Application[^"]*"' | head -1 | tr -d '"')
  [ -n "$IDENTITY" ] || { echo "brak certyfikatu „Developer ID Application” w pęku kluczy"; exit 1; }
  echo "== podpis: $IDENTITY"
  SIGN=(--sign "$IDENTITY" --timestamp ${SIGN_KEYCHAIN:+--keychain "$SIGN_KEYCHAIN"})
  RT=(--options runtime)
else
  # Ad hoc WITHOUT hardened runtime: with it, libraries (Sparkle) must have the same Team ID as the program, and the ad hoc
  # signature has none -- dyld refuses to load the framework ("different Team IDs"). Notarization requires
  # Developer ID anyway, so the runtime is only there.
  echo "== podpis ad hoc"
  SIGN=(--sign -)
  RT=()
fi
# From the inside out, without --deep: every executable gets its own signature with hardened runtime (a
# notarization requirement). Sparkle: XPC services, Autoupdate, Updater.app, then the framework itself.
if [ -n "$SPARKLE_DIR" ]; then
  SFW="$APP/Contents/Frameworks/Sparkle.framework"
  for x in "$SFW/Versions/B/XPCServices/Installer.xpc" "$SFW/Versions/B/XPCServices/Downloader.xpc" \
           "$SFW/Versions/B/Autoupdate" "$SFW/Versions/B/Updater.app"; do
    [ -e "$x" ] || die "w Sparkle brak $x — zmieniła się struktura frameworka?"
    codesign --force "${SIGN[@]}" ${RT[@]+"${RT[@]}"} --preserve-metadata=entitlements "$x"
  done
  codesign --force "${SIGN[@]}" ${RT[@]+"${RT[@]}"} "$SFW"
fi
codesign --force "${SIGN[@]}" ${RT[@]+"${RT[@]}"} "$APP/Contents/Resources/koligilo"
codesign --force "${SIGN[@]}" ${RT[@]+"${RT[@]}"} "$APP"
codesign --verify --deep --strict --verbose=2 "$APP"

echo "== dmg"
DMG=$OUT/koligilo-$VERSION.dmg
STAGE="$TMP/dmg"
mkdir -p "$STAGE"
cp -R "$APP" "$STAGE/"
ln -s /Applications "$STAGE/Aplikacje"
rm -f "$DMG"
hdiutil create -quiet -volname "koligilo $VERSION" -srcfolder "$STAGE" -format UDZO "$DMG"

if [ -n "$NOTARIZE" ]; then
  codesign --force "${SIGN[@]}" "$DMG"
  if [ -n "$NO_NOTARY" ]; then
    echo "== notaryzacja pominięta (NO_NOTARY=1) — DMG nie nadaje się do wydania"
  else
    echo "== notaryzacja (kilka minut)"
    xcrun notarytool submit "$DMG" ${NOTARY_AUTH[@]+"${NOTARY_AUTH[@]}"} --wait
    xcrun stapler staple "$DMG"
    spctl -a -t open --context context:primary-signature -v "$DMG"
    # appcast only AFTER stapling: sparkle:edSignature and length are computed from the final DMG file
    echo "== appcast Sparkle"
    scripts/appcast.sh "$DMG" "${RELEASE_NOTES:-}"
  fi
fi
echo "  $APP"
echo "  $DMG"

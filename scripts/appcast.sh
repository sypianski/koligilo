#!/bin/bash
# Appends a release to macapp/appcast.xml (Sparkle channel). Run ON THE MAC, AFTER notarization and
# stapling of the DMG: the EdDSA signature and size are computed from the final file (stapler changes it).
#   scripts/appcast.sh dist/koligilo-0.12.0.dmg [notes-file]
# Notes: plain text, one change per line starting with "- " (as in diktilo);
# they go into the Sparkle window as a list. Without a file the entry has no description.
# Version, build number (sparkle:version) and minimum macOS are read from dist/koligilo.app -- i.e. from the
# same app that is in the DMG. The DMG URL is a fixed release tag (not "latest").
# Beta channel (TASK-98): version X.Y.Z-beta.N goes into the same appcast as an <item> with
# <sparkle:channel>beta</sparkle:channel> -- seen only by apps whose panel has beta enabled
# (macapp/main.swift: allowedChannels). Stable entries have no channel marker and everyone sees them.
# Release order is determined by sparkle:version (CFBundleVersion = build timestamp), NOT by the version
# number: a beta user gets the newest of both channels by publication time, while a stable user gets only
# stable ones. So after beta.N a stable release X.Y.Z (built later) is newer for a beta user,
# and a beta built later than the stable one is newer than it.
# Variables: SPARKLE_KEY_FILE (default ~/.config/koligilo/sparkle_ed_private.txt, chmod 600),
# SKIP_STAPLE_CHECK=1 (trials only: skips the stapler check), APP (default dist/koligilo.app).
set -euo pipefail
cd "$(dirname "$0")/.."
die() { echo "appcast: $*" >&2; exit 1; }

[ $# -ge 1 ] && [ $# -le 2 ] || die "użycie: $0 <dmg> [notatki]"
DMG=$1
NOTES=${2:-}
APP=${APP:-dist/koligilo.app}
KEY_FILE=${SPARKLE_KEY_FILE:-$HOME/.config/koligilo/sparkle_ed_private.txt}
FEED=macapp/appcast.xml
REPO=sypianski/koligilo

[ -f "$DMG" ] || die "brak pliku $DMG"
[ -s "$KEY_FILE" ] || die "brak klucza prywatnego Sparkle ($KEY_FILE). Kopia: 1Password, vault robot."
[ -d "$APP" ] || die "brak $APP (zbuduj aplikację: make mac-app)"
[ -z "$NOTES" ] || { [ -s "$NOTES" ] && grep -q '^- ' "$NOTES"; } || die "plik z notatkami jest pusty albo nie ma wierszy „- ”: $NOTES"

if [ -z "${SKIP_STAPLE_CHECK:-}" ]; then
  xcrun stapler validate "$DMG" >/dev/null || die "DMG nie jest zestaplowany — appcast po notaryzacji i staplerze (xcrun stapler staple)."
fi

PLIST="$APP/Contents/Info.plist"
pb() { /usr/libexec/PlistBuddy -c "Print :$1" "$PLIST"; }
VERSION=$(pb CFBundleShortVersionString)
BUILD=$(pb CFBundleVersion)
MIN_OS=$(pb LSMinimumSystemVersion)
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+(-beta\.[0-9]{1,3})?$ ]] || die "wersja aplikacji „$VERSION” nie wygląda na X.Y.Z ani X.Y.Z-beta.N"
CHANNEL=""; [[ $VERSION == *-beta.* ]] && CHANNEL=beta
[[ $BUILD =~ ^[0-9]+$ ]] || die "CFBundleVersion „$BUILD” nie jest liczbą"
pb SUFeedURL >/dev/null 2>&1 || die "aplikacja w $APP nie ma SUFeedURL — to nie jest build wydaniowy ze Sparkle"
case "$DMG" in *"$VERSION"*) ;; *) die "nazwa DMG ($DMG) nie zawiera wersji aplikacji ($VERSION) — to nie jest ten plik?";; esac

SPARKLE_DIR=$(scripts/sparkle-fetch.sh)
SIG_ATTRS=$("$SPARKLE_DIR/bin/sign_update" --ed-key-file "$KEY_FILE" "$DMG") || die "sign_update nie powiódł się"
[[ $SIG_ATTRS == *sparkle:edSignature=* && $SIG_ATTRS == *length=* ]] || die "nieoczekiwany wynik sign_update: $SIG_ATTRS"
DMG_URL="https://github.com/$REPO/releases/download/v$VERSION/koligilo.dmg"

python3 - "$FEED" "$VERSION" "$BUILD" "$MIN_OS" "$DMG_URL" "$SIG_ATTRS" "$NOTES" "$CHANNEL" <<'PY'
import sys, html, re, email.utils
feed, version, build, min_os, url, sig_attrs, notes, channel = sys.argv[1:]
s = open(feed, encoding="utf-8").read()
if re.search(r"<sparkle:shortVersionString>%s</sparkle:shortVersionString>" % re.escape(version), s):
    sys.exit("appcast: wersja %s jest już w %s" % (version, feed))
builds = [int(b) for b in re.findall(r"<sparkle:version>(\d+)</sparkle:version>", s)]
if builds and int(build) <= max(builds):
    sys.exit("appcast: numer buildu %s nie jest większy od najwyższego w kanale (%s)" % (build, max(builds)))
desc = ""
if notes:
    items = [l[2:].strip() for l in open(notes, encoding="utf-8") if l.startswith("- ")]
    lis = "\n".join("                    <li>%s</li>" % html.escape(i) for i in items)
    desc = "            <description><![CDATA[\n                <ul>\n%s\n                </ul>\n            ]]></description>\n" % lis
title = version + (" (beta)" if channel == "beta" else "")
chan = "            <sparkle:channel>%s</sparkle:channel>\n" % channel if channel == "beta" else ""
item = (
    "        <item>\n"
    "            <title>%s</title>\n%s"
    "            <pubDate>%s</pubDate>\n%s"
    "            <sparkle:version>%s</sparkle:version>\n"
    "            <sparkle:shortVersionString>%s</sparkle:shortVersionString>\n"
    "            <sparkle:minimumSystemVersion>%s</sparkle:minimumSystemVersion>\n"
    '            <enclosure url="%s" %s type="application/octet-stream"/>\n'
    "        </item>\n"
) % (title, desc, email.utils.formatdate(localtime=True), chan, build, version, min_os, url, sig_attrs)
anchor = s.find("        <item>")
if anchor < 0:
    anchor = s.index("    </channel>")
open(feed, "w", encoding="utf-8").write(s[:anchor] + item + s[anchor:])
PY
if command -v xmllint >/dev/null; then xmllint --noout "$FEED" || die "$FEED nie jest poprawnym XML"; fi
echo "  $FEED: dopisano $VERSION${CHANNEL:+ (kanał $CHANNEL)} (build $BUILD) → $DMG_URL"

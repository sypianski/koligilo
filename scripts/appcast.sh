#!/bin/bash
# Dopisuje wydanie do macapp/appcast.xml (kanał Sparkle). Uruchamiać NA MACU, PO notaryzacji i
# staplerze DMG: podpis EdDSA i rozmiar liczą się z ostatecznego pliku (stapler go zmienia).
#   scripts/appcast.sh dist/koligilo-0.12.0.dmg [plik-z-notatkami]
# Notatki: zwykły tekst, jedna zmiana na wiersz zaczynający się od „- ” (jak w diktilo);
# trafiają do okna Sparkle jako lista. Bez pliku wpis nie ma opisu.
# Wersję, numer buildu (sparkle:version) i minimalny macOS czyta z dist/koligilo.app — czyli z tej
# samej aplikacji, która jest w DMG. Adres DMG to stały tag wydania (nie „latest”).
# Kanał beta (TASK-98): wersja X.Y.Z-beta.N trafia do tego samego appcastu jako <item> z
# <sparkle:channel>beta</sparkle:channel> — widzą go tylko aplikacje, których panel ma włączoną betę
# (macapp/main.swift: allowedChannels). Stabilne wpisy nie mają znacznika kanału i widzą je wszyscy.
# Kolejność wydań wyznacza sparkle:version (CFBundleVersion = znacznik czasu builda), NIE numer
# wersji: użytkownik bety dostaje najnowszy z obu kanałów wg czasu publikacji, a stabilny tylko
# stabilne. Dlatego po bety.N wydanie stabilne X.Y.Z (zbudowane później) jest dla użytkownika bety
# nowsze, a beta zbudowana później niż stabilna jest nowsza od niej.
# Zmienne: SPARKLE_KEY_FILE (domyślnie ~/.config/koligilo/sparkle_ed_private.txt, chmod 600),
# SKIP_STAPLE_CHECK=1 (tylko próby: pominięcie sprawdzenia staplera), APP (domyślnie dist/koligilo.app).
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

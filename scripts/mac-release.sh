#!/bin/bash
# koligilo release: bumps the version, builds and notarizes the DMG (Sparkle + appcast), assembles the release files
# (Windows/Linux, plugin, SHA256SUMS), and after an explicit "yes" pushes the code, creates a GitHub Release and
# publishes the appcast.   scripts/mac-release.sh <X.Y.Z | X.Y.Z-beta.N> <notes-file>
#
# Beta (TASK-98): version X.Y.Z-beta.N (e.g. 0.14.0-beta.1) makes a PUBLIC beta: tag vX.Y.Z-beta.N,
# GitHub Release marked as pre-release (not "latest", so releases/latest and the stable channel
# do not see it), an appcast entry with the beta channel (seen only by apps with beta enabled in the panel)
# and the same files as a regular release. The file koligilo.koplugin.zip MUST be in the release: koligilo servers
# download the plugin beta for readers from exactly this file. A beta does not touch the README or the card
# on sypian.ski (app.json) -- they show the stable version.
#
# Notes: plain text, one change per line starting with "- " (the release body on GitHub
# and the list in the Sparkle window). Run in Terminal.app ON THE MAC (notarytool and signing need
# an unlocked keychain; it will not work over SSH), on a clean branch main = public/main.
# `gh` is not logged in on the Mac, so the Release is created over SSH on the host with `gh`, which also
# serves the appcast. The name of that host is not here (the repo is public): set KOLIGILO_VPS (SSH host)
# in the environment or in scripts/release.env (outside the repo):
#     KOLIGILO_VPS=<host-ssh>
# Order matters: the DMG in the GitHub Release BEFORE the appcast (the channel must not point to a 404);
# sypian.ski returns index.html with status 200 for missing files, so the appcast must exist on the
# server before the first Sparkle-enabled DMG reaches users.
# Stable releases are never pre-release (releases/latest skips pre-releases, so a stable one must not
# be one); only betas (X.Y.Z-beta.N) are pre-release.
set -euo pipefail
cd "$(dirname "$0")/.."

[ -f scripts/release.env ] && . scripts/release.env
VPS="${KOLIGILO_VPS:?ustaw KOLIGILO_VPS (host SSH, który tworzy Release i serwuje appcast) w środowisku albo w scripts/release.env}"
REPO=sypianski/koligilo
REMOTE=public
FEED_URL=https://sypian.ski/koligilo/appcast.xml
FEED_DEST='www/sypian.ski/koligilo/appcast.xml'
KEY_FILE="${SPARKLE_KEY_FILE:-$HOME/.config/koligilo/sparkle_ed_private.txt}"

die() { echo "Błąd: $*" >&2; exit 1; }

[ $# -eq 2 ] || die "użycie: $0 <X.Y.Z | X.Y.Z-beta.N> <plik-z-notatkami>"
VERSION=$1
NOTES=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+(-beta\.[0-9]{1,3})?$ ]] || die "wersja ma być X.Y.Z albo X.Y.Z-beta.N, a jest „$VERSION”"
BETA=""; [[ $VERSION == *-beta.* ]] && BETA=1
[[ $VERSION != *-beta.0 ]] || die "numeracja bet zaczyna się od 1"
[ -s "$NOTES" ] || die "plik z notatkami „$NOTES” jest pusty albo go nie ma"
grep -q '^- ' "$NOTES" || die "plik z notatkami nie ma wierszy zaczynających się od „- ”"
[ -s "$KEY_FILE" ] || die "brak klucza prywatnego Sparkle ($KEY_FILE; kopia w 1Password, vault robot)"
[ -s macapp/sparkle_ed_public.txt ] || die "brak macapp/sparkle_ed_public.txt (klucz publiczny Sparkle)"
[ "$(git rev-parse --abbrev-ref HEAD)" = main ] || die "nie jesteś na gałęzi main"
[ -z "$(git status --porcelain)" ] || die "drzewo robocze nie jest czyste"
git fetch -q "$REMOTE"
[ -z "$(git rev-list HEAD.."$REMOTE"/main)" ] || die "$REMOTE/main ma commity, których nie masz — najpierw git pull"
git rev-parse -q --verify "refs/tags/v$VERSION" >/dev/null && die "tag v$VERSION już istnieje"

CURRENT=$(grep -o 'Version = "[^"]*"' main.go | cut -d'"' -f2)
# order as in semver: X.Y.Z-beta.N < X.Y.Z (a beta has number N, a stable one has "infinity")
python3 -c 'import sys,re
def v(s):
    m = re.match(r"^(\d+)\.(\d+)\.(\d+)(?:-beta\.(\d+))?$", s)
    return (int(m[1]), int(m[2]), int(m[3]), int(m[4]) if m[4] else float("inf"))
sys.exit(v(sys.argv[2]) <= v(sys.argv[1]))' \
  "$CURRENT" "$VERSION" || die "nowa wersja $VERSION musi być wyższa niż obecna $CURRENT"

echo "==> Podbijam wersję $CURRENT -> $VERSION (main.go, _meta.lua wtyczki, README, docs/ARCHITEKTURA.md)"
sed -i '' "s/^var Version = \"$CURRENT\"/var Version = \"$VERSION\"/" main.go
sed -i '' "s/version = \"$CURRENT\",/version = \"$VERSION\",/" plugin/koligilo.koplugin/_meta.lua
TODAY=$(LC_ALL=C python3 -c 'import datetime as D; d=D.date.today(); print(d.day, d.strftime("%B"), d.year)')
if [ -z "$BETA" ]; then # the README shows the stable version; the current number may be a beta, so a general pattern
  sed -i '' -E -e "s/Version [0-9.]+(-beta\.[0-9]+)? · updated [0-9]* [A-Za-z]* [0-9]*/Version $VERSION · updated $TODAY/" \
    -e "s/version [0-9.]+(-beta\.[0-9]+)?, released [0-9]* [A-Za-z]* [0-9]*/version $VERSION, released $TODAY/" README.md
fi
sed -i '' "s/^## Stan ($CURRENT)/## Stan ($VERSION)/" docs/ARCHITEKTURA.md
grep -q "var Version = \"$VERSION\"" main.go || die "nie udało się podbić main.go"
grep -q "version = \"$VERSION\"," plugin/koligilo.koplugin/_meta.lua || die "nie udało się podbić _meta.lua"
grep -q "^## Stan ($VERSION)" docs/ARCHITEKTURA.md || die "nie udało się podbić docs/ARCHITEKTURA.md (nagłówek „Stan”)"
scripts/version-guard.sh || die "wersje po podbiciu są niespójne (version-guard)"
git add main.go plugin/koligilo.koplugin/_meta.lua README.md docs/ARCHITEKTURA.md
git commit -q -m "chore(release): wersja $VERSION"

echo "==> Aplikacja: podpis, notaryzacja, appcast (kilka minut)"
RELEASE_NOTES="$NOTES" NOTARIZE=1 scripts/mac-app.sh
DMG="dist/koligilo-$VERSION.dmg"
[ -f "$DMG" ] || die "spodziewałem się $DMG"

echo "==> Pozostałe pliki wydania + SHA256SUMS"
make release-files
REL=dist/release
for f in koligilo.dmg koligilo-windows-amd64.exe koligilo-linux-amd64 koligilo-linux-arm64 koligilo.koplugin.zip SHA256SUMS; do
  [ -f "$REL/$f" ] || die "brak $REL/$f"
done
grep -q ' koligilo.dmg$' "$REL/SHA256SUMS" || die "SHA256SUMS nie zawiera koligilo.dmg"

xmllint --noout macapp/appcast.xml || die "macapp/appcast.xml nie jest poprawnym XML"
grep -q "<sparkle:shortVersionString>$VERSION<" macapp/appcast.xml || die "appcast nie ma wersji $VERSION"
git add macapp/appcast.xml
git commit -q -m "chore(appcast): koligilo $VERSION"

cat <<EOT

==================== GOTOWE DO PUBLIKACJI ====================
$([ -n "$BETA" ] && printf '%s\n' "!!! PUBLICZNA BETA: push na $REMOTE (repo publiczne) i pre-release na GitHubie, widoczny dla każdego." "    Aplikacje i serwery na kanale stabilnym jej nie dostaną; kanał beta — tak." )
Wersja:     $VERSION (macOS $(/usr/libexec/PlistBuddy -c "Print :LSMinimumSystemVersion" dist/koligilo.app/Contents/Info.plist)+)
Pliki:      $(ls "$REL" | tr '\n' ' ')
DMG:        $(du -h "$DMG" | cut -f1)
Commity:    $(git log --oneline "$REMOTE"/main..HEAD | wc -l | tr -d ' ') do wypchnięcia na $REMOTE/main (repo publiczne)
Notatki:
$(cat "$NOTES")

To zrobi:
  1. git push $REMOTE main + tag v$VERSION
  2. GitHub Release v$VERSION w $REPO z plikami z $REL (przez $VPS)${BETA:+, jako PRE-RELEASE (beta)}
  3. publikacja appcastu: $FEED_URL  -> $([ -n "$BETA" ] && echo "aplikacje ze Sparkle z włączoną betą (kanał beta)" || echo "każda zainstalowana aplikacja ze Sparkle")
==============================================================
EOT
read -r -p "Opublikować? Wpisz 'yes': " ANSWER
if [ "$ANSWER" != yes ]; then
  echo "Nie opublikowano. Lokalne commity zostają; cofniesz je: git reset --hard $REMOTE/main"
  exit 1
fi

echo "==> Push"
git tag "v$VERSION"
git push -q "$REMOTE" main "v$VERSION"

echo "==> GitHub Release (przez $VPS)"
STAGE="/tmp/koligilo-release-$VERSION"
ssh -n "$VPS" "rm -rf $STAGE && mkdir -p $STAGE"
scp -q "$REL"/* "$VPS:$STAGE/"
scp -q "$NOTES" "$VPS:$STAGE/notes.md"
ssh -n "$VPS" "cd $STAGE && gh release create v$VERSION koligilo.dmg koligilo-windows-amd64.exe koligilo-linux-amd64 koligilo-linux-arm64 koligilo.koplugin.zip SHA256SUMS \
  -R $REPO --title 'koligilo $VERSION' --notes-file notes.md --verify-tag ${BETA:+--prerelease} && cd / && rm -rf $STAGE"

# Only once the DMG can be downloaded -- the channel must not point to a 404.
echo "==> Appcast"
scp -q macapp/appcast.xml "$VPS:$FEED_DEST"
# The card on sypian.ski reads the version number from app.json next to the appcast -- without this the old one stays.
# (bash -s, because the host's login shell may be fish)
# A beta does not change the card (it shows the stable version).
[ -n "$BETA" ] || ssh "$VPS" bash -s "$VERSION" "$(date +%F)" <<'REMOTE' || echo "UWAGA: nie podbito www/sypian.ski/koligilo/app.json — zrób to ręcznie"
sed -i -e "s/\"version\": \"[0-9.]*\"/\"version\": \"$1\"/" \
       -e "s/\"updated\": \"[0-9-]*\"/\"updated\": \"$2\"/" www/sypian.ski/koligilo/app.json
REMOTE

echo "==> Sprawdzam"
curl -fsS "$FEED_URL" | xmllint --noout - || die "opublikowany appcast nie jest poprawnym XML"
curl -fsS "$FEED_URL" | grep -q "<sparkle:shortVersionString>$VERSION<" || die "opublikowany appcast nie ma wersji $VERSION (cache Cloudflare? sprawdź za chwilę)"
DMG_URL="https://github.com/$REPO/releases/download/v$VERSION/koligilo.dmg"
REMOTE_LEN=$(curl -fsSLI "$DMG_URL" | awk 'tolower($1)=="content-length:"{v=$2} END{print v}' | tr -d '\r')
LOCAL_LEN=$(stat -f %z "$REL/koligilo.dmg")
[ "$REMOTE_LEN" = "$LOCAL_LEN" ] || die "rozmiar DMG: na GitHubie $REMOTE_LEN, lokalnie $LOCAL_LEN"

echo
echo "Wydano koligilo $VERSION."

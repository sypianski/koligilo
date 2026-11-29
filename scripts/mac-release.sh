#!/bin/bash
# Wydanie koligilo: podbija wersję, buduje i notaryzuje DMG (Sparkle + appcast), składa pliki wydania
# (Windows/Linux, wtyczka, SHA256SUMS), a po jawnym „yes” wypycha kod, tworzy GitHub Release i
# publikuje appcast.   scripts/mac-release.sh <X.Y.Z> <plik-z-notatkami>
#
# Notatki: zwykły tekst, jedna zmiana na wiersz zaczynający się od „- ” (treść wydania na GitHubie
# i lista w oknie Sparkle). Uruchamiać w Terminal.app NA MACU (notarytool i podpis wymagają
# odblokowanego pęku kluczy; przez SSH nie zadziała), na czystej gałęzi main = public/main.
# `gh` nie jest zalogowane na Macu, więc Release powstaje przez SSH na hoście z `gh`, który też
# serwuje appcast. Nazwy tego hosta tu nie ma (repo jest publiczne): ustaw KOLIGILO_VPS (host SSH)
# w środowisku albo w scripts/release.env (poza repo):
#     KOLIGILO_VPS=<host-ssh>
# Kolejność jest ważna: DMG w GitHub Release PRZED appcastem (kanał nie może wskazywać 404);
# sypian.ski zwraca index.html z kodem 200 dla brakujących plików, więc appcast musi istnieć na
# serwerze, zanim pierwsze DMG ze Sparkle trafi do użytkowników.
# Wydania nigdy nie oznaczamy jako pre-release (releases/latest je pomija).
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

[ $# -eq 2 ] || die "użycie: $0 <X.Y.Z> <plik-z-notatkami>"
VERSION=$1
NOTES=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "wersja ma być X.Y.Z, a jest „$VERSION”"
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
python3 -c 'import sys; v=lambda s: tuple(map(int, s.split("."))); sys.exit(v(sys.argv[2]) <= v(sys.argv[1]))' \
  "$CURRENT" "$VERSION" || die "nowa wersja $VERSION musi być wyższa niż obecna $CURRENT"

echo "==> Podbijam wersję $CURRENT -> $VERSION (main.go, _meta.lua wtyczki, README, docs/ARCHITEKTURA.md)"
sed -i '' "s/^var Version = \"$CURRENT\"/var Version = \"$VERSION\"/" main.go
sed -i '' "s/version = \"$CURRENT\",/version = \"$VERSION\",/" plugin/koligilo.koplugin/_meta.lua
TODAY=$(LC_ALL=C python3 -c 'import datetime as D; d=D.date.today(); print(d.day, d.strftime("%B"), d.year)')
sed -i '' -e "s/Version $CURRENT · updated [0-9]* [A-Za-z]* [0-9]*/Version $VERSION · updated $TODAY/" \
  -e "s/version $CURRENT, released [0-9]* [A-Za-z]* [0-9]*/version $VERSION, released $TODAY/" README.md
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
Wersja:     $VERSION (macOS $(/usr/libexec/PlistBuddy -c "Print :LSMinimumSystemVersion" dist/koligilo.app/Contents/Info.plist)+)
Pliki:      $(ls "$REL" | tr '\n' ' ')
DMG:        $(du -h "$DMG" | cut -f1)
Commity:    $(git log --oneline "$REMOTE"/main..HEAD | wc -l | tr -d ' ') do wypchnięcia na $REMOTE/main (repo publiczne)
Notatki:
$(cat "$NOTES")

To zrobi:
  1. git push $REMOTE main + tag v$VERSION
  2. GitHub Release v$VERSION w $REPO z plikami z $REL (przez $VPS)
  3. publikacja appcastu: $FEED_URL  -> każda zainstalowana aplikacja ze Sparkle go zobaczy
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
  -R $REPO --title 'koligilo $VERSION' --notes-file notes.md --verify-tag && cd / && rm -rf $STAGE"

# Dopiero gdy DMG da się pobrać — kanał nie może wskazywać 404.
echo "==> Appcast"
scp -q macapp/appcast.xml "$VPS:$FEED_DEST"
# Karta na sypian.ski czyta numer wersji z app.json obok appcastu — bez tego zostaje stara.
# (bash -s, bo login shell hosta może być fish)
ssh "$VPS" bash -s "$VERSION" "$(date +%F)" <<'REMOTE' || echo "UWAGA: nie podbito www/sypian.ski/koligilo/app.json — zrób to ręcznie"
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

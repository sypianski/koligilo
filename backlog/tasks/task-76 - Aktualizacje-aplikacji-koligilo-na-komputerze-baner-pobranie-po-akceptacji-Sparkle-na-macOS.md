---
id: TASK-76
title: >-
  Aktualizacje aplikacji koligilo na komputerze: baner, pobranie po akceptacji,
  Sparkle na macOS
status: Done
assignee: []
created_date: '2026-11-29 15:26'
updated_date: '2026-11-29 17:54'
labels:
  - app
  - aktualizacje
dependencies: []
ordinal: 86000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Dziś aplikacja (macOS/Windows/Linux) nie sprawdza wydań. Decyzja usera (2026-11-29): wszystkie trzy warstwy. (1) Baner w panelu: serwer/aplikacja pyta GitHub releases/latest (stały adres, tylko https, bez przekierowań na obce hosty, rzadko + cache), porównuje z Version (Sync.versionNewer-podobnie, bez downgrade'u), panel pokazuje baner 'Dostępna wersja X'. (2) Pobranie po akceptacji (Windows/Linux, ewentualnie Mac bez Sparkle): klik 'Pobierz' → plik z releases, weryfikacja sha256 (wymaga publikowania sum przy wydaniu), otwarcie/zapis. Zgoda zawsze jawna w panelu, nigdy po cichu. (3) Sparkle na macOS: appcast, klucz EdDSA, zmiany w scripts/mac-app.sh i make release-files; NIE rusza bezpieczeństwa wtyczek (PC-004/PC-019). Uwaga: w trybie serwer-na-VPS ('koligilo serve') sprawdzanie ma być wyłączone domyślnie.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Etap 1 (warstwy 1 i 2) napisany w drzewie roboczym, niezacommitowany, wersja niepodbita.

Co jest: selfupdate.go (Updater: cache 6 h, po błędzie 30 min, "Sprawdź teraz" najwyżej co 30 s; pobranie w tle do katalogu Pobrane przez .part + rename po sprawdzeniu sha256 i rozmiaru), trasy /api/local/update, /check, /settings, /download w desktop.go (tylko panel za guard(); brak w serve i na nasłuchu czytników), LocalConfig.NoUpdateCheck (domyślnie sprawdzanie włączone), baner w panelu (web/app.js: updBanner, Pobierz / Później (24 h w localStorage) / Wyłącz sprawdzanie) i sekcja "Aktualizacje" w Aplikacja → Panel (przełącznik + "Sprawdź teraz"), CSS, wpisy i18n (web/i18n_en.js, i18n_en.go), selfupdate_test.go (httptest, bez prawdziwej sieci), bullet w CLAUDE.md.

Decyzje: (1) adresu pliku nie bierzemy z API, budujemy github.com/sypianski/koligilo/releases/download/v<wersja>/<nazwa> sami; (2) suma: pole digest z API (GitHub podaje je dla wydań, sprawdzone na v0.11.1), awaryjnie plik SHA256SUMS; wydanie z sumami bez wpisu dla naszego pliku = odrzucenie; wydanie bez żadnej sumy = pobranie tylko po jawnym potwierdzeniu w panelu (412 bez zgody); (3) plik nie dostaje bitu wykonywalnego, nic nie jest otwierane ani uruchamiane; (4) sieć: dictDialPolicy z netguard.go (tylko publiczny internet), bez proxy z otoczenia, przekierowania tylko na github.com i CDN wydań, tylko User-Agent z numerem wersji; (5) "Sprawdź teraz" działa także przy wyłączonym sprawdzaniu w tle (to świadome kliknięcie).

Zostaje do etapu 2: Sparkle na macOS (appcast, klucz EdDSA, scripts/mac-app.sh, make release-files). Na macOS baner z etapu 1 można wtedy zastąpić/uzupełnić Sparkle albo zostawić jako ścieżkę awaryjną. Do rozważenia: publikowanie SHA256SUMS w make release-files (dziś pokrywa to digest z GitHuba), przycisk "Pokaż w folderze" po pobraniu.

Weryfikacja: make test NIE został uruchomiony w tej sesji (VPS: heavy-guard blokuje go i rsync -a; MacBook online, ale kopia źródeł wymaga zgody usera). Przed commitem: skopiować repo na MacBooku i uruchomić make test (lua na MacBooku nie ma w PATH, jest luajit).

### Plan etapu 2 (Sparkle 2 na macOS) — 2026-11-29

Stan: `koligilo.app` bez sandboxa; `CFBundleVersion` = znacznik czasu (rośnie, zostaje). Zainstalowane 0.11.1 nie ma ani banera, ani Sparkle — pierwsze wydanie ze Sparkle (proponowane 0.12.0) trzeba zainstalować ręcznie z DMG.

1. **Bez dublowania banera.** Swift ustawia dla procesu Go env `KOLIGILO_UPDATES=sparkle` tylko gdy Sparkle faktycznie wystartował (`SUFeedURL` w plist). `NewUpdater` przy `managed=sparkle`: `Status` bez zapytania do GitHuba (`managed:"sparkle"`, `available:false`), `/check` i `/download` → 409, `NoUpdateCheck` ignorowane. `web/app.js`: `updBanner` zwraca null, `updSettings` pokazuje tekst „Aktualizacje obsługuje aplikacja (Sparkle)”. Nowe napisy do `i18n_en.js`/`i18n_en.go` + linter; testy w `selfupdate_test.go`. Build ad hoc / Go z terminala nie ustawia env → działa baner z etapu 1.
2. **Sparkle bez Xcode.** `scripts/sparkle-fetch.sh` (przypięta wersja + sha256, `.cache/` w .gitignore); `swiftc -F … -framework Sparkle -rpath @executable_path/../Frameworks`; `ditto` frameworka do `Contents/Frameworks/`; `SPUStandardUpdaterController` tworzony tylko gdy jest `SUFeedURL`; menu „Sprawdź aktualizacje…” i przełącznik automatycznego sprawdzania; `updaterWillRelaunchApplication` → `panel.stop()` (porty 47471, 7210). Plist: `SUFeedURL`, `SUPublicEDKey`, `SUEnableAutomaticChecks=YES`, `SUAutomaticallyUpdate=NO` (zgoda zawsze jawna). Klucze Sparkle tylko przy `NOTARIZE=1`. Podpis od środka (`$SIGN_KEYCHAIN`, `--options runtime --timestamp`, bez `--deep`): Autoupdate, Updater.app, XPC → Sparkle.framework → binarka Go → cała aplikacja. Licencja MIT Sparkle do README.
3. **Appcast.** `https://sypian.ski/koligilo/appcast.xml` (źródło: `macapp/appcast.xml`, scp do `~/www/sypian.ski/koligilo/`); enclosure → `releases/download/v<ver>/koligilo.dmg` (nie `latest`). `sparkle:version` = `CFBundleVersion` odczytany ze zbudowanej aplikacji. `scripts/appcast.sh` (sign_update + szablon, `xmllint`). Kolejność: podpis → notaryzacja → **staple** → dopiero `sign_update`/sha256/length. Publikacja: DMG w GitHub Release → dopiero appcast → `curl` sprawdza feed (sypian.ski zwraca index.html 200 dla brakujących plików — appcast musi istnieć przed pierwszym DMG ze Sparkle). Wydań nie oznaczać jako pre-release. Do sprawdzenia na Macu: czy `generate_appcast` zachowuje stare itemy.
4. **Klucz EdDSA.** `generate_keys --account koligilo` w Terminal.app na Macu (przez SSH pęk nie działa, błąd -25308); eksport poza repo (`~/.config/koligilo/sparkle_ed_private.txt`, chmod 600); kopia w 1Password vault `robot`; klucz publiczny w `macapp/sparkle_ed_public.txt`. Utrata klucza = brak aktualizacji dla zainstalowanych kopii.
5. **Skrypty/Makefile.** `mac-app.sh`: fetch, linkowanie, plist, podpis od środka, `VERSION` z env, tryb `NO_NOTARY=1`, wołanie `appcast.sh` po staple. Nowy `scripts/mac-release.sh` (czyste main, tag, `gh release create` z VPS, appcast, weryfikacja, monit „yes”). `Makefile`: cel `release-sums` → `dist/release/SHA256SUMS` (format `<hex>  <nazwa>`, czyta go `parseSums` w `selfupdate.go`), wołany z `release-files`. CLAUDE.md: bullet o Sparkle, ścieżka klucza, URL feedu; rozważyć rekord decyzji PC.
6. **Testy.** Build A (0.11.1, Developer ID, `NO_NOTARY=1`, feed `http://127.0.0.1:8000`) i B (0.11.2-test, klucz testowy) → aktualizacja A→B; po niej: stary proces Go zniknął, porty wolne, dane bez zmian, login item i zoom zachowane, `codesign --verify --deep --strict`, `spctl -a -vv`. Negatywne: zmieniony bajt DMG, zły klucz, niższa wersja, feed HTML/404, uruchomienie z DMG/Pobranych (translocation). Sprawdzić okno Sparkle w trybie `.accessory` (gentle reminders). Pełny łańcuch dopiero przy 0.12.0 → 0.12.1.
7. **Ryzyka.** Notaryzacja zagnieżdżonych binariów (każdy Mach-O własny podpis + hardened runtime + timestamp); ad hoc + hardened runtime + library validation; stary proces Go przy panelu uruchomionym z terminala; cache Cloudflare na appcast.xml; ewentualne włączenie sandboxa zmienia plan.
8. **Wymaga człowieka.** Numer wersji i hosting appcastu; `generate_keys` + zapis w 1Password; odblokowanie `SIGN_KEYCHAIN`, `make mac-app NOTARIZE=1`; ocena okien Sparkle; „yes” przy publikacji. Agent może sam: Go/JS/i18n/testy, skrypty, Makefile, Swift/plist, CLAUDE.md, nienotaryzowane buildy testowe na MacBooku.

### Etap 2 — kod i skrypty gotowe, bez klucza produkcyjnego (2026-11-29)

Zrobione (drzewo robocze, commit lokalny): tryb „managed” Updatera (env `KOLIGILO_UPDATES=sparkle`: status bez GitHuba, `/check` `/download` `/settings` → 409, `NoUpdateCheck` ignorowane), panel bez banera i z tekstem w ustawieniach, napisy EN, testy Go; Swift (`SPUStandardUpdaterController` tylko gdy w plist są `SUFeedURL` i `SUPublicEDKey`, menu „Sprawdź aktualizacje…” i przełącznik automatycznego sprawdzania, `panel.stop()` przed relaunchem, env dla procesu Go, łagodne przypomnienia w trybie `.accessory`); `scripts/sparkle-fetch.sh` (Sparkle 2.10.1, sha256 przypięte), `scripts/mac-app.sh` (linkowanie, ditto, podpis od środka, `NO_NOTARY`, `NO_SPARKLE`, `VERSION`/`BUILD` z env, appcast po staplerze, przy `NOTARIZE=1` odmowa bez `macapp/sparkle_ed_public.txt`), `scripts/appcast.sh`, `scripts/mac-release.sh`, `make release-sums` → `dist/release/SHA256SUMS`, `macapp/appcast.xml` (pusty kanał), licencja MIT Sparkle w `THIRD_PARTY_LICENSES`, bullet w CLAUDE.md.

Weryfikacja na MacBooku (kopia w `~/build/koligilo-sparkle`): `go vet` + `go test ./...` zielone; `make test` ma tylko znane 23 błędy Lua instalatora, reszta (Lua sync/i18n, node, linter i18n, `--check` kluczy) zielona. Build ad hoc ze Sparkle przechodzi (linkowanie `@rpath`, rpath `@executable_path/../Frameworks`, podpis od środka, `codesign --verify --deep --strict` ok, uniwersalny).

Wyniki punktów „do sprawdzenia na Macu”:
- **ad hoc + hardened runtime + library validation: NIE DZIAŁA.** dyld odmawia wczytania Sparkle („different Team IDs”). Dlatego ad hoc buduje się BEZ `--options runtime` (runtime tylko przy Developer ID, gdzie Team ID się zgadza); sonda ze Sparkle w tak podpisanym pakiecie ładuje się poprawnie. Developer ID + runtime: niesprawdzone (brak odblokowanego pęku).
- **generate_appcast zachowuje stare itemy** (przy istniejącym appcast.xml dopisuje nowy, „removed 0 old”), ale bierze adres z `SUFeedURL`/nazwy pliku (u nas asset to `koligilo.dmg` pod tagiem), więc kanał dopisuje `scripts/appcast.sh`, a nie generate_appcast.
- Format klucza `sign_update --ed-key-file` (base64 96 bajtów) sprawdzony na kluczu jednorazowym (podpis zweryfikowany openssl); klucz usunięty, produkcyjnego nie generowano.
- Odmowy: `NOTARIZE=1` bez klucza publicznego, z `NO_SPARKLE=1`, zły klucz; appcast.sh odrzuca duplikat wersji, nazwę DMG bez wersji; XML poprawny.

Zostaje dla człowieka: (1) `generate_keys --account koligilo` w Terminal.app, eksport do `~/.config/koligilo/sparkle_ed_private.txt` (chmod 600), kopia w 1Password (vault `robot`), klucz publiczny do `macapp/sparkle_ed_public.txt`; (2) numer wersji (proponowane 0.12.0) i `KOLIGILO_VPS` (scripts/release.env); (3) odblokowanie `SIGN_KEYCHAIN`, `NOTARIZE=1` (w tym sprawdzenie Developer ID + runtime + notaryzacji zagnieżdżonych binariów); (4) testy aktualizacji A→B z planu pkt 6 (okna Sparkle w trybie `.accessory`, translocation, negatywne) — wymagają uruchomienia aplikacji, a port 47471 zajmuje działająca aplikacja użytkownika; (5) `scripts/mac-release.sh` z „yes” — nic z tego nie uruchomiono.

Wydane jako 0.12.0 (2026-11-29): Release z SHA256SUMS i appcast na sypian.ski. Zostaje do sprawdzenia przy 0.12.1: aktualizacja przez Sparkle na prawdziwej aplikacji (0.12.0 -> 0.12.1) oraz okna Sparkle w trybie accessory.
<!-- SECTION:NOTES:END -->

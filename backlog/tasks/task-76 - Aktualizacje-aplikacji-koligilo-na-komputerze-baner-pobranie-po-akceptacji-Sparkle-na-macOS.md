---
id: TASK-76
title: >-
  Aktualizacje aplikacji koligilo na komputerze: baner, pobranie po akceptacji,
  Sparkle na macOS
status: In Progress
assignee: []
created_date: '2026-11-29 15:26'
updated_date: '2026-11-29 15:34'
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
<!-- SECTION:NOTES:END -->

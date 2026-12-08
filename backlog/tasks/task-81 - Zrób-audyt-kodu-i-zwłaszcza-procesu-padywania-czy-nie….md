---
id: TASK-81
title: >-
  Audyt kodu koligilo, zwłaszcza parowania czytnika z serwerem (scenariusze
  błędów)
status: Done
assignee: []
created_date: '2026-12-08 16:12'
updated_date: '2026-12-08 16:37'
labels:
  - tiketilo
dependencies: []
ordinal: 91000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Przegląd kodu koligilo pod kątem błędów, z naciskiem na **parowanie czytnika** (wszystkie trzy drogi: prośba w sieci lokalnej z kodem, kod 8 znaków przez punkt kontaktowy, kabel USB) po stronie serwera (`store.go`, `server.go`, `rendezvous.go`, `usb.go`, `desktop.go`), wtyczki (`main.lua`, `sync.lua`) i panelu (`web/app.js`: „Dodaj czytnik”, okno prośby). Przejść scenariusze: szczęśliwa ścieżka, przerwania (zamknięcie okna, utrata sieci, restart serwera w trakcie, wygaśnięcie TTL), powtórzenia i wyścigi (dwa czytniki naraz, podwójne zatwierdzenie, ponowne parowanie sparowanego czytnika), zgodność wersji (stary plugin / nowy panel i odwrotnie), tryby `local` / `remote` / `serve`.

Po czym poznać, że zrobione: lista znalezisk z oceną wagi i scenariuszem odtworzenia w notatce tiketu; oczywiste błędy poprawione z testami, a rzeczy wymagające decyzji opisane jako pytania albo osobne tikety.

Niejasności:
- „procesu padywania” (rozpoznawanie mowy) odczytane jako „procesu parowania”. Jeśli chodziło o gamepad (KOPad / padmap), audyt trzeba powtórzyć dla tamtej części.
- Słowa usera mówią o audycie i przewidywaniu scenariuszy, nie o poprawkach; poprawki tylko tam, gdzie błąd jest jednoznaczny.

_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

**Słowa usera**

> Zrób audyt kodu i zwłaszcza procesu padywania, czy nie będzie tam błędów przewić różne scenariusze.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: fable
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 52ad1c3956bc
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Audyt wykonany 2026-12-08: cztery równoległe przeglądy (parowanie: serwer, wtyczka, panel+kabel; reszta: rdzeń synchronizacji i zmiany od f2db283), znaleziska sprawdzone w kodzie. „Procesu padywania” odczytane jako „parowania” — jeśli chodziło o KOPad, audyt padmap trzeba zrobić osobno.

Wynik ogólny: brak scenariusza, w którym zwykłe użycie gubi ustawienia, wykonuje kod albo ujawnia token. Słabe miejsce parowania to rozjazd „panel mówi Połączono, czytnik nie jest połączony” (urządzenia-sieroty).

Poprawione w tym tikecie (z testami):
- serwer: wyścig na mapie grup urządzenia przy synchronizacji (`Store.DeviceEntries` pod zamkiem; wcześniej przełączenie grupy w panelu w chwili synchronizacji mogło zabić proces);
- serwer: termin odbioru tokenu liczony od zatwierdzenia / przejęcia kodu (prośba zatwierdzona tuż przed końcem 10 minut wygasała, zanim czytnik odpytał);
- serwer: `pairStart` odmawia w trakcie i po przenosinach (503 / 409);
- serwer: klient zdalnego punktu kontaktowego nie idzie za przekierowaniami (token w ciele claim), sukces tylko dla obiektu JSON (claim: `ok:true`), błąd bez treści dostaje komunikat;
- aplikacja: pętla wykrywania UDP nie kręci się przy trwałym błędzie gniazda;
- panel: prośby o połączenie dochodzą także, gdy fokus stoi w polu (kratki kodu) albo na zakładkach Konta / Wtyczki (`pollPending`); blokada „Zatwierdź” do końca odświeżenia, błąd nie przechodzi na obcą prośbę, klik na wygasłej prośbie pokazuje komunikat; `rvClaim` bez fałszywego błędu po zmianie znaku w trakcie;
- wtyczka: walidacja odpowiedzi na start parowania (`Sync.pairStartOK`, `Sync.pairTTL`; brak `id`, kod-tabela albo `expires_in` nie-liczba wywracały KOReadera), `error` nie-tekst; cofnięty zegar nie wyłącza automatycznej synchronizacji (`Sync.intervalPassed`); wpis Prefix z `|` w nazwie synchronizuje się (`Sync.parseID`); `http://Host.LOCAL` wielkimi literami przyjmowane; napisy na czytniku wskazują aktualne przyciski panelu („Dodaj czytnik” → „Dwie różne sieci”, „Kody się zgadzają, połącz”) wraz z tłumaczeniem.

Testy: `go vet`, `go test ./...` i wybrane testy z `-race` na MacBooku (świeży klon public/main + łatka) — zielone; lokalnie `lua tests/sync_test.lua` (462), `installer_test.lua` (251), `i18n_test.lua` (1601), testy `tests/*_test.js`, `node --check` — zielone. Uwaga: `tests/installer_test.lua` na macOS ma 23 błędy niezależne od tych zmian (czcionki, słowniki z polskimi znakami w nazwie, ścieżka bezwzględna) — na Linuksie przechodzi.

Nie wydane: zmiany są w kodzie bez podbicia wersji (0.12.3 w plikach) — przed budową trzeba podbić numer (version-guard).

Odłożone do decyzji: TASK-83 (sieroty: ponowne wydanie tokenu, anulowanie prośby, kolejność potwierdzenia adresu), TASK-84 (adres serwera: zmiana po sparowaniu, jedna reguła walidacji, nasłuch 7210, kabel w trybie „Mój serwer”, `serve` bez `--rendezvous`), TASK-85 (kabel, odpytywanie, drobne).

Nie objęte audytem: `transfer.go`, `plugins.go`, `fonts.go`, `dicts.go`, `gallery.go` (poza tym, co dotyka parowania) oraz zachowanie na fizycznych urządzeniach.

2026-12-08: user potwierdził, że „padywania” = parowania; audyt KOPad niepotrzebny.
<!-- SECTION:NOTES:END -->

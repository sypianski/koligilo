---
id: TASK-85
title: 'Audyt: kabel USB, odpytywanie na czytniku i drobne znaleziska spoza parowania'
status: Done
assignee: []
created_date: '2026-12-08 16:30'
updated_date: '2026-12-08 17:23'
labels:
  - audyt
dependencies: []
ordinal: 95000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Z audytu TASK-81, rzeczy mniejszej wagi albo wymagające sprawdzenia na urządzeniu.

Kabel (`usb.go`):
1. `findReaders` jest wołane co 3 s bez ochrony przed nakładaniem (każde to `adb devices` i kilka `adb shell` z limitem 60 s); przy zawieszonym `adb` procesy się piętrzą. `POST /api/local/usb/pair` też nie ma blokady (dwie karty = dwa urządzenia, jedno sierota). Propozycja: mutex i krótki cache, strażnik „odświeżanie w toku” w panelu.
2. Kopiowanie na dysk nie jest atomowe: odłączenie w trakcie zostawia mieszankę plików starej i nowej wtyczki, `os.WriteFile` obcina `koligilo.lua` przed zapisem, pliki usunięte w nowszej wersji wtyczki zostają. Propozycja: plik tymczasowy i `rename`, wtyczka przez katalog `.koligilo-new-koligilo`.
3. Ponowne parowanie kablem nadpisuje cały `settings/koligilo.lua` (znika `auto_sync = false`, własny `rendezvous`). Do sprawdzenia na Kindle/PocketBook: czy KOReader, który przeżył tryb dysku bez restartu, widzi nowy token (inaczej „Połącz…” założy drugie urządzenie) — panel powinien prosić o ponowne uruchomienie KOReadera.
4. Urządzenie adb w stanie `unauthorized` jest pomijane bez podpowiedzi; przy pustym `$USER` czytnik może pojawić się dwa razy; `running` znaczy „zainstalowany”.

Wtyczka:
5. Odpytywanie w trakcie parowania używa długich limitów czasu co 2–3 s: przy zerwanej sieci czytnik prawie nie reaguje, a po terminie pisze mylące „Kod wygasł”. Propozycja: krótki limit dla odpytań, po kilku błędach sieci „brak sieci”.
6. `request()` nie idzie za 308 ani za przekierowaniem POST (serwer z przekierowaniem http→https daje „błąd HTTP 301”).
7. Po `stopPlugin` „Synchronizuj teraz” kończy się bez słowa (`plugin_stopped` nigdy nie wraca do `false`); w trybie niecichym pokazać „uruchom KOReadera ponownie”. Do sprawdzenia, kiedy KOReader woła `stopPlugin`.
8. „Odłącz” i `saveConnection` zostawiają `sync_blocked`, `plugin_results`, `plugin_pending_dirs` — po połączeniu z innym serwerem trafiają tam stare zgłoszenia.
9. Do decyzji: przy pustej bazie (pierwsza synchronizacja, ponowne parowanie) nagrobek z serwera przegrywa z lokalną wartością, więc profil usunięty celowo na wszystkich czytnikach wraca po ponownym sparowaniu starego czytnika. Zostawić (nie kasować lokalnych danych po cichu) czy pytać?

Panel:
10. Okno prośby otwiera się z fokusem na „Odrzuć” także wtedy, gdy użytkownik pisze w formularzu (od TASK-81 prośby dochodzą też na „Kontach” i „Wtyczkach”) — rozważyć, czy Enter/spacja w tym momencie nie powinny być ignorowane przez chwilę.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wykonane 2026-12-08 (commit 4c5515c), wszystkie 10 punktów.

Kabel (usb.go):
1. findReaders: zamek (jedno skanowanie naraz, czekający dostają ten sam wynik) + pamięć podręczna 2,5 s (`readersTTL`, `forgetReaders` po parowaniu). `POST /api/local/usb/pair`: `usbPairMu.TryLock`, drugie równoległe → 409. Panel: `refresh({background})` nie startuje, gdy poprzednie trwa (`refreshBusy`); `pollPending` bez zmian.
2. Dysk: `installPluginDir` — nowa wersja do `plugins/.koligilo-new-koligilo`, stary → `.koligilo-old-koligilo`, nowy → `koligilo.koplugin`, stary kasowany; przy błędzie stary wraca; pliki usunięte w nowej wersji znikają. Konfiguracja `writeFileAtomic` (tmp + fsync + rename). Android: push do `.koligilo-new-koligilo`, zamiana jednym poleceniem `adb shell` (mv/mv/rm z przywróceniem), konfiguracja push do `koligilo.lua.koligilo-tmp` + `mv -f`.
3. Ponowne parowanie zachowuje `auto_sync`, `consents_hint_shown`, `rendezvous` (`readKeptSettings`: wzorzec tylko na poziomie głównej tabeli, bool albo adres z bezpiecznych znaków; parser `decodeLua` nie czyta formatu LuaSettings z wcięciami, więc wzorzec). Zgody i baza nie przechodzą (okno potwierdzenia w panelu to mówi). Komunikat po kablu na dysk: „Wysuń czytnik i uruchom KOReadera ponownie (jeśli był włączony)…”.
4. adb `unauthorized` → pozycja z podpowiedzią, bez przycisku (serwer też odmawia); `dedupRoots` po EvalSymlinks; zmienna `running` w pairAndroid → `installed` (to nie było pole JSON).

Wtyczka:
5. Odpytywanie parowania z limitem {5, 8} s (`POLL_TIMEOUTS`); licznik błędów sieci z rzędu, po ≥3 komunikat po terminie mówi o braku sieci / Wi-Fi (`Sync.netDown`). Komunikat dopiero przy wygaśnięciu — okna InfoMessage z kodem nie da się zmienić w locie, a osobne powiadomienie wymagałoby kolejnego widżetu.
6. `request()`: GET za 301/302/303/307/308 (`Sync.REDIRECT_CODES`); POST/DELETE nie idą, zwracają `{error = "Serwer przekierowuje pod inny adres (%1) — wpisz ten adres w koligilo."}` z `Sync.redirectLabel` (schemat + host[:port], bez loginu i znaków sterujących, ≤80 znaków).
7. Po `stopPlugin` ręczna synchronizacja pokazuje „koligilo jest zatrzymane — uruchom KOReadera ponownie.”; cicha milczy.
8. `saveConnection` i „Odłącz” czyszczą `sync_blocked`, `plugin_results`, `plugin_pending_dirs`, a także `plugin_rejected_key` i `self_update_rejected` (odrzucone propozycje poprzedniego serwera). Zgody zostają.
9. Zachowanie bez zmian; tekst `askFirstSync` (PL i EN) mówi, że przy różnicach wygrywa serwer, a usunięte gdzie indziej ustawienia, które ten czytnik ma, wrócą na serwer. Wpis w CLAUDE.md jako świadoma decyzja.
10. Okno prośby otwarte, gdy fokus był w polu tekstowym: przez 700 ms Enter/spacja (keydown i keyup) w oknie są wstrzymywane; fokus dalej na „Odrzuć”.

Testy: na MacBooku `go vet`, `go test ./...`, `-race` (USB/Pair/Rendezvous/Desktop/nowe testy) i `make e2e` (113 + 10 ok) — zielone. Lokalnie `sync_test.lua` 508, `installer_test.lua` 277, `i18n_test.lua` 1809, testy `tests/*_test.js`, `i18n-lint-web` — zielone. Uwaga: `gofmt -l` z Go 1.27 na Macu zgłasza `i18n_en.go` i `padmap_test.go` także na czystym public/main — różnica wersji gofmt, nie ta zmiana.

Do sprawdzenia na urządzeniu: wymiana katalogu przez adb (zachowanie `adb push katalog nieistniejący_cel` zależy od wersji adb — nowe tworzą cel z zawartością); Kindle/Kobo/PocketBook po trybie dysku bez restartu KOReadera (czy nie nadpisze nowego koligilo.lua starą kopią z pamięci); komunikat o braku sieci po terminie parowania.
<!-- SECTION:NOTES:END -->

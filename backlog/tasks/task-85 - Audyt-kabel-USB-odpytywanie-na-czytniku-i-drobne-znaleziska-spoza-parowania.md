---
id: TASK-85
title: 'Audyt: kabel USB, odpytywanie na czytniku i drobne znaleziska spoza parowania'
status: To Do
assignee: []
created_date: '2026-12-08 16:30'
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

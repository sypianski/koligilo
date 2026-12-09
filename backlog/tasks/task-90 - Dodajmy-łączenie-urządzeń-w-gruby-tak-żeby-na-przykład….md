---
id: TASK-90
title: 'Grupy czytników: osobne marginesy i wygląd dla małych czytników i tabletów'
status: Done
assignee: []
created_date: '2026-12-09 14:40'
updated_date: '2026-12-09 15:07'
labels:
  - tiketilo
dependencies: []
ordinal: 100000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Grupy czytników: czytniki o podobnym ekranie (np. małe czytniki vs tablet i duże czytniki) mają własny zestaw wartości wybranych ustawień (marginesy, rozmiar czcionki i reszta wyglądu), a pozostałe ustawienia (gesty, słowniki, konta) zostają wspólne. Użytkownik sam tworzy grupy w panelu i przypisuje do nich czytniki. Gotowe, gdy: dwa czytniki w różnych grupach dostają różne marginesy, czytnik bez grupy dalej dostaje wartości wspólne, a zmiany da się robić w panelu („Urządzenia” → grupy, „Ustawienia czytników” → przełącznik grupy). Niejasność rozstrzygnięta przez agenta: które ustawienia są osobne — domyślnie cały „wygląd” (czcionka, marginesy, stopka, style), do zmiany per grupa; konta i dane logowania zawsze wspólne.

_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

**Słowa usera**

> Dodajmy łączenie urządzeń w gruby, tak żeby na przykład małe czytniki dostawały jeden zestaw ustawień, marginesów, a tablet i duże czytniki inne, żeby użytkownik sobie mógł te czytniki połączyć jakoś sensownie w grupy.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 5c42322be46d
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zrobione (lokalnie, bez wydania — wersja nadal 0.12.4, przed budową trzeba podbić: make version-guard zgłosi różnicę względem taga):
- Serwer (readergroups.go, store.go, server.go): grupy czytników z własną przestrzenią wartości dla wybranych grup katalogu (domyślnie kategoria „wygląd”; konta/Secret nigdy). spaceLocked wybiera przestrzeń, więc wtyczka bez zmian — czytnik z grupy dostaje po prostu inne values/deleted. Utworzenie grupy / dodanie grupy katalogu do zakresu kopiuje bieżące wartości wspólne (czytniki nic nie czują), zdjęcie z zakresu odkłada wartości w uśpieniu, usunięcie grupy zwalnia czytniki do wartości wspólnych. Trasy: reader-groups (POST/POST {id}/DELETE), devices/{id}/reader-group, values z polem group. Przenosiny (transfer.go) niosą reader_groups; fillReaderGroups czyści niezaufane dane z archiwum.
- Panel: karta „Grupy czytników” w „Urządzeniach” (tworzenie, zmiana nazwy i zakresu, usuwanie), pole „Grupa” na karcie czytnika, przełącznik „Ustawienia dla: Wspólne | grupy” w „Ustawieniach czytników” (zapisy idą z group, wiersze ustawień spoza zakresu mają znacznik „wspólne dla wszystkich”). Angielskie napisy panelu i serwera, wiersz w glosariuszu.
- Testy: readergroups_test.go (9 przypadków: rozdzielenie, zapis z widoku grupy, reguły zakresu, ponowne rozdzielanie/seed, usuwanie, HTTP+state, restart i niezaufane archiwum); pełne go vet + go test . przeszły na Macu Studio (~/build/koligilo-task90, kopia v0.12.4 + moje pliki), node tests i18n/preview/padmap/luaser/ko_opts/dicts lokalnie OK; smoke w headless Chrome na Studio: karta, przypisanie, przełącznik grup pokazuje 14 pt (tablet) vs 22 pt (małe/wspólne), brak błędów JS.
- Nie uruchomiono: lua tests / make e2e (wtyczka bez zmian).
Uwagi: (1) w web/app.js, web/preview.js i tests/preview_test.js równolegle pracuje sesja TASK-89 (podgląd czcionek) — commit objął tylko moje hunki. (2) Przeniesienie czytnika do grupy o innych wartościach nadpisze jego lokalne ustawienia wartościami grupy przy następnej synchronizacji (wygrywa serwer).

Decyzja usera z serii UX „Urządzenia” (aspektilo koligilo-urzadzenia-ux, 2026-12-09): grupy czytników mają MIEĆ DWA miejsca w ekranie Urządzenia — (1) karta „Grupy” pod listą czytników (co grupa ma osobno, ile czytników, Zmień / Usuń, „＋ Nowa grupa”), (2) pole „Grupa ▾” do przypisania na karcie czytnika; ORAZ lista podzielona nagłówkami grup („Małe czytniki · 3 czytniki” z linkiem Zmień, potem „Bez grupy”, przypisanie też przez menu ⋯ → Przenieś do grupy). Makiety: /tmp/claude-1000/s/471563349811/scratchpad/ux/urzadzenia/zrzuty. Reszta ekranu Urządzenia (tabela, zgody, kafel dodawania) jest wdrażana osobno — sprawdź git log web/app.js przed edycją.
<!-- SECTION:NOTES:END -->

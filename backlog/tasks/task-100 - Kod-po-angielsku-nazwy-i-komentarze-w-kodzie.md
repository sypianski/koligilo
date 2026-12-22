---
id: TASK-100
title: 'Kod po angielsku: nazwy i komentarze w kodzie'
status: In Progress
assignee: []
created_date: '2026-12-22 15:41'
updated_date: '2026-12-22 16:12'
labels:
  - kod-po-angielsku
dependencies: []
priority: high
ordinal: 110000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Przetłumaczyć kod na angielski wg zasady „Kod po angielsku” (globalny `~/.claude/CLAUDE.md`): nazwy zmiennych, funkcji, klas i plików kodu oraz komentarze i docstringi. Teksty UI, dokumentacja dla ludzi i commity zostają po polsku; nazwy własne i terminy dziedzinowe też.

Dotyczy: koligilo. Grupa w przeglądzie: publiczne.

Stan z przeglądu 22 XII 2026 (`~/konfig/dev/kod-po-angielsku.md`):
- komentarze po polsku: 3338 / 4690
- nazwy: trochę (`wtyczki`)
- Głównie komentarze. Publiczne repo `koligilo` dostaje zmianę przy wydaniu.

Nazw, od których zależy coś na zewnątrz (klucze zapisanych danych i ustawień, pola API i bazy, flagi CLI, pliki czytane przez inne programy), nie zmieniać bez migracji i zgody usera.

Zrobione, gdy: `python3 ~/konfig/dev/kod-po-angielsku-skan.py .` nie pokazuje polskich komentarzy ani polskich słów w nazwach (poza wyjątkami), testy przechodzą, a wiersz w przeglądzie jest poprawiony.

Zbiorczy tiket: dev TASK-34 (apki publiczne).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Fala 1 (22 XII 2026): komentarze i docstringi przetłumaczone na angielski we wszystkich plikach kodu (web/app.js, wtyczka Lua, serwer Go, testy Go/Lua/JS, scripts, macapp, docs; generator i wygenerowane pliki spójnie). Skan: komentarze PL 3338 -> 10 (zostają celowo: tekst pomocy CLI w main.go to tekst dla użytkownika, wartości state w dictcatalog.go po polsku, bo to dane na drucie). Zmieniono tylko tekst komentarzy (kontrola: te same liczby linii, część kodowa linii bez zmian). Słowniczek PL->EN w CLAUDE.md. Testy na Studio: go vet + go test OK; TestRoutesBuild oblewa także na HEAD na Studiu (401, nie z tej zmiany); lua installer_test (1 fail) i i18n_test (1 fail) oblewają tak samo na HEAD; reszta testów JS/Lua OK. ZOSTAJE: etap nazw (identyfikatory 'wtyczki' itp., nonen_tokens ok. 2850, głównie terminy dziedzinowe) -- osobna sesja; nie ruszano kluczy zapisanych danych, pól API i flag CLI. Bez wydania i bez zmiany wersji; publiczne repo dostanie zmianę przy zwykłym wydaniu.
<!-- SECTION:NOTES:END -->

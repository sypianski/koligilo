---
id: TASK-67.3
title: 'EN: warstwa i18n wtyczki KOReadera (main.lua, sync.lua)'
status: Done
assignee:
  - '@claude'
created_date: '2026-11-28 14:50'
updated_date: '2026-11-28 16:20'
labels:
  - i18n
dependencies: []
parent_task_id: TASK-67
ordinal: 70000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Napisy w menu i oknach wtyczki (ok. 550 linii w main.lua i sync.lua) przez mechanizm KOReadera (gettext/_()) albo własny katalog pl/en; język z ustawień KOReadera. Zachować istniejące testy tests/sync_test.lua i tests/installer_test.lua (atrapy KOReadera). Okna zgód (plugins_allowed, fonts_allowed, self_update, merge_after_sync) muszą zachować dokładne znaczenie — to pytania o zgodę, nie kosmetyka.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Wszystkie napisy menu i ConfirmBoxów przez jeden mechanizm tłumaczeń
- [x] #2 Język wtyczki wynika z języka KOReadera, z awaryjnym polskim
- [x] #3 make test przechodzi
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
AC1: owinięto 2 nieowinięte napisy (input_hint, „za duży plik”); 187 wywołań _() już było. AC2: i18n.lua: język pl* → polski, inny/brak ustawienia → angielski, brak G_reader_settings → polski; brak klucza w katalogu → polski. AC3: make test przechodzi (go vet/test, lua sync 346, installer 209, i18n 85, node). Katalog i18n_en.lua ma 16 wpisów; reszta (ok. 170 kluczy) w tłumaczeniu. Obserwacja: samoaktualizacja nie kompiluje i18n.lua/i18n_en.lua z ZIP-a (brak i18n.lua nie psuje wtyczki, zostaje polski) — do rozważenia po zakończeniu TASK-39.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Wtyczka KOReadera ma warstwę i18n (polski tekst jako klucz, katalog angielski, język z ustawień KOReadera) i test pilnujący katalogu
<!-- SECTION:FINAL_SUMMARY:END -->

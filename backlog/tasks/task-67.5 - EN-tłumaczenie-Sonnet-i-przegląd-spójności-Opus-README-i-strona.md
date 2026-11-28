---
id: TASK-67.5
title: 'EN: tłumaczenie (Sonnet) i przegląd spójności (Opus), README i strona'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-11-28 14:50'
updated_date: '2026-11-28 17:12'
labels:
  - i18n
dependencies: []
parent_task_id: TASK-67
ordinal: 72000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Po warstwach i18n: Sonnet tłumaczy hurtem plik po pliku z glosariuszem, Opus robi jeden przegląd spójności i ostrych terminów (zgody, parowanie, bezpiecznik, przenosiny). Dodatkowo README.md ma dziś zdanie «The panel and the reader plugin are in Polish for now» oraz plakietkę interface-Polski — zaktualizować po wydaniu, to samo na stronie sypian.ski/koligilo. Wydanie: podbicie wersji wszędzie spójnie.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Komplet kluczy en bez pustych i bez kopii polskiego
- [x] #2 Opus przejrzał spójność wg glosariusza, poprawki naniesione
- [ ] #3 README i strona bez informacji, że panel jest tylko po polsku
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Etap 1 (2026-11-28): tłumaczenie katalogu wtyczki (i18n_en.lua) i reszty komunikatów serwera Go (i18n_en.go) — Sonnet. Etap 2: napisy panelu po warstwie i18n panelu. Etap 3: przegląd spójności Opus, README i strona.

Etap 1 gotowy (commit lokalny): wtyczka 168/168 literałów _() przetłumaczone + test kompletności; serwer Go 359 wpisów (katalog grup, kategorie, opisy czcionek, komunikaty error/message) + testy kompletności. make test zielony. Do przeglądu Opusa (z notatek agentów): okna zgód wtyczki, „Add reader with code” (polski oryginał nieaktualny wobec przycisku panelu „Dodaj czytnik”), „contact point”, nazwy menu KOReadera „Cloud storage”/„Cloud sync” (domysły), „Status bar and progress bar” dla „Stopka i pasek postępu”, „Pozwól aktualizować koligilo (teraz %1)”. Nieprzetłumaczone z zamierzonych powodów: API czytników /api/v1, http.Error i logi, pola note/device_error/reason/NeverSynced, stany zadań słowników. Etap 2 (panel) czeka na warstwę i18n panelu (TASK-67.2).

2026-11-28: etap 2 (panel, 4 paczki Sonnet) i przegląd spójności Opus (71 poprawek, glosariusz: sekcja Rozstrzygnięte, ścieżki menu KOReadera zweryfikowane w v2026.07.2) gotowe. Zostaje: README i strona sypian.ski/koligilo (AC3), nazwy opcji KOReadera z generatora, podbicie wersji przy wydaniu.
<!-- SECTION:NOTES:END -->

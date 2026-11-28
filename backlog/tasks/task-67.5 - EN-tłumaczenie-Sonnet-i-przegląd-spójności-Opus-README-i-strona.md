---
id: TASK-67.5
title: 'EN: tłumaczenie (Sonnet) i przegląd spójności (Opus), README i strona'
status: Done
assignee:
  - '@claude'
created_date: '2026-11-28 14:50'
updated_date: '2026-11-28 17:34'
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
- [x] #3 README i strona bez informacji, że panel jest tylko po polsku
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Etap 1 (2026-11-28): tłumaczenie katalogu wtyczki (i18n_en.lua) i reszty komunikatów serwera Go (i18n_en.go) — Sonnet. Etap 2: napisy panelu po warstwie i18n panelu. Etap 3: przegląd spójności Opus, README i strona.

Etap 1 gotowy (commit lokalny): wtyczka 168/168 literałów _() przetłumaczone + test kompletności; serwer Go 359 wpisów (katalog grup, kategorie, opisy czcionek, komunikaty error/message) + testy kompletności. make test zielony. Do przeglądu Opusa (z notatek agentów): okna zgód wtyczki, „Add reader with code” (polski oryginał nieaktualny wobec przycisku panelu „Dodaj czytnik”), „contact point”, nazwy menu KOReadera „Cloud storage”/„Cloud sync” (domysły), „Status bar and progress bar” dla „Stopka i pasek postępu”, „Pozwól aktualizować koligilo (teraz %1)”. Nieprzetłumaczone z zamierzonych powodów: API czytników /api/v1, http.Error i logi, pola note/device_error/reason/NeverSynced, stany zadań słowników. Etap 2 (panel) czeka na warstwę i18n panelu (TASK-67.2).

2026-11-28: etap 2 (panel, 4 paczki Sonnet) i przegląd spójności Opus (71 poprawek, glosariusz: sekcja Rozstrzygnięte, ścieżki menu KOReadera zweryfikowane w v2026.07.2) gotowe. Zostaje: README i strona sypian.ski/koligilo (AC3), nazwy opcji KOReadera z generatora, podbicie wersji przy wydaniu.

2026-11-28: generator emituje web/koreader_opts_en.js (oryginalne napisy KOReadera v2026.07.2), panel wybiera mapę wg języka, test zgodności pl/en w make test. Zostaje: README i strona (AC3, po wydaniu), podgląd panelu po angielsku w przeglądarce (wymaga przebudowy binarki), wydanie z podbiciem wersji.

2026-11-28: wydanie 0.11.0 wdrożone: serwer na VPS (binarka linux/arm64 zbudowana na MacBooku z czystego HEAD, usługa zrestartowana, pliki panelu serwowane przez 127.0.0.1:7210 zgodne z HEAD, wtyczka 0.11.0 w ZIP), aplikacja na Macu mini (0.11.0, podpis ad hoc, kopia poprzedniej /Applications/koligilo.app.bak-0.10.6, aplikacji nie uruchamiano). Panel obejrzany po EN i PL (pusty stan, bez sparowanego czytnika). Zostaje: README i strona (AC3), push do publicznego repo, czyszczenie cache Cloudflare dla plików panelu (dashboard, bo token DNS nie ma uprawnień).

2026-11-28: README (EN/PL/EO) i strona sypian.ski/koligilo (EN/EO/PL) bez informacji o polskim interfejsie; plakietka interface-English · Polski. Push do publicznego repo wykonany na polecenie usera. Linia pobierania w README (DMG 0.10.6) bez zmian: wydanie 0.11.0 DMG wymaga notaryzacji, zbudowano tylko wersję ad hoc.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Angielski tekst panelu, wtyczki i serwera przetłumaczony i sprawdzony pod kątem spójności, README i strona zaktualizowane.
<!-- SECTION:FINAL_SUMMARY:END -->

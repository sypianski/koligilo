---
id: TASK-67.1
title: 'EN: glosariusz terminów PL→EN (KOReader, koligilo)'
status: Done
assignee: []
created_date: '2026-11-28 14:50'
updated_date: '2026-11-28 17:34'
labels:
  - i18n
dependencies: []
parent_task_id: TASK-67
ordinal: 68000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Jeden plik glosariusza (docs/glosariusz-en.md), który dostaje każdy agent tłumaczący. Decyzje z testu 2026-11-28: zgody → Permissions (menu: „Permissions”, „grant permission”), parowanie → Pair, wtyczki wspólne → Shared plugins, przenosiny serwera → Server migration (na przycisku może być „Move server”), «Zacznij od zera» → Start over, «Mój serwer» → My server, ulepszenia stylu → Style tweaks, przeglądarka plików → File browser (NIE «file manager»), Vocabulary builder i Reading statistics pisane jak w menu KOReadera, stan docelowy wtyczek → bez żargonu «desired state» (do rozstrzygnięcia: Target plugin versions vs state), bezpiecznik → komunikat „Sync paused: more than half of the settings would be removed”.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Plik docs/glosariusz-en.md z hasłami PL→EN i krótkim uzasadnieniem każdego
- [x] #2 Hasła KOReadera zweryfikowane z jego własnymi napisami (nie z pamięci modelu)
- [x] #3 Rozstrzygnięte sporne: stan docelowy wtyczek, Server migration vs Move server
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Glosariusz: docs/glosariusz-en.md. Rozstrzygnięcia: panel „Target plugin versions”, dokumentacja „target state”; „Server migration” w nagłówkach, „Move server” na przycisku. Pkt 2 (weryfikacja haseł KOReadera) częściowo: „File browser” potwierdzone przez scripts/koreader-opts.lua (tr("File browser")); reszta haseł wg pamięci testowanych modeli, do sprawdzenia przy tłumaczeniu pliku po pliku.

2026-11-28: hasła KOReadera zweryfikowane w źródłach v2026.07.2 (nazwy działów z generatora opcji, ścieżki menu Tools/Cloud storage/Progress sync, nazwy akcji dispatchera); niezweryfikowane tylko akcje własne KOPada.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Glosariusz PL→EN z rozstrzygniętymi spornymi terminami i zweryfikowanymi nazwami KOReadera.
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-67
title: Wersja angielska panelu i wtyczki (i18n PL→EN)
status: Done
assignee: []
created_date: '2026-11-28 14:49'
updated_date: '2026-11-28 17:34'
labels:
  - i18n
dependencies: []
ordinal: 67000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Cel: panel koligilo i wtyczka KOReadera dostępne po angielsku obok polskiego. Dziś polskie napisy siedzą wprost w kodzie (ok. 2,3 tys. linii: web/app.js, plugin main.lua i sync.lua, catalog.go, accounts.go, conncheck.go, server.go, web/padmap.js, web/preview.js).

Decyzje z rozmowy 2026-11-28 (test na próbce: Opus, Sonnet, Kimi): tłumaczenie hurtem robi Sonnet plik po pliku z glosariuszem, jeden przegląd spójności robi Opus, Kimi odpada (pomylił „File browser” z „file manager”, użył żargonu „desired state”). Nazwy opcji KOReadera NIE są tłumaczone ręcznie, tylko brane z kodu KOReadera przez istniejący generator scripts/koreader-opts.*. Próbka i wyniki trzech modeli: scratchpad sesji (proba-tlumaczenia.md, wynik-*.md).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Test modeli 2026-11-28 na tej samej próbce: Opus ≈ Sonnet (trafiają w terminologię KOReadera), Gemini i Kimi słabsze (oba błędnie „file manager” zamiast „File browser”; Gemini: „disappeared” zamiast „would be removed”; Kimi: żargon „desired state”). Decyzja: Sonnet hurtem z glosariuszem + przegląd Opusem; Kimi i Gemini odpadają.

Gemini 3.1 Pro (OpenRouter, 2026-11-28): lepszy niż Flash i Kimi (trafił „In-page footnotes”, „Vocabulary builder”), ale też „File manager”, „familiar gamepad layout”, „the device” zamiast „reader”, i bezpiecznik jako „missing” (bez „would be removed”). Koszt ok. 0,05 USD za próbkę (3,2 tys. tokenów rozumowania), więc hurt 2,3 tys. napisów byłby wielokrotnie droższy niż Sonnet. Decyzja bez zmian: Sonnet + przegląd Opusem.

2026-11-28: wszystkie podtikiety (67.1–67.5) zamknięte; wydanie 0.11.0 wdrożone na VPS i Maca, README i strona zaktualizowane, push na public/main wykonany.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Koligilo ma angielską wersję panelu, wtyczki i komunikatów serwera obok polskiej (wydanie 0.11.0).
<!-- SECTION:FINAL_SUMMARY:END -->

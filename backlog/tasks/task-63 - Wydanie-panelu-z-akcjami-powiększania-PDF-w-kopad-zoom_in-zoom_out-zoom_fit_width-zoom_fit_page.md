---
id: TASK-63
title: >-
  Wydanie panelu z akcjami powiększania PDF w kopad (zoom_in, zoom_out,
  zoom_fit_width, zoom_fit_page)
status: To Do
assignee: []
created_date: '2026-11-03 17:34'
labels: []
dependencies: []
ordinal: 63000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Commit 5cd407b (3 XI 2026, już na public/main) dodał do słownika akcji padmap cztery akcje powiększania PDF/DjVu z kopad (razem 52 akcje; grupa „Wygląd i ekran” w web/padmap.js). Binarka panelu nie jest przebudowana ani wdrożona, więc działający panel nie pokazuje tych akcji, a ewentualny zapis takiej akcji z innego miejsca kończy się ostrzeżeniem o nieznanej wartości.

Kontekst kopad (sypianski/kopad.koplugin): zoom_in i zoom_out to mały krok 3 % (PadNav:_zoom_step, ZOOM_STEP 1.03), a nie zdarzenie Zoom KOReadera (×1,33). Etykiety w panelu mogą to oddać, np. „Powiększ trochę (PDF)”. Działają tylko w dokumentach stronicowanych. W EPUB nic nie robią.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Podbita wersja (main.go Version, plugin _meta.lua jeśli zmieniony, README) zgodnie z konwencją projektu
- [ ] #2 Panel zbudowany i wdrożony (deploy/deploy.sh), w edytorze ról widać 4 akcje powiększania w grupie „Wygląd i ekran”
- [ ] #3 go test ./... i tests/padmap_test.js przechodzą
- [ ] #4 Opcjonalnie: etykiety zoom_in/zoom_out mówią, że to mały krok
<!-- AC:END -->

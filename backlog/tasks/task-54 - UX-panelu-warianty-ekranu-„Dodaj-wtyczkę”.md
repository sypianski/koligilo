---
id: TASK-54
title: 'UX panelu: warianty ekranu „Dodaj wtyczkę”'
status: In Progress
assignee: []
created_date: '2026-10-25 18:00'
updated_date: '2026-12-09 16:32'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 54000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Arkusz „Dodaj wtyczkę” (web/app.js: newSheet/addSheet/sheetGallery/sheetRepoRow/sheetZip/sheetStore/sheetFoot/sheetSubmit, ok. 4071–4312; style .sheet*, .shrow, .shdev). Powstał w TASK-33, poprawiany pośrednio w TASK-41/43. Runda /ux 2026-10-25. Powiązane: TASK-33, TASK-19, TASK-13 (wtyczka z czytnika), PC-004 (opt-in na czytniku), PC-017 (wtyczki wspólne).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Arkusz „Dodaj wtyczkę” wg wyboru usera (9 XII 2026, tylko panel: web/app.js, style.css, i18n_en.js): kafelki źródeł zastąpione jednym polem szukania galerii z linkami „wgraj plik .zip” i „wybierz z panelu” pod spodem (w widoku .zip i „z panelu” jedna linia wraca do galerii); pole szukania, przełącznik sortowania jako dwa przyciski i plakietka „⚠ cudzy kod” (pełny tekst w dymku) w jednym rzędzie, w stopce kroku 1 zdanie o cudzym kodzie; chipy filtrów z licznikami (wszystkie, od autora koligilo, w panelu, nowa wersja) zamiast nagłówków sekcji; zwarta lista wtyczek (34 px: gwiazdka, nazwa, plakietki, opis z elipsą, ★ N, ↗, Wybierz; repozytorium i release w dymku); wybrane wtyczki jako czipy z × obok „Dalej (N)”; krok 2: tabela czytników (pole wyboru, zgoda, „już ma”, uwaga „trafi tam, gdy czytnik pozwoli”; czytnik bez zgody dalej można zaznaczyć jako stan docelowy; „wspólna” jako ostatni wiersz) i pełne ostrzeżenie o cudzym kodzie w stopce; „Już w panelu” jako tabela (wtyczka, wersja, źródło, „3 z 4”, wybór; wiele wersji w jednej kolumnie, wybór wersji po zaznaczeniu); własny plik .zip jako pasek upuszczania w jednej linii i zdanie o kodzie z pełnymi uprawnieniami (plik nadal wgrywa się od razu). Bez zmian: instalację zatwierdza tylko czytnik (PC-004), wersje z galerii przypięte do sha, te same wywołania API. Zweryfikowane tylko w harnessie (atrapa API).
<!-- SECTION:NOTES:END -->

---
id: TASK-38
title: 'UX panelu: warianty ekranu „Czcionki”'
status: Done
assignee: []
created_date: '2026-10-24 19:23'
updated_date: '2026-12-09 16:10'
labels:
  - ux
dependencies: []
ordinal: 38000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów dla zakładki „Czcionki” (web/app.js: fontsTab, fontCatalogCard, fontDeviceRow). Powiązane: TASK-36, TASK-37.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wdrożone w trzech commitach lokalnych wg zatwierdzonego wyboru (artefakt wybor/czcionki-panel): A — zakładki Biblioteka·Katalog·Czytniki, zdanie stanu, baner akceptacji, strefa upuszczania, filtr pisma (Tags w katalogu), rodziny zamiast tabeli plików; B — próbka kroju (GET /api/admin/fonts/{sha}/file, FontFace z bufora); C — przydział rodzin do czytników (Device.FontsOff, POST /api/admin/fonts/assign, macierz rodzina × czytnik). Rodzina liczona jedną regułą w Go i JS. Sprawdzone: make test, make e2e, przebieg w prawdziwej przeglądarce na serwerze testowym; na czytniku nie oglądano (czy KOReader po usunięciu pliku z fonts/koligilo/ nie trzyma go w pamięci do restartu — do sprawdzenia). Nie podbito wersji ani nie wdrożono.

Ekran Czcionki wg wyboru usera (9 XII 2026, tylko panel: web/app.js, style.css, i18n_en.js): cienki pasek upuszczania (~56 px, strefa nadal przyjmuje pliki); biblioteka jako jednokolumnowa lista z dużą próbką (nazwa i meta w nagłówku rodziny); pliki rodziny jako czipy stylu i rozmiaru z × (usunięcie jednego pliku po potwierdzeniu, aria-label, pełna nazwa pliku w dymku; styl z nazwy pliku tylko jako etykieta, reguła rodziny fontFamily/fontFamilyName bez zmian); katalog polecanych jako tabela (opis w jednej linii, Próbka i Dodaj w ostatniej kolumnie, próbka nadal dopiero po kliknięciu); czytniki jako tabela (zgoda znakiem, pasek 14/18, jedna instrukcja zgody pod tabelą; zgodę dalej daje tylko czytnik, PC-018); Co gdzie jako gęsta siatka (równe kolumny, Wszystkie przed czytnikami, bez zwijania grup czytników, komórki bez zgody to —); do 620 px karty rodzin z przełącznikiem wszystkie i wierszami czytników. Zweryfikowane tylko w harnessie (atrapa API), nie na żywym serwerze i czytniku.
<!-- SECTION:NOTES:END -->

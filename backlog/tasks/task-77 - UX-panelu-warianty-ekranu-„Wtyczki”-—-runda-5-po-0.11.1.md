---
id: TASK-77
title: 'UX panelu: warianty ekranu „Wtyczki” — runda 5 (po 0.11.1)'
status: Done
assignee: []
created_date: '2026-11-29 15:27'
updated_date: '2026-12-09 15:40'
labels:
  - ux
  - panel
dependencies: []
ordinal: 87000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów /ux (aspektilo) dla widoku Wtyczki po TASK-74/75: tabela nowych czytników, macierz wtyczka × czytnik, szczegóły wtyczki, listy Ręczne/Wbudowane, arkusz Dodaj wtyczkę (web/app.js: pluginsTab, installedPanel, freshTable, pluginTable, plugDetail, addSheet). Niezmienniki: instalację zatwierdza wyłącznie czytnik (PC-004), panel tylko przypisuje stan docelowy; wspólne (PC-017). Powiązane: TASK-33, TASK-41, TASK-54, TASK-75.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wdrożono wybory z selektora (aspektilo, seria koligilo-wtyczki-ux): komórka = sam znak SVG (kształt niesie stan), ＋ po najechaniu/fokusie, szuflada szczegółów z prawej (Esc, fokus wraca), chip „⇄ wspólna” tylko jako znak stanu (przełącznik w szufladzie), przycisk „Zaakceptuj” w wierszu, ręczne i wbudowane jako szare wiersze za chipem, cichy pasek + chipy-filtry, legenda zwinięta. Sprawdzono: node --check, testy i18n/luaser/parity, zrzuty jasny/ciemny/wąski (panel serwowany z dysku przez proxy do demo serwera; binarki nie budowano — heavy-guard). Nie sprawdzono: make test (Go) i build na MacBooku.

UX zakładka Wtyczki wg wyboru usera (2026-12-09): macierz z przyklejoną kolumną nazw i poziomo przewijanymi kolumnami czytników (także w wąskim oknie); nagłówek czytnika = krótka nazwa + licznik zainstalowanych z przypisanych + cienki pasek (ostrzeżenia o zgodzie i niewczytywanym katalogu przeszły do podpisu i tła komórek kolumny); komórka nazwy w jednej linii (gwiazdka, nazwa, wersja) ze znaczkami-ikonami na końcu (wspólna, nowsza w galerii, Zaakceptuj — akceptacja nadal tylko w panelu, PC-004; ikony mają aria-label i dymki); szczegóły wtyczki rozwijają się w miejscu pod wierszem zamiast szuflady z prawej (jeden otwarty naraz, S.plugSel przeżywa render, Esc zamyka i oddaje fokus, przełącznik wspólna i akcje bez zmian); filtry stanów jako zakładki z licznikami (subTabs), linki (sprawdź ponownie, ulubione, ręczne i wbudowane, legenda, Jak to działa) w jednej linii pod tabelą; czytnik bez wtyczek = pasek z trzema krokami w jednym wierszu (kroki 1 i 3 tylko opisane). Sprawdzone w makiecie z atrapą API (bez serwera i czytnika), testy node i tłumaczeń przechodzą.
<!-- SECTION:NOTES:END -->

---
id: TASK-30
title: 'UX panelu: warianty ekranu „Co synchronizować”'
status: In Progress
assignee: []
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 15:48'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 30000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `grupy` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
UX ekran Co synchronizować wg wyboru usera (2026-12-09): objaśnienia pod tabelą w jednej karcie dwóch kolumn (lista 7 pozycji bez zwijania); kolumna nazw 280 px przyklejona, kolumny po 112 px przewijane w ramce z cieniem na krawędziach (ramka ma ograniczoną wysokość, żeby nagłówek został na widoku); gęste wiersze w jednej linii (nazwa z wielokropkiem i tytułem) i pasy co drugi wiersz z liniami z tokenów; wiersz kategorii: ułamki z wyróżnieniem niepełnych (ramka, pogrubienie, 0/n przekreślone) oraz trójstanowy przełącznik całej kategorii w kolumnie Wszystkie (kilka żądań przez grpApply, pasek Cofnij; włączenie kategorii z grupami z kluczami pyta o potwierdzenie); czytniki z grupy czytników (reader_group, TASK-90) zwijają się w jedną kolumnę grupy (przełącznik trójstanowy działa na wszystkie jej czytniki, menu ⋯ też), czytniki bez grupy zostają osobno z etykietą bez grupy; plakietki grup jako ikony z podpowiedzią, licznik n/t pod przełącznikiem Wszystkie; wąskie okno: żetony czytników w karcie (✓ włączone, ◐ część grupy, bez znaku wyłączone); stan pusty: szkielet tabeli z kolumną Nowy czytnik (tylko odczyt) i przyciskiem Dodaj czytnik. Zmiana pojedynczego czytnika z grupy czytników wymaga teraz wyjęcia go z grupy (kolumna grupy ustawia wszystkie naraz). Sprawdzone w makiecie z atrapą API (bez serwera i czytnika), testy node i tłumaczeń przechodzą.
<!-- SECTION:NOTES:END -->

---
id: TASK-35
title: 'UX panelu: warianty ekranu „Aplikacja”'
status: Done
assignee: []
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 15:12'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 35000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `ustawienia` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-09: druga runda /ux ekranu Aplikacja wdrożona wg wyborów usera: jedna strona z kartami Serwer/Dane/Panel/O aplikacji bez zakładek, przełącznik segmentowy trybu, lista faktów, kroki w karcie Dane z oknem przenosin, pola poziomo, jeden blok Wygląd, jedna linia stanu aktualizacji, karta O aplikacji ze skrótami, komunikaty tuż pod przyciskiem. Pominięto: ostatnie pytanie czytnika (brak pola w stanie). Niezweryfikowane na żywo (bez budowy binarki).
<!-- SECTION:NOTES:END -->

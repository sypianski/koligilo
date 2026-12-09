---
id: TASK-32
title: 'UX panelu: warianty ekranu „Ustawienia czytników”'
status: Done
assignee: []
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 16:04'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 32000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `wspolne` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
UX ekran Ustawienia czytników wg wyboru usera (2026-12-09): zakres Ustawienia dla jako duże menu w nagłówku obok pola szukania (jedna linia o grupie czytników zostaje pod nagłówkiem tylko po wybraniu grupy); Pokaż dla jako zawijany rząd żetonów tuż nad listą; spis sekcji jako poziome zakładki nad listą (jeden przewijany rząd, znaki ‹ › na brzegach, aktywna zakładka odsłaniana po wyborze, także na wąskim oknie — dawna lista pionowa i menu Sekcja usunięte); lista w dwóch blokach Ustawione wspólnie · N i zwijane Zostaje domyślne · N (rozwinięte, gdy nic nie ustawiono; to ten sam wiersz, po zapisie przechodzi wyżej); w otwartym ustawieniu wyglądu strony miniatura Po (migawka ramki Po z panelu podglądu, odświeżana zdarzeniem load; nie zastępuje podglądu, który zostaje bez zmian); sekcje Rosetta i Asystent AI: pasek kontekstu (trafia na N z M czytników, Co synchronizować, Klucze API w Konta, licznik ustawionych wspólnie) zamiast akapitu, opis Rosetty przeniesiony do Jak to działa (nowy temat); wyniki szukania pogrupowane wg sekcji z licznikiem. Nietknięte: ID wartości, zapis przez luaSerialize, edytor KOPad (padmap), logika podglądu (preview.js). Sprawdzone w makiecie z atrapą API (bez serwera i czytnika), testy node i tłumaczeń przechodzą.
<!-- SECTION:NOTES:END -->

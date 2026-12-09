---
id: TASK-92
title: >-
  Strona sypian.ski/koligilo (książka): usunąć czarne mignięcie przy
  przewracaniu stronic
status: Done
assignee: []
created_date: '2026-12-09 15:03'
updated_date: '2026-12-09 15:05'
labels:
  - tiketilo
dependencies: []
ordinal: 102000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

Na publicznej stronie koligilo (`~/www/sypian.ski/koligilo/index.html`, układ książki z rozkładówkami) przewrócenie stronicy (strzałki, klawisze, palec, spis treści) powodowało czarną przesłonę `.flash` (symulacja odświeżenia e-ink). Ma jej nie być: stronice mają się podmieniać bez migania. Gotowe, gdy przewracanie nie daje żadnego czarnego błysku, a strzałki, klawisze, spis treści i pasek rozdziałów działają jak dotąd.

**Słowa usera**

> Zróbmy tak, żeby strona nie migała przy zmienianiu kart w książce na naszej stronie colibilo. To teraz się robi czarne sekundę.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 696e31ba6b18
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Przyczyna: w skrypcie książki `go(..., {flash:true})` włączał na ~120 ms element `.flash` (pełnoekranowe tło var(--ink), czarne w trybie jasnym) przy każdym przewróceniu. Usunięte: element, CSS, licznik lastFlash i opcja flash; stronice podmieniają się od razu. Strona serwowana bezpośrednio, więc zmiana już działa; commit lokalny w repo www/sypian.ski (bez pushu). Nie sprawdzone w przeglądarce (tylko składnia skryptów); jeśli mignięcie dalej występuje, trzeba zmierzyć dekodowanie zrzutów webp przy pierwszym pokazaniu.
<!-- SECTION:NOTES:END -->

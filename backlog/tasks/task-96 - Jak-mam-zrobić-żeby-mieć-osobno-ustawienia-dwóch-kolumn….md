---
id: TASK-96
title: Osobna grupa synchronizacji „Dwie kolumny” (niezależna od marginesów)
status: Done
assignee: []
created_date: '2026-12-18 18:24'
updated_date: '2026-12-18 18:44'
labels:
  - tiketilo
dependencies: []
ordinal: 106000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

Dziś liczba kolumn (`copt_visible_pages`, „Dwie kolumny”) siedzi w grupie katalogu „Wygląd tekstu”, a marginesy w grupie „Rozmiar czcionki i marginesy”, więc w „Co synchronizować” nie da się włączyć ich osobno. Zrobić: osobna grupa „Dwie kolumny”, przełączana niezależnie od marginesów (i od reszty wyglądu). Gotowe, gdy w panelu są trzy niezależne przełączniki (wygląd tekstu / dwie kolumny / rozmiar czcionki i marginesy), a istniejące czytniki i grupy czytników nie zmieniają zachowania po aktualizacji.

**Słowa usera**

> Jak mam zrobić, żeby mieć osobno ustawienia dwóch kolumn i ustawienia marginesów. W sensie chcę, żeby móc dało się wybrać osobno synchronizację tych różnych ustawień.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 72243c05552a
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Rozszerzone o prośbę usera (wybór w karcie): oprócz „Dwie kolumny” osobne grupy „Rozmiar czcionki” (rozmiar) i „Układ akapitu” (akapit: interlinia, odstęp wyrazów, rozszerzenie słów, CJK); „Marginesy” (ID uklad) mają teraz tylko marginesy, razem z flagą „Równy G/D marg.” (copt_sync_t_b_page_margins), która wcześniej leżała w „Wyglądzie tekstu”. Migracja stanu (catalog_migrate.go, CatalogRev 1) przenosi ID wartości i dziedziczy włączenie grup; 0.13.2 niewydane. Testy Go/Lua/node zielone. Nie zrobione: osobne grupy dla renderowania i jakości czcionki (user ich nie wybrał).
<!-- SECTION:NOTES:END -->

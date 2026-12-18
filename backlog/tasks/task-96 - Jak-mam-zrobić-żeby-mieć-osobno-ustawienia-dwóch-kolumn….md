---
id: TASK-96
title: Osobna grupa synchronizacji „Dwie kolumny” (niezależna od marginesów)
status: Done
assignee: []
created_date: '2026-12-18 18:24'
updated_date: '2026-12-18 18:35'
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
Zrobione (wersja 0.13.2, jeszcze niewydana): w catalog.go nowa grupa „kolumny” („Dwie kolumny”, klucz copt_visible_pages, domyślnie włączona jak dotąd), wycięta z „Wyglądu tekstu”; marginesy zostają razem z rozmiarem czcionki w „uklad”. Zmiana grupy zmienia ID wartości (plik#klucz → plik|klucz), więc catalog_migrate.go (State.CatalogRev) raz przenosi wartości wspólne i grup czytników, dziedziczy włączenie z „wyglad” u czytników i dopisuje „kolumny” do zakresu grup czytników z osobnym „wyglad”. Testy: catalog_migrate_test.go, TestCatalogMatches; go test, lua (sync, installer), node — zielone (Studio; make test na Macu fałszywie oblewa instalator słowników). Nie zbudowano ani nie wydano 0.13.2. Rozmiar czcionki i marginesy nadal jedną grupą — rozdzielenie na prośbę.
<!-- SECTION:NOTES:END -->

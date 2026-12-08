---
id: TASK-87
title: 'Onyx Note Air 3C: diagnoza braku synchronizacji ustawień, czcionek i słowników'
status: In Progress
assignee: []
created_date: '2026-12-08 17:25'
updated_date: '2026-12-08 17:46'
labels:
  - tiketilo
dependencies: []
ordinal: 97000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

Zdiagnozować, dlaczego czytnik Onyx Boox Note Air 3C („Bugs 3C R” z dyktowania) nie dostaje przez koligilo ustawień, plików czcionek ani słowników.

Gotowe, gdy wiadomo — na podstawie stanu serwera i dziennika żądań — co z tych trzech rzeczy faktycznie nie dochodzi na ten czytnik i dlaczego.

**Słowa usera**

> Dlaczego właściwie mój Onyx nie synchronizuje żadnych ustawień Onyx Bugs 3C R. Nie synchronizowały się czcionki, słowniki, nic. Spróbuj zdiagnozować o co chodzi.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 25ea7c760611
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Diagnoza 2026-12-08 (stan serwera + dziennik żądań; kodu nie zmieniano).

- Ustawienia: teraz się synchronizują w obie strony (ostatnia synchronizacja tego dnia rano wysłała dwie zmiany stopki). Grupa „Rozmiar czcionki i marginesy” jest dla tego czytnika wyłączona. Opcje wyglądu i wybór czcionki to wartości domyślne dla nowych książek, nie zmieniają książek już otwieranych.
- Czcionki: wszystkie 20 plików jest na czytniku wg jego raportu. Cztery (Charis) doszły dopiero 7 grudnia wieczorem, choć na serwerze były od 25 października — przez ten czas czytnik nie przeszedł synchronizacji z czcionkami i miał starą wtyczkę (aktualizacja do 0.12.2 tego samego wieczora).
- Słowniki: żadnego pobrania. Zgoda włączona 7 grudnia; przy każdej synchronizacji od tej chwili była otwarta książka (równoległe żądania postępu czytania), a plugin odkłada wtedy słowniki bez komunikatu. Poprawka: TASK-88.
- Poboczne: drugi Onyx (Go6) pobrał trzy słowniki 3 grudnia i nie zgłasza żadnego — prawdopodobnie paczka przerwana przed zapisem manifestu (TASK-88, punkt 2). Niesprawdzone na urządzeniu.

Czeka: próba na czytniku (synchronizacja poza książką) — potwierdzenie, że słowniki dochodzą.

Poprawka słowników (TASK-88, 0.12.4) wdrożona na serwer 2026-12-08. Czeka: aktualizacja wtyczki na czytniku i sprawdzenie, czy słowniki dochodzą przy otwartej książce.
<!-- SECTION:NOTES:END -->

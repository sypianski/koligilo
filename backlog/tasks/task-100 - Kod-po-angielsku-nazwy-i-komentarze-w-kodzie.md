---
id: TASK-100
title: 'Kod po angielsku: nazwy i komentarze w kodzie'
status: To Do
assignee: []
created_date: '2026-12-22 15:41'
labels:
  - kod-po-angielsku
dependencies: []
priority: high
ordinal: 110000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Przetłumaczyć kod na angielski wg zasady „Kod po angielsku” (globalny `~/.claude/CLAUDE.md`): nazwy zmiennych, funkcji, klas i plików kodu oraz komentarze i docstringi. Teksty UI, dokumentacja dla ludzi i commity zostają po polsku; nazwy własne i terminy dziedzinowe też.

Dotyczy: koligilo. Grupa w przeglądzie: publiczne.

Stan z przeglądu 22 XII 2026 (`~/konfig/dev/kod-po-angielsku.md`):
- komentarze po polsku: 3338 / 4690
- nazwy: trochę (`wtyczki`)
- Głównie komentarze. Publiczne repo `koligilo` dostaje zmianę przy wydaniu.

Nazw, od których zależy coś na zewnątrz (klucze zapisanych danych i ustawień, pola API i bazy, flagi CLI, pliki czytane przez inne programy), nie zmieniać bez migracji i zgody usera.

Zrobione, gdy: `python3 ~/konfig/dev/kod-po-angielsku-skan.py .` nie pokazuje polskich komentarzy ani polskich słów w nazwach (poza wyjątkami), testy przechodzą, a wiersz w przeglądzie jest poprawiony.

Zbiorczy tiket: dev TASK-34 (apki publiczne).
<!-- SECTION:DESCRIPTION:END -->

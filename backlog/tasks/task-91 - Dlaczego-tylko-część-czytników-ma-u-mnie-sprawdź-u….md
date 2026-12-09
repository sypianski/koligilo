---
id: TASK-91
title: >-
  Ustawienia czytników: dlaczego KindleTouch ma grupy Rosetty i Asystenta AI
  wyłączone (czerwone „nie dostaje”), a inne czytniki nie
status: Done
assignee: []
created_date: '2026-12-09 14:41'
updated_date: '2026-12-09 14:43'
labels:
  - tiketilo
dependencies: []
ordinal: 101000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

Pytanie diagnostyczne: w panelu, w „Ustawienia czytników” → sekcje Rosetta i Asystent AI, po wybraniu KindleTouch prawie każde ustawienie ma czerwoną etykietę „nie dostaje” (wiersze przygaszone), a przy pozostałych czytnikach tego nie ma. Ustalić, dlaczego tylko część czytników ma włączone grupy „Rosetta: ustawienia tłumaczenia” i „Asystent AI (assistant)”, i po czym poznać, że sprawa jest wyjaśniona (przyczyna opisana; ewentualna zmiana tylko za zgodą usera).

**Słowa usera**

> Dlaczego tylko część czytników ma u mnie, sprawdź u mnie konkretnie, łączoną rosetę, a inne nie, w sensie jak wchodzę w ustawienia czytników, to w Kindle Touch wszystko jest prawie na czerwono przy Rodzecie, jest lub przy asystencie AI też, a przy innych tego problemu nie ma.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 1ac847d8ebd1
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Diagnoza (agent, 2026-12-09, odczyt state.json produkcji, bez zmian): czerwone „nie dostaje” to znacznik .slack w settingRow (web/app.js), liczony przez devLacking: pokazuje się, gdy czytnik ma grupę katalogu jawnie wyłączoną/nieustawioną w groups. Grupy rosetta_ustawienia i asystent (catalog.go) nie mają Default:true, więc nowy czytnik zaczyna z nimi wyłączonymi. Stan: Bigyo, ONYX Go6, SteamDeck i Onyx NoteAir3C mają obie grupy włączone jawnie (true); KindleTouch nie ma o nich żadnego wpisu (= domyślnie wyłączone), za to ma włączone rosetta_klucze i vortpaf_ustawienia — czyli klucze Rosetty jadą na Kindle, a jej ustawienia nie. Nic nie jest zepsute; różnica wynika z ręcznego włączania grup na pozostałych czytnikach. Naprawa (jeśli user chce): w panelu 'Co synchronizować' włączyć obie grupy dla KindleTouch (albo 'kopiuj z innego czytnika'); do rozważenia osobno: Default:true dla tych dwóch grup albo przycisk 'Włącz dla <czytnik>' przy czerwonej etykiecie. Stanu produkcji nie zmieniałem.
<!-- SECTION:NOTES:END -->

---
id: TASK-88
title: >-
  Słowniki: komunikat o odłożeniu w książce i manifest zapisywany po każdej
  operacji
status: To Do
assignee: []
created_date: '2026-12-08 17:30'
labels: []
dependencies: []
ordinal: 98000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wynik diagnozy z TASK-87. Dwa błędy w pluginie (plugin/koligilo.koplugin/main.lua):

1. Słowniki przy otwartej książce są odkładane po cichu: `syncRun` ustawia `dict_res.reading`, a komunikat dla takiego wyniku nie powstaje. Ręczne „Synchronizuj teraz” i zgoda „Synchronizuj słowniki” włączona z menu w książce kończą się tekstem „Wszystko aktualne — nic do wysłania ani pobrania”. Cicha synchronizacja po wybudzeniu też zwykle trafia na otwartą książkę, więc słowniki mogą nie przyjść nigdy.
2. `handleDicts` zapisuje manifest dopiero po całej paczce (do 150 MB na synchronizację). Przerwanie w połowie (zamknięta aplikacja, ubity proces) zostawia katalogi słowników poza manifestem; następne synchronizacje traktują je jako konflikt (tylko wpis w crash.log) i nie zgłaszają ich serwerowi. `handleFonts` ma ten sam wzorzec.

Gotowe, gdy: niecicha synchronizacja w książce mówi, ile słowników czeka i że trzeba wyjść do menedżera plików; manifest jest zapisywany po każdej udanej operacji; testy w tests/installer_test.lua to sprawdzają; tłumaczenie EN w i18n_en.lua.

Do rozstrzygnięcia: czy odłożone słowniki mają się pobierać same po zamknięciu książki (zmiana zachowania, nie tylko komunikatu); co zrobić z katalogami już osieroconymi na czytnikach.
<!-- SECTION:DESCRIPTION:END -->

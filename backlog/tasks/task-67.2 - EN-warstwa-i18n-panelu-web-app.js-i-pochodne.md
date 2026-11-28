---
id: TASK-67.2
title: 'EN: warstwa i18n panelu (web/app.js i pochodne)'
status: To Do
assignee: []
created_date: '2026-11-28 14:50'
labels:
  - i18n
dependencies: []
parent_task_id: TASK-67
ordinal: 69000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wyciągnąć polskie napisy z web/app.js, web/padmap.js, web/preview.js, web/dicts.js, web/index.html (lang=pl) do katalogów językowych (pl/en) z wyborem języka i zapisem wyboru. Zacząć od mechanizmu i jednego widoku, potem reszta. Uwaga: web/app.js jest wspólnym plikiem równoległych sesji (patrz notatka o git add) — commituj małymi krokami. UI jest wbudowane przez go:embed, więc po zmianie przebudować binarkę. web/koreader_opts.js jest GENEROWANY (make koreader-opts), więc nazwy opcji KOReadera dostają angielskie wersje z generatora, nie z ręcznego tłumaczenia.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Brak polskich napisów wprost w kodzie panelu (poza katalogiem pl)
- [ ] #2 Przełącznik języka PL/EN, domyślny wg przeglądarki, zapamiętywany
- [ ] #3 make test przechodzi (w tym node --check web/app.js)
- [ ] #4 Test pilnujący, że katalogi pl i en mają ten sam zestaw kluczy
<!-- AC:END -->

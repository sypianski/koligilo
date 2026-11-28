---
id: TASK-67.2
title: 'EN: warstwa i18n panelu (web/app.js i pochodne)'
status: Done
assignee:
  - '@claude'
created_date: '2026-11-28 14:50'
updated_date: '2026-11-28 17:12'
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
- [x] #1 Brak polskich napisów wprost w kodzie panelu (poza katalogiem pl)
- [x] #2 Przełącznik języka PL/EN, domyślny wg przeglądarki, zapamiętywany
- [x] #3 make test przechodzi (w tym node --check web/app.js)
- [x] #4 Test pilnujący, że katalogi pl i en mają ten sam zestaw kluczy
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-11-28: mechanizm (web/i18n.js, przełącznik PL/EN w stopce, język z localStorage/przeglądarki), opakowanie ~1300 napisów w t()/tp(), katalog EN (web/i18n_en.js: 1295 + 28 form mnogich), narzędzia scripts/i18n-lint-web.js, i18n-web-keys.js (--check w make test), i18n-web-merge.js. Dowód: make test zielony (lint 0, brak/sieroty/%N = 0, test cienia zmiennej t = 0). Niesprawdzone wizualnie: panel po angielsku nie był jeszcze oglądany w przeglądarce (UI wbudowany w binarkę, wymaga przebudowy). Poza zakresem: nazwy opcji KOReadera (web/koreader_opts.js, generator), klucze Wallabag is_delete_* (prawdopodobnie martwe w KOReaderze v2026.07.2).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Panel koligilo ma warstwę i18n z przełącznikiem PL/EN i kompletnym katalogiem angielskim, pilnowanym testami w make test.
<!-- SECTION:FINAL_SUMMARY:END -->

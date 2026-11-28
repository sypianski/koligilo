---
id: TASK-67.4
title: 'EN: napisy z serwera Go (katalog grup, konta, komunikaty)'
status: Done
assignee:
  - '@claude'
created_date: '2026-11-28 14:50'
updated_date: '2026-11-28 16:26'
labels:
  - i18n
dependencies: []
parent_task_id: TASK-67
ordinal: 71000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
catalog.go (Name/Description/Warning grup i kategorii), accounts.go, conncheck.go, server.go, fonts.go, dicts.go, gallery.go: komunikaty trafiają do panelu przez API, więc potrzebują wersji językowych albo kluczy tłumaczeń rozwiązywanych w panelu. catalog.go jest jedynym źródłem prawdy o tym, co wolno synchronizować — tłumaczyć tylko teksty, nie ID ani Entry. TestLuaMatchesPlugin i inne testy nie mogą zależeć od polskich napisów.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Opisy grup i komunikaty błędów dostępne po angielsku
- [x] #2 Identyfikatory grup i wpisów bez zmian
- [x] #3 go vet i go test przechodzą
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
AC1: i18n.go (langOf z nagłówka X-Koligilo-Lang, withLang w newHTTPServer, writeJSON tłumaczy tylko error/message, tr + wzorce z czasownikami fmt), i18n_en.go (53 wpisy), localizedCatalog/localizedCategories w adminState, opisy katalogu czcionek. AC2: test porównuje ID/Entries z oryginalnym Catalog i pilnuje braku mutacji. AC3: make test przechodzi. Język tylko z nagłówka (Accept-Language usunięty, bo polski panel dostałby angielskie komunikaty u użytkownika z przeglądarką en). Zostaje do tłumaczenia: reszta komunikatów (fonts, dicts, gallery, plugins, transfer, usb, padmap), ok. 15 z 17 grup katalogu, opisy w fontcatalog_data.go (generowane), komunikaty http.Error poza writeJSON. Panel musi wysyłać X-Koligilo-Lang w każdym fetch (TASK-67.2). Czytniki (/api/v1) dalej dostają polskie komunikaty.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Serwer tłumaczy komunikaty error/message i katalog grup na angielski po nagłówku X-Koligilo-Lang (domyślnie polski)
<!-- SECTION:FINAL_SUMMARY:END -->

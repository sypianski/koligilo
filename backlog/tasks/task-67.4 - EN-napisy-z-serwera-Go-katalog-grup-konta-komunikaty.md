---
id: TASK-67.4
title: 'EN: napisy z serwera Go (katalog grup, konta, komunikaty)'
status: To Do
assignee: []
created_date: '2026-11-28 14:50'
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
- [ ] #1 Opisy grup i komunikaty błędów dostępne po angielsku
- [ ] #2 Identyfikatory grup i wpisów bez zmian
- [ ] #3 go vet i go test przechodzą
<!-- AC:END -->

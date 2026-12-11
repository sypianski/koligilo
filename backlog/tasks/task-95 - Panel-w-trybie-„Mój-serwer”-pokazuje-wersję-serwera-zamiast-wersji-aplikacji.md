---
id: TASK-95
title: Panel w trybie „Mój serwer” pokazuje wersję serwera zamiast wersji aplikacji
status: To Do
assignee: []
created_date: '2026-12-11 13:05'
updated_date: '2026-12-11 13:06'
labels:
  - nastepne-wydanie
dependencies: []
priority: medium
ordinal: 105000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Stopka panelu bierze numer z /api/admin/state, które w trybie zdalnym przychodzi z serwera. Aplikacja 0.12.4 przy serwerze 0.13.1 pokazywała „koligilo 0.13.1” i wyglądała na zaktualizowaną. Pokazać wersję aplikacji, a wersję serwera osobno, gdy się różni.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pasek stanu na dole panelu pokazuje wersję uruchomionej aplikacji
- [ ] #2 Wersja serwera jest podana osobno i nazwana, gdy różni się od aplikacji
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Prośba usera 2026-12-11: poprawić pasek stanu w następnym wydaniu. Miejsce: web/app.js, element #ver w stopce (S.state.version).
<!-- SECTION:NOTES:END -->

---
id: TASK-68.3
title: >-
  Serwer: połączenia wychodzące i archiwa (conncheck SSRF/FTP CRLF, bomby w
  słownikach, galeria)
status: Done
assignee: []
created_date: '2026-11-28 18:30'
updated_date: '2026-11-28 18:50'
labels:
  - bezpieczenstwo
  - serwer
dependencies: []
parent_task_id: TASK-68
priority: high
ordinal: 76000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
conncheck: adresy kont mogą pochodzić z czytnika → loopback/metadata z VPS, err.Error() z adresem; FTP USER/PASS bez odrzucenia CRLF. dicts: pomijane wpisy nie liczą się do limitów, brak licznika na dekompresji i kontekstu w normalizeDict. gallery repackPlugin/tree bez limitów liczby i rozmiaru.
<!-- SECTION:DESCRIPTION:END -->

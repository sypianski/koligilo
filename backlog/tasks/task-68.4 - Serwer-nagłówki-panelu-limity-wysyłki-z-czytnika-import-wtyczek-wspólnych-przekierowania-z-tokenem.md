---
id: TASK-68.4
title: >-
  Serwer: nagłówki panelu, limity wysyłki z czytnika, import wtyczek wspólnych,
  przekierowania z tokenem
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
ordinal: 77000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Brak X-Frame-Options/frame-ancestors (clickjacking panelu na 127.0.0.1). AddPlugin/fonts z czytnika bez limitu liczby/rozmiaru czekających. ImportArchive gubi SharedPlugins. luavalue przyjmuje liczby, których Sync.deserialize nie przyjmie. checkServer/remoteDo/provision idą za przekierowaniami z tokenem admina.
<!-- SECTION:DESCRIPTION:END -->

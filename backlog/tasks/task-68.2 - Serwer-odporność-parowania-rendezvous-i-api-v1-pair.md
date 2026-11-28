---
id: TASK-68.2
title: 'Serwer: odporność parowania (rendezvous i /api/v1/pair)'
status: Done
assignee: []
created_date: '2026-11-28 18:29'
updated_date: '2026-11-28 18:50'
labels:
  - bezpieczenstwo
  - serwer
dependencies: []
parent_task_id: TASK-68
priority: high
ordinal: 75000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Limit prób rendezvous per IP: IPv6 /64 omija; brak limitu globalnego; mapa failures rośnie bez końca; XFF bierze pierwszy element; /api/v1/pair bez limitu per IP (5 oczekujących globalnie).
<!-- SECTION:DESCRIPTION:END -->

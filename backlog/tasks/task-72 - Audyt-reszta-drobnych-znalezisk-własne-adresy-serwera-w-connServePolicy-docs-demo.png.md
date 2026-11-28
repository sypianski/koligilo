---
id: TASK-72
title: >-
  Audyt: reszta drobnych znalezisk (własne adresy serwera w connServePolicy,
  docs/demo.png)
status: To Do
assignee: []
created_date: '2026-11-28 19:10'
labels:
  - bezpieczenstwo
  - audyt
dependencies: []
priority: low
ordinal: 82000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Z audytu (TASK-70), nieruszone, bo poza zaplanowanym zakresem:
- connServePolicy (netguard.go): „Sprawdź połączenie” na serwerze (serve) nie powinno łączyć się z własnymi adresami nasłuchu serwera (interfejsy maszyny), poza już blokowanym loopbackiem/link-local.
- docs/demo.png pochodzi z wersji 0.5.4 — odświeżyć albo usunąć z repo (zrzuty demo 0.11.0 są poza repo).
<!-- SECTION:DESCRIPTION:END -->

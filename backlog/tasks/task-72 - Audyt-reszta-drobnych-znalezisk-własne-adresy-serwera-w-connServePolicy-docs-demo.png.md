---
id: TASK-72
title: >-
  Audyt: reszta drobnych znalezisk (własne adresy serwera w connServePolicy,
  docs/demo.png)
status: Done
assignee: []
created_date: '2026-11-28 19:10'
updated_date: '2026-11-28 19:35'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zrobione (2026-11-28). (1) connServePolicyNow: connServePolicy + własne adresy interfejsów serwera liczone przy każdym użyciu (test z podstawianymi adresami i z prawdziwymi interfejsami). Skutek uboczny: kosync/WebDAV na tej samej maszynie co serwer nie przejdzie testu pod jej adresem; tryb komputera bez zmian (bez polityki). (2) docs/demo.png odświeżony: zrzut widoku Urządzenia z panelu 0.11.1 (dane demo, EN, bez adresów sieciowych; stopka obcięta), 870 KB → 263 KB; opisy w trzech README poprawione.
<!-- SECTION:NOTES:END -->

---
id: TASK-94
title: Cicha synchronizacja po zamknięciu książki
status: In Progress
assignee: []
created_date: '2026-12-11 12:53'
labels: []
dependencies: []
ordinal: 104000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wybór usera 2026-12-11 po diagnozie synchronizacji: czytnik wysyła zmiany tylko przy starcie, połączeniu z Wi-Fi i wybudzeniu. Dodać cichą synchronizację po zamknięciu książki (tylko przy włączonym Wi-Fi, próg 15 min).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Po zamknięciu książki rusza cicha synchronizacja w menedżerze plików
- [ ] #2 Bez sieci, przed progiem 15 min i przy przejściu do innej książki nic się nie dzieje
<!-- AC:END -->

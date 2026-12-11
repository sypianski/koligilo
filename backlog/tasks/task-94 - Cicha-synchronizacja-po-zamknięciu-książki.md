---
id: TASK-94
title: Cicha synchronizacja po zamknięciu książki
status: In Progress
assignee: []
created_date: '2026-12-11 12:53'
updated_date: '2026-12-11 13:01'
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
- [x] #1 Po zamknięciu książki rusza cicha synchronizacja w menedżerze plików
- [x] #2 Bez sieci, przed progiem 15 min i przy przejściu do innej książki nic się nie dzieje
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wdrożone na serwer 2026-12-11 jako 0.13.1 (razem z przebudową panelu 0.13.0). Kryteria sprawdzone testem Lua na atrapach, nie na czytniku. Czeka: aktualizacja wtyczki na czytniku i próba zamknięcia książki. Bez wydania publicznego (brak push do public).
<!-- SECTION:NOTES:END -->

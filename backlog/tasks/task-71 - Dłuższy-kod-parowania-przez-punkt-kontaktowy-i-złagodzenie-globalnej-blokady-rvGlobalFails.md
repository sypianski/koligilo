---
id: TASK-71
title: >-
  Dłuższy kod parowania przez punkt kontaktowy i złagodzenie globalnej blokady
  rvGlobalFails
status: Done
assignee: []
created_date: '2026-11-28 19:10'
updated_date: '2026-11-28 19:35'
labels:
  - bezpieczenstwo
  - audyt
dependencies: []
priority: low
ordinal: 81000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Z audytu (TASK-70, punkt 7). Dziś kod rendezvous to 6 cyfr (rendezvous.go, ^\d{6}$), więc obronę przed zgadywaniem robi tania globalna blokada rvGlobalFails (30 błędnych prób / 5 min dla WSZYSTKICH adresów): ktoś z internetu może przez 5 minut uniemożliwić parowanie każdemu. Pomysł: 8 znaków z alfabetu bez mylących liter (np. bez 0/O, 1/I/L), co przy limicie per adres pozwala zdjąć albo mocno złagodzić blokadę globalną.

Zakres: serwer (generowanie, normCode, testy), plugin (wyświetlanie kodu, main.lua: pretty = sub(1,3) .. sub(4)), panel (pole kodu: dziś tylko cyfry i długość 6, web/app.js okolice f-rvcode i rvCode), README. Kłopot zgodności: stary panel przyjmuje wyłącznie 6 cyfr, więc publiczny punkt kontaktowy po zmianie przestałby działać ze starymi aplikacjami — trzeba negocjacji (np. pole code_len / wersja w POST /api/v1/rv albo przejściowo oba formaty).

Odłożone z TASK-70: równoległa sesja pracowała w web/ (TASK-69), a zmiana dotyka trzech warstw naraz i wymaga decyzji o zgodności wstecznej.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zrobione (2026-11-28). Czytnik prosi o kod 8-znakowy (code_len=8 w POST /api/v1/rv; alfabet bez 0/1/I/L/O, 31^8 wartości); bez tego pola serwer daje 6 cyfr, a plugin pokazuje to, co dostał (Sync.prettyCode), więc starszy punkt kontaktowy też działa. normCode ujednolica wielkość liter i odstępy. Blokada globalna: osobne liczniki dla formatów (krótki 30/5 min jak dotąd, długi 300/5 min) — zalew błędnych krótkich kodów nie wstrzymuje parowania długim i odwrotnie; szansa trafienia długiego kodu to rzędu 1e-6 na dobę, więc blokada zostaje tylko jako sufit tempa. Panel przyjmuje oba formaty (wielkość liter i spacje bez znaczenia, walidacja alfabetu). README PL/EN/EO, ARCHITEKTURA i glosariusz zaktualizowane.
Zgodność: nowy plugin + stary panel (aplikacja sprzed tej zmiany) nie sparują się kodem przez punkt kontaktowy, bo stary panel przyjmuje tylko cyfry — kolejność wdrożenia: najpierw aplikacja/panel i serwer koligilo.sypian.ski, potem wydanie pluginu. Parowanie w LAN (4 cyfry) i kablem bez zmian.
Testy: go vet + go test -race + e2e + lua + node (task71_test.go).
<!-- SECTION:NOTES:END -->

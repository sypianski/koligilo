---
id: TASK-78
title: >-
  UX panelu runda 5 — parowanie: wybór sposobu (kabel / ta sama sieć / kod),
  okno prośby, pasek etapów, karta nowego czytnika
status: Done
assignee: []
created_date: '2026-11-29 18:48'
updated_date: '2026-11-29 19:00'
labels:
  - ux
dependencies: []
ordinal: 88000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wybór usera z serii aspektilo koligilo-parowanie-ux (29 XI 2026): prośba w oknie nad każdym widokiem; krok 1 = wybór sposobu połączenia (kabel USB / ta sama sieć / dwie różne sieci przez kod i serwer autora) z wymaganiami (adb tylko dla Androida) + adres pluginu z Kopiuj; pasek trzech etapów; kolumny A|B w kroku 2 (tylko wybrany sposób); nota o punkcie kontaktowym jako jedno zdanie + rozwijane; kod 8 znaków: sprawdzenie samo + kratki 4+4; po połączeniu bez przeskoku: nowa karta z plakietką i linkiem.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wdrożone 2026-11-29 wg serii aspektilo koligilo-parowanie-ux: okno prośby (dialog poza #app, odłożenie → linia „Pokaż kod”), krok 1 = wybór sposobu (kabel USB / ta sama sieć / kod przez serwer autora; adb tylko Android), pasek trzech etapów, kolumny A|B (tylko wybrany sposób), nota jako zdanie + rozwijane, kod: sprawdzenie samo + kratki 4+4, po połączeniu bez przeskoku (nowa karta z plakietką). Sprawdzone: node (i18n, lint, składnia) i headless Chromium z atrapą API; nie sprawdzone: prawdziwy serwer Go, WKWebView, dotyk, czytnik ekranu, kabel z adb. Bez bumpu wersji, binarka nieprzebudowana.
<!-- SECTION:NOTES:END -->

---
id: TASK-29
title: 'UX panelu: warianty ekranu „Urządzenia”'
status: Done
assignee:
  - '@claude'
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 15:29'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 29000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `urzadzenia` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wybór usera (artefakt (adres artefaktu usunięty), wybor/urzadzenia, zatwierdzony 2026-10-23): stylistyka Tusz ze stanem; wstęp → podpis pod nagłówkiem; prośba → zwarty baner; wiersz → tabela; stan → kropka i słowo (próg ciszy do ustalenia); dodawanie → jedna karta z zakładkami (domyślnie Kablem USB); zapomnij/zmiana nazwy → pasek w miejscu. Uwaga usera: wątpliwość, czy „Dodaj czytnik” jest sensownie pomyślany — do omówienia przed wdrożeniem tej części.

Wdrożone lokalnie (5 commitów, make test zielone, sprawdzone w Chromium na kopii z symulowanymi czytnikami): tokeny stanu + kropki (próg QUIET_DAYS=7), podpis pod nagłówkiem (VIEW_SUB), zwarty baner, tabela z paskiem w miejscu (S.devEdit), karta „Dodaj czytnik” z zakładkami wg sytuacji (domyślnie Kabel USB). NIE zrobiono: bump wersji, build/wdrożenie na Maca i VPS, test na prawdziwym czytniku i w oknie aplikacji (WKWebView).

Wdrożono 2026-10-23 jako 0.5.10: serwer (usługa zrestartowana, pliki panelu na originie zgodne z HEAD), aplikacja na Macu (zanotaryzowany DMG z wydania v0.5.10, otwarta i uruchomiona), publiczne repo i wydanie GitHub v0.5.10. Cache Cloudflare nie wymagał czyszczenia (publicznie serwowane app.js, style.css, padmap.js były aktualne).

Wdrożono wybór usera z selektora (aspektilo koligilo-urzadzenia-ux), commit 75a7dd5: lista czytników to gęsta tabela (Czytnik, Stan, koligilo, Dostaje, ⋯; długa nazwa obcięta z dymkiem; adres, ostrzeżenia i podpowiedź aktualizacji w rozwinięciu wiersza ▸; poniżej 760 px wiersz = karta ze stanem i wersją w jednej linii); pasków nad listą nie ma, czytnik wymagający uwagi ma plakietkę „uwaga” i pasek z lewej; „＋ Dodaj czytnik” to kreskowany kafel na końcu listy (przycisk z nagłówka usunięty); tabela zgód ma sztywne kolumny (218 px + sześć równych, krótsze nagłówki, ✓ w ramce), w wąskim oknie same udzielone zgody jako żetony i linia „N brak: …”; grupy czytników (TASK-90): karta „Grupy czytników” i pole „Grupa” zostały, doszły nagłówki grup w liście (nazwa · liczba czytników · osobne ustawienia, link Zmień, na końcu „Bez grupy”) i pozycje „Przenieś do grupy” / „Usuń z grupy” w menu ⋯. Pominięte: nic z wyboru; adres w rozwinięciu jest zawsze (nie tylko przy problemie), bo rozwinięcie jest domyślnie zwinięte. Zweryfikowano: node --check, testy i18n/preview/padmap, zrzuty headless z atrapą API (szeroko i 620 px); nie sprawdzano na prawdziwym serwerze.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Widok „Urządzenia” przebudowany wg zatwierdzonego wyboru: stylistyka „Tusz ze stanem”, podpis pod nagłówkiem zamiast wstępu, zwarty baner prośby o połączenie, tabela czytników ze stanem synchronizacji (kropka i słowo, próg ciszy 7 dni), zmiana nazwy i zapomnienie paskiem w miejscu, jedna karta „Dodaj czytnik” z zakładkami wg sytuacji czytnika. make test zielone; sprawdzone w Chromium na kopii z symulowanymi czytnikami (fokus, odświeżanie co 3 s, Escape, brak poziomego przewijania przy 420 px). Nie sprawdzono: wyglądu w oknie aplikacji macOS (WKWebView) po wdrożeniu ani działania na prawdziwym czytniku; brak testów automatycznych dla samego UI.
<!-- SECTION:FINAL_SUMMARY:END -->

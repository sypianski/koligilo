---
id: TASK-31
title: 'UX panelu: warianty ekranu „Konta”'
status: Done
assignee: []
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 15:56'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 31000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `konta` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
UX ekran Konta wg wyboru usera (2026-12-09): wiersz usługi bez zmian (dwie linie, Edytuj po prawej); zasięg tylko jako wyjątek (przy częściowym ⚠ tylko Kobo, Onyx + link zmień do Co synchronizować, przy zerowym ⚠ nikt nie dostaje; przy pełnym nic); stan usługi jako znak ✓/⚠ z opisem dla czytnika (pusty dla nieskonfigurowanej), pasek ostrzeżenia z przyciskiem Napraw nad listą (pole broken: Dropbox i statystyki), podpis widoku zastąpiony żetonami-filtrami Wszystkie / Wymagają uwagi / Nie dochodzą do wszystkich (filtr niezapisywany, żeton z zerem znika, opróżniony filtr wraca do Wszystkich); formularz w oknie modalnym poza #app (tło nie zamyka, Esc i × tak, w trakcie zapisu nic; szkice S.dr przeżywają przerysowanie, fokus i zaznaczenie przywracane ręcznie; po udanym zapisie kosync/Wallabag/Rosetta/statystyki okno się zamyka i nad listą stoi potwierdzenie); pola poziomo (etykieta 11 rem, pole do 26 rem, podpowiedź pod polem, ta sama klasa hform/hrow co w Aplikacji); podkonta chmury jako tabela nazwa · typ · adres · folder · stan z Edytuj i menu ⋯ (Sprawdź połączenie, Usuń; test nadal tylko zapisanego konta), katalogi OPDS jako ta sama tabela z Edytuj i Usuń, w wąskim oknie karty; pierwsze uruchomienie: sześć wierszy w trzech sekcjach wg celu. Plakietka brak czytników zniknęła (zamiast niej zdanie pod listą). Sprawdzone w makiecie z atrapą API (bez serwera i czytnika), testy node i tłumaczeń przechodzą.
<!-- SECTION:NOTES:END -->

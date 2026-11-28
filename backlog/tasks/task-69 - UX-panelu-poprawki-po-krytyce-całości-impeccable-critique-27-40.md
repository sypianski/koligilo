---
id: TASK-69
title: 'UX panelu: poprawki po krytyce całości (impeccable /critique, 27/40)'
status: Done
assignee: []
created_date: '2026-11-28 18:34'
updated_date: '2026-11-28 19:13'
labels:
  - ux
  - panel
dependencies: []
ordinal: 79000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Krytyka całego panelu 2026-11-28 (recenzent + detektor impeccable; kontekst w .impeccable.md). Kolejność: /distill → /layout → /harden (dostępność, błąd podglądu) → /harden (potwierdzenia) → /clarify → /quieter → /polish. Kształty (rogi, pigułki) zostają.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 distill: pełny baner parowania tylko w Urządzeniach/arkuszu Dodaj czytnik, gdzie indziej jedna linia
- [x] #2 distill: Wtyczki bez czterech bloków instrukcji (jedna tabela czytnik × kroki), legenda przy macierzy
- [x] #3 distill: Słowniki bez kafli z dużą liczbą; karta czytnika: jedna linia przy braku zgód; Konta: stan raz
- [x] #4 layout: jeden szablon nagłówka, .sub → .appsec, jedna nazwa Poprawki stylu
- [x] #5 harden: podgląd bez wyjątku przy pustej wartości; aria zakładek; skip link; Alt+1…9; kontrast --hair w ciemnym
- [x] #6 harden: potwierdzenia w miejscu zamiast confirm(); kopia przed przenosinami
- [x] #7 clarify: żargon i myślniki (PL + enCatalog)
- [x] #8 quieter: martwa warstwa SaaS, poświata, cień menu, zielone przełączniki
- [x] #9 polish: telefon (stopka bez uciętego tekstu, brak przewijania w poziomie), drobiazgi
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Krok 1 /distill (2026-11-28): pairNotice() poza Urządzeniami (baner h2 w Urządzeniach, h3 w arkuszu); freshTable() zamiast newDeviceCard + kartki stepsCard, gdy są nowe czytniki; legenda tylko przy macierzy; dictSentence() zamiast dictTiles; consentChips: żetony tylko dla danych zgód, reszta tekstem, przy braku wszystkich jedno zdanie; Konta: bez plakietki „nie skonfigurowane”, kropka ukryta (nodots przy zerze kont). Sprawdzone na kopii z danymi demo (proxy web/ z dysku), PL/EN, 1280/390, jasny/ciemny, bez błędów konsoli. NIE wdrożone (wymaga przebudowy binarki).

Krok 2 /layout (2026-11-28): szablon nagłówka (vh-t: h1 + ?, VIEW_ACT z prawej, p.sub pod spodem na całą szerokość); VIEW_SUB dla Czcionek i Słowników (zdania przeniesione z treści), akcje Dodaj wtyczkę/słownik w nagłówku; subTabs() jako jedna podnawigacja (Czcionki przez nią, Wtyczki: zakładki Na czytnikach · Ustawienia wtyczek zamiast przycisku i „← Wtyczki”); .sub sekcji Aplikacji → .appsec (znika kreska nad podpisem); grupa style w catalog.go: „Ulepszenia stylu (style tweaks)” jak w polskim KOReaderze (i18n_en.go zaktualizowany; testy Go nieuruchomione). Punkt 5 (Ustawienia czytników przy podglądzie) to nie błąd: kolumna treści jest węższa od max-width widoku.

Krok 3 /harden, dostępność (2026-11-28): preview.js caption() nie podaje nil do luaSerialize (brak wartości po obu stronach = bez zmian), draw() łapie wyjątek i pokazuje #pv-err zamiast pustej kartki; nazwy zakładek dla czytnika ekranu: etykieta, licznik, „czytnik czeka na połączenie”; link „Przejdź do treści” (fokus na #app bez zmiany #widoku); okno skrótów Alt+1…N z VIEWS.length; --hair: jasny #85857e (3,46:1 na papierze), ciemny #73736d (3,58:1); wyłączony przycisk „Wierny podgląd (crengine)” zastąpiony zdaniem.

Krok 4 /harden, potwierdzenia (2026-11-28): wszystkie 16 confirm() → askConfirm(text, ok, danger) na natywnym <dialog id=confirm-dialog> poza #app (pierwszy akapit = pytanie, reszta po \n\n = treść; napisy bez zmian, nowe tylko nazwy przycisków). Odstępstwo od planu „pasek w miejscu jak Zapomnij”: #app przerysowuje się co 3 s, więc pasek w miejscu wymagałby osobnego stanu w S dla 16 miejsc; okno poza #app to przeżywa. Fokus startuje na Anuluj, Esc/klik w tło = nie, fokus wraca (po id, gdy węzeł podmieniony). Dane: kopia przed przenosinami. W aplikacji na Macu potwierdzenia nie idą już przez NSAlert (WKUIDelegate), tylko przez to okno.

Krok 5 /clarify (2026-11-28): bez „literał Lua” i „md5” w widocznych napisach (Zaawansowane: wszystkie wartości w surowej postaci; tabela (składnia Lua); zapisu nie da się odczytać; skrót hasła bez nazwy algorytmu); myślniki zdjęte z przycisków i nagłówków (Kody się zgadzają, połącz; Jak dodać wtyczki na czytnik: trzy kroki; Podgląd strony: przed/po zmianie); Konta: „Klucze API do tłumaczenia (Rosetta)” jak „Postęp czytania (kosync)” (nazwy grup katalogu bez zmian). EN: 38 zdań bez myślnika (kropka, dwukropek, przecinek), fragmenty doklejane i ścieżka menu zostają.

Krok 6 /quieter (2026-11-28): z style.css usunięte 143 deklaracje przykryte później tym samym selektorem w tym samym @media (skrypt porównujący selektory; 36 zrzutów 9 widoków × jasny/ciemny × 1280/390 px identycznych co do piksela przed i po, poza znanym szumem czasu względnego) oraz martwa szyna akcentu ::before przy aktywnej pozycji nawigacji (content: none niżej). Widoczne: bez poświaty kropki .statline i cienia menu ⋯; przełączniki w Co synchronizować tuszem jak reszta panelu (stan = położenie gałki + wypełnienie); .explain w .card to zwykły akapit (Aplikacja → Serwer, logowanie do panelu serwera).

Krok 7 /polish (2026-11-28): stopka na ≤560 px bez adresu serwera (był ucięty wielokropkiem; adres jest w Aplikacja → Serwer); Jak to działa na telefonie wystawało 10–15 px (grid 1fr → minmax(0, 1fr)). Pasek zakładek zostaje: bieżąca na środku, cieniowanie przy krawędzi zapowiada przewijanie. Kontrola 9 widoków × PL/EN × 390/1280: bez błędów w konsoli i bez przewijania w poziomie. Zostaje przed zamknięciem: testy Go (zmiana nazwy grupy w catalog.go/i18n_en.go), przebudowa binarki i ponowna krytyka.

Testy Go (2026-11-28) zielone, razem z niezacommitowanymi zmianami Go z równoległej sesji audytu. Zostaje: przebudowa binarki/wdrożenie (z podbiciem wersji) i ponowna krytyka.

2026-11-28: wdrożone jako 0.11.1 (razem z TASK-70): serwer na VPS (binarka linux/arm64 z <maszyna-build>, kopia koligilo.bak-0.11.0, pliki panelu na 127.0.0.1:7210 i publicznie = HEAD, Cloudflare MISS), aplikacja na Macu (kopia /Applications/koligilo.app.bak-0.11.0), wtyczka 0.11.1 do samoaktualizacji. Bez wydania na GitHubie (README dalej o 0.11.0). Zostaje: ponowna krytyka.
<!-- SECTION:NOTES:END -->

---
id: TASK-69
title: 'UX panelu: poprawki po krytyce całości (impeccable /critique, 27/40)'
status: In Progress
assignee: []
created_date: '2026-11-28 18:34'
updated_date: '2026-11-28 18:45'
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
- [ ] #5 harden: podgląd bez wyjątku przy pustej wartości; aria zakładek; skip link; Alt+1…9; kontrast --hair w ciemnym
- [ ] #6 harden: potwierdzenia w miejscu zamiast confirm(); kopia przed przenosinami
- [ ] #7 clarify: żargon i myślniki (PL + enCatalog)
- [ ] #8 quieter: martwa warstwa SaaS, poświata, cień menu, zielone przełączniki
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Krok 1 /distill (2026-11-28): pairNotice() poza Urządzeniami (baner h2 w Urządzeniach, h3 w arkuszu); freshTable() zamiast newDeviceCard + kartki stepsCard, gdy są nowe czytniki; legenda tylko przy macierzy; dictSentence() zamiast dictTiles; consentChips: żetony tylko dla danych zgód, reszta tekstem, przy braku wszystkich jedno zdanie; Konta: bez plakietki „nie skonfigurowane”, kropka ukryta (nodots przy zerze kont). Sprawdzone na kopii z danymi demo (proxy web/ z dysku), PL/EN, 1280/390, jasny/ciemny, bez błędów konsoli. NIE wdrożone (wymaga przebudowy binarki).

Krok 2 /layout (2026-11-28): szablon nagłówka (vh-t: h1 + ?, VIEW_ACT z prawej, p.sub pod spodem na całą szerokość); VIEW_SUB dla Czcionek i Słowników (zdania przeniesione z treści), akcje Dodaj wtyczkę/słownik w nagłówku; subTabs() jako jedna podnawigacja (Czcionki przez nią, Wtyczki: zakładki Na czytnikach · Ustawienia wtyczek zamiast przycisku i „← Wtyczki”); .sub sekcji Aplikacji → .appsec (znika kreska nad podpisem); grupa style w catalog.go: „Ulepszenia stylu (style tweaks)” jak w polskim KOReaderze (i18n_en.go zaktualizowany; testy Go nieuruchomione). Punkt 5 (Ustawienia czytników przy podglądzie) to nie błąd: kolumna treści jest węższa od max-width widoku.
<!-- SECTION:NOTES:END -->

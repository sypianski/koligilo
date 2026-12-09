---
id: TASK-89
title: >-
  Podgląd strony w panelu: czcionki i układ nie pokazują zmian (aplikacja na
  komputerze)
status: In Progress
assignee: []
created_date: '2026-12-09 14:39'
updated_date: '2026-12-09 14:53'
labels:
  - tiketilo
dependencies: []
ordinal: 99000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

Panel „Ustawienia czytników” (web/preview.js, web/app.js) pokazuje obok listy podgląd strony przykładowej. W aplikacji na komputerze (macOS, WKWebView) zmiana czcionki, układu strony itp. ma być w nim widoczna od razu: po najechaniu na wartość i po zapisie.

Po czym poznać, że zrobione: zmiana czcionki z biblioteki koligilo widać w podglądzie na komputerze bez tego kroju; zmiana marginesów, interlinii i pozostałych ustawień przerysowuje kartkę, a cała kartka (z dolnym marginesem i paskiem stanu) jest widoczna bez przewijania. Niejasność: user nie podał, które ustawienie konkretnie nie reagowało — w notatce poniżej lista znalezionych przyczyn.

**Słowa usera**

> Mam wrażenie, że nie działa podgląd czcionek, układu strony i tak dalej w aplikacji desktopowej, że on nie reaguje na zmiany.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: ef8616284f26
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Diagnoza (2026-12-09): sprawdzone w Chrome i w prawdziwym WKWebView na Mac Studio (panel z serwera na VPS przez tunel). Sama mechanika odświeżania działa: najechanie, zapis, tło co 3 s przerysowują ramkę (rozmiar czcionki, kontrast, grubość, marginesy, interlinia, tryb renderowania, zoom). Znalezione przyczyny wrażenia „nie reaguje”:
1. Zmiana czcionki: komputer z panelem nie ma krojów z czytnika (Gentium, Charis itd.), więc ramka podglądu używała zastępczego szeryfowego i nic się nie zmieniało. Naprawa: kroje z biblioteki czcionek koligilo (S.state.fonts, dopasowanie rodziny po nazwie bez spacji i wielkości liter) trafiają do ramki jako @font-face z adresu blob: (Preview.setFontLoader / pvFontLoad), a okno panelu dostaje ten sam krój do pomiaru interlinii. Kroje spoza biblioteki (wbudowane w KOReadera, np. Noto Serif) nadal są zastępcze — podgląd mówi o tym w opisie pod kartką.
2. Kartka była ucięta u dołu w domyślnym oknie (1180×780): fit() zakładał stałe 250 px na resztę panelu, więc dolny margines, pasek stanu i przypisy były poza ekranem do przewinięcia. Teraz wysokość liczy się z realnego miejsca (min. 300 px), cała kartka i przyciski stron widać bez przewijania; opis wymiarów przewija się pod spodem.
3. Najechanie na przełącznik w tabeli stopki/poprawek, gdy podgląd stał na innym ustawieniu, było po cichu pomijane (pvCand wymagał zgodnego id) — teraz przełącza podgląd na to ustawienie.
4. Zapisana zmiana przy trybie „Przed” (zapamiętanym w localStorage) wyglądała jak brak reakcji — update() przełącza na „Po”.
5. Pasek stanu: bez „wszystkie naraz” KOReader pokazuje jeden element, więc włączenie kolejnych nie zmienia kartki (zgodnie z KOReaderem); dodane zdanie wyjaśniające w opisie pod kartką.
Pliki: web/preview.js, web/app.js, web/i18n_en.js, tests/preview_test.js (testy node przechodzą, w tym nowe dla @font-face i cech kroju). Commit: TASK-89 na gałęzi main (bez pusha, repo publiczne).
Nie zrobione: wydanie. Zmiany są tylko w web/ (osadzone w binarce), więc aplikacja na Macu dostanie je po buildzie na Mac Studio i podbiciu wersji (0.12.5) — bez tego user nic nie zobaczy. Ciężkich procesów (go build/test) nie uruchamiałem na VPS.
<!-- SECTION:NOTES:END -->

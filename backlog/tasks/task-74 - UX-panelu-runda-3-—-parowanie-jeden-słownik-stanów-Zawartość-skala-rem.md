---
id: TASK-74
title: 'UX panelu runda 3 — parowanie, jeden słownik stanów, Zawartość, skala rem'
status: Done
assignee: []
created_date: '2026-11-28 21:36'
updated_date: '2026-11-28 22:15'
labels: []
dependencies: []
ordinal: 84000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Po krytyce 29/40 (TASK-73). Wybór usera: najpierw parowanie i jeden słownik stanów, zakres: wszystko z raportu, commit po każdym kroku.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Krok 1 clarify+distill: arkusz Dodaj czytnik bez startu od błędu USB (stan neutralny, Dalej w obu zakładkach), krok 2 jako gałęzie A (ta sama sieć, oczekiwanie przy niej) / B (kod 8 znaków), znak życia przy oczekiwaniu
- [x] #2 Krok 2 clarify: jedno określenie zgody we wszystkich widokach (tabela zgód, Wtyczki, Czcionki, Słowniki); plakietka nieaktualna → działanie (zgoda Aktualizacja koligilo) i jeden baner przy kilku czytnikach; drobne: EN nazwy grup Rosetta w i18n_en.js, „skończyłeś”, „Libraro”, „Nie potrzebuje wtyczek” jako akcja, surowe id platformy, kopia przed przenosinami
- [x] #3 Krok 3 shape: Ustawienia wtyczek (Rosetta, Asystent AI, KOPad) do Ustawień czytników; jeden szablon Wtyczki/Czcionki/Słowniki; dwa style zakładek zamiast czterech (warianty do wyboru przed wdrożeniem)
- [x] #4 Krok 4 typeset+adapt: skala w rem (1rem=16px), plakietki stanu ≥13px bez przezroczystości, Cmd +/−/0 w aplikacji Mac (WKWebView.pageZoom), cały wiersz przełącznika jako label na dotyku, bez przesuwania zakładek przy pogrubieniu
- [x] #5 Krok 5 polish: pomoc „?” w arkuszu zamiast przejścia do Jak to działa, Konta: wiersz-akordeon ze strzałką ▸/▾ zamiast Dodaj ▾, objaśnienie Co synchronizować zwijane, ponowna /critique
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Krok 1 (2026-11-28): USB bez porażki na starcie („Czekam na czytnik podłączony kablem…” z pulsującą kropką, pomoc jako lista), „Dalej” także w trybie USB („Plugin już jest: połącz bez kabla →”); krok 2: punkty 1–3, w punkcie 2 gałęzie A (ta sama sieć: oczekiwanie i prośba tutaj, bez drugiej ramki) i B (kod 8 znaków + nota o punkcie kontaktowym). Animacja wyłączona przy prefers-reduced-motion.

Krok 2 (2026-11-28): jedno słowo „brak zgody” / „zgoda” (tabela zgód: „brak” zamiast „—”, kroki wtyczek, liczniki Czcionek i Słowników jako „brak zgody: N czytniki”, macierz czcionek „brak” zamiast „—”, legendy); plakietka „starsza wersja, na serwerze X” + linia, co zrobić (zgoda „Pozwól aktualizować koligilo” albo „czytnik zaproponuje aktualizację”); przy ≥2 starszych czytnikach jeden pasek nad kartami, karty bez powtórzeń. Drobne: EN „Rosetta: …” w podpowiedziach, „przerwano lekturę” zamiast „skończyłeś”, „Syncthing albo Calibre” zamiast „Libraro”, „Oznacz: bez wtyczek”, okno przenosin poleca „Pobierz kopię”, platforma czytnika z nazwy (Kindle, Android), bez powtórzenia w modelu.

Krok 3 (2026-11-28): Rosetta, Asystent AI i KOPad to sekcje w spisie „Ustawień czytników” pod nagłówkiem „Wtyczki” (PLUG_SECS/pluginSections; w liście rozwijanej optgroup), z licznikiem ustawione/wszystkie; przy nich podgląd strony się nie otwiera; KOPad przy węższej karcie układa rysunek nad listą (container query). Wtyczki bez wewnętrznych zakładek. Zakładki drugiego poziomu jednym stylem (tekst + podkreślenie, ta sama grubość w obu stanach); teczka tylko w górnym pasku, .seg zostaje dla wyboru. Czcionki: „＋ Dodaj czcionki” w nagłówku jak Wtyczki/Słowniki (przycisk w strefie upuszczania drugorzędny). Opisy: catalog.go, i18n_en.go, README (pl/en/eo), CLAUDE.md. Wariantów do wyboru nie pokazywano (user: „rób do końca, nie dopytuj”) — wdrożony wariant rekomendowany w krytyce.

Krok 4 (2026-11-28): wszystkie rozmiary tekstu w style.css w rem (1rem = 16 px; przy 125% w przeglądarce plakietka 16,25 px, bez poziomego przewijania); plakietki stanu (.badge, .cn, .cnt, .slack, .own) 13 px, stopka 13 px, drobne napisy ≥12 px; .cn.zero i separator PL|EN bez przezroczystości. Nawigacja: niewidoczna pogrubiona kopia etykiety (data-t) + licznik bez pogrubienia → zakładki nie przesuwają się. Karty grup na telefonie: cały wiersz czytnika przełącza (pseudo-element etykiety), 44 px na dotyku. Aplikacja Mac: menu Widok (⌘0 / ⌘+ i ⌘= / ⌘−) przez WKWebView.pageZoom, kroki 80–200%, zapamiętane w UserDefaults; swiftc -typecheck na <maszyna-build> OK.

Krok 5 (2026-11-28): „?” przy nagłówku otwiera temat w oknie (dialog poza #app, przeżywa odświeżanie; przyciski w treści zamykają okno; „Cały przewodnik ›” prowadzi do zakładki; fokus wraca na „?”). Konta: cały nagłówek wiersza rozwija formularz (przycisk z nazwą + ::after na wiersz, obsługa kliknięcia na nagłówku), strzałka ▸/▾ z lewej, czasownik (Dodaj/Edytuj/Ustaw) jako podpowiedź z prawej, bez „▾” udającego listę; w rozwiniętym pustym wierszu bez powtórzenia zdania „po co”. Objaśnienia (explainFold) rozwinięte tylko przy pierwszej wizycie. go vet/test (<maszyna-build>) OK.

Ponowna /critique (2026-11-28): 29/40 (bez zmiany sumy; inny recenzent, obciążenie poznawcze 4/8), detektor 3 znaleziska (było 9; wszystkie fałszywe alarmy, sprawdzone też nowszą wersją detektora na zrzutach rundy 3). Od razu: segmenty .seg min. 30 px (44 px na dotyku), przycisk ⋯ 36×28 z ramką 2 px tuszu. Reszta → TASK-75.
<!-- SECTION:NOTES:END -->

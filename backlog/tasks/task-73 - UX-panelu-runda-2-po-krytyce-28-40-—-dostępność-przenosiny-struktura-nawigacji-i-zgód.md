---
id: TASK-73
title: >-
  UX panelu: runda 2 po krytyce (28/40) — dostępność, przenosiny, struktura
  nawigacji i zgód
status: Done
assignee: []
created_date: '2026-11-28 19:55'
updated_date: '2026-11-28 21:36'
labels:
  - ux
  - dostepnosc
dependencies: []
ordinal: 83000
---

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 harden: fokus nie ginie przy odświeżaniu co 3 s (wszystkie widoki); przenosiny na własny serwer z potwierdzeniem
- [x] #2 adapt: podgląd strony poniżej 1100 px (arkusz); cele kliknięcia ≥24 px, na dotyku ≥44 px
- [x] #3 shape/layout: nawigacja w grupach (m.in. Zawartość = Wtyczki, Czcionki, Słowniki); zgody w jednym miejscu w Urządzeniach
- [x] #4 distill/clarify: jedna ścieżka do zgód (MENU_PATH), pigułki statyczne ≠ klikalne, liczniki zakładek, nagłówki h1→h2, „nieaktualna” z powodem widocznym bez myszy
- [x] #5 polish: podwójny nawias w podglądzie, ＋, tautologia, scroll-margin kotwic, aria-live stopki, zwinięte opisy grup na telefonie, próbki w katalogu czcionek, ostrzeżenia tuszem nie czerwienią
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Krok 1 /harden (2026-11-28): odświeżanie w tle nie przerysowuje, gdy odcisk widoku (JSON S + język + minuta) się nie zmienił; render() przywraca fokus po id albo po pozycji i podpisie elementu (etykieta + tekst) — sprawdzone: przycisk parowania i przełącznik grupy zachowują fokus po 7 s, menu ⋯ po przerysowaniu ze zmienioną strukturą; nowa prośba o parowanie dalej pojawia się sama. Przenosiny na własny serwer: askConfirm z adresem i liczbą czytników (Esc = brak żądania). .lack tuszem z ⚠; „nieaktualna, na serwerze X” wprost, powód „wtyczki nie są wczytywane” także dla czytnika ekranu (.sr). Stopka bez aria-live; ukryty #live mówi tylko o zmianie połączenia i nowej synchronizacji.

Krok 2 /adapt (2026-11-28): poniżej 1100 px przycisk „Podgląd strony” w nagłówku Ustawień czytników otwiera podgląd jako panel z prawej (560 px, na telefonie cały ekran), z „×”, Esc i powrotem fokusu; przeżywa odświeżanie, znika przy zmianie zakładki/poszerzeniu okna. Cele: ⋯, ?, linkbtn, grp-tog mają niewidoczny obszar ≥24 px (dotyk 44 px), PL/EN paddingiem, stopka na dotyku 44 px. Co synchronizować na telefonie: opisy zwinięte jak w tabeli (S.grp.rows) — 7257 → 5416 px; reszta to wiersze przełączników 4×23, do kroku struktury.

Krok 3 /shape (2026-11-28, wybór usera z wariantów): nawigacja 7 pozycji — Wtyczki, Czcionki i Słowniki pod jedną „Zawartość” (H1 „Zawartość”, pod nim tekstowe zakładki z podkreśleniem, inny poziom niż pudełkowe zakładki wewnątrz widoku). Widoki zachowują id (S.tab, #wtyczki/#czcionki/#slowniki), więc refresh/pętla/stare adresy bez zmian; nav „zawartosc” wraca do ostatniego widoku zawartości (S.lastContent), Alt+1…7. Zgody: tabela czytnik × zgoda pod kartami w Urządzeniach z jedną ścieżką (MENU_PATH → Zgody, zgodną z menu wtyczki); karty już nie powtarzają zdania o zgodach (consentChips i .cc usunięte). Na ≤760 px wiersze tabeli zgód układają się w linie „Wtyczki ✓ · Czcionki —”.

Krok 4 /distill+/clarify (2026-11-28): jedna ścieżka menu czytnika — MENU_PATH przeniesione przed pierwsze użycie, MENU_PATH_PAIR/CONSENT_PATH doklejają kroki (koniec z „menu koligilo”, „Narzędzia → koligilo → Zgody”), tautologia „Kroki krok po kroku” usunięta. Liczniki w nawigacji z opisem w title/aria-label (VIEWS[3]: „4 czytniki połączone”, „1 wspólne ustawienie”). Tytuły kart h3→h2 (podsekcje Aplikacji h4→h3), CSS przez :is(h2,h3); skan: 0 przeskoków w 9 widokach. Żetony: statyczne (.chip-ko, .cn, .badge.soon, .cloudrow .badge) tło --tint bez ramki, klikalne z ramką; .cn.one z ⚠. Wtyczki z pustym magazynem: zdanie na górze, bez paska filtrów. Opisy grup w catalog.go bez em-dashy (+ klucze i wartości w i18n_en.go); NeverSynced dostało tłumaczenie EN (NeverItem, localizedNever) — wcześniej panel EN pokazywał tę listę po polsku. go vet/test (<maszyna-build>), testy JS, lint i18n, check.py czyste.

Krok 5 /polish (2026-11-28): podpis podglądu z dopiskami w jednym nawiasie („Po: 22 (domyślne, bez zmian)”); „＋” usunięty z cytowanych etykiet w zdaniach (w przyciskach i „znak ＋” w tabeli zostaje); kotwice „Jak to działa” z scroll-margin liczonym z wysokości przyklejonego nagłówka minus scroll-padding (12 px pod nagłówkiem przy 1280 i 390); kolejność Tab „×” sprawdzona — zgodna z DOM (× przed treścią, pętla w arkuszu), bez zmian; „Dodaj wtyczkę: <czytnik>” przy otwarciu z „Wybierz…”, dopóki wybór to ten jeden czytnik; próbka kroju w katalogu czcionek na kliknięcie (API: sample {file,url,sha256}; plik z biblioteki albo z przypiętego adresu, weryfikacja sha256 przez crypto.subtle, zła suma = komunikat); placeholder kodu parowania zwykłym krojem („8 znaków z ekranu czytnika”); Aplikacja → Panel: Motyw i Język (stopka zostaje skrótem); Konta: pusty wiersz mówi, po co jest konto, zamiast „nie skonfigurowane”. go vet/test (<maszyna-build>), testy JS, lint i18n, check.py czyste. Zostaje: ponowna /critique.

Ponowna /critique (2026-11-28): 29/40 (było 28), obciążenie poznawcze 3/8, detektor 9 znalezisk (wszystkie fałszywe alarmy/zamierzone; było 15). Dalsze poprawki → runda 3.
<!-- SECTION:NOTES:END -->

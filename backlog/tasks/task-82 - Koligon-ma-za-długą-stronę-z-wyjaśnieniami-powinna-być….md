---
id: TASK-82
title: >-
  Strona sypian.ski/koligilo: dużo krótszy tekst i układ książki — rozkładówki
  ze strzałkami, w pionie jedna stronica
status: Done
assignee: []
created_date: '2026-12-08 16:14'
updated_date: '2026-12-08 16:35'
labels:
  - tiketilo
dependencies: []
ordinal: 92000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Strona produktu `~/www/sypian.ski/koligilo/index.html` (https://sypian.ski/koligilo/, PL/EN/EO: polski w HTML, EN/EO w `APP_DICT`) to dziś 14 kartek „książki” jedna pod drugą (~1450 słów, przewijanie). Jest za długa.

Co zrobić:
- Skrócić treść bardzo mocno („dużo, dużo, dużo krótsza”): przejrzeć kartki (panel, ustawienia, grupy, bezpiecznik, konta, parowanie, dane, wtyczki, czcionki i słowniki, czego nie robi, instalacja, uwagi) i wyciąć, co się da.
- Zostać przy stylistyce książki, ale zamiast przewijania: jeden ekran z rozkładówką (dwie stronice) przewracaną strzałkami albo przyciskami, z widoczną zachętą na ekranie, żeby było wiadomo, że strony się przewraca.
- Każda rzecz (temat) na osobnej rozkładówce.
- Na ekranach pionowych raczej jedna stronica naraz.
- Wszystkie trzy języki.

Po czym poznać, że zrobione: strona na poziomym ekranie mieści się bez przewijania jako rozkładówka, przewraca się strzałkami/przyciskami (z widoczną podpowiedzią), na telefonie w pionie pokazuje jedną stronicę; tekstu jest wyraźnie mniej niż dziś; PL/EN/EO działają.

Pytanie otwarte: co dokładnie wyciąć — user pisze „zastanówmy się”, więc agent proponuje cięcia i wdraża, a user ocenia na żywej stronie.

_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

**Słowa usera**

> Koligon ma za długą stronę z wyjaśnieniami powinna być dużo, dużo, dużo krótsza. Zastanówmy się, co tam można przyciąg. Jeśli idziemy w tą stylistykę, że kla jest z książką, co nie do końca jest zdrożenia na ekranach mobilnych, ale w sumie to niech to wygląda tak, że mamy jeden ekran z dwiema stronicami i strzałkami albo przyciskami z jakąś zachętą ekranową, żeby użytkownik wiedział. Każda rzecz jest na osobnym, rozkładonym dwóch stronach. W przypadku ekranów pionowych, raczej jedna strona naraz.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: opus
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 092b93c04678
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wdrożone na żywo (sypian.ski/koligilo, PL/EN/EO; ~/www/sypian.ski, commit 838935b, stan sprzed zmiany w 67d2c73).

Układ: 8 rozkładówek = 16 stronic. Ekran poziomy (≥820 px i proporcja ≥5:4) = rozkładówka z grzbietem, pionowy/wąski = jedna stronica. Przewracanie: strzałki przy bokach (w pionie w pasku na dole), zagięty róg prawej stronicy, klawisze ← → PageUp/PageDown Home/End, przesunięcie palcem, pasek 8 rozdziałów (klikalny, jak stopka KOReadera), spis treści na stronie tytułowej. Zachęta: dopóki nikt nie przewrócił, strzałka „dalej” jest wypełniona, ma podpis „Przewróć stronę”, lekko szturcha, a pod paskiem stoi podpowiedź. Przewrócenie robi błysk jak e-ink (najwyżej raz na 450 ms, wyłączony przy reduced-motion). Adres #rozdział przenosi do rozkładówki (replaceState). Bez JS i w druku stronice stoją jedna pod drugą.

Rozkładówki: tytuł|pobieranie; panel|rycina; grupy|rycina macierzy; konta|rycina; trzy sposoby połączenia|schemat (pionowy); czcionki, słowniki, wtyczki|rycina; dane|czego nie robi; instalacja (z kolofonem)|uwagi.

Wycięte: przeglądarka 9 rycin z podpisami (zostały 4 ryciny przy tematach + schemat), osobny spis treści, odsyłacze „Ryc. n”, tabela grup, tabela czcionki/słowniki, zwinięte bloki o wtyczkach (galeria, ręczne/wbudowane, lista wspólna, samoaktualizacja), szczegóły scalania (trzy wersje), lista typów plików w słownikach, --rendezvous, przenosiny danych, „audyt w czterech przejściach”, wymóg KOReadera 2025.08 dla wtyczek, „zamknięcie okna zatrzymuje koligilo” (Windows), daty wydania przy każdym przycisku pobierania (jedna pod nagłówkiem). Tekst: ~1450 → ~580 słów (z czego część to spis i przyciski).

Sprawdzone headless Chromium (CDP): nawigacja, klawisze, spis, pasek, zmiana języka, przejście rozkładówka↔stronica, tryb nocny, brak błędów JS. Mieści się bez przewijania od 1366×700 wzwyż i na telefonie 390×780; przy 1366×640 i 360×640 ostatnia rozkładówka (instalacja z kolofonem, uwagi) przewija się wewnątrz stronicy.
<!-- SECTION:NOTES:END -->

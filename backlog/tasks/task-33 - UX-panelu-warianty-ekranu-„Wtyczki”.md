---
id: TASK-33
title: 'UX panelu: warianty ekranu „Wtyczki”'
status: In Progress
assignee: []
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 15:40'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 33000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `wtyczki` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wybór z selektora: (adres artefaktu usunięty) (wybor/wtyczki). Zrobione: kroki 1–2 (teksty, macierz Zainstalowane). Dalej: jedna strona + wstęp 3 kroki, kreator dodawania, karta 3 kroki, wtyczki wspólne (PC-017).

Krok 3+4 (wdrożone lokalnie, bez wersji): jedna strona bez zakładek; przyciski „＋ Dodaj wtyczkę” i „Ustawienia wtyczek” (osobny ekran z powrotem); kartka „Trzy kroki” z „Zrozumiano” (zapamiętane w localStorage, wraca przyciskiem „Jak to działa?”); arkusz „Dodaj wtyczkę” (galeria / ZIP / magazyn, wybór czytników, pełne ostrzeżenie dla wtyczek społeczności przed przyciskiem, Esc, pułapka Tab, / i #galeria otwierają arkusz). Zostało: krok 5 (karta „3 kroki” dla nowego czytnika) i 6 (wtyczki wspólne, PC-017).

Krok 5 (lokalnie): karta „Czytnik … — trzy kroki do wtyczek” nad macierzą dla czytnika bez wtyczek od koligilo: zgoda na czytniku (z menu), skróty „Jak <inny czytnik>” / „Wszystkie z magazynu” / „Wybiorę sam…”, zatwierdzenie na czytniku; „Ten czytnik nie potrzebuje wtyczek” chowa kartę (localStorage). Zostało: krok 6 — wtyczki wspólne (PC-017).

Krok 6 (lokalnie): wtyczki wspólne wg PC-017 — State.SharedPlugins, POST /api/admin/shared-plugins, parowanie kodem i kablem, przełącznik „⇄ wspólna” w macierzy i pole „Wtyczka wspólna” w arkuszu; test Go TestSharedPlugins. Wdrożenie (bump wersji, restart serwera, przebudowa aplikacji na Macu) tylko na polecenie.

UX zakładka Wtyczki wg wyboru usera (2026-12-09): macierz z przyklejoną kolumną nazw i poziomo przewijanymi kolumnami czytników (także w wąskim oknie); nagłówek czytnika = krótka nazwa + licznik zainstalowanych z przypisanych + cienki pasek (ostrzeżenia o zgodzie i niewczytywanym katalogu przeszły do podpisu i tła komórek kolumny); komórka nazwy w jednej linii (gwiazdka, nazwa, wersja) ze znaczkami-ikonami na końcu (wspólna, nowsza w galerii, Zaakceptuj — akceptacja nadal tylko w panelu, PC-004; ikony mają aria-label i dymki); szczegóły wtyczki rozwijają się w miejscu pod wierszem zamiast szuflady z prawej (jeden otwarty naraz, S.plugSel przeżywa render, Esc zamyka i oddaje fokus, przełącznik wspólna i akcje bez zmian); filtry stanów jako zakładki z licznikami (subTabs), linki (sprawdź ponownie, ulubione, ręczne i wbudowane, legenda, Jak to działa) w jednej linii pod tabelą; czytnik bez wtyczek = pasek z trzema krokami w jednym wierszu (kroki 1 i 3 tylko opisane). Sprawdzone w makiecie z atrapą API (bez serwera i czytnika), testy node i tłumaczeń przechodzą.
<!-- SECTION:NOTES:END -->

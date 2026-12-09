---
id: TASK-60
title: 'UX panelu: runda 3 — Słowniki jako tabele (Słowniki w panelu, Dodaj słownik)'
status: Done
assignee: []
created_date: '2026-10-25 20:47'
updated_date: '2026-12-09 17:30'
labels:
  - ux
  - panel
dependencies: []
ordinal: 60000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wariant ekranu /ux: karta „Słowniki w panelu” (dictLibrary/dictRow, web/app.js ~5003) i katalog w arkuszu „Dodaj słownik” (dictCatalogPane/dictCatalogRow ~5012/5111) mają być tabelami zamiast list wierszy. Powiązane: TASK-58 (Słowniki), TASK-41 (tabela wtyczek). Wybór w db: wybor/slowniki3.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wybór zatwierdzony 2026-10-26 (wybor/slowniki3, final): tbl=today, libcols=base, liblang=cols, libdev=merge, libdel=bulk, catcols=basic, catsort=seg, catlang=tokens, catstate=today. Komentarz do liblang: Z/Na jako dwa wiersze (w jednej komórce?), hasła i rozmiar też, sensownie sformatowane, źródło jako ikonki. Doprecyzowanie w artefakcie wybor/slowniki4.

Wdrożone lokalnie (commity 0f1f2af + kolejny): tabela biblioteki z kolumnami czytników (karta „Na czytnikach” i dictMatrix usunięte), Usuń zaznaczone (jedno potwierdzenie, osobne DELETE), tabela katalogu z przełącznikiem Największe/A–Z i monogramami, widok kart ≤620 px. Zweryfikowane na kopii panelu (playwright, 1200 i 420 px). Bez bumpu wersji i bez deployu — czeka na polecenie.

Wdrożone jako 0.10.4 (2026-10-26): VPS (origin = HEAD edd2aef) i aplikacja na Macu (poprzednia wersja zachowana jako kopia). Bez pusha i wydania na GitHubie.

Arkusz „Dodaj słownik” wg wyboru usera (9 XII 2026, tylko panel: web/app.js, style.css, i18n_en.js): źródło jako dwa kafelki (Z katalogu / Własny plik; odtworzony wygląd kafelków z dawnego arkusza „Dodaj wtyczkę”, który po wyborze usera ma już pole szukania z linkami — niespójność między oknami zgłoszona w raporcie); filtry bez zmian (cztery piętra), ale pole szukania po nazwie (z listą pochodzenia i „tylko pobrane”) stoi teraz pod polami „Z języka”/„Na język”; tabela katalogu grupowana wg pary języków (nagłówek „łaciński → angielski”, jak w „Słowniki w panelu”), w wierszu tylko nazwa, hasła i źródło; kolumna „Źr.” z monogramami i legendą bez zmian; stała stopka arkusza „Zaznaczono N · Pobierz zaznaczone (N) · Zamknij” zawsze na dole (lista przewija się sama; bez zaznaczenia przycisk nieaktywny); własny plik jako pasek upuszczania w jednej linii z przyciskiem, pole nazwy pod nim, opis bez zmian. Bez zmian: katalog pobiera tylko adresy z katalogu, zadanie w tle, zgoda dicts_allowed tylko z czytnika. Zweryfikowane tylko w harnessie (atrapa API).

Korekta arkusza „Dodaj słownik” (9 XII 2026, po ponownym zatwierdzeniu serii przez usera): tabela katalogu to „zwarta” zamiast grup wg pary języków — płaska siatka ☐ · Słownik (jedna linia z wielokropkiem, pełna nazwa i licencja w dymku, plakietka „pobrany” w tej samej linii) · Język · Hasła (sama liczba, bez paska) · Źr., wiersz ok. 36 px; w oknie ≤620 px nazwa i pod nią linia „język → język · hasła”, znak źródła po prawej. Pozostałe wybory (kafelki źródła, szukanie po nazwie pod polami języków, kolumna Źr., stała stopka, pasek własnego pliku) bez zmian. Zweryfikowane tylko w harnessie.
<!-- SECTION:NOTES:END -->

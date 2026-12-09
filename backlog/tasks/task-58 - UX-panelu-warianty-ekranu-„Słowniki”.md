---
id: TASK-58
title: 'UX panelu: warianty ekranu „Słowniki”'
status: Done
assignee:
  - '@claude'
created_date: '2026-10-25 19:21'
updated_date: '2026-12-09 17:30'
labels:
  - panel
dependencies: []
ordinal: 58000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Runda /ux dla zakładki „Słowniki” (TASK-55): Biblioteka · Katalog · Czytniki. Pliki: web/app.js (sekcja Dicts), web/dicts.js, web/style.css. Powiązane: TASK-55, TASK-38 (Czcionki — wzorzec).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wybór zatwierdzony 2026-10-25 (wybor/slowniki): szata dziś, jedna strona + arkusz, kafle, wgrywanie jako ostatni wiersz listy (na stronie, nie w arkuszu — katalog ma 1772 pozycje), wiersz dziś, katalog: dwa powiązane filtry z języka/na język z zachętą na starcie i wynik od największego, wybór wielu naraz, macierz słownik × czytnik, stały pasek zadań. Kod gotowy lokalnie (1e00e45, d732f7a, 9956826, 764cbab; make test zielony; sprawdzone na kopii panelu w Chromium: arkusz, filtry, pobranie 2 słowników, pasek w arkuszu i na stronie, 390 px bez przewijania poziomego). NIE wdrożone (bump/restart/Mac). Odstępstwa: pasek nie rozróżnia kolejki od aktywnych pobrań (serwer ma jeden stan), bez Anuluj, bez sumy rozmiaru zaznaczonych (katalog go nie zna); ostatni komunikat żyje tylko w karcie przeglądarki.

Wdrożone jako 0.10.1 (2026-10-25): serwer VPS (origin zgodny z HEAD) i aplikacja na Macu (poprzednia wersja zachowana jako kopia). Bez pusha i bez wydania na GitHubie.

Runda 2 (wybor/slowniki2: zakładki „Z katalogu”/„Własny plik”, filtry języków jako żetony z podpowiedziami; commit 4c483bb) wdrożona jako 0.10.2 (2026-10-25): VPS (origin = HEAD) i aplikacja na Macu (poprzednia wersja zachowana jako kopia). Bez pusha i wydania na GitHubie.

Ekran Słowniki wg wyboru usera (9 XII 2026, tylko panel: web/app.js, style.css, i18n_en.js): kolumny czytników tylko dla czytników ze zgodą (nazwa w jednej linii z wielokropkiem, pod nią „N z M”), zdanie „Bez zgody na słowniki: …” stoi nad tabelą; znaki stanu ●/○/↻/⊘ i legenda bez zmian; „178 tys. haseł · 8,8 MB” w jednej linii bez paska, ikona źródła przed nazwą, kolumna „Źr.” usunięta; pierwsza kolumna to jedna nazwa (tytuł), nazwa folderu tylko w dymku i tylko gdy naprawdę inna (porównanie bez wielkości liter, interpunkcji i diakrytyków, także gdy jedna nazwa zawiera drugą), ostrzeżenie o pominiętych plikach jako ikonka z dymkiem i aria-label; grupy wg języka bez zmian, do nazw języków dołożony zapas dla kodów, których przeglądarka nie nazywa (grc, ang, ota); zaznaczanie: ciemny pasek-nakładka na dole okna z opisem skutku (nic się nie przesuwa); ≤620 px zwarta karta (nazwa z polem, linia „→ język · hasła · rozmiar”, żetony tylko czytników ze zgodą). Zgoda dicts_allowed nadal tylko z czytnika, bez filtra per urządzenie. Zweryfikowane tylko w harnessie (atrapa API).

Arkusz „Dodaj słownik” wg wyboru usera (9 XII 2026, tylko panel: web/app.js, style.css, i18n_en.js): źródło jako dwa kafelki (Z katalogu / Własny plik; odtworzony wygląd kafelków z dawnego arkusza „Dodaj wtyczkę”, który po wyborze usera ma już pole szukania z linkami — niespójność między oknami zgłoszona w raporcie); filtry bez zmian (cztery piętra), ale pole szukania po nazwie (z listą pochodzenia i „tylko pobrane”) stoi teraz pod polami „Z języka”/„Na język”; tabela katalogu grupowana wg pary języków (nagłówek „łaciński → angielski”, jak w „Słowniki w panelu”), w wierszu tylko nazwa, hasła i źródło; kolumna „Źr.” z monogramami i legendą bez zmian; stała stopka arkusza „Zaznaczono N · Pobierz zaznaczone (N) · Zamknij” zawsze na dole (lista przewija się sama; bez zaznaczenia przycisk nieaktywny); własny plik jako pasek upuszczania w jednej linii z przyciskiem, pole nazwy pod nim, opis bez zmian. Bez zmian: katalog pobiera tylko adresy z katalogu, zadanie w tle, zgoda dicts_allowed tylko z czytnika. Zweryfikowane tylko w harnessie (atrapa API).

Korekta arkusza „Dodaj słownik” (9 XII 2026, po ponownym zatwierdzeniu serii przez usera): tabela katalogu to „zwarta” zamiast grup wg pary języków — płaska siatka ☐ · Słownik (jedna linia z wielokropkiem, pełna nazwa i licencja w dymku, plakietka „pobrany” w tej samej linii) · Język · Hasła (sama liczba, bez paska) · Źr., wiersz ok. 36 px; w oknie ≤620 px nazwa i pod nią linia „język → język · hasła”, znak źródła po prawej. Pozostałe wybory (kafelki źródła, szukanie po nazwie pod polami języków, kolumna Źr., stała stopka, pasek własnego pliku) bez zmian. Zweryfikowane tylko w harnessie.
<!-- SECTION:NOTES:END -->

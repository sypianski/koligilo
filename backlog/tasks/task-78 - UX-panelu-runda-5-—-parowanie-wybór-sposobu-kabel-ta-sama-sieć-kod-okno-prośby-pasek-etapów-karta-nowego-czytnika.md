---
id: TASK-78
title: >-
  UX panelu runda 5 — parowanie: wybór sposobu (kabel / ta sama sieć / kod),
  okno prośby, pasek etapów, karta nowego czytnika
status: Done
assignee: []
created_date: '2026-11-29 18:48'
updated_date: '2026-12-09 15:33'
labels:
  - ux
dependencies: []
ordinal: 88000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wybór usera z serii aspektilo koligilo-parowanie-ux (29 XI 2026): prośba w oknie nad każdym widokiem; krok 1 = wybór sposobu połączenia (kabel USB / ta sama sieć / dwie różne sieci przez kod i serwer autora) z wymaganiami (adb tylko dla Androida) + adres pluginu z Kopiuj; pasek trzech etapów; kolumny A|B w kroku 2 (tylko wybrany sposób); nota o punkcie kontaktowym jako jedno zdanie + rozwijane; kod 8 znaków: sprawdzenie samo + kratki 4+4; po połączeniu bez przeskoku: nowa karta z plakietką i linkiem.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wdrożone 2026-11-29 wg serii aspektilo koligilo-parowanie-ux: okno prośby (dialog poza #app, odłożenie → linia „Pokaż kod”), krok 1 = wybór sposobu (kabel USB / ta sama sieć / kod przez serwer autora; adb tylko Android), pasek trzech etapów, kolumny A|B (tylko wybrany sposób), nota jako zdanie + rozwijane, kod: sprawdzenie samo + kratki 4+4, po połączeniu bez przeskoku (nowa karta z plakietką). Sprawdzone: node (i18n, lint, składnia) i headless Chromium z atrapą API; nie sprawdzone: prawdziwy serwer Go, WKWebView, dotyk, czytnik ekranu, kabel z adb. Bez bumpu wersji, binarka nieprzebudowana.

UX „Dodaj czytnik” wg wyboru usera (aspektilo koligilo-dodaj-czytnik-ux), commit 510b3fa: pasek etapów bez zmian; krok 1 to pionowa lista kart (akordeon) z plakietką „najprostszy” i linią „Potrzeba: …”; wg komentarza usera krok 1 pyta o DOSTARCZENIE paczki z wtyczką (kabel USB sam / adres w przeglądarce czytnika wpisywany wielkim pismem z wyróżnionym IP i portem + Kopiuj / plik ZIP przeniesiony ręcznie), bez pojęcia „ta sama sieć”, a krok 2 pokazuje dwie drogi parowania obok siebie (A: prośba w tej samej sieci, B: kod z 8 znaków). Stan addState().way = usb|url|zip (dawniej usb|lan|code; pole both usunięte, doszło picked). Logika parowania, okno prośby, ręczne zatwierdzanie i brak skoku po połączeniu bez zmian. Stopka: duży przycisk (38 px) z linijką „Potem: …”, Zamknij/Wstecz jako ciche linki; arkusz 900 px, pismo 14 px; pusta lista zaczyna się pełnym powitaniem z dużymi wyborami (sposoby dostarczenia wtyczki: USB / URL / ZIP, nie Kabel/Wi-Fi/Kod, bo wg komentarza usera Wi-Fi i kod to parowanie, a nie dostarczenie). Link do pobrania ZIP wskazuje serverURL()+/koligilo.koplugin.zip (nie sprawdzano, czy panel w trybie komputera sam go wydaje; wydaje go nasłuch czytników). Nie oglądano na żywo kabla USB (tryb komputera).

UX okno prośby o połączenie wg wyboru usera (2026-12-09): kod bez zmian (jeden pasek); ramka ostrzeżenia, gdy ten sam model jest już na liście (tylko informacja, decyduje porównanie kodu); pod kodem ścieżka menu na czytniku (MENU_PATH_PAIR) i co będzie po połączeniu; kilka próśb = lista z kodem, Połącz i Odrzuć w wierszu (limit ok. 4 wierszy, reszta przewija); po odłożeniu linia z odliczaniem (10 min od daty prośby) oraz Odrzuć / Odrzuć wszystkie obok Pokaż kod. Bez zmian: fokus na Odrzuć, blokada 0,7 s, zatwierdzanie tylko ręcznie. Sprawdzone tylko w makiecie z atrapą API (bez serwera i czytnika).
<!-- SECTION:NOTES:END -->

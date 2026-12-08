---
id: TASK-83
title: >-
  Parowanie bez czytników-sierot: ponowne wydanie tokenu, anulowanie prośby z
  czytnika, potwierdzenie adresu przed prośbą
status: Done
assignee: []
created_date: '2026-12-08 16:30'
updated_date: '2026-12-08 16:58'
labels:
  - audyt
dependencies: []
ordinal: 93000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Z audytu TASK-81. Wspólny wzór: panel pokazuje „Połączono”, a czytnik nie jest połączony i na liście zostaje martwe urządzenie. Wymaga decyzji, bo zmienia protokół i udokumentowany niezmiennik „token wydawany raz”.

1. **Token wydawany dokładnie raz** (`Store.PollPair`, `GET /api/v1/rv/{id}` kasują wpis przy pierwszym odczycie). Odpowiedź z tokenem ginie (zerwane Wi-Fi, uśpienie, restart serwera) → następne odpytanie daje 404, czytnik pisze „wygasło”, w panelu zostaje sierota. Propozycja: trzymać zatwierdzoną prośbę / przejętą sesję do końca terminu i wydawać token ponownie na to samo tajne `id` (128 bitów, zna je tylko czytnik) albo kasować po pierwszej uwierzytelnionej synchronizacji. Zmienia testy `TestPairApproveIssuesTokenExactlyOnce`, `TestRendezvousFullFlowAndSingleUseToken`.
2. **Okno potwierdzenia adresu po zatwierdzeniu** (`Koligilo:confirmConnection`, droga przez sieć lokalną i przez kod). Serwer już założył urządzenie i wydał token, a „Anuluj”, stuknięcie obok albo uśpienie gubią go bez słowa. Propozycja: w sieci lokalnej pytać o adres PRZED `POST /api/v1/pair`; przy kodzie `cancel_callback` z komunikatem „nie połączono — usuń czytnik w panelu”; w panelu tekst „Zatwierdzono — potwierdź na czytniku” zamiast „Połączono”.
3. **Brak anulowania prośby z czytnika.** Okno z kodem zamyka dowolne stuknięcie, prośba zostaje na serwerze 10 minut; po dwóch takich próbach trzecia dostaje 429 (`pairPerAddr = 2`), a w panelu wiszą prośby ze starymi kodami (zatwierdzenie starej = sierota). Propozycja: `DELETE /api/v1/pair/{id}` i `/api/v1/rv/{id}` wołane przy anulowaniu i wygaśnięciu, albo nowa prośba z tego samego adresu zastępuje najstarszą własną.
4. **Błąd zapisu `state.json` przy zatwierdzeniu** (`Decide`, `Provision`): urządzenie zostaje w pamięci, panel dostaje błąd (409 zamiast 500), czytnik i tak odbiera token; po restarcie urządzenie znika, a czytnik traci token. Propozycja: przy błędzie zapisu cofnąć zmianę w pamięci.
5. Drobne: podwójny klik po udanym przejęciu kodu dolicza błąd do liczników zgadywania (`Rendezvous.lookup` dla sesji `claimed` → lepiej 409 bez `fail()`); `adminRVClaim`/`adminDecide`/`adminProvision` nie sprawdzają przenosin (TASK-81 zamknął tylko `pairStart`); limit sesji punktu kontaktowego to faktycznie 501 (`>` zamiast `>=`).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zrobione 2026-12-08 (commit 44d820d), wszystkie 5 punktów:
1. Token: zatwierdzona prośba (`PollPair`) i przejęta sesja (`GET /api/v1/rv/{id}`) wydają ten sam token przy każdym odpytaniu do terminu (liczonego od zatwierdzenia/przejęcia). Zatwierdzoną prośbę kasuje wcześniej pierwsze uwierzytelnione żądanie urządzenia (`Store.DropDelivered` w `Server.device`). Sesja punktu kontaktowego żyje do terminu (punkt bywa zdalny, więc nie ma jak jej powiązać z synchronizacją). Odrzucona prośba dalej znika po pierwszym odczycie.
2. Wtyczka: w sieci lokalnej okno z adresem PRZED `POST /api/v1/pair` (`askConnect`), po zatwierdzeniu zapis od razu. Przy kodzie okno po odbiorze zostaje, a „Anuluj” / zamknięcie okna pokazuje „Nie połączono. W panelu koligilo usuń ten czytnik z listy.” Panel po przejęciu kodu: „Zatwierdzono … Potwierdź połączenie na czytniku”; w sieci lokalnej „Połączono” bez zmian.
3. `DELETE /api/v1/pair/{id}` i `DELETE /api/v1/rv/{id}` (bez tokenu, zawsze 200, ruszają tylko nierozpatrzone/nieprzejęte). Wtyczka woła je po stuknięciu w okno z kodem i po własnym terminie (krótkie żądanie 3/5 s, `request()` dostał opcjonalny parametr limitu czasu). Nowa prośba z adresu, który ma już `pairPerAddr` oczekujących, zastępuje najstarszą z niego zamiast 429.
4. `Decide`/`Provision` przy błędzie zapisu cofają urządzenie w pamięci, prośba dalej czeka; `adminDecide`: 409 tylko dla `ErrPairGone`, błąd zapisu = 500.
5. Użyty kod: lookup i claim → 409 „ten kod został już użyty…” bez `fail()`. Zatwierdzenie (tylko approve), przejęcie kodu i `POST /api/admin/devices` odmawiają przy przenosinach (`pairRefused`: 503 / 409). Limit sesji `>= rvMaxSessions`.

Testy: na MacBooku `go vet`, `go test ./...`, testy parowania z `-race` i `make e2e` — zielone; lokalnie `sync_test.lua`, `installer_test.lua` (260), `i18n_test.lua`, `i18n_web_test.js`, `i18n-lint-web` — zielone. Przepisane testy „token dokładnie raz” (Go i e2e) na „ten sam token do terminu / do pierwszego użycia”, `TestPairPerAddrLimit` na zastępowanie najstarszej; nowe w `task83_test.go`.

Uwaga zgodności: starszy plugin w sieci lokalnej dalej pyta o adres po zatwierdzeniu, więc dla niego „Połączono” w panelu bywa przedwczesne. Starszy punkt kontaktowy (koligilo.sypian.ski, dopóki nie dostanie nowej wersji) dalej wydaje klucz raz i odpowiada 404 na użyty kod.
<!-- SECTION:NOTES:END -->

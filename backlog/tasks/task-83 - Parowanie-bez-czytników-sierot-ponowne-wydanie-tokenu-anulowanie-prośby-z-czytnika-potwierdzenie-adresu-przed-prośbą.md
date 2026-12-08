---
id: TASK-83
title: >-
  Parowanie bez czytników-sierot: ponowne wydanie tokenu, anulowanie prośby z
  czytnika, potwierdzenie adresu przed prośbą
status: To Do
assignee: []
created_date: '2026-12-08 16:30'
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

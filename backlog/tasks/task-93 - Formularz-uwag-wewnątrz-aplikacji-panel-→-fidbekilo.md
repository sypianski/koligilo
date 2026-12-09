---
id: TASK-93
title: Formularz uwag wewnątrz aplikacji (panel → fidbekilo)
status: Done
assignee: []
created_date: '2026-12-09 15:22'
updated_date: '2026-12-09 15:58'
labels: []
dependencies: []
ordinal: 103000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Użytkownik ma móc wysłać uwagę bez wychodzenia z aplikacji: formularz w panelu (przycisk „Uwagi” w stopce i w Aplikacja → O aplikacji), wysyłka przez lokalny serwer (PoW + POST do sypian.ski/fidbek, bo CORS wpuszcza tylko sypian.ski), zgłoszenie trafia do GitHub Issues (publicznie) albo prywatnie. Wg skilla fidbek-wdroz i kontraktu ~/konfig/dev/feedback/kontrakt.md.
<!-- SECTION:DESCRIPTION:END -->

## Notatki implementacji (2026-12-09)

- Formularz w panelu: przycisk „Uwagi” w stopce + wiersz w Aplikacja → O aplikacji; okno `<dialog id="feedback-dialog">` (rodzaj, treść, kontakt opcjonalny, publiczne/prywatne, zgoda na wersję+system+widok z podglądem).
- Wysyłka przez lokalny serwer (`feedback.go`): wyzwanie → PoW → POST na stały adres sypian.ski/fidbek/api; fidbekilo wpuszcza CORS tylko z sypian.ski.
- Tylko tryb komputera; w `koligilo serve` okno odsyła na sypian.ski/fidbek/?app=koligilo.
- `view` jedzie jako `context.element = panel/<widok>` — backend (`CTX_KEYS`) nie zna jeszcze `view`/`platform`/`build`. Do rozszerzenia fidbekilo osobno.
- Zweryfikowane: `go vet` + `go test` na Studiu, test w prawdziwym Chrome (CDP, atrapa fetch dla POST), PL/EN, ciemny motyw.
- Nie wysłano żadnego prawdziwego zgłoszenia (to utworzyłoby issue w publicznym repo).
- Do zrobienia przed wydaniem: podbić wersję (przy buildzie), wpis w README o przycisku, `standard.json` → `feedback: tak` dopiero po devbekilo i linku na stronie apki.

## Runda UX (seria koligilo-uwagi-ux, 2026-12-09) — wdrożone

Wybór usera: sama treść + „Więcej opcji” (zwijane; otwiera się samo, gdy coś odbiega od domyślnych), rodzaj jako przełącznik segmentowy (radio), jedno pole „Tylko autor (prywatnie)”, dane techniczne jako pole z listą pozycji, stopka okna przyklejona (Wyślij i błąd zawsze w kadrze), po wysłaniu okno się zamyka i w panelu jest komunikat z odnośnikiem (10 s, wstrzymywany na hover/fokus, z „×”), wejścia bez zmian (stopka + O aplikacji).
Odstępstwo: przy zwiniętych opcjach pod polem treści stoi zdanie, że razem z uwagą pójdą wersja i system (zgoda domyślnie włączona, więc nie może być całkiem ukryta).
Zweryfikowane w Chrome (CDP) także przy oknie 480 px.

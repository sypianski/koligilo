---
id: TASK-99
title: 'Po zmianie wtyczek, synchronizacji i jakichś elementów. jest ściągnięcie…'
status: Done
assignee: []
created_date: '2026-12-19 00:57'
updated_date: '2026-12-19 00:58'
labels:
  - tiketilo
dependencies: []
ordinal: 109000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
_Agent, który rusza z tym tiketem, najpierw przepisze tytuł i opis z kontekstem projektu; wiążą słowa usera._

**Słowa usera**

> Po zmianie wtyczek, synchronizacji i jakichś elementów. jest ściągnięcie zmian, które wymagają restartu, okienko informujące o tym. powinna zawierać przycisk. Zrestartowania urządzenia od razu i powrotu. do bieżącego ekranu.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: EUROpest
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 7c9f9284f065
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Okno restartu (przycisk „Uruchom ponownie teraz” + powrót na ten sam ekran: książka/folder) już istniało dla zmienionych ustawień, wtyczek i samoaktualizacji (askRestart/restartNow, 0.14.0-beta.1). Brakowało go przy zmianie czcionek: był tylko zwykły komunikat „po ponownym uruchomieniu”, a przy cichej synchronizacji nic. Teraz zmienione czcionki (font_res.n > 0) otwierają to samo okno (Koligilo:syncRun). Słowniki nie wymagają restartu (wystarczy ponowne otwarcie książki), więc bez zmian. Testy Lua (installer 335, sync 524) przechodzą; commit lokalny, bez wydania — do następnej wersji trzeba podbić numer (version-guard).
<!-- SECTION:NOTES:END -->

---
id: TASK-97
title: >-
  Ręcznie zainstalowane wtyczki na czytniku HiBreak: koligilo nie aktualizuje
  ich ani nimi nie steruje
status: In Progress
assignee: []
created_date: '2026-12-18 18:25'
updated_date: '2026-12-18 18:42'
labels:
  - tiketilo
dependencies: []
priority: medium
ordinal: 107000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Problem (słowa usera):** na jednym z czytników (prawdopodobnie Bigme HiBreak, tak rozpoznano „highbreak”) wtyczki są zainstalowane ręcznie. Koligilo nie może ich aktualizować ani nimi „stylować” (prawdopodobnie „sterować”, czyli synchronizować ich ustawienia z panelu). User uważa, że tak nie może być.

**Co zrobić:**
1. Ustalić, dlaczego koligilo pomija ręczne wtyczki na tym czytniku. Kandydaci: zgoda na czytniku (wtyczka zarządzana wymaga zgody, PC-004), błąd ręcznej instalacji (TASK-66, „ręcznie zainstalowana”), katalog instalacji vs `extra_plugin_paths` (TASK-64 i TASK-65), rozpoznanie pochodzenia wtyczki jako ręcznej (`origin`, TASK-43), lista wyjątków.
2. Zapewnić, żeby ręczna wtyczka dało się objąć zarządzaniem koligilo (aktualizacje z galerii, wspólne ustawienia z panelu), a nie tylko wyświetlić. Dziś ścieżka przejęcia to: menu czytnika → „Wyślij wtyczkę na serwer” → akceptacja w panelu (TASK-13 i TASK-43).
3. Sprawdzić, czy to wada całego mechanizmu, czy tylko tego czytnika. Mogą tu grać rolę ustawienia, wersja wtyczki koligilo albo układ katalogów na HiBreak.

**Po czym poznać, że zrobione:**
- Wtyczka zainstalowana ręcznie na tym czytniku widzi aktualizację i ustawienia z koligilo albo panel jasno pokazuje powód, dla którego tego nie robi (a nie milczy).
- Jest test (Go albo Lua, `tests/installer_test.lua`) na ten przypadek.

**Pytania do usera:**
- Czy „highbreak” to Bigme HiBreak?
- Czy „stylować” znaczy „sterować”, czy chodzi o coś innego (np. wygląd ustawień wtyczki w panelu)?
- Które wtyczki konkretnie i co panel o nich pokazuje (są w sekcji „Ręczne na czytnikach”? czy w ogóle ich nie ma)?
- Czy ręczne wtyczki mają być przejmowane automatycznie, czy dalej za zgodą (wg PC-004)?
- Czy problem występuje tylko na tym czytniku?

_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

**Słowa usera**

> Mam teraz na jednym z czytników highbreak zainstalowane ręcznie wtyczki i w ten sposób koliginy może ich mi... Aktualizować ani stylować ani nimi stylować, tak nie może być.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: EUROpest
- stan: agent NIE ruszył (karta herdr czeka na zgodę: wybierz „Yes, I trust this folder”, nie sam Enter); tiket czeka
- wpis tiketilo: 9ed3ab1a1673
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Diagnoza (stan serwera, tylko odczyt): Bigme HiBreak ma plugins_allowed=true i 18 wtyczek zainstalowanych ręcznie w katalogu danych; panel przypisuje mu 5 (hairline, rosetta, simpleui, textolimiti, vortpaf), ale każda kończy się wynikiem 'na czytniku jest już ręcznie zainstalowana wtyczka o tej nazwie — koligilo jej nie nadpisze' (Sync.pluginPlan → conflict). To NIE usterka HiBreaka, tylko założenie PC-004: ręcznych kopii koligilo nigdy nie ruszało. Ten sam błąd widać na komputerze 'Linux'; Onyx Go6, NoteAir3C i Steam Deck mają te wtyczki jako zarządzane, bo były instalowane przez koligilo. Ustawienia wtyczek (katalog grup) synchronizują się niezależnie od sposobu instalacji. Zmiana: ręczna wtyczka leżąca tylko w katalogu danych (zwykły katalog; nie wbudowana, nie z extra_plugin_paths, nie dowiązanie, nie przy wspólnym katalogu instalacji i danych) jest teraz planowana jako 'adopt' (przejęcie): okno na czytniku z wersjami stara → nowa, po zgodzie podmiana jak update, a ręczna kopia zostaje w plugins/.koligilo-manual-<nazwa>. Do czasu zgody czytnik zgłasza wynik 'pending' (serwer przyjmuje; panel pokazuje 'ręczna kopia — przejęcie czeka na potwierdzenie na czytniku' zamiast starego błędu). Ręczne spoza tego zakresu dalej dają błąd z powodem. Testy: tests/installer_test.lua (sekcja 6d), tests/sync_test.lua, plugins_test.go (TestReportPluginsPendingAdopt); go vet/test na Mac Studio zielone. Wersji NIE podbijałem (0.13.2 zajęta przez TASK-96, niewydane) i nic nie wdrażałem: czytnik HiBreak musi dostać nowy plugin (samoaktualizacja za zgodą albo ręcznie), a serwer nowe wydanie. Założenie wymagające potwierdzenia usera: przejęcie za zgodą na czytniku (nie automatyczne). Pytania usera z opisu tiketu zostają otwarte (czy 'highbreak' = Bigme HiBreak — dane serwera na to wskazują; czy 'stylować' = sterować/synchronizować ustawienia).

Wdrożone na serwer koligilo.sypian.ski 2026-12-18 jako 0.13.2 (razem z TASK-96; build na Mac Studio z HEAD, go test zielone, serwer odpowiada, serwowany plugin ma kod przejęcia; poprzedni binarny w deploy/poprzednie/koligilo.bak-0.13.1). Bez wydania publicznego (DMG/push do public). Czeka: aktualizacja wtyczki koligilo na HiBreaku (menu koligilo → Zgody → samoaktualizacja, albo ręcznie), potem Synchronizuj teraz i zgoda w oknie 'Przejąć ręcznie zainstalowane'.
<!-- SECTION:NOTES:END -->

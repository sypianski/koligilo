---
id: TASK-64
title: >-
  Wtyczki: uwzględnić extra_plugin_paths — instalacja do katalogu, którego
  KOReader nie czyta
status: To Do
assignee: []
created_date: '2026-11-03 21:17'
labels:
  - wtyczki
  - bug
dependencies: []
priority: high
ordinal: 64000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Na Steam Decku (2026-11-03) koligilo zainstalował vortpaf.koplugin do DataStorage/plugins i zgłosił status ok, a wtyczka się nie wczytała.

Przyczyna: PluginLoader:_discover() dokłada <dane>/plugins/ do listy wyszukiwania TYLKO gdy extra_plugin_paths nie istnieje. Na Decku extra_plugin_paths = { "/opt/koreader-shared/plugins/" }, więc DataStorage/plugins jest pomijany w całości. To samo dotyczy simpleui i koinsight z koligilo — w spisie są jako managed, ale się nie ładują. Tymczasowo: dowiązanie /opt/koreader-shared/plugins/vortpaf.koplugin → DataStorage/plugins/vortpaf.koplugin (usunąć po naprawie).

Drugi objaw tej samej luki: spis wtyczek (plugin_inventory) pomija extra_plugin_paths, więc serwer nie widzi wtyczek z /opt. W efekcie zaplanował instalację hairline, marjenoti, rosetta, textolimiti, które już są w /opt — PluginLoader nie sprawdza duplikatów nazw, więc po akceptacji załadowałyby się dwa razy. Odrzucony plan zablokował też Vortpafa, który był w tej samej paczce (z przypisania Decka zdjęto te 4 wtyczki).

Kontekst: ~/utensili/koreader/decyzje/PC-002, PC-003 (Vortpaf → Vortuyo).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Spis wtyczek obejmuje DEFAULT_PLUGIN_PATH i wszystkie extra_plugin_paths, z polem origin (builtin/extra/data)
- [ ] #2 Plan nie instaluje wtyczki, której nazwa (_meta.name) jest już wczytywana z innego katalogu — trafia do conflict z czytelnym błędem
- [ ] #3 Gdy katalog instalacji koligilo nie jest na liście wyszukiwania, koligilo dopisuje go do extra_plugin_paths (zachowując istniejące wpisy) albo pokazuje jasny komunikat, zamiast raportować ok
- [ ] #4 Test: extra_plugin_paths ustawione na inny katalog → instalacja daje wczytaną wtyczkę albo jawny błąd
- [ ] #5 Po wdrożeniu usunąć dowiązanie vortpaf.koplugin z /opt/koreader-shared/plugins na Decku
<!-- AC:END -->

---
id: TASK-65
title: >-
  Plugin: katalog instalacji nie jest ładowany, gdy ustawione jest
  extra_plugin_paths
status: Done
assignee: []
created_date: '2026-11-03 22:28'
updated_date: '2026-11-03 23:00'
labels:
  - plugin
  - wtyczki
dependencies: []
priority: high
ordinal: 65000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
## Problem

`Koligilo:pluginRoot()` (plugin/koligilo.koplugin/main.lua ~l. 692) zwraca `DataStorage:getDataDir() .. "/plugins"` i zakłada w komentarzu, że „PluginLoader zawsze go przegląda”. To nieprawda: w KOReaderze (frontend/pluginloader.lua:177-199) katalog `<dane>/plugins` jest dokładany do ścieżek wyszukiwania **tylko wtedy, gdy `extra_plugin_paths` nie jest ustawione**.

Przypadek: Steam Deck, `extra_plugin_paths = {"/opt/koreader-shared/plugins/"}`. Wtyczki zainstalowane przez koligilo (keyreader, koinsight, simpleui, kopad, vortpaf) leżały w `~/.var/app/rocks.koreader.KOReader/config/koreader/plugins/`, którego KOReader nie ładował. koligilo raportował instalację jako udaną, a wtyczki po restarcie nie działały.

Dodatkowo `pluginInventory()` skanuje tylko `BUILTIN_PLUGINS_DIR` ("plugins" względem cwd) i `pluginRoot()` — katalogów z `extra_plugin_paths` nie widzi wcale, więc ręczna kopia w `/opt/koreader-shared/plugins/` jest dla planu niewidoczna (koligilo instaluje drugą kopię tej samej wtyczki obok).

## Propozycje (do decyzji)

1. Wykrywanie: odczytać `G_reader_settings:readSetting("extra_plugin_paths")` (string albo tabela) i sprawdzić, czy `pluginRoot()` jest przeglądany; jeśli nie — ostrzeżenie w menu koligilo i pole w raporcie do serwera (panel pokazuje „wtyczki koligilo nie są ładowane na tym czytniku”).
2. Naprawa za zgodą na czytniku: pozycja menu „Dopisz katalog wtyczek koligilo do extra_plugin_paths” (dopisuje, nie nadpisuje istniejących ścieżek), restart.
3. Inwentarz: skanować też katalogi z `extra_plugin_paths` jako „ręczne” (origin manual), żeby konflikt nazw był wykrywany zanim koligilo zainstaluje duplikat.

Zgoda i instalacja nadal wyłącznie na czytniku (PC-004).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Plugin wykrywa, że pluginRoot() nie jest na liście ścieżek PluginLoadera (extra_plugin_paths ustawione bez katalogu danych), i pokazuje to w menu koligilo
- [x] #2 Raport do serwera niesie tę informację, a panel pokazuje ostrzeżenie przy urządzeniu
- [x] #3 Wtyczki leżące w katalogach z extra_plugin_paths są w inwentarzu (jako ręczne), więc koligilo nie instaluje drugiej kopii o tej samej nazwie
- [x] #4 Opcjonalna naprawa (dopisanie pluginRoot do extra_plugin_paths) działa tylko po potwierdzeniu na czytniku i nie usuwa istniejących ścieżek
- [x] #5 Testy w tests/ dla logiki wykrywania (string i tabela w extra_plugin_paths, ścieżki z/bez końcowego /, realpath)
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Bump 0.10.8 → 0.10.9 (main.go, _meta.lua, inne wystąpienia).
2. sync.lua (czysta logika): Sync.pathNorm, Sync.pluginLookupDirs (lustro PluginLoader:_discover: "plugins" + extra_plugin_paths string/tabela, tylko istniejące katalogi; katalog danych tylko przy extra == nil i dane ≠ "."), Sync.pluginRootLoaded, Sync.addPluginPath (dopisuje, nie usuwa; string → tabela; bez duplikatu).
3. main.lua: BUILTIN_PLUGINS_DIR liczony bezwzględnie przy wczytaniu pliku; pluginLoadStatus(); inwentarz skanuje katalogi z extra_plugin_paths jako ręczne (pomija wpisy będące tym samym katalogiem co w pluginRoot, np. symlink); ostrzeżenie w menu koligilo + pozycja naprawy z ConfirmBoxem pokazującym, które wtyczki z pluginRoot zaczną się ładować (wersje, duplikaty nazw); dopisanie ścieżki + prośba o restart.
4. Raport: plugins.root = { path, loaded=false } → serwer Device.PluginRoot*; panel: odznaka przy urządzeniu (tabela urządzeń + nagłówek macierzy wtyczek).
5. Testy: sync_test.lua (string/tabela, końcowy /, realpath, nil, ".", nieistniejące), installer_test.lua (inwentarz z extra, status), plugins_test.go (raport).
6. CLAUDE.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Weryfikacja 2026-11-03: make test exit 0 (sync_test 346 ok, installer_test 6b), make e2e 111+10 ok. Wersja 0.10.9.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Plugin wykrywa, że jego katalog nie jest ładowany (extra_plugin_paths), ostrzega w menu i panelu, widzi wtyczki z extra_plugin_paths jako ręczne, naprawa za zgodą na czytniku
<!-- SECTION:FINAL_SUMMARY:END -->

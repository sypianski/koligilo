---
id: TASK-80
title: 'Wtyczka: obsługa usuwania z menedżera wtyczek KOReadera (długie przytrzymanie)'
status: Done
assignee: []
created_date: '2026-11-29 20:24'
updated_date: '2026-11-29 20:29'
labels:
  - plugin
dependencies: []
ordinal: 90000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
KOReader (frontend/pluginloader.lua, showPluginDialog) pokazuje po długim przytrzymaniu wtyczki użytkownika przycisk „Delete plugin”, a „Delete plugin and settings” tylko wtedy, gdy instancja wtyczki ma deletePluginSettings, settings_file albo settings_key. koligilo nie definiuje żadnego z nich, więc kolega z Windowsa nie miał jak odinstalować wtyczki i pozostawał token oraz ustawienia w settings/koligilo.lua. Do zrobienia: dodać Koligilo:deletePluginSettings (usuwa settings/koligilo.lua i .old, zatrzymuje synchronizację, czyści też manifest czcionek/słowników tylko za zgodą — nic z plików użytkownika nie kasuje po cichu) oraz Koligilo:stopPlugin (przerwanie trwającej synchronizacji). Rozważyć: czy usunięcie wtyczki ma też zgłosić serwerowi, że czytnik się odłączył (panel pokazuje wtedy czytnik jako nieaktywny). Przetestować w tests/installer_test.lua i opisać w README (jak odinstalować: długie przytrzymanie w Plugin management).
<!-- SECTION:DESCRIPTION:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Dodano Koligilo:deletePluginSettings (usuwa settings/koligilo.lua i .old, zeruje pamięć we wszystkich instancjach, flush nic nie zapisuje), Koligilo:stopPlugin (flaga blokuje syncRun, onResume i onNetworkConnected). Testy w tests/installer_test.lua (koniec pliku). README i README.pl: jedno zdanie o odinstalowaniu. Nie zrobiono: zgłoszenie serwerowi o odłączeniu czytnika (osobna decyzja; zostaje do rozstrzygnięcia), usuwanie manifestu czcionek/słowników (ręczne usunięcie, bez zgody nic nie kasujemy).
<!-- SECTION:FINAL_SUMMARY:END -->

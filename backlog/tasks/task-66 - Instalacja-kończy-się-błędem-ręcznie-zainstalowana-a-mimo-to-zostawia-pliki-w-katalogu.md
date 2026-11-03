---
id: TASK-66
title: >-
  Instalacja kończy się błędem 'ręcznie zainstalowana', a mimo to zostawia pliki
  w katalogu
status: Done
assignee: []
created_date: '2026-11-03 22:29'
updated_date: '2026-11-03 23:00'
labels:
  - plugin
  - wtyczki
  - bug
dependencies: []
ordinal: 66000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
## Obserwacja (SteamDeck, 2026-11-03)

- Raport z czytnika przyjęty przez serwer o 23:20:01 (`At` stempluje serwer przy odbiorze; oba wpisy mają ten sam czas): `kopad.koplugin action=install status=error "na czytniku jest już ręcznie zainstalowana wtyczka o tej nazwie — koligilo jej nie nadpisze"` (sha e97eae…) oraz `vortpaf.koplugin action=update status=ok`.
- W `~/.var/app/rocks.koreader.KOReader/config/koreader/plugins/kopad.koplugin` (= `pluginRoot()`) pojawił się kompletny katalog ze znacznikiem `.koligilo` (sha e97eae…) z mtime 23:20:04.
- Ręczna kopia kopada była w `/opt/koreader-shared/plugins/` (z `extra_plugin_paths`) — inny katalog niż `pluginRoot()`.

## Co mówi kod (bez naprawy)

Ten sam tekst błędu powstaje w dwóch miejscach:
1. `Sync.pluginPlan` (sync.lua ~l. 459) — `plan.conflict`, gdy inwentarz ma wpis o tej nazwie bez znacznika. main.lua (~l. 1096) dopisuje konflikty do `plugin_results` jeszcze PRZED oknem potwierdzenia.
2. `Koligilo:applyPluginOp` (main.lua ~l. 849): dla `install` wystarczy, że `target` w `pluginRoot()` w ogóle istnieje (`lfs.attributes(target, "mode") ~= nil`) — nie sprawdza znacznika, więc katalog świeżo zainstalowany przez samo koligilo też da ten komunikat.

`pluginInventory()` skanuje tylko `BUILTIN_PLUGINS_DIR` (= "plugins" **względem cwd** procesu KOReadera) i `pluginRoot()`; katalogów z `extra_plugin_paths` nie skanuje (zob. TASK-65). Ręczna kopia w `/opt/koreader-shared/plugins/` nie powinna więc w ogóle dać konfliktu — chyba że cwd KOReadera to `/opt/koreader-shared` i „plugins” względem cwd trafia właśnie tam.

Serwer (`plugins.go` ~l. 819-835) przy każdym raporcie ZASTĘPUJE `PluginResults` w całości, bez łączenia z poprzednimi.

## Hipotezy (do sprawdzenia)

- **H1 — dwa przebiegi, mylący raport.** Przebieg 1 (przed 23:20:01) dał błąd dla kopada (konflikt z inwentarza albo pkt 2) i udaną aktualizację vortpaf; raport o 23:20:01. Przebieg 2 (~23:20:04) zainstalował kopada poprawnie — jego wynik `ok` czeka jeszcze w `plugin_results` na czytniku i serwer go nie widzi. Wtedy „błąd mimo plików” to dwa różne zdarzenia, a problemem jest to, że panel pokazuje nieaktualny błąd jako stan bieżący.
- **H2 — inwentarz zależny od cwd.** `BUILTIN_PLUGINS_DIR = "plugins"` jest ścieżką względną; jeśli KOReader na Decku startuje raz z cwd `/opt/koreader-shared` (np. inny launcher / wersja spoza Flatpaka), a raz z innym, to ta sama ręczna kopia raz daje konflikt, a raz nie — i w drugim przebiegu koligilo instaluje duplikat w `pluginRoot()`.
- **H3 — podwójne wykonanie potwierdzenia.** `ok_callback` ConfirmBoxa wykonany dwukrotnie (np. A z kopada — padconfirm `press` — plus stockowe naciśnięcie, albo Start = A): pierwsze wywołanie instaluje, drugie trafia w pkt 2 („katalog istnieje”). Słabsza: raport zawiera tylko jeden wpis dla kopada i jeden dla vortpaf, a przy podwójnym wywołaniu byłyby po dwa (o ile oba zdążyły przed raportem).

## Do zebrania z Decka (tylko odczyt)

`koreader/settings/koligilo.lua` (pole `plugin_results` z niewysłanymi wynikami), `crash.log` / log KOReadera z `koligilo: wtyczka …`, cwd procesu (`/proc/<pid>/cwd`), sposób uruchamiania KOReadera.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Ustalona przyczyna (która hipoteza H1/H2/H3 albo inna), z dowodem z logów/ustawień czytnika
- [x] #2 Instalator nie zostawia plików, gdy zwraca błąd instalacji; komunikat 'ręcznie zainstalowana' pojawia się tylko dla katalogu bez znacznika .koligilo
- [x] #3 Inwentarz nie zależy od cwd procesu (BUILTIN_PLUGINS_DIR wyliczany bezwzględnie)
- [x] #4 Panel nie pokazuje przeterminowanego błędu jako stanu bieżącego, gdy kolejny przebieg zainstalował wtyczkę (np. wynik nowszy wygrywa per katalog)
- [x] #5 Test regresji w tests/ dla scenariusza: istniejący katalog ze znacznikiem przy akcji install
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Dowód z Decka (tylko odczyt): cwd procesu, markery, plugin_results na czytniku, stan serwera.
2. applyPluginOp(install): katalog ze znacznikiem .koligilo = nasz (ten sam sha → ok bez pobierania; inny sha → podmiana jak update); komunikat „ręcznie zainstalowana” tylko bez znacznika; przed instalacją sprawdzenie, czy nazwa nie leży w innym katalogu ładowanym przez PluginLoader (wbudowane/extra) → błąd bez plików.
3. Wyjątek w applyPluginOp → sprzątanie katalogów roboczych (handlePlugins).
4. BUILTIN_PLUGINS_DIR bezwzględny (realpath przy wczytaniu pluginu = ten sam cwd, którego użył PluginLoader).
5. Serwer ReportPlugins: wyniki łączone per katalog (nowszy wygrywa), panel: błąd/odmowa nieaktualne, gdy inwentarz ma już docelowy sha.
6. Testy: installer_test.lua (install na katalog ze znacznikiem), plugins_test.go (łączenie wyników).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Dowód (Deck, odczyt 2026-11-03 ~23:45): cwd procesu luajit ./reader.lua = /app/lib/koreader (Flatpak) → H2 odrzucona („plugins” względem cwd to /app/lib/koreader/plugins, bez kopada). Znacznik pluginRoot/kopad.koplugin/.koligilo: sha e97eae…, mtime 23:20:04. Serwer (state.json, SteamDeck d770571392e0232b): plugin_results = [kopad install ok sha e97eae… at 23:36:26] — następny raport po 23:20:01 niósł udaną instalację, którą stary serwer ZASTĄPIŁ cały wynik. Na czytniku w plugin_results czeka tylko „kopad update rejected 017d37…” (późniejszy przebieg). vortpaf .koligilo mtime 23:02:02 → raport 23:20:01 niósł wyniki przebiegu ~23:02 (POST idzie przed handlePlugins). → H1 potwierdzona: dwa przebiegi; błąd z przebiegu ~23:02 (wtedy w pluginRoot musiał leżeć kopad.koplugin bez znacznika — ręczna kopia przeniesiona potem do /opt, mtime /opt/kopad.koplugin 23:19:17; brak logu, który by to bezpośrednio pokazał: crash.log nie istnieje przy uruchamianiu --command=koreader, historia fish bez wpisów), instalacja w przebiegu 23:20:01→23:20:04. H3 bez śladu (jeden wpis na katalog).

Weryfikacja 2026-11-03: make test exit 0 (installer_test 6c 209 ok, TestReportPluginsMergesResults), make e2e OK. Przyczyna H1 potwierdzona odczytem z Decka (cwd /app/lib/koreader, mtime znaczników, plugin_results na serwerze).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Install na katalog ze znacznikiem = nasz (bez fałszywego 'ręcznie'), brak plików przy błędzie, BUILTIN_PLUGINS_DIR bezwzględny, serwer łączy wyniki per katalog
<!-- SECTION:FINAL_SUMMARY:END -->

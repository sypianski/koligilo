---
id: TASK-98
title: >-
  Kanał beta: aktualizacje aplikacji i wtyczki do bety (przełącznik w panelu i w
  menu czytnika)
status: To Do
assignee: []
created_date: '2026-12-18 22:33'
updated_date: '2026-12-18 22:41'
labels:
  - beta
  - aktualizacje
dependencies: []
ordinal: 108000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Osobny kanał beta (tagi vX.Y.Z-beta.N, prerelease na GitHubie). Przełącznik w panelu/aplikacji (kanał aplikacji) i w menu czytnika (kanał wtyczki; serwer sam pobiera betę wtyczki z GitHuba i podaje czytnikowi, który o nią prosi). Numeracja X.Y.Z-beta.N, Sparkle: kanał beta w appcast.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zrobione lokalnie (niezacommitowane, wersja niepodbita): Updater z kanałem stable/beta (parseReleaseList, SetChannel), LocalConfig.UpdateChannel + trasa settings (także w trybie Sparkle: tylko channel), parsery wersji X.Y.Z-beta.N (Go, Lua, JS), serwer pobiera betę wtyczki z GitHuba (betaplugin.go, /koligilo.koplugin.beta.zip, wymaga sumy), Device.UpdateChannel, menu czytnika 'Kanał aktualizacji koligilo', panel (przełącznik, plakietki), Sparkle allowedChannels + appcast/mac-release dla bety. Testy: go test (Studio), lua sync/installer/i18n. DO SPRAWDZENIA: żywy Sparkle z kanałem beta, pierwsza beta na czytniku (stare wtyczki nie znają -beta.N, wgrać ręcznie), wydanie prerelease na GitHubie.
<!-- SECTION:NOTES:END -->

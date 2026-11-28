---
id: TASK-68.1
title: >-
  Plugin: biała lista plików ustawień, luki DEVICE_KEYS, liczby nieskończone,
  bezpiecznik nagrobków, potwierdzenie serwera
status: Done
assignee: []
created_date: '2026-11-28 18:29'
updated_date: '2026-11-28 18:50'
labels:
  - bezpieczenstwo
  - plugin
dependencies: []
parent_task_id: TASK-68
priority: high
ordinal: 74000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Bloker: nazwa pliku z \n daje wykonanie kodu (nagłówek '-- ścieżka' w util.writeToFile + dofile w loadFiles); loadFiles otwiera dowolny istniejący .lua. Brak SSH_autostart/SSH_allow_no_password/ota_*/http_proxy* w DEVICE_KEYS; obejście przez puste segmenty i ./. -1e999 psuje settings.reader.lua. Nagrobki z serwera bez progu suspicious. Discovery LAN i adres z rendezvous zapisywane bez potwierdzenia/walidacji.
<!-- SECTION:DESCRIPTION:END -->

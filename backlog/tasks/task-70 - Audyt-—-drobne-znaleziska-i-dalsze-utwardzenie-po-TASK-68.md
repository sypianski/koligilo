---
id: TASK-70
title: Audyt — drobne znaleziska i dalsze utwardzenie (po TASK-68)
status: To Do
assignee: []
created_date: '2026-11-28 18:50'
labels:
  - bezpieczenstwo
  - audyt
dependencies: []
priority: medium
ordinal: 80000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Zostało po audycie 2026-11-28 (blokery i średnie naprawione w TASK-68):
- Dłuższy kod parowania przez punkt kontaktowy (np. 8 znaków) — wtedy można zdjąć tanią globalną blokadę (rvGlobalFails); zmiana w pluginie i panelu.
- Gesty i profile mogą przypisać akcję toggle_ssh_server (filtrowanie wartości, nie kluczy).
- Panel opisuje wstrzymanie synchronizacji jako „zniknęło z tego czytnika” — nie pasuje do nagrobków z serwera (TASK-68.1).
- Plugin: 401 kasuje token także po przekierowaniu / z portalu Wi-Fi; request() bez limitu rozmiaru odpowiedzi; limit rozpakowania liczony z rozmiaru deklarowanego; wielkość liter nazw czcionek/słowników na FAT; sync() bez pcall i sprawdzania typów odpowiedzi.
- Serwer: flock na katalogu danych (admin-token/import przy działającym serve); moveHere (serwer→komputer) bez 503 na czas przenosin; pierwszy token admina w journald; wyścig Pending()/Decide; własne adresy serwera w connServePolicy; limit wpisów całego zipballa galerii; gallery idzie za przekierowaniami z tokenem GitHuba; sanitizeDictName vs dictNameRe; kolizje wielkości liter słowników/czcionek; dict-catalog.py zapisuje w cwd i zależy od wcięć.
- Repo: ZIP pluginu nieodtwarzalny (zip -X, .DS_Store, czasy); THIRD_PARTY_LICENSES (klauspost/compress BSD-3); docs/demo.png z 0.5.4; prywatne notatki w backlogu (ssh, Termux, ścieżki Maca, URL artefaktów); 12 lokalnych gałęzi worktree-agent-* z prywatnym pierwszym commitem (nie pushować --all).
- Środowisko: node na <maszyna-build> zepsuty (brak libsimdjson.36 → brew reinstall node), przez to TestPadmapVocabularyMatchesPanel nie biegł; e2e wymaga lua (na Macu tylko luajit).
<!-- SECTION:DESCRIPTION:END -->

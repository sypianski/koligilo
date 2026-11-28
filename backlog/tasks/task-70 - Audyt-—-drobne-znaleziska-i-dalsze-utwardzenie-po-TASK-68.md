---
id: TASK-70
title: Audyt — drobne znaleziska i dalsze utwardzenie (po TASK-68)
status: Done
assignee: []
created_date: '2026-11-28 18:50'
updated_date: '2026-11-28 19:10'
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
- Środowisko: node na maszynie testowej zepsuty (brak libsimdjson.36 → brew reinstall node), przez to TestPadmapVocabularyMatchesPanel nie biegł; e2e wymaga lua (na Macu tylko luajit).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zrobione (2026-11-28), commity TASK-70 w git log:
- Serwer: blokada <dane>/.lock (lock.go; flock, Windows bez współdzielenia; export czyta bez blokady); pierwszy token admina tylko na terminalu, bez TTY podpowiedź admin-token --out; Pending()/PollPair oddają kopie; sanitizeDictName zgodny z dictNameRe (test); nazwy czcionek i słowników bez rozróżniania wielkości liter (serwer i plugin); limit wpisów zipballa galerii (100000); klient GitHuba odrzuca przekierowanie https→http; moveHere włącza na serwerze stan „przenoszę” (POST /api/admin/moving, 503 dla czytników, wygasa po 10 min, zdejmuje go /moved).
- Plugin: 401 kasuje token tylko przy JSON-ie koligilo bez przekierowania; request() z limitem 16 MB i ręcznymi przekierowaniami (token tylko na ten sam host, bez zjazdu na http); limit rozpakowania słownika także z zapisanych bajtów; sync() w pcall + Sync.remoteOK; wartości od serwera z toggle_ssh_server itp. nie są przyjmowane, jeśli akcji nie ma lokalnie (Sync.DANGEROUS_ACTIONS, lista ostrożnościowa — przeglądać przy aktualizacji mapy KOReadera; skutek uboczny: gesty z taką akcją na serwerze przestają się synchronizować, aż akcję ustawi się ręcznie).
- Skrypty/repo: dict-catalog.py (chdir do repo, skaner nawiasów zamiast regexu z wcięciami — katalog generuje się identycznie), make plugin odtwarzalny (ten sam SHA przy powtórce, z .DS_Store i bez), THIRD_PARTY_LICENSES + wzmianka w trzech README, redakcja prywatnych notatek (dostęp zdalny, ścieżki Maca, adresy artefaktów, ścieżki prywatnych repo) w bieżących plikach backlogu i CLAUDE.md.
- Panel (web/ było wolne): komunikat wstrzymania odróżnia „serwer chce usunąć” od „zniknęło z czytnika” (rodzaj płynie wtyczka → serwer → panel).
- Testy: go vet + go test -race (w tym TestPadmapVocabularyMatchesPanel — node na maszynie testowej naprawiony brew reinstall), vet pod linux/windows, e2e (111 + 10 + tryb komputera, harness wydaje token przez admin-token), wszystkie testy lua i node.

Odłożone (świadomie): dłuższy kod parowania i złagodzenie rvGlobalFails → TASK-71 (zmiana w trzech warstwach i kłopot zgodności ze starym panelem); własne adresy serwera w connServePolicy i docs/demo.png → TASK-72.
Do decyzji usera: (1) historia gita nadal zawiera prywatne notatki sprzed redakcji — przed pierwszym pushem całej historii potrzebny filter-repo albo świadoma zgoda; (2) lokalne gałęzie do usunięcia ręcznie, nie pushować --all: worktree-agent-a03bf833d649acc85 worktree-agent-a1fa8d0c6e2c81380 worktree-agent-a26e771776f487f73 worktree-agent-a29962cda1445c00f worktree-agent-a2c24f62a0a712dbd worktree-agent-a55339a08f0b0abb6 worktree-agent-a5628f66f17f85037 worktree-agent-a564c00666939f178 worktree-agent-a8b01c8babba88edd worktree-agent-a905867710ece024c worktree-agent-a98e2f804c09c7f9c worktree-agent-aa8a88beb939ab715 worktree-agent-acf2802ccb3f8df48 worktree-agent-ad516600b8632905a worktree-agent-aea7b478fb101a0bc worktree-agent-af7499195111452ca
<!-- SECTION:NOTES:END -->

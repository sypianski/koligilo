---
id: TASK-79
title: >-
  Porządek w korzeniu repo — pakiety Go zamiast ~55 plików .go w jednym
  katalogu, CLAUDE.md na mniejsze dokumenty
status: To Do
assignee: []
created_date: '2026-11-29 19:30'
labels:
  - porzadki
dependencies: []
priority: medium
ordinal: 89000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Korzeń repo ma ~80 wpisów, z czego 54 to pliki .go (jeden pakiet main), w tym 3 testy nazwane numerem tiketu; README.md, CLAUDE.md i LICENSE toną w tej liście, a sam CLAUDE.md ma 45 KB (sekcja „Pliki” to ściana tekstu). Pierwsza tura (2026-11-29): stare binarki rollbacku (koligilo.bak-*, koligilo.prev-*) przeniesione do deploy/poprzednie/ (poza gitem), dopisany __pycache__ do .gitignore.

Do zrobienia (osobno, bo dotyka kodu i procedury wdrożenia):
1. Podział pakietu main na podkatalogi (np. cmd/koligilo + internal/store, server, plugins, fonts, dicts, gallery, i18n, netguard…); zachować go:embed web, Makefile, version-guard, mac-app.sh, deploy.sh, tests/run_e2e.sh i ścieżkę binarki produkcyjnej (systemd: /home/yaqub/utensili/koligilo/koligilo). Najpierw zinwentaryzować zależności między plikami (cykle importów), potem przenosić po jednym obszarze z make test po każdym kroku.
2. Zmienić nazwy testów task68_4_test.go, task70_test.go, task71_test.go na tematyczne (hardening, parowanie…).
3. Rozbić CLAUDE.md: krótki przegląd + komendy w korzeniu, opisy plików i niezmienniki w docs/ (np. docs/PLIKI.md, docs/NIEZMIENNIKI.md) z odnośnikami; sprawdzić, że nic nie zależy od jego zawartości (skille, hooki).
4. Zdecydować, czy README.pl.md/README.eo.md zostają w korzeniu (linkowane z README.md i z zewnątrz) czy idą do docs/.
5. dist/ ma 325 MB starych wydań (0.1.0–0.10.6) — wyczyścić, zostawić ostatnie.
6. scripts/__pycache__ (skasować ręcznie) i 11 niezacommitowanych tiketów TASK-30…64 w backlog/tasks — zacommitować albo świadomie zignorować.
<!-- SECTION:DESCRIPTION:END -->

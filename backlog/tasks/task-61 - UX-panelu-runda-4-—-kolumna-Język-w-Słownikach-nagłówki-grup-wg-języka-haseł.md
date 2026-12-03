---
id: TASK-61
title: >-
  UX panelu: runda 4 — kolumna Język w Słownikach (nagłówki grup wg języka
  haseł)
status: Done
assignee: []
created_date: '2026-10-26 12:34'
updated_date: '2026-10-26 12:39'
labels:
  - ux
dependencies: []
ordinal: 61000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wybór z selektora wybor/jezyk (https://claude.ai/artifact/MKaYC3RGXzDjVn1AXxjshM): główny język = język haseł (z); wyróżnienie pogrubione; biblioteka z nagłówkami grup zamiast kolumny + kolumna Drugi język (→ polski); jednojęzyczne opisane słowami („jednojęzyczny”), wgrane „brak danych”; katalog: pierwsza kolumna Język w jednej linii (pogrubiony główny + szare → drugi). Pliki: web/app.js (dictLibrary, dictCatalogRow), web/dicts.js (groupByLang), web/style.css. Powiązane: TASK-60.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Zaimplementowane lokalnie (bez bumpu i wdrożenia). Wybór wybor/jezyk: main=z, fmt=bold (nagłówek grupy), pos=group, mono=tag, cat=oneline. Dicts.groupByLang + testy; dictOtherCell; katalog: pierwsza kolumna Język. Zweryfikowane na kopii panelu (1200 i 420 px). Uwaga: nazwy języków z Intl.DisplayNames bywają kodami w headless Chromium (eom, grc, ido) — na Macu są nazwami.

Wdrożone jako 0.10.6 (2026-10-26): VPS (origin = HEAD dc4c229) i aplikacja na Macu (poprzednia wersja zachowana jako kopia). Bez pusha i wydania na GitHubie.
<!-- SECTION:NOTES:END -->

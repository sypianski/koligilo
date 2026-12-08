---
id: TASK-86
title: >-
  Okładka koligilo (og:image sypian.ski/koligilo i obrazek do mediów
  społecznościowych)
status: Done
assignee: []
created_date: '2026-12-08 17:04'
updated_date: '2026-12-08 17:36'
labels:
  - tiketilo
dependencies: []
ordinal: 96000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Zrobić okładkę reklamującą koligilo w stylistyce strony https://sypian.ski/koligilo/ (e-ink, rozkładówka książki), z HTML wyrenderowanego do pliku JPG.

Do czego ma służyć:
- zajawka linku, gdy ktoś wyśle adres strony (np. na WhatsAppie),
- obrazek wklejany ręcznie, np. na Twitterze.

Po czym poznać, że zrobione: JPG w rozmiarach pasujących do tych dwóch zastosowań, pokazany userowi (artefakt albo Podgląd na Macu), a link do strony pokazuje tę okładkę.

_Interpretacja agenta z kontekstem projektu; w razie rozbieżności wiążą słowa usera poniżej._

**Słowa usera**

> Przygotuj okładka, która posłuży do mediów społecznościowych, do reklamy Koligilo. W stylistyce strony internetowej jaką mamy. Możesz użyć frontend design i HTML, żeby wygenerować, a potem dać mi artefakt. Albo nawet nie artefakt, to otworzyć po prostu na Macu w podglądzie Plik JPG, który wygenerujesz z HTMLA. Pamiętaj, żeby rozmiary pasowały do tego, co się będzie pojawiać. Ja ten. To ma służyć jako odkładka, kiedy ktoś wyśle odnośnik, na przykład na WhatsAppie, ale też ja będę to wklejał ręcznie na przykład na Twittera jako obrazek.

**Tiketilo**

- co dalej: agent od razu w tle, bez zmiany fokusu
- poziom agenta: sonnet
- konto: prywatne
- stan: tiketilo uruchamia agenta w karcie herdr (w tle)
- wpis tiketilo: 93a3927f10b3
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Okładka gotowa (EN, PL, EO): 1200×630 (og:image, ~90 KB) i 2400×1260 (do wklejania, ~200 KB). Źródło: docs/okladka/okladka.html, render: node docs/okladka/render.mjs <katalog>. Pliki: ~/tmp/koligilo-okladka/ (serwer) i ~/Downloads/koligilo-okladka/ (Mac, otwarte w Podglądzie).

Czeka na akceptację usera (publikacja na żywej stronie). Po zgodzie, w ~/www/sypian.ski/koligilo/:
1. wgrać okladka-{en,pl,eo}.jpg,
2. w index.html przenieść og:image (dziś icon.png) do bloków meta:en / meta:pl / meta:eo, dodać og:image:width=1200, og:image:height=630 i twitter:card=summary_large_image,
3. sprawdzić /, /pl/, /eo/ (nginx przełącza bloki po markerach, snippets/app-langs.conf).
Komunikatory trzymają starą zajawkę w pamięci podręcznej.

2026-12-08: user ocenił treść pierwszej okładki jako „AI slop”. Wybór wariantów w serii Aspektilo koligilo-okladka-ux (zdanie, dopisek, rysunek, stopka, układ, szata); po wyborze przerobić docs/okladka/okladka.html i dopiero potem wpinać na stronę.

2026-12-08: wybór usera z serii wariantów wdrożony (jedno zdanie o edycji na komputerze i synchronizacji, lista, tabela czytników, systemy + adres). Po zgodzie usera wpięte na sypian.ski/koligilo: okladka-{en,pl,eo}.jpg jako og:image + twitter:card (repo ~/www/sypian.ski). Z Maca /, /pl/, /eo/ podają właściwy obrazek. Z VPS Cloudflare daje 403 (strona wyzwania) — podglądu w samych aplikacjach (WhatsApp, X) nie sprawdzono.
<!-- SECTION:NOTES:END -->

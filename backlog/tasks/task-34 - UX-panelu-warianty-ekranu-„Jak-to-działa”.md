---
id: TASK-34
title: 'UX panelu: warianty ekranu „Jak to działa”'
status: In Progress
assignee: []
created_date: '2026-10-23 17:24'
updated_date: '2026-12-09 15:29'
labels:
  - ux
  - panel
dependencies: []
priority: medium
ordinal: 34000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Selektor wariantów UX (skill /ux): kod widoku + zrzut → artefakt z 2–4 wariantami na sekcję i osobną stylistyką → wybór zapisany w db → wdrożenie po zatwierdzeniu. Niezmienniki panelu (guard() desktop.go, nagłówek X-Koligilo, zapis padmap/luaSerialize bajt w bajt) są nietykalne. Widok: `jak` (web/app.js, VIEWS).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
UX „Jak to działa” wg wyboru usera (aspektilo koligilo-jak-ux), commit d197445: układ bez zmian (jedna strona); spis w trzech grupach (Podstawy, Funkcje, Bezpieczeństwo) z podświetleniem śledzącym czytany temat (IntersectionObserver na #app, sprawdzone w headless Chrome w czasie rzeczywistym; bez IO działa jak dotąd); „Twoja konfiguracja” jako trzy kafelki; przykład przebiegu jako trzy kroki obok siebie, a gdy istnieją grupy czytników (TASK-90) pokazuje dwa czytniki z różnych grup (wg Store.Apply/spaceLocked: zmiana z zakresu grupy trafia do wartości grupy nadawcy, czytnik z innej grupy jej nie dostaje, ustawienia poza grupami są wspólne); długie tematy (Czcionki, Słowniki, KOPad) mają lead i „Szczegóły” w <details> (stan otwarcia w S.howOpen); tabela „kto co widzi” ze znakami ✓/– i przypisami 1–3.
<!-- SECTION:NOTES:END -->

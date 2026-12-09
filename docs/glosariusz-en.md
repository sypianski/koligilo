# Glosariusz PL → EN (koligilo)

Dla każdego, kto tłumaczy napisy panelu, wtyczki, serwera i dokumentacji na angielski (ludzi i agentów).
Zasada nadrzędna: **nazwy z KOReadera piszemy tak, jak ma je KOReader** (oryginalne angielskie napisy,
nie własne tłumaczenie z polskiego). Jeśli hasła tu nie ma, a KOReader je ma — bierzemy KOReadera.
Nazwy opcji KOReadera (`web/koreader_opts.js`) nie są tłumaczone ręcznie, tylko generowane
z kodu KOReadera przez `make koreader-opts`. Panel po angielsku bierze je z `web/koreader_opts_en.js` — to oryginalne napisy KOReadera z tego samego tagu, nie tłumaczenie z polskiego.

Źródło decyzji: test Opus / Sonnet / Kimi / Gemini na tej samej próbce (2026-11-28), tiket nadrzędny wersji angielskiej.

## Pojęcia koligilo

| PL | EN | Uwagi |
|---|---|---|
| czytnik | reader | zawsze „reader”, nie „device” (urządzeniem bywa też komputer); w ogólnym sensie „e-reader” tylko w dokumentacji |
| urządzenie | device | tylko gdy chodzi o czytnik i komputer razem (np. tabela „Devices”) |
| panel | panel | nie „dashboard” |
| komputer | computer | strona z panelem; nie „PC” |
| wtyczka | plugin | |
| zgody (menu czytnika) | Permissions | „Zgodę daje się wyłącznie na czytniku” → „Permission can only be granted on the reader”; nie „Consents” (prawniczo) ani „Agreements” |
| parowanie / sparować czytnik | pairing / pair a reader | kod czterocyfrowy (LAN) = „4-digit code”; kod parowania z punktu kontaktowego (8 znaków) = „8-character code” |
| Połącz z komputerem | Connect to computer | pozycja menu czytnika |
| Mój serwer | My server | zakładka: panel łączy się z serwerem użytkownika, a nie z własnym komputerem |
| wtyczki wspólne | Shared plugins | lista trafiająca automatycznie na nowo sparowane czytniki |
| przenosiny serwera | Server migration | w nagłówkach i dokumentacji; na przycisku akcji „Move server” |
| Zacznij od zera | Start over | przycisk odrzucający niezrozumianą wartość; nie „Reset” (to wracanie do domyślnych) |
| stan docelowy wtyczek | Target plugin versions | w panelu (zrozumiałe dla użytkownika); w dokumentacji technicznej „target state”; nie „desired state” (żargon DevOps) |
| bezpiecznik (przerwana synchronizacja) | safeguard | komunikat: „Sync paused: more than half of the settings would be removed” — „would be”, bo nic jeszcze nie zginęło |
| grupa ustawień | settings group | |
| grupa czytników | reader group | czytniki o podobnym ekranie z własnymi wartościami części ustawień; nie mylić z „settings group” (grupa katalogu) |
| katalog (grup) | catalog | |
| macierz grup dla urządzeń | settings matrix | |
| konto | account | kosync, Wallabag, Dropbox, WebDAV, FTP — nazwy własne bez zmian |
| ustawienia wspólne | shared settings | |
| ustawienia lokalne / urządzenia | device-specific settings | DPI ekranu, podświetlenie, ścieżki, Wi-Fi, obrót, tryb nocny |
| scalanie (klucz po kluczu) | merge (key by key) | |
| nagrobek (usunięcie na drucie) | tombstone | pojęcie wewnętrzne; w UI „deleted setting” |
| synchronizuj teraz | Sync now | |
| beta | beta | |

## Nazwy z KOReadera (nie tłumaczyć z polskiego)

| PL (u nas) | EN (KOReader) | Uwagi |
|---|---|---|
| ulepszenia stylu / poprawki stylu | Style tweaks | opis pojedynczych reguł: „CSS tweaks” |
| przeglądarka plików / menedżer plików | File browser | **nie** „File manager” (tak błędnie tłumaczyły cztery modele); zweryfikowane: `scripts/koreader-opts.lua` używa `tr("File browser")` |
| słowniczek / kreator słownictwa | Vocabulary builder | wielka litera tylko na początku: „Vocabulary builder” |
| statystyki czytania | Reading statistics | |
| pasek stanu / stopka | Status bar / Footer | wg menu KOReadera dla danego miejsca |
| wdowy i sieroty | widows and orphans | KOReader: „Avoid orphans & widows” — przy nazwie opcji bierz oryginał |
| justowanie | justification | |
| stuknięcie w róg, przeciągnięcie, uszczypnięcie | corner tap, swipe, pinch | menu „Taps and gestures” |
| gesty | Gestures | |
| skróty klawiszowe fizyczne | Physical buttons / hotkeys | wg menu KOReadera |
| profile | Profiles | |
| słowniki | Dictionaries | |
| czcionka / rodzina | Font / font family | |
| pismo (łacińskie, cyrylica, greckie, arabskie) | script (Latin, Cyrillic, Greek, Arabic) | tylko tam, gdzie chodzi o system pisma; „IPA” bez zmian |
| Rosetta, KOPad, Wallabag, kosync | bez zmian | nazwy własne |
| gamepad / pad | gamepad / controller | w tekście spójnie „gamepad”; „layout” = układ |

## Styl

- Polecenia w trybie rozkazującym, krótko: „Pair a reader”, „Sync now”, „Start over”.
- Drugą osobę piszemy „you” / „your”; bez „user” w komunikatach dla samego użytkownika.
- Ścieżki menu zostają: `Menu → Narzędzia → koligilo → Zgody` = `Menu → Tools → koligilo → Permissions`
  (nazwy menu KOReadera brać z jego angielskiego interfejsu).
- Kod, nazwy plików, klucze ustawień, `plugins_allowed` itd. — bez zmian.
- Zdania dokumentacji wolno rozbijać na krótsze, jeśli polskie jest długie i z wtrąceniami (jak w opisie grupy KOPad).
- Zgody na czytniku są opt-in i dawane tylko tam; tłumaczenie nie może tego złagodzić („can only be granted on the reader”).

## Rozstrzygnięte (2026-11-28, przegląd spójności panelu)

| Sprawa | Decyzja | Uzasadnienie |
|---|---|---|
| „Target plugin versions” / „Target plugin state” | **Target plugin versions** w panelu i wtyczce („target version” w pojedynczym zdaniu); „target state” tylko w dokumentacji technicznej | użytkownik widzi wersje wtyczek, nie abstrakcyjny stan; tak już mówi wtyczka („at their target versions”) |
| „Move server” / „Server migration” | przyciski i potwierdzenia: czasowniki „Move …” („Move to my server”, „Move data”, „Move to this computer”); nagłówki i dokumentacja: **Server migration** | przycisk ma mówić, co zrobi; rzeczownik pasuje do tytułu sekcji |
| „Usuń”: Delete / Remove | **Remove** = zdjęcie z czytników albo z panelu (konto, katalog OPDS, klucze Rosetty, wspólna wartość ustawienia, czcionka, słownik, wtyczka z czytnika, filtr); **Delete** = kasowanie danych na stałe (artykuły Wallabag na czytniku, pliki) | jeden polski klucz „Usuń” stoi na sześciu przyciskach i pięć z nich zdejmuje coś z czytników; wspólna wartość po „usunięciu” znika z czytników i wracają one do domyślnej KOReadera, więc to też „remove” |
| „brak” | **none** dla pustej wartości/listy (wcięcie akapitu: none; lista wtyczek: none); **missing** dla braku wymaganego pola (padmap: „version (missing)”); w zdaniach „no …” („No connected readers”) | — |
| statusy wtyczek (legenda macierzy) | ✓ **installed** · ↑ **newer** · … **waiting** · ! **no permission** · ▫ **manual**; pełne zdania w dymkach („a newer version is waiting for confirmation on the reader”) | legenda ma te same słowa co pełny opis stanu („installed”), a nie „present” |
| podświetlenie | **Frontlight** (dispatcher KOReadera: „Toggle frontlight”, „Increase/Decrease frontlight brightness”); nie „backlight” | nazwa z KOReadera |
| Wybierz / Zaznacz | **Select / Selected** dla zaznaczania pozycji na liście (przycisk „Select” w galerii, zaznaczanie słowników); **Choose** dla wyboru jednej opcji, pliku, czytnika, układu („Choose file…”, „Choose a gamepad layout”); „pick” tylko w luźnym opisie | dwa różne gesty interfejsu |
| Ustawienia czytników | zakładka **Reader settings**; zakładka „Urządzenia” = **Devices**; w treści zawsze „reader” | zgodnie z hasłem „czytnik” wyżej |
| czasowniki-przyciski | Save, Set, Set up ▾, Change, Close, Cancel, Rename, Forget, Approve, Add, **Add missing** (Dopełnij), Remove, Remove from reader, Undo, Restore defaults, Start over, Got it, **Copy from…** (Ustaw jak…) | krótko, w trybie rozkazującym |
| zaakceptować (wtyczka/czcionka z czytnika) | **approve / approval** | tak mówią wtyczka i serwer |
| zgoda na instalację (jednorazowa, w oknie na czytniku) | **confirmation** („the reader will still ask for confirmation”) — w odróżnieniu od **Permission** (opt-in w menu „Zgody”), która „can only be granted on the reader” | nie mieszać jednorazowego potwierdzenia z trwałą zgodą |
| Rosetta | Gotowy przekład = **Ready-made translation**; Język tłumaczenia = **Target language**; Język oryginału = **Source language**; Czyść pamięć tłumaczeń przy starcie = **Clear translation cache on start** | — |
| Hasła (słownik) | **entries** (nie „passwords”) | — |
| pierwsza osoba w komunikatach panelu | bezosobowo („No connected reader running KOReader was found”, „this computer's network address is unknown”); głos użytkownika na przycisku wolno („I'll choose…”) | panel nie jest postacią |
| ścieżki menu KOReadera | zweryfikowane w v2026.07.2: Tools → Progress sync → Register / Login; Tools → Reading statistics → Sync now; okno Vocabulary builder → Cloud sync → Sync now; gest „Reading statistics: synchronize”; przeglądarka plików: Tools → Cloud storage, Search → OPDS catalog | z kodu KOReadera (`plugins/*.koplugin/main.lua`, `frontend/ui/elements/*_menu_order.lua`) |

## Dopisane hasła (2026-11-28)

| PL | EN | Uwagi |
|---|---|---|
| Przeglądanie (akcja pada) | Skim document | dispatcher KOReadera |
| Szukaj w tekście | Fulltext search | dispatcher KOReadera |
| Tryb paska stopki (akcja pada) | Toggle status bar | dispatcher (`ToggleFooterMode`); w ogólnych opisach zostaje „footer”, jak w wtyczce i serwerze |
| Wróć do poprzedniego / Naprzód do następnego miejsca | Back to previous location / Forward to next location | dispatcher |
| Początek / Koniec książki | First page / Last page | dispatcher |
| Poprzednia książka | Open previous document | dispatcher |
| Większa / Mniejsza czcionka | Increase / Decrease font size | dispatcher |
| Tryb nocny (akcja) | Toggle night mode | dispatcher |
| Odśwież ekran | Full screen refresh | dispatcher |
| Postęp czytania (statystyki) | Reading statistics: show progress | dispatcher wtyczki statistics |
| kosync: automatyczna synchronizacja / nowsza / starsza pozycja / metoda sumy | Automatically keep documents in sync / Sync to a newer state / Sync to an older state / Document matching method (Binary, Filename) | menu Progress sync |
| Wallabag: tag filtrujący / ignorowane / automatyczne tagi / artykułów na synchronizację | Only download articles with tag / Do not download articles with tags / Tags to add to new articles / Number of articles to keep locally | menu Wallabag |
| Biblioteka | Library | i zakładka Czcionek, i grupa akcji pada (historia, przeglądarka plików, ulubione, kolekcje) — pasuje do obu |
| źródło wersji wtyczki: galeria / urządzenie / upload | gallery / reader / .zip upload | wartości protokołu zostają w danych, w UI przechodzą przez t() |

# Glosariusz PL → EN (koligilo)

Dla każdego, kto tłumaczy napisy panelu, wtyczki, serwera i dokumentacji na angielski (ludzi i agentów).
Zasada nadrzędna: **nazwy z KOReadera piszemy tak, jak ma je KOReader** (oryginalne angielskie napisy,
nie własne tłumaczenie z polskiego). Jeśli hasła tu nie ma, a KOReader je ma — bierzemy KOReadera.
Nazwy opcji KOReadera (`web/koreader_opts.js`) nie są tłumaczone ręcznie, tylko generowane
z kodu KOReadera przez `make koreader-opts`.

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
| parowanie / sparować czytnik | pairing / pair a reader | kod czterocyfrowy/sześciocyfrowy = „4-digit / 6-digit code” |
| Połącz z komputerem | Connect to computer | pozycja menu czytnika |
| Mój serwer | My server | zakładka: panel łączy się z serwerem użytkownika, a nie z własnym komputerem |
| wtyczki wspólne | Shared plugins | lista trafiająca automatycznie na nowo sparowane czytniki |
| przenosiny serwera | Server migration | w nagłówkach i dokumentacji; na przycisku akcji „Move server” |
| Zacznij od zera | Start over | przycisk odrzucający niezrozumianą wartość; nie „Reset” (to wracanie do domyślnych) |
| stan docelowy wtyczek | Target plugin versions | w panelu (zrozumiałe dla użytkownika); w dokumentacji technicznej „target state”; nie „desired state” (żargon DevOps) |
| bezpiecznik (przerwana synchronizacja) | safeguard | komunikat: „Sync paused: more than half of the settings would be removed” — „would be”, bo nic jeszcze nie zginęło |
| grupa ustawień | settings group | |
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

## Do rozstrzygnięcia po wdrożeniu

- „Target plugin versions” kontra „Target plugin state” w panelu — sprawdzić na gotowym ekranie, które jest czytelniejsze.
- „Move server” kontra „Server migration” na przycisku, gdy w oknie jest dużo tekstu.

package main

import "strings"

// Catalog of setting groups -- the single source of truth on WHAT may be synchronized.
// The plugin receives from the server only the entries of groups enabled for the given device,
// and the server rejects writes outside them. Independently of that, the plugin has its own
// hard blacklist of device keys (DEVICE_KEYS in sync.lua).
//
// Value identifier (ID):
//   "<file>|<path.with.dots>"  -- Key entry (nested key),
//   "<file>#<key>"             -- top-level key matched by Prefix
//                                    (no splitting on dots: profile names
//                                    may contain dots).

type Entry struct {
	File   string   `json:"file"`
	Key    string   `json:"key,omitempty"`    // exact path, e.g. "wallabag.server_url"
	Prefix *string  `json:"prefix,omitempty"` // top-level keys with this prefix ("" = all)
	Except []string `json:"except,omitempty"` // exceptions for Prefix
}

type Group struct {
	ID          string  `json:"id"`
	Category    string  `json:"category"` // key from Categories: group order in the panel (TASK-30), does not affect synchronization
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Warning     string  `json:"warning,omitempty"` // why disabled by default / what to watch out for
	Secret      bool    `json:"secret,omitempty"`  // contains passwords/tokens
	Default     bool    `json:"default"`
	Entries     []Entry `json:"entries"`
}

// Group categories -- only for the panel layout ("Co synchronizować", what to sync): order and section names.
// They change neither group IDs nor what may be synchronized.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var Categories = []Category{
	{"wyglad", "Wygląd tekstu i ekranu"},
	{"czytanie", "Czytanie i obsługa"},
	{"konta", "Konta i dane logowania"},
	{"wtyczki", "Wtyczki"},
}

const readerFile = "settings.reader.lua"

// KOPad settings file. Only the padmap key is shared (format: PC-011 and PC-014,
// validation: padmap.go); the enabled flag and the pad layout choice stay local
// (PC-012) -- enabling KOPad on the Deck must not enable it on a reader without a pad.
const kopadFile = "settings/kopad.lua"

func pfx(s string) *string { return &s }

// Keys that depend on the physical screen have their own groups, default off (TASK-96): margins
// ("uklad") and font size ("rozmiar"). Paragraph layout ("akapit") and the number of columns
// ("kolumny") are separate so they can be synchronized independently of the rest of the appearance.
// All these keys are Key entries (ID `file|key`), and "wyglad" takes the rest of copt_*.
var (
	marginKeys = []string{
		"copt_h_page_margins", "copt_t_page_margin", "copt_b_page_margin",
		"copt_page_margins", "copt_sync_t_b_page_margins",
	}
	paragraphKeys = []string{
		"copt_line_spacing", "copt_word_spacing", "copt_word_expansion", "copt_cjk_width_scaling",
	}
)

// appearanceExcept: copt_* keys that have their own groups or stay local.
func appearanceExcept() []string {
	out := []string{"copt_rotation_mode", "copt_visible_pages", "copt_font_size"}
	out = append(out, marginKeys...)
	return append(out, paragraphKeys...)
}

var Catalog = []Group{
	{
		ID: "wyglad", Category: "wyglad", Name: "Wygląd tekstu",
		Description: "Domyślne opcje dokumentu poza układem akapitu, kolumnami, rozmiarem czcionki i marginesami: tryb przeglądania i renderowania, DPI, kontrast, grubość, kerning, wbudowane style i czcionki wydawcy, obrazy. To, jak wygląda tekst po otwarciu nowej książki.",
		Default:     true,
		Entries:     []Entry{{File: readerFile, Prefix: pfx("copt_"), Except: appearanceExcept()}},
	},
	{
		ID: "akapit", Category: "wyglad", Name: "Układ akapitu",
		Description: "Odstęp wierszy (interlinia), odstęp wyrazów, rozszerzenie słów i skalowanie szerokości znaków CJK. Osobno od marginesów i rozmiaru czcionki.",
		Default:     true,
		Entries:     keys(readerFile, paragraphKeys...),
	},
	{
		ID: "rozmiar", Category: "wyglad", Name: "Rozmiar czcionki",
		Description: "Domyślny rozmiar czcionki. Osobno od marginesów.",
		Warning:     "Zależy od wielkości i rozdzielczości ekranu: 20 pt na 6-calowym czytniku to co innego niż na telefonie. Włącz tylko między urządzeniami o podobnym ekranie.",
		Entries:     keys(readerFile, "copt_font_size"),
	},
	{
		// The ID "uklad" stays from the former group "Rozmiar czcionki i marginesy" (font size and margins): readers
		// and reader groups have their choice saved under it.
		ID: "uklad", Category: "wyglad", Name: "Marginesy",
		Description: "Marginesy strony: lewy i prawy, górny i dolny oraz ich synchronizacja. Osobno od rozmiaru czcionki.",
		Warning:     "Zależą od wielkości i rozdzielczości ekranu. Włącz tylko między urządzeniami o podobnym ekranie.",
		Entries:     keys(readerFile, marginKeys...),
	},
	{
		ID: "kolumny", Category: "wyglad", Name: "Dwie kolumny",
		Description: "Czy książka ma się otwierać w jednej, czy w dwóch kolumnach (opcja „Dwie kolumny” w ustawieniach dokumentu). Osobno od marginesów i rozmiaru czcionki.",
		Warning:     "KOReader pokazuje dwie kolumny tylko w poziomie i ma sens na dużym ekranie. Wyłącz tę grupę dla czytników, na których chcesz mieć własną liczbę kolumn.",
		Default:     true,
		Entries:     keys(readerFile, "copt_visible_pages"),
	},
	{
		ID: "style", Category: "wyglad", Name: "Ulepszenia stylu (style tweaks)",
		Description: "Włączone poprawki CSS: np. wdowy i sieroty, wyświetlanie przypisów, justowanie.",
		Default:     true,
		Entries:     keys(readerFile, "style_tweaks", "style_tweaks_in_dispatcher"),
	},
	{
		ID: "fonty", Category: "wyglad", Name: "Wybór czcionek",
		Description: "Domyślna czcionka, czcionki rodzin i czcionka zapasowa.",
		Warning:     "Synchronizuje tylko wybór czcionki, nie same pliki. Działa, jeśli te same czcionki są na urządzeniu docelowym; inaczej KOReader wróci do domyślnej. Pliki dostarczysz w zakładce „Czcionki”.",
		Entries:     keys(readerFile, "cre_font", "cre_font_family_fonts", "fallback_font"),
	},
	{
		ID: "stopka", Category: "wyglad", Name: "Stopka i pasek postępu",
		Description: "Co pokazuje stopka (godzina, bateria, strony, rozdział), znaczniki spisu treści, separatory.",
		Default:     true,
		Entries:     keys(readerFile, "footer", "reader_footer_mode"),
	},
	{
		ID: "slowniki", Category: "czytanie", Name: "Słowniki",
		Description: "Kolejność słowników, wyłączone słowniki, zestawy (presety) i przełącznik „zewnętrzny słownik” (na Androidzie: gdy włączony, a w telefonie nie ma aplikacji słownika, zaznaczone słowo nie pokazuje żadnej definicji). Same pliki słowników pobierzesz i roześlesz w zakładce „Słowniki”.",
		Default:     true,
		Entries:     keys(readerFile, "dicts_order", "dicts_disabled", "dict_presets", "external_dict_lookup"),
	},
	{
		ID: "gesty", Category: "czytanie", Name: "Gesty",
		Description: "Co robią stuknięcie w róg, przeciągnięcie i uszczypnięcie, w czytniku i w menedżerze plików.",
		Default:     true,
		Entries:     keys("settings/gestures.lua", "gesture_fm", "gesture_reader"),
	},
	{
		ID: "skroty", Category: "czytanie", Name: "Skróty klawiszowe",
		Description: "Przypisania klawiszy fizycznych (hotkeys).",
		Warning:     "Urządzenia mają różne klawiatury i przyciski, więc przypisanie z Kindle'a może nie mieć sensu na telefonie.",
		Entries:     []Entry{{File: "settings/hotkeys.lua", Prefix: pfx("")}},
	},
	{
		ID: "profile", Category: "czytanie", Name: "Profile",
		Description: "Zapisane profile (zestawy akcji uruchamiane jednym gestem) i ich autostart.",
		Default:     true,
		Entries: []Entry{
			{File: "settings/profiles.lua", Prefix: pfx("")},
			{File: readerFile, Key: "profiles_autoexec"},
		},
	},
	{
		ID: "listy", Category: "czytanie", Name: "Menedżer plików i listy",
		Description: "Sortowanie, filtr historii, ekran startowy, liczba pozycji na stronie w zakładkach i spisie treści.",
		Default:     true,
		Entries: keys(readerFile, "collate", "reverse_collate", "collate_mixed", "start_with",
			"history_filter", "bookmarks_items_per_page", "bookmarks_items_text_type",
			"toc_items_per_page", "inertial_scroll", "auto_save_settings_interval_minutes"),
	},
	{
		ID: "statystyki", Category: "czytanie", Name: "Opcje statystyk",
		Description: "Jak wygląda kalendarz i statystyki czytania (bez samego serwera synchronizacji, który jest w grupie „Serwer statystyk”).",
		Default:     true,
		Entries: keys(readerFile, "statistics.freeze_finished_books", "statistics.calendar_browse_future_months",
			"statistics.calendar_nb_book_spans", "statistics.calendar_show_histogram",
			"statistics.calendar_start_day_of_week"),
	},
	{
		ID: "konto_kosync", Category: "konta", Name: "Konto synchronizacji postępu (kosync)",
		Description: "Adres serwera postępu czytania, login i klucz. Dzięki temu nowe urządzenie od razu wie, na której stronie przerwano lekturę, bez wpisywania czegokolwiek.",
		Secret:      true, Default: true,
		Entries: keys("settings/kosync.lua", "settings.custom_server", "settings.username",
			"settings.userkey", "settings.auto_sync", "settings.sync_forward",
			"settings.sync_backward", "settings.checksum_method"),
	},
	{
		ID: "konto_wallabag", Category: "konta", Name: "Konto Wallabag",
		Description: "Adres serwera Wallabag, login, hasło i klucze API. Folder pobierania zostaje lokalny, bo na każdym urządzeniu jest inny.",
		Secret:      true, Default: true,
		Entries: keys("settings/wallabag.lua", "wallabag.server_url", "wallabag.client_id",
			"wallabag.client_secret", "wallabag.username", "wallabag.password",
			"wallabag.filter_tag", "wallabag.ignore_tags", "wallabag.auto_tags",
			"wallabag.articles_per_sync", "wallabag.is_delete_finished",
			"wallabag.is_delete_read", "wallabag.is_auto_delete", "wallabag.send_review_as_tags"),
	},
	{
		ID: "konta_chmura", Category: "konta", Name: "Konta w chmurze (Dropbox, WebDAV, FTP)",
		Description: "Lista kont z Menu → Chmura: adresy, loginy i tokeny. Z tych kont korzystają m.in. synchronizacja statystyk i słowniczka.",
		Secret:      true, Default: true,
		Entries: keys("settings/cloudstorage.lua", "cs_servers"),
	},
	{
		ID: "konto_opds", Category: "konta", Name: "Katalogi OPDS",
		Description: "Lista katalogów z Menu → OPDS (np. Calibre, Project Gutenberg): nazwa, adres i ewentualny login z hasłem. Pobrane pliki i kolejka synchronizacji (downloads, pending_syncs) oraz ustawienia wtyczki zostają na urządzeniu.",
		Warning:     "Domyślnie wyłączone: KOReader trzyma w tej samej liście także lokalne pola katalogu (folder synchronizacji sync_dir, znacznik last_download), więc po każdym pobraniu lista „zmienia się” i inne czytniki dostają prośbę o restart. Włączaj świadomie.",
		Secret:      true,
		Entries:     keys("settings/opds.lua", "servers"),
	},
	{
		ID: "konto_statystyki", Category: "konta", Name: "Synchronizacja statystyk i słowniczka",
		Description: "Na którym koncie w chmurze i w jakim folderze statystyki czytania i słowniczek (vocabulary builder) trzymają wspólną bazę.",
		Secret:      true, Default: true,
		Entries: keys(readerFile, "statistics.sync_server", "vocabulary_builder.server"),
	},
	{
		ID: "kopad", Category: "wtyczki", Name: "KOPad",
		Description: "Mapowanie przycisków gamepada dla wtyczki KOPad: która kontrolka pada pełni jaką rolę (osobno dla każdego znanego układu: Xbox, PlayStation, Nintendo, Valve) oraz co dana rola robi podczas czytania (np. RB otwiera menu zamiast przewracać stronę). Układ pada wybiera się na samym urządzeniu (menu → kopad → „Gamepad layout”), a włączenie KOPada też zostaje lokalne. Edytor jest w Ustawienia czytników → KOPad.",
		Entries:     keys(kopadFile, "padmap"),
	},
	{
		ID: "klawiatura", Category: "czytanie", Name: "Klawiatura ekranowa",
		Description: "Układ i styl etykiet klawiatury programowej (np. Colemak, litery/symbole).",
		Warning:     "Ma sens tylko między urządzeniami, na których i tak używasz tej samej klawiatury programowej.",
		Entries:     []Entry{{File: "settings/kokeyboard.lua", Prefix: pfx("")}},
	},
	{
		ID: "asystent", Category: "wtyczki", Name: "Asystent AI (assistant)",
		Description: "Preferencje wtyczki Assistant: dostawca i model AI, język pytań/odpowiedzi, czy dołączać słownik/Wikipedię, tryb strumieniowy.",
		Entries: keys("settings/assistant.lua", "auto_copy_asked_question", "dict_language",
			"dict_popup_show_dictionary", "dict_popup_show_wikipedia", "large_stream_dialog",
			"previous_config_ai_provider", "provider", "response_language",
			"stream_mode_auto_scroll", "use_stream_mode"),
	},
	{
		ID: "rosetta_ustawienia", Category: "wtyczki", Name: "Rosetta: ustawienia tłumaczenia",
		Description: "Preferencje wtyczki Rosetta (tłumaczenie na żywo): język źródłowy/docelowy, tryb formatowania, czcionka i rozmiar panelu tłumaczenia.",
		Entries: keys("settings/rosetta.lua", "auto_translate", "backend", "clear_cache_on_start",
			"font_override", "font_size", "font_size_percent", "formatting_mode",
			"line_spacing_override", "panel_height_ratio", "paragraph_indent_chars",
			"source_lang", "target_lang", "anchor_min_confidence"),
	},
	{
		ID: "rosetta_klucze", Category: "wtyczki", Name: "Rosetta: klucze API",
		Description: "Dostęp do backendu AI używanego przez Rosettę: adres API, model i klucz.",
		Warning:     "Klucz API to sekret. Włączaj tylko między urządzeniami, którym ufasz.",
		Secret:      true,
		Entries: keys("settings/rosetta.lua", "ai_api_key", "ai_base_url", "ai_max_tokens",
			"ai_model", "ai_temperature", "api_key"),
	},
	{
		ID: "vortpaf_ustawienia", Category: "wtyczki", Name: "Vortpaf: ustawienia słówek",
		Description: "Preferencje wtyczki Vortpaf (wyszukane słowa z glosą AI na marginesie, zasilające wspólną bazę słówek Vortuyo): język, na który AI tłumaczy znaczenia glos, język etykiet znaczeń to, czy przytrzymanie słowa od razu otwiera Vortpaf oraz włącznik wspólnego słowniczka między urządzeniami. Plik bazy i folder eksportu zostają na urządzeniu.",
		Entries:     keys(readerFile, "vortpaf_target_lang", "vortpaf_sense_lang", "vortpaf_hold_opens", "vortpaf_dictsync"),
	},
	{
		ID: "vortpaf_glosy", Category: "wtyczki", Name: "Vortpaf: wygląd glos",
		Description: "Gdzie i jak Vortpaf pokazuje glosy (Narzędzia → Vortpaf → Gloss display): na dole, na marginesie lewym lub prawym albo nad słowem, układ dolnego paska, zachowanie przy zbyt wąskim marginesie i dopisek „← lemat”, poszerzanie dolnego marginesu. Rozmiary i odstępy mają osobną grupę.",
		Default:     true,
		Entries: keys(readerFile, "vortpaf_gloss_place", "vortpaf_strip_layout",
			"vortpaf_narrow_fallback", "vortpaf_show_lemma", "vortpaf_widen_margin"),
	},
	{
		ID: "vortpaf_rozmiary", Category: "wtyczki", Name: "Vortpaf: rozmiary i odstępy glos",
		Description: "Rozmiar tekstu glosy, najdłuższa glosa (w wierszach) oraz odstępy: od brzegu ekranu, od tekstu książki, wypełnienie dolnego paska i liczbę glos, od której pasek numeruje wpisy (Narzędzia → Vortpaf → Gloss display → Size and margins).",
		Warning:     "Rozmiary i odstępy są w pikselach i punktach, więc zależą od wielkości i rozdzielczości ekranu. Włącz tylko między urządzeniami o podobnym ekranie.",
		Entries: keys(readerFile, "vortpaf_font_size", "vortpaf_max_lines", "vortpaf_edge_gap",
			"vortpaf_text_gap", "vortpaf_strip_pad", "vortpaf_numbers_from"),
	},
	{
		// Addresses (API, ingest) travel only together with keys: an address in an
		// explicit group would let one device redirect another's key to a foreign server.
		ID: "vortpaf_klucze", Category: "wtyczki", Name: "Vortpaf: klucz API i Vortuyo",
		Description: "Dostęp do modelu AI Vortpafa (adres API, model, klucz) oraz adres i token usługi vortuyo-ingest, do której każdy czytnik wysyła wyszukane słowa (wspólna baza Vortuyo).",
		Warning:     "Klucz API i token to sekrety. Włączaj tylko między urządzeniami, którym ufasz.",
		Secret:      true,
		Entries: keys(readerFile, "vortpaf_api_key", "vortpaf_base_url", "vortpaf_model",
			"vortpaf_ingest_url", "vortpaf_ingest_token"),
	},
}

// NeverSynced -- shown in the UI as "stays on the device", with a justification.
// Actual enforcement: DEVICE_KEYS in the plugin + absence of these keys in Catalog.
type NeverItem struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

var NeverSynced = []NeverItem{
	{"Rozdzielczość i obrót ekranu", "zależą od fizycznego ekranu urządzenia"},
	{"Podświetlenie i ciepło światła", "każdy czytnik ma inny panel, a nocny tryb ustawiasz pod miejsce, w którym czytasz"},
	{"Ścieżki (folder domowy, ostatni plik, folder pobierania)", "każdy system ma inny układ katalogów, więc przeniesiona ścieżka wskazywałaby w próżnię"},
	{"Wi-Fi i akcje sieciowe", "dotyczą sprzętu i sieci konkretnego urządzenia"},
	{"Identyfikator urządzenia", "musi być unikalny: dzięki niemu serwer postępu odróżnia Twoje czytniki"},
	{"Włączenie KOPada i układ pada na urządzeniu", "każde urządzenie ma inny pad, a włączony KOPad przejmuje klawisze czytnika; to ma zostać decyzją danego urządzenia (wspólne jest tylko mapowanie przycisków)"},
	{"Postęp czytania, zakreślenia, statystyki", "mają własne, wbudowane mechanizmy (kosync, statystyki); koligilo tylko je konfiguruje"},
}

func keys(file string, ks ...string) []Entry {
	out := make([]Entry, len(ks))
	for i, k := range ks {
		out[i] = Entry{File: file, Key: k}
	}
	return out
}

func groupByID(id string) *Group {
	for i := range Catalog {
		if Catalog[i].ID == id {
			return &Catalog[i]
		}
	}
	return nil
}

// Matches tells whether the value ID belongs to the entry.
func (e Entry) Matches(id string) bool {
	if e.Prefix != nil {
		f, k, ok := strings.Cut(id, "#")
		if !ok || f != e.File || !strings.HasPrefix(k, *e.Prefix) {
			return false
		}
		for _, x := range e.Except {
			if k == x {
				return false
			}
		}
		return true
	}
	return id == e.File+"|"+e.Key
}

// GroupOf returns the group the ID belongs to (or nil).
func GroupOf(id string) *Group {
	for i := range Catalog {
		for _, e := range Catalog[i].Entries {
			if e.Matches(id) {
				return &Catalog[i]
			}
		}
	}
	return nil
}

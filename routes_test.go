package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Building the routers panics on ServeMux pattern collisions - we catch that in a test,
// not only on the first panel start.
func TestRoutesBuild(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := (&Server{st: st}).Routes()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dk, err := NewDesktop(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	desk := dk.Routes()
	for _, c := range []struct {
		name string
		h    interface {
			ServeHTTP(http.ResponseWriter, *http.Request)
		}
		path string
		want int
	}{
		{"serwer: UI", srv, "/", 200},
		{"serwer: admin bez tokenu", srv, "/api/admin/state", 401},
		{"desktop: UI", desk, "/", 200},
		{"desktop: config", desk, "/api/local/config", 200},
		{"desktop: admin w trybie komputera — lokalnie", desk, "/api/admin/state", 200},
		{"desktop: urządzenia — admin to 404", dk.devMux, "/api/admin/state", 404},
		{"desktop: urządzenia — UI to 404", dk.devMux, "/", 404},
		{"desktop: urządzenia — ping", dk.devMux, "/api/v1/ping", 200},
	} {
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, httptest.NewRequest("GET", c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s: %s → %d, chcę %d", c.name, c.path, rec.Code, c.want)
		}
	}
}

// TASK-30: every group has a category from the Categories list, and every category has a group (the panel lays out a table with them).
func TestCatalogCategories(t *testing.T) {
	known := map[string]bool{}
	for _, c := range Categories {
		known[c.ID] = false
	}
	for _, g := range Catalog {
		if _, ok := known[g.Category]; !ok {
			t.Errorf("grupa %q ma nieznaną kategorię %q", g.ID, g.Category)
		}
		known[g.Category] = true
	}
	for id, used := range known {
		if !used {
			t.Errorf("kategoria %q nie ma żadnej grupy", id)
		}
	}
}

func TestCatalogMatches(t *testing.T) {
	cases := map[string]string{
		"settings.reader.lua#copt_line_spacing":          "", // TASK-96: line spacing has the "akapit" group (Key), old IDs migrated
		"settings.reader.lua|copt_line_spacing":          "akapit",
		"settings.reader.lua|copt_word_spacing":          "akapit",
		"settings.reader.lua#copt_font_gamma":            "wyglad",
		"settings.reader.lua|copt_sync_t_b_page_margins": "uklad",
		"settings.reader.lua#copt_sync_t_b_page_margins": "",
		"settings.reader.lua#copt_font_size":             "", // only as a Key in "uklad"
		"settings.reader.lua|copt_font_size":             "rozmiar",
		"settings.reader.lua|copt_visible_pages":         "kolumny", // TASK-96: columns separate from margins
		"settings.reader.lua#copt_visible_pages":         "",        // old ID (Prefix in "wyglad") - migrated in catalog_migrate.go
		"settings.reader.lua#copt_rotation_mode":         "",
		"settings/profiles.lua#Nocny v1.2":               "profile",
		"settings/wallabag.lua|wallabag.password":        "konto_wallabag",
		"settings/wallabag.lua|wallabag.directory":       "",
		"settings.reader.lua|device_id":                  "",
		"settings/kopad.lua|padmap":                      "kopad",
		"settings/kopad.lua|enabled":                     "", // the KOPad enable flag is local (PC-012)
		"settings/kopad.lua#enabled":                     "",
		"settings/kopad.lua#padmap":                      "", // padmap is a Key entry (|), not a Prefix (#)
		"settings/kopad.lua#anything":                    "",
		"settings/kopad_device.lua|padmap_layout":        "", // gamepad layout on this device - local
		"settings/kokeyboard.lua#label_order":            "klawiatura",
		"settings/assistant.lua|provider":                "asystent",
		"settings/rosetta.lua|font_size":                 "rosetta_ustawienia",
		"settings/rosetta.lua|ai_api_key":                "rosetta_klucze",
		"settings/opds.lua|servers":                      "konto_opds",
		"settings/opds.lua|downloads":                    "", // device state - outside the catalog
		"settings/opds.lua|pending_syncs":                "", // device queue - outside the catalog
		"settings/opds.lua|settings":                     "", // plugin settings (e.g. sync_dir) - local
		"settings/opds.lua#servers":                      "", // servers is a Key entry (|), not a Prefix (#)
		"settings/rosetta.lua|paraligilo_path":           "", // device path - deliberately outside the catalog
		"settings/rosetta.lua|book__x":                   "", // per-book keys - deliberately outside the catalog
		"settings.reader.lua|vortpaf_target_lang":        "vortpaf_ustawienia",
		"settings.reader.lua|vortpaf_api_key":            "vortpaf_klucze",
		"settings.reader.lua|vortpaf_ingest_token":       "vortpaf_klucze",
		"settings.reader.lua|vortpaf_base_url":           "vortpaf_klucze", // the address only together with the key
		"settings.reader.lua|vortpaf_ingest_url":         "vortpaf_klucze",
		"settings.reader.lua|vortpaf_sense_lang":         "vortpaf_ustawienia",
		"settings.reader.lua|vortpaf_hold_opens":         "vortpaf_ustawienia",
		"settings.reader.lua|vortpaf_gloss_place":        "vortpaf_glosy",
		"settings.reader.lua|vortpaf_strip_layout":       "vortpaf_glosy",
		"settings.reader.lua|vortpaf_narrow_fallback":    "vortpaf_glosy",
		"settings.reader.lua|vortpaf_show_lemma":         "vortpaf_glosy",
		"settings.reader.lua|vortpaf_font_size":          "vortpaf_rozmiary",
		"settings.reader.lua|vortpaf_max_lines":          "vortpaf_rozmiary",
		"settings.reader.lua|vortpaf_edge_gap":           "vortpaf_rozmiary",
		"settings.reader.lua|vortpaf_text_gap":           "vortpaf_rozmiary",
		"settings.reader.lua|vortpaf_strip_pad":          "vortpaf_rozmiary",
		"settings.reader.lua|vortpaf_dictsync":           "vortpaf_ustawienia",
		"settings.reader.lua|vortpaf_widen_margin":       "vortpaf_glosy",
		"settings.reader.lua|vortpaf_numbers_from":       "vortpaf_rozmiary",
		"settings.reader.lua|vortpaf_book_lang":          "", // book language - per document, not global
		"settings.reader.lua|vortpaf_db_path":            "", // device path - local
		"settings.reader.lua|vortpaf_export_dir":         "", // ditto
	}
	for id, want := range cases {
		got := ""
		if g := GroupOf(id); g != nil {
			got = g.ID
		}
		if got != want {
			t.Errorf("GroupOf(%q) = %q, chcę %q", id, got, want)
		}
	}
}

// deviceKeys - a copy of Sync.DEVICE_KEYS from plugin/koligilo.koplugin/sync.lua (without "*").
// Kept separately because Go does not parse Lua here - when changing the blacklist in sync.lua
// update this map too.
var deviceKeys = map[string]map[string]bool{
	"settings.reader.lua": {
		"device_id": true, "last_migration_date": true,
		"home_dir": true, "lastdir": true, "lastfile": true, "inbox_dir": true,
		"download_dir": true, "screenshot_dir": true, "screensaver_dir": true,
		"screensaver_image": true, "wikipedia_save_dir": true, "extra_plugin_paths": true,
		"cover_image_path": true, "cover_image_cache_path": true, "cover_image_fallback_path": true,
		"screen_dpi": true, "custom_screen_dpi": true, "dev_no_hw_dither": true,
		"dev_no_sw_dither": true, "closed_rotation_mode": true, "fm_rotation_mode": true,
		"lock_rotation": true, "copt_rotation_mode": true,
		"frontlight_intensity": true, "frontlight_warmth": true, "is_frontlight_on": true,
		"night_mode":         true,
		"wifi_enable_action": true, "wifi_disable_action": true, "wifi_was_on": true,
		"auto_restore_wifi": true, "auto_disable_wifi": true,
		"kindle_hall_effect_sensor_enabled": true, "system_fonts": true,
		"screensaver_cycle_index": true, "httpinspector": true, "SSH_port": true,
		// TASK-68.1
		"SSH_autostart": true, "SSH_allow_no_password": true, "SSH_key_only_auth": true,
		"SSH_force_kill_clients": true, "ota_server": true, "ota_channel": true,
		"http_proxy": true, "http_proxy_enabled": true, "terminal_shell": true,
		"calibre_wireless": true, "calibre_wireless_url": true,
		"plugins_disabled": true, "plugins_disable_external": true,
	},
	"settings/wallabag.lua": {"wallabag.directory": true, "wallabag.access_token": true, "wallabag.token_expiry": true},
}

// TASK-4 AC2: no Key entry in the Catalog may be a device key from the
// plugin blacklist (Sync.DEVICE_KEYS in sync.lua).
func TestCatalogExcludesDeviceKeys(t *testing.T) {
	for _, g := range Catalog {
		for _, e := range g.Entries {
			if e.Key == "" {
				continue // Prefix entries are checked separately below
			}
			if bad, ok := deviceKeys[e.File]; ok && bad[e.Key] {
				t.Errorf("grupa %q: Key %q w pliku %q jest na czarnej liście DEVICE_KEYS", g.ID, e.Key, e.File)
			}
		}
	}
	// settings/koligilo.lua is entirely on the blacklist (["*"] = true) -
	// no catalog group should touch it at all.
	for _, g := range Catalog {
		for _, e := range g.Entries {
			if e.File == "settings/koligilo.lua" {
				t.Errorf("grupa %q: settings/koligilo.lua jest w całości zastrzeżony dla urządzenia", g.ID)
			}
		}
	}
}

func TestPluginZip(t *testing.T) {
	st, _, _ := OpenStore(t.TempDir())
	rec := httptest.NewRecorder()
	(&Server{st: st}).Routes().ServeHTTP(rec, httptest.NewRequest("GET", "/koligilo.koplugin.zip", nil))
	b := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if rec.Code != 200 || err != nil {
		t.Fatalf("zip: %d %v", rec.Code, err)
	}
	want := map[string]bool{"koligilo.koplugin/main.lua": false, "koligilo.koplugin/sync.lua": false, "koligilo.koplugin/_meta.lua": false}
	for _, f := range zr.File {
		if _, ok := want[f.Name]; ok {
			want[f.Name] = true
		}
	}
	for n, ok := range want {
		if !ok {
			t.Errorf("brak %s w zipie", n)
		}
	}
}

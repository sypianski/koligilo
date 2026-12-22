package main

import (
	"fmt"
	"sort"
	"strings"
)

// Gamepad button mapping for the KOPad plugin (TASK-25, TASK-26, TASK-27;
// decisions PC-010, PC-011, PC-012, PC-014). The only shared value of the file
// settings/kopad.lua is `padmap`:
//
//	padmap = {
//	    version = 1,
//	    layouts = { <layout> = { <control> = "<role>" } },   -- physical button -> role
//	    actions = { <role> = "<action>" },                   -- role -> action while reading
//	    quick = { <set> = { <direction> = "<action>" } },    -- wheel under the right stick
//	}
//
// `actions` (PC-014) is optional and additive in version 1: it applies to a role, not to a
// control, so it is shared by all layouts, and an old kopad plugin
// simply ignores it.
//
// `quick` (PC-021, kopad TASK-26) is also optional and additive: a quick-action
// wheel under the right stick, two sets -- `reading` (reading, EPUB and PDF) and `files`
// (file browser). A set present in the value REPLACES the built-in one entirely:
// a direction it does not list is empty. `x_modifier` cannot be in the wheel, and
// `files` accepts only actions that work without an open book.
//
// The vocabulary (layouts, physical controls, roles, actions) is a contract with the kopad plugin
// (padmap.lua in ~/projekti/koreader-kopad) and with the panel (web/padmap.js) --
// a change requires a change in all three places; consistency with the panel
// is guarded by TestPadmapVocabularyMatchesPanel. The plugin only warns and skips
// what it does not understand; the server is stricter and will not accept such a value,
// so that the panel does not save something the readers would silently ignore.

// padmapID -- the value ID (a Key entry in the kopad group).
const padmapID = kopadFile + "|padmap"

const padmapVersion = 1

// Order as in the interface (valve last -- added in TASK-26).
var padmapLayouts = []string{"xbox", "playstation", "nintendo", "valve"}

// Physical controls: SDL3 positions (the same on every pad).
var padmapControls = []string{
	"south", "east", "west", "north", "back", "start",
	"lshoulder", "rshoulder", "ltrigger", "rtrigger",
}

// kopad roles (Xbox labels).
var padmapRoles = []string{"a", "b", "x", "y", "select", "start", "lb", "rb", "lt", "rt"}

// Role actions while reading (PC-014), in the order of the interface. The meaning of each
// is described by padmap.lua (ACTION_ORDER) on the plugin side.
var padmapActions = []string{
	"next_page", "prev_page", "pages_forward_10", "pages_back_10", "next_chapter",
	"prev_chapter", "first_page", "last_page", "back_location", "forward_location",
	"goto_page", "skim", "top_menu", "footer_menu", "config_menu", "toc", "bookmarks",
	"toggle_bookmark", "next_bookmark", "prev_bookmark", "book_map", "page_browser",
	"fulltext_search", "book_status", "book_info", "reading_progress", "history",
	"file_browser", "last_book", "favorites", "collections", "sentence_select",
	"highlights", "word_walk", "crosshair", "dict_lookup", "font_bigger", "font_smaller",
	"zoom_in", "zoom_out", "zoom_fit_width", "zoom_fit_page", "night_mode", "rotate", "full_refresh", "frontlight_toggle", "frontlight_up",
	"frontlight_down", "screenshot", "cheat_sheet", "x_modifier", "none",
}

// What each role does while reading without an override (padmap.lua DEFAULT_ACTIONS).
// No B: there is no action identifier; since kopad TASK-11 B returns to the previous
// location (like back_location). Start = config_menu since kopad TASK-13 (earlier footer_menu).
var padmapDefaultActions = map[string]string{
	"a": "sentence_select", "x": "x_modifier", "y": "highlights",
	"lb": "prev_page", "rb": "next_page", "lt": "prev_page", "rt": "next_page",
	"select": "top_menu", "start": "config_menu",
}

// Quick-action wheel (PC-021): stick directions clockwise from the
// top, sets and actions allowed in the file browser (padmap.lua: QUICK_*).
var padmapQuickDirs = []string{"up", "up_right", "right", "down_right", "down", "down_left", "left", "up_left"}
var padmapQuickSets = []string{"reading", "files"}
var padmapQuickFilesActions = []string{
	"history", "favorites", "collections", "last_book", "top_menu", "file_browser",
	"night_mode", "rotate", "full_refresh", "frontlight_toggle", "frontlight_up", "frontlight_down",
	"screenshot", "cheat_sheet",
}

func inList(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func quotedList(list []string) string {
	q := make([]string, len(list))
	for i, x := range list {
		q[i] = quoteLua(x)
	}
	return strings.Join(q, ", ")
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// validatePadmap checks the literal of the `padmap` value: a table with text
// keys, version == 1 (a number), optional layouts with entries only
// for known layouts, and in them control -> role from the vocabulary, and optional
// actions: role -> action from the vocabulary (PC-014). The error is a readable message
// in Polish.
func validatePadmap(lit string) error {
	v, err := decodeLua(lit)
	if err != nil {
		return fmt.Errorf("to nie jest literał Lua: %v", err)
	}
	top, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("padmap musi być tabelą z kluczami tekstowymi")
	}
	for _, k := range sortedKeys(top) {
		if k != "version" && k != "layouts" && k != "actions" && k != "quick" {
			return fmt.Errorf("nieznany klucz %s (dozwolone: \"version\", \"layouts\", \"actions\", \"quick\")", quoteLua(k))
		}
	}
	ver, ok := top["version"].(float64)
	if !ok || ver != padmapVersion {
		return fmt.Errorf("version musi być liczbą %d (kopad ignoruje całość przy innej wersji)", padmapVersion)
	}
	if raw, has := top["layouts"]; has {
		if err := validatePadmapLayouts(raw); err != nil {
			return err
		}
	}
	if raw, has := top["actions"]; has {
		if err := validatePadmapActions(raw); err != nil {
			return err
		}
	}
	if raw, has := top["quick"]; has {
		return validatePadmapQuick(raw)
	}
	return nil
}

func validatePadmapLayouts(raw any) error {
	layouts, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("layouts musi być tabelą z kluczami tekstowymi")
	}
	for _, name := range sortedKeys(layouts) {
		if !inList(padmapLayouts, name) {
			return fmt.Errorf("nieznany układ %s (dozwolone: %s)", quoteLua(name), quotedList(padmapLayouts))
		}
		ov, ok := layouts[name].(map[string]any)
		if !ok {
			return fmt.Errorf("układ %s musi być tabelą z kluczami tekstowymi", quoteLua(name))
		}
		for _, ctl := range sortedKeys(ov) {
			if !inList(padmapControls, ctl) {
				return fmt.Errorf("nieznana kontrolka %s w układzie %s (dozwolone: %s)",
					quoteLua(ctl), quoteLua(name), quotedList(padmapControls))
			}
			role, ok := ov[ctl].(string)
			if !ok {
				return fmt.Errorf("rola dla %s w układzie %s musi być napisem (jednym z: %s)",
					quoteLua(ctl), quoteLua(name), quotedList(padmapRoles))
			}
			if !inList(padmapRoles, role) {
				return fmt.Errorf("nieznana rola %s dla %s w układzie %s (dozwolone: %s)",
					quoteLua(role), quoteLua(ctl), quoteLua(name), quotedList(padmapRoles))
			}
		}
	}
	return nil
}

// validatePadmapActions: a role -> action table, both from the vocabulary. An empty table is
// valid (the panel does not save it, but there is no reason to reject it).
func validatePadmapActions(raw any) error {
	actions, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("actions musi być tabelą z kluczami tekstowymi")
	}
	for _, role := range sortedKeys(actions) {
		if !inList(padmapRoles, role) {
			return fmt.Errorf("nieznana rola %s w actions (dozwolone: %s)", quoteLua(role), quotedList(padmapRoles))
		}
		act, ok := actions[role].(string)
		if !ok {
			return fmt.Errorf("akcja dla roli %s musi być napisem (jednym z: %s)", quoteLua(role), quotedList(padmapActions))
		}
		if !inList(padmapActions, act) {
			return fmt.Errorf("nieznana akcja %s dla roli %s (dozwolone: %s)", quoteLua(act), quoteLua(role), quotedList(padmapActions))
		}
	}
	return nil
}

// validatePadmapQuick: set -> direction -> action (PC-021). An empty set is
// valid (a wheel without actions); "none" = an empty direction.
func validatePadmapQuick(raw any) error {
	quick, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("quick musi być tabelą z kluczami tekstowymi")
	}
	for _, set := range sortedKeys(quick) {
		if !inList(padmapQuickSets, set) {
			return fmt.Errorf("nieznany zestaw %s w quick (dozwolone: %s)", quoteLua(set), quotedList(padmapQuickSets))
		}
		dirs, ok := quick[set].(map[string]any)
		if !ok {
			return fmt.Errorf("zestaw %s w quick musi być tabelą z kluczami tekstowymi", quoteLua(set))
		}
		for _, d := range sortedKeys(dirs) {
			if !inList(padmapQuickDirs, d) {
				return fmt.Errorf("nieznany kierunek %s w quick.%s (dozwolone: %s)", quoteLua(d), set, quotedList(padmapQuickDirs))
			}
			act, ok := dirs[d].(string)
			if !ok || !inList(padmapActions, act) {
				return fmt.Errorf("nieznana akcja %s dla kierunku %s w quick.%s", quoteLua(fmt.Sprint(dirs[d])), quoteLua(d), set)
			}
			if act == "x_modifier" {
				return fmt.Errorf("akcja \"x_modifier\" nie może być w kole szybkich akcji (quick.%s.%s)", set, d)
			}
			if set == "files" && act != "none" && !inList(padmapQuickFilesActions, act) {
				return fmt.Errorf("akcja %s nie działa w przeglądarce plików (quick.files.%s; dozwolone: %s)",
					quoteLua(act), d, quotedList(padmapQuickFilesActions))
			}
		}
	}
	return nil
}

// validateValue: semantics of values whose format the server knows (so far
// only padmap). Called after decodeLua, when saving from the panel.
func validateValue(id, lit string) error {
	if id == padmapID {
		return validatePadmap(lit)
	}
	return nil
}

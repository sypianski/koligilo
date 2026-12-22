package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestLangOf(t *testing.T) {
	cases := []struct {
		name string
		hdr  map[string]string
		want string
	}{
		{"brak nagłówków", nil, "pl"},
		{"X-Koligilo-Lang en", map[string]string{"X-Koligilo-Lang": "en"}, "en"},
		{"X-Koligilo-Lang EN-US", map[string]string{"X-Koligilo-Lang": "EN-us"}, "en"},
		{"X-Koligilo-Lang pl", map[string]string{"X-Koligilo-Lang": "pl"}, "pl"},
		{"nagłówek wygrywa z Accept-Language", map[string]string{"X-Koligilo-Lang": "pl", "Accept-Language": "en-US,en;q=0.9"}, "pl"},
		{"Accept-Language en bez nagłówka jest ignorowane", map[string]string{"Accept-Language": "en-US,en;q=0.9"}, "pl"},
		{"nagłówek en wygrywa z Accept-Language pl", map[string]string{"X-Koligilo-Lang": "en", "Accept-Language": "pl"}, "en"},
		{"Accept-Language pl", map[string]string{"Accept-Language": "pl,en;q=0.5"}, "pl"},
		{"Accept-Language inny", map[string]string{"Accept-Language": "de"}, "pl"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/api/admin/state", nil)
		for k, v := range c.hdr {
			r.Header.Set(k, v)
		}
		if got := langOf(r); got != c.want {
			t.Errorf("%s: langOf = %q, chcę %q", c.name, got, c.want)
		}
	}
}

func TestTr(t *testing.T) {
	cases := []struct{ lang, in, want string }{
		// fixed key
		{"en", "brak wartości", "No value"},
		// pattern with verbs
		{"en", "niepoprawna wartość foo|bar: zły znak", "Invalid value for foo|bar: zły znak"},
		{"en", "niepoprawny literał Lua dla a|b: x: y", "Invalid Lua literal for a|b: x: y"},
		{"en", "Serwer odpowiedział HTTP 404 — to nie wygląda na serwer synchronizacji postępu.", "The server responded with HTTP 404 — this does not look like a reading progress sync server."},
		{"en", "Port musi być 1–65535", "Port must be between 1 and 65535"},
		{"en", "nieznane ID spoza katalogu: abc", "Unknown ID outside the catalog: abc"},
		// the captured value is translated too
		{"en", "najpierw zapisz konto kosync", "Save the kosync account first"},
		// an unknown message stays
		{"en", "coś zupełnie innego 123", "coś zupełnie innego 123"},
		{"en", "", ""},
		// Polish and other languages: unchanged
		{"pl", "brak wartości", "brak wartości"},
		{"pl", "niepoprawna wartość x: y", "niepoprawna wartość x: y"},
		{"de", "brak wartości", "brak wartości"},
	}
	for _, c := range cases {
		if got := tr(c.lang, c.in); got != c.want {
			t.Errorf("tr(%q, %q) = %q, chcę %q", c.lang, c.in, got, c.want)
		}
	}
	if got := trScripts("en", "łacina, cyrylica, IPA"); got != "Latin, Cyrillic, IPA" {
		t.Errorf("trScripts = %q", got)
	}
	if got := trScripts("pl", "łacina, cyrylica"); got != "łacina, cyrylica" {
		t.Errorf("trScripts(pl) = %q", got)
	}
}

func TestWriteJSONTranslatesOnlyErrorAndMessage(t *testing.T) {
	payload := map[string]any{
		"error":   "brak wartości",
		"message": "zły JSON",
		"name":    "brak wartości", // user data: we do not touch it
		"label":   "zły JSON",
		"big":     int64(9007199254740993), // must not go through float64
		"html":    "<b>&</b>",
		"list":    []any{map[string]any{"error": "pusta nazwa", "id": "pusta nazwa"}},
		"ok":      false,
	}
	rec := httptest.NewRecorder()
	writeJSON(&langWriter{ResponseWriter: rec, lang: "en"}, 409, payload)
	if rec.Code != 409 {
		t.Fatalf("kod %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "9007199254740993") {
		t.Errorf("liczba zmieniona przy tłumaczeniu: %s", body)
	}
	if !strings.Contains(body, "<b>&</b>") {
		t.Errorf("HTML nie powinien być escapowany: %s", body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["error"] != "No value" || got["message"] != "Invalid JSON" {
		t.Errorf("error/message nieprzetłumaczone: %v", got)
	}
	if got["name"] != "brak wartości" || got["label"] != "zły JSON" {
		t.Errorf("name/label nie wolno tłumaczyć: %v", got)
	}
	inner := got["list"].([]any)[0].(map[string]any)
	if inner["error"] != "The name is empty" || inner["id"] != "pusta nazwa" {
		t.Errorf("zagnieżdżony obiekt: %v", inner)
	}
}

func TestWriteJSONPolishUnchanged(t *testing.T) {
	payload := map[string]any{"error": "brak wartości", "message": "zły JSON", "html": "<b>"}
	var want bytes.Buffer
	json.NewEncoder(&want).Encode(payload)

	plain := httptest.NewRecorder()
	writeJSON(plain, 400, payload)
	if !bytes.Equal(plain.Body.Bytes(), want.Bytes()) {
		t.Errorf("bez nakładki: %q != %q", plain.Body.String(), want.String())
	}
	pl := httptest.NewRecorder()
	writeJSON(&langWriter{ResponseWriter: pl, lang: "pl"}, 400, payload)
	if !bytes.Equal(pl.Body.Bytes(), want.Bytes()) {
		t.Errorf("lang=pl: %q != %q", pl.Body.String(), want.String())
	}
}

func TestWithLangMiddleware(t *testing.T) {
	mux := http.NewServeMux()
	h := func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 404, map[string]string{"error": "brak wartości"})
	}
	mux.HandleFunc("/api/admin/x", h)
	mux.HandleFunc("/api/v1/x", h)
	srv := withLang(mux)
	get := func(path, lang string) string {
		r := httptest.NewRequest("GET", path, nil)
		if lang != "" {
			r.Header.Set(langHeader, lang)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		return rec.Body.String()
	}
	if b := get("/api/admin/x", "en"); !strings.Contains(b, "No value") {
		t.Errorf("admin en: %s", b)
	}
	if b := get("/api/admin/x", ""); !strings.Contains(b, "brak wartości") {
		t.Errorf("admin bez nagłówka: %s", b)
	}
	if b := get("/api/admin/x", "pl"); !strings.Contains(b, "brak wartości") {
		t.Errorf("admin pl: %s", b)
	}
	if b := get("/api/v1/x", "en"); !strings.Contains(b, "brak wartości") {
		t.Errorf("API czytników nie jest tłumaczone: %s", b)
	}
}

func TestLocalizedCatalogChangesOnlyTexts(t *testing.T) {
	before, err := json.Marshal(Catalog)
	if err != nil {
		t.Fatal(err)
	}
	beforeCats, _ := json.Marshal(Categories)

	en := localizedCatalog("en")
	if len(en) != len(Catalog) {
		t.Fatalf("długość %d != %d", len(en), len(Catalog))
	}
	changed := false
	for i := range Catalog {
		g, c := en[i], Catalog[i]
		if g.Name != c.Name || g.Description != c.Description || g.Warning != c.Warning {
			changed = true
		}
		// apart from the texts the group must be identical (ID, category, Entries, flags)
		g.Name, g.Description, g.Warning = c.Name, c.Description, c.Warning
		if !reflect.DeepEqual(g, c) {
			t.Errorf("grupa %s: zmieniło się coś poza Name/Description/Warning", c.ID)
		}
	}
	if !changed {
		t.Error("żaden tekst grupy nie został przetłumaczony")
	}
	if g := groupByID("wyglad"); g == nil || localizedCatalog("en")[0].ID != "wyglad" || localizedCatalog("en")[0].Name != "Text appearance" {
		t.Errorf("grupa wyglad: %+v", localizedCatalog("en")[0])
	}

	enCats := localizedCategories("en")
	for i := range Categories {
		if enCats[i].ID != Categories[i].ID {
			t.Errorf("kategoria %d: ID zmienione", i)
		}
	}
	if enCats[0].Name != "Text and screen appearance" {
		t.Errorf("kategoria: %q", enCats[0].Name)
	}

	// global Catalog/Categories without mutation
	after, _ := json.Marshal(Catalog)
	afterCats, _ := json.Marshal(Categories)
	if !bytes.Equal(before, after) || !bytes.Equal(beforeCats, afterCats) {
		t.Error("localizedCatalog zmutował globalny Catalog/Categories")
	}
	// in Polish the copy equals the original
	if !reflect.DeepEqual(localizedCatalog("pl"), Catalog) {
		t.Error("localizedCatalog(pl) różni się od Catalog")
	}
}

func TestEnCatalogSanity(t *testing.T) {
	for pl, en := range enCatalog {
		if strings.TrimSpace(en) == "" {
			t.Errorf("pusta wartość dla %q", pl)
		}
		if en == pl {
			t.Errorf("wartość równa kluczowi: %q", pl)
		}
		if a, b := len(fmtVerb.FindAllString(pl, -1)), len(fmtVerb.FindAllString(en, -1)); a != b {
			t.Errorf("różna liczba czasowników fmt (%d vs %d): %q", a, b, pl)
		}
	}
	// every key with verbs has its pattern
	withVerbs := 0
	for pl := range enCatalog {
		if fmtVerb.MatchString(pl) {
			withVerbs++
		}
	}
	if got := len(patterns()); got != withVerbs {
		t.Errorf("wzorców %d, kluczy z czasownikami %d", got, withVerbs)
	}
}

// Orphan test: a catalog key whose Polish text no longer exists in the code
// will never work - a sign that the Polish string was changed and the catalog stayed.
func TestEnCatalogHasNoOrphans(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "i18n_en.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	all := src.String()
	for pl := range enCatalog {
		// The message may be assembled (`"...: " + x`), so we look for the longest constant part of the key.
		best := ""
		for _, part := range fmtVerb.Split(pl, -1) {
			if len(part) > len(best) {
				best = part
			}
		}
		q := strconv.Quote(best)
		q = q[1 : len(q)-1]
		if !strings.Contains(all, q) && !strings.Contains(all, best) {
			t.Errorf("klucz-sierota (brak w kodzie): %q", pl)
		}
	}
}

// Own strings that sound the same in English (a program name) - the only
// exception to the rule "every catalog text has an English counterpart different from the Polish one".
var sameInEnglish = map[string]bool{"KOPad": true}

// translated says whether the text has an English translation (or is exempt as a proper name).
func translated(pl string) bool {
	if sameInEnglish[pl] {
		return true
	}
	en := tr("en", pl)
	return en != "" && en != pl
}

// Completeness of the group catalog: every group and category has translated texts,
// and a new group added to catalog.go without an entry in enCatalog breaks this test.
func TestCatalogFullyTranslated(t *testing.T) {
	for _, g := range Catalog {
		if !translated(g.Name) {
			t.Errorf("grupa %s: brak tłumaczenia Name %q", g.ID, g.Name)
		}
		if !translated(g.Description) {
			t.Errorf("grupa %s: brak tłumaczenia Description %q", g.ID, g.Description)
		}
		if g.Warning != "" && !translated(g.Warning) {
			t.Errorf("grupa %s: brak tłumaczenia Warning %q", g.ID, g.Warning)
		}
	}
	for _, c := range Categories {
		if !translated(c.Name) {
			t.Errorf("kategoria %s: brak tłumaczenia Name %q", c.ID, c.Name)
		}
	}
	// translated texts contain no Polish letters (a safeguard against leaving the original)
	pl := "ąćęłńóśźżĄĆĘŁŃÓŚŹŻ"
	for _, g := range localizedCatalog("en") {
		for _, s := range []string{g.Name, g.Description, g.Warning} {
			if strings.ContainsAny(s, pl) {
				t.Errorf("grupa %s: po angielsku zostały polskie litery: %q", g.ID, s)
			}
		}
	}
	for _, c := range localizedCategories("en") {
		if strings.ContainsAny(c.Name, pl) {
			t.Errorf("kategoria %s: po angielsku zostały polskie litery: %q", c.ID, c.Name)
		}
	}
}

// Completeness of the font catalog (fontcatalog_data.go is generated, so
// the translations live in enCatalog, and a new family without an entry breaks the test).
func TestFontCatalogFullyTranslated(t *testing.T) {
	pl := "ąćęłńóśźżĄĆĘŁŃÓŚŹŻ"
	for _, f := range fontCatalog {
		if !translated(f.Description) {
			t.Errorf("rodzina %s: brak tłumaczenia opisu %q", f.ID, f.Description)
		}
		if strings.ContainsAny(tr("en", f.Description), pl) {
			t.Errorf("rodzina %s: po angielsku zostały polskie litery w opisie", f.ID)
		}
		for _, part := range strings.Split(f.Scripts, ", ") {
			if part != "IPA" && !translated(part) {
				t.Errorf("rodzina %s: brak tłumaczenia pisma %q", f.ID, part)
			}
		}
		if got := trScripts("en", f.Scripts); strings.ContainsAny(got, pl) {
			t.Errorf("rodzina %s: pisma po angielsku %q zawierają polskie litery", f.ID, got)
		}
	}
}

// Catalog values must not contain Polish letters (a Polish fragment left in a translation).
func TestEnCatalogValuesAreEnglish(t *testing.T) {
	for pl, en := range enCatalog {
		if strings.ContainsAny(en, "ąćęłńóśźżĄĆĘŁŃÓŚŹŻ") {
			t.Errorf("tłumaczenie %q zawiera polskie litery: %q", pl, en)
		}
	}
}

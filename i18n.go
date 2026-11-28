package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Tłumaczenie napisów, które serwer oddaje panelowi (TASK-67.4).
//
// Polski tekst jest KLUCZEM (tak samo jak w wtyczce: plugin/…/i18n.lua).
// Katalog angielski (enCatalog w i18n_en.go) mapuje polski napis na angielski;
// brak wpisu = zwracany jest polski oryginał. Kod serwera nadal pisze po
// polsku, a tłumaczenie dzieje się w dwóch miejscach:
//   - writeJSON: wartości pod kluczami "error" i "message" odpowiedzi,
//   - localizedCatalog/localizedCategories: Name/Description/Warning grup.
//
// Język wynika WYŁĄCZNIE z nagłówka X-Koligilo-Lang ("en…" daje angielski;
// inna wartość albo brak nagłówka — polski). Accept-Language jest ignorowany:
// polski panel nie wysyła nagłówka, a przeglądarka en-* nie może mu zmienić języka. API czytników (/api/v1/*) nie jest tłumaczone.

// langHeader to nagłówek, którym panel mówi, w jakim języku chce komunikaty.
const langHeader = "X-Koligilo-Lang"

// langOf zwraca "en" albo "pl" dla żądania.
func langOf(r *http.Request) string {
	if h := strings.ToLower(strings.TrimSpace(r.Header.Get(langHeader))); h != "" {
		if strings.HasPrefix(h, "en") {
			return "en"
		}
		return "pl"
	}
	return "pl"
}

// langWriter niesie język żądania do writeJSON. Powstaje wyłącznie dla języka
// innego niż polski (po polsku odpowiedzi idą bez żadnej nakładki).
type langWriter struct {
	http.ResponseWriter
	lang string
}

// Unwrap pozwala http.ResponseController (m.in. ReverseProxy) dojść do prawdziwego zapisu.
func (w *langWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *langWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// withLang owija handler: dla żądań panelu (/api/*, poza /api/v1/* czytników)
// w języku angielskim podstawia nakładkę langWriter. Owija się jedno miejsce —
// newHTTPServer — więc obejmuje też odpowiedzi guard() i proxy „Mój serwer”.
func withLang(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/api/v1/") && langOf(r) == "en" {
			w = &langWriter{ResponseWriter: w, lang: "en"}
		}
		h.ServeHTTP(w, r)
	})
}

// fmtVerb: czasowniki fmt w kluczach katalogu (polskie formaty z kodu).
var fmtVerb = regexp.MustCompile(`%[sdvqw]`)

type trPattern struct {
	re *regexp.Regexp
	en string
	n  int // liczba czasowników (przechwyconych wartości)
}

var (
	patOnce sync.Once
	patList []trPattern
)

// patterns buduje (raz) wzorce z kluczy katalogu zawierających czasowniki fmt:
// stałe części klucza są dosłowne, czasowniki łapią dowolny tekst.
// Dłuższe klucze idą pierwsze, żeby bardziej szczegółowy wzorzec wygrywał.
func patterns() []trPattern {
	patOnce.Do(func() {
		keys := make([]string, 0, len(enCatalog))
		for pl := range enCatalog {
			if fmtVerb.MatchString(pl) {
				keys = append(keys, pl)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			if len(keys[i]) != len(keys[j]) {
				return len(keys[i]) > len(keys[j])
			}
			return keys[i] < keys[j]
		})
		for _, pl := range keys {
			en := enCatalog[pl]
			n := len(fmtVerb.FindAllString(pl, -1))
			if len(fmtVerb.FindAllString(en, -1)) != n {
				continue // szablon angielski musi mieć tyle samo czasowników
			}
			if strings.TrimSpace(fmtVerb.ReplaceAllString(pl, "")) == "" {
				continue // sam czasownik złapałby wszystko
			}
			parts := fmtVerb.Split(pl, -1)
			for i := range parts {
				parts[i] = regexp.QuoteMeta(parts[i])
			}
			re, err := regexp.Compile("(?s)^" + strings.Join(parts, "(.+?)") + "$")
			if err != nil {
				continue
			}
			patList = append(patList, trPattern{re: re, en: en, n: n})
		}
	})
	return patList
}

// tr tłumaczy polski napis na język lang. Dla "pl" (i każdego innego niż "en"),
// pustego napisu albo napisu spoza katalogu zwraca go bez zmian.
func tr(lang, pl string) string {
	if lang != "en" || pl == "" {
		return pl
	}
	if en, ok := enCatalog[pl]; ok {
		return en
	}
	for _, p := range patterns() {
		m := p.re.FindStringSubmatch(pl)
		if m == nil {
			continue
		}
		i := 0
		return fmtVerb.ReplaceAllStringFunc(p.en, func(string) string {
			// przechwycona wartość też bywa znanym komunikatem (np. %w z błędem w środku)
			v := tr(lang, m[1+i])
			i++
			return v
		})
	}
	return pl
}

// trScripts tłumaczy listę pism z katalogu czcionek („łacina, cyrylica”) element po elemencie.
func trScripts(lang, s string) string {
	if lang != "en" {
		return s
	}
	parts := strings.Split(s, ", ")
	for i, p := range parts {
		parts[i] = tr(lang, p)
	}
	return strings.Join(parts, ", ")
}

// trTree: tylko wartości tekstowe pod kluczami error i message są komunikatami
// serwera; pod innymi (name, label, preview…) bywają dane użytkownika.
func trTree(n any, lang string) any {
	switch t := n.(type) {
	case map[string]any:
		for k, v := range t {
			if s, ok := v.(string); ok && (k == "error" || k == "message") {
				t[k] = tr(lang, s)
			} else {
				t[k] = trTree(v, lang)
			}
		}
		return t
	case []any:
		for i := range t {
			t[i] = trTree(t[i], lang)
		}
		return t
	}
	return n
}

// translateJSON serializuje v, tłumaczy pola error/message i serializuje ponownie
// (bez escapowania HTML; liczby przechodzą bez zmian dzięki UseNumber).
func translateJSON(v any, lang string) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var tree any
	if err := dec.Decode(&tree); err != nil {
		return nil, err
	}
	tree = trTree(tree, lang)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(tree); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// localizedCatalog zwraca KOPIĘ katalogu grup z przetłumaczonymi tekstami
// (Name, Description, Warning). ID, kategoria, wpisy i flagi zostają bez zmian,
// a globalny Catalog nie jest mutowany. Do walidacji i synchronizacji służy
// nadal oryginalny Catalog.
func localizedCatalog(lang string) []Group {
	out := make([]Group, len(Catalog))
	for i, g := range Catalog { // g to kopia; Entries tylko współdzielone (nie zmieniamy ich)
		g.Name = tr(lang, g.Name)
		g.Description = tr(lang, g.Description)
		g.Warning = tr(lang, g.Warning)
		out[i] = g
	}
	return out
}

// localizedNever: lista „zostaje na urządzeniu” (TASK-73: do tej pory tylko po polsku także w panelu EN).
func localizedNever(lang string) []NeverItem {
	out := make([]NeverItem, len(NeverSynced))
	for i, n := range NeverSynced {
		out[i] = NeverItem{Name: tr(lang, n.Name), Reason: tr(lang, n.Reason)}
	}
	return out
}

// localizedCategories: jak localizedCatalog, dla nazw kategorii.
func localizedCategories(lang string) []Category {
	out := make([]Category, len(Categories))
	for i, c := range Categories {
		c.Name = tr(lang, c.Name)
		out[i] = c
	}
	return out
}

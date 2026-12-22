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

// Translation of strings the server returns to the panel (TASK-67.4).
//
// The Polish text is the KEY (same as in the plugin: plugin/.../i18n.lua).
// The English catalog (enCatalog in i18n_en.go) maps a Polish string to English;
// no entry = the Polish original is returned. Server code still writes in
// Polish, and translation happens in two places:
//   - writeJSON: values under the "error" and "message" keys of the response,
//   - localizedCatalog/localizedCategories: Name/Description/Warning of the catalog groups.
//
// The language comes SOLELY from the X-Koligilo-Lang header ("en..." gives English;
// any other value or no header -- Polish). Accept-Language is ignored:
// the Polish panel sends no header, and an en-* browser cannot change its language. The reader API (/api/v1/*) is not translated.

// langHeader is the header by which the panel says which language it wants messages in.
const langHeader = "X-Koligilo-Lang"

// langOf returns "en" or "pl" for a request.
func langOf(r *http.Request) string {
	if h := strings.ToLower(strings.TrimSpace(r.Header.Get(langHeader))); h != "" {
		if strings.HasPrefix(h, "en") {
			return "en"
		}
		return "pl"
	}
	return "pl"
}

// langWriter carries the request language to writeJSON. It is created only for a language
// other than Polish (in Polish, responses go without any wrapper).
type langWriter struct {
	http.ResponseWriter
	lang string
}

// Unwrap lets http.ResponseController (incl. ReverseProxy) reach the real writer.
func (w *langWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *langWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// withLang wraps a handler: for panel requests (/api/*, except the readers' /api/v1/*)
// in English it substitutes the langWriter wrapper. It is wrapped in one place --
// newHTTPServer -- so it also covers guard() responses and the "Mój serwer" ("My server") proxy.
func withLang(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/api/v1/") && langOf(r) == "en" {
			w = &langWriter{ResponseWriter: w, lang: "en"}
		}
		h.ServeHTTP(w, r)
	})
}

// fmtVerb: fmt verbs in catalog keys (Polish formats from the code).
var fmtVerb = regexp.MustCompile(`%[sdvqw]`)

type trPattern struct {
	re *regexp.Regexp
	en string
	n  int // number of verbs (captured values)
}

var (
	patOnce sync.Once
	patList []trPattern
)

// patterns builds (once) patterns from catalog keys containing fmt verbs:
// the constant parts of a key are literal, the verbs match any text.
// Longer keys go first, so that a more specific pattern wins.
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
				continue // the English template must have the same number of verbs
			}
			if strings.TrimSpace(fmtVerb.ReplaceAllString(pl, "")) == "" {
				continue // a lone verb would match everything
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

// tr translates a Polish string into the language lang. For "pl" (and anything other than "en"),
// an empty string, or a string outside the catalog it returns the string unchanged.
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
			// the captured value may itself be a known message (e.g. %w with an error inside)
			v := tr(lang, m[1+i])
			i++
			return v
		})
	}
	return pl
}

// trScripts translates the list of scripts from the font catalog ("łacina, cyrylica") element by element.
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

// trTree: only text values under the error and message keys are server
// messages; under others (name, label, preview...) there may be user data.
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

// translateJSON serializes v, translates the error/message fields and serializes again
// (without HTML escaping; numbers pass unchanged thanks to UseNumber).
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

// localizedCatalog returns a COPY of the group catalog with translated texts
// (Name, Description, Warning). ID, category, entries and flags stay unchanged,
// and the global Catalog is not mutated. The original Catalog is still
// used for validation and synchronization.
func localizedCatalog(lang string) []Group {
	out := make([]Group, len(Catalog))
	for i, g := range Catalog { // g is a copy; Entries are only shared (we do not change them)
		g.Name = tr(lang, g.Name)
		g.Description = tr(lang, g.Description)
		g.Warning = tr(lang, g.Warning)
		out[i] = g
	}
	return out
}

// localizedNever: the "stays on the device" list (TASK-73: until now only in Polish, also in the EN panel).
func localizedNever(lang string) []NeverItem {
	out := make([]NeverItem, len(NeverSynced))
	for i, n := range NeverSynced {
		out[i] = NeverItem{Name: tr(lang, n.Name), Reason: tr(lang, n.Reason)}
	}
	return out
}

// localizedCategories: like localizedCatalog, for category names.
func localizedCategories(lang string) []Category {
	out := make([]Category, len(Categories))
	for i, c := range Categories {
		c.Name = tr(lang, c.Name)
		out[i] = c
	}
	return out
}

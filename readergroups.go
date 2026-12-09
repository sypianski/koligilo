package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Grupy czytników (TASK-90): urządzenia o podobnym ekranie dostają własny zestaw wartości
// wybranych grup katalogu (np. marginesów i rozmiaru czcionki), reszta ustawień zostaje
// wspólna dla wszystkich. Nie mylić z grupami KATALOGU (Group w catalog.go = „co synchronizować”).
//
// Model: State.Values to przestrzeń wspólna. Grupa czytników ma własną przestrzeń
// ReaderGroup.Values, ale tylko dla grup katalogu z ReaderGroup.Scoped; wartość z innej
// grupy katalogu zawsze leży w przestrzeni wspólnej. Czytnik bez grupy (albo z grupą,
// której już nie ma) widzi wyłącznie przestrzeń wspólną, więc wtyczka nie zna żadnych zmian:
// dostaje po prostu inny zestaw `values`/`deleted`. „Co synchronizować” (Device.Groups)
// działa jak dotąd, niezależnie od grupy czytników.

type ReaderGroup struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	// Scoped: ID grup katalogu, których wartości ta grupa ma osobne. Zawsze same
	// grupy z readerGroupScopable, w kolejności katalogu.
	Scoped []string          `json:"scoped"`
	Values map[string]*Value `json:"values,omitempty"`
}

const (
	maxReaderGroups    = 20
	readerGroupNameMax = 40
)

var readerGroupIDRe = regexp.MustCompile(`^[0-9a-f]{8}$`)

// readerGroupScopable: grupy z danymi logowania i konta zostają wspólne — panel zapisuje
// je przez osobne trasy (accounts.go), które znają tylko przestrzeń wspólną.
func readerGroupScopable(g *Group) bool {
	return g != nil && !g.Secret && g.Category != "konta"
}

// defaultReaderScope: nowa grupa dostaje osobny „wygląd” (czcionka, marginesy, stopka),
// bo to różni czytniki o różnych ekranach; resztę użytkownik dopisuje sam.
func defaultReaderScope() []string {
	out := []string{}
	for i := range Catalog {
		if g := &Catalog[i]; g.Category == "wyglad" && readerGroupScopable(g) {
			out = append(out, g.ID)
		}
	}
	return out
}

// normScope zostawia same istniejące, dozwolone grupy katalogu, bez powtórzeń,
// w kolejności katalogu. Nieznane albo zabronione ID to błąd (nie ciche pominięcie).
func normScope(in []string) ([]string, error) {
	want := map[string]bool{}
	for _, id := range in {
		g := groupByID(id)
		if g == nil {
			return nil, fmt.Errorf("nieznana grupa ustawień: %s", id)
		}
		if !readerGroupScopable(g) {
			return nil, fmt.Errorf("grupa „%s” zawiera konta albo dane logowania i zostaje wspólna dla wszystkich czytników", g.Name)
		}
		want[id] = true
	}
	out := []string{}
	for i := range Catalog {
		if want[Catalog[i].ID] {
			out = append(out, Catalog[i].ID)
		}
	}
	return out, nil
}

func (g *ReaderGroup) scopes(catalogGroup string) bool {
	for _, s := range g.Scoped {
		if s == catalogGroup {
			return true
		}
	}
	return false
}

// spaceLocked wybiera przestrzeń wartości dla ID u czytnika z grupą rg ("" = bez grupy).
// Wołać pod zamkiem. Zwraca mapę, do której wolno pisać (grupowa jest tworzona leniwie).
func (st *Store) spaceLocked(rg, id string) map[string]*Value {
	if g := st.S.ReaderGroups[rg]; g != nil {
		if cg := GroupOf(id); cg != nil && g.scopes(cg.ID) {
			if g.Values == nil {
				g.Values = map[string]*Value{}
			}
			return g.Values
		}
	}
	return st.S.Values
}

// ownsLocked: czy ID leży w przestrzeni grupy rg (a nie we wspólnej).
func (st *Store) ownsLocked(rg, id string) bool {
	g := st.S.ReaderGroups[rg]
	if g == nil {
		return false
	}
	cg := GroupOf(id)
	return cg != nil && g.scopes(cg.ID)
}

// seedLocked kopiuje aktualne wartości wspólne grupy katalogu cg do przestrzeni grupy
// czytników (tylko te, których tam jeszcze nie ma; nagrobków nie kopiujemy). Dzięki temu
// rozdzielenie ustawień niczego nie zmienia czytnikom, dopóki ktoś nie zmieni wartości
// w jednej z grup.
func (st *Store) seedLocked(g *ReaderGroup, cg string) {
	for id, v := range st.S.Values {
		if v == nil || v.V == nil {
			continue
		}
		if c := GroupOf(id); c == nil || c.ID != cg {
			continue
		}
		if g.Values == nil {
			g.Values = map[string]*Value{}
		}
		if _, ok := g.Values[id]; !ok {
			cp := *v
			g.Values[id] = &cp
		}
	}
}

func cleanReaderGroupName(name string) (string, error) {
	name = strings.TrimSpace(clip(strings.Join(strings.Fields(name), " "), readerGroupNameMax))
	if name == "" {
		return "", errors.New("podaj nazwę grupy")
	}
	return name, nil
}

// CreateReaderGroup zakłada grupę; scoped == nil → defaultReaderScope().
func (st *Store) CreateReaderGroup(name string, scoped []string) (*ReaderGroup, error) {
	name, err := cleanReaderGroupName(name)
	if err != nil {
		return nil, err
	}
	if scoped == nil {
		scoped = defaultReaderScope()
	}
	scoped, err = normScope(scoped)
	if err != nil {
		return nil, err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.S.ReaderGroups) >= maxReaderGroups {
		return nil, errors.New("za dużo grup czytników")
	}
	for _, o := range st.S.ReaderGroups {
		if strings.EqualFold(o.Name, name) {
			return nil, errors.New("grupa o takiej nazwie już istnieje")
		}
	}
	g := &ReaderGroup{ID: randHex(4), Name: name, Created: time.Now(), Scoped: scoped}
	for _, cg := range scoped {
		st.seedLocked(g, cg)
	}
	st.S.ReaderGroups[g.ID] = g
	if err := st.saveLocked(); err != nil {
		delete(st.S.ReaderGroups, g.ID)
		return nil, err
	}
	cp := *g
	return &cp, nil
}

// UpdateReaderGroup zmienia nazwę (name != "") i/albo zestaw osobnych grup katalogu
// (scoped != nil). Dodanie grupy katalogu do zestawu kopiuje do niej bieżące wartości
// wspólne; zdjęcie jej z zestawu odkłada wartości grupy w uśpieniu (wracają po ponownym
// dodaniu), a czytniki grupy zaczynają widzieć wartości wspólne.
func (st *Store) UpdateReaderGroup(id, name string, scoped []string) error {
	if name != "" {
		var err error
		if name, err = cleanReaderGroupName(name); err != nil {
			return err
		}
	}
	if scoped != nil {
		var err error
		if scoped, err = normScope(scoped); err != nil {
			return err
		}
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	g := st.S.ReaderGroups[id]
	if g == nil {
		return errors.New("nieznana grupa czytników")
	}
	old := *g
	oldVals := map[string]*Value{}
	for k, v := range g.Values {
		oldVals[k] = v
	}
	if name != "" {
		for _, o := range st.S.ReaderGroups {
			if o.ID != id && strings.EqualFold(o.Name, name) {
				return errors.New("grupa o takiej nazwie już istnieje")
			}
		}
		g.Name = name
	}
	if scoped != nil {
		g.Scoped = scoped
		for _, cg := range scoped {
			if !old.scopes(cg) {
				st.seedLocked(g, cg)
			}
		}
	}
	if err := st.saveLocked(); err != nil {
		g.Name, g.Scoped, g.Values = old.Name, old.Scoped, oldVals
		return err
	}
	return nil
}

// DeleteReaderGroup usuwa grupę razem z jej wartościami; jej czytniki wracają do wartości wspólnych.
// Zwraca liczbę czytników, które w niej były.
func (st *Store) DeleteReaderGroup(id string) (int, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	g := st.S.ReaderGroups[id]
	if g == nil {
		return 0, errors.New("nieznana grupa czytników")
	}
	delete(st.S.ReaderGroups, id)
	var members []*Device
	for _, d := range st.S.Devices {
		if d.ReaderGroup == id {
			d.ReaderGroup = ""
			members = append(members, d)
		}
	}
	if err := st.saveLocked(); err != nil {
		st.S.ReaderGroups[id] = g
		for _, d := range members {
			d.ReaderGroup = id
		}
		return 0, err
	}
	return len(members), nil
}

// SetDeviceReaderGroup przypisuje czytnik do grupy ("" = bez grupy).
func (st *Store) SetDeviceReaderGroup(devID, group string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	d := st.S.Devices[devID]
	if d == nil {
		return errors.New("nieznane urządzenie")
	}
	if group != "" && st.S.ReaderGroups[group] == nil {
		return errors.New("nieznana grupa czytników")
	}
	if d.ReaderGroup == group {
		return nil
	}
	prev := d.ReaderGroup
	d.ReaderGroup = group
	if err := st.saveLocked(); err != nil {
		d.ReaderGroup = prev
		return err
	}
	return nil
}

// readerGroupOfLocked: ID grupy czytnika po zweryfikowaniu, że grupa istnieje (wołać pod zamkiem).
func (st *Store) readerGroupOfLocked(d *Device) string {
	if d.ReaderGroup != "" && st.S.ReaderGroups[d.ReaderGroup] != nil {
		return d.ReaderGroup
	}
	return ""
}

// validReaderGroup: czy ID z panelu wskazuje istniejącą grupę ("" = przestrzeń wspólna).
func (st *Store) validReaderGroup(id string) bool {
	if id == "" {
		return true
	}
	if !readerGroupIDRe.MatchString(id) {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.S.ReaderGroups[id] != nil
}

// fillReaderGroups: po wczytaniu stanu (state.json albo archiwum przenosin) — mapy, nagłówki
// i wskazania na nieistniejące grupy. Dane z archiwum są niezaufane, więc Scoped przechodzi
// przez te same reguły co zapis z panelu.
func fillReaderGroups(s *State) {
	if s.ReaderGroups == nil {
		s.ReaderGroups = map[string]*ReaderGroup{}
	}
	for id, g := range s.ReaderGroups {
		if g == nil || g.ID != id || !readerGroupIDRe.MatchString(id) {
			delete(s.ReaderGroups, id)
			continue
		}
		g.Name = clip(strings.TrimSpace(g.Name), readerGroupNameMax)
		if g.Name == "" {
			g.Name = id
		}
		if g.Scoped = normScopeLoose(g.Scoped); g.Scoped == nil {
			g.Scoped = []string{}
		}
		for vid, v := range g.Values {
			if v == nil {
				delete(g.Values, vid)
			}
		}
	}
	for _, d := range s.Devices {
		if d.ReaderGroup != "" && s.ReaderGroups[d.ReaderGroup] == nil {
			d.ReaderGroup = ""
		}
	}
}

// normScopeLoose: jak normScope, ale pomija złe ID zamiast zgłaszać błąd.
func normScopeLoose(in []string) []string {
	ok := []string{}
	for _, id := range in {
		if readerGroupScopable(groupByID(id)) {
			ok = append(ok, id)
		}
	}
	out, _ := normScope(ok) // po filtrze błąd nie zachodzi
	return out
}

// --- panel ---

type readerGroupView struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Scoped  []string    `json:"scoped"`
	Devices []string    `json:"devices"` // ID czytników w grupie
	Values  []valueView `json:"values"`  // widok „jak widzi to czytnik z tej grupy”: osobne + wspólne
}

// effectiveViewLocked: lista wartości widoczna dla czytnika z grupą rg ("" = wspólne).
func (s *Server) effectiveViewLocked(rg string) []valueView {
	vals := []valueView{}
	add := func(id string, v *Value) {
		g := GroupOf(id)
		vv := valueView{ID: id, T: v.T, Deleted: v.V == nil}
		if g != nil {
			vv.Group = g.ID
		}
		if d := s.st.S.Devices[v.Dev]; d != nil {
			vv.From = d.Name
		} else if v.Dev == PanelDev {
			vv.From = "panel"
		}
		if v.V != nil {
			if g != nil && g.Secret {
				vv.Preview = "•••••• (ukryte — dane logowania)"
			} else {
				vv.Preview = clip(*v.V, 400)
			}
		}
		vals = append(vals, vv)
	}
	for id, v := range s.st.S.Values {
		if !s.st.ownsLocked(rg, id) {
			add(id, v)
		}
	}
	if g := s.st.S.ReaderGroups[rg]; g != nil {
		for id, v := range g.Values {
			if s.st.ownsLocked(rg, id) {
				add(id, v)
			}
		}
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i].ID < vals[j].ID })
	return vals
}

func (s *Server) readerGroupViewsLocked() []readerGroupView {
	out := []readerGroupView{}
	for _, g := range s.st.S.ReaderGroups {
		v := readerGroupView{ID: g.ID, Name: g.Name, Scoped: append([]string{}, g.Scoped...), Devices: []string{}}
		for _, d := range s.st.S.Devices {
			if d.ReaderGroup == g.ID {
				v.Devices = append(v.Devices, d.ID)
			}
		}
		sort.Strings(v.Devices)
		v.Values = s.effectiveViewLocked(g.ID)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := s.st.S.ReaderGroups[out[i].ID], s.st.S.ReaderGroups[out[j].ID]
		if !a.Created.Equal(b.Created) {
			return a.Created.Before(b.Created)
		}
		return a.ID < b.ID
	})
	return out
}

func (s *Server) readerGroupRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/admin/reader-groups", s.admin(s.adminReaderGroupCreate))
	m.HandleFunc("POST /api/admin/reader-groups/{id}", s.admin(s.adminReaderGroupUpdate))
	m.HandleFunc("DELETE /api/admin/reader-groups/{id}", s.admin(s.adminReaderGroupDelete))
	m.HandleFunc("POST /api/admin/devices/{id}/reader-group", s.admin(s.adminDeviceReaderGroup))
}

func (s *Server) adminReaderGroupCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string   `json:"name"`
		Scoped []string `json:"scoped"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	g, err := s.st.CreateReaderGroup(in.Name, in.Scoped)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"group": map[string]any{"id": g.ID, "name": g.Name, "scoped": g.Scoped}})
}

func (s *Server) adminReaderGroupUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string   `json:"name"`
		Scoped []string `json:"scoped"` // brak pola = bez zmian; [] = żadna grupa katalogu nie jest osobna
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.st.UpdateReaderGroup(r.PathValue("id"), in.Name, in.Scoped); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) adminReaderGroupDelete(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.DeleteReaderGroup(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]int{"released": n})
}

func (s *Server) adminDeviceReaderGroup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Group string `json:"group"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.st.SetDeviceReaderGroup(r.PathValue("id"), in.Group); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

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

// Reader groups (TASK-90): devices with a similar screen get their own set of values for
// selected catalog groups (e.g. margins and font size), while the rest of the settings stays
// shared by all. Not to be confused with catalog GROUPS (Group in catalog.go = "what to sync").
//
// Model: State.Values is the shared space. A reader group has its own space
// ReaderGroup.Values, but only for catalog groups in ReaderGroup.Scoped; a value from another
// catalog group always lives in the shared space. A reader without a group (or with a group
// that no longer exists) sees only the shared space, so the plugin knows nothing about changes:
// it simply receives a different set of `values`/`deleted`. "Co synchronizować" (what to sync, Device.Groups)
// works as before, independently of the reader group.

type ReaderGroup struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	// Scoped: IDs of catalog groups whose values this group keeps separately. Always only
	// groups from readerGroupScopable, in catalog order.
	Scoped []string          `json:"scoped"`
	Values map[string]*Value `json:"values,omitempty"`
}

const (
	maxReaderGroups    = 20
	readerGroupNameMax = 40
)

var readerGroupIDRe = regexp.MustCompile(`^[0-9a-f]{8}$`)

// readerGroupScopable: groups with credentials and accounts stay shared -- the panel saves
// them through separate routes (accounts.go), which know only the shared space.
func readerGroupScopable(g *Group) bool {
	return g != nil && !g.Secret && g.Category != "konta"
}

// defaultReaderScope: a new group gets a separate "wyglad" (appearance: font, margins, footer),
// because that is what differs between readers with different screens; the user adds the rest.
func defaultReaderScope() []string {
	out := []string{}
	for i := range Catalog {
		if g := &Catalog[i]; g.Category == "wyglad" && readerGroupScopable(g) {
			out = append(out, g.ID)
		}
	}
	return out
}

// normScope keeps only existing, allowed catalog groups, without repeats,
// in catalog order. An unknown or forbidden ID is an error (not a silent skip).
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

// spaceLocked picks the value space for an ID on a reader with group rg ("" = no group).
// Call under the lock. Returns a map that may be written to (the group one is created lazily).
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

// ownsLocked: whether the ID lives in the space of group rg (and not in the shared one).
func (st *Store) ownsLocked(rg, id string) bool {
	g := st.S.ReaderGroups[rg]
	if g == nil {
		return false
	}
	cg := GroupOf(id)
	return cg != nil && g.scopes(cg.ID)
}

// seedLocked copies the current shared values of catalog group cg into the space of the reader
// group (only those not yet there; tombstones are not copied). Thanks to this,
// splitting the settings changes nothing for readers until someone changes a value
// in one of the groups.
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

// CreateReaderGroup creates a group; scoped == nil -> defaultReaderScope().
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

// UpdateReaderGroup changes the name (name != "") and/or the set of separate catalog groups
// (scoped != nil). Adding a catalog group to the set copies the current shared values into it;
// removing it from the set puts the group's values to sleep (they return after it is
// added again), and the group's readers start to see the shared values.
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

// DeleteReaderGroup deletes the group together with its values; its readers return to the shared values.
// Returns the number of readers that were in it.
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

// SetDeviceReaderGroup assigns a reader to a group ("" = no group).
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

// readerGroupOfLocked: the reader's group ID after verifying that the group exists (call under the lock).
func (st *Store) readerGroupOfLocked(d *Device) string {
	if d.ReaderGroup != "" && st.S.ReaderGroups[d.ReaderGroup] != nil {
		return d.ReaderGroup
	}
	return ""
}

// validReaderGroup: whether an ID from the panel points to an existing group ("" = shared space).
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

// fillReaderGroups: after loading the state (state.json or the migration archive) -- maps, headers
// and references to nonexistent groups. Data from the archive is untrusted, so Scoped goes
// through the same rules as a write from the panel.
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

// normScopeLoose: like normScope, but skips bad IDs instead of reporting an error.
func normScopeLoose(in []string) []string {
	ok := []string{}
	for _, id := range in {
		if readerGroupScopable(groupByID(id)) {
			ok = append(ok, id)
		}
	}
	out, _ := normScope(ok) // after the filter no error occurs
	return out
}

// --- panel ---

type readerGroupView struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Scoped  []string    `json:"scoped"`
	Devices []string    `json:"devices"` // IDs of readers in the group
	Values  []valueView `json:"values"`  // view "as the reader from this group sees it": separate + shared
}

// effectiveViewLocked: list of values visible to a reader with group rg ("" = shared).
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
		Scoped []string `json:"scoped"` // absent field = no change; [] = no catalog group is separate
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

package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TASK-90: reader groups - separate values of selected catalog groups, the rest shared.

var (
	rgSizeID  = readerFile + "|copt_t_page_margin" // catalog group "uklad" = margins (separate in the default group)
	rgStyleID = "settings/gestures.lua|gesture_fm" // catalog group "gesty" (outside the default scope)
	rgLineID  = readerFile + "|copt_line_spacing"
)

func rgDevice(t *testing.T, hh *harness, name string) *Device {
	t.Helper()
	d, _, err := hh.s.st.Provision(name, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := hh.s.st.SetGroup(d.ID, "uklad", true); err != nil {
		t.Fatal(err)
	}
	return d
}

func strp(s string) *string { return &s }

func TestReaderGroupSeparatesScopedValuesOnly(t *testing.T) {
	hh := newHarness(t)
	small, big, loose := rgDevice(t, hh, "mały"), rgDevice(t, hh, "tablet"), rgDevice(t, hh, "luzem")
	st := hh.s.st
	if err := st.SetFromPanel(map[string]*string{rgSizeID: strp("20"), rgStyleID: strp("{}")}); err != nil {
		t.Fatal(err)
	}
	g1, err := st.CreateReaderGroup("Małe", nil)
	if err != nil {
		t.Fatal(err)
	}
	g2, err := st.CreateReaderGroup("Duże", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g1.Scoped, defaultReaderScope()) || !contains(mustJSON(g1.Scoped), "uklad") || contains(mustJSON(g1.Scoped), "gesty") {
		t.Fatalf("domyślny zakres: %v", g1.Scoped)
	}
	st.SetDeviceReaderGroup(small.ID, g1.ID)
	st.SetDeviceReaderGroup(big.ID, g2.ID)

	// Splitting changes nothing for readers: the groups got a copy of the shared values.
	for _, d := range []*Device{small, big, loose} {
		if got := st.Snapshot(d)[rgSizeID]; got == nil || *got != "20" {
			t.Fatalf("%s zaraz po rozdzieleniu widzi %v, chcę 20", d.Name, got)
		}
	}

	// A reader from the group changes the margin: only members of that group see it.
	if _, err := st.Apply(small, map[string]*string{rgSizeID: strp("14"), rgStyleID: strp("{x=1}")}, 0, ""); err != nil {
		t.Fatal(err)
	}
	if got := *st.Snapshot(small)[rgSizeID]; got != "14" {
		t.Errorf("mały: %s", got)
	}
	if got := *st.Snapshot(big)[rgSizeID]; got != "20" {
		t.Errorf("duży powinien zostać przy 20, ma %s", got)
	}
	if got := *st.Snapshot(loose)[rgSizeID]; got != "20" {
		t.Errorf("czytnik bez grupy powinien zostać przy 20, ma %s", got)
	}
	// A setting outside the group scope is shared by everyone.
	for _, d := range []*Device{big, loose} {
		if got := *st.Snapshot(d)[rgStyleID]; got != "{x=1}" {
			t.Errorf("%s: wspólne style = %s, chcę {x=1}", d.Name, got)
		}
	}
	if v := st.S.Values[rgSizeID]; v == nil || *v.V != "20" {
		t.Errorf("zapis czytnika z grupy nie może ruszać wartości wspólnej: %v", v)
	}
}

func TestReaderGroupPanelWritesFromGroupView(t *testing.T) {
	hh := newHarness(t)
	d := rgDevice(t, hh, "mały")
	st := hh.s.st
	g, _ := st.CreateReaderGroup("Małe", nil)
	st.SetDeviceReaderGroup(d.ID, g.ID)

	c, out := hh.call("POST", "/api/admin/values", map[string]any{"group": g.ID, "set": map[string]string{rgSizeID: "16", rgStyleID: "{}"}})
	if c != 200 {
		t.Fatalf("zapis: %d %v", c, out)
	}
	if hh.val(rgSizeID) != "<brak>" {
		t.Error("wartość osobna grupy nie może trafić do wspólnych")
	}
	if *st.GetIn(g.ID, rgSizeID) != "16" || hh.val(rgStyleID) != "{}" {
		t.Error("osobna → grupa, spoza zakresu → wspólna")
	}
	if got := st.Snapshot(d); *got[rgSizeID] != "16" || *got[rgStyleID] != "{}" {
		t.Errorf("czytnik widzi %v", got)
	}
	// Full value from the group's point of view.
	c, out = hh.call("GET", "/api/admin/values/"+rgSizeID+"?group="+g.ID, nil)
	if c != 200 || out["value"] != "16" {
		t.Errorf("odczyt grupy: %d %v", c, out)
	}
	if c, _ = hh.call("GET", "/api/admin/values/"+rgSizeID, nil); c != 404 {
		t.Errorf("odczyt wspólny: %d, chcę 404", c)
	}
	// Deletion in a group = a tombstone only in the group.
	if c, _ = hh.call("POST", "/api/admin/values", map[string]any{"group": g.ID, "delete": []string{rgSizeID}}); c != 200 {
		t.Fatal(c)
	}
	if v, ok := st.Snapshot(d)[rgSizeID]; !ok || v != nil {
		t.Errorf("czytnik grupy ma dostać nagrobek, mam %v %v", v, ok)
	}
	// Unknown group.
	if c, _ = hh.call("POST", "/api/admin/values", map[string]any{"group": "deadbeef", "set": map[string]string{rgSizeID: "1"}}); c != 400 {
		t.Errorf("nieznana grupa: %d, chcę 400", c)
	}
	if c, _ = hh.call("POST", "/api/admin/values", map[string]any{"group": "../x", "set": map[string]string{rgSizeID: "1"}}); c != 400 {
		t.Errorf("zły ID grupy: %d, chcę 400", c)
	}
}

func TestReaderGroupScopeRules(t *testing.T) {
	hh := newHarness(t)
	st := hh.s.st
	for _, bad := range [][]string{{"konto_kosync"}, {"konto_wallabag"}, {"rosetta_klucze"}, {"nie_ma_takiej"}} {
		if _, err := st.CreateReaderGroup("X", bad); err == nil {
			t.Errorf("zakres %v powinien być odrzucony", bad)
		}
	}
	if len(st.S.ReaderGroups) != 0 {
		t.Fatal("odrzucone grupy nie mogą zostać")
	}
	if _, err := st.CreateReaderGroup("  ", nil); err == nil {
		t.Error("pusta nazwa")
	}
	g, err := st.CreateReaderGroup("A", []string{"uklad", "gesty", "uklad"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g.Scoped, []string{"uklad", "gesty"}) {
		t.Errorf("zakres bez powtórzeń, w kolejności katalogu: %v", g.Scoped)
	}
	if _, err := st.CreateReaderGroup("a", nil); err == nil {
		t.Error("nazwy mają być unikalne bez względu na wielkość liter")
	}
	for i := 0; len(st.S.ReaderGroups) < maxReaderGroups; i++ {
		st.CreateReaderGroup(string(rune('B'+i))+"x", nil)
	}
	if _, err := st.CreateReaderGroup("Za dużo", nil); err == nil {
		t.Error("limit grup")
	}
	// Accounts stay shared also when saving from the group view.
	d, _, _ := st.Provision("d", "", "", "")
	st.SetDeviceReaderGroup(d.ID, g.ID)
	if c, out := hh.call("POST", "/api/admin/values", map[string]any{"group": g.ID, "set": map[string]string{kosyncFile + "username": `"u"`}}); c != 200 {
		t.Fatal(c, out)
	}
	if hh.val(kosyncFile+"username") != `"u"` || st.S.ReaderGroups[g.ID].Values[kosyncFile+"username"] != nil {
		t.Error("konto powinno trafić do wspólnych")
	}
}

func TestReaderGroupRescopeSeedsAndKeepsDormant(t *testing.T) {
	hh := newHarness(t)
	st := hh.s.st
	d := rgDevice(t, hh, "d")
	g, _ := st.CreateReaderGroup("G", []string{"uklad"})
	st.SetDeviceReaderGroup(d.ID, g.ID)
	st.SetFromPanel(map[string]*string{rgLineID: strp("1.2")})
	if _, ok := st.Snapshot(d)[rgLineID]; !ok || *st.Snapshot(d)[rgLineID] != "1.2" {
		t.Fatal("wyglad jest wspólny, czytnik grupy ma go widzieć")
	}
	// Adding "akapit" to the scope copies the current shared values.
	if err := st.UpdateReaderGroup(g.ID, "", []string{"akapit", "uklad"}); err != nil {
		t.Fatal(err)
	}
	if v := st.S.ReaderGroups[g.ID].Values[rgLineID]; v == nil || *v.V != "1.2" {
		t.Fatalf("seed: %v", v)
	}
	st.Apply(d, map[string]*string{rgLineID: strp("1.5")}, 0, "")
	if *st.S.Values[rgLineID].V != "1.2" {
		t.Error("wspólna wartość nie może się zmienić")
	}
	// Removal from the scope: the reader returns to shared, the group value sleeps.
	st.UpdateReaderGroup(g.ID, "", []string{"uklad"})
	if got := *st.Snapshot(d)[rgLineID]; got != "1.2" {
		t.Errorf("po zdjęciu z zakresu = %s, chcę wspólną 1.2", got)
	}
	st.UpdateReaderGroup(g.ID, "Nowa nazwa", []string{"akapit", "uklad"})
	if got := *st.Snapshot(d)[rgLineID]; got != "1.5" {
		t.Errorf("po ponownym dodaniu = %s, chcę 1.5 z uśpienia", got)
	}
	if st.S.ReaderGroups[g.ID].Name != "Nowa nazwa" {
		t.Error("nazwa")
	}
}

func TestReaderGroupDeleteAndForget(t *testing.T) {
	hh := newHarness(t)
	st := hh.s.st
	d := rgDevice(t, hh, "d")
	st.SetFromPanel(map[string]*string{rgSizeID: strp("20")})
	g, _ := st.CreateReaderGroup("G", nil)
	st.SetDeviceReaderGroup(d.ID, g.ID)
	st.Apply(d, map[string]*string{rgSizeID: strp("12")}, 0, "")
	c, out := hh.call("DELETE", "/api/admin/reader-groups/"+g.ID, nil)
	if c != 200 || out["released"] != float64(1) {
		t.Fatalf("usunięcie: %d %v", c, out)
	}
	if st.S.Devices[d.ID].ReaderGroup != "" {
		t.Error("czytnik powinien wrócić do wspólnych")
	}
	if got := *st.Snapshot(d)[rgSizeID]; got != "20" {
		t.Errorf("po usunięciu grupy czytnik widzi %s, chcę wspólne 20", got)
	}
	if c, _ = hh.call("DELETE", "/api/admin/reader-groups/"+g.ID, nil); c != 400 {
		t.Errorf("drugie usunięcie: %d", c)
	}
	if err := st.SetDeviceReaderGroup(d.ID, "deadbeef"); err == nil {
		t.Error("przypisanie do nieistniejącej grupy")
	}
}

func TestReaderGroupHTTPAndState(t *testing.T) {
	hh := newHarness(t)
	st := hh.s.st
	d := rgDevice(t, hh, "d")
	c, out := hh.call("POST", "/api/admin/reader-groups", map[string]any{"name": "Czytniki 6\""})
	if c != 200 {
		t.Fatalf("create: %d %v", c, out)
	}
	id := out["group"].(map[string]any)["id"].(string)
	if c, out = hh.call("POST", "/api/admin/devices/"+d.ID+"/reader-group", map[string]string{"group": id}); c != 200 {
		t.Fatalf("przypisanie: %d %v", c, out)
	}
	if c, _ = hh.call("POST", "/api/admin/reader-groups/"+id, map[string]any{"name": "Małe", "scoped": []string{"uklad", "konto_kosync"}}); c != 400 {
		t.Errorf("zakres z kontem: %d, chcę 400", c)
	}
	if c, _ = hh.call("POST", "/api/admin/reader-groups/"+id, map[string]any{"name": "Małe"}); c != 200 {
		t.Fatalf("zmiana nazwy: %d", c)
	}
	if got := st.S.ReaderGroups[id]; got.Name != "Małe" || !reflect.DeepEqual(got.Scoped, defaultReaderScope()) {
		t.Errorf("brak pola scoped = bez zmian: %+v", got)
	}
	hh.call("POST", "/api/admin/values", map[string]any{"group": id, "set": map[string]string{rgSizeID: "14"}})
	_, state := hh.call("GET", "/api/admin/state", nil)
	groups, _ := state["reader_groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("state.reader_groups: %v", state["reader_groups"])
	}
	g := groups[0].(map[string]any)
	if g["name"] != "Małe" || !reflect.DeepEqual(g["devices"], []any{d.ID}) {
		t.Errorf("widok grupy: %v", g)
	}
	if !contains(mustJSON(g["values"]), rgSizeID) || contains(mustJSON(state["values"]), rgSizeID) {
		t.Error("wartość osobna ma być w widoku grupy, a nie we wspólnych")
	}
	devs, _ := state["devices"].([]any)
	if devs[0].(map[string]any)["reader_group"] != id {
		t.Errorf("urządzenie nie niesie reader_group: %v", devs[0])
	}
}

func TestReaderGroupSurvivesRestartAndImport(t *testing.T) {
	dir := t.TempDir()
	st, _, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	d, _, _ := st.Provision("d", "", "", "")
	st.SetGroup(d.ID, "uklad", true)
	g, _ := st.CreateReaderGroup("G", nil)
	st.SetDeviceReaderGroup(d.ID, g.ID)
	st.Apply(st.S.Devices[d.ID], map[string]*string{rgSizeID: strp("11")}, 0, "")
	st.Close()
	st, _, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if got := *st.Snapshot(st.S.Devices[d.ID])[rgSizeID]; got != "11" {
		t.Errorf("po restarcie: %s", got)
	}

	// Untrusted archive: a reference to a nonexistent group, a group with accounts in the scope.
	var s State
	raw := `{"devices":{"a":{"id":"a","reader_group":"zzzzzzzz"},"b":{"id":"b","reader_group":"0badf00d"}},
	  "reader_groups":{"0badf00d":{"id":"0badf00d","name":"","scoped":["konto_kosync","uklad","nie_ma"],"values":{"x":null}},"zle":{"id":"zle"},"11111111":null}}`
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	fillStateMaps(&s)
	if s.Devices["a"].ReaderGroup != "" || s.Devices["b"].ReaderGroup != "0badf00d" {
		t.Errorf("wskazania: %q %q", s.Devices["a"].ReaderGroup, s.Devices["b"].ReaderGroup)
	}
	if len(s.ReaderGroups) != 1 {
		t.Fatalf("grupy: %v", s.ReaderGroups)
	}
	g2 := s.ReaderGroups["0badf00d"]
	// archive from before TASK-96 (no catalog_rev): "uklad" in the scope also gets "rozmiar"
	if !reflect.DeepEqual(g2.Scoped, []string{"rozmiar", "uklad"}) || g2.Name != "0badf00d" || len(g2.Values) != 0 {
		t.Errorf("oczyszczona grupa: %+v", g2)
	}
}

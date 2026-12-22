package main

import (
	"testing"
	"time"
)

// TASK-96: columns moved out of the "wyglad" group into their own "kolumny" group.
func TestMigrateCatalogColumns(t *testing.T) {
	const oldID = readerFile + "#copt_visible_pages"
	const newID = readerFile + "|copt_visible_pages"
	t0 := time.Now()
	s := &State{
		Values: map[string]*Value{
			oldID:                                      {V: strp("2"), T: t0},
			readerFile + "#copt_x":                     {V: strp("1"), T: t0},
			readerFile + "|copt_font_size":             {V: strp("20"), T: t0},
			readerFile + "#copt_line_spacing":          {V: strp("110"), T: t0},
			readerFile + "#copt_sync_t_b_page_margins": {V: strp("1"), T: t0},
		},
		Devices: map[string]*Device{
			"a": {ID: "a", Groups: map[string]bool{"wyglad": false, "uklad": true}},
			"b": {ID: "b", Groups: map[string]bool{"wyglad": true, "kolumny": false}},
			"c": {ID: "c", Groups: map[string]bool{}},
		},
		ReaderGroups: map[string]*ReaderGroup{
			"g1": {ID: "g1", Scoped: []string{"wyglad", "uklad"}, Values: map[string]*Value{oldID: {V: strp("1"), T: t0}}},
			"g2": {ID: "g2", Scoped: []string{"uklad"}},
		},
	}
	migrateCatalog(s)
	if s.Values[oldID] != nil || s.Values[newID] == nil || *s.Values[newID].V != "2" {
		t.Errorf("wartość wspólna nie przeszła na nowe ID: %v", s.Values)
	}
	if s.Values[readerFile+"#copt_x"] == nil || s.Values[readerFile+"|copt_font_size"] == nil {
		t.Error("migracja ruszyła cudze wartości")
	}
	if v, ok := s.Devices["a"].Groups["kolumny"]; !ok || v {
		t.Error("czytnik z wyłączonym „wyglad” ma dostać wyłączone „kolumny”")
	}
	if v, ok := s.Devices["a"].Groups["akapit"]; !ok || v {
		t.Error("czytnik z wyłączonym „wyglad” ma dostać wyłączony „akapit”")
	}
	if v, ok := s.Devices["a"].Groups["rozmiar"]; !ok || !v {
		t.Error("rozmiar czcionki dziedziczy włączenie z „uklad”")
	}
	for k, want := range map[string]string{"|copt_line_spacing": "110", "|copt_sync_t_b_page_margins": "1"} {
		if v := s.Values[readerFile+k]; v == nil || *v.V != want || s.Values[readerFile+"#"+k[1:]] != nil {
			t.Errorf("%s: wartość nie przeszła na nowe ID", k)
		}
	}
	if !s.Devices["b"].Groups["wyglad"] || s.Devices["b"].Groups["kolumny"] {
		t.Error("jawne ustawienie „kolumny” nie może być nadpisane")
	}
	if _, ok := s.Devices["c"].Groups["kolumny"]; ok {
		t.Error("czytnik bez jawnego „wyglad” dziedziczy domyślne, nie dostaje wpisu")
	}
	g1, g2 := s.ReaderGroups["g1"], s.ReaderGroups["g2"]
	if g1.Values[oldID] != nil || g1.Values[newID] == nil {
		t.Error("wartość grupy czytników nie przeszła na nowe ID")
	}
	if !contains(mustJSON(g1.Scoped), "kolumny") || !contains(mustJSON(g1.Scoped), "akapit") || !contains(mustJSON(g1.Scoped), "rozmiar") ||
		!contains(mustJSON(g2.Scoped), "rozmiar") || contains(mustJSON(g2.Scoped), "kolumny") || contains(mustJSON(g2.Scoped), "akapit") {
		t.Errorf("zakresy grup czytników: g1=%v g2=%v", g1.Scoped, g2.Scoped)
	}
	if s.CatalogRev != catalogRevNow {
		t.Error("brak znacznika wersji katalogu")
	}

	// the second migration does nothing: the user may have already removed "kolumny" from the scope
	g1.Scoped = []string{"wyglad", "uklad"}
	migrateCatalog(s)
	if contains(mustJSON(g1.Scoped), "kolumny") {
		t.Error("migracja zadziałała drugi raz")
	}
}

func TestMigrateCatalogKeepsNewerValue(t *testing.T) {
	const oldID = readerFile + "#copt_visible_pages"
	const newID = readerFile + "|copt_visible_pages"
	t0 := time.Now()
	s := &State{Values: map[string]*Value{
		oldID: {V: strp("2"), T: t0.Add(-time.Hour)},
		newID: {V: strp("1"), T: t0},
	}}
	migrateCatalog(s)
	if *s.Values[newID].V != "1" || s.Values[oldID] != nil {
		t.Errorf("nowsza wartość pod nowym ID ma wygrać: %v", s.Values[newID])
	}
}

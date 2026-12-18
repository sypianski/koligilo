package main

// Migracje stanu po zmianach katalogu (State.CatalogRev). Każda jest raz na stan:
// state.json i archiwum przenosin przechodzą przez nią w fillStateMaps.

const catalogRevNow = 1

// Rev 1 (TASK-96): z grupy „wyglad” (wpis Prefix `copt_`, ID `settings.reader.lua#klucz`)
// wyszły klucze do własnych grup, a te mają wpisy Key (ID `settings.reader.lua|klucz`).
// Żeby użytkownik nie zauważył zmiany, dopóki sam jej nie wykorzysta:
//   - wartości (wspólne i osobne w grupach czytników) dostają nowe ID,
//   - nowa grupa u czytnika dziedziczy włączenie grupy, z której wyszła (jeśli czytnik
//     miał je ustawione jawnie),
//   - grupa czytników, która miała osobną grupę-źródło, ma osobną także nową.
//
// Klucz z „wyglad” do „uklad” (copt_sync_t_b_page_margins) tylko zmienia ID: marginesy
// miały i mają własny wybór, więc nic nie dziedziczy ani nie dopisuje do zakresów.

// catalogSplits: nowa grupa → grupa, z której czytniki i grupy czytników dziedziczą wybór.
var catalogSplits = []struct{ id, from string }{
	{"kolumny", "wyglad"},
	{"akapit", "wyglad"},
	{"rozmiar", "uklad"}, // rozmiar czcionki był kluczem Key w „uklad”: ID bez zmian
}

// catalogMovedToKey: klucze, których ID zmieniło się z `#` na `|`.
var catalogMovedToKey = append([]string{"copt_visible_pages", "copt_sync_t_b_page_margins"}, paragraphKeys...)

// migrateCatalog doprowadza stan do bieżącej wersji katalogu.
func migrateCatalog(s *State) {
	if s.CatalogRev >= catalogRevNow {
		return
	}
	moveValue := func(m map[string]*Value, k string) {
		oldID, newID := readerFile+"#"+k, readerFile+"|"+k
		old, ok := m[oldID]
		if !ok {
			return
		}
		delete(m, oldID)
		if old == nil {
			return
		}
		if cur, ok := m[newID]; !ok || cur == nil || old.T.After(cur.T) {
			m[newID] = old
		}
	}
	for _, k := range catalogMovedToKey {
		moveValue(s.Values, k)
	}
	for _, rg := range s.ReaderGroups {
		if rg == nil {
			continue
		}
		for _, k := range catalogMovedToKey {
			moveValue(rg.Values, k)
		}
		for _, sp := range catalogSplits {
			id, from := sp.id, sp.from
			has, hasFrom := false, false
			for _, sc := range rg.Scoped {
				has = has || sc == id
				hasFrom = hasFrom || sc == from
			}
			if hasFrom && !has {
				rg.Scoped = append(rg.Scoped, id)
			}
		}
	}
	for _, d := range s.Devices {
		if d == nil {
			continue
		}
		for _, sp := range catalogSplits {
			id, from := sp.id, sp.from
			if on, ok := d.Groups[from]; ok {
				if _, has := d.Groups[id]; !has {
					d.Groups[id] = on
				}
			}
		}
	}
	s.CatalogRev = catalogRevNow
}

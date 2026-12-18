package main

// Migracje stanu po zmianach katalogu (State.CatalogRev). Każda jest raz na stan:
// state.json i archiwum przenosin przechodzą przez nią w fillStateMaps.

const catalogRevNow = 1

// migrateCatalog doprowadza stan do bieżącej wersji katalogu.
//
// Rev 1 (TASK-96): liczba kolumn (copt_visible_pages) przeszła z grupy „wyglad”
// (wpis Prefix, ID `settings.reader.lua#copt_visible_pages`) do własnej grupy „kolumny”
// (wpis Key, ID `settings.reader.lua|copt_visible_pages`). Żeby użytkownik nie zauważył
// zmiany, dopóki sam jej nie wykorzysta: wartości dostają nowe ID (wspólne i osobne w
// grupach czytników), grupa „kolumny” u czytnika dziedziczy włączenie grupy „wyglad”,
// a grupa czytników, która miała osobny „wyglad”, ma też osobne „kolumny”.
func migrateCatalog(s *State) {
	if s.CatalogRev >= catalogRevNow {
		return
	}
	const oldID = readerFile + "#copt_visible_pages"
	const newID = readerFile + "|copt_visible_pages"
	moveValue := func(m map[string]*Value) {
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
	moveValue(s.Values)
	for _, rg := range s.ReaderGroups {
		if rg == nil {
			continue
		}
		moveValue(rg.Values)
		scoped, has := false, false
		for _, id := range rg.Scoped {
			scoped = scoped || id == "wyglad"
			has = has || id == "kolumny"
		}
		if scoped && !has {
			rg.Scoped = append(rg.Scoped, "kolumny")
		}
	}
	for _, d := range s.Devices {
		if d == nil {
			continue
		}
		if on, ok := d.Groups["wyglad"]; ok {
			if _, has := d.Groups["kolumny"]; !has {
				if d.Groups == nil {
					d.Groups = map[string]bool{}
				}
				d.Groups["kolumny"] = on
			}
		}
	}
	s.CatalogRev = catalogRevNow
}

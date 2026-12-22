package main

// State migrations after catalog changes (State.CatalogRev). Each runs once per state:
// state.json and the migration archive both go through it in fillStateMaps.

const catalogRevNow = 1

// Rev 1 (TASK-96): keys moved out of the "wyglad" group (Prefix entry `copt_`, ID `settings.reader.lua#key`)
// into their own groups, and those have Key entries (ID `settings.reader.lua|key`).
// So the user does not notice the change until they make use of it:
//   - values (shared and the separate ones in reader groups) get the new ID,
//   - a new group on a reader inherits the enablement of the group it came from (if the reader
//     had it set explicitly),
//   - a reader group that had a separate source group gets the new one separate as well.
//
// A key from "wyglad" to "uklad" (copt_sync_t_b_page_margins) only changes ID: margins
// had and still have their own choice, so nothing is inherited or added to scopes.

// catalogSplits: new group -> group from which readers and reader groups inherit the choice.
var catalogSplits = []struct{ id, from string }{
	{"kolumny", "wyglad"},
	{"akapit", "wyglad"},
	{"rozmiar", "uklad"}, // font size was a Key entry in "uklad": ID unchanged
}

// catalogMovedToKey: keys whose ID changed from `#` to `|`.
var catalogMovedToKey = append([]string{"copt_visible_pages", "copt_sync_t_b_page_margins"}, paragraphKeys...)

// migrateCatalog brings the state up to the current catalog version.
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

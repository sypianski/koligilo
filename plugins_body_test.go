package main

import "testing"

// Ciało bez pola "plugins" (np. goła mapa katalog → sha256) nie może wyzerować przypisań:
// 2026-12-18 skrypt wdrożeniowy wysłał gołą mapę, serwer zdekodował ją jako pusty zestaw
// i wszystkie czytniki dostały polecenie odinstalowania swoich wtyczek.
func TestPluginSetRequiresPluginsField(t *testing.T) {
	e := newPluginEnv(t)
	foo := e.uploadOK(goodZip(t, "foo.koplugin"))["sha256"].(string)
	d, _, _ := e.s.st.Provision("Kobo", "", "", "")
	assign := "/api/admin/devices/" + d.ID + "/plugins"
	if c, _ := e.jsonDo(e.admin, "POST", assign, map[string]any{"plugins": map[string]string{"foo.koplugin": foo}}); c != 200 {
		t.Fatalf("przypisanie: %d", c)
	}
	for name, body := range map[string]map[string]any{
		"goła mapa":     {"foo.koplugin": foo},
		"puste ciało":   {},
		"plugins: null": {"plugins": nil},
	} {
		for _, path := range []string{assign, "/api/admin/shared-plugins"} {
			if c, _ := e.jsonDo(e.admin, "POST", path, body); c != 400 {
				t.Errorf("%s → %s: %d, chcę 400", name, path, c)
			}
		}
	}
	if got := e.s.st.S.Devices[d.ID].Plugins["foo.koplugin"]; got != foo {
		t.Fatalf("odrzucone żądanie zmieniło przypisanie: %q", got)
	}
	// świadome czyszczenie dalej działa
	if c, _ := e.jsonDo(e.admin, "POST", assign, map[string]any{"plugins": map[string]string{}}); c != 200 {
		t.Fatalf("pusty zestaw: %d, chcę 200", c)
	}
	if n := len(e.s.st.S.Devices[d.ID].Plugins); n != 0 {
		t.Fatalf("pusty zestaw nie wyczyścił: %d", n)
	}
}

package main

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// TASK-83: parowanie bez czytników-sierot.

// Czytnik wycofuje nierozpatrzoną prośbę; zatwierdzonej wycofać się nie da.
func TestPairCancel(t *testing.T) {
	e := newPairEnv(t, "")
	_, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "Kobo"}, "", ipA)
	id := out["id"].(string)
	if c, _ := e.do("DELETE", "/api/v1/pair/"+id, nil, "", ipA); c != 200 {
		t.Fatalf("wycofanie: %d", c)
	}
	if n := len(e.s.st.Pending()); n != 0 {
		t.Errorf("po wycofaniu w panelu wisi %d próśb", n)
	}
	if c, _ := e.adm("POST", "/api/admin/pair/"+id, map[string]bool{"approve": true}); c != 409 {
		t.Errorf("zatwierdzenie wycofanej: %d, chcę 409", c)
	}
	if n := len(e.s.st.S.Devices); n != 0 {
		t.Errorf("wycofana prośba dała %d urządzeń", n)
	}
	// nieznane id: dalej 200, bez zdradzania czegokolwiek
	if c, _ := e.do("DELETE", "/api/v1/pair/nie-ma", nil, "", ipA); c != 200 {
		t.Errorf("wycofanie nieznanej: %d, chcę 200", c)
	}

	_, out = e.do("POST", "/api/v1/pair", map[string]string{"name": "Kobo"}, "", ipA)
	id = out["id"].(string)
	e.adm("POST", "/api/admin/pair/"+id, map[string]bool{"approve": true})
	e.do("DELETE", "/api/v1/pair/"+id, nil, "", ipA)
	if c, out := e.do("GET", "/api/v1/pair/"+id, nil, "", ""); c != 200 || out["token"] == nil {
		t.Errorf("DELETE zabrał token zatwierdzonej prośby: %d %v", c, out)
	}
}

func TestRendezvousCancel(t *testing.T) {
	e := newPairEnv(t, "")
	id, code := e.readerStartsRV("Kobo")
	if c, _ := e.do("DELETE", "/api/v1/rv/"+id, nil, "", ipB); c != 200 {
		t.Fatalf("wycofanie: %d", c)
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+code, nil, "", ipA); c != 404 {
		t.Errorf("kod wycofanej sesji: %d, chcę 404", c)
	}
	// przejętej sesji DELETE nie rusza
	id, code = e.readerStartsRV("Kobo")
	claim := map[string]string{"server": "https://s.test", "token": "tok", "device_id": "d"}
	if c, _ := e.do("POST", "/api/v1/rv/code/"+code+"/claim", claim, "", ipA); c != 200 {
		t.Fatalf("claim: %d", c)
	}
	e.do("DELETE", "/api/v1/rv/"+id, nil, "", ipB)
	if c, out := e.do("GET", "/api/v1/rv/"+id, nil, "", ""); c != 200 || out["token"] != "tok" {
		t.Errorf("DELETE zabrał klucz przejętej sesji: %d %v", c, out)
	}
}

// breakSave: zapis stanu kończy się błędem (katalog nie istnieje); zwraca funkcję przywracającą.
func breakSave(t *testing.T, st *Store) func() {
	t.Helper()
	st.mu.Lock()
	old := st.path
	st.path = filepath.Join(t.TempDir(), "nie-ma", "state.json")
	st.mu.Unlock()
	return func() { st.mu.Lock(); st.path = old; st.mu.Unlock() }
}

// Błąd zapisu przy zatwierdzeniu: 500, urządzenie nie zostaje w pamięci,
// czytnik nie dostaje tokenu, a prośbę da się zatwierdzić po naprawie.
func TestDecideSaveFailureRollsBack(t *testing.T) {
	e := newPairEnv(t, "")
	_, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "Kobo"}, "", ipA)
	id := out["id"].(string)
	restore := breakSave(t, e.s.st)
	if c, out := e.adm("POST", "/api/admin/pair/"+id, map[string]bool{"approve": true}); c != 500 || out["error"] == nil {
		t.Errorf("zatwierdzenie przy błędzie zapisu: %d %v, chcę 500", c, out)
	}
	if n := len(e.s.st.S.Devices); n != 0 {
		t.Errorf("po nieudanym zapisie w pamięci zostało %d urządzeń", n)
	}
	if c, out := e.do("GET", "/api/v1/pair/"+id, nil, "", ""); c != 200 || out["status"] != "pending" || out["token"] != nil {
		t.Errorf("czytnik po nieudanym zapisie: %d %v, chcę pending bez tokenu", c, out)
	}
	restore()
	if c, out := e.adm("POST", "/api/admin/pair/"+id, map[string]bool{"approve": true}); c != 200 || out["device"] == nil {
		t.Errorf("zatwierdzenie po naprawie: %d %v", c, out)
	}
}

func TestProvisionSaveFailureRollsBack(t *testing.T) {
	e := newPairEnv(t, "https://s.test")
	restore := breakSave(t, e.s.st)
	defer restore()
	if _, _, err := e.s.st.Provision("Kobo", "Kobo", "kobo", ""); err == nil {
		t.Fatal("Provision bez zapisu nie zgłosił błędu")
	}
	if c, _ := e.adm("POST", "/api/admin/devices", map[string]string{"name": "Kobo"}); c != 500 {
		t.Errorf("adminProvision przy błędzie zapisu: %d, chcę 500", c)
	}
	if n := len(e.s.st.S.Devices); n != 0 {
		t.Errorf("po nieudanym zapisie w pamięci zostało %d urządzeń", n)
	}
}

// Zatwierdzenie, przejęcie kodu i parowanie kablem odmawiają w trakcie i po
// przenosinach; odrzucić prośbę wolno zawsze.
func TestAdminPairingRefusedWhenMovingOrMoved(t *testing.T) {
	e := newPairEnv(t, "https://s.test")
	_, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "Kobo"}, "", ipA)
	id := out["id"].(string)
	_, code := e.readerStartsRV("Libra")

	check := func(phase string, want int) {
		t.Helper()
		if c, _ := e.adm("POST", "/api/admin/pair/"+id, map[string]bool{"approve": true}); c != want {
			t.Errorf("%s: zatwierdzenie %d, chcę %d", phase, c, want)
		}
		if c, _ := e.adm("POST", "/api/admin/rv/"+code+"/claim", nil); c != want {
			t.Errorf("%s: przejęcie kodu %d, chcę %d", phase, c, want)
		}
		if c, _ := e.adm("POST", "/api/admin/devices", map[string]string{"name": "Kobo"}); c != want {
			t.Errorf("%s: parowanie kablem %d, chcę %d", phase, c, want)
		}
		if n := len(e.s.st.S.Devices); n != 0 {
			t.Errorf("%s: powstało %d urządzeń", phase, n)
		}
	}
	e.s.st.SetMoving(time.Minute)
	check("w trakcie przenosin", 503)
	e.s.st.SetMoving(0)
	if err := e.s.st.SetMovedTo("https://nowy.test"); err != nil {
		t.Fatal(err)
	}
	check("po przenosinach", 409)
	if c, _ := e.adm("POST", "/api/admin/pair/"+id, map[string]bool{"approve": false}); c != 200 {
		t.Errorf("odrzucenie po przenosinach: %d, chcę 200", c)
	}
}

// Limit sesji punktu kontaktowego: rvMaxSessions to sufit, nie rvMaxSessions+1.
func TestRendezvousSessionCapExact(t *testing.T) {
	e := newPairEnv(t, "")
	e.s.rv.mu.Lock()
	for i := 0; i < rvMaxSessions; i++ {
		s := &rvSession{id: fmt.Sprintf("id%d", i), code: fmt.Sprintf("8%05d", i), ip: fmt.Sprintf("10.1.%d.%d", i/250, i%250), created: time.Now()}
		e.s.rv.byID[s.id], e.s.rv.byCode[s.code] = s, s
	}
	e.s.rv.mu.Unlock()
	if c, _ := e.do("POST", "/api/v1/rv", map[string]string{"name": "Kobo"}, "", ipA); c != 429 {
		t.Errorf("przy %d sesjach: %d, chcę 429", rvMaxSessions, c)
	}
}

// Wypchnąć można tylko prośbę porzuconą (czytnik jej nie odpytuje): ktoś spod tego
// samego adresu (dom, NAT) nie może usunąć prośby, na którą inny czytnik czeka.
func TestPairEvictsOnlyAbandoned(t *testing.T) {
	e := newPairEnv(t, "")
	var ids []string
	for i := 0; i < pairPerAddr; i++ {
		c, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "K"}, "", ipA)
		if c != 200 {
			t.Fatalf("prośba %d: %d %v", i+1, c, out)
		}
		ids = append(ids, out["id"].(string))
	}
	// wszystkie starsze niż próg, ale czytniki je odpytują → żadnej nie wolno wypchnąć
	e.s.st.mu.Lock()
	for _, id := range ids {
		e.s.st.S.pending[id].Created = time.Now().Add(-time.Minute)
	}
	e.s.st.mu.Unlock()
	for _, id := range ids {
		if c, _ := e.do("GET", "/api/v1/pair/"+id, nil, "", ipA); c != 200 {
			t.Fatalf("odpytanie %s: %d", id, c)
		}
	}
	if c, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "Intruz"}, "", ipA); c != 429 || out["error"] == nil {
		t.Fatalf("przy żywych prośbach: %d %v, chcę 429", c, out)
	}
	for _, id := range ids {
		if c, out := e.do("GET", "/api/v1/pair/"+id, nil, "", ipA); c != 200 || out["status"] != "pending" {
			t.Errorf("żywa prośba %s zniknęła: %d %v", id, c, out)
		}
	}
	// pierwsza milknie (czytnik zamknięty) → nowa ją zastępuje
	e.s.st.mu.Lock()
	e.s.st.S.pending[ids[0]].polled = time.Now().Add(-2 * pairAbandoned)
	e.s.st.mu.Unlock()
	if c, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "K"}, "", ipA); c != 200 {
		t.Fatalf("po porzuceniu: %d %v, chcę 200", c, out)
	}
	if c, _ := e.do("GET", "/api/v1/pair/"+ids[0], nil, "", ipA); c != 404 {
		t.Errorf("porzucona prośba nie została zastąpiona: %d", c)
	}
	if c, out := e.do("GET", "/api/v1/pair/"+ids[1], nil, "", ipA); c != 200 || out["status"] != "pending" {
		t.Errorf("żywa prośba zniknęła: %d %v", c, out)
	}
}

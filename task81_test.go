package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// TASK-81: audyt parowania — scenariusze, które wcześniej nie miały testów.

// Prośba zatwierdzona tuż przed końcem TTL: czytnik odpytuje chwilę później
// i MUSI dostać token (wcześniej prośba wygasała, a urządzenie zostawało sierotą).
func TestPairApprovedLateStillDeliversToken(t *testing.T) {
	e := newPairEnv(t, "")
	p, err := e.s.st.NewPairRequest("Kindle", "Kindle", "kindle", "")
	if err != nil {
		t.Fatal(err)
	}
	e.s.st.mu.Lock()
	e.s.st.S.pending[p.ID].Created = time.Now().Add(-pairTTL + time.Second)
	e.s.st.mu.Unlock()
	if _, err := e.s.st.Decide(p.ID, true); err != nil {
		t.Fatal(err)
	}
	// czytnik odpytuje „po terminie” pierwotnej prośby
	e.s.st.mu.Lock()
	created := e.s.st.S.pending[p.ID].Created
	e.s.st.mu.Unlock()
	if time.Since(created) > time.Minute {
		t.Fatalf("termin odbioru nie liczy się od zatwierdzenia (Created %v temu)", time.Since(created))
	}
	got, tok := e.s.st.PollPair(p.ID)
	if got == nil || got.Status != "approved" || tok == "" {
		t.Fatalf("po zatwierdzeniu: %+v, token %q", got, tok)
	}
}

// To samo dla kodu przez punkt kontaktowy: przejęcie kodu odnawia termin odbioru.
func TestRendezvousClaimRefreshesDeadline(t *testing.T) {
	rv := NewRendezvous()
	s := &rvSession{id: "id1", code: "123456", created: time.Now().Add(-rvTTL + time.Second)}
	rv.byID[s.id], rv.byCode[s.code] = s, s
	if st, msg := rv.claim("1.2.3.4", "123456", "https://s.test", "tok", "dev"); st != 200 {
		t.Fatalf("claim: %d %s", st, msg)
	}
	if time.Since(s.created) > time.Minute {
		t.Errorf("termin odbioru nie liczy się od przejęcia kodu")
	}
}

// Zdalny punkt kontaktowy, który na wszystko odpowiada 200 bez JSON-a (zły adres,
// portal Wi-Fi), nie może dać „Połączono” ani urządzenia bez nazwy.
func TestRVClientRejectsNonJSONSuccess(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html>Zaloguj się do sieci</html>"))
	}))
	defer remote.Close()
	c := rvClient{remote: remote.URL}
	if out, st := c.lookup("1.2.3.4", "123456"); st != 502 || out["error"] == "" {
		t.Errorf("lookup: %d %v, chcę 502 z komunikatem", st, out)
	}
	if st, msg := c.claim("1.2.3.4", "123456", "https://s.test", "t", "d"); st != 502 || msg == "" {
		t.Errorf("claim: %d %q, chcę 502 z komunikatem", st, msg)
	}
	e := newPairEnv(t, "https://s.test")
	e.s.rvc.remote = remote.URL
	if code, out := e.adm("POST", "/api/admin/rv/123456/claim", nil); code != 502 || out["error"] == nil {
		t.Errorf("panel: %d %v, chcę 502 z komunikatem", code, out)
	}
	if n := len(e.s.st.S.Devices); n != 0 {
		t.Errorf("zostało %d urządzeń po nieudanym przejęciu kodu", n)
	}
}

// Błąd bez treści (502 z CDN) dostaje własny komunikat zamiast pustego.
func TestRVClientErrorWithoutBodyGetsMessage(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
	}))
	defer remote.Close()
	c := rvClient{remote: remote.URL}
	if out, st := c.lookup("1.2.3.4", "123456"); st != 502 || out["error"] == "" {
		t.Errorf("lookup: %d %v", st, out)
	}
	if st, msg := c.claim("1.2.3.4", "123456", "https://s.test", "t", "d"); st != 502 || msg == "" {
		t.Errorf("claim: %d %q", st, msg)
	}
}

// Przekierowanie nie może ponieść tokenu urządzenia na inny host.
func TestRVClientDoesNotFollowRedirects(t *testing.T) {
	var mu sync.Mutex
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	defer other.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer remote.Close()
	c := rvClient{remote: remote.URL}
	if st, msg := c.claim("1.2.3.4", "123456", "https://s.test", "tajny", "d"); st != 502 || msg == "" {
		t.Errorf("claim przez przekierowanie: %d %q, chcę 502", st, msg)
	}
	if _, st := c.lookup("1.2.3.4", "123456"); st != 502 {
		t.Errorf("lookup przez przekierowanie: %d, chcę 502", st)
	}
	mu.Lock()
	defer mu.Unlock()
	if hits != 0 {
		t.Errorf("żądanie poszło za przekierowaniem (%d razy)", hits)
	}
}

// Serwer w trakcie przenosin albo już przeniesiony nie zaczyna parowania.
func TestPairStartRefusedWhenMovingOrMoved(t *testing.T) {
	e := newPairEnv(t, "")
	body := map[string]string{"name": "Kobo", "model": "Kobo"}
	e.s.st.SetMoving(time.Minute)
	if c, out := e.do("POST", "/api/v1/pair", body, "", ipA); c != 503 || out["error"] == nil {
		t.Errorf("w trakcie przenosin: %d %v, chcę 503", c, out)
	}
	e.s.st.SetMoving(0)
	if err := e.s.st.SetMovedTo("https://nowy.test"); err != nil {
		t.Fatal(err)
	}
	if c, out := e.do("POST", "/api/v1/pair", body, "", ipA); c != 409 || out["error"] == nil {
		t.Errorf("po przenosinach: %d %v, chcę 409", c, out)
	}
	if n := len(e.s.st.Pending()); n != 0 {
		t.Errorf("powstało %d próśb mimo przenosin", n)
	}
}

// Wyścig z audytu: synchronizacja czytnika czyta grupy urządzenia w chwili, gdy
// panel je przełącza. Bez zamka Go kończy proces („concurrent map read and map
// write”); z -race test wyłapuje to wprost.
func TestDeviceEntriesRacesWithSetGroup(t *testing.T) {
	e := newPairEnv(t, "")
	d, _, err := e.s.st.Provision("Kobo", "Kobo", "kobo", "")
	if err != nil {
		t.Fatal(err)
	}
	gid := Catalog[0].ID
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			e.s.st.SetGroup(d.ID, gid, i%2 == 0)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 3000; i++ {
			e.s.st.DeviceEntries(d)
		}
	}()
	wg.Wait()
}

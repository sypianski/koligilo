package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// TASK-71: a long code (8 characters) only for a reader that asks for it; without code_len
// the rendezvous point gives 6 digits as before (older plugin/panel).
func (e *pairEnv) readerStartsRVLong(name string) (id, code string) {
	e.t.Helper()
	c, out := e.do("POST", "/api/v1/rv", map[string]string{"name": name, "model": "Libra", "code_len": "8"}, "", ipB)
	if c != 200 {
		e.t.Fatalf("start rv: %d %v", c, out)
	}
	return out["id"].(string), out["code"].(string)
}

func TestLongCodeFormatAndNegotiation(t *testing.T) {
	e := newPairEnv(t, "https://s.test")
	long := regexp.MustCompile(`^[2-9A-HJKMNP-Z]{8}$`)
	for i := 0; i < 15; i++ {
		_, code := e.readerStartsRVLong("Kobo")
		if !long.MatchString(code) || !isLongCode(code) {
			t.Fatalf("długi kod %q ma zły format", code)
		}
	}
	if _, code := e.readerStartsRV("Stary plugin"); !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Errorf("bez code_len oczekiwałem 6 cyfr, jest %q", code)
	}
	// code_len with another value = short code
	if c, out := e.do("POST", "/api/v1/rv", map[string]string{"code_len": "12"}, "", ipB); c != 200 || len(out["code"].(string)) != 6 {
		t.Errorf("code_len=12: %d %v", c, out)
	}
}

func TestNormCodeAndIsLongCode(t *testing.T) {
	for in, want := range map[string]string{
		"abcd 2345": "ABCD2345", "ABCD-2345": "ABCD2345", " 123 456 ": "123456", "a1b2": "A1B2",
	} {
		if got := normCode(in); got != want {
			t.Errorf("normCode(%q) = %q, chcę %q", in, got, want)
		}
	}
	for code, want := range map[string]bool{
		"ABCD2345": true, "ABCD234": false, "ABCD23456": false, "ABCD0345": false, "ABCI2345": false, "ABCL2345": false, "ABCO2345": false, "123456": false,
	} {
		if got := isLongCode(code); got != want {
			t.Errorf("isLongCode(%q) = %v, chcę %v", code, got, want)
		}
	}
}

// Full flow with a long code: typing in lowercase with a space, claim, pickup.
func TestLongCodeFullFlow(t *testing.T) {
	e := newPairEnv(t, "")
	id, code := e.readerStartsRVLong("Kobo Libra")
	typed := strings.ToLower(code[:4]) + " " + code[4:]
	if c, out := e.do("GET", "/api/v1/rv/code/"+strings.ReplaceAll(typed, " ", "%20"), nil, "", ipA); c != 200 || out["name"] != "Kobo Libra" {
		t.Fatalf("lookup: %d %v", c, out)
	}
	claim := map[string]string{"server": "https://s.test", "token": "tok", "device_id": "d1"}
	if c, _ := e.do("POST", "/api/v1/rv/code/"+code+"/claim", claim, "", ipA); c != 200 {
		t.Fatalf("claim: %d", c)
	}
	if c, out := e.do("GET", "/api/v1/rv/"+id, nil, "", ""); c != 200 || out["status"] != "ready" || out["token"] != "tok" {
		t.Fatalf("odbiór: %d %v", c, out)
	}
}

// Global counters are separate: a flood of wrong short codes does not block pairing with a long code
// and vice versa; the long counter has a higher threshold.
func TestGlobalLimitsAreSeparatePerFormat(t *testing.T) {
	e := newPairEnv(t, "")
	_, short := e.readerStartsRV("Stary")
	_, long := e.readerStartsRVLong("Nowy")
	for i := 0; i < rvGlobalFails; i++ {
		addr := fmt.Sprintf("203.0.%d.%d:4000", i/200, i%200+1)
		e.do("GET", "/api/v1/rv/code/"+wrongCode(short), nil, "", addr)
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+short, nil, "", "192.0.2.77:4000"); c != 429 {
		t.Fatalf("krótki kod po wyczerpaniu licznika krótkiego: %d, chcę 429", c)
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+long, nil, "", "192.0.2.77:4000"); c != 200 {
		t.Fatalf("długi kod nie powinien zależeć od licznika krótkiego: %d", c)
	}
	// long counter: rvGlobalFailsLong errors (from many addresses) -> 429, also for a correct one
	wrongLong := "AAAAAAAA"
	if wrongLong == long {
		wrongLong = "BBBBBBBB"
	}
	for i := 0; i < rvGlobalFailsLong; i++ {
		addr := fmt.Sprintf("198.%d.%d.%d:4000", i/60000, (i/250)%250, i%250+1)
		e.do("GET", "/api/v1/rv/code/"+wrongLong, nil, "", addr)
	}
	if c, out := e.do("GET", "/api/v1/rv/code/"+long, nil, "", "192.0.2.99:4000"); c != 429 || out["error"] != rvMsgTooManyGlobal {
		t.Fatalf("po %d błędnych długich kodach: %d %v, chcę 429", rvGlobalFailsLong, c, out)
	}
	if rvGlobalFailsLong <= rvGlobalFails {
		t.Error("próg długich kodów powinien być wyższy niż krótkich")
	}
}

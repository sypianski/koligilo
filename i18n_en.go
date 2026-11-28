package main

// enCatalog: polski napis (klucz, DOKŁADNIE jak w kodzie) → angielski (TASK-67.4).
// Brak wpisu = panel dostaje polski oryginał. Klucze mogą zawierać czasowniki fmt
// (%s %d %v %q %w) — to polskie formaty z fmt.Errorf/Sprintf/fail; angielski szablon
// musi mieć tyle samo czasowników, w tej samej kolejności (patrz patterns() w i18n.go).
// Nazewnictwo wg docs/glosariusz-en.md. Nie tłumaczymy ID ani wpisów (Entry/Key/Prefix).
// Test sierot (i18n_test.go) pilnuje, żeby klucz nadal występował w kodzie.
var enCatalog = map[string]string{
	// kategorie grup (catalog.go)
	"Wygląd tekstu i ekranu": "Text and screen appearance",
	"Czytanie i obsługa":     "Reading and controls",
	"Konta i dane logowania": "Accounts and credentials",
	"Wtyczki":                "Plugins",

	// grupy (catalog.go) — próbka: pierwsza grupa i wybór czcionek
	"Wygląd tekstu": "Text appearance",
	"Domyślne opcje dokumentu: interlinia, odstępy między słowami, dzielenie wyrazów, tryb renderowania, pogrubienie. To, jak wygląda tekst po otwarciu nowej książki.": "Default document options: line spacing, word spacing, hyphenation, rendering mode, boldness. How text looks when you open a new book.",
	"Wybór czcionek": "Font selection",
	"Domyślna czcionka, czcionki rodzin i czcionka zapasowa.": "Default font, font family fonts and the fallback font.",
	"Synchronizuje tylko wybór czcionki, nie same pliki. Działa, jeśli te same czcionki są na urządzeniu docelowym — inaczej KOReader wróci do domyślnej. Pliki dostarczysz w zakładce „Czcionki”.": "Syncs only the font choice, not the files themselves. It works if the same fonts are on the target device; otherwise KOReader falls back to the default. Deliver the files in the “Fonts” tab.",

	// pisma w katalogu czcionek (fontcatalog_data.go)
	"łacina":               "Latin",
	"cyrylica":             "Cyrillic",
	"greka":                "Greek",
	"arabski":              "Arabic",
	"greka (polytoniczna)": "Greek (polytonic)",
	"łacina (rozszerzona)": "Latin (extended)",

	// serwer: błędy API panelu (server.go, desktop.go, store.go)
	"brak albo zły token administratora":                                    "Missing or invalid administrator token",
	"zły JSON":                                                              "Invalid JSON",
	"oczekuję Content-Type: application/json":                               "Expected Content-Type: application/json",
	"nieznane ID spoza katalogu":                                            "Unknown ID outside the catalog",
	"nieznane ID spoza katalogu: %s":                                        "Unknown ID outside the catalog: %s",
	"niepoprawny literał Lua dla %s: %v":                                    "Invalid Lua literal for %s: %v",
	"niepoprawna wartość %s: %v":                                            "Invalid value for %s: %v",
	"grupa zawiera dane logowania — treść nie jest oddawana panelowi":       "This group contains credentials — its contents are not returned to the panel",
	"brak wartości":                                                         "No value",
	"serwer nie zna swojego publicznego adresu — uruchom go z --public-url": "The server does not know its public address — start it with --public-url",
	"podaj nazwę urządzenia":                                                "Enter a device name",
	"pusta nazwa":                                                           "The name is empty",
	"żądanie spoza panelu koligilo odrzucone":                               "Request from outside the koligilo panel rejected",
	"nie wybrano jeszcze serwera":                                           "No server selected yet",
	"serwer nie odpowiada: %s":                                              "The server is not responding: %s",
	"nieznane urządzenie":                                                   "Unknown reader",
	"nieznane urządzenie albo grupa":                                        "Unknown reader or group",
	"prośba wygasła albo została już rozpatrzona":                           "This request has expired or was already handled",
	"za dużo oczekujących próśb o połączenie — zatwierdź albo odrzuć istniejące": "Too many pending connection requests — approve or reject the existing ones",
	"%s nie należy do żadnej grupy": "%s does not belong to any group",

	// konta i „Sprawdź połączenie” (accounts.go, conncheck.go)
	"najpierw zapisz %s": "Save the %s first",
	"konto kosync":       "kosync account",
	"konto Wallabag":     "Wallabag account",
	"klucz API Rosetty":  "Rosetta API key",
	"tego konta już nie ma — odśwież panel":      "This account no longer exists — refresh the panel",
	"nieznany cel synchronizacji":                "Unknown sync target",
	"podaj adres serwera":                        "Enter the server address",
	"podaj adres katalogu":                       "Enter the catalog address",
	"wybierz konto w chmurze":                    "Choose a cloud account",
	"masz już konto o tej nazwie — wybierz inną": "You already have an account with this name — choose another one",
	"%s musi być %d–%d":                          "%s must be between %d and %d",
	"Nieznany rodzaj konta.":                     "Unknown account type.",
	"Adres serwera jest nieprawidłowy.":          "The server address is invalid.",
	"Serwer odrzucił login lub hasło.":           "The server rejected the login or password.",
	"Wallabag odrzucił login lub hasło.":         "Wallabag rejected the login or password.",
	"Dostawca odrzucił klucz API (HTTP %d).":     "The provider rejected the API key (HTTP %d).",
	"Serwer odpowiedział HTTP %d — to nie wygląda na serwer synchronizacji postępu.": "The server responded with HTTP %d — this does not look like a reading progress sync server.",
	"Logowanie działa, ale folderu „/%s” nie ma na serwerze.":                        "Login works, but the folder “/%s” does not exist on the server.",
}

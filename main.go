// koligilo -- synchronizes KOReader settings between devices.
// One binary: `koligilo` (panel on the desktop) or `koligilo serve` (server).
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

var Version = "0.14.0"

const usage = `koligilo %s — synchronizacja ustawień KOReadera

  koligilo                 ten komputer jako serwer + panel w przeglądarce
                           (w panelu można zamiast tego wskazać własny serwer)
      --port N             port panelu, tylko 127.0.0.1 (domyślnie %d)
      --listen ADDR        API czytników w sieci (domyślnie :7210)
      --data DIR           dane wbudowanego serwera
                           (domyślnie <katalog konfiguracji>/koligilo/dane)
      --rendezvous URL     punkt kontaktowy parowania kodem
      --no-browser         nie otwieraj przeglądarki

  koligilo serve           serwer synchronizacji (np. na VPS)
      --listen ADDR        adres nasłuchu (domyślnie 127.0.0.1:7210)
      --data DIR           katalog danych (domyślnie ./koligilo-data)
      --public-url URL     publiczny adres, pod którym widzą go czytniki
      --rendezvous URL     punkt kontaktowy do parowania kodem (domyślnie
                           koligilo.sypian.ski, tak jak we wtyczce; „self” =
                           ten serwer — wtedy czytniki potrzebują ustawienia
                           rendezvous w settings/koligilo.lua)

  koligilo admin-token      nowy token administratora (stary przestaje działać)
      --data DIR           katalog danych serwera
      --out PLIK           zapisz token do pliku (0600) zamiast wypisywać

  koligilo export --data DIR PLIK.tar.gz
                           eksport danych (urządzenia, wartości, wtyczki, galeria)
  koligilo import --data DIR [--replace] PLIK.tar.gz
                           import eksportu (serwer musi być wyłączony); tokeny
                           czytników zostają, kopia starego stanu w .pre-import-*

  koligilo version
`

func main() {
	log.SetFlags(log.LstdFlags)
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "", "desktop":
		fs := flag.NewFlagSet("koligilo", flag.ExitOnError)
		port := fs.Int("port", DesktopPort, "")
		listen := fs.String("listen", fmt.Sprintf(":%d", DevicePort), "")
		data := fs.String("data", defaultDataDir(), "")
		rendezvous := fs.String("rendezvous", "", "")
		noBrowser := fs.Bool("no-browser", false, "")
		fs.Usage = func() { fmt.Printf(usage, Version, DesktopPort) }
		fs.Parse(args)
		if err := runDesktop(desktopOpts{port: *port, devListen: *listen, data: *data, rendezvous: *rendezvous, open: !*noBrowser}); err != nil {
			log.Fatal(err)
		}
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		listen := fs.String("listen", "127.0.0.1:7210", "")
		data := fs.String("data", "koligilo-data", "")
		public := fs.String("public-url", "", "")
		rendezvous := fs.String("rendezvous", "", "")
		fs.Usage = func() { fmt.Printf(usage, Version, DesktopPort) }
		fs.Parse(args)
		st, newAdmin, err := OpenStore(*data)
		if err != nil {
			log.Fatal(err)
		}
		if newAdmin != "" {
			announceFirstAdmin(os.Stdout, newAdmin, *data)
		}
		srv := &Server{st: st, publicURL: strings.TrimRight(*public, "/"), beta: newBetaPlugin(*data)}
		if *public != "" {
			if _, err := readerURLOK(*public); err != nil {
				log.Printf("UWAGA: --public-url %s: %v — parowanie kodem i kablem będzie odmawiać", *public, err)
			}
		}
		srv.rv = NewRendezvous()
		srv.rvc = rvClient{self: srv.rv, remote: serveRendezvous(*rendezvous, *public)}
		if srv.rvc.remote == "" {
			log.Printf("koligilo: punkt kontaktowy parowania kodem — ten serwer")
		} else {
			log.Printf("koligilo: punkt kontaktowy parowania kodem — %s", srv.rvc.remote)
		}
		srv.gal = NewGallery(st)
		routes := srv.Routes()
		startGalleryTicker(srv.gal, nil)
		log.Printf("koligilo %s serwer na %s (dane: %s)", Version, *listen, *data)
		srvHTTP := newHTTPServer(routes)
		srvHTTP.Addr = *listen
		log.Fatal(srvHTTP.ListenAndServe())
	case "admin-token":
		// The token is printed HERE, in the terminal -- not in the service logs (journald).
		// Also a rescue when the token is lost: devices and settings stay.
		fs := flag.NewFlagSet("admin-token", flag.ExitOnError)
		data := fs.String("data", "koligilo-data", "")
		out := fs.String("out", "", "")
		fs.Parse(args)
		st, _, err := OpenStore(*data)
		if err != nil {
			log.Fatal(err)
		}
		tok, err := st.ResetAdmin()
		if err != nil {
			log.Fatal(err)
		}
		if *out != "" { // to a file (0600), e.g. to pass it on without displaying it
			if err := os.WriteFile(*out, []byte(tok+"\n"), 0o600); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("Nowy token administratora zapisany w %s\n", *out)
			return
		}
		fmt.Printf("Nowy token administratora (wklej w panelu koligilo):\n\n    %s\n\n", tok)
	case "export", "import":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		data := fs.String("data", "koligilo-data", "")
		replace := fs.Bool("replace", false, "")
		fs.Parse(args)
		if fs.NArg() != 1 {
			fmt.Printf(usage, Version, DesktopPort)
			os.Exit(2)
		}
		open := OpenStore
		if cmd == "export" {
			open = OpenStoreShared // read-only: allowed while the server is running
		}
		st, _, err := open(*data)
		if err != nil {
			log.Fatal(err)
		}
		if cmd == "export" {
			f, err := os.OpenFile(fs.Arg(0), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				log.Fatal(err)
			}
			if err := ExportArchive(st, f); err != nil {
				log.Fatal(err)
			}
			if err := f.Close(); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("Eksport zapisany w %s\n", fs.Arg(0))
			return
		}
		f, err := os.Open(fs.Arg(0))
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		sum, err := ImportArchive(st, nil, f, *replace)
		if err != nil {
			log.Fatal(err, " (dodaj --replace, żeby nadpisać)")
		}
		fmt.Printf("Zaimportowano: %d urządzeń, %d wartości, %d wtyczek. Czytniki synchronizują się dalej swoimi tokenami.\n", sum.Devices, sum.Values, sum.Plugins)
	case "version":
		fmt.Println(Version)
	case "help", "-h", "--help":
		fmt.Printf(usage, Version, DesktopPort)
	default:
		fmt.Printf(usage, Version, DesktopPort)
		os.Exit(2)
	}
}

// announceFirstAdmin: the first administrator token is printed only on a
// terminal. When stdout is a pipe/journal (systemd -> journald), the token would end up
// in the logs, so a hint is printed instead (TASK-70); the hash is already
// saved anyway, and a new token is issued by `admin-token --out`.
func announceFirstAdmin(w *os.File, token, data string) {
	if fi, err := w.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprintf(w, "\n  Pierwsze uruchomienie. Token administratora (pokazywany TYLKO RAZ):\n\n      %s\n\n  Wklej go w panelu koligilo na komputerze.\n\n", token)
		return
	}
	fmt.Fprintf(w, "Pierwsze uruchomienie: token administratora nie jest wypisywany do logów. Zatrzymaj serwer i wygeneruj go: koligilo admin-token --data %s --out PLIK\n", data)
}

// newHTTPServer: a server with limits against slow clients (slowloris). No
// ReadTimeout/WriteTimeout, because downloading plugin and font zips and importing
// a backup can take long -- the header and idle connections are protected.
func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{Handler: withSecurityHeaders(withLang(h)), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
}

// securityHeaders (TASK-68.4) go on EVERY response: panel, static files, /api/*
// in desktop mode (127.0.0.1 behind guard() and the reader listener) and in `serve`.
//   - X-Frame-Options + CSP frame-ancestors 'none': the panel cannot be embedded
//     in a frame of a foreign page (clickjacking). The panel itself has only preview frames
//     of a page from `srcdoc` (web/preview.js) -- a srcdoc document has no own
//     HTTP response, so these headers do not apply to it; nothing loads a frame
//     from the panel address, hence DENY/'none', not SAMEORIGIN/'self'.
//   - A full CSP (default-src/script-src/style-src) is deliberately NOT set: srcdoc
//     frames inherit the page policy, and the preview is HTML with inline styles
//     and data: images, the panel also sets inline styles and uses blob:
//     (backup download, FontFace from a buffer) -- style-src 'self' would break that.
//   - nosniff: static files have types from their extensions; ZIPs, fonts and JSON must not
//     be interpreted as script/HTML.
//   - no-referrer: links from the panel (GitHub, Dropbox) do not reveal the panel
//     address or path.
var securityHeaders = map[string]string{
	"X-Frame-Options":         "DENY",
	"Content-Security-Policy": "frame-ancestors 'none'",
	"X-Content-Type-Options":  "nosniff",
	"Referrer-Policy":         "no-referrer",
}

func withSecurityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range securityHeaders {
			w.Header().Set(k, v)
		}
		h.ServeHTTP(w, r)
	})
}

// startGalleryTicker: periodic refresh of the gallery catalog (when stale)
// and checking for gallery plugin updates (TASK-12) -- not immediately (so as
// not to burn the GitHub API limit on every restart), only every 12h; "immediately" is done anyway by the first GET from the panel.
// active (may be nil) lets the check be skipped, e.g. when the computer
// is not currently a server.
func startGalleryTicker(g *Gallery, active func() bool) {
	go func() {
		t := time.NewTicker(12 * time.Hour)
		defer t.Stop()
		for range t.C {
			if active != nil && !active() {
				continue
			}
			g.RefreshIfStale()
			if n, err := g.CheckUpdates(); err != nil {
				log.Printf("koligilo: okresowe sprawdzenie aktualizacji galerii nie powiodło się (sprawdzono %d): %v", n, err)
			}
		}
	}()
}

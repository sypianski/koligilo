.PHONY: all build test e2e dist version-guard plugin mac-app release-files release-sums clean koreader-opts

VERSION := $(shell grep -o 'Version = "[^"]*"' main.go | cut -d'"' -f2)
DIST := dist
PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64

all: build

build:
	go build -o koligilo .

# testy: Go (routery, katalog) + czysta logika pluginu (Lua) + składnia UI
# + literały z kontrolek panelu == Sync.serialize (luaser_test.js)
# + logika edytora gamepada (padmap_test.js: mapowanie, różnice, round-trip)
test:
	go vet ./...
	go test ./...
	lua tests/sync_test.lua
	lua tests/installer_test.lua
	lua tests/i18n_test.lua
	node --check web/app.js
	node --check web/lua.js
	node --check web/koreader_opts.js
	node --check web/koreader_opts_en.js
	node --check web/preview.js
	node --check web/padmap.js
	node --check web/dicts.js
	node --check web/i18n.js
	node --check web/i18n_en.js
	node tests/preview_test.js
	node tests/padmap_test.js
	node tests/i18n_web_test.js
	node scripts/i18n-lint-web.js
	node scripts/i18n-web-keys.js --check
	node tests/dicts_test.js
	node tests/luaser_test.js
	node tests/ko_opts_parity_test.js

# mapa ustawień KOReadera (web/koreader_opts.js) ze źródeł przypiętych do tagu
koreader-opts:
	scripts/koreader-opts.sh $(TAG)

# serwer + dwa symulowane czytniki przez prawdziwe HTTP
e2e:
	tests/run_e2e.sh

# binarki na wszystkie systemy (Mac testowany ręcznie, reszta z tego samego kodu)
version-guard:
	@scripts/version-guard.sh

dist: version-guard plugin
	@mkdir -p $(DIST)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=$$([ $$os = windows ] && echo .exe); \
		out=$(DIST)/koligilo-$(VERSION)-$$os-$$arch$$ext; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w" -o $$out . && echo "  $$out"; \
	done

# ZIP pluginu odtwarzalny (TASK-70): ta sama treść = ten sam plik bajt w bajt, na dowolnej
# maszynie. Pliki z kopii roboczej (bez .DS_Store i śmieci edytorów), stała data modyfikacji,
# stały porządek, strefa UTC, `zip -X` (bez atrybutów dodatkowych: uid/gid, czasów rozszerzonych).
PLUGIN_ZIP_DATE := 202601010000.00
plugin:
	@mkdir -p $(DIST)
	@rm -rf $(DIST)/.plugin-stage $(DIST)/koligilo.koplugin-$(VERSION).zip
	@mkdir -p $(DIST)/.plugin-stage
	@cp -R plugin/koligilo.koplugin $(DIST)/.plugin-stage/
	@find $(DIST)/.plugin-stage \( -name '.DS_Store' -o -name '*~' -o -name '*.swp' -o -name '*.orig' \) -delete
	@find $(DIST)/.plugin-stage -exec env TZ=UTC touch -t $(PLUGIN_ZIP_DATE) {} +
	@cd $(DIST)/.plugin-stage && find koligilo.koplugin -type f | LC_ALL=C sort | TZ=UTC zip -qX ../koligilo.koplugin-$(VERSION).zip -@
	@rm -rf $(DIST)/.plugin-stage
	@echo "  $(DIST)/koligilo.koplugin-$(VERSION).zip"

# pliki do GitHub Releases pod stałymi nazwami (linki releases/latest/download/…
# na stronie i w README nie zmieniają się między wersjami); DMG dokłada się z Maca
release-files: dist
	@mkdir -p $(DIST)/release
	cp $(DIST)/koligilo-$(VERSION)-windows-amd64.exe $(DIST)/release/koligilo-windows-amd64.exe
	cp $(DIST)/koligilo-$(VERSION)-linux-amd64 $(DIST)/release/koligilo-linux-amd64
	cp $(DIST)/koligilo-$(VERSION)-linux-arm64 $(DIST)/release/koligilo-linux-arm64
	cp $(DIST)/koligilo.koplugin-$(VERSION).zip $(DIST)/release/koligilo.koplugin.zip
	@test -f $(DIST)/koligilo-$(VERSION).dmg && cp $(DIST)/koligilo-$(VERSION).dmg $(DIST)/release/koligilo.dmg || echo "  brak $(DIST)/koligilo-$(VERSION).dmg — zbuduj na Macu: make mac-app NOTARIZE=1"
	@$(MAKE) --no-print-directory release-sums

# sumy sha256 wszystkich plików wydania (format sha256sum: "<hex>  <nazwa>"), dokładnie to, co czyta
# parseSums w selfupdate.go przy pobieraniu aktualizacji. Generowane z tego, co leży w dist/release,
# więc DMG musi tam być (make mac-app NOTARIZE=1 przed release-files), inaczej plik go nie zawiera.
release-sums:
	@cd $(DIST)/release && rm -f SHA256SUMS && \
	files=$$(ls -1 | LC_ALL=C sort) && \
	if command -v sha256sum >/dev/null 2>&1; then sha256sum $$files; else shasum -a 256 $$files; fi > SHA256SUMS && \
	echo "  $(DIST)/release/SHA256SUMS ($$(wc -l < SHA256SUMS | tr -d ' ') plików)"

# koligilo.app + .dmg (tylko na macOS: swiftc, lipo, iconutil, hdiutil; Sparkle z scripts/sparkle-fetch.sh).
# NOTARIZE=1: Developer ID + notaryzacja + appcast (wymaga macapp/sparkle_ed_public.txt); wydanie robi
# scripts/mac-release.sh. Pozostałe zmienne (VERSION, BUILD, NO_NOTARY, NO_SPARKLE…) opisane w scripts/mac-app.sh.
mac-app: version-guard
	NOTARIZE=$(NOTARIZE) scripts/mac-app.sh

clean:
	rm -rf koligilo $(DIST)

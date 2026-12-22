.PHONY: all build test e2e dist version-guard plugin mac-app release-files release-sums clean koreader-opts

VERSION := $(shell grep -o 'Version = "[^"]*"' main.go | cut -d'"' -f2)
DIST := dist
PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64

all: build

build:
	go build -o koligilo .

# tests: Go (routers, catalog) + pure plugin logic (Lua) + UI syntax
# + literals from panel controls == Sync.serialize (luaser_test.js)
# + gamepad editor logic (padmap_test.js: mapping, diffs, round-trip)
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

# KOReader settings map (web/koreader_opts.js) from sources pinned to a tag
koreader-opts:
	scripts/koreader-opts.sh $(TAG)

# server + two simulated readers over real HTTP
e2e:
	tests/run_e2e.sh

# binaries for all systems (Mac tested by hand, the rest built from the same code)
version-guard:
	@scripts/version-guard.sh

dist: version-guard plugin
	@mkdir -p $(DIST)
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=$$([ $$os = windows ] && echo .exe); \
		out=$(DIST)/koligilo-$(VERSION)-$$os-$$arch$$ext; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w" -o $$out . && echo "  $$out"; \
	done

# Reproducible plugin ZIP (TASK-70): the same content = the same file byte for byte, on any
# machine. Files from the working copy (no .DS_Store or editor junk), fixed modification date,
# fixed order, UTC timezone, `zip -X` (no extra attributes: uid/gid, extended times).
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

# files for GitHub Releases under fixed names (releases/latest/download/… links
# on the site and in the README do not change between versions); the DMG is added from the Mac
release-files: dist
	@mkdir -p $(DIST)/release
	cp $(DIST)/koligilo-$(VERSION)-windows-amd64.exe $(DIST)/release/koligilo-windows-amd64.exe
	cp $(DIST)/koligilo-$(VERSION)-linux-amd64 $(DIST)/release/koligilo-linux-amd64
	cp $(DIST)/koligilo-$(VERSION)-linux-arm64 $(DIST)/release/koligilo-linux-arm64
	cp $(DIST)/koligilo.koplugin-$(VERSION).zip $(DIST)/release/koligilo.koplugin.zip
	@test -f $(DIST)/koligilo-$(VERSION).dmg && cp $(DIST)/koligilo-$(VERSION).dmg $(DIST)/release/koligilo.dmg || echo "  brak $(DIST)/koligilo-$(VERSION).dmg — zbuduj na Macu: make mac-app NOTARIZE=1"
	@$(MAKE) --no-print-directory release-sums

# sha256 sums of all release files (sha256sum format: "<hex>  <name>"), exactly what
# parseSums in selfupdate.go reads when downloading updates. Generated from what is in dist/release,
# so the DMG must be there (make mac-app NOTARIZE=1 before release-files), otherwise the file does not include it.
release-sums:
	@cd $(DIST)/release && rm -f SHA256SUMS && \
	files=$$(ls -1 | LC_ALL=C sort) && \
	if command -v sha256sum >/dev/null 2>&1; then sha256sum $$files; else shasum -a 256 $$files; fi > SHA256SUMS && \
	echo "  $(DIST)/release/SHA256SUMS ($$(wc -l < SHA256SUMS | tr -d ' ') plików)"

# koligilo.app + .dmg (macOS only: swiftc, lipo, iconutil, hdiutil; Sparkle from scripts/sparkle-fetch.sh).
# NOTARIZE=1: Developer ID + notarization + appcast (requires macapp/sparkle_ed_public.txt); the release is done by
# scripts/mac-release.sh. Other variables (VERSION, BUILD, NO_NOTARY, NO_SPARKLE…) are described in scripts/mac-app.sh.
mac-app: version-guard
	NOTARIZE=$(NOTARIZE) scripts/mac-app.sh

clean:
	rm -rf koligilo $(DIST)

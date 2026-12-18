#!/bin/bash
# Pilnuje numerów wersji (zasada: dwa różne buildy nigdy pod tym samym numerem).
#   0) numer ma postać X.Y.Z albo X.Y.Z-beta.N (kanał beta);
#   1) wersja jest taka sama w main.go, plugin/koligilo.koplugin/_meta.lua i nagłówku „Stan” docs/ARCHITEKTURA.md;
#   2) jeśli tag v<wersja> już istnieje, kod (poza backlog/, libraro/, docs/, *.md) nie może się od niego różnić —
#      inaczej to byłby inny build pod starym numerem: podbij wersję.
# Wołane z `make version-guard`, `make dist`, `make mac-app` i scripts/mac-app.sh (tam tylko gdy jest .git;
# build z `git archive` nie ma historii, więc sprawdź wcześniej w repo: `make version-guard`).
# ALLOW_SAME_VERSION=1 wyłącza punkt 2 (np. ponowna budowa dokładnie z taga).
set -euo pipefail
cd "$(dirname "$0")/.."
die() { echo "version-guard: $*" >&2; exit 1; }
V_GO=$(grep -o 'Version = "[^"]*"' main.go | cut -d'"' -f2)
V_LUA=$(grep -o 'version *= *"[^"]*"' plugin/koligilo.koplugin/_meta.lua | head -1 | cut -d'"' -f2)
V_DOC=$(grep -o '^## Stan ([^)]*)' docs/ARCHITEKTURA.md | head -1 | sed 's/.*(\(.*\))/\1/')
[ -n "$V_GO" ] && [ "$V_GO" = "$V_LUA" ] && [ "$V_GO" = "$V_DOC" ] ||
  die "niespójne wersje: main.go=$V_GO, _meta.lua=$V_LUA, docs/ARCHITEKTURA.md=$V_DOC — ustaw wszędzie ten sam numer."
# numer to X.Y.Z albo X.Y.Z-beta.N (kanał beta, TASK-98); inne przyrostki odrzucają parsery wersji
# w serwerze, panelu i wtyczce, więc czytniki nigdy by takiej wersji nie zaproponowały
[[ $V_GO =~ ^[0-9]+\.[0-9]+\.[0-9]+(-beta\.[1-9][0-9]{0,2})?$ ]] ||
  die "numer wersji „$V_GO” musi mieć postać X.Y.Z albo X.Y.Z-beta.N (N = 1..999)."
if [ -z "${ALLOW_SAME_VERSION:-}" ] && [ -e .git ] && git rev-parse -q --verify "refs/tags/v$V_GO" >/dev/null; then
  if ! git diff --quiet "v$V_GO" -- . ':!backlog' ':!libraro' ':!docs' ':!*.md' ':!scripts/__pycache__'; then
    echo "version-guard: kod różni się od taga v$V_GO, a wersja nadal $V_GO. Zmienione pliki:" >&2
    git diff --stat "v$V_GO" -- . ':!backlog' ':!libraro' ':!docs' ':!*.md' ':!scripts/__pycache__' | tail -6 >&2
    die "podbij wersję (main.go, _meta.lua, docs/ARCHITEKTURA.md) przed budową."
  fi
fi
echo "version-guard: $V_GO OK"

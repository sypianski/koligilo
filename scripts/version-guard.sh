#!/bin/bash
# Guards version numbers (rule: two different builds never under the same number).
#   0) the number has the form X.Y.Z or X.Y.Z-beta.N (beta channel);
#   1) the version is the same in main.go, plugin/koligilo.koplugin/_meta.lua and the "Stan" heading of docs/ARCHITEKTURA.md;
#   2) if tag v<version> already exists, the code (except backlog/, libraro/, docs/, *.md) must not differ from it --
#      otherwise it would be a different build under an old number: bump the version.
# Called from `make version-guard`, `make dist`, `make mac-app` and scripts/mac-app.sh (there only when .git exists;
# a `git archive` build has no history, so check earlier in the repo: `make version-guard`).
# ALLOW_SAME_VERSION=1 disables point 2 (e.g. rebuilding exactly from the tag).
set -euo pipefail
cd "$(dirname "$0")/.."
die() { echo "version-guard: $*" >&2; exit 1; }
V_GO=$(grep -o 'Version = "[^"]*"' main.go | cut -d'"' -f2)
V_LUA=$(grep -o 'version *= *"[^"]*"' plugin/koligilo.koplugin/_meta.lua | head -1 | cut -d'"' -f2)
V_DOC=$(grep -o '^## Stan ([^)]*)' docs/ARCHITEKTURA.md | head -1 | sed 's/.*(\(.*\))/\1/')
[ -n "$V_GO" ] && [ "$V_GO" = "$V_LUA" ] && [ "$V_GO" = "$V_DOC" ] ||
  die "niespójne wersje: main.go=$V_GO, _meta.lua=$V_LUA, docs/ARCHITEKTURA.md=$V_DOC — ustaw wszędzie ten sam numer."
# the number is X.Y.Z or X.Y.Z-beta.N (beta channel, TASK-98); other suffixes are rejected by the version parsers
# in the server, panel and plugin, so readers would never offer such a version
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

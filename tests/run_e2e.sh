#!/bin/bash
# E2E: a fresh koligilo server on a random port + two simulated readers,
# then migration to a second server (410 moved_to) and desktop mode
# (one `koligilo` process: panel on 127.0.0.1 + reader API separately).
set -euo pipefail
cd "$(dirname "$0")/.."
TMP=$(mktemp -d)
PIDS=()
trap 'kill "${PIDS[@]}" 2>/dev/null || true; rm -rf "$TMP"' EXIT
go build -o "$TMP/koligilo" .

serve() { # serve NAME -> starts a server, sets PORT_x and TOKEN_x (own rendezvous: since TASK-84 the default is koligilo.sypian.ski)
  local port=$((20000 + RANDOM % 20000))
  # Admin token: a server started without a terminal does not print it to the logs (TASK-70), so
  # we issue it with a separate command BEFORE the start (the data directory has a lock, see below).
  "$TMP/koligilo" admin-token --data "$TMP/$1" --out "$TMP/$1.tok" > /dev/null
  "$TMP/koligilo" serve --listen 127.0.0.1:$port --data "$TMP/$1" --public-url "http://127.0.0.1:$port" --rendezvous self > "$TMP/$1.out" 2>&1 &
  PIDS+=($!)
  for _ in $(seq 50); do curl -sf "http://127.0.0.1:$port/api/v1/ping" > /dev/null && break; sleep 0.1; done
  eval "PORT_$1=$port; TOKEN_$1=$(tr -d '\n' < "$TMP/$1.tok")"
}

serve a
# data directory lock (TASK-70): a second process on the same directory will not overwrite the server state
if "$TMP/koligilo" admin-token --data "$TMP/a" --out "$TMP/lock.tok" 2> "$TMP/lock.err"; then
  echo "  FAIL admin-token przy działającym serwerze powinien odmówić"; exit 1
fi
grep -q "inny proces" "$TMP/lock.err" || { echo "  FAIL brak czytelnego błędu blokady: $(cat "$TMP/lock.err")"; exit 1; }
echo "  ok   admin-token przy działającym serwerze: czytelna odmowa (blokada katalogu)"
if grep -q "kol-" "$TMP/a.out"; then echo "  FAIL token admina w logu serwera"; exit 1; fi
lua tests/e2e_test.lua "http://127.0.0.1:$PORT_a" "$TOKEN_a"

serve b
lua tests/e2e_move.lua "http://127.0.0.1:$PORT_a" "$TOKEN_a" "http://127.0.0.1:$PORT_b" "$TOKEN_b"

# --- desktop mode: `koligilo` without arguments (AC1/AC4) ---
echo "koligilo e2e: tryb komputera"
PP=$((20000 + RANDOM % 20000)); DP=$((PP + 1))
XDG_CONFIG_HOME="$TMP/cfg" HOME="$TMP/home" "$TMP/koligilo" --no-browser --port $PP --listen 127.0.0.1:$DP > "$TMP/desk.out" 2>&1 &
PIDS+=($!)
for _ in $(seq 50); do curl -sf "http://127.0.0.1:$DP/api/v1/ping" >/dev/null && break; sleep 0.1; done
H=(-H "X-Koligilo: 1" -H "Origin: http://127.0.0.1:$PP" -H "Content-Type: application/json")
fail=0
ok() { if eval "$2"; then echo "  ok   $1"; else echo "  FAIL $1"; fail=1; fi; }
CFG=$(curl -s "${H[@]}" "http://127.0.0.1:$PP/api/local/config")
ok "pierwsze uruchomienie: tryb komputera, API czytników działa" '[[ $CFG == *"\"mode\":\"local\""* && $CFG == *"\"device_up\":true"* ]]'
ok "dane w katalogu konfiguracji użytkownika" '[ -f "$TMP/cfg/koligilo/dane/state.json" ] || [ -f "$TMP/home/Library/Application Support/koligilo/dane/state.json" ]'
ok "API czytników: /api/admin/state → 404" '[ "$(curl -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:$DP/api/admin/state")" = 404 ]'
ok "API czytników: panel (/) → 404" '[ "$(curl -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:$DP/")" = 404 ]'
ok "panel z obcym Host → 403" '[ "$(curl -s -o /dev/null -w "%{http_code}" -H "Host: evil.example:$PP" "${H[@]}" "http://127.0.0.1:$PP/api/admin/state")" = 403 ]'
PAIR=$(curl -s -X POST -H "Content-Type: application/json" --data '{"name":"Kobo","model":"Kobo"}' "http://127.0.0.1:$DP/api/v1/pair")
PID_=$(echo "$PAIR" | grep -o '"id":"[0-9a-f]*"' | cut -d'"' -f4)
ok "czytnik prosi o parowanie przez API czytników" '[ -n "$PID_" ]'
ok "panel widzi prośbę bez tokenu admina" '[[ $(curl -s "${H[@]}" "http://127.0.0.1:$PP/api/admin/state") == *"$PID_"* ]]'
curl -s -X POST "${H[@]}" --data '{"approve":true}' "http://127.0.0.1:$PP/api/admin/pair/$PID_" >/dev/null
DTOK=$(curl -s "http://127.0.0.1:$DP/api/v1/pair/$PID_" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
ok "czytnik dostaje token i synchronizuje się z komputerem" '[ "$(curl -s -o /dev/null -w "%{http_code}" -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync")" = 200 ]'
# fonts in desktop mode (TASK-36): upload via the panel (multipart through guard), download via the reader API
printf '\000\001\000\000%0300d' 0 > "$TMP/Moja.ttf"
FUP=$(curl -s "${H[@]:0:4}" -F "file=@$TMP/Moja.ttf" "http://127.0.0.1:$PP/api/admin/fonts")
FSHA=$(echo "$FUP" | grep -o '"sha256":"[0-9a-f]*"' | head -1 | cut -d'"' -f4)
ok "czcionki (komputer): panel przyjmuje wgranie" '[ ${#FSHA} = 64 ]'
ok "czcionki (komputer): bez zgody czytnika brak listy" '[[ $(curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync") != *"\"fonts\""* ]]'
ok "czcionki (komputer): za zgodą czytnik dostaje listę" '[[ $(curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync?fonts_allowed=1") == *"/api/v1/fonts/$FSHA"* ]]'
ok "czcionki (komputer): pobranie identyczne z wgranym" 'curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/fonts/$FSHA" | cmp -s - "$TMP/Moja.ttf"'
ok "czcionki (komputer): nasłuch czytników nie wystawia panelu czcionek" '[ "$(curl -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:$DP/api/admin/fonts")" = 404 ]'
# font preview and family assignment (TASK-38): bytes through the panel, disabling a family removes it from the reader's target
ok "czcionki (komputer): panel oddaje bajty do podglądu" 'curl -s "${H[@]:0:4}" "http://127.0.0.1:$PP/api/admin/fonts/$FSHA/file" | cmp -s - "$TMP/Moja.ttf"'
curl -s "${H[@]:0:4}" -H "Content-Type: application/json" -d '{"device":"*","family":"Moja","on":false}' "http://127.0.0.1:$PP/api/admin/fonts/assign" >/dev/null
ok "czcionki (komputer): wyłączona rodzina znika z celu czytnika" '[[ $(curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync?fonts_allowed=1") != *"/api/v1/fonts/$FSHA"* ]]'
curl -s "${H[@]:0:4}" -H "Content-Type: application/json" -d '{"device":"*","family":"Moja","on":true}' "http://127.0.0.1:$PP/api/admin/fonts/assign" >/dev/null
ok "czcionki (komputer): włączona rodzina wraca do celu" '[[ $(curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync?fonts_allowed=1") == *"/api/v1/fonts/$FSHA"* ]]'
# koligilo self-update (TASK-39): offered only with reader consent, checksum matches the served zip
SUINFO=$(curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync?self_update=1")
SUSHA=$(echo "$SUINFO" | grep -o '"self_update":{[^}]*}' | grep -o '"sha256":"[0-9a-f]*"' | cut -d'"' -f4)
ok "samoaktualizacja (komputer): bez zgody brak wskazania" '[[ $(curl -s -H "Authorization: Bearer $DTOK" "http://127.0.0.1:$DP/api/v1/sync") != *"self_update"* ]]'
ok "samoaktualizacja (komputer): za zgodą wskazanie z sumą" '[ ${#SUSHA} = 64 ]'
ok "samoaktualizacja (komputer): suma zgadza się z zipem z nasłuchu czytników" '[ "$(curl -s "http://127.0.0.1:$DP/koligilo.koplugin.zip" | sha256sum | cut -d" " -f1)" = "$SUSHA" ]'
exit $fail

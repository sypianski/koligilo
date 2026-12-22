-- End-to-end test: a real koligilo server + the real sync.lua, two
-- simulated readers talking over HTTP (curl).
--   lua tests/e2e_test.lua http://127.0.0.1:PORT <admin-token>
package.path = "plugin/koligilo.koplugin/?.lua;tests/?.lua;" .. package.path
local Sync = require("sync")
local J = require("json_mini")

local SERVER, ADMIN = arg[1], arg[2]
local passed, failed = 0, 0
local function check(name, cond, extra)
    if cond then passed = passed + 1; print("  ok   " .. name)
    else failed = failed + 1; print("  FAIL " .. name .. (extra and (" — " .. tostring(extra)) or "")) end
end

local function sh_quote(s) return "'" .. s:gsub("'", "'\\''") .. "'" end

local function http(method, path, token, body)
    local cmd = "curl -s -o /dev/stdout -w '\\n%{http_code}' -X " .. method
    if token then cmd = cmd .. " -H " .. sh_quote("Authorization: Bearer " .. token) end
    if body then cmd = cmd .. " -H 'Content-Type: application/json' --data-binary " .. sh_quote(J.encode(body)) end
    local p = io.popen(cmd .. " " .. sh_quote(SERVER .. path))
    local out = p:read("a"); p:close()
    local text, code = out:match("^(.*)\n(%d+)$")
    return tonumber(code), text ~= "" and J.decode(text) or nil
end

-- simulated reader: in-memory files + base + token
local function Device(name, files)
    return { name = name, files = files, base = {} }
end

local function pair(dev)
    local c, d = http("POST", "/api/v1/pair", nil, { name = dev.name, model = dev.name, platform = "Test", ko_version = "v2026.07" })
    assert(c == 200 and d.code, "pair start")
    local _, st = http("GET", "/api/admin/state", ADMIN)
    local found
    for _, p in ipairs(st.pending) do if p.id == d.id then found = p end end
    check(dev.name .. ": prośba widoczna w panelu z tym samym kodem", found and found.code == d.code)
    local c2 = http("POST", "/api/admin/pair/" .. d.id, ADMIN, { approve = true })
    check(dev.name .. ": zatwierdzenie w panelu", c2 == 200)
    local c3, r = http("GET", "/api/v1/pair/" .. d.id)
    check(dev.name .. ": czytnik odbiera token", c3 == 200 and r.status == "approved" and r.token)
    dev.token, dev.id = r.token, r.device_id
    -- TASK-83: a lost response does not lose the token -- the same one until first use
    local c4, r4 = http("GET", "/api/v1/pair/" .. d.id)
    check(dev.name .. ": ponowny odbiór daje ten sam token", c4 == 200 and r4.token == r.token)
    http("GET", "/api/v1/sync", dev.token)
    check(dev.name .. ": po pierwszym użyciu tokenu prośby już nie ma", (http("GET", "/api/v1/pair/" .. d.id)) == 404)
end

-- exactly the same order as Koligilo:sync in main.lua
local function sync(dev)
    local c, remote = http("GET", "/api/v1/sync", dev.token)
    assert(c == 200, "sync GET " .. tostring(c))
    local plan = Sync.plan(remote.entries, dev.files, dev.base, remote)
    assert(not Sync.suspicious(plan, dev.base), "suspicious")
    local body = { received = 0, note = "e2e" }
    if next(plan.upload) then body.set = plan.upload end
    if #plan.delete > 0 then body.delete = plan.delete end
    local c2, resp = http("POST", "/api/v1/sync", dev.token, body)
    assert(c2 == 200, "sync POST " .. tostring(c2))
    for _, id in ipairs(resp.rejected or {}) do plan.base[id] = dev.base[id] end
    local _, n = Sync.applyPlan(plan, dev.files)
    dev.base = plan.base
    return plan, n, resp
end

local R = "settings.reader.lua"
print("koligilo e2e @ " .. SERVER)

local kobo = Device("Kobo Libra", {
    [R] = { exists = true, data = {
        footer = { time = true, battery = true, toc_markers = true },
        copt_line_spacing = 110, copt_font_size = 24, device_id = "kobo-1", home_dir = "/mnt/onboard",
        dicts_order = { "Kazimirski", "PWN", "Wiktionary" },
        statistics = { calendar_start_day_of_week = 2, sync_server = { type = "webdav" } },
    } },
    ["settings/wallabag.lua"] = { exists = true, data = { wallabag = {
        server_url = "https://wb.example", username = "jakub", password = "sekret", directory = "/mnt/onboard/wallabag" } } },
    ["settings/gestures.lua"] = { exists = true, data = { gesture_reader = { tap_top_left_corner = { toggle_frontlight = true } } } },
})
local pixel = Device("Pixel 8a", {
    [R] = { exists = true, data = { footer = { time = false }, copt_line_spacing = 100, copt_font_size = 18,
        device_id = "pixel-1", home_dir = "/sdcard/Books" } },
    ["settings/wallabag.lua"] = { exists = false, data = {} },
    ["settings/gestures.lua"] = { exists = false, data = {} },
})

print("[parowanie]")
pair(kobo)
pair(pixel)

print("[1. synchronizacja Kobo — pierwsze urządzenie wysyła]")
local p1 = sync(kobo)
local nup = 0; for _ in pairs(p1.upload) do nup = nup + 1 end
check("Kobo wysłał ustawienia (" .. nup .. ")", nup >= 6, nup)
check("Kobo nie wysłał copt_font_size (grupa „układ” domyślnie off)", p1.upload[R .. "#copt_font_size"] == nil)
check("Kobo nie wysłał wallabag.directory", p1.upload["settings/wallabag.lua|wallabag.directory"] == nil)

print("[2. Pixel przyjmuje wspólne]")
local _, n2 = sync(pixel)
local P = pixel.files[R].data
check("Pixel: stopka z Kobo", P.footer.time == true and P.footer.toc_markers == true)
check("Pixel: interlinia z Kobo", P.copt_line_spacing == 110)
check("Pixel: kolejność słowników (tablica zostaje tablicą)", P.dicts_order and P.dicts_order[1] == "Kazimirski" and #P.dicts_order == 3)
check("Pixel: konto Wallabag bez wpisywania", pixel.files["settings/wallabag.lua"].data.wallabag.password == "sekret")
check("Pixel: folder Wallabag NIE przeniesiony", pixel.files["settings/wallabag.lua"].data.wallabag.directory == nil)
check("Pixel: własny rozmiar czcionki zostaje", P.copt_font_size == 18)
check("Pixel: device_id i home_dir nietknięte", P.device_id == "pixel-1" and P.home_dir == "/sdcard/Books")
check("Pixel: gesty z Kobo", pixel.files["settings/gestures.lua"].data.gesture_reader.tap_top_left_corner.toggle_frontlight == true)
check("Pixel: liczba zmian > 0 (prośba o restart)", n2 > 0, n2)

print("[3. panel wyłącza gesty na Pixelu, Pixel zmienia interlinię]")
local c = http("POST", "/api/admin/devices/" .. pixel.id .. "/groups", ADMIN, { group = "gesty", on = false })
check("wyłączenie grupy w panelu", c == 200)
P.copt_line_spacing = 125
pixel.files["settings/gestures.lua"].data.gesture_reader.tap_top_left_corner = { show_menu = true }
local p3 = sync(pixel)
check("Pixel wysłał interlinię", p3.upload[R .. "#copt_line_spacing"] == "125")
check("Pixel NIE wysłał gestów (grupa off)", p3.upload["settings/gestures.lua|gesture_reader"] == nil)
local _, n4 = sync(kobo)
check("Kobo przyjął interlinię z Pixela", kobo.files[R].data.copt_line_spacing == 125)
check("Kobo zachował swoje gesty", kobo.files["settings/gestures.lua"].data.gesture_reader.tap_top_left_corner.toggle_frontlight == true)

print("[4. usunięcie propaguje się]")
kobo.files[R].data.dicts_order = nil
local p5 = sync(kobo)
check("Kobo wysłał usunięcie", p5.delete[1] == R .. "|dicts_order", p5.delete[1])
sync(pixel)
check("Pixel usunął dicts_order", pixel.files[R].data.dicts_order == nil)

print("[5. serwer odrzuca zapis spoza włączonych grup i klucze urządzenia]")
local _, resp = http("POST", "/api/v1/sync", pixel.token, { set = {
    ["settings/gestures.lua|gesture_reader"] = "{}", [R .. "|device_id"] = '"hack"' } })
local rej = {}; for _, id in ipairs(resp.rejected or {}) do rej[id] = true end
check("odrzucone: gesty (grupa off)", rej["settings/gestures.lua|gesture_reader"])
check("odrzucone: device_id (spoza katalogu)", rej[R .. "|device_id"])

print("[6. panel: sekrety ukryte, zapomnienie unieważnia token]")
local _, st = http("GET", "/api/admin/state", ADMIN)
local leaked = false
for _, v in ipairs(st.values) do if v.preview and v.preview:find("sekret") then leaked = true end end
check("hasło Wallabag nie wycieka do panelu", not leaked)
check("bez tokenu admina: 401", (http("GET", "/api/admin/state", "zly")) == 401)
http("DELETE", "/api/admin/devices/" .. pixel.id, ADMIN)
check("zapomniane urządzenie dostaje 401", (http("GET", "/api/v1/sync", pixel.token)) == 401)

print("[7. parowanie kodem przez punkt kontaktowy]")
local c1, rvs = http("POST", "/api/v1/rv", nil, { name = "Bigme HiBreak", model = "HiBreak", platform = "Android", ko_version = "v2026.07.1" })
check("czytnik dostaje 6-cyfrowy kod", c1 == 200 and rvs.code and #rvs.code == 6, rvs and rvs.code)
local c2, w1 = http("GET", "/api/v1/rv/" .. rvs.id)
check("przed wpisaniem kodu: czeka", c2 == 200 and w1.status == "waiting")
local c3, info = http("GET", "/api/admin/rv/" .. rvs.code:sub(1, 3) .. "%20" .. rvs.code:sub(4), ADMIN)
check("panel widzi czytnik pod kodem (ze spacją)", c3 == 200 and info.name == "Bigme HiBreak", c3)
check("lookup bez tokenu admina: 401", (http("GET", "/api/admin/rv/" .. rvs.code)) == 401)
local c4 = http("POST", "/api/admin/rv/" .. rvs.code .. "/claim", ADMIN)
check("panel przejmuje kod", c4 == 200, c4)
local c5, ready = http("GET", "/api/v1/rv/" .. rvs.id)
check("czytnik odbiera adres i klucz", c5 == 200 and ready.status == "ready" and ready.token and ready.server:match("^http"), c5)
local c5b, ready2 = http("GET", "/api/v1/rv/" .. rvs.id)
check("ponowny odbiór daje ten sam klucz (TASK-83)", c5b == 200 and ready2.token == ready.token)
local bigme = Device("Bigme", { [R] = { exists = true, data = { footer = { time = true } } } })
bigme.token, bigme.id = ready.token, ready.device_id
local pb = sync(bigme)
check("czytnik z kodu synchronizuje się kluczem", pb ~= nil)
check("kod po użyciu nie działa (409 „użyty”)", (http("GET", "/api/admin/rv/" .. rvs.code, ADMIN)) == 409)
local blocked = false
for i = 1, 12 do
    local cc = http("GET", "/api/admin/rv/00000" .. (i % 10), ADMIN)
    if cc == 429 then blocked = true break end
end
check("seria złych kodów → blokada 429", blocked)

print("[8. konta wpisane w panelu]")
-- Bigme has an old KOReader: kosync in settings.reader.lua under "kosync". main.lua
-- passes this table as settings/kosync.lua -> settings (the same reference).
local oldKosync = { sync_forward = 1, auto_sync = false }
bigme.files[R].data.kosync = oldKosync
bigme.files["settings/kosync.lua"] = { exists = true, data = { settings = oldKosync } }
-- ...and a Dropbox account broken by the KOReader session (short-lived token)
bigme.files[R].data.statistics = { sync_server = { type = "dropbox", name = "Dropbox", address = "K:S",
    password = "krotki", url = "/", username = true } }
sync(bigme)
local _, stAfter = http("GET", "/api/admin/state", ADMIN)
local leaked = false
for _, v in ipairs(stAfter.values) do
    if v.id == R .. "|statistics.sync_server" and (v.from or ""):find("Bigme", 1, true) then leaked = true end
end
check("token sesji Dropbox nie trafia na serwer", not leaked)

check("panel: kosync", (http("PUT", "/api/admin/accounts/kosync", ADMIN,
    { server = "https://sync.example.com", username = "jakub", password = "tajne" })) == 200)
check("panel: konto WebDAV", (http("POST", "/api/admin/accounts/cloud", ADMIN, { index = -1, type = "webdav",
    name = "Koofr", address = "https://app.koofr.net/dav/Koofr", username = "a@b.pl", password = "p1", folder = "/" })) == 200)
check("panel: statystyki na Koofr", (http("PUT", "/api/admin/accounts/target/statystyki", ADMIN,
    { account = 0, folder = "/koreader" })) == 200)
local _, acc = http("GET", "/api/admin/accounts", ADMIN)
check("GET kont bez haseł", acc.kosync.has_password and not J.encode(acc):find("p1", 1, true))

sync(bigme)
check("stary KOReader: kosync w settings.reader.lua (w miejscu)",
    bigme.files[R].data.kosync == oldKosync and oldKosync.username == "jakub"
    and oldKosync.userkey == "77f869401de682f60e0e749493ab793d" and oldKosync.sync_forward == 1, J.encode(oldKosync))
local ss = bigme.files[R].data.statistics.sync_server
check("statystyki: konto z panelu zastępuje token sesji",
    ss.type == "webdav" and ss.password == "p1" and ss.url == "/koreader" and ss.username == "a@b.pl", J.encode(ss))
check("konta w chmurze: lista na czytniku",
    bigme.files["settings/cloudstorage.lua"].data.cs_servers[1].name == "Koofr")

print("[9. panel: zmiana z panelu trafia na czytnik, usunięcie nie wraca]")
local ID9 = R .. "|toc_items_per_page"
check("panel: zapis wartości przez /api/admin/values", (http("POST", "/api/admin/values", ADMIN, { set = { [ID9] = "42" } })) == 200)
sync(kobo)
check("Kobo pobrał wartość z panelu", kobo.files[R].data.toc_items_per_page == 42, kobo.files[R].data.toc_items_per_page)
sync(bigme)
check("Bigme pobrał wartość z panelu", bigme.files[R].data.toc_items_per_page == 42, bigme.files[R].data.toc_items_per_page)

check("panel: usunięcie wartości przez /api/admin/values", (http("POST", "/api/admin/values", ADMIN, { delete = { ID9 } })) == 200)
sync(kobo)
check("Kobo usunął wartość po delete z panelu", kobo.files[R].data.toc_items_per_page == nil)

-- Bigme still has the old value locally (it has not synced since the deletion) --
-- the tombstone from the panel must win, and not be overwritten by a "change" read
-- as identical to its own (stale) base.
local c9, resp9 = http("GET", "/api/v1/sync", bigme.token)
local found9 = false
for _, d in ipairs(resp9.deleted or {}) do if d == ID9 then found9 = true end end
check("serwer zgłasza usunięcie drugiemu czytnikowi", c9 == 200 and found9)
sync(bigme)
check("Bigme usunął wartość, nie wskrzesił jej", bigme.files[R].data.toc_items_per_page == nil, bigme.files[R].data.toc_items_per_page)

print("[9b. padmap z panelu trafia na czytnik; enabled i układ zostają lokalne (TASK-25)]")
local KP = "settings/kopad.lua"
local PADMAP = KP .. "|padmap"
kobo.files[KP] = { exists = true, data = { enabled = true } }  -- Kobo has KOPad enabled locally
bigme.files[KP] = { exists = true, data = { enabled = false } }
for _, dev in ipairs({ kobo, bigme }) do
    check(dev.name .. ": włączenie grupy kopad w panelu", (http("POST", "/api/admin/devices/" .. dev.id .. "/groups", ADMIN,
        { group = "kopad", on = true })) == 200)
end
-- with the valve layout (TASK-26): the server accepts it, the reader gets it byte for byte
local PADLIT = '{["layouts"]={["nintendo"]={["east"]="b",["south"]="a"},["valve"]={["back"]="start",["start"]="select"},["xbox"]={["ltrigger"]="rt",["rtrigger"]="lt"}},["version"]=1}'
check("panel: zły padmap (nieznana rola) → 400", (http("POST", "/api/admin/values", ADMIN,
    { set = { [PADMAP] = '{["layouts"]={["xbox"]={["south"]="none"}},["version"]=1}' } })) == 400)
check("panel: nieznany układ (steamdeck) → 400", (http("POST", "/api/admin/values", ADMIN,
    { set = { [PADMAP] = '{["layouts"]={["steamdeck"]={}},["version"]=1}' } })) == 400)
check("panel: zapis padmap", (http("POST", "/api/admin/values", ADMIN, { set = { [PADMAP] = PADLIT } })) == 200)
local pk = sync(kobo)
local K = kobo.files[KP].data
check("Kobo: padmap z panelu (version liczbą, klucze tekstowe)", K.padmap and K.padmap.version == 1
    and K.padmap.layouts.nintendo.south == "a" and K.padmap.layouts.nintendo.east == "b"
    and K.padmap.layouts.xbox.ltrigger == "rt" and K.padmap.layouts.xbox.rtrigger == "lt"
    and K.padmap.layouts.valve.back == "start" and K.padmap.layouts.valve.start == "select", J.encode(K))
check("Kobo: własne enabled nietknięte", K.enabled == true)
check("Kobo NIE wysłał enabled", pk.upload[KP .. "|enabled"] == nil and pk.upload[KP .. "#enabled"] == nil)
local pb9 = sync(bigme)
local B = bigme.files[KP].data
check("Bigme: padmap z panelu", B.padmap and B.padmap.version == 1 and B.padmap.layouts.xbox.ltrigger == "rt"
    and B.padmap.layouts.valve.back == "start")
check("Bigme: własne enabled=false NIE przestawione przez Kobo", B.enabled == false)
check("Bigme NIE wysłał enabled", pb9.upload[KP .. "|enabled"] == nil)
local p9k = sync(kobo)
check("Kobo po drugiej synchronizacji nic nie wysyła (literał bajt w bajt)", p9k.upload[PADMAP] == nil and #p9k.delete == 0)
check("panel: usunięcie padmap (brak nadpisań)", (http("POST", "/api/admin/values", ADMIN, { delete = { PADMAP } })) == 200)
sync(kobo); sync(bigme)
check("Kobo usunął padmap, enabled zostaje", kobo.files[KP].data.padmap == nil and kobo.files[KP].data.enabled == true)
check("Bigme usunął padmap, enabled zostaje", bigme.files[KP].data.padmap == nil and bigme.files[KP].data.enabled == false)

-- plugins (TASK-8): consent from the reader, plan, download and own sha256 --------------
local function run(cmd) local p = io.popen(cmd); local s = p:read("a"); p:close(); return s end
local ptmp = run("mktemp -d"):gsub("%s+$", "")
os.execute("mkdir -p " .. sh_quote(ptmp .. "/e2e.koplugin"))
local mf = io.open(ptmp .. "/e2e.koplugin/_meta.lua", "w"); mf:write('return { name = "e2e", version = "0.1" }\n'); mf:close()
mf = io.open(ptmp .. "/e2e.koplugin/main.lua", "w"); mf:write("return {}\n"); mf:close()
os.execute("cd " .. sh_quote(ptmp) .. " && zip -qr e2e.zip e2e.koplugin")
local up = J.decode(run("curl -s -H " .. sh_quote("Authorization: Bearer " .. ADMIN) .. " -F file=@"
    .. sh_quote(ptmp .. "/e2e.zip") .. " " .. sh_quote(SERVER .. "/api/admin/plugins")))
local psha = up and up.plugin and up.plugin.sha256
check("wtyczki: upload do magazynu", psha and #psha == 64, up and up.error)
check("wtyczki: przypisanie do Kobo", (http("POST", "/api/admin/devices/" .. kobo.id .. "/plugins", ADMIN,
    { plugins = { ["e2e.koplugin"] = psha } })) == 200)
local _, noconsent = http("GET", "/api/v1/sync", kobo.token)
check("wtyczki: bez zgody czytnika brak pola plugins", noconsent.plugins == nil)
local function dl(token, url)
    local o = run("curl -s -D " .. sh_quote(ptmp .. "/h") .. " -o " .. sh_quote(ptmp .. "/dl.zip") .. " -w '%{http_code}' -H "
        .. sh_quote("Authorization: Bearer " .. token) .. " " .. sh_quote(SERVER .. url))
    return tonumber(o)
end
check("wtyczki: bez zgody pobranie 403", dl(kobo.token, "/api/v1/plugins/" .. psha .. ".zip") == 403)
local _, consent = http("GET", "/api/v1/sync?plugins_allowed=1", kobo.token)
local pplan = Sync.pluginPlan(consent.plugins, { ["koligilo.koplugin"] = { managed = false } })
check("wtyczki: plan install z odpowiedzi serwera", #pplan.install == 1 and pplan.install[1].dir == "e2e.koplugin"
    and pplan.install[1].version == "0.1" and #pplan.invalid == 0)
check("wtyczki: pobranie 200", dl(kobo.token, pplan.install[1].url) == 200)
local got = run("sha256sum " .. sh_quote(ptmp .. "/dl.zip")):match("^(%x+)")
check("wtyczki: sha256 pobranych bajtów == sha z sync", got == pplan.install[1].sha256)
check("wtyczki: Bigme (nieprzypisany) dostaje 403", dl(bigme.token, pplan.install[1].url) == 403)
local crep = http("POST", "/api/v1/sync", kobo.token, { received = 0, note = "e2e", plugins = {
    installed = { { dir = "e2e.koplugin", name = "e2e", version = "0.1", managed = true, sha256 = psha },
        { dir = "koligilo.koplugin", name = "koligilo", managed = false } },
    results = { { dir = "e2e.koplugin", sha256 = psha, action = "install", status = "ok" } } } })
check("wtyczki: raport inwentarza przyjęty", crep == 200)
local pempty = Sync.pluginPlan({}, { ["e2e.koplugin"] = { managed = true, sha256 = psha }, ["koligilo.koplugin"] = { managed = false } })
check("wtyczki: pusty stan docelowy → usuń tylko zarządzaną", #pempty.remove == 1 and pempty.remove[1].dir == "e2e.koplugin")

-- TASK-13: the reader sends a manually installed plugin to the server; it does not
-- go anywhere without admin approval in the panel.
os.execute("mkdir -p " .. sh_quote(ptmp .. "/kopad.koplugin"))
mf = io.open(ptmp .. "/kopad.koplugin/_meta.lua", "w"); mf:write('return { name = "kopad", version = "9.9" }\n'); mf:close()
mf = io.open(ptmp .. "/kopad.koplugin/main.lua", "w"); mf:write("return {}\n"); mf:close()
os.execute("cd " .. sh_quote(ptmp) .. " && zip -qr kopad.zip kopad.koplugin")
local devup = J.decode(run("curl -s -H " .. sh_quote("Authorization: Bearer " .. kobo.token)
    .. " -H 'Content-Type: application/zip' --data-binary @" .. sh_quote(ptmp .. "/kopad.zip")
    .. " " .. sh_quote(SERVER .. "/api/v1/plugins")))
local dsha = devup and devup.plugin and devup.plugin.sha256
check("wtyczki z urządzenia: upload przyjęty, approved=false", dsha and #dsha == 64
    and devup.plugin.source == "urządzenie" and devup.plugin.approved == false, devup and devup.error)
check("wtyczki z urządzenia: przypisanie przed akceptacją odrzucone", (http("POST", "/api/admin/devices/" .. bigme.id .. "/plugins",
    ADMIN, { plugins = { ["kopad.koplugin"] = dsha } })) == 400)
check("wtyczki z urządzenia: zły token przy uploadzie → 401", tonumber(run("curl -s -o /dev/null -w '%{http_code}' -H "
    .. sh_quote("Authorization: Bearer zly-token") .. " -H 'Content-Type: application/zip' --data-binary @"
    .. sh_quote(ptmp .. "/kopad.zip") .. " " .. sh_quote(SERVER .. "/api/v1/plugins"))) == 401)
check("wtyczki z urządzenia: akceptacja w panelu", (http("POST", "/api/admin/plugins/" .. dsha .. "/approve", ADMIN)) == 200)
check("wtyczki z urządzenia: przypisanie po akceptacji działa", (http("POST", "/api/admin/devices/" .. bigme.id .. "/plugins",
    ADMIN, { plugins = { ["kopad.koplugin"] = dsha } })) == 200)
local _, bplan = http("GET", "/api/v1/sync?plugins_allowed=1", bigme.token)
local bfound = false
for _i, p in ipairs(bplan.plugins or {}) do if p.dir == "kopad.koplugin" and p.sha256 == dsha then bfound = true end end
check("wtyczki z urządzenia: drugi czytnik ją widzi w sync po akceptacji", bfound, bplan and J.encode(bplan))

-- fonts (TASK-36): panel -> store -> two readers; plan from the real sync.lua
local ftmp = run("mktemp -d"):gsub("%s+$", "")
local fh = io.open(ftmp .. "/Charis.ttf", "wb"); fh:write("\0\1\0\0" .. ("x"):rep(300)); fh:close()
local fup = J.decode(run("curl -s -H " .. sh_quote("Authorization: Bearer " .. ADMIN) .. " -F file=@"
    .. sh_quote(ftmp .. "/Charis.ttf") .. " " .. sh_quote(SERVER .. "/api/admin/fonts")))
local fsha = fup and fup.font and fup.font.sha256
check("czcionki: upload z panelu", fsha and #fsha == 64 and fup.font.approved == true, fup and fup.error)
local _, fnone = http("GET", "/api/v1/sync", kobo.token)
check("czcionki: bez zgody brak pola fonts", fnone.fonts == nil)
local _, fcons = http("GET", "/api/v1/sync?fonts_allowed=1", kobo.token)
local fplan = Sync.fontPlan(fcons.fonts, {}, {})
check("czcionki: plan install z odpowiedzi serwera", #fplan.install == 1 and fplan.install[1].file == "Charis.ttf" and #fplan.invalid == 0)
local fcode = tonumber(run("curl -s -o " .. sh_quote(ftmp .. "/dl.ttf") .. " -w '%{http_code}' -H "
    .. sh_quote("Authorization: Bearer " .. kobo.token) .. " " .. sh_quote(SERVER .. fplan.install[1].url)))
check("czcionki: pobranie 200 i zgodne sha256", fcode == 200
    and run("sha256sum " .. sh_quote(ftmp .. "/dl.ttf")):match("^(%x+)") == fplan.install[1].sha256)
check("czcionki: Bigme bez zgody dostaje 403", tonumber(run("curl -s -o /dev/null -w '%{http_code}' -H "
    .. sh_quote("Authorization: Bearer " .. bigme.token) .. " " .. sh_quote(SERVER .. fplan.install[1].url))) == 403)
local _, bf = http("GET", "/api/v1/sync?fonts_allowed=1", bigme.token)
check("czcionki: drugi czytnik za zgodą dostaje tę samą", #Sync.fontPlan(bf.fonts, {}, {}).install == 1)
check("czcionki: raport inwentarza przyjęty", (http("POST", "/api/v1/sync", kobo.token, { received = 0, note = "e2e",
    fonts = { reported = true, installed = { { file = "Charis.ttf", sha256 = fsha } } } })) == 200)
local _, fst = http("GET", "/api/admin/state", ADMIN)
local seen
for _i, d in ipairs(fst.devices) do if d.id == kobo.id and d.font_inventory then seen = d.font_inventory[1] end end
check("czcionki: panel widzi zainstalowaną na Kobo i zgodę", seen and seen.file == "Charis.ttf" and #fst.fonts == 1)
check("czcionki: usunięcie w panelu", (http("DELETE", "/api/admin/fonts/" .. fsha, ADMIN)) == 200)
local _, fgone = http("GET", "/api/v1/sync?fonts_allowed=1", kobo.token)
check("czcionki: po usunięciu plan zdejmuje zarządzaną", #Sync.fontPlan(fgone.fonts, { ["Charis.ttf"] = fsha }, { ["Charis.ttf"] = 301 }).remove == 1)
os.execute("rm -rf " .. sh_quote(ftmp))

-- dictionaries (TASK-55): panel (a real StarDict ZIP with a suspicious .lua) -> store -> two readers
local dtmp = run("mktemp -d"):gsub("%s+$", "")
os.execute("mkdir -p " .. sh_quote(dtmp .. "/Test Dict"))
local function dwrite(name, body) local f = io.open(dtmp .. "/Test Dict/" .. name, "wb"); f:write(body); f:close() end
dwrite("t.ifo", "StarDict's dict ifo file\nversion=2.4.2\nwordcount=1\nbookname=Test Dict\n")
dwrite("t.idx", ("i"):rep(40)); dwrite("t.dict.dz", ("d"):rep(80)); dwrite("t.lua", "os.execute('echo pwned')"); dwrite("LICENSE", "CC BY-SA")
os.execute("cd " .. sh_quote(dtmp) .. " && zip -qr dict.zip 'Test Dict'")
local dup = J.decode(run("curl -s -H " .. sh_quote("Authorization: Bearer " .. ADMIN) .. " -F file=@"
    .. sh_quote(dtmp .. "/dict.zip") .. " -F name=Test\\ Dict " .. sh_quote(SERVER .. "/api/admin/dicts")))
local dsha2 = dup and dup.dict and dup.dict.sha256
check("słowniki: upload z panelu", dsha2 and #dsha2 == 64 and dup.dict.approved == true and dup.dict.name == "Test Dict" and dup.dict.title == "Test Dict", dup and dup.error)
check("słowniki: .lua pominięty przy normalizacji", dup and dup.dict and dup.dict.dropped == 1, dup and dup.dict and dup.dict.dropped)
local _, dnone = http("GET", "/api/v1/sync", kobo.token)
check("słowniki: bez zgody brak pola dicts", dnone.dicts == nil)
local _, dcons = http("GET", "/api/v1/sync?dicts_allowed=1", kobo.token)
local dplan = Sync.dictPlan(dcons.dicts, {}, {})
check("słowniki: plan install z odpowiedzi serwera", #dplan.install == 1 and dplan.install[1].name == "Test Dict" and #dplan.invalid == 0, dcons.dicts and J.encode(dcons.dicts))
local dcode = tonumber(run("curl -s -o " .. sh_quote(dtmp .. "/dl.zip") .. " -w '%{http_code}' -H "
    .. sh_quote("Authorization: Bearer " .. kobo.token) .. " " .. sh_quote(SERVER .. dplan.install[1].url)))
check("słowniki: pobranie 200 i zgodne sha256", dcode == 200
    and run("sha256sum " .. sh_quote(dtmp .. "/dl.zip")):match("^(%x+)") == dplan.install[1].sha256)
local dlist = run("unzip -Z1 " .. sh_quote(dtmp .. "/dl.zip"))
local dok = true
for entry in dlist:gmatch("[^\n]+") do
    if not Sync.dictEntryOK("Test Dict", entry) then dok = false end
    if entry:match("%.lua$") then dok = false end
end
check("słowniki: ZIP z serwera przechodzi dictEntryOK i nie ma .lua", dok and dlist:find("Test Dict/t.ifo", 1, true) and dlist:find("Test Dict/LICENSE", 1, true), dlist)
check("słowniki: Bigme bez zgody dostaje 403", tonumber(run("curl -s -o /dev/null -w '%{http_code}' -H "
    .. sh_quote("Authorization: Bearer " .. bigme.token) .. " " .. sh_quote(SERVER .. dplan.install[1].url))) == 403)
local _, bd = http("GET", "/api/v1/sync?dicts_allowed=1", bigme.token)
check("słowniki: drugi czytnik za zgodą dostaje ten sam", #Sync.dictPlan(bd.dicts, {}, {}).install == 1)
check("słowniki: pobranie bez tokenu odrzucone", tonumber(run("curl -s -o /dev/null -w '%{http_code}' " .. sh_quote(SERVER .. dplan.install[1].url))) == 401)
check("słowniki: raport inwentarza przyjęty", (http("POST", "/api/v1/sync", kobo.token, { received = 0, note = "e2e",
    dicts = { reported = true, installed = { { name = "Test Dict", sha256 = dsha2 } } } })) == 200)
local _, dst = http("GET", "/api/admin/state", ADMIN)
local dseen
for _i, d in ipairs(dst.devices) do if d.id == kobo.id and d.dict_inventory then dseen = d.dict_inventory[1] end end
check("słowniki: panel widzi zainstalowany na Kobo i zgodę", dseen and dseen.name == "Test Dict" and dseen.sha256 == dsha2)
check("słowniki: usunięcie w panelu", (http("DELETE", "/api/admin/dicts/" .. dsha2, ADMIN)) == 200)
local _, dgone = http("GET", "/api/v1/sync?dicts_allowed=1", kobo.token)
check("słowniki: po usunięciu plan zdejmuje zarządzany", #Sync.dictPlan(dgone.dicts, { ["Test Dict"] = dsha2 }, { ["Test Dict"] = true }).remove == 1)
os.execute("rm -rf " .. sh_quote(dtmp))

os.execute("rm -rf " .. sh_quote(ptmp))

print(string.format("%d ok, %d fail", passed, failed))
os.exit(failed == 0 and 0 or 1)

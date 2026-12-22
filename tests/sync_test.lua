-- Tests of the plugin's pure logic: lua tests/sync_test.lua (from the repo directory)
package.path = "plugin/koligilo.koplugin/?.lua;" .. package.path
local Sync = require("sync")

local passed, failed = 0, 0
local function check(name, cond, extra)
    if cond then passed = passed + 1
    else failed = failed + 1; print("FAIL: " .. name .. (extra and (" — " .. tostring(extra)) or "")) end
end

local function deep_eq(a, b)
    if type(a) ~= type(b) then return false end
    if type(a) ~= "table" then return a == b end
    for k, v in pairs(a) do if not deep_eq(v, b[k]) then return false end end
    for k in pairs(b) do if a[k] == nil then return false end end
    return true
end

-- serialization ----------------------------------------------------------------
local sample = {
    1, 2, "trzy", [10] = true, name = "Zażółć \"gęślą\"\n\\jaźń\t\1", neg = -3.25,
    big = 1e20, nested = { a = { b = { c = false } } }, ["klucz.z.kropką"] = 7,
}
local s = assert(Sync.serialize(sample))
local back, err = Sync.deserialize(s)
check("roundtrip", deep_eq(sample, back), err)
check("deterministyczne", s == Sync.serialize(back))
check("klucz liczbowy zostaje liczbą", back[1] == 1 and back["1"] == nil)
check("pusta tabela", deep_eq(Sync.deserialize("{}"), {}))
check("funkcja nieserializowalna", Sync.serialize({ f = print }) == nil)
check("NaN odrzucony", Sync.serialize(0 / 0) == nil)
check("inf jako klucz odrzucony", Sync.serialize({ [math.huge] = 1 }) == nil)

-- kopad padmap (TASK-25, PC-011): the literal saved by the panel (web/lua.js, luavalue.go)
-- == Sync.serialize byte for byte, string keys, version as a number
do
    local pm = { version = 1, layouts = { nintendo = { south = "a", east = "b" },
        xbox = { ltrigger = "rt", rtrigger = "lt" } } }
    local want = '{["layouts"]={["nintendo"]={["east"]="b",["south"]="a"},["xbox"]={["ltrigger"]="rt",["rtrigger"]="lt"}},["version"]=1}'
    check("padmap: serialize == literał z panelu", Sync.serialize(pm) == want, Sync.serialize(pm))
    check("padmap: deserialize∘serialize", deep_eq(Sync.deserialize(want), pm))
    -- catalog: the kopad group = the only padmap key (Key); enabled and the device layout are not included
    local kopad = { { file = "settings/kopad.lua", key = "padmap" } }
    check("padmap: allowed |padmap", Sync.allowed(kopad, "settings/kopad.lua|padmap"))
    check("padmap: enabled poza katalogiem", not Sync.allowed(kopad, "settings/kopad.lua|enabled")
        and not Sync.allowed(kopad, "settings/kopad.lua#enabled"))
    check("padmap: układ urządzenia poza katalogiem", not Sync.allowed(kopad, "settings/kopad_device.lua|padmap_layout"))
end

-- the parser does not execute code
for _, evil in ipairs({ 'os.exit(1)', '("x"):rep(9)', '{[1]=print}', '"a"..os.getenv("HOME")',
    '{[1]=1', '"\\300"', '1 2', 'function() end' }) do
    check("odrzuca: " .. evil, Sync.deserialize(evil) == nil)
end

-- blacklist ------------------------------------------------------------------
check("device_id zablokowany", Sync.isBlocked("settings.reader.lua|device_id"))
check("podklucz home_dir zablokowany", Sync.isBlocked("settings.reader.lua|home_dir.x"))
check("prefiks android_", Sync.isBlocked("settings.reader.lua|android_foo"))
check("wallabag.directory", Sync.isBlocked("settings/wallabag.lua|wallabag.directory"))
check("path traversal", Sync.isBlocked("../../etc/x.lua|a"))
check("ścieżka absolutna", Sync.isBlocked("/etc/passwd.lua|a"))
check("koligilo.lua", Sync.isBlocked("settings/koligilo.lua#token"))
check("footer dozwolony", not Sync.isBlocked("settings.reader.lua|footer"))

-- scenarios -------------------------------------------------------------------
local R = "settings.reader.lua"
local entries = {
    { file = R, key = "footer" },
    { file = R, key = "statistics.calendar_start_day_of_week" },
    { file = R, prefix = "copt_", except = { "copt_font_size" } },
    { file = "settings/profiles.lua", prefix = "" },
    { file = R, key = "device_id" }, -- faulty catalog: the blacklist must stop this
}

local function run(files, base, remote)
    local p = Sync.plan(entries, files, base, remote)
    Sync.applyPlan(p, files)
    return p
end

-- device A (first): sends everything it has
local A = {
    [R] = { exists = true, data = { footer = { time = true }, copt_line_spacing = 110,
        copt_font_size = 22, device_id = "A", statistics = { calendar_start_day_of_week = 2, sync_server = "x" } } },
    ["settings/profiles.lua"] = { exists = true, data = { ["Nocny v1.2"] = { settings = { name = "Nocny v1.2" } } } },
}
local pA = run(A, {}, { values = {}, deleted = {} })
check("A wysyła footer", pA.upload[R .. "|footer"] == "{[\"time\"]=true}", pA.upload[R .. "|footer"])
check("A wysyła copt_line_spacing", pA.upload[R .. "#copt_line_spacing"] == "110")
check("A NIE wysyła copt_font_size (except)", pA.upload[R .. "#copt_font_size"] == nil)
check("A NIE wysyła device_id (czarna lista)", pA.upload[R .. "|device_id"] == nil)
check("A wysyła profil z kropką w nazwie", pA.upload["settings/profiles.lua#Nocny v1.2"] ~= nil)
check("A wysyła zagnieżdżony klucz", pA.upload[R .. "|statistics.calendar_start_day_of_week"] == "2")

-- the "server" = what A sent
local server = { values = {}, deleted = {} }
for id, v in pairs(pA.upload) do server.values[id] = v end

-- device B (new): has its own defaults, accepts the shared values
local footerB = { time = false, battery = true }
local B = { [R] = { exists = true, data = { footer = footerB, copt_line_spacing = 100, device_id = "B" } } }
local pB = run(B, {}, server)
check("B przyjmuje footer", B[R].data.footer.time == true and B[R].data.footer.battery == nil)
check("B: footer podmieniony W MIEJSCU (referencja modułu żyje)", B[R].data.footer == footerB)
check("B przyjmuje interlinię", B[R].data.copt_line_spacing == 110)
check("B dostaje nowy plik profili", B["settings/profiles.lua"].data["Nocny v1.2"] ~= nil)
check("B device_id nietknięty", B[R].data.device_id == "B")
check("B: konflikty policzone (miał własne wartości)", pB.conflicts == 2, pB.conflicts)
check("B nic nie wysyła", next(pB.upload) == nil)

-- B changes line spacing locally -> sends; A gets it at the next synchronization
local baseB = pB.base
B[R].data.copt_line_spacing = 125
local pB2 = run(B, baseB, server)
check("B wysyła swoją zmianę", pB2.upload[R .. "#copt_line_spacing"] == "125")
server.values[R .. "#copt_line_spacing"] = "125"
local pA2 = run(A, pA.base, server)
check("A przyjmuje zmianę B", A[R].data.copt_line_spacing == 125)
check("A: to nie konflikt", pA2.conflicts == 0)

-- both sides changed the same thing: the shared version wins, we count a conflict
A[R].data.copt_line_spacing = 90
server.values[R .. "#copt_line_spacing"] = "130"
local pA3 = run(A, pA2.base, server)
check("konflikt: wygrywa serwer", A[R].data.copt_line_spacing == 130 and pA3.conflicts == 1)

-- a local deletion propagates as delete
A[R].data.footer = nil
local pA4 = run(A, pA3.base, server)
check("usunięcie → delete", pA4.delete[1] == R .. "|footer", pA4.delete[1])
server.values[R .. "|footer"] = nil
server.deleted = { R .. "|footer" }
local pB3 = run(B, pB2.base, server)
check("nagrobek usuwa u B", B[R].data.footer == nil)

-- a missing file (plugin unused on the device) is NOT a deletion
local C = { [R] = { exists = true, data = {} }, ["settings/profiles.lua"] = { exists = false, data = {} } }
local baseC = { ["settings/profiles.lua#Nocny v1.2"] = server.values["settings/profiles.lua#Nocny v1.2"] }
local pC = run(C, baseC, { values = {}, deleted = {} })
check("brak pliku nie generuje delete", #pC.delete == 0)

-- group disabled: the key disappears from the entries -> we do nothing and forget the base
local pOff = Sync.plan({}, A, pA3.base, server)
check("grupa wyłączona: pusty plan", next(pOff.upload) == nil and next(pOff.apply) == nil and next(pOff.base) == nil)

-- mass-deletion safeguard
local bigbase = {}
for i = 1, 10 do bigbase[R .. "#copt_k" .. i] = "1" end
local empty = { [R] = { exists = true, data = {} } }
local srv = { values = {}, deleted = {} }
for id, v in pairs(bigbase) do srv.values[id] = v end
local pS = Sync.plan(entries, empty, bigbase, srv)
check("bezpiecznik wykrywa masowe usunięcie", Sync.suspicious(pS, bigbase), #pS.delete)

-- malicious value from the server: skipped, base cleaned
local D = { [R] = { exists = true, data = {} } }
local pD = run(D, {}, { values = { [R .. "|footer"] = "os.exit(1)" }, deleted = {} })
check("zła wartość pominięta", D[R].data.footer == nil and pD.skipped[R .. "|footer"] ~= nil)

-- broken file: zero deletions, zero overwrites, base kept
local E = { [R] = { exists = true, broken = true, data = {} } }
local baseE = { [R .. "|footer"] = "{}" }
local pE = run(E, baseE, { values = { [R .. "|footer"] = "{[\"x\"]=1}" }, deleted = {} })
check("broken: brak delete/apply", #pE.delete == 0 and next(pE.apply) == nil)
check("broken: baza zachowana", pE.base[R .. "|footer"] == "{}")

-- Dropbox session token (KOReader overwrites the account in place) ------------------------
local SS = R .. "|statistics.sync_server"
local ssEntries = { { file = R, key = "statistics.sync_server" } }
local good = '{["address"]="K:S",["name"]="Dropbox",["password"]="REFRESH",["type"]="dropbox",["url"]="/koreader"}'
local function session() return { statistics = { sync_server = {
    address = "K:S", name = "Dropbox", password = "krotki", type = "dropbox", url = "/koreader", username = true } } } end
check("hasSessionToken: flaga", Sync.hasSessionToken(session().statistics))
check("hasSessionToken: czyste konto", not Sync.hasSessionToken(Sync.deserialize(good)))

-- 1) the server does not know the value: we do NOT send the broken one
local F1 = { [R] = { exists = true, data = session() } }
local p1 = Sync.plan(ssEntries, F1, {}, { values = {}, deleted = {} })
check("sesja: brak wysyłki", p1.upload[SS] == nil and p1.masked[SS])
-- 2) the server has the same as the base: we do nothing (no restart loops)
local p2 = Sync.plan(ssEntries, { [R] = { exists = true, data = session() } }, { [SS] = good }, { values = { [SS] = good }, deleted = {} })
check("sesja: R == B → nic", next(p2.apply) == nil and next(p2.upload) == nil and p2.base[SS] == good)
-- 3) account changed in the panel: we accept the server's version
local newer = good:gsub("REFRESH", "NOWY")
local F3 = { [R] = { exists = true, data = session() } }
local p3 = Sync.plan(ssEntries, F3, { [SS] = good }, { values = { [SS] = newer }, deleted = {} })
Sync.applyPlan(p3, F3)
check("sesja: zmiana zdalna przyjęta", p3.apply[SS] == newer and F3[R].data.statistics.sync_server.password == "NOWY"
    and F3[R].data.statistics.sync_server.username == nil, p3.apply[SS])

-- plugins: installer plan (PC-004) -------------------------------------------
local SHA_A, SHA_B, SHA_C = ("a"):rep(64), ("b"):rep(64), ("c"):rep(64)
local function tp(dir, sha, ver)
    return { dir = dir, sha256 = sha, name = dir:gsub("%.koplugin$", ""), version = ver or "1.0",
        size = 10, url = "/api/v1/plugins/" .. sha .. ".zip" }
end
local function dirs(list) local o = {}; for i, p in ipairs(list) do o[i] = p.dir end; return table.concat(o, ",") end

-- without a target state (no consent / old server) nothing happens, even with managed ones
local inv0 = { ["foo.koplugin"] = { managed = true, sha256 = SHA_A } }
local pn = Sync.pluginPlan(nil, inv0)
check("wtyczki: brak target → pusty plan (bez usunięć)", Sync.pluginPlanEmpty(pn) and #pn.remove == 0)

local target = { tp("foo.koplugin", SHA_A), tp("bar.koplugin", SHA_B, "2.0"), tp("new.koplugin", SHA_C),
    tp("reczna.koplugin", SHA_C) }
local inv = {
    ["foo.koplugin"] = { managed = true, sha256 = SHA_A },            -- up to date
    ["bar.koplugin"] = { managed = true, sha256 = SHA_A, version = "1.0" }, -- different version
    ["reczna.koplugin"] = { managed = false },                          -- manual, same name
    ["stara.koplugin"] = { managed = true, sha256 = SHA_B },            -- managed, vanished from the list
    ["obca.koplugin"] = { managed = false },                            -- manual, not on the list
    ["koligilo.koplugin"] = { managed = true, sha256 = SHA_A },         -- never
    ["statistics.koplugin"] = { managed = false },                      -- built-in
}
local pp = Sync.pluginPlan(target, inv)
check("wtyczki: install tylko brakujące", dirs(pp.install) == "new.koplugin", dirs(pp.install))
check("wtyczki: update przy innym sha", dirs(pp.update) == "bar.koplugin" and pp.update[1].old_sha256 == SHA_A
    and pp.update[1].old_version == "1.0" and pp.update[1].version == "2.0", dirs(pp.update))
check("wtyczki: ta sama sha → nic", not dirs(pp.update):find("foo") and not dirs(pp.install):find("foo"))
check("wtyczki: remove tylko ze znacznikiem", dirs(pp.remove) == "stara.koplugin", dirs(pp.remove))
check("wtyczki: ręczna o tej samej nazwie → konflikt, nie nadpisujemy", dirs(pp.conflict) == "reczna.koplugin"
    and pp.conflict[1].error ~= nil)
check("wtyczki: klucz planu", Sync.pluginPlanKey(pp) ==
    "install:new.koplugin@" .. SHA_C .. ",update:bar.koplugin@" .. SHA_C:gsub("c", "b") .. ",remove:stara.koplugin@" .. SHA_B)

-- TASK-97: a manual plugin from our data directory -> adopt; another manual one is still a conflict
local ia = { ["man.koplugin"] = { managed = false, adoptable = true, version = "0.5" },
    ["wbud.koplugin"] = { managed = false, adoptable = false } }
local pa = Sync.pluginPlan({ tp("man.koplugin", SHA_B, "1.0"), tp("wbud.koplugin", SHA_C) }, ia)
check("wtyczki: adoptable → adopt ze starą wersją", dirs(pa.adopt) == "man.koplugin" and pa.adopt[1].old_version == "0.5"
    and pa.adopt[1].version == "1.0" and pa.adopt[1].sha256 == SHA_B)
check("wtyczki: niedostępna do przejęcia → konflikt", dirs(pa.conflict) == "wbud.koplugin" and #pa.install == 0 and #pa.update == 0)
check("wtyczki: sam adopt to niepusty plan, w kluczu i wynikach",
    not Sync.pluginPlanEmpty(pa) and Sync.pluginPlanKey(pa) == "adopt:man.koplugin@" .. SHA_B
    and Sync.pluginResults(pa, "rejected")[1].action == "adopt")
check("wtyczki: adopt bez inventory.adoptable nie powstaje", #Sync.pluginPlan({ tp("man.koplugin", SHA_B) },
    { ["man.koplugin"] = { managed = false } }).adopt == 0)

-- empty list from the server = remove all managed (but only them)
local pe = Sync.pluginPlan({}, inv)
check("wtyczki: pusty target → remove tylko zarządzanych, bez koligilo", dirs(pe.remove) == "stara.koplugin,bar.koplugin,foo.koplugin"
    or dirs(pe.remove) == "bar.koplugin,foo.koplugin,stara.koplugin", dirs(pe.remove))

-- bad entries from the server are rejected
local bad = Sync.pluginPlan({
    tp("../x.koplugin", SHA_A), tp("koligilo.koplugin", SHA_A), tp("KOLIGILO.koplugin", SHA_A),
    { dir = "ok.koplugin", sha256 = "XYZ", url = "/api/v1/plugins/x.zip" },
    { dir = "ok2.koplugin", sha256 = SHA_A, url = "//evil.example/x.zip" },
    { dir = "ok3.koplugin", sha256 = SHA_A, url = "https://evil.example/x.zip" },
    { dir = "ok4.koplugin", sha256 = SHA_A, url = "/api/../x.zip" },
    tp("bez_sufiksu", SHA_A), "nie-tabela",
    tp("dup.koplugin", SHA_A), tp("dup.koplugin", SHA_B),
}, {})
check("wtyczki: złe wpisy → invalid", #bad.invalid == 10 and dirs(bad.install) == "dup.koplugin", #bad.invalid)

-- results (e.g. user refusal)
local rr = Sync.pluginResults(pp, "rejected")
check("wtyczki: results rejected", #rr == 3 and rr[1].action == "install" and rr[1].status == "rejected"
    and rr[3].action == "remove")

-- ZIP entry names
for _, good in ipairs({ "foo.koplugin/", "foo.koplugin/main.lua", "foo.koplugin/lib/x.so", "foo.koplugin" }) do
    check("zip ok: " .. good, Sync.pluginEntryOK("foo.koplugin", good))
end
for _, evil in ipairs({ "../foo.koplugin/main.lua", "foo.koplugin/../x", "/foo.koplugin/main.lua",
    "bar.koplugin/main.lua", "foo.koplugin2/main.lua", "foo.koplugin//x", "foo.koplugin/./x",
    "foo.koplugin\\..\\x", "foo.koplugin/a\0b", "", "foo.koplugin/C:x" }) do
    check("zip odrzuca: " .. evil:gsub("%z", "\\0"), not Sync.pluginEntryOK("foo.koplugin", evil))
end

-- packing a plugin for the server (TASK-13): no symlinks, no .koligilo marker
for _, ok_case in ipairs({ { "main.lua", "file" }, { "lib/x.lua", "file" }, { "lib", "directory" } }) do
    check("pack ok: " .. ok_case[1], Sync.pluginPackEntryOK(ok_case[1], ok_case[2]))
end
check("pack odrzuca symlink", not Sync.pluginPackEntryOK("main.lua", "link"))
check("pack odrzuca znacznik .koligilo", not Sync.pluginPackEntryOK(".koligilo", "file"))
check("pack odrzuca znacznik .koligilo w podkatalogu", not Sync.pluginPackEntryOK("lib/.koligilo", "file"))
check("pack odrzuca inny typ wpisu", not Sync.pluginPackEntryOK("main.lua", "socket"))
check("pack odrzuca pustą ścieżkę", not Sync.pluginPackEntryOK("", "file"))

-- _meta.lua only with a regular expression
local meta = [[local _ = require("gettext")
return {
    name = "foo",
    fullname = _("Foo — coś"),
    version = '1.2.3',
    description = _([[Opis]] .. "]]" .. [[),
}]]
check("meta: name (nie fullname)", Sync.metaField(meta, "name") == "foo")
check("meta: version w apostrofach", Sync.metaField(meta, "version") == "1.2.3")
check("meta: brak pola", Sync.metaField(meta, "author") == nil)
check("meta: wyrażenie zamiast literału → nil", Sync.metaField('version = os.date()', "version") == nil)
-- fullname inside a gettext wrapper (the panel shows it instead of the directory name)
check("meta: fullname = _(\"…\")", Sync.metaField(meta, "fullname", 100) == "Foo — coś")
check("meta: fullname = _('…')", Sync.metaField("fullname = _('Calibre')", "fullname") == "Calibre")
check("meta: fullname = _ \"…\" bez nawiasów", Sync.metaField('fullname = _ "Z-library"', "fullname") == "Z-library")
check("meta: fullname bez gettextu", Sync.metaField('fullname = "Gołe"', "fullname") == "Gołe")
check("meta: _(wywołanie) zamiast literału → nil", Sync.metaField('fullname = _(os.date())', "fullname") == nil)
check("meta: konkatenacja nie jest literałem → nil", Sync.metaField('fullname = prefix .. _("X")', "fullname") == nil)
check("meta: description to nie fullname", Sync.metaField('description = _("Opis")', "fullname") == nil)
check("meta: obcięcie nie rozcina znaku UTF-8",
    Sync.metaField('fullname = _("ab—cd")', "fullname", 3) == "ab" and Sync.metaField('fullname = _("ab—cd")', "fullname", 5) == "ab—")

-- .koligilo marker
local mk = Sync.markerEncode({ sha256 = SHA_A, name = "foo", version = "1.0\nsha256=" .. SHA_B })
local md = Sync.markerDecode(mk)
check("znacznik: roundtrip", md.sha256 == SHA_A and md.name == "foo", mk)
check("znacznik: wstrzyknięta linia nie podmienia sha", md.sha256 == SHA_A)
check("znacznik: zła sha ignorowana", Sync.markerDecode("sha256=zzz\n").sha256 == nil)
check("znacznik: pusty plik", next(Sync.markerDecode("")) == nil)

-- fonts (TASK-36, PC-018) ----------------------------------------------------
local SHA1, SHA2 = string.rep("a", 64), string.rep("b", 64)
local function font(file, sha, size) return { file = file, sha256 = sha, size = size or 1000, url = "/api/v1/fonts/" .. sha } end
check("font: nazwy ok", Sync.fontNameOK("Charis SIL-Regular.ttf") and Sync.fontNameOK("A (1).OTF") and Sync.fontNameOK("x.ttc"))
for _, bad in ipairs({ "../a.ttf", "a/b.ttf", "a\\b.ttf", ".a.ttf", "a.exe", "a..ttf", "a.ttf.txt", "", "a\n.ttf", string.rep("x", 100) .. ".ttf" }) do
    check("font: zła nazwa " .. bad:gsub("%c", "?"), not Sync.fontNameOK(bad))
end
check("font: nie-napis", not Sync.fontNameOK(nil) and not Sync.fontNameOK(5))
check("font: magic ttf/otf", Sync.fontMagicOK("a.ttf", "\0\1\0\0xxxx") and Sync.fontMagicOK("a.otf", "OTTOxxxx") and Sync.fontMagicOK("a.ttf", "truexxxx"))
check("font: magic kolekcja tylko jako ttc/otc", Sync.fontMagicOK("a.ttc", "ttcfxxxx") and not Sync.fontMagicOK("a.ttf", "ttcfxxxx") and not Sync.fontMagicOK("a.ttc", "OTTOxxxx"))
check("font: magic śmieci", not Sync.fontMagicOK("a.ttf", "<html>") and not Sync.fontMagicOK("a.ttf", "") and not Sync.fontMagicOK("a.ttf", nil))
local man = Sync.fontManifestDecode(Sync.fontManifestEncode({ ["A B.ttf"] = SHA1, ["c.otf"] = SHA2 }))
check("font: manifest roundtrip", deep_eq(man, { ["A B.ttf"] = SHA1, ["c.otf"] = SHA2 }))
check("font: manifest odrzuca śmieci", next(Sync.fontManifestDecode("../x.ttf=" .. SHA1 .. "\na.ttf=zly\n# kom\nb.ttf=" .. SHA1)) == "b.ttf")
check("font: plan bez stanu serwera nic nie robi", Sync.fontPlanEmpty(Sync.fontPlan(nil, { ["a.ttf"] = SHA1 }, { ["a.ttf"] = 1000 })))

local p = Sync.fontPlan({ font("N.ttf", SHA1), font("U.ttf", SHA2), font("Same.ttf", SHA1), font("Gone.ttf", SHA1), font("Man.ttf", SHA1) },
    { ["U.ttf"] = SHA1, ["Same.ttf"] = SHA1, ["Gone.ttf"] = SHA1, ["Old.ttf"] = SHA2 },
    { ["U.ttf"] = 1000, ["Same.ttf"] = 1000, ["Man.ttf"] = 5, ["Old.ttf"] = 9 })
check("font plan: install nowej i zniknietej z dysku", #p.install == 2 and p.install[1].file == "N.ttf" and p.install[2].file == "Gone.ttf")
check("font plan: update zmienionego sha", #p.update == 1 and p.update[1].file == "U.ttf" and p.update[1].old_sha256 == SHA1)
check("font plan: ten sam sha i rozmiar bez zmian", #p.install + #p.update == 3)
check("font plan: plik obcy w naszym katalogu to konflikt", #p.conflict == 1 and p.conflict[1].file == "Man.ttf")
check("font plan: usunięcie tylko z manifestu", #p.remove == 1 and p.remove[1].file == "Old.ttf")
local ps = Sync.fontPlan({ font("S.ttf", SHA1, 999) }, { ["S.ttf"] = SHA1 }, { ["S.ttf"] = 1 })
check("font plan: zły rozmiar na dysku = update", #ps.update == 1)
check("font plan: pusty cel usuwa wszystko z manifestu", #Sync.fontPlan({}, { ["a.ttf"] = SHA1, ["b.ttf"] = SHA2 }, {}).remove == 2)
local pi = Sync.fontPlan({ font("../x.ttf", SHA1), font("a.ttf", "zly"), { file = "b.ttf", sha256 = SHA1, size = 10, url = "http://evil/x" },
    font("c.ttf", SHA1, Sync.FONT_MAX_SIZE + 1), font("d.ttf", SHA1), font("d.ttf", SHA2), "x" }, {}, {})
check("font plan: wpisy nieprawidłowe", #pi.invalid == 6 and #pi.install == 1, #pi.invalid)
local batch = Sync.FONT_MAX_BATCH
Sync.FONT_MAX_BATCH = 1500
local big = 800
local pb = Sync.fontPlan({ font("a.ttf", SHA1, big), font("b.ttf", SHA2, big), font("c.ttf", SHA1, 20) }, {}, {})
Sync.FONT_MAX_BATCH = batch
check("font plan: budżet na synchronizację", #pb.install == 2 and #pb.deferred == 1 and pb.deferred[1].file == "b.ttf")

-- dictionaries (TASK-55, PC-020) ---------------------------------------------------
local function dict(name, sha, size, unpacked) return { name = name, sha256 = sha, size = size or 1000, unpacked = unpacked or 3000, url = "/api/v1/dicts/" .. sha } end
for _, ok in ipairs({ "GCIDE", "Wiktionary (en-pl)", "Mój słownik", "วิกิพจนานุกรม ภาษาไทย", "ウィクショナリー セルビア・クロアチア語", "a_b-c+d, e's & f.2", "WikDict [de-en]", string.rep("ż", 96) }) do
    check("dict: nazwa ok " .. ok:sub(1, 12), Sync.dictNameOK(ok))
end
for _, bad in ipairs({ "", ".ukryty", " spacja", "koniec.", "koniec ", "dwie  spacje", "a/b", "a\\b", "../x", "x..y", "a:b", "a*b", "a?b", 'a"b', "a<b", "a>b", "a|b",
    "a\nb", "a\0b", "a\127b", string.rep("ż", 97), "\255\254", "zepsuty\195", "\194\133ukryty", "a!b", "a#b", "a;b", "a$b", "a%b" }) do
    check("dict: zła nazwa " .. bad:gsub("%c", "?"):sub(1, 14), not Sync.dictNameOK(bad))
end
check("dict: nie-napis", not Sync.dictNameOK(nil) and not Sync.dictNameOK(5) and not Sync.dictNameOK({}))
check("dict wpis ZIP: ok", Sync.dictEntryOK("Słownik", "Słownik/") and Sync.dictEntryOK("Słownik", "Słownik/gcide.ifo") and Sync.dictEntryOK("Słownik", "Słownik/res/a.png"))
for _, bad in ipairs({ "inny/gcide.ifo", "Słownik/../x", "Słownik/../../etc/passwd", "/etc/passwd", "Słownik\\x", "Słownik//x", "Słownik/./x", "Słownik2/x", "gcide.ifo", "Słownik/a\nb",
    "Słownik/d.lua.", "Słownik/d.lua ", "Słownik/a:b.ifo", "Słownik/x\\y", "Słownik/a\1b", "Słownik/..", "Słownik/a*b", "Słownik/a?b", 'Słownik/a"b', "Słownik/a<b", "Słownik/a>b", "Słownik/a|b",
    "Słownik/res./a.png", "Słownik/res /a.png", "Słownik/koniec.", "Słownik/koniec ", "../Słownik/x" }) do
    check("dict wpis ZIP: zły " .. bad:gsub("%c", "?"), not Sync.dictEntryOK("Słownik", bad))
end
check("dict wpis ZIP: zła nazwa korzenia", not Sync.dictEntryOK("../x", "../x/a") and not Sync.dictEntryOK("x", "y/a"))
for _, kept in ipairs({ "S/S.ifo", "S/S.idx", "S/S.dict", "S/S.dict.dz", "S/S.idx.gz", "S/S.syn", "S/S.syn.dz", "S/S.syn.gz", "S/S.css", "S/res/a.PNG", "S/res/a.jpg",
    "S/res/b.ogg", "S/res/c.woff2", "S/S.IFO", "S/README.txt", "S/NOTES.md", "S/LICENSE", "S/License", "S/COPYING", "S/NOTICE", "S/ATTRIBUTION", "S/readme", "S/AUTHORS", "S/Licence" }) do
    check("dict biała lista: zostaje " .. kept, Sync.dictEntryKeep(kept) and not Sync.dictEntrySkip(kept))
end
for _, dropped in ipairs({ "S/S.lua", "S/d.LUA", "S/d.Lua", "S/d.lua.gz", "S/d.lua.", "S/d.lua ", "S/d.lua.png", "S/d.lua.dz", "S/README.lua", "S/LICENSE.sh", "S/Makefile", "S/x.sh", "S/x.exe", "S/x.so",
    "S/x.html", "S/x.gz", "S/x.dz", "S/.hidden", "S/", "S/res/", "S/x.js", "S/x.py", "S/x.ifo.lua" }) do
    check("dict biała lista: pomijane " .. dropped, not Sync.dictEntryKeep(dropped) and Sync.dictEntrySkip(dropped))
end
check("dict biała lista: nie-napis", not Sync.dictEntryKeep(nil) and not Sync.dictEntryKeep(5))
local dman = Sync.dictManifestDecode(Sync.dictManifestEncode({ ["A B"] = SHA1, ["Mój słownik"] = SHA2 }))
check("dict: manifest roundtrip", deep_eq(dman, { ["A B"] = SHA1, ["Mój słownik"] = SHA2 }))
check("dict: manifest odrzuca śmieci", next(Sync.dictManifestDecode("../x=" .. SHA1 .. "\na=zly\n# kom\nb=" .. SHA1)) == "b")
check("dict: plan bez stanu serwera nic nie robi", Sync.dictPlanEmpty(Sync.dictPlan(nil, { a = SHA1 }, { a = true })))

local dp = Sync.dictPlan({ dict("Nowy", SHA1), dict("Zmieniony", SHA2), dict("Ten sam", SHA1), dict("Zniknął z dysku", SHA1), dict("Obcy", SHA1) },
    { ["Zmieniony"] = SHA1, ["Ten sam"] = SHA1, ["Zniknął z dysku"] = SHA1, ["Stary"] = SHA2, ["Stary bez katalogu"] = SHA2 },
    { ["Zmieniony"] = true, ["Ten sam"] = true, ["Obcy"] = true, ["Stary"] = true, ["Ręczny"] = true })
check("dict plan: install nowego i zniknietego z dysku", #dp.install == 2 and dp.install[1].name == "Nowy" and dp.install[2].name == "Zniknął z dysku")
check("dict plan: update zmienionego sha", #dp.update == 1 and dp.update[1].name == "Zmieniony" and dp.update[1].old_sha256 == SHA1)
check("dict plan: ten sam sha bez zmian", #dp.install + #dp.update == 3)
check("dict plan: katalog obcy w naszym katalogu to konflikt", #dp.conflict == 1 and dp.conflict[1].name == "Obcy")
check("dict plan: usunięcie tylko zarządzanego i istniejącego", #dp.remove == 1 and dp.remove[1].name == "Stary")
check("dict plan: wpis manifestu bez katalogu tylko do sprzątnięcia", #dp.forget == 1 and dp.forget[1].name == "Stary bez katalogu")
check("dict plan: ręcznego katalogu nie ruszamy", (function()
    for _, l in ipairs({ dp.install, dp.update, dp.remove, dp.forget }) do for _, x in ipairs(l) do if x.name == "Ręczny" then return false end end end
    return true
end)())
check("dict plan: pusty cel usuwa wszystko z manifestu", #Sync.dictPlan({}, { a = SHA1, b = SHA2 }, { a = true, b = true }).remove == 2)
local dpi = Sync.dictPlan({ dict("../x", SHA1), dict("a", "zly"), { name = "b", sha256 = SHA1, size = 10, unpacked = 10, url = "http://evil/x" },
    dict("c", SHA1, Sync.DICT_MAX_ZIP + 1), dict("c2", SHA1, 10, Sync.DICT_MAX_UNPACKED + 1), dict("d", SHA1), dict("d", SHA2), "x",
    { name = "e", sha256 = SHA1, url = "/api/v1/dicts/" .. SHA1 }, dict("f", SHA1, 0) }, {}, {})
check("dict plan: wpisy nieprawidłowe", #dpi.invalid == 9 and #dpi.install == 1, #dpi.invalid)
-- a bad entry with a valid name must not delete an installed dictionary
local dbad = Sync.dictPlan({ dict("Zainstalowany", "zly") }, { ["Zainstalowany"] = SHA1 }, { ["Zainstalowany"] = true })
check("dict plan: błąd serwera nie kasuje zainstalowanego", #dbad.remove == 0 and #dbad.invalid == 1)
local dbatch = Sync.DICT_SYNC_BUDGET
Sync.DICT_SYNC_BUDGET = 1500
local dpb = Sync.dictPlan({ dict("a", SHA1, 800), dict("b", SHA2, 800), dict("c", SHA1, 20) }, {}, {})
check("dict plan: budżet na synchronizację", #dpb.install == 2 and #dpb.deferred == 1 and dpb.deferred[1].name == "b")
local dpf = Sync.dictPlan({ dict("duży", SHA1, 5000), dict("mały", SHA2, 10) }, {}, {})
check("dict plan: pierwszy słownik większy niż budżet przechodzi, reszta czeka", #dpf.install == 1 and dpf.install[1].name == "duży" and #dpf.deferred == 1)
Sync.DICT_SYNC_BUDGET = dbatch

-- server migration (TASK-15) ------------------------------------------------
local M = Sync.movedURL
check("moved: https → https", M("https://a.example", "https://b.example") == "https://b.example")
check("moved: z portem i ścieżką, bez końcowego /", M("https://a", "https://b.example:8443/koligilo/") == "https://b.example:8443/koligilo")
check("moved: https → http w LAN", M("https://koligilo.sypian.ski", "http://192.168.1.5:7210") == "http://192.168.1.5:7210")
check("moved: https → http Tailscale", M("https://a", "http://100.84.1.2:7210") == "http://100.84.1.2:7210")
check("moved: https → http w internecie odrzucone", M("https://a", "http://evil.example:7210") == nil)
check("moved: http → http dowolny", M("http://192.168.1.5:7210", "http://koligilo.example") == "http://koligilo.example")
check("moved: login w adresie odrzucony", M("https://a", "https://user:pw@b.example") == nil)
check("moved: zapytanie odrzucone", M("https://a", "https://b.example/?x=1") == nil)
check("moved: inny schemat odrzucony", M("https://a", "file:///etc/passwd") == nil)
check("moved: nie-napis", M("https://a", { "x" }) == nil and M("https://a", nil) == nil)
check("moved: ten sam adres to nie przenosiny", M("https://a.example", "https://a.example/") == nil)
check("moved: zły port", M("https://a", "https://b:99999") == nil)
check("moved: spacje", M("https://a", "https://b.example/ x") == nil)

-- self-update (TASK-39) ----------------------------------------------------
check("wersja: parsowanie", deep_eq(Sync.versionParse("0.8.1"), { 0, 8, 1, 0 }) and deep_eq(Sync.versionParse("12.0.345"), { 12, 0, 345, 0 }))
check("wersja: śmieci odrzucone", Sync.versionParse("v0.8.1") == nil and Sync.versionParse("0.8") == nil and Sync.versionParse("0.8.1-beta") == nil
    and Sync.versionParse(" 0.8.1") == nil and Sync.versionParse(nil) == nil and Sync.versionParse(81) == nil and Sync.versionParse("0.8.1.2") == nil)
check("wersja: nowsza liczbowo, nie tekstowo", Sync.versionNewer("0.10.0", "0.9.9") and Sync.versionNewer("1.0.0", "0.99.99") and Sync.versionNewer("0.8.1", "0.8.0"))
check("wersja: równa i starsza to nie nowsza", not Sync.versionNewer("0.8.0", "0.8.0") and not Sync.versionNewer("0.7.9", "0.8.0"))
check("wersja: nierozpoznana to nie nowsza", not Sync.versionNewer("x", "0.8.0") and not Sync.versionNewer("0.9.0", nil))
-- beta channel (TASK-98): X.Y.Z-beta.N
check("beta: parsowanie", deep_eq(Sync.versionParse("0.14.0-beta.2"), { 0, 14, 0, 2 }) and deep_eq(Sync.versionParse("0.14.0-beta.12"), { 0, 14, 0, 12 }))
check("beta: inne przyrostki odrzucone", Sync.versionParse("0.14.0-beta") == nil and Sync.versionParse("0.14.0-beta.0") == nil
    and Sync.versionParse("0.14.0-rc.1") == nil and Sync.versionParse("0.14.0-beta.1.2") == nil and Sync.versionParse("0.14.0-beta.1234") == nil
    and Sync.versionParse("0.14.0-BETA.1") == nil and Sync.versionParse("0.14.0+beta.1") == nil)
check("beta: beta.2 nowsza od beta.1, beta.10 od beta.9", Sync.versionNewer("0.14.0-beta.2", "0.14.0-beta.1") and Sync.versionNewer("0.14.0-beta.10", "0.14.0-beta.9")
    and not Sync.versionNewer("0.14.0-beta.1", "0.14.0-beta.2") and not Sync.versionNewer("0.14.0-beta.2", "0.14.0-beta.2"))
check("beta: stabilna nowsza od swojej bety, ale nie odwrotnie", Sync.versionNewer("0.14.0", "0.14.0-beta.3") and not Sync.versionNewer("0.14.0-beta.3", "0.14.0"))
check("beta: wyższy numer główny wygrywa niezależnie od bety", Sync.versionNewer("0.14.1-beta.1", "0.14.0") and Sync.versionNewer("0.14.0-beta.1", "0.13.9")
    and not Sync.versionNewer("0.13.9", "0.14.0-beta.1"))
local SHA = ("a"):rep(64)
local function SU(t, cur) return Sync.selfUpdateInfo(t, cur or "0.8.0") end
local good = { version = "0.9.0", sha256 = SHA, url = "/koligilo.koplugin.zip", size = 200000 }
check("self_update: poprawne wskazanie", SU(good) and SU(good).version == "0.9.0" and SU(good).size == 200000)
local v, why = SU({ version = "0.8.0", sha256 = SHA, url = "/koligilo.koplugin.zip", size = 1 })
check("self_update: ta sama wersja — cisza, bez powodu", v == nil and why == nil)
check("self_update: nie-tabela — cisza", SU(nil) == nil and SU("x") == nil and select(2, SU("x")) == nil)
check("self_update: zły numer — powód", select(2, SU({ version = "juz", sha256 = SHA, url = good.url, size = 1 })) ~= nil)
check("self_update: zła suma — powód", select(2, SU({ version = "0.9.0", sha256 = "ABC", url = good.url, size = 1 })) ~= nil)
check("self_update: obcy adres — powód", select(2, SU({ version = "0.9.0", sha256 = SHA, url = "http://evil.example/x.zip", size = 1 })) ~= nil
    and select(2, SU({ version = "0.9.0", sha256 = SHA, url = "/inny.zip", size = 1 })) ~= nil)
check("self_update: rozmiar spoza zakresu — powód", select(2, SU({ version = "0.9.0", sha256 = SHA, url = good.url, size = 0 })) ~= nil
    and select(2, SU({ version = "0.9.0", sha256 = SHA, url = good.url, size = 99 * 1024 * 1024 })) ~= nil
    and select(2, SU({ version = "0.9.0", sha256 = SHA, url = good.url })) ~= nil)
check("self_update: nieznana własna wersja — nie aktualizujemy", Sync.selfUpdateInfo(good, nil) == nil)
-- beta channel (TASK-98): beta only for a reader that chose this channel itself; a separate, fixed file address
local beta_info = { version = "0.9.0-beta.1", sha256 = SHA, url = "/koligilo.koplugin.beta.zip", size = 1234 }
check("beta: czytnik na stabilnym odrzuca betę (z powodem)", (function() local r, why = Sync.selfUpdateInfo(beta_info, "0.8.0", false); return r == nil and why ~= nil end)())
check("beta: brak trzeciego argumentu = stabilny", Sync.selfUpdateInfo(beta_info, "0.8.0") == nil)
check("beta: czytnik na becie przyjmuje betę z adresem beta", (Sync.selfUpdateInfo(beta_info, "0.8.0", true) or {}).url == "/koligilo.koplugin.beta.zip")
check("beta: adres beta także dla zwykłej wersji (serwer może podać nowszą stabilną z wydań)",
    Sync.selfUpdateInfo({ version = "0.9.0", sha256 = SHA, url = "/koligilo.koplugin.beta.zip", size = 1 }, "0.8.0", false) ~= nil)
check("beta: nowsza beta tej samej wersji, ale starsza od zainstalowanej stabilnej — nie", Sync.selfUpdateInfo(beta_info, "0.9.0", true) == nil)
check("beta: beta.2 po beta.1 tak, beta.1 po beta.2 nie",
    Sync.selfUpdateInfo({ version = "0.9.0-beta.2", sha256 = SHA, url = "/koligilo.koplugin.beta.zip", size = 1 }, "0.9.0-beta.1", true) ~= nil
    and Sync.selfUpdateInfo(beta_info, "0.9.0-beta.2", true) == nil)
check("beta: obcy adres dalej odrzucony", select(2, Sync.selfUpdateInfo({ version = "0.9.0-beta.1", sha256 = SHA, url = "/koligilo.koplugin.beta.zip?x=1", size = 1 }, "0.8.0", true)) ~= nil)
check("katalog własny: z ścieżki main.lua", Sync.selfParentDir("@/sdcard/koreader/plugins/koligilo.koplugin/main.lua") == "/sdcard/koreader/plugins"
    and Sync.selfParentDir("@/opt/koreader-shared/plugins/koligilo.koplugin/main.lua") == "/opt/koreader-shared/plugins")
check("katalog własny: inna nazwa katalogu odrzucona", Sync.selfParentDir("@/x/plugins/moje-koligilo.koplugin/main.lua") == nil
    and Sync.selfParentDir("@/x/plugins/koligilo.koplugin/inny.lua") == nil and Sync.selfParentDir(nil) == nil and Sync.selfParentDir("=stdin") == nil)

-- screen parameter --------------------------------------------------------------
check("screen: e-ink", Sync.screenParam(1404, 1872, 227, false) == "1404x1872@227")
check("screen: kolorowy", Sync.screenParam(1404, 1872, 227, true) == "1404x1872@227,c")
check("screen: liczby ułamkowe się zaokrąglają", Sync.screenParam(823.6, 1648, 299.9, nil) == "824x1648@300")
check("screen: brak danych", Sync.screenParam(nil, 1872, 227) == nil and Sync.screenParam("x", 1, 1) == nil)
check("screen: poza zakresem", Sync.screenParam(100, 1872, 227) == nil and Sync.screenParam(1404, 1872, 5) == nil
    and Sync.screenParam(1404, 99999, 227) == nil)

-- merging shared databases after synchronization (TASK-42) ----------------------------
check("merge: bez zgody nic", #Sync.mergeEvents(false, 0) == 0 and #Sync.mergeEvents(nil, 0) == 0)
check("merge: za zgodą i bez zmian — statystyki i słowniczek",
    deep_eq(Sync.mergeEvents(true, 0), { "SyncBookStats", "SyncVocabBuilder" }) and #Sync.mergeEvents(true, nil) == 2)
check("merge: po zmianie ustawień czeka na restart", #Sync.mergeEvents(true, 3) == 0)

-- fetching Wallabag articles after synchronization (TASK-45) ----------------------
check("wallabag: bez zgody nic", Sync.wallabagEvent(false, 0, false) == nil and Sync.wallabagEvent(nil, 0, false) == nil)
check("wallabag: za zgodą, bez zmian, poza książką — zdarzenie",
    Sync.wallabagEvent(true, 0, false) == "SynchronizeWallabag" and Sync.wallabagEvent(true, nil, nil) == "SynchronizeWallabag")
check("wallabag: w trakcie czytania nic", Sync.wallabagEvent(true, 0, true) == nil)
check("wallabag: po zmianie ustawień czeka na restart", Sync.wallabagEvent(true, 3, false) == nil)

-- silent synchronization after wake-up (TASK-44) -----------------------------------
local R = Sync.shouldSyncOnResume
check("resume: wszystko gra, próg dokładnie osiągnięty", R(true, true, true, 1000, 1900, 900) == true)
check("resume: o sekundę przed progiem", R(true, true, true, 1000, 1899, 900) == false)
check("resume: brak last_sync (pierwsza synchronizacja tylko ręcznie)", R(true, true, true, nil, 5000, 900) == false)
check("resume: brak sieci", R(true, true, false, 1000, 9000, 900) == false)
check("resume: auto_sync wyłączone", R(true, false, true, 1000, 9000, 900) == false)
check("resume: niesparowany", R(false, true, true, 1000, 9000, 900) == false)

-- sync hold reported to the panel (TASK-50) -------------------------
check("blocked: poprawny wpis", Sync.blockedCount({ at = 100, deleted = 7 }) == 7 and Sync.blockedCount({ deleted = 1000000 }) == 1000000)
check("blocked: brak wpisu", Sync.blockedCount(nil) == nil and Sync.blockedCount("7") == nil and Sync.blockedCount({}) == nil)
check("blocked: liczba poza zakresem albo nie całkowita", Sync.blockedCount({ deleted = 0 }) == nil and Sync.blockedCount({ deleted = -2 }) == nil
    and Sync.blockedCount({ deleted = 1000001 }) == nil and Sync.blockedCount({ deleted = 2.5 }) == nil and Sync.blockedCount({ deleted = "7" }) == nil)
local br = Sync.blockedRecord(5, 1234)
check("blocked: nowy wpis", br and br.at == 1234 and br.deleted == 5 and Sync.blockedCount(br) == 5)
check("blocked: zła liczba nie daje wpisu", Sync.blockedRecord(0, 1) == nil and Sync.blockedRecord(nil, 1) == nil and Sync.blockedRecord(1.5, 1) == nil)

-- one-time information about consents (TASK-46) ---------------------------------------
check("hint zgód: pierwszy raz, nie cicho", Sync.consentsHintDue(false, false) == true and Sync.consentsHintDue(nil, nil) == true)
check("hint zgód: nie w cichej synchronizacji", Sync.consentsHintDue(false, true) == false)
check("hint zgód: tylko raz", Sync.consentsHintDue(true, false) == false)

-- plugin origin in the inventory (TASK-43) ---------------------------------------
local O = Sync.pluginOrigin
check("origin: tylko w instalacji = builtin", O(true, false, false, false) == "builtin")
check("origin: w katalogu danych = manual", O(false, true, false, false) == "manual")
check("origin: kopia w obu katalogach = manual", O(true, true, false, false) == "manual")
check("origin: wspólny katalog (Kindle/Kobo) = nieznane", O(true, true, false, true) == nil and O(false, true, false, true) == nil)
check("origin: zarządzana = nieznane", O(false, true, true, false) == nil)
check("origin: nigdzie = nieznane", O(false, false, false, false) == nil)

check("origin: katalog z extra_plugin_paths = manual (TASK-65)", O(false, false, false, false, true) == "manual"
    and O(true, false, false, false, true) == "manual" and O(false, false, false, true, true) == "manual")
check("origin: zarządzana z kopią w extra = nieznane", O(false, true, true, false, true) == nil)

-- PluginLoader paths and the koligilo directory (TASK-65) --------------------------------
do
    local DATA = "/home/deck/.var/app/rocks.koreader.KOReader/config/koreader"
    local ROOT = DATA .. "/plugins"
    local BUILTIN = "/app/lib/koreader/plugins"
    local dirs = { [ROOT] = true, [ROOT .. "/"] = true, ["/opt/koreader-shared/plugins/"] = true,
        ["/opt/koreader-shared/plugins"] = true, ["/opt/link"] = true, ["/opt/link/"] = true, [BUILTIN] = true }
    local function is_dir(p) return dirs[p] == true end
    -- realpath: /opt/link -> the data directory; others unchanged (nil = like C realpath for nonexistent ones)
    local function realpath(p)
        if p == "/opt/link" or p == "/opt/link/" then return ROOT end
        if dirs[p] and p ~= "/opt/link/" then return (p:gsub("/+$", "")) end
        return nil
    end
    local St = function(extra, data) return Sync.pluginRootStatus(ROOT, BUILTIN, extra, data or DATA, is_dir, realpath) end
    check("ścieżki: pathNorm zdejmuje końcowe /", Sync.pathNorm("/a/b//") == "/a/b" and Sync.pathNorm("/") == "/" and Sync.pathNorm("") == nil)
    check("ścieżki: pathNorm przez realpath", Sync.pathNorm("/opt/link/", realpath) == ROOT)
    local loaded, extras = St(nil)
    check("ścieżki: extra nil → katalog danych wczytywany", loaded == true and #extras == 0)
    loaded = St(nil, ".")
    check("ścieżki: extra nil, dane = \".\" (bez osobnego katalogu) → niewczytywany, o ile ≠ wbudowane", loaded == false)
    loaded = Sync.pluginRootStatus("./plugins", "./plugins", nil, ".", is_dir, nil)
    check("ścieżki: Kindle/Kobo (dane = katalog KOReadera) → wczytywany", loaded == true)
    loaded, extras = St({ "/opt/koreader-shared/plugins/" })
    check("ścieżki: Deck — tabela bez katalogu danych → niewczytywany", loaded == false and #extras == 1 and extras[1] == "/opt/koreader-shared/plugins")
    loaded, extras = St("/opt/koreader-shared/plugins/")
    check("ścieżki: string jak tabela", loaded == false and #extras == 1)
    loaded, extras = St({ "/opt/koreader-shared/plugins/", ROOT .. "/" })
    check("ścieżki: katalog danych z końcowym / → wczytywany", loaded == true and #extras == 1)
    loaded = St({ ROOT })
    check("ścieżki: katalog danych bez końcowego /", loaded == true)
    loaded = St({ "/opt/link/" })
    check("ścieżki: symlink na katalog danych (realpath) → wczytywany", loaded == true)
    loaded, extras = St({ "/nie/ma/takiego", "plugins", "/opt/koreader-shared/plugins", "/opt/koreader-shared/plugins/" })
    check("ścieżki: nieistniejące i \"plugins\" pominięte, bez duplikatów", loaded == false and #extras == 1)
    loaded, extras = St({})
    check("ścieżki: pusta tabela → niewczytywany", loaded == false and #extras == 0)
    loaded = St(42)
    check("ścieżki: śmieć w ustawieniu → tylko wbudowane", loaded == false)
    loaded, extras = St({ BUILTIN })
    check("ścieżki: katalog wbudowanych w extra nie jest „ręcznym”", loaded == false and #extras == 0)
    local lk = Sync.pluginLookupDirs(nil, DATA, is_dir)
    check("ścieżki: lookup jak PluginLoader (wbudowane + dane)", #lk == 2 and lk[1].path == "plugins" and lk[2].path == DATA .. "/plugins/")

    local np, added = Sync.addPluginPath({ "/opt/koreader-shared/plugins/" }, ROOT, realpath)
    check("naprawa: dopisuje, nie usuwa", added and #np == 2 and np[1] == "/opt/koreader-shared/plugins/" and np[2] == ROOT .. "/")
    np, added = Sync.addPluginPath("/opt/koreader-shared/plugins/", ROOT, realpath)
    check("naprawa: string → tabela", added and #np == 2 and np[1] == "/opt/koreader-shared/plugins/")
    np, added = Sync.addPluginPath({ "/opt/x", ROOT .. "/" }, ROOT, realpath)
    check("naprawa: już jest (z /) → bez zmian", not added and #np == 2)
    np, added = Sync.addPluginPath({ "/opt/link" }, ROOT, realpath)
    check("naprawa: już jest przez symlink → bez zmian", not added and #np == 1)
    local orig = { "/opt/a" }
    np = Sync.addPluginPath(orig, ROOT .. "/", realpath)
    check("naprawa: nowa tabela, oryginał nietknięty, jeden końcowy /", #orig == 1 and np[2] == ROOT .. "/")
end

-- TASK-68.1: file allowlist, blacklist, numbers, tombstone safeguard -------------------------------
do
    local B = Sync.isBlocked
    -- control characters in a file name: the header "-- <path>\n" in util.writeToFile would turn them into code
    check("68.1: \\n w nazwie pliku", B("settings/x\nos.execute('id')--.lua|a"))
    check("68.1: \\r w nazwie pliku", B("settings/x\ros.exit(1).lua|a"))
    check("68.1: \\n w nazwie pliku (Prefix)", B("settings/x\nos.exit(1)--.lua#a"))
    check("68.1: \\0 i tab w kluczu", B("settings/gestures.lua|a\0b") and B("settings.reader.lua#a\tb"))
    check("68.1: \\n w kluczu", B("settings.reader.lua|footer\nx"))
    -- allowlist: only settings.reader.lua and settings/<[a-z0-9_-]+>.lua
    check("68.1: ./ w ścieżce", B("settings/./gestures.lua|gesture_fm") and B("./settings.reader.lua|footer"))
    check("68.1: podkatalog", B("settings/sub/x.lua|a") and B("settings//x.lua|a"))
    check("68.1: plik spoza settings/", B("reader.lua|a") and B("defaults.lua|a") and B("plugins/x.koplugin/main.lua|a")
        and B("frontend/ui/uimanager.lua#a"))
    check("68.1: wielkie litery (FAT: Koligilo.lua = koligilo.lua)", B("settings/Koligilo.lua#token") and B("settings/KOSYNC.lua|settings.username")
        and B("Settings.reader.lua|footer"))
    check("68.1: inne rozszerzenie", B("settings/SSH/authorized_keys|a") and B("settings/x.lua.bak|a") and B("settings/.lua|a"))
    check("68.1: nie-napis", B(nil) and B(5) and B({}))
    for _, f in ipairs({ "settings.reader.lua", "settings/gestures.lua", "settings/hotkeys.lua", "settings/profiles.lua",
        "settings/kosync.lua", "settings/wallabag.lua", "settings/cloudstorage.lua", "settings/opds.lua", "settings/kopad.lua",
        "settings/kokeyboard.lua", "settings/assistant.lua", "settings/rosetta.lua", "settings/kopad_device.lua" }) do
        check("68.1: plik z katalogu na białej liście: " .. f, Sync.fileOK(f) and Sync.fileAllowed(f))
    end
    check("68.1: koligilo.lua i network.lua zamknięte w całości", not Sync.fileAllowed("settings/koligilo.lua")
        and not Sync.fileAllowed("settings/network.lua") and B("settings/network.lua#HomeWifi"))
    -- empty key segments: another spelling of the same path
    check("68.1: wallabag..access_token", B("settings/wallabag.lua|wallabag..access_token"))
    check("68.1: wallabag.access_token.", B("settings/wallabag.lua|wallabag.access_token."))
    check("68.1: .wallabag.access_token", B("settings/wallabag.lua|.wallabag.access_token"))
    check("68.1: klucz z samych kropek", B("settings.reader.lua|.") and B("settings.reader.lua|..") and B("settings/gestures.lua|."))
    -- an ancestor of a blocked path contains it entirely
    check("68.1: cała tabela wallabag (Key)", B("settings/wallabag.lua|wallabag"))
    check("68.1: cała tabela wallabag (Prefix)", B("settings/wallabag.lua#wallabag"))
    check("68.1: zwykłe klucze wallabag dalej dozwolone", not B("settings/wallabag.lua|wallabag.server_url")
        and not B("settings/wallabag.lua|wallabag.client_id"))
    check("68.1: potomek zablokowanego dalej zablokowany", B("settings.reader.lua|httpinspector.autostart"))
    -- keys dangerous for the device (KOReader v2026.07.2)
    for _, k in ipairs({ "SSH_autostart", "SSH_allow_no_password", "SSH_key_only_auth", "SSH_force_kill_clients", "SSH_port",
        "SSH_cos_nowego", "ota_server", "ota_channel", "ota_cos_nowego", "http_proxy", "http_proxy_enabled", "terminal_shell",
        "calibre_wireless", "calibre_wireless_url", "plugins_disabled", "plugins_disable_external", "extra_plugin_paths",
        "httpinspector" }) do
        check("68.1: zablokowany " .. k, B("settings.reader.lua|" .. k) and B("settings.reader.lua#" .. k)
            and not Sync.allowed({ { file = "settings.reader.lua", prefix = "" } }, "settings.reader.lua#" .. k))
    end
    check("68.1: nadal dozwolone: footer, copt_*, profil z kropką", not B("settings.reader.lua|footer")
        and not B("settings.reader.lua#copt_line_spacing") and not B("settings/profiles.lua#Nocny v1.2"))
    -- junk entries from the server do not upset the plan
    local junk = { { file = 5, key = "a" }, { file = "settings.reader.lua", key = {} }, "x",
        { file = "settings.reader.lua", prefix = 3 }, { file = "settings.reader.lua", prefix = "", except = "x" } }
    local okj = pcall(Sync.plan, junk, { ["settings.reader.lua"] = { exists = true, data = { a = 1 } } }, {},
        { values = { [5] = "1" }, deleted = { 7, {} } })
    check("68.1: śmieciowe wpisy i nagrobki bez wyjątku", okj)

    -- infinite numbers: KOReader's dump would write inf/-inf
    for _, v in ipairs({ "1e999", "-1e999", "{[\"a\"]=1e400}", "{[1e999]=1}", ("9"):rep(400) }) do
        check("68.1: odrzuca nieskończoność " .. v:sub(1, 20), Sync.deserialize(v) == nil)
    end
    check("68.1: zwykłe duże liczby dalej przechodzą", Sync.deserialize("1e300") == 1e300 and Sync.deserialize("-2.5e-3") == -2.5e-3)

    -- safeguard for tombstones from the server: the same threshold as for local deletions
    local R = "settings.reader.lua"
    local ents = { { file = R, prefix = "copt_" } }
    local base, data = {}, {}
    for i = 1, 10 do base[R .. "#copt_k" .. i] = "1"; data["copt_k" .. i] = 1 end
    local function remote_with(n)
        local rv = { values = {}, deleted = {} }
        for i = 1, 10 do
            if i <= n then rv.deleted[#rv.deleted + 1] = R .. "#copt_k" .. i else rv.values[R .. "#copt_k" .. i] = "1" end
        end
        return rv
    end
    local function files() local d = {}; for k, v in pairs(data) do d[k] = v end; return { [R] = { exists = true, data = d } } end
    local p6 = Sync.plan(ents, files(), base, remote_with(6))
    local s6, n6, k6 = Sync.suspicious(p6, base)
    check("68.1: 6 z 10 nagrobków → wstrzymanie", s6 and n6 == 6 and k6 == "remote" and p6.remote_deletes == 6, tostring(n6))
    check("68.1: wstrzymanie nie dotyczy lokalnych usunięć", #p6.delete == 0)
    check("68.1: zgoda człowieka przepuszcza nagrobki", not Sync.suspicious(p6, base, true))
    local p5 = Sync.plan(ents, files(), base, remote_with(5))
    check("68.1: 5 z 10 nagrobków (połowa) przechodzi", not Sync.suspicious(p5, base) and p5.remote_deletes == 5)
    -- a missing file does not generate deletions -- also with tombstones from the server
    local p0 = Sync.plan(ents, { [R] = { exists = false, data = {} } }, base, remote_with(10))
    check("68.1: brak pliku: nagrobki nic nie usuwają i nie wstrzymują", p0.remote_deletes == 0 and not Sync.suspicious(p0, base))
    -- a local mass deletion is still reported as "local"; consent to tombstones does not let it through
    local pl = Sync.plan(ents, { [R] = { exists = true, data = {} } }, base, remote_with(0))
    local sl, nl, kl = Sync.suspicious(pl, base, true)
    check("68.1: lokalne masowe usunięcie dalej wstrzymuje", sl and nl == 10 and kl == "local")
    -- small base: no threshold (as before)
    local small = { [R .. "#copt_k1"] = "1" }
    check("68.1: mała baza bez bezpiecznika", not Sync.suspicious({ delete = {}, remote_deletes = 1 }, small))

    -- server address from pairing
    local PU = Sync.pairServerURL
    check("68.1: pair: https publiczny", PU("https://koligilo.example.com/") == "https://koligilo.example.com")
    check("68.1: pair: http w LAN / Tailscale / .local", PU("http://192.168.1.5:7210") == "http://192.168.1.5:7210"
        and PU("http://100.84.1.2:7210") ~= nil and PU("http://mac.local:7210") ~= nil)
    check("68.1: pair: http w internecie odrzucony", PU("http://8.8.8.8:7210") == nil and PU("http://evil.example:7210") == nil)
    check("68.1: pair: login, zapytanie, inny schemat, śmieci", PU("https://u:p@b.example") == nil and PU("https://b.example/?x") == nil
        and PU("ftp://b.example") == nil and PU(nil) == nil and PU("https://b.example/\nx") == nil)
    check("68.1: etykieta: host:port", Sync.serverLabel("https://b.example:8443/k") == "b.example:8443"
        and Sync.serverLabel("http://192.168.1.5:7210") == "http://192.168.1.5:7210")
end

-- TASK-70 ------------------------------------------------------------------------
do
    -- fonts/dictionaries: names are case-insensitive (FAT/exFAT, macOS)
    local fc = Sync.fontPlan({ font("foo.ttf", SHA1) }, {}, { ["Foo.ttf"] = 1000 })
    check("70: czcionka: obcy plik o tej samej nazwie z inną wielkością liter = konflikt",
        #fc.conflict == 1 and #fc.install == 0)
    local fm = Sync.fontPlan({ font("foo.ttf", SHA1) }, { ["Foo.ttf"] = SHA1 }, { ["Foo.ttf"] = 1000 })
    check("70: czcionka: zarządzana pod inną pisownią — nie przemianowujemy, nie kasujemy",
        #fm.invalid == 1 and #fm.install == 0 and #fm.update == 0 and #fm.remove == 0, #fm.remove)
    local fd = Sync.fontPlan({ font("A.ttf", SHA1), font("a.ttf", SHA2) }, {}, {})
    check("70: czcionka: dwie pisownie w celu = podwójny wpis", #fd.install == 1 and #fd.invalid == 1)
    local dc = Sync.dictPlan({ dict("gcide", SHA1) }, {}, { ["GCIDE"] = true })
    check("70: słownik: obcy katalog z inną wielkością liter = konflikt", #dc.conflict == 1 and #dc.install == 0)
    local dm = Sync.dictPlan({ dict("gcide", SHA1) }, { ["GCIDE"] = SHA1 }, { ["GCIDE"] = true })
    check("70: słownik: zarządzany pod inną pisownią — bez przemianowania i kasowania",
        #dm.invalid == 1 and #dm.update == 0 and #dm.remove == 0 and #dm.forget == 0)
    local dok = Sync.dictPlan({ dict("GCIDE", SHA2) }, { ["GCIDE"] = SHA1 }, { ["GCIDE"] = true })
    check("70: słownik: ta sama pisownia dalej się aktualizuje", #dok.update == 1)

    -- actions that open the network: a value from the server with toggle_ssh_server is not accepted,
    -- unless the same action is already in the local value
    local ent = { { file = "settings/gestures.lua", key = "gesture_reader" } }
    local ID = "settings/gestures.lua|gesture_reader"
    local evil = '{["tap_top_left_corner"]={["toggle_ssh_server"]=true}}'
    local fine = '{["tap_top_left_corner"]={["toggle_frontlight"]=true}}'
    check("70: newDangerous: napis w literale", Sync.newDangerous(evil, nil) == "toggle_ssh_server")
    check("70: newDangerous: też jako wartość listy (settings.order)",
        Sync.newDangerous('{["settings"]={["order"]={[1]="toggle_ssh_server"}}}', nil) == "toggle_ssh_server")
    check("70: newDangerous: zwykła akcja", Sync.newDangerous(fine, nil) == nil)
    check("70: newDangerous: tylko dokładna nazwa w cudzysłowie", Sync.newDangerous('{["a"]="toggle_ssh_server_x"}', nil) == nil
        and Sync.newDangerous('{["nazwa"]="my toggle_ssh_server profile"}', nil) == nil)
    check("70: newDangerous: już ustawiona lokalnie nie blokuje", Sync.newDangerous(evil, evil) == nil)
    local pe = Sync.plan(ent, { ["settings/gestures.lua"] = { data = { gesture_reader = { tap_top_left_corner = { toggle_frontlight = true } } }, exists = true } },
        {}, { values = { [ID] = evil } })
    check("70: plan: gest z SSH od serwera nie trafia do apply ani upload",
        next(pe.apply) == nil and next(pe.upload) == nil and pe.skipped[ID] ~= nil and pe.base[ID] == nil)
    local pg = Sync.plan(ent, { ["settings/gestures.lua"] = { data = { gesture_reader = {} }, exists = true } },
        {}, { values = { [ID] = fine } })
    check("70: plan: zwykły gest od serwera przechodzi", pg.apply[ID] == fine)
    local ploc = Sync.plan(ent, { ["settings/gestures.lua"] = { data = { gesture_reader = { tap_top_left_corner = { toggle_ssh_server = true } } }, exists = true } },
        {}, { values = { [ID] = evil } })
    check("70: plan: ta sama akcja ustawiona lokalnie nie blokuje synchronizacji", ploc.skipped[ID] == nil)

    -- kind of sync hold (tombstones from the server vs a local disappearance) for the panel
    check("70: blockedRecord: remote", Sync.blockedKind(Sync.blockedRecord(6, 100, "remote")) == "remote")
    check("70: blockedRecord: bez rodzaju / obcy rodzaj = lokalne", Sync.blockedKind(Sync.blockedRecord(6, 100)) == nil
        and Sync.blockedKind(Sync.blockedRecord(6, 100, "local")) == nil and Sync.blockedKind(nil) == nil)
    check("70: blockedRecord: zła liczba", Sync.blockedRecord(0, 100, "remote") == nil)

    check("71: prettyCode 8 znaków", Sync.prettyCode("ABCD2345") == "ABCD 2345")
    check("71: prettyCode 6 cyfr", Sync.prettyCode("123456") == "123 456")

    -- server response: types
    check("70: remoteOK: poprawna", Sync.remoteOK({ entries = {}, values = { a = "1" }, deleted = { "a" } }))
    check("70: remoteOK: minimalna", Sync.remoteOK({ entries = {} }))
    for name, bad in pairs({ ["nie tabela"] = "x", ["brak entries"] = {}, ["entries napis"] = { entries = "x" },
        ["values napis"] = { entries = {}, values = "x" }, ["wartość liczba"] = { entries = {}, values = { a = 1 } },
        ["deleted napis"] = { entries = {}, deleted = "x" }, ["deleted liczba"] = { entries = {}, deleted = { 5 } } }) do
        check("70: remoteOK odrzuca: " .. name, not Sync.remoteOK(bad))
    end
end

-- TASK-81: audit of pairing and synchronization ---------------------------------------
do
    local R81 = Sync.shouldSyncOnResume
    check("81: zegar cofnięty nie wyłącza automatu po wybudzeniu", R81(true, true, true, 5000, 1000, 900) == true)
    check("81: intervalPassed — zwykłe przypadki", Sync.intervalPassed(1000, 1900, 900) and not Sync.intervalPassed(1000, 1899, 900))
    check("81: intervalPassed — zegar cofnięty", Sync.intervalPassed(5000, 1000, 900) == true)
    check("81: intervalPassed — śmieci", Sync.intervalPassed(nil, 1000, 900) == false and Sync.intervalPassed("x", 1000, 900) == false)

    local f, segs, raw, prefix = Sync.parseID("settings/profiles.lua#a|b")
    check("81: wpis Prefix z kreską w nazwie", f == "settings/profiles.lua" and prefix == true and raw == "a|b" and #segs == 1 and segs[1] == "a|b")
    f, segs, raw, prefix = Sync.parseID("settings/profiles.lua#a.b")
    check("81: wpis Prefix bez zmian", f == "settings/profiles.lua" and prefix == true and raw == "a.b" and #segs == 1)
    f, segs, raw, prefix = Sync.parseID("settings.reader.lua|a.b#c")
    check("81: wpis Key z krzyżykiem w kluczu", f == "settings.reader.lua" and prefix == false and raw == "a.b#c" and #segs == 2 and segs[2] == "b#c")
    check("81: parseID śmieci", Sync.parseID("bezseparatora") == nil and Sync.parseID("plik|") == nil and Sync.parseID(5) == nil)

    local okid = "0123456789abcdef0123456789abcdef"
    check("81: pairStartOK poprawna odpowiedź", Sync.pairStartOK({ id = okid, code = "1234" }) and Sync.pairStartOK({ id = okid, code = "AB2CD3EF" }))
    check("81: pairStartOK bez id", not Sync.pairStartOK({ code = "1234" }))
    check("81: pairStartOK id nie-napis", not Sync.pairStartOK({ id = 5, code = "1234" }) and not Sync.pairStartOK({ id = {}, code = "1234" }))
    check("81: pairStartOK id ze ścieżką", not Sync.pairStartOK({ id = "../x", code = "1234" }) and not Sync.pairStartOK({ id = "a?b=c", code = "1234" }))
    check("81: pairStartOK kod nie-napis albo pusty", not Sync.pairStartOK({ id = okid, code = {} }) and not Sync.pairStartOK({ id = okid, code = 1234 })
        and not Sync.pairStartOK({ id = okid, code = "" }) and not Sync.pairStartOK({ id = okid, code = "12\n34" }))
    check("81: pairStartOK nie-tabela", not Sync.pairStartOK(nil) and not Sync.pairStartOK("x"))
    check("81: pairTTL", Sync.pairTTL(600) == 600 and Sync.pairTTL("600") == 600 and Sync.pairTTL(nil) == 600 and Sync.pairTTL({}) == 600
        and Sync.pairTTL(1) == 30 and Sync.pairTTL(1e9) == 3600 and Sync.pairTTL(0 / 0) == 600)

    check("81: http na .LOCAL wielkimi literami", Sync.pairServerURL("http://Mac.LOCAL:7210") == "http://Mac.LOCAL:7210")
    check("81: http na host publiczny nadal odrzucone", Sync.pairServerURL("http://Example.COM") == nil)
end

-- TASK-84: the address rule for readers -- THE SAME cases as readerURLCases in task84_test.go
do
    local cases = {
        { "https://koligilo.sypian.ski", "https://koligilo.sypian.ski" },
        { "https://koligilo.sypian.ski/", "https://koligilo.sypian.ski" },
        { "https://x.com:7210/sciezka/", "https://x.com:7210/sciezka" },
        { "https://x.com/koligilo", "https://x.com/koligilo" },
        { "https://x.com:443", "https://x.com:443" },
        { "https://xn--zdz-fxa.pl", "https://xn--zdz-fxa.pl" },
        { "http://192.168.1.5:7210", "http://192.168.1.5:7210" },
        { "http://10.0.0.2", "http://10.0.0.2" },
        { "http://172.16.0.1:7210", "http://172.16.0.1:7210" },
        { "http://172.32.0.1", false },
        { "http://100.64.1.2:7210", "http://100.64.1.2:7210" },
        { "http://100.128.0.1", false },
        { "http://127.0.0.1:7210", "http://127.0.0.1:7210" },
        { "http://localhost:7210", "http://localhost:7210" },
        { "http://mac.local:7210", "http://mac.local:7210" },
        { "http://Mac.LOCAL:7210", "http://Mac.LOCAL:7210" },
        { "http://box.tail0000.ts.net:7210", "http://box.tail0000.ts.net:7210" },
        { "http://example.com", false },
        { "http://macbook:7210", false },
        { "http://[fe80::1]:7210", false },
        { "https://user:pw@x.com", false },
        { "https://x.com/?a=1", false },
        { "https://x.com#f", false },
        { "https://x.com:0", false },
        { "https://x.com:65536", false },
        { "https://x.com:", false },
        { "https://x.com/a b", false },
        { "https://my_host.com", false },
        { "ftp://x.com", false },
        { "HTTPS://x.com", false },
        { "", false },
    }
    for _i, c in ipairs(cases) do
        local got = Sync.pairServerURL(c[1])
        check("84: pairServerURL(" .. c[1] .. ")", got == (c[2] or nil), tostring(got))
    end
    check("84: privateHost", Sync.privateHost("Mac.LOCAL") and Sync.privateHost("192.168.0.2") and not Sync.privateHost("example.com")
        and not Sync.privateHost(nil))
    local MC = Sync.manualCandidates
    local function same(a, b)
        if #a ~= #b then return false end
        for i = 1, #a do if a[i] ~= b[i] then return false end end
        return true
    end
    check("84: ręczny host publiczny — tylko https", same(MC("koligilo.example.org"), { "https://koligilo.example.org" }))
    check("84: ręczny host prywatny — https, potem http", same(MC(" 192.168.1.20:7210/ "), { "https://192.168.1.20:7210", "http://192.168.1.20:7210" }))
    check("84: ręczny z protokołem https", same(MC("https://x.com/"), { "https://x.com" }))
    check("84: ręczny http na hoście publicznym odrzucony", same(MC("http://x.com"), {}))
    check("84: ręczny http prywatny przyjęty", same(MC("http://mac.local:7210"), { "http://mac.local:7210" }))
    check("84: ręczny inny protokół", same(MC("ftp://x.com"), {}) and same(MC(""), {}) and same(MC(nil), {}))
    check("84: ręczny goła nazwa hosta", same(MC("macbook:7210"), { "https://macbook:7210" }))
end

-- TASK-85: redirects and pairing polling -----------------------------------------
do
    check("85: 308 na liście przekierowań", Sync.REDIRECT_CODES[308] and Sync.REDIRECT_CODES[301] and not Sync.REDIRECT_CODES[304])
    check("85: redirectLabel — host i schemat bez ścieżki",
        Sync.redirectLabel("http://a.test/x", "https://b.test:8443/api/v1/pair?q=1") == "https://b.test:8443")
    check("85: redirectLabel — adres względny", Sync.redirectLabel("http://a.test:7210/api/x", "/inne") == "http://a.test:7210")
    check("85: redirectLabel — bez loginu", Sync.redirectLabel("http://a.test/", "https://user:pw@b.test/") == "https://b.test")
    check("85: redirectLabel — znaki sterujące i śmieci", Sync.redirectLabel("http://a.test/", "https://b.test/\n") == nil
        and Sync.redirectLabel("http://a.test/", "") == nil and Sync.redirectLabel("http://a.test/", 5) == nil)
    check("85: redirectLabel — przycięty do 80 znaków", #Sync.redirectLabel("http://a.test/", "https://" .. string.rep("b", 200) .. ".test/") == 80)
    check("85: netDown", Sync.netDown(3) and Sync.netDown(10) and not Sync.netDown(2) and not Sync.netDown(nil))
end

print(string.format("%d ok, %d fail", passed, failed))
os.exit(failed == 0 and 0 or 1)

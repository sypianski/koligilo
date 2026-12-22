-- Test of the plugin installer from main.lua (I/O) outside the reader: KOReader modules
-- replaced with mocks (lfs/archiver/sha2 via shell tools: unzip,
-- sha256sum, python3 only for a ZIP with a malicious name).
--   lua tests/installer_test.lua   (from the repo directory)
package.path = "plugin/koligilo.koplugin/?.lua;" .. package.path
local Sync = require("sync")
-- The test checks Polish strings; a G_reader_settings mock without "language" would give English (TASK-67.5).
require("i18n").setLang("pl")

local passed, failed = 0, 0
local function check(name, cond, extra)
    if cond then passed = passed + 1
    else failed = failed + 1; print("FAIL: " .. name .. (extra and (" — " .. tostring(extra)) or "")) end
end

local function q(s) return "'" .. tostring(s):gsub("'", "'\\''") .. "'" end
local function sh(cmd) local ok = os.execute(cmd); return ok == true or ok == 0 end
local function out(cmd) local p = io.popen(cmd); local s = p:read("a"); p:close(); return s end
local function slurp(p) local f = io.open(p, "rb"); if not f then return nil end; local s = f:read("a"); f:close(); return s end
local function spit(p, s) local f = assert(io.open(p, "wb")); f:write(s); f:close() end

local TMP = out("mktemp -d"):gsub("%s+$", "")
local DATA = TMP .. "/data"
local ROOT = DATA .. "/plugins"
sh("mkdir -p " .. q(ROOT) .. " " .. q(TMP .. "/src"))

---------------------------------------------------------------- KOReader mocks
local shown = {}
local function widget(kind) return { new = function(_, o) o.kind = kind; return o end } end
-- koligilo restart window (Koligilo:askRestart): ConfirmBox with the buttons "Uruchom ponownie teraz" / "Zamknij"
local function isRestart(w) return w ~= nil and w.kind == "confirm" and w.ok_text == "Uruchom ponownie teraz" and w.cancel_text == "Zamknij" end
local served = {} -- url -> ZIP content
local broadcast, broadcast_fail = {}, false
local scheduled = {} -- UIManager:scheduleIn: { secs, f }
local P = package.preload
local reader_ui = {} -- .instance is set by the test: book open (true) / file manager (nil)
P["apps/reader/readerui"] = function() return reader_ui end
local fm_mod = {} -- .instance is set by the test: file manager (file_chooser.path, reinit)
P["apps/filemanager/filemanager"] = function() return fm_mod end
P["ui/event"] = function() return { new = function(_, name) return { name = name } end } end
P["ui/widget/confirmbox"] = function() return widget("confirm") end
P["ui/widget/infomessage"] = function() return widget("info") end
P["ui/widget/inputdialog"] = function() return widget("input") end
P["datastorage"] = function() return { getDataDir = function() return DATA end, getSettingsDir = function() return DATA end } end
P["device"] = function() return { model = "Test" } end
P["json"] = function() return { encode = function() return "{}" end, decode = function() return {} end } end
P["luasettings"] = function() return {} end
local online = true
P["ui/network/manager"] = function() return { runWhenOnline = function(_, f) f() end, isOnline = function() return online end } end
P["ui/uimanager"] = function() return {
    show = function(_, w) shown[#shown + 1] = w end, close = function() end, forceRePaint = function() end,
    broadcastEvent = function(_, e) if broadcast_fail then error("boom") end; broadcast[#broadcast + 1] = e.name end,
    nextTick = function() end,
    scheduleIn = function(_, secs, f) scheduled[#scheduled + 1] = { secs = secs, f = f } end, askForRestart = function(_, t) shown[#shown + 1] = { kind = "restart", text = t } end,
} end
P["ui/widget/container/widgetcontainer"] = function() return { extend = function(_, o) return o end } end
local requested = {} -- HTTP request URLs, in order
P["socket.http"] = function() return { request = function(req)
    requested[#requested + 1] = req.url
    local body = served[req.url]
    if not body then return 1, 404, {}, "404" end
    local sok, serr = req.sink(body) -- like LuaSocket: a sink returning nil, an error aborts the request
    if sok == nil and serr then return nil, serr end
    req.sink(nil)
    return 1, 200, { ["x-koligilo-sha256"] = "?" }, "200 OK"
end } end
P["socket"] = function() return { skip = function(n, ...) return select(n + 1, ...) end } end
P["socketutil"] = function() return { set_timeout = function() end, reset_timeout = function() end } end
P["ltn12"] = function() return {
    sink = { table = function(t) return function(c) if c then t[#t + 1] = c end; return 1 end end },
    source = { string = function(str) return str end },
} end
P["logger"] = function() return { warn = function() end } end
P["gettext"] = function() return function(s) return s end end
P["libs/libkoreader-lfs"] = function() return {
    attributes = function(p, what)
        if what == "size" then
            local n = tonumber(out("stat -c %s " .. q(p) .. " 2>/dev/null"))
            return n
        end
        -- like the real lfs.attributes, a symlink to a directory gives "directory" (symlinkattributes: "link");
        -- a symlink to a file stays "link", because that is what the plugin-packing test relies on
        if sh("test -d " .. q(p)) then return "directory" end
        if sh("test -L " .. q(p)) then return "link" end
        if sh("test -f " .. q(p)) then return "file" end
        return nil
    end,
    dir = function(p) return out("ls -a " .. q(p)):gmatch("[^\n]+") end,
    symlinkattributes = function(p, what)
        if what == "mode" then
            if sh("test -L " .. q(p)) then return "link" end
            if sh("test -d " .. q(p)) then return "directory" end
            if sh("test -f " .. q(p)) then return "file" end
        end
        return nil
    end,
} end
P["ffi/util"] = function() return {
    template = function(s, ...) local a = { ... }; return (s:gsub("%%(%d)", function(i) return tostring(a[tonumber(i)]) end)) end,
    purgeDir = function(p) sh("rm -rf " .. q(p)) end,
    realpath = function(p) local r = out("realpath -m " .. q(p) .. " 2>/dev/null"):gsub("%s+$", ""); return r ~= "" and r or nil end,
} end
P["util"] = function() return { makePath = function(p) return sh("mkdir -p " .. q(p)) end } end
P["ffi/sha2"] = function() return { sha256 = function(s)
    local f = TMP .. "/sha.in"
    local function digest() return out("sha256sum " .. q(f)):match("^(%x+)") end
    if s ~= nil then spit(f, s); return digest() end
    -- streaming mode like the real ffi/sha2: sha256() returns a function accepting chunks,
    -- and called with no argument -- the digest
    spit(f, "")
    return function(chunk)
        if chunk == nil then return digest() end
        local h = assert(io.open(f, "ab")); h:write(chunk); h:close()
    end
end } end
-- Archiver.Reader on unzip: entry type from attributes (l = link)
P["ffi/archiver"] = function()
    local Reader = {}
    Reader.__index = Reader
    function Reader.new() return setmetatable({}, Reader) end
    function Reader:open(path)
        self.path, self.list = path, {}
        for line in out("unzip -Z " .. q(path) .. " 2>/dev/null"):gmatch("[^\n]+") do
            local attr, name = line:match("^(%S+)%s+%S+%s+%S+%s+%S+%s+%S+%s+%S+%s+%S+%s+%S+%s+(.+)$")
            if attr and #attr == 10 then
                local mode = attr:sub(1, 1) == "l" and "link" or (name:sub(-1) == "/" and "directory" or "file")
                self.list[#self.list + 1] = { path = name, mode = mode, size = 1 }
            end
        end
        return #self.list > 0 or nil
    end
    function Reader:iterate() local i = 0; return function() i = i + 1; return self.list[i] end end
    function Reader:extractToPath(key, dest) return sh("unzip -p " .. q(self.path) .. " " .. q(key) .. " > " .. q(dest)) end
    function Reader:close() end
    -- Writer on zip: files collected in a working directory, packed at close()
    -- (TASK-13, Koligilo:packPlugin).
    local Writer = {}
    Writer.__index = Writer
    function Writer.new() return setmetatable({}, Writer) end
    function Writer:open(path)
        self.path = path
        self.stage = TMP .. "/wrstage-" .. tostring(os.time()) .. "-" .. tostring(math.random(1e6))
        sh("rm -rf " .. q(self.stage) .. " && mkdir -p " .. q(self.stage))
        return true
    end
    function Writer:addFileFromMemory(entry_path, content)
        local full = self.stage .. "/" .. entry_path
        local dir = full:match("^(.*)/[^/]*$")
        if dir then sh("mkdir -p " .. q(dir)) end
        spit(full, content)
        return true
    end
    function Writer:close()
        if self.stage then sh("cd " .. q(self.stage) .. " && zip -qry " .. q(self.path) .. " *") end
    end
    return { Reader = Reader, Writer = Writer }
end

local Koligilo = dofile("plugin/koligilo.koplugin/main.lua")
-- SAFEGUARD: self-update replaces the plugin directory on disk. main.lua loaded from the repo
-- thinks it lives in ./plugin/ -- without this the test would overwrite the real plugin with a mock.
-- We set the sandbox at class level, before anything is called.
Koligilo.selfParent, Koligilo.selfVersion = TMP .. "/selfroot", "0.8.0"
local settings_data = { server = "http://srv", token = "tok" }
local K = setmetatable({ settings = {
    readSetting = function(_, k) return settings_data[k] end,
    saveSetting = function(_, k, v) settings_data[k] = v end,
    delSetting = function(_, k) settings_data[k] = nil end,
    makeTrue = function(_, k) settings_data[k] = true end,
    flush = function() end, isTrue = function(_, k) return settings_data[k] == true end,
    nilOrTrue = function(_, k) return settings_data[k] == nil or settings_data[k] == true end,
} }, { __index = Koligilo })

---------------------------------------------------------------- test ZIPs
local function make_zip(dir, version, extra)
    local src = TMP .. "/src/" .. dir .. "-" .. version
    sh("rm -rf " .. q(src) .. " && mkdir -p " .. q(src .. "/" .. dir))
    spit(src .. "/" .. dir .. "/_meta.lua", 'return { name = "' .. dir:gsub("%.koplugin", "") .. '", version = "' .. version .. '" }\n')
    spit(src .. "/" .. dir .. "/main.lua", "-- " .. version .. "\nreturn {}\n")
    if extra then extra(src) end
    local z = src .. ".zip"
    sh("cd " .. q(src) .. " && zip -qry " .. q(z) .. " " .. q(dir))
    local body = slurp(z)
    local sha = out("sha256sum " .. q(z)):match("^(%x+)")
    served["http://srv/api/v1/plugins/" .. sha .. ".zip"] = body
    return { dir = dir, sha256 = sha, name = dir:gsub("%.koplugin", ""), version = version,
        url = "/api/v1/plugins/" .. sha .. ".zip" }
end
local function main_of(dir) return slurp(ROOT .. "/" .. dir .. "/main.lua") end
local function no_leftovers() return out("ls -a " .. q(ROOT) .. " | grep '^\\.koligilo-' || true") == "" end

local Archiver = require("ffi/archiver")

-- 1) installation
local foo1 = make_zip("foo.koplugin", "1.0")
local ok, err = K:applyPluginOp("install", foo1, Archiver)
check("install ok", ok, err)
check("install: pliki na miejscu", (main_of("foo.koplugin") or ""):find("1.0"))
local mk = Sync.markerDecode(slurp(ROOT .. "/foo.koplugin/.koligilo"))
check("install: znacznik z sha256", mk.sha256 == foo1.sha256 and mk.version == "1.0")
check("install: brak katalogów roboczych", no_leftovers())

-- 2) wrong sha256 sum: old version untouched
local foo2 = make_zip("foo.koplugin", "2.0")
local bad = {}; for k, v in pairs(foo2) do bad[k] = v end
bad.sha256 = ("0"):rep(64)
ok, err = K:applyPluginOp("update", bad, Archiver)
check("zła sha: odmowa", not ok and tostring(err):find("sha256"), err)
check("zła sha: stara wersja nietknięta", (main_of("foo.koplugin") or ""):find("1.0")
    and Sync.markerDecode(slurp(ROOT .. "/foo.koplugin/.koligilo")).sha256 == foo1.sha256)
check("zła sha: brak śmieci", no_leftovers())

-- 3) update
ok, err = K:applyPluginOp("update", foo2, Archiver)
check("update ok", ok, err)
check("update: nowa wersja", (main_of("foo.koplugin") or ""):find("2.0"))
check("update: stara usunięta, brak śmieci", no_leftovers())

-- 4) zip-slip and link: refusal with no changes
local evil = make_zip("evil.koplugin", "1.0")
local ez = TMP .. "/evil.zip"
sh("python3 -c " .. q([[
import zipfile,sys
z=zipfile.ZipFile(sys.argv[1],'w')
z.writestr('evil.koplugin/_meta.lua','return {}')
z.writestr('evil.koplugin/main.lua','return {}')
z.writestr('evil.koplugin/../../pwned.lua','x')
z.close()]]) .. " " .. q(ez))
local eb = slurp(ez)
evil.sha256 = out("sha256sum " .. q(ez)):match("^(%x+)")
evil.url = "/api/v1/plugins/" .. evil.sha256 .. ".zip"
served["http://srv" .. evil.url] = eb
ok, err = K:applyPluginOp("install", evil, Archiver)
check("zip-slip: odmowa", not ok and tostring(err):find("ścieżka"), err)
check("zip-slip: nic nie powstało", not sh("test -e " .. q(ROOT .. "/evil.koplugin")) and not sh("test -e " .. q(DATA .. "/pwned.lua"))
    and not sh("test -e " .. q(TMP .. "/pwned.lua")) and no_leftovers())
local lnk = make_zip("lnk.koplugin", "1.0", function(src) sh("ln -s /etc/passwd " .. q(src .. "/lnk.koplugin/x")) end)
ok, err = K:applyPluginOp("install", lnk, Archiver)
check("link w ZIP-ie: odmowa", not ok and tostring(err):find("typ"), err)

-- 5) manual directories are untouchable
sh("mkdir -p " .. q(ROOT .. "/reczna.koplugin") .. " && echo 'return {version=\"9\", fullname = _(\"Ręczna wtyczka\")}' > " .. q(ROOT .. "/reczna.koplugin/_meta.lua"))
ok, err = K:applyPluginOp("remove", { dir = "reczna.koplugin" }, Archiver)
check("remove bez znacznika: odmowa", not ok and sh("test -d " .. q(ROOT .. "/reczna.koplugin")), err)
local rz = make_zip("reczna.koplugin", "1.0")
ok = K:applyPluginOp("install", rz, Archiver)
check("install na ręczny katalog: odmowa", not ok and slurp(ROOT .. "/reczna.koplugin/_meta.lua"):find("9"))
ok = K:applyPluginOp("update", rz, Archiver)
check("update ręcznego: odmowa", not ok and not sh("test -e " .. q(ROOT .. "/reczna.koplugin/main.lua")))
sh("mkdir -p " .. q(ROOT .. "/koligilo.koplugin") .. " && touch " .. q(ROOT .. "/koligilo.koplugin/.koligilo"))
ok = K:applyPluginOp("remove", { dir = "koligilo.koplugin" }, Archiver)
check("koligilo.koplugin nigdy", not ok and sh("test -d " .. q(ROOT .. "/koligilo.koplugin")))

-- 6) inventory
local inv = K:pluginInventory()
check("inwentarz: foo zarządzana z sha", inv["foo.koplugin"] and inv["foo.koplugin"].managed and inv["foo.koplugin"].sha256 == foo2.sha256
    and inv["foo.koplugin"].version == "2.0")
check("inwentarz: ręczna niezarządzana, wersja z _meta", inv["reczna.koplugin"] and not inv["reczna.koplugin"].managed
    and inv["reczna.koplugin"].version == "9")
check("inwentarz: fullname z _meta (gettext) idzie do panelu", inv["reczna.koplugin"] and inv["reczna.koplugin"].fullname == "Ręczna wtyczka")
check("inwentarz: koligilo niezarządzany mimo znacznika", inv["koligilo.koplugin"] and not inv["koligilo.koplugin"].managed)
-- origin (TASK-43): built-in plugins directory different from the data directory
check("origin: ręczna w katalogu danych = manual", inv["reczna.koplugin"].origin == "manual")
check("origin: zarządzana = puste", inv["foo.koplugin"].origin == nil)
local BI = TMP .. "/builtin"
sh("mkdir -p " .. q(BI .. "/calibre.koplugin") .. " " .. q(BI .. "/reczna.koplugin"))
spit(BI .. "/calibre.koplugin/_meta.lua", 'return { name = "calibre", fullname = "Calibre", version = "1" }')
spit(BI .. "/reczna.koplugin/_meta.lua", 'return { name = "reczna", version = "0" }')
K.BUILTIN_PLUGINS_DIR = BI
local inv_o = K:pluginInventory()
check("origin: tylko w instalacji = builtin", inv_o["calibre.koplugin"] and inv_o["calibre.koplugin"].origin == "builtin")
check("origin: kopia w instalacji i danych = manual", inv_o["reczna.koplugin"].origin == "manual")
check("origin: zarządzana nadal puste", inv_o["foo.koplugin"].origin == nil)
K.BUILTIN_PLUGINS_DIR = ROOT -- the same directory as the data (Kindle/Kobo): origin cannot be determined
local inv_s = K:pluginInventory()
check("origin: wspólny katalog = puste", inv_s["reczna.koplugin"].origin == nil and inv_s["foo.koplugin"].origin == nil)
K.BUILTIN_PLUGINS_DIR = nil -- the class value comes back
check("BUILTIN_PLUGINS_DIR bezwzględny (nie zależy od cwd, TASK-66)", Koligilo.BUILTIN_PLUGINS_DIR:sub(1, 1) == "/")

-- 6b) TASK-65/66: extra_plugin_paths -- data directory not loaded, manual copies in extra
local EX = TMP .. "/shared/plugins"
sh("mkdir -p " .. q(EX .. "/kopad.koplugin") .. " " .. q(EX .. "/foo.koplugin"))
spit(EX .. "/kopad.koplugin/_meta.lua", 'return { name = "kopad", version = "7" }')
spit(EX .. "/foo.koplugin/_meta.lua", 'return { name = "foo", version = "0" }')
local extra_val
K.extraPluginPaths = function() return extra_val end
check("ścieżki: bez extra_plugin_paths katalog danych wczytywany", K:pluginLoadStatus() == true)
extra_val = { EX .. "/" }
local ld, exs = K:pluginLoadStatus()
check("ścieżki: Deck — katalog danych niewczytywany", ld == false and #exs == 1 and exs[1] == EX, tostring(ld))
extra_val = { EX .. "/", ROOT .. "/" }
check("ścieżki: z dopisanym katalogiem danych wczytywany", K:pluginLoadStatus() == true)
extra_val = EX -- string, without trailing /
local inv_x = K:pluginInventory()
check("inwentarz: wtyczka z extra_plugin_paths = ręczna", inv_x["kopad.koplugin"] and not inv_x["kopad.koplugin"].managed
    and inv_x["kopad.koplugin"].origin == "manual" and inv_x["kopad.koplugin"].version == "7")
check("inwentarz: zarządzana z ręczną kopią w extra = konflikt (nie ruszamy)", inv_x["foo.koplugin"] and not inv_x["foo.koplugin"].managed)
local kz = make_zip("kopad.koplugin", "8.0")
local plan_x = Sync.pluginPlan({ kz }, inv_x)
check("plan: kopia w extra → konflikt, nie instalacja", #plan_x.install == 0 and #plan_x.conflict == 1)
ok, err = K:applyPluginOp("install", kz, Archiver)
check("install przy kopii w extra: odmowa z katalogiem, bez plików", not ok and tostring(err):find(EX, 1, true)
    and not sh("test -e " .. q(ROOT .. "/kopad.koplugin")) and no_leftovers(), err)

-- repair (adding the path) -- only after confirmation, without removing existing paths
K.extraPluginPaths = nil -- the method from the class reads G_reader_settings
local grs_data = { extra_plugin_paths = { EX .. "/" } }
_G.G_reader_settings = { readSetting = function(_, k) return grs_data[k] end,
    saveSetting = function(_, k, v) grs_data[k] = v end, flush = function() end }
local bar = make_zip("bar.koplugin", "3.1")
check("naprawa: bar zainstalowany do katalogu danych", K:applyPluginOp("install", bar, Archiver))
-- manual copy (no marker) in both directories: refusal, nothing changed
sh("mkdir -p " .. q(ROOT .. "/kopad.koplugin"))
shown = {}
K:fixPluginPath()
check("naprawa: ręczny duplikat → odmowa bez zmian", #shown == 1 and shown[1].kind == "info"
    and #grs_data.extra_plugin_paths == 1 and sh("test -d " .. q(ROOT .. "/kopad.koplugin")), shown[1] and shown[1].text)
sh("rm -rf " .. q(ROOT .. "/kopad.koplugin"))
shown = {}
K:fixPluginPath()
local cb = shown[1]
check("naprawa: okno potwierdzenia z listą wersji i duplikatem", cb and cb.kind == "confirm"
    and cb.text:find("bar 3.1 (koligilo)", 1, true) and cb.text:find("foo 2.0 (koligilo)", 1, true)
    and cb.text:find(EX, 1, true) and cb.ok_text == "Usuń duplikaty i dopisz", cb and cb.text)
check("naprawa: przed potwierdzeniem nic nie zmienione", #grs_data.extra_plugin_paths == 1 and sh("test -d " .. q(ROOT .. "/foo.koplugin")))
cb.ok_callback()
local np = grs_data.extra_plugin_paths
check("naprawa: dopisany katalog danych, stara ścieżka została", #np == 2 and np[1] == EX .. "/" and np[2] == ROOT .. "/")
check("naprawa: zarządzany duplikat usunięty, reszta została, restart", not sh("test -e " .. q(ROOT .. "/foo.koplugin"))
    and sh("test -d " .. q(ROOT .. "/bar.koplugin")) and isRestart(shown[#shown]))
check("naprawa: po dopisaniu wczytywany", K:pluginLoadStatus() == true)
shown = {}
K:fixPluginPath()
check("naprawa: drugi raz — nic do zrobienia", #shown == 1 and shown[1].kind == "info" and #grs_data.extra_plugin_paths == 2)
_G.G_reader_settings = nil
settings_data.plugin_results = nil
-- foo comes back (managed, as before 6b), the rest cleaned up
sh("rm -rf " .. q(TMP .. "/shared") .. " " .. q(ROOT .. "/bar.koplugin"))
check("6b: foo z powrotem", K:applyPluginOp("install", foo2, Archiver))

-- 6c) TASK-66: install onto a directory WITH a marker (installed in a previous run)
local n_req = #requested
ok, err = K:applyPluginOp("install", foo2, Archiver)
check("install na nasz katalog, ta sama wersja: ok bez pobierania", ok and #requested == n_req
    and (main_of("foo.koplugin") or ""):find("2.0") and no_leftovers(), err)
local foo3 = make_zip("foo.koplugin", "3.0")
ok, err = K:applyPluginOp("install", foo3, Archiver)
check("install na nasz katalog, inna wersja: podmiana jak update", ok and (main_of("foo.koplugin") or ""):find("3.0")
    and Sync.markerDecode(slurp(ROOT .. "/foo.koplugin/.koligilo")).sha256 == foo3.sha256 and no_leftovers(), err)
ok, err = K:applyPluginOp("install", rz, Archiver)
check("install na katalog bez znacznika: nadal „ręcznie zainstalowana”", not ok and tostring(err):find("ręcznie"), err)
check("6c: foo z powrotem w 2.0", K:applyPluginOp("update", foo2, Archiver) and (main_of("foo.koplugin") or ""):find("2.0"))

-- 6d) TASK-97: adoption of a manually installed plugin (HiBreak: manual copies in the data directory)
do
    local function no_work_dirs() return out("ls -a " .. q(ROOT) .. " | grep '^\\.koligilo-\\(new\\|old\\|dl\\)' || true") == "" end
    sh("mkdir -p " .. q(ROOT .. "/przej.koplugin"))
    spit(ROOT .. "/przej.koplugin/_meta.lua", 'return { name = "przej", version = "0.5" }')
    spit(ROOT .. "/przej.koplugin/main.lua", "-- reczna 0.5\nreturn {}\n")
    local inv_a = K:pluginInventory()
    check("adopt: ręczna tylko w katalogu danych jest do przejęcia", inv_a["przej.koplugin"] and inv_a["przej.koplugin"].adoptable == true)
    check("adopt: zarządzana, koligilo i niedostępna nie są", not inv_a["foo.koplugin"].adoptable
        and not inv_a["koligilo.koplugin"].adoptable)
    local pz = make_zip("przej.koplugin", "1.2")
    local plan_a = Sync.pluginPlan({ pz, foo2 }, inv_a)
    check("adopt: plan ma adopt, nie konflikt", #plan_a.adopt == 1 and plan_a.adopt[1].old_version == "0.5"
        and #plan_a.conflict == 0 and #plan_a.install == 0 and not Sync.pluginPlanEmpty(plan_a))
    check("adopt: klucz planu i wyniki", Sync.pluginPlanKey(plan_a) == "adopt:przej.koplugin@" .. pz.sha256
        and Sync.pluginResults(plan_a, "rejected")[1].action == "adopt", Sync.pluginPlanKey(plan_a))

    -- window: without consent nothing changes, the window shows old -> new
    shown = {}
    settings_data.plugin_results = nil
    K:handlePlugins({ pz, foo2 }, inv_a, false, 0)
    local bx = shown[1]
    check("adopt: okno z sekcją przejęcia i wersjami", bx and bx.kind == "confirm" and bx.text:find("Przejąć", 1, true)
        and bx.text:find("0.5 → 1.2", 1, true), bx and bx.text)
    check("adopt: zamiast konfliktu wynik „pending”", (settings_data.plugin_results or {})[1]
        and settings_data.plugin_results[1].status == "pending" and settings_data.plugin_results[1].action == "adopt"
        and not settings_data.plugin_results[2])
    settings_data.plugin_results = nil
    check("adopt: przed zgodą nic nie zmienione", not sh("test -e " .. q(ROOT .. "/przej.koplugin/.koligilo"))
        and (slurp(ROOT .. "/przej.koplugin/main.lua") or ""):find("reczna", 1, true))
    bx.cancel_callback()
    check("adopt: odmowa → rejected z akcją adopt", (settings_data.plugin_results or {})[1]
        and settings_data.plugin_results[1].status == "rejected" and settings_data.plugin_results[1].action == "adopt")
    settings_data.plugin_results = nil
    shown = {}
    K:handlePlugins({ pz, foo2 }, inv_a, false, 0)
    shown[1].ok_callback()
    local mk_a = Sync.markerDecode(slurp(ROOT .. "/przej.koplugin/.koligilo") or "")
    check("adopt: zgoda → zarządzana, nowa wersja", mk_a.sha256 == pz.sha256 and (main_of("przej.koplugin") or ""):find("1.2", 1, true))
    check("adopt: ręczna kopia w kopii zapasowej (nie wczytywanej)", (slurp(ROOT .. "/.koligilo-manual-przej/main.lua") or ""):find("reczna", 1, true)
        and not sh("test -e " .. q(ROOT .. "/.koligilo-manual-przej.koplugin")) and no_work_dirs())
    local last_r = (settings_data.plugin_results or {})[#(settings_data.plugin_results or {})]
    check("adopt: wynik ok z akcją adopt (po wpisie pending)", last_r and last_r.status == "ok" and last_r.action == "adopt"
        and settings_data.plugin_results[1].status == "pending")
    settings_data.plugin_results = nil
    -- after adoption a regular update does not touch the backup of the manual version
    local pz2 = make_zip("przej.koplugin", "1.3")
    check("adopt: kolejna aktualizacja jak update", K:applyPluginOp("update", pz2, Archiver) and no_work_dirs()
        and (slurp(ROOT .. "/.koligilo-manual-przej/main.lua") or ""):find("reczna", 1, true))
    -- adopt onto a directory that already has a marker (another version): replaced without overwriting the manual copy
    check("adopt: katalog już nasz → bez nadpisania kopii ręcznej", K:applyPluginOp("adopt", pz, Archiver)
        and (slurp(ROOT .. "/.koligilo-manual-przej/main.lua") or ""):find("reczna", 1, true), nil)
    sh("rm -rf " .. q(ROOT .. "/przej.koplugin") .. " " .. q(ROOT .. "/.koligilo-manual-przej"))

    -- not adoptable: built-in copy, extra_plugin_paths, symlink, shared directory
    local BI2, EX2 = TMP .. "/b2", TMP .. "/e2"
    sh("mkdir -p " .. q(ROOT .. "/wb.koplugin") .. " " .. q(BI2 .. "/wb.koplugin") .. " " .. q(ROOT .. "/ex.koplugin") .. " " .. q(EX2 .. "/ex.koplugin")
        .. " " .. q(TMP .. "/real/ln.koplugin") .. " && ln -s " .. q(TMP .. "/real/ln.koplugin") .. " " .. q(ROOT .. "/ln.koplugin"))
    for _i, d in ipairs({ ROOT .. "/wb.koplugin", BI2 .. "/wb.koplugin", ROOT .. "/ex.koplugin", EX2 .. "/ex.koplugin", TMP .. "/real/ln.koplugin" }) do
        spit(d .. "/_meta.lua", 'return { name = "x", version = "1" }')
    end
    K.BUILTIN_PLUGINS_DIR = BI2
    K.extraPluginPaths = function() return { EX2 } end
    local inv_n = K:pluginInventory()
    check("adopt: kopia wbudowana → nie do przejęcia", inv_n["wb.koplugin"] and not inv_n["wb.koplugin"].adoptable)
    check("adopt: kopia w extra_plugin_paths → nie do przejęcia", inv_n["ex.koplugin"] and not inv_n["ex.koplugin"].adoptable)
    check("adopt: dowiązanie → nie do przejęcia", inv_n["ln.koplugin"] and not inv_n["ln.koplugin"].adoptable)
    local pn_ = Sync.pluginPlan({ make_zip("wb.koplugin", "2"), make_zip("ex.koplugin", "2"), make_zip("ln.koplugin", "2") }, inv_n)
    check("adopt: nieprzejmowalne dają konflikt", #pn_.adopt == 0 and #pn_.conflict == 3)
    -- checked again right before the change (the inventory might be stale)
    ok, err = K:applyPluginOp("adopt", make_zip("ex.koplugin", "2"), Archiver)
    check("adopt op: kopia w extra → odmowa, nic nie zmienione", not ok and tostring(err):find(EX2, 1, true)
        and not sh("test -e " .. q(ROOT .. "/ex.koplugin/.koligilo")) and no_work_dirs(), err)
    ok, err = K:applyPluginOp("adopt", make_zip("ln.koplugin", "2"), Archiver)
    check("adopt op: dowiązanie → odmowa", not ok and sh("test -L " .. q(ROOT .. "/ln.koplugin")), err)
    ok, err = K:applyPluginOp("adopt", make_zip("brak.koplugin", "2"), Archiver)
    check("adopt op: brak katalogu → odmowa", not ok and not sh("test -e " .. q(ROOT .. "/brak.koplugin")), err)
    K.BUILTIN_PLUGINS_DIR = ROOT -- Kindle/Kobo: installation = data, built-in plugins cannot be told apart
    K.extraPluginPaths = function() return nil end
    check("adopt: wspólny katalog instalacji i danych → nie do przejęcia", not K:pluginInventory()["wb.koplugin"].adoptable)
    K.BUILTIN_PLUGINS_DIR = nil
    K.extraPluginPaths = nil
    sh("rm -rf " .. q(ROOT .. "/wb.koplugin") .. " " .. q(ROOT .. "/ex.koplugin") .. " " .. q(ROOT .. "/ln.koplugin")
        .. " " .. q(BI2) .. " " .. q(EX2) .. " " .. q(TMP .. "/real"))
end

-- 7) handlePlugins: without confirmation nothing changes; refusal -> rejected
local bar = make_zip("bar.koplugin", "1.0")
local target = { foo2, bar } -- foo up to date, bar to install
shown = {}
local showed = K:handlePlugins(target, K:pluginInventory(), false, 0)
local box = shown[1]
check("potwierdzenie pokazane", showed and box and box.kind == "confirm" and box.text:find("bar 1.0", 1, true), box and box.text)
check("przed zgodą nic nie zainstalowano", not sh("test -e " .. q(ROOT .. "/bar.koplugin")))
box.cancel_callback()
check("odmowa: nic nie zainstalowano", not sh("test -e " .. q(ROOT .. "/bar.koplugin")))
local pend = settings_data.plugin_results or {}
check("odmowa: wynik rejected", #pend == 1 and pend[1].status == "rejected" and pend[1].dir == "bar.koplugin")
check("odmowa: w tle nie pytamy drugi raz", K:handlePlugins(target, K:pluginInventory(), true, 0) == false)
settings_data.plugin_results = nil

shown = {}
K:handlePlugins(target, K:pluginInventory(), false, 0)
shown[1].ok_callback()
check("zgoda: zainstalowano", (main_of("bar.koplugin") or ""):find("1.0"))
pend = settings_data.plugin_results or {}
check("zgoda: wynik ok", #pend == 1 and pend[1].status == "ok" and pend[1].action == "install", pend[1] and pend[1].error)
check("zgoda: prośba o restart", isRestart(shown[#shown]))
settings_data.plugin_results = nil

-- 8) removal from the list -> we remove only managed ones, after consent
shown = {}
K:handlePlugins({}, K:pluginInventory(), false, 0)
check("remove: w oknie tylko zarządzane", shown[1].text:find("foo.koplugin", 1, true) and shown[1].text:find("bar.koplugin", 1, true)
    and not shown[1].text:find("reczna", 1, true) and not shown[1].text:find("koligilo.koplugin", 1, true))
shown[1].ok_callback()
check("remove: zarządzane usunięte", not sh("test -e " .. q(ROOT .. "/foo.koplugin")) and not sh("test -e " .. q(ROOT .. "/bar.koplugin")))
check("remove: ręczne i koligilo zostały", sh("test -d " .. q(ROOT .. "/reczna.koplugin")) and sh("test -d " .. q(ROOT .. "/koligilo.koplugin")))

-- 9) no state from the server: nothing
shown = {}
check("target nil: bez okna", K:handlePlugins(nil, K:pluginInventory(), false, 0) == false and #shown == 0)

-- 10) TASK-13: sending a plugin to the server -- packing skips symlinks and .koligilo
sh("mkdir -p " .. q(ROOT .. "/kopad.koplugin/lib"))
spit(ROOT .. "/kopad.koplugin/_meta.lua", 'return { name = "kopad", version = "3.0" }\n')
spit(ROOT .. "/kopad.koplugin/main.lua", "return {}\n")
spit(ROOT .. "/kopad.koplugin/lib/x.lua", "return 1\n")
spit(ROOT .. "/kopad.koplugin/.koligilo", "sha256=" .. ("a"):rep(64) .. "\n") -- should not end up in the ZIP
sh("ln -s /etc/passwd " .. q(ROOT .. "/kopad.koplugin/lib/link"))

local sendable_names = {}
for _i, d in ipairs(K:sendableInventory()) do sendable_names[d] = true end
check("sendable: widzi kopad", sendable_names["kopad.koplugin"])
check("sendable: nie widzi koligilo.koplugin", not sendable_names["koligilo.koplugin"])
local pack_list = K:pluginPackList("kopad.koplugin")
local pl = {}
for _i, p in ipairs(pack_list) do pl[p] = true end
check("packList: pliki właściwe", pl["_meta.lua"] and pl["main.lua"] and pl["lib/x.lua"])
check("packList: bez symlinku i bez .koligilo", not pl[".koligilo"] and not pl["lib/link"])

local body, perr = K:packPlugin(Archiver, "kopad.koplugin")
check("packPlugin: zwraca treść ZIP-a", body ~= nil, perr)
check("packPlugin: brak śmieci roboczych", no_leftovers())
if body then
    local zp = TMP .. "/sent.zip"
    spit(zp, body)
    local names = out("unzip -Z1 " .. q(zp) .. " 2>/dev/null")
    check("packPlugin: ZIP zawiera pliki wtyczki", names:find("kopad.koplugin/main.lua", 1, true)
        and names:find("kopad.koplugin/lib/x.lua", 1, true), names)
    check("packPlugin: ZIP nie zawiera symlinku ani znacznika", not names:find("lib/link", 1, true)
        and not names:find("kopad.koplugin/.koligilo", 1, true), names)
end

---------------------------------------------------------------- fonts (TASK-36, PC-018)
local FDIR = DATA .. "/fonts/koligilo"
local function sha_of(body) local f = TMP .. "/fsha.in"; spit(f, body); return out("sha256sum " .. q(f)):match("^(%x+)") end
local function serve_font(file, body)
    local sha = sha_of(body)
    served["http://srv/api/v1/fonts/" .. sha] = body
    return { file = file, sha256 = sha, size = #body, url = "/api/v1/fonts/" .. sha }
end
local TTF = "\0\1\0\0" .. ("x"):rep(200)
local ftA = serve_font("Charis.ttf", TTF .. "A")
local ftB = serve_font("Gentium Book.otf", "OTTO" .. ("y"):rep(200))
sh("mkdir -p " .. q(DATA .. "/fonts"))
spit(DATA .. "/fonts/Reczna.ttf", TTF .. "R")           -- manually added, in the top-level directory
spit(DATA .. "/fonts/Za-mala.ttf", "short")             -- too small to send
sh("mkdir -p " .. q(FDIR))
spit(FDIR .. "/Obca.ttf", TTF .. "O")                   -- in our directory, but not from the manifest

local r = K:handleFonts({ ftA, ftB })
check("font: instalacja dwóch", r.n == 2 and #r.failures == 0, table.concat(r.failures, "; "))
check("font: pliki na miejscu", slurp(FDIR .. "/Charis.ttf") == TTF .. "A" and slurp(FDIR .. "/Gentium Book.otf") ~= nil)
local mfont = Sync.fontManifestDecode(slurp(FDIR .. "/" .. Sync.FONT_MANIFEST))
check("font: manifest zawiera tylko zainstalowane", mfont["Charis.ttf"] == ftA.sha256 and mfont["Gentium Book.otf"] == ftB.sha256 and mfont["Obca.ttf"] == nil)
check("font: brak plików roboczych", out("ls -a " .. q(FDIR) .. " | grep '\\.new$' || true") == "")
local inv = K:fontInventory()
check("font: inwentarz", #inv == 2 and inv[1].file == "Charis.ttf" and inv[2].file == "Gentium Book.otf")

-- another synchronization with no changes does nothing
check("font: bez zmian", K:handleFonts({ ftA, ftB }).n == 0)

-- conflict with a foreign file in our directory
local ftForeign = serve_font("Obca.ttf", TTF .. "N")
r = K:handleFonts({ ftA, ftB, ftForeign })
check("font: konflikt nie nadpisuje", r.n == 0 and slurp(FDIR .. "/Obca.ttf") == TTF .. "O")

-- wrong sum: nothing written, old file untouched
local ftA2 = serve_font("Charis.ttf", TTF .. "A2")
local badf = {}; for k, v in pairs(ftA2) do badf[k] = v end
badf.sha256 = ("0"):rep(64)
r = K:handleFonts({ badf, ftB })
check("font: zła suma — błąd", r.n == 0 and #r.failures == 1 and r.failures[1]:find("sha256"), r.failures[1])
check("font: zła suma — stary plik nietknięty", slurp(FDIR .. "/Charis.ttf") == TTF .. "A")
check("font: zła suma — brak śmieci", out("ls -a " .. q(FDIR) .. " | grep '\\.new$' || true") == "")

-- correct sum, but it is not a font (e.g. an HTML page from a proxy)
local html = "<html>" .. ("z"):rep(200)
local ftH = serve_font("Html.ttf", html)
r = K:handleFonts({ ftA, ftB, ftH })
check("font: nie-czcionka odrzucona", r.n == 0 and #r.failures == 1 and slurp(FDIR .. "/Html.ttf") == nil)

-- update
r = K:handleFonts({ ftA2, ftB })
check("font: update", r.n == 1 and slurp(FDIR .. "/Charis.ttf") == TTF .. "A2"
    and Sync.fontManifestDecode(slurp(FDIR .. "/" .. Sync.FONT_MANIFEST))["Charis.ttf"] == ftA2.sha256)

-- removal: only what is in the manifest
r = K:handleFonts({ ftB })
check("font: usunięcie zarządzanej", r.n == 1 and slurp(FDIR .. "/Charis.ttf") == nil)
r = K:handleFonts({})
check("font: pusty cel czyści manifest", r.n == 1 and slurp(FDIR .. "/Gentium Book.otf") == nil
    and next(Sync.fontManifestDecode(slurp(FDIR .. "/" .. Sync.FONT_MANIFEST))) == nil)
check("font: ręcznych nie ruszamy", slurp(FDIR .. "/Obca.ttf") == TTF .. "O" and slurp(DATA .. "/fonts/Reczna.ttf") == TTF .. "R")
check("font: pusty inwentarz", #K:fontInventory() == 0)

-- disallowed name and upload
ok, err = K:applyFontOp("install", { file = "../x.ttf", sha256 = ftA.sha256, url = ftA.url }, {})
check("font: ścieżka w nazwie odrzucona", not ok)
local sf = K:sendableFonts()
check("font: do wysłania tylko Reczna.ttf", #sf == 1 and sf[1].file == "Reczna.ttf", #sf)

-- 11) TASK-39: koligilo self-update (separate path; applyPluginOp still refuses -- test 6)
local SELF = TMP .. "/selfroot"
local SELFDIR = SELF .. "/koligilo.koplugin"
local function self_leftovers() return out("ls -a " .. q(SELF) .. " | grep '^\\.koligilo-' || true") end
local function self_install(version)
    sh("rm -rf " .. q(SELF) .. " && mkdir -p " .. q(SELFDIR))
    spit(SELFDIR .. "/_meta.lua", 'return { name = "koligilo", version = "' .. version .. '" }\n')
    spit(SELFDIR .. "/main.lua", "-- stary\nreturn {}\n")
    spit(SELFDIR .. "/sync.lua", "-- stary\nreturn {}\n")
    spit(SELFDIR .. "/ustawienie-gracza.txt", "nie powinno przeżyć podmiany katalogu\n")
end
-- zip like the server's: just the koligilo.koplugin directory; sha computed from the zip bytes
local function self_zip(version, tweak, meta_version)
    local src = TMP .. "/src/self-" .. version
    sh("rm -rf " .. q(src) .. " && mkdir -p " .. q(src .. "/koligilo.koplugin"))
    spit(src .. "/koligilo.koplugin/_meta.lua", 'return { name = "koligilo", version = "' .. (meta_version or version) .. '" }\n')
    spit(src .. "/koligilo.koplugin/main.lua", "-- nowy " .. version .. "\nreturn {}\n")
    spit(src .. "/koligilo.koplugin/sync.lua", "-- nowy " .. version .. "\nreturn {}\n")
    if tweak then tweak(src .. "/koligilo.koplugin") end
    local z = src .. ".zip"
    sh("rm -f " .. q(z) .. " && cd " .. q(src) .. " && zip -qry " .. q(z) .. " koligilo.koplugin")
    local body = slurp(z)
    served["http://srv/koligilo.koplugin.zip"] = body
    return { version = version, sha256 = out("sha256sum " .. q(z)):match("^(%x+)"), url = "/koligilo.koplugin.zip", size = #body }
end
check("self: test działa w sandboksie, nie na prawdziwym pluginie", K.selfParent == SELF and K.selfParent:find(TMP, 1, true) == 1)

self_install("0.8.0")
local up = self_zip("0.9.0")
ok, err = K:applySelfUpdate(up, Archiver)
check("self: aktualizacja ok", ok, err)
check("self: nowe pliki", (slurp(SELFDIR .. "/main.lua") or ""):find("nowy 0.9.0", 1, true) and (slurp(SELFDIR .. "/sync.lua") or ""):find("nowy 0.9.0", 1, true))
check("self: stara wersja czeka w .koligilo-old-koligilo", (slurp(SELF .. "/.koligilo-old-koligilo/main.lua") or ""):find("stary", 1, true))
check("self: brak plików roboczych poza kopią starej", self_leftovers() == ".koligilo-old-koligilo\n", self_leftovers())

-- cleanup after the new version starts (init) removes the copy; after an update in the same process -- not yet
K:cleanupSelfUpdate()
check("self: init sprząta kopię starej wersji", self_leftovers() == "", self_leftovers())

-- wrong sum: nothing touched
self_install("0.8.0")
local bad_up = self_zip("0.9.0"); bad_up.sha256 = ("0"):rep(64)
ok, err = K:applySelfUpdate(bad_up, Archiver)
check("self: zła suma — odmowa", not ok and tostring(err):find("sha256"), err)
check("self: zła suma — stara wersja nietknięta, brak śmieci", (slurp(SELFDIR .. "/main.lua") or ""):find("stary", 1, true) and self_leftovers() == "")

-- syntax error in main.lua: refusal before the replacement (the reader is not left without koligilo)
local broken = self_zip("0.9.1", function(d) spit(d .. "/main.lua", "to nie jest lua ((\n") end)
ok, err = K:applySelfUpdate(broken, Archiver)
check("self: błąd składni — odmowa", not ok and tostring(err):find("składni"), err)
check("self: błąd składni — stara wersja nietknięta", (slurp(SELFDIR .. "/main.lua") or ""):find("stary", 1, true) and self_leftovers() == "")

-- missing file
local missing = self_zip("0.9.2", function(d) os.remove(d .. "/sync.lua") end)
ok, err = K:applySelfUpdate(missing, Archiver)
check("self: brak sync.lua — odmowa", not ok and tostring(err):find("sync.lua"), err)

-- version in the file differs from the announced one
local liar = self_zip("0.9.3", nil, "0.7.0")
ok, err = K:applySelfUpdate(liar, Archiver)
check("self: wersja w pliku ≠ zapowiedziana — odmowa", not ok and tostring(err):find("zapowiedzian"), err)
check("self: kłamca — stara wersja nietknięta", (slurp(SELFDIR .. "/main.lua") or ""):find("stary", 1, true) and self_leftovers() == "")

-- downgrade and the same version
ok, err = K:applySelfUpdate(self_zip("0.7.0"), Archiver)
check("self: downgrade — odmowa", not ok and tostring(err):find("nowsza"), err)
ok, err = K:applySelfUpdate(self_zip("0.8.0"), Archiver)
check("self: ta sama wersja — odmowa", not ok)

-- zip-slip and link in the ZIP go through the same checks as plugins
local slip = self_zip("0.9.4", function(d) sh("ln -s /etc/passwd " .. q(d .. "/link")) end)
ok, err = K:applySelfUpdate(slip, Archiver)
check("self: link w ZIP-ie — odmowa", not ok and tostring(err):find("typ"), err)

-- unknown directory / version (manual copy): no guessing
local keep_parent = K.selfParent
K.selfParent = false -- nil would expose the class value (sandbox)
ok, err = K:applySelfUpdate(self_zip("0.9.0"), Archiver)
check("self: nieznane położenie — odmowa", not ok and tostring(err):find("ręcznie"), err)
K.selfParent = keep_parent

-- confirmation window: without consent nothing happens, refusal is remembered, consent installs and asks for a restart
self_install("0.8.0")
local up2 = self_zip("0.9.0")
shown = {}
check("self: starsza/ta sama wersja — bez okna", K:handleSelfUpdate({ version = "0.8.0", sha256 = up2.sha256, url = up2.url, size = up2.size }, false, 0) == false and #shown == 0)
check("self: wadliwe wskazanie (zły url) — bez okna", K:handleSelfUpdate({ version = "0.9.0", sha256 = up2.sha256, url = "http://evil/x.zip", size = 10 }, false, 0) == false and #shown == 0)
check("self: wadliwe wskazanie (zła suma) — bez okna", K:handleSelfUpdate({ version = "0.9.0", sha256 = "zz", url = up2.url, size = 10 }, false, 0) == false and #shown == 0)
local showed2 = K:handleSelfUpdate(up2, false, 0)
local box2 = shown[1]
check("self: okno z numerami wersji", showed2 and box2 and box2.kind == "confirm" and box2.text:find("0.8.0 → 0.9.0", 1, true), box2 and box2.text)
check("self: przed zgodą nic nie zmienione", (slurp(SELFDIR .. "/main.lua") or ""):find("stary", 1, true))
box2.cancel_callback()
check("self: odmowa zapamiętana", settings_data.self_update_rejected == "0.9.0")
shown = {}
check("self: odrzuconej wersji w tle nie pytamy ponownie", K:handleSelfUpdate(up2, true, 0) == false and #shown == 0)
shown = {}
check("self: ręczna synchronizacja pyta znowu", K:handleSelfUpdate(up2, false, 0) == true)
shown[1].ok_callback()
check("self: zgoda — zainstalowano", (slurp(SELFDIR .. "/main.lua") or ""):find("nowy 0.9.0", 1, true))
check("self: zgoda — prośba o restart", isRestart(shown[#shown]) and shown[#shown].text:find("0.9.0", 1, true), shown[#shown].text)
check("self: zgoda czyści pamięć odmowy", settings_data.self_update_rejected == nil)
-- after the replacement this process does not clean up the old version's copy (the new one has not started yet)
K:cleanupSelfUpdate()
check("self: w tym samym procesie kopia starej wersji zostaje", self_leftovers() == ".koligilo-old-koligilo\n", self_leftovers())
-- and no longer allows further windows or synchronization (old files in memory, new on disk)
shown = {}
check("self: po podmianie brak kolejnych okien", K:handleSelfUpdate(self_zip("0.9.5"), false, 0) == false and #shown == 0)

-- restart window and return to the same screen (askRestart / restartNow / planResume / applyResume)
do
    local BOOK = TMP .. "/resume/ksiazka.epub"
    sh("mkdir -p " .. q(TMP .. "/resume/inny"))
    spit(BOOK, "x")
    local function set_resume_done(v)
        for i = 1, 20 do
            local name = debug.getupvalue(Koligilo.planResume, i)
            if name == "resume_done" then debug.setupvalue(Koligilo.planResume, i, v) return end
        end
        error("brak upvalue resume_done")
    end
    local function run_scheduled()
        local f = scheduled[#scheduled]
        scheduled = {}
        if f then f.f() end
    end
    local reader_instance_before, fm_before = reader_ui.instance, fm_mod.instance

    -- in a book: remembers the file and sends Restart
    shown, broadcast = {}, {}
    reader_ui.instance = { document = { file = BOOK } }
    K:askRestart("tekst")
    check("restart: okno z dwoma przyciskami", isRestart(shown[#shown]) and shown[#shown].text == "tekst")
    settings_data.resume_screen = nil
    shown[#shown].ok_callback()
    check("restart: zapamiętana otwarta książka", settings_data.resume_screen and settings_data.resume_screen.file == BOOK
        and type(settings_data.resume_screen.at) == "number")
    check("restart: wysłano zdarzenie Restart", broadcast[#broadcast] == "Restart")

    -- in the file manager: remembers the folder
    reader_ui.instance = nil
    fm_mod.instance = { file_chooser = { path = TMP .. "/resume/inny" } }
    settings_data.resume_screen = nil
    K:restartNow()
    check("restart: zapamiętany folder menedżera plików", settings_data.resume_screen and settings_data.resume_screen.folder == TMP .. "/resume/inny"
        and settings_data.resume_screen.file == nil)

    -- after start: the book is opened when nothing is open yet
    local opened
    reader_ui.showReader = function(_, f) opened = f end
    set_resume_done(false)
    settings_data.resume_screen = { file = BOOK, at = os.time() }
    scheduled = {}
    K:planResume()
    check("powrót: zapis zużyty od razu", settings_data.resume_screen == nil)
    check("powrót: zaplanowany ze zwłoką", #scheduled == 1 and scheduled[1].secs >= 1)
    run_scheduled()
    check("powrót: otwarto tę samą książkę", opened == BOOK)

    -- a second time in the same process (second instance): nothing
    settings_data.resume_screen = { file = BOOK, at = os.time() }
    scheduled = {}
    K:planResume()
    check("powrót: raz na proces", #scheduled == 0 and settings_data.resume_screen == nil)

    -- KOReader opened the book itself (start_with=last): we do not switch
    set_resume_done(false); opened = nil
    reader_ui.instance = { document = { file = BOOK } }
    settings_data.resume_screen = { file = BOOK, at = os.time() }
    scheduled = {}
    K:planResume(); run_scheduled()
    check("powrót: książka już otwarta — bez ponownego otwierania", opened == nil)
    reader_ui.instance = nil

    -- a record from years ago (failed restart): ignored
    set_resume_done(false)
    settings_data.resume_screen = { file = BOOK, at = os.time() - 3600 }
    scheduled = {}
    K:planResume()
    check("powrót: stary zapis ignorowany", #scheduled == 0 and settings_data.resume_screen == nil)

    -- the book is gone: we go back to its folder
    set_resume_done(false); opened = nil
    local reinit_to
    fm_mod.instance = { file_chooser = { path = TMP .. "/inne" }, reinit = function(_, path) reinit_to = path end }
    settings_data.resume_screen = { file = TMP .. "/resume/inny/nie-ma.epub", at = os.time() }
    scheduled = {}
    K:planResume(); run_scheduled()
    check("powrót: brak książki — folder", opened == nil and reinit_to == TMP .. "/resume/inny", tostring(reinit_to))

    -- folder already current: no reload
    set_resume_done(false); reinit_to = nil
    fm_mod.instance.file_chooser.path = TMP .. "/resume/inny"
    settings_data.resume_screen = { folder = TMP .. "/resume/inny", at = os.time() }
    scheduled = {}
    K:planResume(); run_scheduled()
    check("powrót: ten sam folder — bez przeładowania", reinit_to == nil)

    reader_ui.instance, fm_mod.instance, reader_ui.showReader = reader_instance_before, fm_before, nil
    set_resume_done(false)
    settings_data.resume_screen = nil
    shown, broadcast, scheduled = {}, {}, {}
end

-- merging shared databases after synchronization (TASK-42)
settings_data.merge_after_sync = nil
K:mergeSharedData(0)
check("merge: bez zgody żadne zdarzenie", #broadcast == 0)
settings_data.merge_after_sync = true
K:mergeSharedData(2)
check("merge: po zmianie ustawień czeka na restart", #broadcast == 0)
K:mergeSharedData(0)
check("merge: za zgodą — statystyki i słowniczek, po kolei", #broadcast == 2 and broadcast[1] == "SyncBookStats" and broadcast[2] == "SyncVocabBuilder")
broadcast_fail = true
check("merge: wyjątek w cudzej wtyczce nie wychodzi na zewnątrz", pcall(K.mergeSharedData, K, 0))
broadcast_fail = false
settings_data.merge_after_sync = nil

-- fetching Wallabag articles after synchronization (TASK-45): only outside a book
local function wb(changed) broadcast = {}; return K:wallabagAfterSync(changed), broadcast end
settings_data.wallabag_after_sync, reader_ui.instance = nil, nil
check("wallabag: bez zgody nic", wb(0) == false and #broadcast == 0)
settings_data.wallabag_after_sync = true
reader_ui.instance = {}
check("wallabag: w trakcie czytania nic (bez kolejkowania)", wb(0) == false and #broadcast == 0)
reader_ui.instance = nil
check("wallabag: po zmianie ustawień czeka", wb(2) == false and #broadcast == 0)
local sent, ev = wb(0)
check("wallabag: za zgodą w menedżerze plików — jedno zdarzenie", sent == true and #ev == 1 and ev[1] == "SynchronizeWallabag")
broadcast_fail = true
check("wallabag: wyjątek nie wychodzi na zewnątrz", pcall(K.wallabagAfterSync, K, 0) and K:wallabagAfterSync(0) == false)
broadcast_fail = false
settings_data.wallabag_after_sync = nil

-- silent synchronization after wake-up (TASK-44)
local synced = 0
K.sync = function(_, silent) if silent then synced = synced + 1 end end
local function resume_scheduled() local n = #scheduled; K:onResume(); return #scheduled - n end
settings_data.last_sync, settings_data.auto_sync, online = nil, nil, true
check("resume: bez last_sync nic nie planuje", resume_scheduled() == 0)
settings_data.last_sync = os.time() - 60
check("resume: przed progiem nic nie planuje", resume_scheduled() == 0)
settings_data.last_sync = os.time() - 3600
online = false
check("resume: bez sieci nic nie planuje (i nie włącza Wi-Fi)", resume_scheduled() == 0)
online = true
settings_data.auto_sync = false
check("resume: auto_sync wyłączone — nic nie planuje", resume_scheduled() == 0)
settings_data.auto_sync = nil
local tok = settings_data.token; settings_data.token = nil
check("resume: niesparowany — nic nie planuje", resume_scheduled() == 0)
settings_data.token = tok
check("resume: spełnione warunki planują jedno wywołanie z opóźnieniem", resume_scheduled() == 1 and scheduled[#scheduled].secs > 0)
check("resume: kolejne wybudzenie w oczekiwaniu nie dubluje", resume_scheduled() == 0)
online = false
scheduled[#scheduled].f()
check("resume: po zwłoce bez sieci synchronizacja nie rusza", synced == 0)
online = true
check("resume: po zwłoce znów można zaplanować", resume_scheduled() == 1)
scheduled[#scheduled].f()
check("resume: po zwłoce cicha synchronizacja", synced == 1)

-- silent synchronization after closing a book (TASK-94)
synced = 0
local function close_scheduled() local n = #scheduled; K:onCloseDocument(); return #scheduled - n end
online = false
check("close: bez sieci nic nie planuje", close_scheduled() == 0)
online = true
settings_data.last_sync = os.time() - 60
check("close: przed progiem nic nie planuje", close_scheduled() == 0)
settings_data.last_sync = os.time() - 3600
check("close: spełnione warunki planują jedno wywołanie", close_scheduled() == 1 and scheduled[#scheduled].secs > 0)
check("close: kolejne zamknięcie w oczekiwaniu nie dubluje", close_scheduled() == 0)
reader_ui.instance = {}
scheduled[#scheduled].f()
check("close: przeładowanie albo inna książka — bez synchronizacji", synced == 0)
reader_ui.instance = nil
check("close: po zwłoce znów można zaplanować", close_scheduled() == 1)
scheduled[#scheduled].f()
check("close: w menedżerze plików cicha synchronizacja", synced == 1)
K.sync = nil

-- a sync hold is reported to the panel (TASK-50)
settings_data.sync_blocked = nil
requested = {}
served["http://srv/api/v1/sync?report_only=1&sync_blocked=7"] = "{}"
check("blocked: zgłoszenie przyjęte", K:reportBlocked("http://srv", "tok", 7) == true)
check("blocked: lekkie żądanie report_only", requested[1] == "http://srv/api/v1/sync?report_only=1&sync_blocked=7" and #requested == 1, requested[1])
check("blocked: zapamiętane w ustawieniach", type(settings_data.sync_blocked) == "table" and settings_data.sync_blocked.deleted == 7
    and type(settings_data.sync_blocked.at) == "number")
-- the server does not respond: the report is remembered so that it goes out with the next synchronization
settings_data.sync_blocked = nil
check("blocked: błąd sieci = false, wpis zostaje", K:reportBlocked("http://srv", "tok", 9) == false and settings_data.sync_blocked.deleted == 9)
check("blocked: powtórzenie odświeża wpis", K:reportBlocked("http://srv", "tok", 11) == false and settings_data.sync_blocked.deleted == 11)
check("blocked: zła liczba niczego nie zapisuje", K:reportBlocked("http://srv", "tok", 0) == false and settings_data.sync_blocked.deleted == 11)

-- consents in one place (TASK-46)
local menu = {}
K:addToMainMenu(menu)
local top = menu.koligilo.sub_item_table_func()
local consents, direct
for _i, it in ipairs(top) do
    if it.text == "Zgody (co wolno koligilo na tym czytniku)" then consents = it end
    if it.text and (it.text:find("Pozwól") or it.text:find("czcionki") or it.text:find("Scalaj")) and it.checked_func then direct = true end
end
check("zgody: jedna pozycja w menu głównym, bez przełączników na wierzchu", consents and consents.sub_item_table_func and not direct)
local citems = consents and consents.sub_item_table_func() or {}
local keys = {}
for _i, it in ipairs(citems) do
    local k
    for _j, name in ipairs({ "self_update_allowed", "plugins_allowed", "fonts_allowed", "dicts_allowed", "merge_after_sync", "wallabag_after_sync" }) do
        settings_data[name] = true
        if it.checked_func() then k = k or name end
        settings_data[name] = nil
    end
    keys[#keys + 1] = k
end
check("zgody: sześć kluczy ustawień", table.concat(keys, ",") == "self_update_allowed,plugins_allowed,fonts_allowed,dicts_allowed,merge_after_sync,wallabag_after_sync", table.concat(keys, ","))
-- enabling still requires confirmation in a ConfirmBox (nothing turns on by itself)
shown = {}
citems[2].callback(nil)
check("zgody: wtyczki wciąż pytają o zgodę oknem", #shown == 1 and shown[1].kind == "confirm" and not settings_data.plugins_allowed
    and tostring(shown[1].text):find("pełnym dostępem"))
shown[1].ok_callback()
check("zgody: po potwierdzeniu zgoda zapisana", settings_data.plugins_allowed == true)
settings_data.plugins_allowed = nil
-- dictionaries consent: a window warning about size and .lua, disabling without a window
shown = {}
citems[4].callback(nil)
check("słowniki menu: włączenie pyta oknem, nic samo się nie włącza", #shown == 1 and shown[1].kind == "confirm" and not settings_data.dicts_allowed
    and tostring(shown[1].text):find("sha256", 1, true) and tostring(shown[1].text):find(".lua", 1, true) and tostring(shown[1].text):find("w tle", 1, true))
shown[1].ok_callback()
check("słowniki menu: po potwierdzeniu zapisane", settings_data.dicts_allowed == true)
citems[4].callback(nil)
check("słowniki menu: wyłączenie od razu, bez okna", settings_data.dicts_allowed == nil)
-- report in the sync request (the server answers 404 -> synchronization ends quietly, but the GET is visible)
-- an earlier self-update test left restart_pending (an upvalue of main.lua): we clear it
for i = 1, 60 do
    local name = debug.getupvalue(Koligilo.syncRun, i)
    if name == "restart_pending" then debug.setupvalue(Koligilo.syncRun, i, false) break end
end
local function sync_query(setup)
    settings_data.merge_after_sync, settings_data.sync_blocked, settings_data.wallabag_after_sync = nil, nil, nil
    setup()
    requested = {}
    K:sync(true)
    return requested[1] or ""
end
local base_q = sync_query(function() end)
check("query: zapytanie w ogóle poszło", base_q:find("/api/v1/sync?", 1, true), base_q)
check("query: bez zgody brak merge_after_sync", not base_q:find("merge_after_sync", 1, true))
check("query: bez zgody brak wallabag_after_sync", not base_q:find("wallabag_after_sync", 1, true))
check("query: za zgodą wallabag_after_sync=1", sync_query(function() settings_data.wallabag_after_sync = true end):find("wallabag_after_sync=1", 1, true))
check("query: bez zgody brak dicts_allowed", not sync_query(function() settings_data.dicts_allowed = nil end):find("dicts_allowed", 1, true))
check("query: za zgodą dicts_allowed=1", sync_query(function() settings_data.dicts_allowed = true end):find("dicts_allowed=1", 1, true))
settings_data.dicts_allowed = nil
check("query: za zgodą merge_after_sync=1", sync_query(function() settings_data.merge_after_sync = true end):find("merge_after_sync=1", 1, true))
check("query: zapamiętane wstrzymanie idzie w pełnym GET", sync_query(function() settings_data.sync_blocked = { at = 1, deleted = 7 } end):find("sync_blocked=7", 1, true))
check("query: zepsuty wpis wstrzymania nie trafia do zapytania", not sync_query(function() settings_data.sync_blocked = { at = 1, deleted = "x&y" } end):find("sync_blocked", 1, true))
check("query: domyślnie brak update_channel", not base_q:find("update_channel", 1, true))
check("query: kanał beta idzie w zapytaniu", sync_query(function() settings_data.update_channel = "beta" end):find("update_channel=beta", 1, true))
check("query: inna wartość kanału to stabilny (bez parametru)", not sync_query(function() settings_data.update_channel = "nightly" end):find("update_channel", 1, true))
settings_data.update_channel = nil
-- menu item "Kanał aktualizacji koligilo" (koligilo update channel) (TASK-98): enabling beta asks in a window, going back to stable is immediate
do
    local it = K:channelMenuItem()
    check("kanał menu: domyślnie stabilny", it.text_func():find("stabilny", 1, true) and not it.checked_func())
    shown = {}
    it.callback(nil)
    check("kanał menu: włączenie bety pyta oknem, nic samo się nie włącza", #shown == 1 and shown[1].kind == "confirm" and shown[1].ok_text == "Włącz betę"
        and settings_data.update_channel == nil and tostring(shown[1].text):find("potwierdzasz sam", 1, true))
    shown[1].ok_callback()
    check("kanał menu: po potwierdzeniu beta zapisana", settings_data.update_channel == "beta" and it.checked_func() and it.text_func():find("beta", 1, true))
    shown = {}
    it.callback(nil)
    check("kanał menu: powrót na stabilny bez pytania, z informacją o zostającej becie", settings_data.update_channel == nil and not it.checked_func()
        and #shown == 1 and shown[1].kind == "info" and tostring(shown[1].text):find("zostaje", 1, true))
    -- without consent to updates the window says so
    settings_data.self_update_allowed = nil
    shown = {}
    it.callback(nil)
    check("kanał menu: bez zgody na aktualizacje okno o tym przypomina", tostring(shown[1].text):find("Pozwól aktualizować koligilo", 1, true))
    shown = {}
end
settings_data.merge_after_sync, settings_data.sync_blocked, settings_data.wallabag_after_sync = nil, nil, nil
-- Wallabag consent: ConfirmBox with a warning, off by default, disabling without a window
shown = {}
citems[6].callback(nil)
check("wallabag menu: włączenie pyta oknem z ostrzeżeniem, nic samo się nie włącza", #shown == 1 and shown[1].kind == "confirm"
    and not settings_data.wallabag_after_sync and tostring(shown[1].text):find("Sync finished", 1, true)
    and tostring(shown[1].text):find("menedżerze plików", 1, true))
shown[1].ok_callback()
check("wallabag menu: po potwierdzeniu zapisane", settings_data.wallabag_after_sync == true)
citems[6].callback(nil)
check("wallabag menu: wyłączenie od razu, bez okna", settings_data.wallabag_after_sync == nil)
-- one-time information about where the consents are
shown = {}
check("hint: cicha synchronizacja nie pokazuje", K:showConsentsHint(true) == false and #shown == 0 and not settings_data.consents_hint_shown)
check("hint: pierwszy raz pokazuje, nic nie włącza", K:showConsentsHint(false) == true and #shown == 1 and settings_data.consents_hint_shown == true
    and not settings_data.plugins_allowed and not settings_data.fonts_allowed and not settings_data.self_update_allowed and not settings_data.merge_after_sync
    and tostring(shown[1].text):find("Zgody"))
check("hint: tylko raz", K:showConsentsHint(false) == false and #shown == 1)

-- dictionaries (TASK-55, PC-020) ---------------------------------------------------------
local DICTROOT = DATA .. "/data/dict/koligilo"
local STAGING = DATA .. "/data/.koligilo-dict-staging"
local function make_dict(name, tag, extra)
    local src = TMP .. "/src/dict-" .. tag
    sh("rm -rf " .. q(src) .. " && mkdir -p " .. q(src .. "/" .. name))
    spit(src .. "/" .. name .. "/d.ifo", "StarDict's dict ifo file\nversion=2.4.2\nwordcount=1\nbookname=" .. tag .. "\n")
    spit(src .. "/" .. name .. "/d.idx", "idx-" .. tag)
    spit(src .. "/" .. name .. "/d.dict.dz", "dict-" .. tag)
    if extra then extra(src .. "/" .. name) end
    local z = src .. ".zip"
    sh("rm -f " .. q(z) .. " && cd " .. q(src) .. " && zip -qry " .. q(z) .. " " .. q(name))
    local body = slurp(z)
    local sha = out("sha256sum " .. q(z)):match("^(%x+)")
    served["http://srv/api/v1/dicts/" .. sha] = body
    return { name = name, sha256 = sha, size = #body, unpacked = 100, url = "/api/v1/dicts/" .. sha }
end
local function dict_ifo(name) return slurp(DICTROOT .. "/" .. name .. "/d.ifo") end
local function dict_leftovers() return sh("test -e " .. q(STAGING)) end

-- 1) installation: files in place, .lua and junk skipped, manifest, no staging
local d1 = make_dict("Słownik testowy", "v1", function(dir)
    spit(dir .. "/d.lua", "os.execute('echo pwned > " .. TMP .. "/pwned')")
    spit(dir .. "/README.txt", "atrybucja"); spit(dir .. "/LICENSE", "CC BY-SA"); spit(dir .. "/run.sh", "echo")
    sh("mkdir -p " .. q(dir .. "/res")); spit(dir .. "/res/a.png", "png")
end)
local managed = {}
ok, err = K:applyDictOp("install", d1, managed)
check("dict install ok", ok, err)
check("dict install: pliki słownika na miejscu", (dict_ifo("Słownik testowy") or ""):find("v1") and slurp(DICTROOT .. "/Słownik testowy/d.idx") == "idx-v1"
    and slurp(DICTROOT .. "/Słownik testowy/res/a.png") == "png")
check("dict install: .lua i nieznane pliki pominięte, licencja i README zostają", not sh("test -e " .. q(DICTROOT .. "/Słownik testowy/d.lua"))
    and not sh("test -e " .. q(DICTROOT .. "/Słownik testowy/run.sh"))
    and slurp(DICTROOT .. "/Słownik testowy/README.txt") == "atrybucja" and slurp(DICTROOT .. "/Słownik testowy/LICENSE") == "CC BY-SA")
check("dict install: manifest w pamięci i brak stagingu", managed["Słownik testowy"] == d1.sha256 and not dict_leftovers())

-- 2) wrong sum: nothing lands, old dictionary untouched, staging cleaned up
local d2 = make_dict("Słownik testowy", "v2")
local badd = {}; for k, v in pairs(d2) do badd[k] = v end
badd.sha256 = ("0"):rep(64)
served["http://srv/api/v1/dicts/" .. badd.sha256] = served["http://srv/api/v1/dicts/" .. d2.sha256]
ok, err = K:applyDictOp("update", badd, managed)
check("dict zła sha: odmowa", not ok and tostring(err):find("sha256"), err)
check("dict zła sha: stary słownik nietknięty", (dict_ifo("Słownik testowy") or ""):find("v1") and managed["Słownik testowy"] == d1.sha256)
check("dict zła sha: brak śmieci", not dict_leftovers())

-- 3) update
ok, err = K:applyDictOp("update", d2, managed)
check("dict update ok", ok, err)
check("dict update: nowa wersja, stara zniknęła, manifest", (dict_ifo("Słownik testowy") or ""):find("v2") and not (dict_ifo("Słownik testowy") or ""):find("v1")
    and managed["Słownik testowy"] == d2.sha256 and not dict_leftovers())

-- 4) manual directory with the same name: we neither overwrite nor delete
sh("mkdir -p " .. q(DICTROOT .. "/Ręczny") .. " && echo reczny > " .. q(DICTROOT .. "/Ręczny/d.ifo"))
local d3 = make_dict("Ręczny", "v3")
ok, err = K:applyDictOp("install", d3, managed)
check("dict install na ręczny katalog: odmowa", not ok and (dict_ifo("Ręczny") or ""):find("reczny") and managed["Ręczny"] == nil, err)
ok = K:applyDictOp("remove", { name = "Ręczny" }, managed)
check("dict remove ręcznego: odmowa", not ok and sh("test -d " .. q(DICTROOT .. "/Ręczny")))

-- TASK-70: extraction limit counted from the bytes actually written (the Archiver mock declares size=1,
-- so the header check passes)
do
    local saved_max = Sync.DICT_MAX_UNPACKED
    Sync.DICT_MAX_UNPACKED = 10
    local dbig = make_dict("Zaniżony nagłówek", "v-big")
    ok, err = K:applyDictOp("install", dbig, managed)
    Sync.DICT_MAX_UNPACKED = saved_max
    check("70: dict: zapisane bajty ponad limit → odmowa", not ok and tostring(err):find("za duży", 1, true), err)
    check("70: dict: nic nie zostaje po odmowie", not sh("test -e " .. q(DICTROOT .. "/Zaniżony nagłówek")) and not dict_leftovers()
        and managed["Zaniżony nagłówek"] == nil)
end

-- 5) zip-slip, link, root different from the name, FAT names: refusal with no traces
local function evil_dict(label, entries)
    local ez2 = TMP .. "/evil-dict-" .. label .. ".zip"
    local py = "import zipfile,sys\nz=zipfile.ZipFile(sys.argv[1],'w')\n"
    for _i, e in ipairs(entries) do py = py .. "z.writestr(" .. string.format("%q", e):gsub("\\\n", "\\n") .. ",'x')\n" end
    py = py .. "z.close()"
    sh("python3 -c " .. q(py) .. " " .. q(ez2))
    local body = slurp(ez2)
    local sha = out("sha256sum " .. q(ez2)):match("^(%x+)")
    served["http://srv/api/v1/dicts/" .. sha] = body
    return { name = "Zły", sha256 = sha, size = #body, unpacked = 100, url = "/api/v1/dicts/" .. sha }
end
for label, entries in pairs({
    slip = { "Zły/d.ifo", "Zły/../../pwned.ifo" },
    root = { "Inny/d.ifo" },
    lua_dot = { "Zły/d.ifo", "Zły/d.lua." },
    lua_space = { "Zły/d.ifo", "Zły/d.lua " },
    colon = { "Zły/d.ifo", "Zły/a:b.ifo" },
    abs = { "/etc/Zły/d.ifo" },
}) do
    local e = evil_dict(label, entries)
    ok, err = K:applyDictOp("install", e, {})
    check("dict zły ZIP " .. label .. ": odmowa", not ok and tostring(err):find("ścieżka"), err)
    check("dict zły ZIP " .. label .. ": nic na dysku", not sh("test -e " .. q(DICTROOT .. "/Zły")) and not dict_leftovers()
        and not sh("test -e " .. q(DATA .. "/pwned.ifo")) and not sh("test -e " .. q(TMP .. "/pwned.ifo")))
end
local dl = make_dict("Zły", "lnk", function(dir) sh("ln -s /etc/passwd " .. q(dir .. "/x.ifo")) end)
ok, err = K:applyDictOp("install", dl, {})
check("dict link w ZIP-ie: odmowa", not ok and tostring(err):find("typ"), err)
check("dict link: nic na dysku", not sh("test -e " .. q(DICTROOT .. "/Zły")) and not dict_leftovers())
-- a ZIP without .ifo is not a dictionary
local dn = make_dict("Nie słownik", "noifo", function(dir) sh("rm " .. q(dir .. "/d.ifo")) end)
ok, err = K:applyDictOp("install", dn, {})
check("dict bez .ifo: odmowa", not ok and tostring(err):find("StarDict"), err)
check("dict bez .ifo: nic na dysku", not sh("test -e " .. q(DICTROOT .. "/Nie słownik")) and not dict_leftovers())
-- file larger than the announced size: cut off by the limit, nothing lands
local dbig = make_dict("Za duży", "big", function(dir) sh("head -c 200000 /dev/urandom > " .. q(dir .. "/d.syn")) end)
dbig.size = 10
ok, err = K:applyDictOp("install", dbig, {})
check("dict za duży plik: odmowa", not ok and tostring(err):find("za duży"), err)
check("dict za duży plik: nic na dysku", not sh("test -e " .. q(DICTROOT .. "/Za duży")) and not dict_leftovers())
-- disallowed name from the server
ok = K:applyDictOp("install", { name = "../x", sha256 = d1.sha256, size = 1, unpacked = 1, url = d1.url }, {})
check("dict zła nazwa: odmowa", not ok)

-- 6) rollback: putting the new directory in place fails -> the old one comes back
local d4 = make_dict("Słownik testowy", "v4")
local real_rename = os.rename
os.rename = function(a, b) if a:match("/new$") then return nil, "boom" end; return real_rename(a, b) end
ok, err = K:applyDictOp("update", d4, managed)
os.rename = real_rename
check("dict rollback: błąd zgłoszony", not ok and tostring(err):find("boom"), err)
check("dict rollback: stary słownik wrócił", (dict_ifo("Słownik testowy") or ""):find("v2") and managed["Słownik testowy"] == d2.sha256 and not dict_leftovers())

-- 7) remove: only managed; directory from the manifest is missing -> just clean up the manifest
ok, err = K:applyDictOp("remove", { name = "Słownik testowy" }, managed)
check("dict remove zarządzanego", ok and not sh("test -e " .. q(DICTROOT .. "/Słownik testowy")) and managed["Słownik testowy"] == nil, err)
check("dict remove: ręczny dalej leży", (dict_ifo("Ręczny") or ""):find("reczny"))

-- 8) handleDicts: state from disk, plan, manifest, budget, conflict, cleanup
sh("rm -rf " .. q(DICTROOT))
local da, db_ = make_dict("Alfa", "a"), make_dict("Beta", "b")
sh("mkdir -p " .. q(DICTROOT .. "/Ręczny") .. " && echo reczny > " .. q(DICTROOT .. "/Ręczny/d.ifo"))
requested, shown = {}, {}
local budget = Sync.DICT_SYNC_BUDGET
Sync.DICT_SYNC_BUDGET = da.size + 1
local res = K:handleDicts({ da, db_ }, true)
Sync.DICT_SYNC_BUDGET = budget
check("handleDicts: budżet — jeden pobrany, drugi czeka", res.n == 1 and res.deferred == 1 and #res.failures == 0, res.n .. "/" .. res.deferred)
check("handleDicts: tylko jedno pobranie", #requested == 1 and requested[1]:find(da.sha256, 1, true), requested[1])
check("handleDicts: cichy tryb nie pokazuje okien", #shown == 0)
local m1, p1 = K:dictState()
check("handleDicts: manifest zapisany na dysku", m1["Alfa"] == da.sha256 and p1["Alfa"] and not m1["Beta"], m1["Alfa"])
check("handleDicts: inwentarz tylko zarządzane", (function() local inv2 = K:dictInventory(); return #inv2 == 1 and inv2[1].name == "Alfa" and inv2[1].sha256 == da.sha256 end)())
res = K:handleDicts({ da, db_, { name = "Ręczny", sha256 = d3.sha256, size = d3.size, unpacked = 100, url = d3.url } }, false)
check("handleDicts: druga synchronizacja dociąga resztę, konflikt pomija", res.n == 1 and res.deferred == 0 and #res.failures == 0, res.n)
check("handleDicts: ręczny nietknięty mimo celu z serwera", (dict_ifo("Ręczny") or ""):find("reczny"))
check("handleDicts: okna postępu poza trybem cichym", #shown >= 1 and shown[1].kind == "info" and tostring(shown[1].text):find("Beta", 1, true), shown[1] and shown[1].text)
requested = {}
res = K:handleDicts({ da, db_ }, true)
check("handleDicts: nic do zrobienia — zero pobrań", res.n == 0 and #requested == 0)
res = K:handleDicts({ da }, true)
check("handleDicts: zdjęty z celu zarządzany jest usuwany, ręczny zostaje", res.n == 1 and not sh("test -e " .. q(DICTROOT .. "/Beta"))
    and sh("test -d " .. q(DICTROOT .. "/Alfa")) and sh("test -d " .. q(DICTROOT .. "/Ręczny")))
check("handleDicts: manifest po usunięciu", (function() local m = K:dictState(); return m["Alfa"] and not m["Beta"] end)())
-- a network error aborts further downloads (without waiting for timeouts), errors are reported
sh("rm -rf " .. q(DICTROOT))
local dx, dy = make_dict("Iks", "x"), make_dict("Igrek", "y")
served["http://srv" .. dx.url] = nil
local real_request = package.loaded["socket.http"].request
package.loaded["socket.http"].request = function() return nil, "timeout" end
-- (the socket.skip mock returns the remaining values: headers == nil -> no network)
res = K:handleDicts({ dx, dy }, true)
package.loaded["socket.http"].request = real_request
check("handleDicts: brak sieci — jedna próba, reszta czeka", res.n == 0 and #res.failures == 1 and res.deferred == 1, #res.failures .. "/" .. res.deferred)

-- TASK-88: dictionaries in the background with a book open, manifest after each operation ----------------------
do
    local fu = require("ffi/util")
    local um = require("ui/uimanager")
    local child, done, pipe, killed = nil, false, "", false
    fu.runInSubProcess = function(f) child, done, pipe, killed = f, false, "", false; return 4242, 7 end
    fu.writeToFD = function(_, data) pipe = data; return true end
    fu.readAllFromFD = function() return pipe end
    fu.isSubProcessDone = function() return done end
    fu.terminateSubProcess = function() killed, done = true, true end
    local standby = 0
    um.preventStandby = function() standby = standby + 1 end
    um.allowStandby = function() standby = standby - 1 end
    local function run_child() child(4242, 8); done = true end
    local function poll() local x = scheduled; scheduled = {}; for _i, t in ipairs(x) do t.f() end end

    sh("rm -rf " .. q(DICTROOT))
    local ta, tb = make_dict("Gamma", "g"), make_dict("Delta", "d")
    reader_ui.instance = true
    requested, shown, scheduled = {}, {}, {}
    local r = K:syncDicts({ ta, tb }, false)
    check("88: w książce start w tle, nic nie pobrane na pierwszym planie", r.background == 2 and #requested == 0 and standby == 1, r.background)
    check("88: komunikat mówi o tle, nie „aktualne”", (K:dictStatusText(r) or ""):find("w tle", 1, true))
    check("88: druga synchronizacja nie startuje drugiego pobrania", K:syncDicts({ ta, tb }, false).running == true)
    poll()
    check("88: póki trwa — cisza i dalsze odpytywanie", #shown == 0 and #scheduled == 1)

    -- manifest after the first dictionary, before the second starts (an interruption will not orphan a directory)
    local http_mod = require("socket.http")
    local real_req, seen = http_mod.request, nil
    http_mod.request = function(req)
        if #requested == 1 then seen = (K:dictState()) end
        return real_req(req)
    end
    run_child()
    http_mod.request = real_req
    check("88: manifest zapisany po każdym słowniku", seen and next(seen) ~= nil)
    poll()
    check("88: po zakończeniu okno z wynikiem, czuwanie oddane", shown[#shown] and tostring(shown[#shown].text):find("Zmieniono słowniki: 2", 1, true) and standby == 0, shown[#shown] and shown[#shown].text)
    check("88: oba słowniki zainstalowane", #K:dictInventory() == 2)

    sh("rm -rf " .. q(DICTROOT))
    shown, scheduled = {}, {}
    K:syncDicts({ ta }, true)
    K:stopDictJob()
    poll()
    check("88: przerwanie ubija proces i nic nie pokazuje", killed and #shown == 0 and standby == 0 and not K:syncDicts({}, true).running)

    sh("mkdir -p " .. q(DICTROOT .. "/Gamma"))
    r = K:syncDicts({ ta }, false)
    check("88: obcy folder o tej nazwie jest zgłaszany", r.conflicts == 1 and (K:dictStatusText(r) or ""):find("pominięte", 1, true))

    sh("rm -rf " .. q(DICTROOT))
    fu.runInSubProcess = function() return false, "fork" end
    r = K:syncDicts({ ta }, false)
    check("88: bez procesu potomnego mówi, co zrobić", r.waiting == 1 and (K:dictStatusText(r) or ""):find("wyjdź z książki", 1, true))
    fu.runInSubProcess, reader_ui.instance, scheduled = nil, nil, {}
end

-- TASK-68.1: pairing with address confirmation, loadFiles with an allowlist, tombstone safeguard ------
do
    -- HTTP mock with routes (method + address prefix) and JSON through a response table
    local http_mod, JSONm = package.loaded["socket.http"], require("json")
    local real_req, real_decode = http_mod.request, JSONm.decode
    local routes, bodies = {}, {}
    local seen_auth = {}
    local function route(method, prefix, resp, code, hdrs) table.insert(routes, 1, { method, prefix, resp, code or 200, hdrs or {} }) end
    http_mod.request = function(req)
        local m = req.method or "GET"
        requested[#requested + 1] = m .. " " .. req.url
        seen_auth[req.url] = req.headers and req.headers["Authorization"] or false
        for _i, r in ipairs(routes) do
            if r[1] == m and req.url:sub(1, #r[2]) == r[2] then
                local key = "#" .. tostring(#requested)
                bodies[key] = r[3]
                req.sink(key); req.sink(nil)
                return 1, r[4], r[5], tostring(r[4])
            end
        end
        return 1, 404, {}, "404"
    end
    JSONm.decode = function(s) return bodies[s] or {} end
    P["version"] = function() return { getCurrentRevision = function() return "v2026.07.2" end } end
    local dgrams = {}
    package.loaded["socket"].udp = function() return {
        setoption = function() end, setsockname = function() end, settimeout = function() end,
        sendto = function() end, close = function() end,
        receivefrom = function() return table.remove(dgrams, 1) end,
    } end
    local function run_scheduled()
        local s = scheduled
        scheduled = {}
        for _i, x in ipairs(s) do x.f() end
    end
    local function saw(prefix)
        for _i, r in ipairs(requested) do if r:sub(1, #prefix) == prefix then return true end end
        return false
    end
    local saved_server, saved_token = settings_data.server, settings_data.token

    -- A) LAN: valid address -> a window with the address BEFORE the request (TASK-83); after "Połącz" the request,
    -- and after approval in the panel it is saved at once, without a second window
    dgrams = { "koligilo;http://192.168.1.5:7210/" }
    route("POST", "http://192.168.1.5:7210/api/v1/pair", { code = "123456", id = "p1", expires_in = 600 })
    route("GET", "http://192.168.1.5:7210/api/v1/pair/p1", { status = "approved", token = "T1", device_id = "D1" })
    shown, scheduled, requested = {}, {}, {}
    K:pair()
    local cb = shown[#shown]
    check("68.1 LAN: okno potwierdzenia z adresem", cb and cb.kind == "confirm" and tostring(cb.text):find("http://192.168.1.5:7210", 1, true)
        and cb.ok_text == "Połącz", cb and cb.text)
    check("83 LAN: przed potwierdzeniem żadnej prośby", not saw("POST http://192.168.1.5:7210/api/v1/pair"), table.concat(requested, " "))
    cb.ok_callback()
    check("83 LAN: po potwierdzeniu prośba", saw("POST http://192.168.1.5:7210/api/v1/pair"))
    check("68.1 LAN: przed zatwierdzeniem w panelu nic nie zapisane", settings_data.server == saved_server and settings_data.token == saved_token)
    run_scheduled()
    check("68.1 LAN: po zatwierdzeniu zapisane", settings_data.server == "http://192.168.1.5:7210" and settings_data.token == "T1"
        and settings_data.device_id == "D1")
    check("68.1 LAN: potem pytanie o pierwszą synchronizację", shown[#shown].kind == "confirm" and shown[#shown] ~= cb)
    settings_data.server, settings_data.token = saved_server, saved_token

    -- A2) LAN: "Anuluj" in the address window -- no request, nothing saved
    dgrams = { "koligilo;http://192.168.1.5:7210/" }
    shown, scheduled, requested = {}, {}, {}
    K:pair()
    shown[#shown].cancel_callback()
    run_scheduled()
    check("83 LAN: anulowane przed prośbą", not saw("POST http://192.168.1.5:7210/api/v1/pair") and settings_data.token == saved_token)

    -- A3) tapping the code window withdraws the request on the server (DELETE); after approval -- not
    route("GET", "http://192.168.1.5:7210/api/v1/pair/p1", { status = "pending" })
    route("DELETE", "http://192.168.1.5:7210/api/v1/pair/p1", { ok = true })
    shown, scheduled, requested = {}, {}, {}
    K:startPairing("http://192.168.1.5:7210")
    local waiting = shown[#shown]
    waiting.dismiss_callback()
    run_scheduled()
    check("83 LAN: anulowanie okna z kodem wysyła DELETE", saw("DELETE http://192.168.1.5:7210/api/v1/pair/p1"), table.concat(requested, " "))
    check("83 LAN: po anulowaniu bez dalszego odpytywania", not saw("GET http://192.168.1.5:7210/api/v1/pair/p1"), table.concat(requested, " "))
    route("GET", "http://192.168.1.5:7210/api/v1/pair/p1", { status = "approved", token = "T1", device_id = "D1" })
    shown, scheduled, requested = {}, {}, {}
    K:startPairing("http://192.168.1.5:7210")
    waiting = shown[#shown]
    run_scheduled()
    waiting.dismiss_callback() -- closing the window via finish() after the token is received
    run_scheduled()
    check("83 LAN: po odbiorze tokenu bez DELETE", not saw("DELETE ") and settings_data.token == "T1", table.concat(requested, " "))
    settings_data.server, settings_data.token = saved_server, saved_token

    -- B) LAN: http to a public address rejected -> rendezvous; a bad address from the rendezvous rejected
    settings_data.rendezvous = "https://rv.test"
    dgrams = { "koligilo;http://8.8.8.8:7210" }
    route("POST", "https://rv.test/api/v1/rv", { code = "654321", id = "r1", expires_in = 600 })
    route("GET", "https://rv.test/api/v1/rv/r1", { status = "ready", token = "T2", device_id = "D2", server = "http://evil.example:7210" })
    shown, scheduled, requested = {}, {}, {}
    K:pair()
    check("68.1 LAN: odpowiedź z http na publiczny adres pominięta", not saw("POST http://8.8.8.8") and saw("POST https://rv.test/api/v1/rv"),
        table.concat(requested, " "))
    run_scheduled()
    check("68.1 RV: niedopuszczalny adres → komunikat, nic nie zapisane", shown[#shown].kind == "info"
        and tostring(shown[#shown].text):find("nie mogę przyjąć", 1, true) and tostring(shown[#shown].text):find("evil.example", 1, true)
        and settings_data.server == saved_server and settings_data.token == saved_token, shown[#shown].text)

    -- C) rendezvous: valid address -> a window with host:port; "Anuluj" saves nothing
    route("GET", "https://rv.test/api/v1/rv/r1", { status = "ready", token = "T3", device_id = "D3", server = "https://srv2.example:8443/" })
    shown, scheduled = {}, {}
    K:startRendezvous()
    run_scheduled()
    cb = shown[#shown]
    check("68.1 RV: okno potwierdzenia z host:port", cb and cb.kind == "confirm" and tostring(cb.text):find("srv2.example:8443", 1, true)
        and tostring(cb.text):find("punkt kontaktowy", 1, true), cb and cb.text)
    check("68.1 RV: bez potwierdzenia nic nie zapisane", settings_data.server == saved_server and settings_data.token == saved_token)
    cb.ok_callback()
    check("68.1 RV: po potwierdzeniu zapisany znormalizowany adres", settings_data.server == "https://srv2.example:8443" and settings_data.token == "T3")
    settings_data.server, settings_data.token = saved_server, saved_token

    -- C2) rendezvous: "Anuluj" after receipt -> a message about what to do with the device in the panel
    shown, scheduled = {}, {}
    K:startRendezvous()
    run_scheduled()
    cb = shown[#shown]
    cb.cancel_callback()
    check("83 RV: „Anuluj” → komunikat o usunięciu w panelu", shown[#shown].kind == "info"
        and tostring(shown[#shown].text):find("usuń ten czytnik", 1, true) and settings_data.token == saved_token, shown[#shown].text)
    local n_shown = #shown
    cb.dismiss_callback()
    check("83 RV: komunikat tylko raz", #shown == n_shown)

    -- C3) tapping the code window withdraws the session at the rendezvous
    route("GET", "https://rv.test/api/v1/rv/r1", { status = "waiting" })
    route("DELETE", "https://rv.test/api/v1/rv/r1", { ok = true })
    shown, scheduled, requested = {}, {}, {}
    K:startRendezvous()
    shown[#shown].dismiss_callback()
    run_scheduled()
    check("83 RV: anulowanie okna z kodem wysyła DELETE", saw("DELETE https://rv.test/api/v1/rv/r1"), table.concat(requested, " "))
    -- TASK-84: changing the address of a paired reader -- only "server", token and base stay
    settings_data.server, settings_data.token, settings_data.base = "http://192.168.1.5:7210", "T0", { a = "1" }
    route("GET", "http://192.168.1.6:7210/api/v1/ping", { koligilo = "0.12.3" })
    shown, scheduled, requested = {}, {}, {}
    K:changeServerTo("http://192.168.1.6:7210", "test")
    local box84 = shown[#shown]
    check("84: zmiana adresu pyta z host:port", box84 and box84.kind == "confirm" and tostring(box84.text):find("http://192.168.1.6:7210", 1, true), box84 and box84.text)
    check("84: przed potwierdzeniem nic nie zapisane", settings_data.server == "http://192.168.1.5:7210")
    box84.ok_callback()
    check("84: po potwierdzeniu nowy adres, token i baza zostają", settings_data.server == "http://192.168.1.6:7210"
        and settings_data.token == "T0" and settings_data.base and settings_data.base.a == "1")
    shown, requested = {}, {}
    K:changeServerTo("http://192.168.1.9:7210", "test") -- no route -> 404, not koligilo
    check("84: adres bez serwera koligilo — bez zmian, komunikat", settings_data.server == "http://192.168.1.6:7210"
        and #shown == 1 and shown[1].kind == "info", shown[1] and shown[1].text)
    shown, requested = {}, {}
    K:changeServerTo("http://192.168.1.6:7210", "test")
    check("84: ten sam adres — tylko informacja, bez żądań", #shown == 1 and shown[1].kind == "info" and #requested == 0)
    -- manual address: public host without a protocol -- https only, no fallback to http
    requested = {}
    local u84, e84 = K:resolveManualServer("koligilo.example.org")
    check("84: host publiczny bez https — odmowa", u84 == nil and tostring(e84):find("https://", 1, true), e84)
    check("84: host publiczny — bez próby po http", saw("GET https://koligilo.example.org/api/v1/ping") and not saw("GET http://koligilo.example.org"),
        table.concat(requested, " "))
    route("GET", "http://192.168.1.7:7210/api/v1/ping", { koligilo = "0.12.3" })
    u84 = K:resolveManualServer("192.168.1.7:7210")
    check("84: host prywatny — spadek na http", u84 == "http://192.168.1.7:7210", u84)
    u84, e84 = K:resolveManualServer("http://koligilo.example.org")
    check("84: jawne http na hoście publicznym — odmowa bez żądania", u84 == nil and e84, e84)
    -- panel found on the LAN, but the request (TCP) does not get through -> a hint about the firewall and the code
    local req_saved = http_mod.request
    http_mod.request = function() return nil, "connection refused" end
    shown = {}
    K:startPairing("http://192.168.1.5:7210", true)
    http_mod.request = req_saved
    local fw = shown[#shown]
    check("84: LAN bez połączenia — okno z kodem jako wyjściem", fw and fw.kind == "confirm" and fw.ok_text == "Połącz kodem"
        and tostring(fw.text):find("7210", 1, true), fw and fw.text)

    -- TASK-85: a new connection and "Odłącz" clear the previous server's state
    for _i, k in ipairs({ "sync_blocked", "plugin_results", "plugin_pending_dirs", "plugin_rejected_key", "self_update_rejected" }) do
        settings_data[k] = { stare = true }
    end
    settings_data.plugins_allowed = true
    K:saveConnection("http://192.168.1.8:7210", "T8", "D8")
    check("85: saveConnection czyści stan poprzedniego serwera", settings_data.sync_blocked == nil and settings_data.plugin_results == nil
        and settings_data.plugin_pending_dirs == nil and settings_data.plugin_rejected_key == nil and settings_data.self_update_rejected == nil)
    check("85: saveConnection zostawia zgody", settings_data.plugins_allowed == true)
    settings_data.sync_blocked, settings_data.plugin_results = { at = 1, deleted = 5 }, { x = 1 }
    shown = {}
    K:unpair()
    shown[#shown].ok_callback()
    check("85: Odłącz czyści stan serwera i token", settings_data.sync_blocked == nil and settings_data.plugin_results == nil
        and settings_data.token == nil)
    settings_data.plugins_allowed = nil

    -- TASK-85: POST does not follow a redirect -- a message with the target address
    route("POST", "http://192.168.1.5:7210/api/v1/pair", {}, 301, { location = "https://nowy.example:8443/api/v1/pair" })
    shown, scheduled, requested = {}, {}, {}
    K:startPairing("http://192.168.1.5:7210")
    check("85: przekierowanie POST → komunikat z adresem", shown[#shown] and shown[#shown].kind == "info"
        and tostring(shown[#shown].text):find("przekierowuje", 1, true) and tostring(shown[#shown].text):find("https://nowy.example:8443", 1, true)
        and not saw("POST https://nowy.example"), shown[#shown] and shown[#shown].text)
    -- GET follows a 308 (same host: with the token)
    route("GET", "http://192.168.1.11:7210/api/v1/ping", {}, 308, { location = "/x/api/v1/ping" })
    route("GET", "http://192.168.1.11:7210/x/api/v1/ping", { koligilo = "0.12.3" })
    requested = {}
    check("85: GET idzie za 308", K:resolveManualServer("http://192.168.1.11:7210") == "http://192.168.1.11:7210"
        and saw("GET http://192.168.1.11:7210/x/api/v1/ping"), table.concat(requested, " "))

    -- TASK-85: polling without a network -- after the deadline a Wi-Fi message instead of just "expired"
    route("POST", "http://192.168.1.5:7210/api/v1/pair", { code = "123456", id = "p9", expires_in = 30 })
    shown, scheduled, requested = {}, {}, {}
    K:startPairing("http://192.168.1.5:7210")
    local req_net = http_mod.request
    http_mod.request = function(req)
        if (req.method or "GET") == "GET" then return nil, "timeout" end
        return req_net(req)
    end
    for _i = 1, 3 do run_scheduled() end
    local real_time = os.time
    os.time = function(...) return real_time(...) + 100 end
    run_scheduled()
    os.time = real_time
    http_mod.request = req_net
    check("85: po terminie bez sieci — podpowiedź o Wi-Fi", shown[#shown] and tostring(shown[#shown].text):find("Wi-Fi", 1, true),
        shown[#shown] and shown[#shown].text)

    settings_data.server, settings_data.token, settings_data.rendezvous = saved_server, saved_token, nil
    settings_data.device_id, settings_data.base, settings_data.last_sync = nil, nil, nil

    -- D) loadFiles: only allowlisted files and from the entries; nothing outside is opened or dofile'd
    sh("mkdir -p " .. q(DATA .. "/settings"))
    spit(DATA .. "/settings/gestures.lua", "return { gesture_fm = {} }\n")
    spit(DATA .. "/reader.lua", "error('nie wolno tego wykonać')\n")
    spit(DATA .. "/settings/koligilo.lua", "error('nie wolno tego wykonać')\n")
    local evil = "settings/x\nerror('kod')--.lua"
    spit(DATA .. "/" .. evil, "return {}\n")
    local opened, dofiled = {}, {}
    local LuaSettings = require("luasettings")
    LuaSettings.open = function(_, path) opened[#opened + 1] = path; return { data = {}, file = path } end
    local real_dofile = dofile
    _G.dofile = function(p) dofiled[#dofiled + 1] = p; return real_dofile(p) end
    _G.G_reader_settings = { data = {} }
    K.ui = {}
    local files = K:loadFiles({
        { file = "settings/gestures.lua", key = "gesture_fm" },
        { file = evil, key = "a" },
        { file = "reader.lua", prefix = "" },
        { file = "settings/Koligilo.lua", prefix = "" },
        { file = "settings/koligilo.lua", prefix = "" },
        { file = "settings/./gestures.lua", key = "gesture_fm" },
        "śmieć", { file = 5 },
    })
    _G.dofile = real_dofile
    local names = {}
    for f in pairs(files) do names[#names + 1] = f end
    table.sort(names)
    check("68.1 loadFiles: tylko settings.reader.lua i gestures", table.concat(names, ",") == "settings.reader.lua,settings/gestures.lua",
        table.concat(names, ","))
    check("68.1 loadFiles: dofile tylko dla gestures", #dofiled == 1 and dofiled[1] == DATA .. "/settings/gestures.lua", table.concat(dofiled, ","))
    check("68.1 loadFiles: LuaSettings tylko dla gestures", #opened == 1 and opened[1] == DATA .. "/settings/gestures.lua", table.concat(opened, ","))

    -- E) sync: tombstones from the server above the threshold -> a choice window, nothing deleted; "Usuń mimo to" -> deleted
    for i = 1, 60 do
        local name = debug.getupvalue(Koligilo.syncRun, i)
        if name == "restart_pending" then debug.setupvalue(Koligilo.syncRun, i, false) break end
    end
    local RD = "settings.reader.lua"
    local gdata, base, values, deleted = {}, {}, {}, {}
    for i = 1, 10 do
        gdata["copt_k" .. i] = 1
        base[RD .. "#copt_k" .. i] = "1"
        if i <= 6 then deleted[#deleted + 1] = RD .. "#copt_k" .. i else values[RD .. "#copt_k" .. i] = "1" end
    end
    _G.G_reader_settings = { data = gdata, flush = function() end, readSetting = function(_, k) return gdata[k] end }
    settings_data.base = base
    route("GET", "http://srv/api/v1/sync", { entries = { { file = RD, prefix = "copt_" } }, values = values, deleted = deleted })
    route("GET", "http://srv/api/v1/sync?report_only=1", {})
    route("POST", "http://srv/api/v1/sync", {})
    shown, requested = {}, {}
    K:sync(true)
    cb = shown[#shown]
    check("68.1 sync: okno wstrzymania z liczbą usunięć", cb and cb.kind == "confirm" and tostring(cb.text):find("usunąć naraz 6", 1, true)
        and cb.ok_text == "Usuń mimo to", cb and cb.text)
    check("68.1 sync: nic nie usunięte ani nie wysłane", gdata.copt_k1 == 1 and gdata.copt_k6 == 1 and not saw("POST http://srv/api/v1/sync"))
    check("68.1 sync: wstrzymanie zgłoszone serwerowi", saw("GET http://srv/api/v1/sync?report_only=1&sync_blocked=6")
        and settings_data.sync_blocked and settings_data.sync_blocked.deleted == 6)
    check("70: zgłoszenie niesie rodzaj remote (nagrobki z serwera)", saw("GET http://srv/api/v1/sync?report_only=1&sync_blocked=6&sync_blocked_kind=remote")
        and settings_data.sync_blocked.kind == "remote")
    requested = {}
    cb.ok_callback()
    check("68.1 sync: po zgodzie nagrobki przyjęte", gdata.copt_k1 == nil and gdata.copt_k6 == nil and gdata.copt_k7 == 1
        and saw("POST http://srv/api/v1/sync") and settings_data.sync_blocked == nil, table.concat(requested, " "))
    check("68.1 sync: prośba o restart po zmianach", isRestart(shown[#shown]))

    -- F) TASK-70: 401, redirects, response types, exception in sync()
    do
        local function sync401(resp, code, extra)
            routes = {}
            settings_data.token = "tok"
            route("GET", "http://srv/api/v1/sync", resp, code or 401)
            if extra then extra() end -- routes added later take precedence
            shown, requested = {}, {}
            K:sync(false)
            return settings_data.token
        end
        check("70: 401 z JSON-em koligilo kasuje token", sync401({ error = "urządzenie niesparowane" }) == nil)
        check("70: 401 bez kształtu błędu koligilo (portal Wi-Fi) zostawia token", sync401({}) == "tok"
            and tostring(shown[#shown].text):find("401", 1, true))
        local tok = sync401({ error = "x" }, 401, function()
            route("GET", "http://srv/api/v1/sync", nil, 302, { location = "http://portal.example/login" })
            route("GET", "http://portal.example/login", { error = "x" }, 401)
        end)
        check("70: 401 po przekierowaniu zostawia token", tok == "tok")
        check("70: token nie idzie na obcy host po przekierowaniu", seen_auth["http://srv/api/v1/sync"] == "Bearer tok"
            and seen_auth["http://portal.example/login"] == false, tostring(seen_auth["http://portal.example/login"]))
        -- redirect to the same host (http->https of the same server) keeps the token
        settings_data.token = "tok"
        routes = {}
        route("GET", "http://srv/api/v1/sync", nil, 301, { location = "https://srv/api/v1/sync" })
        route("GET", "https://srv/api/v1/sync", { entries = {} }, 200)
        route("POST", "https://srv/api/v1/sync", {}, 200)
        route("POST", "http://srv/api/v1/sync", {}, 200)
        K:sync(true)
        check("70: przekierowanie na ten sam host niesie token", seen_auth["https://srv/api/v1/sync"] == "Bearer tok", tostring(seen_auth["https://srv/api/v1/sync"]))
        -- response types: a number value -> message, no upload
        routes = {}
        route("GET", "http://srv/api/v1/sync", { entries = {}, values = { ["a|b"] = 5 } }, 200)
        route("POST", "http://srv/api/v1/sync", {}, 200)
        shown, requested = {}, {}
        K:sync(false)
        check("70: zły typ wartości od serwera: komunikat, bez POST", tostring(shown[#shown].text):find("nieoczekiwanym formacie", 1, true)
            and not saw("POST http://srv/api/v1/sync"))
        -- an exception in the middle of sync() does not escape
        routes = {}
        route("GET", "http://srv/api/v1/sync", { entries = {} }, 200)
        local real_load = K.loadFiles
        K.loadFiles = function() error("boom") end
        shown, requested = {}, {}
        local okp = pcall(K.sync, K, false)
        K.loadFiles = real_load
        check("70: wyjątek w sync() złapany i pokazany", okp and tostring(shown[#shown].text):find("boom", 1, true))
        settings_data.token = "tok"
    end

    _G.G_reader_settings, K.ui, LuaSettings.open = nil, nil, nil
    settings_data.base, settings_data.last_sync = nil, nil
    http_mod.request, JSONm.decode = real_req, real_decode
    package.loaded["socket"].udp = nil
end

-- uninstall from the plugin manager (PluginLoader: deletePluginSettings / stopPlugin).
-- At the end of the file: stopPlugin sets process state (shared across instances), so
-- the "everything works before stopping" test must run before it.
do
    local SPATH = DATA .. "/koligilo.lua"
    local SENTINEL = DATA .. "/inna-wtyczka.txt"
    local function fake_settings(data)
        local s = { data = data, file = SPATH }
        function s:readSetting(k) return self.data[k] end
        function s:saveSetting(k, v) self.data[k] = v end
        function s:delSetting(k) self.data[k] = nil end
        function s:isTrue(k) return self.data[k] == true end
        function s:nilOrTrue(k) return self.data[k] == nil or self.data[k] == true end
        function s:makeTrue(k) self.data[k] = true end
        -- like LuaSettings: without a file (file = nil) flush writes nothing
        function s:flush()
            if self.file then spit(self.file, "return { token = " .. string.format("%q", tostring(self.data.token)) .. " }\n") end
            return self
        end
        return s
    end
    local function now_settings()
        return setmetatable({ settings = fake_settings({ server = "http://srv", token = "tok", last_sync = os.time() - 3600 }) },
            { __index = Koligilo })
    end

    -- control: before stopping, resume schedules a synchronization (the test is not empty)
    online = true
    settings_data.last_sync, settings_data.auto_sync = nil, nil
    local K3 = now_settings()
    local n0 = #scheduled
    K3:onResume()
    check("stop: kontrola przed zatrzymaniem — resume planuje", #scheduled - n0 == 1)

    -- stopPlugin: sends nothing, resume does not schedule
    check("stop: stopPlugin zwraca true", K3:stopPlugin(false) == true)
    local nreq = #requested
    local ns = #scheduled
    K3:syncRun(true)
    K3:onResume()
    K3:onNetworkConnected()
    check("stop: po stopPlugin synchronizacja nic nie wysyła", #requested == nreq, #requested - nreq)
    check("stop: po stopPlugin resume nie planuje", #scheduled == ns)
    -- TASK-85: manual synchronization after stopping says what to do; still sends nothing
    local nsh = #shown
    K3:syncRun(false)
    check("85 stop: ręczna synchronizacja pokazuje komunikat", #shown == nsh + 1 and tostring(shown[#shown].text):find("zatrzymane", 1, true)
        and #requested == nreq, shown[#shown] and shown[#shown].text)

    -- deletePluginSettings: removes settings/koligilo.lua and .old, other files stay
    spit(SPATH, "return { token = 'tok' }\n")
    spit(SPATH .. ".old", "return { token = 'tok' }\n")
    spit(SENTINEL, "nie ruszać")
    local K4 = now_settings()
    check("del: zwraca true", K4:deletePluginSettings() == true)
    check("del: settings/koligilo.lua usunięty", not sh("test -e " .. q(SPATH)))
    check("del: koligilo.lua.old usunięty", not sh("test -e " .. q(SPATH .. ".old")))
    check("del: obcy plik zostaje", slurp(SENTINEL) == "nie ruszać")
    check("del: pamięć wyzerowana (brak tokenu)", K4.settings:readSetting("token") == nil and next(K4.settings.data) == nil)
    check("del: flaga ustawiona", K4.settings_deleted == true)
    K4.settings:flush()
    K4.settings:saveSetting("token", "znowu")
    K4.settings:flush()
    check("del: późniejszy flush nie odtwarza pliku", not sh("test -e " .. q(SPATH)))
    check("del: menu/resume po usunięciu bez błędów", K4:shouldResumeSync() == false and K4.settings:nilOrTrue("auto_sync") == true
        and K4.settings:isTrue("plugins_allowed") == false)
    check("del: resume po usunięciu nie planuje", (function() local n = #scheduled; K4:onResume(); return #scheduled == n end)())

    -- no files: still true (nothing to delete)
    check("del: bez plików zwraca true", now_settings():deletePluginSettings() == true)

    -- a file that cannot be removed (directory with content): false, nothing else is lost
    sh("mkdir -p " .. q(SPATH .. ".old") .. " && touch " .. q(SPATH .. ".old/x"))
    local K5 = now_settings()
    check("del: nieusuwalny .old daje false", K5:deletePluginSettings() == false)
    sh("rm -rf " .. q(SPATH .. ".old"))
    os.remove(SENTINEL)
end

sh("rm -rf " .. q(TMP))
print(string.format("%d ok, %d fail", passed, failed))
os.exit(failed == 0 and 0 or 1)

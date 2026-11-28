-- Test warstwy tłumaczeń wtyczki (TASK-67.3): lua tests/i18n_test.lua (z katalogu repo)
package.path = "plugin/koligilo.koplugin/?.lua;" .. package.path
local I18n = require("i18n")
local EN = I18n.catalog()

local passed, failed = 0, 0
local function check(name, cond, extra)
    if cond then passed = passed + 1
    else failed = failed + 1; print("FAIL: " .. name .. (extra and (" — " .. tostring(extra)) or "")) end
end
local function slurp(p) local f = assert(io.open(p, "rb")); local s = f:read("a"); f:close(); return s end

-- (a) polski zwraca klucz ------------------------------------------------------
I18n.setLang("pl")
check("pl: klucz bez zmian", I18n.gettext("Synchronizuj teraz") == "Synchronizuj teraz")
check("pl: placeholdery", I18n.gettext("Połączono: %1") == "Połączono: %1")

-- (b) angielski: katalog, brak wpisu → polski oryginał --------------------------
I18n.setLang("en")
check("en: tłumaczenie", I18n.gettext("Synchronizuj teraz") == "Sync now", I18n.gettext("Synchronizuj teraz"))
check("en: Zgody → Permissions", (I18n.gettext("Zgody (co wolno koligilo na tym czytniku)")):find("^Permissions"))
check("en: placeholder zostaje", I18n.gettext("Połączono: %1") == "Connected: %1")
check("en: brak wpisu = polski oryginał", I18n.gettext("Tego napisu na pewno nie ma w katalogu") == "Tego napisu na pewno nie ma w katalogu")
check("en: nie-napis przechodzi bez zmian", I18n.gettext(nil) == nil and I18n.gettext(5) == 5)

-- (c) wykrywanie języka z G_reader_settings ------------------------------------
I18n.setLang(nil)
check("brak G_reader_settings → pl", I18n.lang() == "pl")
local lang_value
_G.G_reader_settings = { readSetting = function(_, key) assert(key == "language"); return lang_value end }
for _, c in ipairs({ { "pl", "pl" }, { "pl_PL", "pl" }, { "PL", "pl" }, { "en_US", "en" }, { "de", "en" }, { "", "en" } }) do
    lang_value = c[1]
    check("język '" .. c[1] .. "' → " .. c[2], I18n.lang() == c[2], I18n.lang())
end
lang_value = nil
check("nil przy obecnym G_reader_settings → en", I18n.lang() == "en")
lang_value = "en_US"
check("wykryte en tłumaczy", I18n.gettext("Później") == "Later")
lang_value = "pl_PL"
check("wykryte pl nie tłumaczy", I18n.gettext("Później") == "Później")
_G.G_reader_settings = { readSetting = function() error("boom") end }
check("błąd odczytu ustawień → en (bez wyjątku)", I18n.lang() == "en")
_G.G_reader_settings = nil
I18n.setLang("pl")
check("setLang wygrywa z ustawieniami", I18n.lang() == "pl")
I18n.setLang(nil)

-- (d) żaden klucz katalogu nie jest sierotą: musi być literałem _("…") -------------
-- Rozpoznajemy literały "…" (z sekwencjami \n \" \\) i [[…]] w wywołaniu _( lub _ .
local function unescape(s)
    return (s:gsub("\\(.)", function(c)
        if c == "n" then return "\n" elseif c == "t" then return "\t" end
        return c
    end))
end
local literals = {}
local function scan(path)
    local src = slurp(path)
    for body in src:gmatch('_%s*%(%s*"(.-[^\\])"%s*[%),]') do literals[unescape(body)] = true end
    for body in src:gmatch('_%s*%(%s*"(.-[^\\])"%s*%.%.') do literals[unescape(body)] = true end
    for body in src:gmatch('_%s*%(%s*%[%[(.-)%]%]') do literals[body] = true end
    for body in src:gmatch('_%s*%(%s*%[%[\n(.-)%]%]') do literals[body] = true end
    for body in src:gmatch('_%s*%(%s*""%s*%)') do literals[""] = true end
end
scan("plugin/koligilo.koplugin/main.lua")
scan("plugin/koligilo.koplugin/_meta.lua")
local nliterals = 0
for _ in pairs(literals) do nliterals = nliterals + 1 end
check("wyciągnięto literały z main.lua/_meta.lua", nliterals > 100, nliterals)

local nkeys = 0
for key, value in pairs(EN) do
    nkeys = nkeys + 1
    check("klucz nie jest sierotą: " .. key:sub(1, 50), literals[key], "brak literału _(\"…\") w main.lua/_meta.lua")
    -- (e) wartości
    check("wartość niepusta: " .. key:sub(1, 50), type(value) == "string" and value:match("%S"))
    check("wartość różna od klucza: " .. key:sub(1, 50), value ~= key)
    -- placeholdery %1 %2… muszą się zgadzać (T() podstawia po numerach)
    local function phs(s)
        local t = {}
        for d in tostring(s):gmatch("%%(%d)") do t[#t + 1] = d end
        table.sort(t)
        return table.concat(t, ",")
    end
    check("te same placeholdery: " .. key:sub(1, 50), phs(key) == phs(value))
end
check("katalog niepusty", nkeys > 0)

print(passed .. " ok, " .. failed .. " fail")
os.exit(failed == 0 and 0 or 1)

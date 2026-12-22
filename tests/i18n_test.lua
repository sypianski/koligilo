-- Test of the plugin translation layer (TASK-67.3): lua tests/i18n_test.lua (from the repo directory)
package.path = "plugin/koligilo.koplugin/?.lua;" .. package.path
local I18n = require("i18n")
local EN = I18n.catalog()

local passed, failed = 0, 0
local function check(name, cond, extra)
    if cond then passed = passed + 1
    else failed = failed + 1; print("FAIL: " .. name .. (extra and (" — " .. tostring(extra)) or "")) end
end
local function slurp(p) local f = assert(io.open(p, "rb")); local s = f:read("a"); f:close(); return s end

-- (a) Polish returns the key ------------------------------------------------------
I18n.setLang("pl")
check("pl: klucz bez zmian", I18n.gettext("Synchronizuj teraz") == "Synchronizuj teraz")
check("pl: placeholdery", I18n.gettext("Połączono: %1") == "Połączono: %1")

-- (b) English: catalog; no entry -> Polish original --------------------------------
I18n.setLang("en")
check("en: tłumaczenie", I18n.gettext("Synchronizuj teraz") == "Sync now", I18n.gettext("Synchronizuj teraz"))
check("en: Zgody → Permissions", (I18n.gettext("Zgody (co wolno koligilo na tym czytniku)")):find("^Permissions"))
check("en: placeholder zostaje", I18n.gettext("Połączono: %1") == "Connected: %1")
check("en: brak wpisu = polski oryginał", I18n.gettext("Tego napisu na pewno nie ma w katalogu") == "Tego napisu na pewno nie ma w katalogu")
check("en: nie-napis przechodzi bez zmian", I18n.gettext(nil) == nil and I18n.gettext(5) == 5)

-- (c) language detection from G_reader_settings --------------------------------------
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

-- (d) no catalog key is an orphan: it must be a literal _("...") ------------------------
-- We recognise literals "..." (with sequences \n \" \\) and [[...]] in a call to _( or _ .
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

-- Keys whose English text is meant to be IDENTICAL to the key -- everything else must differ.
local SAME = {
    ["koligilo"] = "nazwa własna (etykieta „kto zarządza wtyczką”)",
    ["%1 (%2 KB)"] = "sam format: nazwa pliku i rozmiar, bez tekstu",
    ["manifest: %1"] = "„manifest” pisze się tak samo po angielsku (termin techniczny)",
    ["beta"] = "„beta” pisze się tak samo po angielsku (nazwa kanału)",
}
local nkeys = 0
for key, value in pairs(EN) do
    nkeys = nkeys + 1
    check("klucz nie jest sierotą: " .. key:sub(1, 50), literals[key], "brak literału _(\"…\") w main.lua/_meta.lua")
    -- (e) values
    check("wartość niepusta: " .. key:sub(1, 50), type(value) == "string" and value:match("%S"))
    check("wartość różna od klucza: " .. key:sub(1, 50), SAME[key] or value ~= key)
    -- %1 %2... placeholders must match (T() substitutes by number)
    local function phs(s)
        local t = {}
        for d in tostring(s):gmatch("%%(%d)") do t[#t + 1] = d end
        table.sort(t)
        return table.concat(t, ",")
    end
    check("te same placeholdery: " .. key:sub(1, 50), phs(key) == phs(value))
end
check("katalog niepusty", nkeys > 0)

-- (f) COMPLETENESS (TASK-67.5): every literal `_("...")` / `_([[...]])` from main.lua and _meta.lua has in
-- the catalog a non-empty entry, different from the key (except the explicit list below), with the same %N and \n.
-- The literal parser is exact (not a regex): it reads a string the way Lua will.
local function extract_literals(path)
    local src, out, pos = slurp(path), {}, 1
    while true do
        local _s, e = src:find("[^%w_]_%s*%(%s*", pos)
        if not e then break end
        local i, c = e + 1, src:sub(e + 1, e + 1)
        if c == '"' then
            local j = i + 1
            while src:sub(j, j) ~= '"' do j = j + (src:sub(j, j) == "\\" and 2 or 1) end
            out[#out + 1] = assert(load("return " .. src:sub(i, j)))()
            pos = j + 1
        elseif src:sub(i, i + 1) == "[[" then
            local j = src:find("]]", i, true)
            out[#out + 1] = assert(load("return " .. src:sub(i, j + 1)))()
            pos = j + 2
        else
            -- `_(variable)` -- not a literal (e.g. the definition `local function _(...)`); skipped
            pos = e + 1
        end
    end
    return out
end

local function placeholders(s)
    local t = {}
    for d in s:gmatch("%%(%d)") do t[#t + 1] = d end
    table.sort(t)
    return table.concat(t, ",")
end
local function newlines(s) return select(2, s:gsub("\n", "")) end

local total = 0
for _, path in ipairs({ "plugin/koligilo.koplugin/main.lua", "plugin/koligilo.koplugin/_meta.lua" }) do
    local lits = extract_literals(path)
    for _, key in ipairs(lits) do
        total = total + 1
        local label = key:sub(1, 50):gsub("\n", " ")
        local value = EN[key]
        check("brak wpisu w katalogu: " .. label, type(value) == "string" and value:match("%S"))
        if type(value) == "string" then
            if not SAME[key] then check("tłumaczenie różni się od klucza: " .. label, value ~= key) end
            check("placeholdery zgodne: " .. label, placeholders(key) == placeholders(value),
                placeholders(key) .. " vs " .. placeholders(value))
            check("liczba \\n zgodna: " .. label, newlines(key) == newlines(value))
        end
    end
end
check("kompletność: wyciągnięto literały dokładnym parserem", total >= 168, total)
for key in pairs(SAME) do check("SAME: klucz istnieje w katalogu: " .. key, EN[key] == key) end

print(passed .. " ok, " .. failed .. " fail")
os.exit(failed == 0 and 0 or 1)

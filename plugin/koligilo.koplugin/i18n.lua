--[[--
Tłumaczenia napisów wtyczki (TASK-67.3). Czysta logika, bez zależności od KOReadera
poza opcjonalnym odczytem ustawienia języka.

Polski tekst jest KLUCZEM: `_("Mój serwer")`. Katalog angielski (i18n_en.lua)
mapuje polski napis na angielski; brak wpisu = zwracany jest polski oryginał
(awaryjny polski). Gettext KOReadera nie zna naszych kluczy, więc nie jest tu używany.
Placeholdery (%1 %2) są częścią klucza i zostają w tłumaczeniu — podstawia je
ffi/util.template (`T(_("… %1"), x)`).

Język wynika z ustawienia `language` KOReadera:
  - zaczyna się od "pl"        → polski (klucz bez zmian),
  - inny / brak ustawienia     → angielski,
  - brak G_reader_settings     → polski (testy poza KOReaderem, nic się nie zmienia).
--]]--

local I18n = {}

local forced   -- "pl" | "en" | nil (automatycznie); ustawiane przez I18n.setLang (testy)
local catalog  -- wczytany leniwie, raz

--- Wymusza język ("en" / "pl") albo przywraca automatyczne wykrywanie (nil).
function I18n.setLang(lang)
    forced = lang
end

--- Język bieżący: "pl" albo "en".
function I18n.lang()
    if forced then return forced end
    local grs = rawget(_G, "G_reader_settings")
    if not grs then return "pl" end
    local ok, value = pcall(function() return grs:readSetting("language") end)
    if ok and type(value) == "string" and value:lower():match("^pl") then return "pl" end
    return "en"
end

local function load_catalog()
    -- obok tego pliku (_meta.lua ładuje nas przez loadfile, bez package.path wtyczki),
    -- a w razie czego zwykłym require
    local src = debug.getinfo(1, "S").source
    local dir = type(src) == "string" and src:match("^@(.*)[/\\][^/\\]*$")
    local chunk = dir and loadfile(dir .. "/i18n_en.lua")
    local ok, cat
    if chunk then
        ok, cat = pcall(chunk)
    else
        ok, cat = pcall(require, "i18n_en")
    end
    if ok and type(cat) == "table" then return cat end
    return {}
end

--- Katalog angielski (tabela polski klucz → angielski tekst).
function I18n.catalog()
    if not catalog then catalog = load_catalog() end
    return catalog
end

--- Tłumaczy napis zapisany po polsku. Zgodne z użyciem `_("…")` i `T(_("…"), …)`.
function I18n.gettext(key)
    if type(key) ~= "string" or I18n.lang() == "pl" then return key end
    local en = I18n.catalog()[key]
    if type(en) == "string" and en ~= "" then return en end
    return key
end

return I18n

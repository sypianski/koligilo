--[[--
Translations of plugin strings (TASK-67.3). Pure logic, no dependency on KOReader
apart from optionally reading the language setting.

The Polish text is the KEY: `_("Mój serwer")`. The English catalog (i18n_en.lua)
maps the Polish string to English; no entry = the Polish original is returned
(fallback Polish). KOReader's gettext does not know our keys, so it is not used here.
Placeholders (%1 %2) are part of the key and stay in the translation - substituted by
ffi/util.template (`T(_("… %1"), x)`).

The language comes from KOReader's `language` setting:
  - starts with "pl"        → Polish (key unchanged),
  - other / no setting      → English,
  - no G_reader_settings    → Polish (tests outside KOReader, nothing changes).
--]]--

local I18n = {}

local forced   -- "pl" | "en" | nil (automatic); set by I18n.setLang (tests)
local catalog  -- loaded lazily, once

--- Forces a language ("en" / "pl") or restores automatic detection (nil).
function I18n.setLang(lang)
    forced = lang
end

--- Current language: "pl" or "en".
function I18n.lang()
    if forced then return forced end
    local grs = rawget(_G, "G_reader_settings")
    if not grs then return "pl" end
    local ok, value = pcall(function() return grs:readSetting("language") end)
    if ok and type(value) == "string" and value:lower():match("^pl") then return "pl" end
    return "en"
end

local function load_catalog()
    -- next to this file (_meta.lua loads us via loadfile, without the plugin's package.path),
    -- and otherwise a plain require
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

--- English catalog (table Polish key → English text).
function I18n.catalog()
    if not catalog then catalog = load_catalog() end
    return catalog
end

--- Translates a string written in Polish. Compatible with `_("…")` and `T(_("…"), …)`.
function I18n.gettext(key)
    if type(key) ~= "string" or I18n.lang() == "pl" then return key end
    local en = I18n.catalog()[key]
    if type(en) == "string" and en ~= "" then return en end
    return key
end

return I18n

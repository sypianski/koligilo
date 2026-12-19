-- Tłumaczenie napisów: PluginLoader czyta _meta.lua osobno i bez ścieżki wtyczki w
-- package.path, więc i18n.lua ładujemy z katalogu tego pliku; gdy się nie uda,
-- napisy zostają po polsku (wtyczka nie może przez to przestać się wczytywać).
local _ = (function()
    local ok, gettext = pcall(function()
        local src = debug.getinfo(1, "S").source
        local dir = type(src) == "string" and src:match("^@(.*)[/\\][^/\\]*$")
        local chunk = dir and loadfile(dir .. "/i18n.lua")
        return chunk and chunk().gettext
    end)
    if ok and type(gettext) == "function" then return gettext end
    return function(s) return s end
end)()
return {
    name = "koligilo",
    version = "0.14.0-beta.2",
    fullname = _("koligilo — synchronizacja ustawień"),
    description = _([[Synchronizuje wybrane ustawienia KOReadera (gesty, stopkę, słowniki, konta Wallabag i kosync…) między Twoimi urządzeniami. Parowanie jednym kodem z panelu koligilo na komputerze.]]),
}

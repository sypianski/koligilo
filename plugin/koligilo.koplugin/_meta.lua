-- String translation: PluginLoader reads _meta.lua separately and without the plugin path in
-- package.path, so we load i18n.lua from this file's directory; if that fails,
-- the strings stay in Polish (the plugin must not stop loading because of it).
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
    version = "0.14.0",
    fullname = _("koligilo — synchronizacja ustawień"),
    description = _([[Synchronizuje wybrane ustawienia KOReadera (gesty, stopkę, słowniki, konta Wallabag i kosync…) między Twoimi urządzeniami. Parowanie jednym kodem z panelu koligilo na komputerze.]]),
}

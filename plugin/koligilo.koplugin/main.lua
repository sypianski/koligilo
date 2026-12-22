--[[--
koligilo — synchronization of KOReader settings between devices.

KOReader layer: menu, code pairing, HTTP, reading/writing settings
files. All merge logic is in sync.lua (tested outside the reader).

@module koplugin.koligilo
--]]--

local ConfirmBox = require("ui/widget/confirmbox")
local DataStorage = require("datastorage")
local Device = require("device")
local InfoMessage = require("ui/widget/infomessage")
local InputDialog = require("ui/widget/inputdialog")
local JSON = require("json")
local LuaSettings = require("luasettings")
local NetworkMgr = require("ui/network/manager")
local UIManager = require("ui/uimanager")
local WidgetContainer = require("ui/widget/container/widgetcontainer")
local http = require("socket.http")
local lfs = require("libs/libkoreader-lfs")
local logger = require("logger")
local ltn12 = require("ltn12")
local socket = require("socket")
local socketutil = require("socketutil")
local ffiutil = require("ffi/util")
local T = ffiutil.template
local util = require("util")
-- Strings: the Polish text is the key, the English catalog is in i18n_en.lua (TASK-67.3).
-- If the module cannot be loaded, Polish stays -- the plugin must always load.
local has_i18n, I18n = pcall(require, "i18n")
local _ = has_i18n and type(I18n) == "table" and I18n.gettext or function(s) return s end

local Sync = require("sync")

local DISCOVERY_PORT = 47470
-- Rendezvous point for code pairing (works from any network). Can be overridden
-- with the "rendezvous" key in settings/koligilo.lua (e.g. your own server).
local DEFAULT_RENDEZVOUS = "https://koligilo.sypian.ski"
local AUTO_SYNC_MIN_INTERVAL = 15 * 60 -- s, auto-sync over Wi-Fi no more often than this
local RESUME_SYNC_DELAY = 8 -- s, after wake-up the network is sometimes still unstable
local CLOSE_SYNC_DELAY = 3 -- s, after closing a book the file manager has time to show up
local PLUGIN_MAX_ZIP = 25 * 1024 * 1024       -- the server accepts up to 20 MB
local PLUGIN_MAX_UNPACKED = 100 * 1024 * 1024 -- same as pluginMaxUnpacked in Go
local PLUGIN_MAX_FILES = 5000
local READER = "settings.reader.lua"
local KOSYNC = "settings/kosync.lua"

local Koligilo = WidgetContainer:extend{
    name = "koligilo",
    is_doc_only = false,
}

-- Where this plugin lives and what version it is -- determined ONCE, when the file is loaded.
-- After self-update the files on disk are already new, but this in-memory copy stays
-- the old version and should think of itself that way until KOReader restarts (TASK-39).
Koligilo.selfParent = Sync.selfParentDir(debug.getinfo(1, "S").source)
do
    local f = Koligilo.selfParent and io.open(Koligilo.selfParent .. "/koligilo.koplugin/_meta.lua", "rb")
    if f then
        Koligilo.selfVersion = Sync.metaField(f:read(65536) or "", "version")
        f:close()
    end
end
-- after a successful file swap we do nothing more until restart: mixing the old
-- main.lua with a new sync.lua (require is lazy-loaded) would be a lottery
local restart_pending = false

-- we ask the first-sync question once per KOReader launch
-- (the plugin has separate instances in the file manager and in the reader)
local first_sync_asked = false
-- only one plugin confirmation window at a time (two plugin instances)
local plugin_dialog_open = false
-- KOReader stopped the plugin (stopPlugin: uninstall, disable) or deleted its settings
-- (deletePluginSettings). Shared by all instances in this process: no sync
-- or silent post-wake sync sends anything to the server any more.
local plugin_stopped = false
-- dictionary download in a child process while a book is open (TASK-88): one at a time,
-- shared by instances in the file manager and in the reader
local dict_job = nil
local DICT_POLL = 3 -- s
-- live instances (file manager and reader each have their own settings): deleting settings
-- must reset all of them, because another instance would write the token back to the file
local instances = setmetatable({}, { __mode = "k" })
-- most recently created instance: sync after closing a book must run in a live one
-- (findLiveSettings walks self.ui), not in the one that disappears together with the reader
local newest_instance = nil
local close_sync_pending = false
-- return to the same screen after restart: once per process (two instances), only a fresh record
local resume_done = false
local RESUME_DELAY = 2 -- s: time for KOReader to finish starting up on its own
local RESUME_MAX_AGE = 10 * 60 -- s: an older record is a leftover from a restart that failed

function Koligilo:init()
    instances[self] = true
    newest_instance = self
    self.settings = LuaSettings:open(DataStorage:getSettingsDir() .. "/koligilo.lua")
    pcall(self.cleanupSelfUpdate, self)
    pcall(self.planResume, self)
    self.ui.menu:registerToMainMenu(self)
    -- Paired by cable from the panel on the computer, but never yet
    -- synchronized: the first sync is always with the user's consent.
    if self:isPaired() and not self.settings:readSetting("last_sync") and not first_sync_asked then
        first_sync_asked = true
        UIManager:scheduleIn(2, function() self:askFirstSync() end)
    end
end

-- "KOReader musi się uruchomić ponownie" window (instead of UIManager:askForRestart): two clear
-- buttons and return to the same screen after start. A reader that cannot restart itself
-- (some devices) gets a notice -- askForRestart is completely silent then.
function Koligilo:askRestart(text)
    local can = true
    if Device.canRestart then
        local okc, res = pcall(Device.canRestart, Device)
        can = not okc or res ~= false
    end
    if not can then
        UIManager:show(InfoMessage:new{
            text = text .. "\n\n" .. _("Ten czytnik nie potrafi sam uruchomić KOReadera ponownie — zamknij go i uruchom ręcznie."),
        })
        return
    end
    UIManager:show(ConfirmBox:new{
        text = text,
        ok_text = _("Uruchom ponownie teraz"),
        cancel_text = _("Zamknij"),
        ok_callback = function() self:restartNow() end,
    })
end

--- Remembers where the user is (an open book or a folder in the file manager),
-- so that after restart we return to the same place. Returns a table or nil.
function Koligilo:currentScreen()
    local ok, ReaderUI = pcall(require, "apps/reader/readerui")
    local ui = ok and ReaderUI and ReaderUI.instance
    if ui then
        local file = ui.document and ui.document.file
        if type(file) == "string" and file ~= "" then
            return { file = file }
        end
        return nil
    end
    local okf, FileManager = pcall(require, "apps/filemanager/filemanager")
    local fm = okf and FileManager and FileManager.instance
    local path = fm and fm.file_chooser and fm.file_chooser.path
    if type(path) == "string" and path ~= "" then
        return { folder = path }
    end
    return nil
end

function Koligilo:restartNow()
    local screen = self:currentScreen()
    if screen then
        screen.at = os.time()
        self.settings:saveSetting("resume_screen", screen)
    else
        self.settings:delSetting("resume_screen")
    end
    pcall(self.settings.flush, self.settings)
    local Event = require("ui/event")
    UIManager:broadcastEvent(Event:new("Restart"))
end

--- After start: if we saved a screen before the restart, return to it after a short delay.
function Koligilo:planResume()
    local r = self.settings:readSetting("resume_screen")
    if r == nil then return end
    self.settings:delSetting("resume_screen")
    pcall(self.settings.flush, self.settings)
    if resume_done or plugin_stopped or type(r) ~= "table" then return end
    resume_done = true
    if type(r.at) ~= "number" or math.abs(os.time() - r.at) > RESUME_MAX_AGE then return end
    UIManager:scheduleIn(RESUME_DELAY, function()
        local okr, err = pcall(function() (newest_instance or self):applyResume(r) end)
        if not okr then logger.warn("koligilo: powrót po restarcie", err) end
    end)
end

function Koligilo:applyResume(r)
    local okr, ReaderUI = pcall(require, "apps/reader/readerui")
    if not okr or not ReaderUI then return end
    -- KOReader already opened something itself (e.g. "start with last book") or the user
    -- already picked their own book: we switch nothing
    if ReaderUI.instance then return end
    if type(r.file) == "string" then
        if lfs.attributes(r.file, "mode") == "file" then
            ReaderUI:showReader(r.file)
            return
        end
        local dir = r.file:match("^(.*)/[^/]*$")
        if dir and dir ~= "" then r = { folder = dir } end
    end
    if type(r.folder) == "string" and lfs.attributes(r.folder, "mode") == "directory" then
        local FileManager = require("apps/filemanager/filemanager")
        local fm = FileManager.instance
        if fm and fm.file_chooser and fm.file_chooser.path ~= r.folder then
            fm:reinit(r.folder)
        end
    end
end

function Koligilo:askFirstSync()
    UIManager:show(ConfirmBox:new{
        text = T(_("Ten czytnik został połączony z koligilo na komputerze (%1).\n\nZsynchronizować teraz? W grupach wybranych w panelu (np. gesty, stopka, konta) przy różnicach wygrywa wersja z serwera. Ustawienia, których serwer nie ma, zostaną wysłane — także te, które usunięto już na innych czytnikach, jeśli ten czytnik wciąż je ma."),
            self.settings:readSetting("server")),
        ok_text = _("Synchronizuj"),
        cancel_text = _("Później"),
        ok_callback = function() NetworkMgr:runWhenOnline(function() self:sync(false) end) end,
    })
end

-- Uninstall from KOReader's plugin manager (long press → "Delete plugin and settings").
-- KOReader first deletes the plugin directory, then calls this (via pcall). We delete ONLY
-- our own settings files: settings/koligilo.lua and .old. We do not touch fonts, dictionaries or plugins
-- managed by koligilo. In memory: data = {} clears the token, and file = nil makes
-- LuaSettings:flush write nothing, so a later write will not recreate the file.
function Koligilo:deletePluginSettings()
    plugin_stopped = true
    self:stopDictJob()
    instances[self] = true
    local path = DataStorage:getSettingsDir() .. "/koligilo.lua"
    local ok = true
    for _, p in ipairs({ path, path .. ".old" }) do
        if lfs.attributes(p, "mode") and not os.remove(p) then
            ok = false
            logger.warn("koligilo: nie udało się usunąć ustawień", p)
        end
    end
    for inst in pairs(instances) do
        inst.settings_deleted = true
        if inst.settings then
            inst.settings.data = {}
            inst.settings.file = nil
        end
    end
    return ok
end

-- KOReader calls this after uninstall and when the plugin is disabled. We load nothing here
-- from the plugin directory (it may no longer exist); the flag blocks every subsequent sync.
function Koligilo:stopPlugin(force)
    plugin_stopped = true
    self:stopDictJob()
    return true
end

---------------------------------------------------------------- HTTP

-- Returns code, data, neterr, redirected. GET redirects (301/302/303/307/308) are followed manually,
-- so that (a) the token is not sent to another host or via an https→http downgrade (Sync.redirectURL)
-- and (b) we know the response came from a different address (Sync.tokenRevoked).
-- The response has a hard size limit (Sync.RESPONSE_MAX).
-- timeouts: optional { block, total } in seconds (short background requests); defaults to KOReader's large limits.
local function request(method, url, token, body, timeouts)
    local b, send_token = nil, token
    if body then b = JSON.encode(body) end
    local redirected = false
    for _hop = 1, 5 do
        local chunks = {}
        local req = {
            url = url, method = method, sink = Sync.limitedSink(chunks, Sync.RESPONSE_MAX),
            headers = { ["Accept"] = "application/json" }, redirect = false,
        }
        if send_token then req.headers["Authorization"] = "Bearer " .. send_token end
        if b then
            req.source = ltn12.source.string(b)
            req.headers["Content-Type"] = "application/json"
            req.headers["Content-Length"] = tostring(#b)
        end
        if timeouts then
            socketutil:set_timeout(timeouts[1], timeouts[2])
        else
            socketutil:set_timeout(socketutil.LARGE_BLOCK_TIMEOUT, socketutil.LARGE_TOTAL_TIMEOUT)
        end
        local code, headers, status = socket.skip(1, http.request(req))
        socketutil:reset_timeout()
        if headers == nil then
            return nil, nil, tostring(status or code)
        end
        local loc = headers.location
        if method == "GET" and Sync.REDIRECT_CODES[code] and loc then
            local new, keep = Sync.redirectURL(url, loc)
            if not new then return nil, nil, _("serwer przekierował na nieprawidłowy adres") end
            if not keep then send_token = nil end
            url, redirected = new, true
        elseif method ~= "GET" and Sync.REDIRECT_CODES[code] and loc then
            -- POST/DELETE do not follow redirects (body with data, TASK-85): a readable message
            -- instead of "błąd HTTP 301" -- usually http→https or an old server address
            return code, { error = T(_("Serwer przekierowuje pod inny adres (%1) — wpisz ten adres w koligilo."),
                Sync.redirectLabel(url, loc) or "?") }, nil, redirected
        else
            local ok, data = pcall(JSON.decode, table.concat(chunks))
            if not ok or type(data) ~= "table" then data = nil end
            return code, data, nil, redirected
        end
    end
    return nil, nil, _("za dużo przekierowań")
end

local function error_text(code, data, neterr)
    if not code then return T(_("Brak połączenia z serwerem (%1)."), neterr or "?") end
    if data and type(data.error) == "string" then return data.error end -- a non-string from a broken server would make T() throw
    return T(_("Serwer odpowiedział błędem HTTP %1."), code)
end

---------------------------------------------------------------- LAN discovery

-- Broadcasts "koligilo?" -- the koligilo panel on a computer in the same network
-- replies with the server address. Thanks to this we type nothing when pairing.
-- Anyone on the network can reply (TASK-68.1): the address must pass Sync.pairServerURL,
-- and we save it only after a human confirms (Koligilo:confirmConnection).
local function discover()
    local udp = socket.udp()
    if not udp then return nil end
    udp:setoption("broadcast", true)
    udp:setsockname("*", 0)
    udp:settimeout(1.5)
    for _i = 1, 2 do
        udp:sendto("koligilo?", "255.255.255.255", DISCOVERY_PORT)
        local dgram = udp:receivefrom()
        local url = dgram and dgram:match("^koligilo;(https?://%S+)$")
        url = url and Sync.pairServerURL(url)
        if url then
            udp:close()
            return url
        end
    end
    udp:close()
    return nil
end

local function platform_name()
    for _i, p in ipairs({ { "isAndroid", "Android" }, { "isKobo", "Kobo" }, { "isKindle", "Kindle" },
        { "isPocketBook", "PocketBook" }, { "isRemarkable", "reMarkable" },
        { "isCervantes", "Cervantes" }, { "isSDL", "Desktop" } }) do
        local fn = Device[p[1]]
        if type(fn) == "function" and fn(Device) then return p[2] end
    end
    return "?"
end

---------------------------------------------------------------- menu

function Koligilo:isPaired()
    return self.settings:readSetting("token") ~= nil
end

-- Update channel of koligilo chosen on this reader (TASK-98): "beta" or the default stable.
function Koligilo:isBetaChannel()
    return self.settings:readSetting("update_channel") == "beta"
end

-- Menu item "Kanał aktualizacji koligilo" (TASK-98): stable / beta. Chosen only here, on the reader.
function Koligilo:channelMenuItem()
    -- beta = earlier, less tested versions; the server fetches the beta from releases and serves it to readers that ask for it
    return {
        text_func = function()
            return T(_("Kanał aktualizacji koligilo: %1"), self:isBetaChannel() and _("beta") or _("stabilny"))
        end,
        checked_func = function() return self:isBetaChannel() end,
        keep_menu_open = true,
        callback = function(touchmenu_instance)
            local function tell_server()
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(true) end)
                end
            end
            if self:isBetaChannel() then
                self.settings:delSetting("update_channel")
                self.settings:flush()
                if touchmenu_instance then touchmenu_instance:updateItems() end
                UIManager:show(InfoMessage:new{ text = _("Kanał stabilny. Zainstalowana wersja beta zostaje, dopóki nie wyjdzie nowsza wersja stabilna.") })
                tell_server()
                return
            end
            local text = _("Przełączyć koligilo na kanał beta?\n\nBeta to nowsze wersje koligilo, zanim trafią do wszystkich. Mogą mieć błędy. Serwer pobierze betę z wydań i zaproponuje ją tutaj, a instalację nadal potwierdzasz sam, w oknie z numerami wersji.")
            if not self.settings:isTrue("self_update_allowed") then
                text = text .. "\n\n" .. _("Aktualizacje działają dopiero po włączeniu „Pozwól aktualizować koligilo”.")
            end
            UIManager:show(ConfirmBox:new{
                text = text,
                ok_text = _("Włącz betę"),
                ok_callback = function()
                    self.settings:saveSetting("update_channel", "beta")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server()
                end,
            })
        end,
    }
end

-- Consents (TASK-46): plugins, fonts, self-update and merging databases. Each has the old
-- window describing the risk and can still be enabled only here, never from the panel (PC-004).
function Koligilo:consentItems()
    local items = {}
    -- Self-update of koligilo (TASK-39, PC-019): consent only from here, and each
    -- update is still confirmed separately, with version numbers.
    table.insert(items, {
        text_func = function() return T(_("Pozwól aktualizować koligilo (teraz %1)"), self.selfVersion or "?") end,
        checked_func = function() return self.settings:isTrue("self_update_allowed") end,
        keep_menu_open = true,
        callback = function(touchmenu_instance)
            local function tell_server()
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(true) end)
                end
            end
            if self.settings:isTrue("self_update_allowed") then
                self.settings:delSetting("self_update_allowed")
                self.settings:flush()
                tell_server()
                return
            end
            UIManager:show(ConfirmBox:new{
                text = _("Pozwolić koligilo sprawdzać na serwerze, czy jest nowsza wersja koligilo, i proponować jej instalację na tym czytniku?\n\nSama aktualizacja nigdy nie rusza się bez Twojego potwierdzenia w oknie z numerami wersji. To program z pełnym dostępem do czytnika, więc zgadzaj się tylko, jeśli ufasz swojemu serwerowi koligilo."),
                ok_text = _("Pozwól"),
                ok_callback = function()
                    self.settings:makeTrue("self_update_allowed")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server()
                end,
            })
        end,
    })
    -- Consent for plugins only here, on the reader -- never from the panel (PC-004).
    table.insert(items, {
        text = _("Pozwól instalować wtyczki"),
        checked_func = function() return self.settings:isTrue("plugins_allowed") end,
        keep_menu_open = true,
        -- Consent arrives asynchronously from a ConfirmBox, and the menu
        -- redraws the checkmark right after returning from the callback --
        -- it must be refreshed manually after "Pozwól".
        callback = function(touchmenu_instance)
            -- The server learns of the consent only from GET /api/v1/sync, so
            -- without a sync the panel would keep showing the old state.
            local function tell_server()
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(true) end)
                end
            end
            if self.settings:isTrue("plugins_allowed") then
                self.settings:delSetting("plugins_allowed")
                self.settings:flush()
                tell_server()
                return
            end
            UIManager:show(ConfirmBox:new{
                text = _("Pozwolić koligilo instalować, aktualizować i usuwać wtyczki przypisane temu czytnikowi w panelu?\n\nWtyczki to programy z pełnym dostępem do czytnika. Każdą zmianę i tak trzeba będzie potwierdzić tutaj, a koligilo nigdy nie rusza wtyczek zainstalowanych ręcznie ani wbudowanych."),
                ok_text = _("Pozwól"),
                ok_callback = function()
                    self.settings:makeTrue("plugins_allowed")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server()
                end,
            })
        end,
    })
    -- Fonts (TASK-36, PC-018): these are data, not code, so there is a single consent,
    -- and files install without asking about each one -- but also only from here.
    table.insert(items, {
        text = _("Synchronizuj czcionki"),
        checked_func = function() return self.settings:isTrue("fonts_allowed") end,
        keep_menu_open = true,
        callback = function(touchmenu_instance)
            local function tell_server()
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(true) end)
                end
            end
            if self.settings:isTrue("fonts_allowed") then
                self.settings:delSetting("fonts_allowed")
                self.settings:flush()
                tell_server()
                return
            end
            UIManager:show(ConfirmBox:new{
                text = _("Pozwolić koligilo pobierać czcionki z serwera do katalogu fonts/koligilo i usuwać stamtąd te, które zniknęły z panelu?\n\nCzcionki instalują się bez pytania o każdą. Pliki są sprawdzane sumą sha256, a koligilo nigdy nie rusza czcionek dodanych ręcznie."),
                ok_text = _("Pozwól"),
                ok_callback = function()
                    self.settings:makeTrue("fonts_allowed")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server()
                end,
            })
        end,
    })
    -- Dictionaries (TASK-55, PC-020): like fonts -- data, one consent, no asking about each one;
    -- but large (up to 300 MB): with a book open they download in the background (TASK-88), and the consent window says so.
    table.insert(items, {
        text = _("Synchronizuj słowniki"),
        checked_func = function() return self.settings:isTrue("dicts_allowed") end,
        keep_menu_open = true,
        callback = function(touchmenu_instance)
            local function tell_server(silent)
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(silent) end)
                end
            end
            if self.settings:isTrue("dicts_allowed") then
                self.settings:delSetting("dicts_allowed")
                self.settings:flush()
                self:stopDictJob()
                tell_server(true)
                return
            end
            UIManager:show(ConfirmBox:new{
                text = _("Pozwolić koligilo pobierać słowniki z serwera do katalogu data/dict/koligilo i usuwać stamtąd te, które zniknęły z panelu?\n\nSłowniki instalują się bez pytania o każdy, ale bywają duże (nawet kilkaset MB) — najlepiej na Wi-Fi i z wolnym miejscem. W trakcie czytania pobierają się w tle. Pliki są sprawdzane sumą sha256, nie instalujemy plików .lua, a koligilo nigdy nie rusza słowników dodanych ręcznie."),
                ok_text = _("Pozwól"),
                ok_callback = function()
                    self.settings:makeTrue("dicts_allowed")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server(false)
                end,
            })
        end,
    })
    -- Merging shared databases (TASK-42): koligilo only sends KOReader the events
    -- "sync statistics/vocabulary builder"; the account and folder are set in the panel, and without
    -- them the events do nothing. Consent from here, because this sends reading data to the cloud.
    table.insert(items, {
        text = _("Scalaj statystyki i słowniczek po synchronizacji"),
        checked_func = function() return self.settings:isTrue("merge_after_sync") end,
        keep_menu_open = true,
        callback = function(touchmenu_instance)
            local function tell_server()
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(true) end)
                end
            end
            if self.settings:isTrue("merge_after_sync") then
                self.settings:delSetting("merge_after_sync")
                self.settings:flush()
                tell_server()
                return
            end
            UIManager:show(ConfirmBox:new{
                text = _("Po każdej synchronizacji koligilo scalać też statystyki czytania i słowniczek ze wspólną bazą na koncie w chmurze (Statystyki czytania → Synchronizacja w chmurze oraz Kreator słownictwa → Synchronizacja w chmurze)?\n\nDziała tylko tam, gdzie konto i folder są ustawione (w panelu koligilo albo w KOReaderze). Scalanie jest ciche i nie przerywa czytania; koligilo nic nie wysyła samo — robi to wbudowana synchronizacja KOReadera."),
                ok_text = _("Włącz"),
                ok_callback = function()
                    self.settings:makeTrue("merge_after_sync")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server()
                end,
            })
        end,
    })
    -- Downloading Wallabag articles (TASK-45): unlike merging databases, KOReader shows
    -- progress windows and a final "Sync finished" for this, so it is a separate consent and only outside a book.
    table.insert(items, {
        text = _("Pobieraj artykuły Wallabag po synchronizacji"),
        checked_func = function() return self.settings:isTrue("wallabag_after_sync") end,
        keep_menu_open = true,
        callback = function(touchmenu_instance)
            local function tell_server()
                if NetworkMgr:isOnline() then
                    UIManager:nextTick(function() self:sync(true) end)
                end
            end
            if self.settings:isTrue("wallabag_after_sync") then
                self.settings:delSetting("wallabag_after_sync")
                self.settings:flush()
                tell_server()
                return
            end
            UIManager:show(ConfirmBox:new{
                text = _("Po każdej synchronizacji koligilo pobierać też nowe artykuły z Wallabaga?\n\nKOReader pokaże przy tym okna postępu i na końcu okno „Sync finished”, które trzeba zamknąć; pobieranie bywa wolne i blokuje ekran do końca. Dlatego dzieje się to tylko w menedżerze plików, nigdy w trakcie czytania (wtedy artykuły nie są pobierane).\n\nZadziała tylko tam, gdzie konto Wallabag jest ustawione w KOReaderze."),
                ok_text = _("Włącz"),
                ok_callback = function()
                    self.settings:makeTrue("wallabag_after_sync")
                    self.settings:flush()
                    if touchmenu_instance then touchmenu_instance:updateItems() end
                    tell_server()
                end,
            })
        end,
    })
    return items
end

function Koligilo:addToMainMenu(menu_items)
    menu_items.koligilo = {
        text = _("koligilo — synchronizacja ustawień"),
        sorting_hint = "tools",
        sub_item_table_func = function()
            local items = {
                {
                    text_func = function()
                        if self:isPaired() then
                            local last = self.settings:readSetting("last_sync")
                            return T(_("Połączono: %1"), self.settings:readSetting("server"))
                                .. (last and T(_(" · ostatnio %1"), os.date("%d.%m %H:%M", last)) or "")
                        end
                        return _("Niepołączone z żadnym serwerem")
                    end,
                    enabled_func = function() return false end,
                    separator = true,
                },
            }
            -- TASK-65: extra_plugin_paths without the data directory → installed plugins do not work
            local okl, loaded = pcall(self.pluginLoadStatus, self)
            if okl and loaded == false then
                table.insert(items, 1, {
                    text = _("Uwaga: wtyczki koligilo nie są wczytywane — napraw…"),
                    keep_menu_open = true,
                    callback = function() self:fixPluginPath() end,
                    separator = true,
                })
            end
            if self:isPaired() then
                table.insert(items, {
                    text = _("Synchronizuj teraz"),
                    callback = function() NetworkMgr:runWhenOnline(function() self:sync(false) end) end,
                })
                table.insert(items, {
                    text = _("Automatycznie po połączeniu z Wi-Fi"),
                    checked_func = function() return self.settings:nilOrTrue("auto_sync") end,
                    callback = function()
                        self.settings:flipNilOrTrue("auto_sync")
                        self.settings:flush()
                    end,
                })
                -- All consents in one place (TASK-46). Consent always stays on the reader (PC-004).
                table.insert(items, {
                    text = _("Zgody (co wolno koligilo na tym czytniku)"),
                    sub_item_table_func = function() return self:consentItems() end,
                })
                table.insert(items, self:channelMenuItem())
                table.insert(items, {
                    text = _("Wyślij czcionkę na serwer…"),
                    sub_item_table_func = function() return self:sendFontMenu() end,
                })
                -- TASK-13: moving a plugin from outside the gallery from the reader to the
                -- server, so it can be installed on another reader without a cable.
                table.insert(items, {
                    text = _("Wyślij wtyczkę na serwer…"),
                    sub_item_table_func = function() return self:sendPluginMenu() end,
                })
                -- TASK-84: the computer with the panel got a new network address -- without disconnecting
                table.insert(items, {
                    text = _("Zmień adres serwera…"),
                    sub_item_table = {
                        {
                            text = _("Znajdź panel w tej sieci"),
                            callback = function() NetworkMgr:runWhenOnline(function() self:changeServerDiscover() end) end,
                        },
                        {
                            text = _("Wpisz adres"),
                            callback = function() NetworkMgr:runWhenOnline(function() self:changeServerManual() end) end,
                        },
                    },
                })
                table.insert(items, {
                    text = _("Odłącz to urządzenie"),
                    keep_menu_open = true,
                    callback = function() self:unpair() end,
                    separator = true,
                })
            else
                table.insert(items, {
                    text = _("Połącz z komputerem…"),
                    callback = function() NetworkMgr:runWhenOnline(function() self:pair() end) end,
                })
                table.insert(items, {
                    text = _("Połącz, podając adres serwera… (zaawansowane)"),
                    callback = function() NetworkMgr:runWhenOnline(function() self:askServerAddress() end) end,
                    separator = true,
                })
            end
            table.insert(items, {
                text = _("Jak to działa?"),
                keep_menu_open = true,
                callback = function()
                    UIManager:show(InfoMessage:new{ text = _([[koligilo przenosi wybrane ustawienia między Twoimi czytnikami: gesty, stopkę, słowniki, profile, a także konta (Wallabag, synchronizacja postępu, statystyki), żeby nie wpisywać ich na każdym urządzeniu.

Co dokładnie jest synchronizowane, wybierasz w panelu koligilo na komputerze — osobno dla każdego urządzenia.

Nigdy nie są przenoszone: rozdzielczość ekranu, podświetlenie, ścieżki folderów i Wi-Fi — bo każde urządzenie ma je inne.

Po pobraniu nowych ustawień KOReader poprosi o ponowne uruchomienie.

Wtyczki: gdy włączysz „Pozwól instalować wtyczki”, koligilo zainstaluje wtyczki przypisane w panelu — zawsze dopiero po Twoim potwierdzeniu na czytniku.

Czcionki: gdy włączysz „Synchronizuj czcionki”, koligilo pobierze czcionki z panelu do katalogu fonts/koligilo (bez pytania o każdą). Pojawią się w menu czcionek po ponownym uruchomieniu KOReadera.

Słowniki: gdy włączysz „Synchronizuj słowniki”, koligilo pobierze słowniki z panelu do katalogu data/dict/koligilo (bez pytania o każdy; w trakcie czytania w tle). Pojawią się w KOReaderze po ponownym otwarciu książki.]]) })
                end,
            })
            return items
        end,
    }
end

---------------------------------------------------------------- pairing

function Koligilo:pair()
    local msg = InfoMessage:new{ text = _("Szukam panelu koligilo…") }
    UIManager:show(msg)
    UIManager:forceRePaint()
    local server = discover()
    UIManager:close(msg)
    if server then
        -- computer with the panel on the same network: pairing request with the code directly on the server.
        -- The address comes from anyone on the network, so we ask the human BEFORE the request
        -- (TASK-83): after approval in the panel the save happens at once, without a window that
        -- could be closed, losing the token of an already approved device.
        return self:askConnect(server, _("Ten adres podał panel koligilo znaleziony w tej sieci. Połącz tylko, jeśli to Twój komputer i przed chwilą kliknąłeś „Połącz” w jego panelu."),
            function() self:startPairing(server, true) end)
    end
    -- another network, eduroam, VPN…: code via the rendezvous point
    self:startRendezvous()
end

-- State of a single server (TASK-85): sync-hold report, results and plan of plugin operations,
-- rejected proposals. After connecting to another server or disconnecting they must not end up there.
local SERVER_STATE_KEYS = { "sync_blocked", "plugin_results", "plugin_pending_dirs", "plugin_rejected_key", "self_update_rejected" }

function Koligilo:clearServerState()
    self:stopDictJob() -- downloading from the old server has nothing to finish
    for _i, k in ipairs(SERVER_STATE_KEYS) do self.settings:delSetting(k) end
end

function Koligilo:saveConnection(server, token, device_id)
    self.settings:saveSetting("server", server)
    self.settings:saveSetting("token", token)
    self.settings:saveSetting("device_id", device_id)
    self.settings:saveSetting("base", {})
    self.settings:delSetting("last_sync")
    self:clearServerState()
    self.settings:flush()
end

-- Confirmation of the server address before saving the connection (TASK-68.1): a reply on the LAN
-- and an address from the rendezvous point can come from a foreign server that approves
-- pairing itself. The human sees host:port; without "Połącz" nothing is saved.
-- Window with host:port and a choice of "Połącz" / "Anuluj". on_cancel is called once, also when
-- the window is closed by tapping outside it (dismiss_callback).
function Koligilo:askConnect(server, how, on_ok, on_cancel)
    local decided = false
    local function cancel()
        if decided then return end
        decided = true
        if on_cancel then on_cancel() end
    end
    UIManager:show(ConfirmBox:new{
        text = T(_("Połączyć ten czytnik z serwerem koligilo pod adresem:\n\n%1\n\n%2\n\nJeśli nie znasz tego adresu, wybierz „Anuluj” — nic nie zostanie zapisane."),
            Sync.serverLabel(server), how or ""),
        ok_text = _("Połącz"),
        cancel_text = _("Anuluj"),
        ok_callback = function()
            if decided then return end
            decided = true
            on_ok()
        end,
        cancel_callback = cancel,
        dismiss_callback = cancel,
    })
end

-- The rendezvous route: the address is known only together with the token, so we ask
-- after receiving it. The server has already created the device -- on "Anuluj" we say what to do with it.
function Koligilo:confirmConnection(server, token, device_id, how)
    self:askConnect(server, how, function()
        self:saveConnection(server, token, device_id)
        self:askFirstSync()
    end, function()
        UIManager:show(InfoMessage:new{ text = _("Nie połączono. W panelu koligilo usuń ten czytnik z listy.") })
    end)
end

-- Withdrawing the request on the server (TASK-83): the pairing-code window was closed or the deadline passed.
-- A short request after the window closes, result ignored -- the request will expire on its own anyway.
-- Polling pairing (TASK-85): short limits, so that a dropped network does not freeze the reader
-- for tens of seconds at every poll every 2-3 s.
local POLL_TIMEOUTS = { 5, 8 }

local function cancelRemote(url)
    UIManager:scheduleIn(0.1, function() pcall(request, "DELETE", url, nil, nil, { 3, 5 }) end)
end

-- Pairing with a code like on a TV: the reader shows a code, the human types
-- it in the panel on the computer, the reader receives the server address and key.
function Koligilo:startRendezvous()
    local rv = self.settings:readSetting("rendezvous") or DEFAULT_RENDEZVOUS
    local code, data, neterr = request("POST", rv .. "/api/v1/rv", nil, {
        name = Device.model, model = Device.model, platform = platform_name(),
        ko_version = require("version"):getCurrentRevision(),
        code_len = "8", -- longer code (TASK-71); an older rendezvous point ignores it and gives 6 digits
    })
    -- we check types here (TASK-81): a missing id or a table-code caused an exception in the polling loop
    -- called from UIManager:scheduleIn, i.e. crashing KOReader
    if code ~= 200 or not data or not Sync.pairStartOK(data) then
        if code == 200 then code, data = nil, nil; neterr = _("nieczytelna odpowiedź") end
        UIManager:show(InfoMessage:new{ text = T(_("Nie udało się połączyć z punktem kontaktowym koligilo (%1):\n%2\n\nSprawdź internet. Możesz też podłączyć czytnik kablem do komputera z panelem koligilo."),
            rv, error_text(code, data, neterr)) })
        return
    end
    local pretty = Sync.prettyCode(data.code)
    local cancelled, done = false, false
    local session_url = rv .. "/api/v1/rv/" .. data.id
    local net_fails = 0
    local waiting
    waiting = InfoMessage:new{
        text = T(_("Kod parowania:\n\n%1\n\nNa komputerze otwórz panel koligilo, kliknij „Dodaj czytnik”, wybierz „Dwie różne sieci” i wpisz ten kod.\n\nKod jest ważny 10 minut. Stuknij tutaj, aby anulować.\n\nKod przechodzi przez punkt kontaktowy %2%3: na czas parowania trafia tam model czytnika, a z komputera adres serwera i klucz dla tego czytnika. Ustawień ani książek ten serwer nie widzi."), pretty, rv,
            rv == DEFAULT_RENDEZVOUS and _(" (serwer autora koligilo)") or ""),
        dismiss_callback = function()
            -- tapping the window = cancellation by the human (finish sets done before closing)
            if not done and not cancelled then cancelRemote(session_url) end
            cancelled = true
        end,
    }
    UIManager:show(waiting)
    local deadline = os.time() + Sync.pairTTL(data.expires_in)
    local function finish(text)
        done, cancelled = true, true
        UIManager:close(waiting)
        if text then UIManager:show(InfoMessage:new{ text = text }) end
    end
    local function poll()
        if cancelled then return end
        if os.time() > deadline then
            cancelRemote(session_url)
            return finish(Sync.netDown(net_fails) and _("Kod wygasł, a czytnik od dłuższej chwili nie ma połączenia z siecią — sprawdź Wi-Fi i wybierz „Połącz z komputerem” ponownie.")
                or _("Kod wygasł. Wybierz „Połącz z komputerem” ponownie."))
        end
        local c, d = request("GET", session_url, nil, nil, POLL_TIMEOUTS)
        net_fails = c and 0 or net_fails + 1
        if c == 200 and d and d.status == "ready" and type(d.token) == "string" and d.server then
            finish()
            -- the server address comes from outside: the same rules as in migration
            -- (Sync.movedURL), and saving only after confirmation (TASK-68.1)
            local srv = Sync.pairServerURL(d.server)
            if not srv then
                logger.warn("koligilo: punkt kontaktowy podał niedopuszczalny adres", d.server)
                return UIManager:show(InfoMessage:new{ text = T(_("Panel podał adres serwera, którego nie mogę przyjąć (%1). Nic nie zostało zapisane.\n\nAdres musi zaczynać się od https:// (http:// tylko w sieci domowej albo w Tailscale) i nie może zawierać loginu ani zapytania."),
                    tostring(d.server):gsub("%c", "?"):sub(1, 100)) })
            end
            self:confirmConnection(srv, d.token, d.device_id,
                _("Ten adres przekazał przez punkt kontaktowy panel, w którym wpisano kod z tego czytnika. Połącz tylko, jeśli to Twój komputer albo Twój serwer koligilo."))
        elseif c == 404 then
            finish(_("Kod wygasł. Wybierz „Połącz z komputerem” ponownie."))
        else
            UIManager:scheduleIn(3, poll)
        end
    end
    UIManager:scheduleIn(3, poll)
end

-- Whether a koligilo server answers at the address (GET /api/v1/ping → 200 with the koligilo field).
local function pingKoligilo(url)
    local code, data, neterr = request("GET", url .. "/api/v1/ping", nil, nil, { 5, 10 })
    if code == 200 and data and type(data.koligilo) == "string" then return true end
    if code == 200 then return false, _("pod tym adresem odpowiada coś innego niż serwer koligilo") end
    return false, error_text(code, data, neterr)
end

-- Address typed by hand (TASK-84): candidates from Sync.manualCandidates (http only for a private
-- host), the first one at which koligilo answers. Returns the address or nil and a message.
function Koligilo:resolveManualServer(input)
    local cands = Sync.manualCandidates(input)
    if #cands == 0 then
        return nil, _("Tego adresu nie mogę przyjąć.\n\nAdres musi zaczynać się od https:// (http:// tylko w sieci domowej albo w Tailscale) i nie może zawierać loginu ani zapytania.")
    end
    local last
    for _i, u in ipairs(cands) do
        local ok, why = pingKoligilo(u)
        if ok then return u end
        last = u .. ": " .. tostring(why)
    end
    if #cands == 1 and cands[1]:match("^https://") and not input:match("://") then
        -- public host without a protocol: http is out of the question
        last = last .. "\n\n" .. _("Serwer w internecie musi odpowiadać przez https:// — http:// jest dozwolone tylko w sieci domowej albo w Tailscale.")
    end
    return nil, T(_("Nie znalazłem serwera koligilo.\n\n%1"), last)
end

-- Changing the address of a paired reader (TASK-84): token, device and base stay, only
-- "server" changes. The address must answer like koligilo, and saving happens after confirming host:port.
function Koligilo:changeServerTo(server, how)
    if server == self.settings:readSetting("server") then
        return UIManager:show(InfoMessage:new{ text = T(_("Ten czytnik już łączy się z %1."), Sync.serverLabel(server)) })
    end
    local ok, why = pingKoligilo(server)
    if not ok then
        return UIManager:show(InfoMessage:new{ text = T(_("Pod adresem %1 nie odpowiada serwer koligilo (%2). Nic nie zostało zmienione."), Sync.serverLabel(server), why) })
    end
    self:askConnect(server, how, function()
        self.settings:saveSetting("server", server)
        self.settings:flush()
        UIManager:show(InfoMessage:new{ text = T(_("Zapisano nowy adres serwera: %1.\n\nTen czytnik zostaje połączony — wybierz „Synchronizuj teraz”, żeby sprawdzić."), Sync.serverLabel(server)) })
    end)
end

function Koligilo:changeServerDiscover()
    local msg = InfoMessage:new{ text = _("Szukam panelu koligilo…") }
    UIManager:show(msg)
    UIManager:forceRePaint()
    local server = discover()
    UIManager:close(msg)
    if not server then
        return UIManager:show(InfoMessage:new{ text = _("Nie znalazłem panelu koligilo w tej sieci. Sprawdź, czy aplikacja koligilo działa na komputerze, albo wpisz adres ręcznie.") })
    end
    self:changeServerTo(server, _("Ten adres podał panel koligilo znaleziony w tej sieci. Zmień tylko, jeśli to Twój komputer z panelem koligilo."))
end

function Koligilo:changeServerManual()
    local dialog
    dialog = InputDialog:new{
        title = _("Nowy adres serwera koligilo"),
        description = _("Token i ustawienia zostają — zmienia się tylko adres, pod którym czytnik szuka serwera."),
        input = self.settings:readSetting("server") or "",
        input_hint = _("np. 192.168.1.20:7210"),
        buttons = { {
            { text = _("Anuluj"), id = "close", callback = function() UIManager:close(dialog) end },
            { text = _("Zapisz"), is_enter_default = true, callback = function()
                local input = dialog:getInputText()
                UIManager:close(dialog)
                if input:gsub("%s", "") == "" then return end
                local s, err = self:resolveManualServer(input)
                if not s then return UIManager:show(InfoMessage:new{ text = err }) end
                self:changeServerTo(s, _("Ten adres wpisałeś ręcznie."))
            end },
        } },
    }
    UIManager:show(dialog)
    dialog:onShowKeyboard()
end

function Koligilo:askServerAddress()
    local dialog
    dialog = InputDialog:new{
        title = _("Adres serwera koligilo"),
        description = _("Zwykle niepotrzebne — „Połącz z komputerem” pokaże kod do wpisania w panelu. Adres podaj tylko, jeśli używasz własnego serwera bez punktu kontaktowego."),
        input = self.settings:readSetting("server") or "",
        input_hint = _("np. koligilo.example.com"),
        buttons = { {
            { text = _("Anuluj"), id = "close", callback = function() UIManager:close(dialog) end },
            { text = _("Połącz"), is_enter_default = true, callback = function()
                local input = dialog:getInputText()
                UIManager:close(dialog)
                if input:gsub("%s", "") == "" then return end
                local s, err = self:resolveManualServer(input)
                if not s then return UIManager:show(InfoMessage:new{ text = err }) end
                self:startPairing(s)
            end },
        } },
    }
    UIManager:show(dialog)
    dialog:onShowKeyboard()
end

-- The address is already confirmed: a human typed it or agreed to the address from LAN
-- discovery (askConnect in pair, TASK-83). After approval in the panel, save immediately.
-- from_discovery: the address was given by a panel found on this network (UDP got through) -- when the request (TCP)
-- does not go through, the computer's firewall is usually to blame; we suggest a code (TASK-84).
function Koligilo:startPairing(server, from_discovery)
    local code, data, neterr = request("POST", server .. "/api/v1/pair", nil, {
        name = Device.model, model = Device.model, platform = platform_name(),
        ko_version = require("version"):getCurrentRevision(),
    })
    if not code and from_discovery then
        return UIManager:show(ConfirmBox:new{
            text = T(_("Panel koligilo odpowiedział z adresu %1, ale nie mogę się z nim połączyć (%2).\n\nZwykle blokuje to zapora na komputerze: zezwól aplikacji koligilo na połączenia przychodzące (port 7210) w sieci prywatnej.\n\nMożesz też połączyć się kodem."),
                Sync.serverLabel(server), neterr or "?"),
            ok_text = _("Połącz kodem"),
            ok_callback = function() self:startRendezvous() end,
        })
    end
    if code ~= 200 or not data or not Sync.pairStartOK(data) then
        if code == 200 then code, data = nil, nil; neterr = _("nieczytelna odpowiedź") end
        UIManager:show(InfoMessage:new{ text = T(_("Nie udało się rozpocząć parowania z %1:\n%2"),
            server, error_text(code, data, neterr)) })
        return
    end
    local cancelled, done = false, false
    local req_url = server .. "/api/v1/pair/" .. data.id
    local net_fails = 0
    local waiting
    waiting = InfoMessage:new{
        text = T(_("Kod parowania:\n\n%1\n\nW panelu koligilo na komputerze pojawiła się prośba o połączenie z tym samym kodem. Sprawdź, czy kody się zgadzają, i kliknij tam „Kody się zgadzają, połącz”.\n\nStuknij tutaj, aby anulować."), data.code),
        dismiss_callback = function()
            if not done and not cancelled then cancelRemote(req_url) end -- the request does not hang in the panel (TASK-83)
            cancelled = true
        end,
    }
    UIManager:show(waiting)
    local deadline = os.time() + Sync.pairTTL(data.expires_in)
    local function finish(text)
        done, cancelled = true, true
        UIManager:close(waiting)
        if text then UIManager:show(InfoMessage:new{ text = text }) end
    end
    local function poll()
        if cancelled then return end
        if os.time() > deadline then
            cancelRemote(req_url)
            return finish(Sync.netDown(net_fails) and _("Kod wygasł, a czytnik od dłuższej chwili nie ma połączenia z siecią — sprawdź Wi-Fi i spróbuj połączyć ponownie.")
                or _("Kod wygasł. Spróbuj połączyć ponownie."))
        end
        local c, d = request("GET", req_url, nil, nil, POLL_TIMEOUTS)
        net_fails = c and 0 or net_fails + 1
        if c == 200 and d and d.status == "approved" and type(d.token) == "string" then
            finish()
            self:saveConnection(server, d.token, d.device_id)
            self:askFirstSync()
        elseif c == 200 and d and d.status == "rejected" then
            finish(_("Połączenie odrzucono na komputerze."))
        elseif c == 404 then
            finish(_("Prośba o połączenie wygasła. Spróbuj ponownie."))
        else
            UIManager:scheduleIn(2, poll)
        end
    end
    UIManager:scheduleIn(2, poll)
end

function Koligilo:unpair()
    UIManager:show(ConfirmBox:new{
        text = _("Odłączyć to urządzenie od koligilo?\n\nUstawienia na tym urządzeniu zostaną takie, jakie są teraz — po prostu przestaną się synchronizować."),
        ok_text = _("Odłącz"),
        ok_callback = function()
            for _i, k in ipairs({ "token", "device_id", "base", "last_sync" }) do
                self.settings:delSetting(k)
            end
            self:clearServerState()
            self.settings:flush()
        end,
    })
end

---------------------------------------------------------------- files

-- Looks for a LIVE LuaSettings object of the given file in loaded plugins
-- (e.g. Gestures.settings). Modifying its table in place means the
-- plugin will not overwrite our changes with its old copy on flush/exit.
function Koligilo:findLiveSettings(path)
    local function probe(t)
        if type(t) ~= "table" then return nil end
        for _i, v in pairs(t) do
            if type(v) == "table" and rawget(v, "file") == path and type(rawget(v, "data")) == "table" then
                return v
            end
        end
    end
    for _i, inst in pairs(self.ui) do
        if type(inst) == "table" and inst ~= self then
            local hit = probe(inst)
            if not hit then
                local mt = getmetatable(inst)
                if mt and type(mt.__index) == "table" then hit = probe(mt.__index) end
            end
            if hit then return hit end
        end
    end
end

-- Opens (and checks with dofile) ONLY files from catalog group entries that pass the whitelist
-- Sync.fileAllowed (TASK-68.1). We do not collect files from remote.values alone: Sync.plan
-- considers only IDs passing Sync.allowed, i.e. matching an entry -- its file is already here.
-- Otherwise the server could make us read any existing .lua (on Kobo/Kindle the data directory is
-- the KOReader installation directory).
function Koligilo:loadFiles(entries)
    local names = { [READER] = true }
    for _i, e in ipairs(entries) do
        if type(e) == "table" and Sync.fileAllowed(e.file) then names[e.file] = true end
    end
    local files = {}
    for f in pairs(names) do
        if f == READER then
            files[f] = { data = G_reader_settings.data, exists = true, obj = G_reader_settings }
        elseif Sync.fileAllowed(f) then
            local path = DataStorage:getDataDir() .. "/" .. f
            local exists = lfs.attributes(path, "mode") == "file"
            local obj = self:findLiveSettings(path)
            -- KOReader < 2026.06 keeps kosync in settings.reader.lua under
            -- "kosync", not in settings/kosync.lua under "settings". We pass
            -- the same table under the new name -- IDs on the wire stay uniform,
            -- and changes land in place in the table KOSync uses.
            if f == KOSYNC and not obj and not exists and type(G_reader_settings.data.kosync) == "table" then
                files[f] = { data = { settings = G_reader_settings.data.kosync }, exists = true, obj = G_reader_settings }
            else
                local broken = false
                if not obj then
                    if exists then
                        local ok, stored = pcall(dofile, path)
                        broken = not ok or type(stored) ~= "table"
                    end
                    obj = LuaSettings:open(path)
                end
                files[f] = { data = obj.data, exists = exists, broken = broken, obj = obj }
            end
        end
    end
    return files
end

---------------------------------------------------------------- plugins (PC-004)
--
-- The plan is computed by Sync.pluginPlan; here only I/O. Order for each plugin:
-- download → own sha256 → check names in the ZIP → unpack to
-- plugins/.koligilo-new-<name> → .koligilo marker → old version to
-- plugins/.koligilo-old-<name> → rename the new one into place → remove the old one.
-- Working directories do NOT end in ".koplugin": PluginLoader loads every
-- *.koplugin directory, even one starting with a dot.

local function is_dir(p) return lfs.attributes(p, "mode") == "directory" end
local function is_file(p) return lfs.attributes(p, "mode") == "file" end

local function read_file(p, limit)
    local f = io.open(p, "rb")
    if not f then return nil end
    local s = f:read(limit or "*a")
    f:close()
    return s
end

local function write_file(p, s)
    local f, err = io.open(p, "wb")
    if not f then return nil, err end
    local ok, werr = f:write(s)
    local cok, cerr = f:close()
    if not ok or not cok then return nil, werr or cerr end
    return true
end

-- the manifest is also read by the main process while the child writes it (TASK-88): swap via rename,
-- and where the filesystem does not allow it -- a plain write
local function write_file_swap(p, s)
    local tmp = p .. ".new"
    if write_file(tmp, s) and os.rename(tmp, p) then return true end
    os.remove(tmp)
    return write_file(p, s)
end

local function purge(p)
    if is_dir(p) then ffiutil.purgeDir(p) elseif is_file(p) then os.remove(p) end
end

local function plugin_base(dir) return (dir:gsub("%.koplugin$", "")) end

-- The directory we install into (and the only one in which we delete anything):
-- <KOReader data>/plugins (on Kindle/Kobo data = the KOReader directory, on Android
-- /sdcard/koreader). NOTE (TASK-65): PluginLoader scans it only when
-- extra_plugin_paths is unset or contains it -- see pluginLoadStatus().
function Koligilo:pluginRoot()
    return DataStorage:getDataDir() .. "/plugins"
end

--- Directory of built-in plugins, ABSOLUTE (TASK-66). PluginLoader looks for them under
-- the string "plugins" relative to the process cwd, and this file is loaded in the same
-- PluginLoader:loadPlugins pass (same cwd, e.g. /app/lib/koreader in Flatpak),
-- so we resolve it here, ONCE. Not DataStorage:getDataDir(): that is the user's data
-- directory, not the installation (Flatpak, Android, Linux keep them separate).
local function builtin_plugins_dir()
    local r = ffiutil.realpath and ffiutil.realpath("plugins")
    if type(r) == "string" and r ~= "" then return r end
    local cwd = lfs.currentdir and lfs.currentdir()
    return cwd and (cwd .. "/plugins") or "plugins"
end
Koligilo.BUILTIN_PLUGINS_DIR = builtin_plugins_dir() -- replaced in tests

--- Value of extra_plugin_paths from settings.reader.lua (nil, string or table).
function Koligilo:extraPluginPaths()
    local grs = rawget(_G, "G_reader_settings")
    if not grs then return nil end
    return grs:readSetting("extra_plugin_paths")
end

--- Whether PluginLoader will load the koligilo installation directory (TASK-65) and which directories
-- from extra_plugin_paths it scans besides it. Returns loaded, extras (absolute).
function Koligilo:pluginLoadStatus()
    return Sync.pluginRootStatus(self:pluginRoot(), self.BUILTIN_PLUGINS_DIR, self:extraPluginPaths(),
        DataStorage:getDataDir(), is_dir, ffiutil.realpath)
end

--- Inventory: dir → { managed, sha256, name, version, origin } from all directories
-- that PluginLoader scans: built-in ("plugins" next to KOReader), directories from
-- extra_plugin_paths (TASK-65: always manual -- koligilo does not install there) and the data
-- directory (pluginRoot, the only one with markers). The same name in two directories =
-- conflict: koligilo will not install a second copy.
function Koligilo:pluginInventory()
    local root = self:pluginRoot()
    local realpath = ffiutil.realpath
    local root_real = Sync.pathNorm(root, realpath)
    local inv = {}
    local from_install, from_data, from_extra = {}, {}, {} -- where the entry was found (TASK-43: origin)
    local function scan(path, kind)
        if not is_dir(path) then return end
        local own = kind == "data"
        for entry in lfs.dir(path) do
            local p = path .. "/" .. entry
            -- an extra_plugin_paths entry that is the same directory as in pluginRoot
            -- (e.g. symlink /opt/…/vortpaf.koplugin → <data>/plugins/vortpaf.koplugin) is not a copy
            local alias = kind == "extra" and Sync.pathNorm(p, realpath) == Sync.pathNorm(root .. "/" .. entry, realpath)
            if entry:sub(1, 1) ~= "." and entry:match("%.koplugin$") and is_dir(p) and not alias then
                local meta = read_file(p .. "/_meta.lua", 65536)
                local item = {
                    dir = entry, managed = false,
                    name = Sync.metaField(meta, "name") or plugin_base(entry),
                    fullname = Sync.metaField(meta, "fullname", 100), -- human-readable name for the panel
                    version = Sync.metaField(meta, "version"),
                }
                if own and entry ~= Sync.SELF_PLUGIN and is_file(p .. "/" .. Sync.PLUGIN_MARKER) then
                    local m = Sync.markerDecode(read_file(p .. "/" .. Sync.PLUGIN_MARKER, 4096))
                    item.managed = true
                    item.sha256 = m.sha256
                    item.version = item.version or m.version
                end
                if own then from_data[entry] = true
                elseif kind == "extra" then from_extra[entry] = true
                else from_install[entry] = true end
                local prev = inv[entry]
                -- the same name in two directories: if at least one copy is not
                -- ours, we treat the whole thing as manual (conflict, we leave it alone)
                if prev and not prev.managed then item.managed, item.sha256 = false, nil end
                inv[entry] = item
            end
        end
    end
    local builtin = self.BUILTIN_PLUGINS_DIR
    local same_dir = Sync.pathNorm(builtin, realpath) == root_real
    if not same_dir then scan(builtin, "builtin") end
    local okx, _loaded, extras = pcall(self.pluginLoadStatus, self)
    for _i, x in ipairs(okx and extras or {}) do scan(x, "extra") end
    scan(root, "data")
    for entry, item in pairs(inv) do
        item.origin = Sync.pluginOrigin(from_install[entry], from_data[entry], item.managed, same_dir, from_extra[entry])
        -- TASK-97: a manual plugin may be adopted (after confirmation) only when it lives EXCLUSIVELY in our
        -- data directory as a regular directory: not built-in (also when installation = data: Kindle/Kobo
        -- do not distinguish built-in from manual), not from extra_plugin_paths, not a symlink
        -- (after swapping a symlink the old copy would still load), not koligilo itself.
        local link = lfs.symlinkattributes and lfs.symlinkattributes(root .. "/" .. entry, "mode") == "link"
        item.adoptable = (not item.managed) and from_data[entry] == true and not from_install[entry]
            and not from_extra[entry] and not same_dir and not link and entry ~= Sync.SELF_PLUGIN
    end
    return inv
end

--- PluginLoader directories other than pluginRoot in which a plugin named dir lives
-- (built-in + extra_plugin_paths). Checked right before installation (TASK-66).
-- with_alias: also report a symlink to OUR directory (e.g. a symlink in /opt → pluginRoot);
-- it then returns the directory and true. PluginLoader counts entries by path, not by realpath,
-- so after pluginRoot is added such a plugin would load twice.
function Koligilo:pluginElsewhere(dir, with_alias)
    local realpath = ffiutil.realpath
    local root_real = Sync.pathNorm(self:pluginRoot(), realpath)
    local mine = Sync.pathNorm(self:pluginRoot() .. "/" .. dir, realpath)
    local dirs = {}
    if Sync.pathNorm(self.BUILTIN_PLUGINS_DIR, realpath) ~= root_real then dirs[1] = self.BUILTIN_PLUGINS_DIR end
    local okx, _loaded, extras = pcall(self.pluginLoadStatus, self)
    for _i, x in ipairs(okx and extras or {}) do dirs[#dirs + 1] = x end
    for _i, d in ipairs(dirs) do
        local p = d .. "/" .. dir
        if is_dir(p) then
            if Sync.pathNorm(p, realpath) ~= mine then return d end
            if with_alias then return d, true end
        end
    end
    return nil
end

--- What will start loading after pluginRoot is added to extra_plugin_paths (TASK-65).
-- Returns { load = {…}, dup_managed = {…}, dup_manual = {…} }; entry: { dir, version, managed, other }.
-- dup_* = the same name also lives in another PluginLoader directory (other) -- KOReader
-- would then load BOTH copies (two instances, shared modules from require).
function Koligilo:pluginRootPreview()
    local root = self:pluginRoot()
    local out = { load = {}, dup_managed = {}, dup_manual = {} }
    if not is_dir(root) then return out end
    local names = {}
    for entry in lfs.dir(root) do
        if entry:sub(1, 1) ~= "." and entry:match("%.koplugin$") and is_dir(root .. "/" .. entry) then
            names[#names + 1] = entry
        end
    end
    table.sort(names)
    for _i, entry in ipairs(names) do
        local p = root .. "/" .. entry
        local managed = entry ~= Sync.SELF_PLUGIN and is_file(p .. "/" .. Sync.PLUGIN_MARKER)
        local version = Sync.metaField(read_file(p .. "/_meta.lua", 65536), "version")
        if not version and managed then version = Sync.markerDecode(read_file(p .. "/" .. Sync.PLUGIN_MARKER, 4096)).version end
        local other, alias = self:pluginElsewhere(entry, true)
        local rec = { dir = entry, version = version, managed = managed, other = other, alias = alias }
        -- a symlink is not our copy: we remove neither it nor the directory it points to
        local list = not other and out.load or ((managed and not alias) and out.dup_managed or out.dup_manual)
        list[#list + 1] = rec
    end
    return out
end

local function preview_line(r)
    local who = r.managed and _("koligilo") or _("ręczna")
    return "• " .. plugin_base(r.dir) .. " " .. (r.version or "?") .. " (" .. who .. ")"
        .. (r.other and (" — " .. T(r.alias and _("dowiązanie do niej w %1") or _("druga kopia w %1"), r.other)) or "")
end

--- Repair with consent on the reader (TASK-65): adds pluginRoot to extra_plugin_paths
-- (does not remove existing paths), first showing which plugins will start
-- loading and in which versions. Managed duplicates (the name is also in another
-- directory KOReader reads from today) are removed from pluginRoot -- the copy the
-- reader uses now stays. Manual duplicates are left alone: it then refuses and says what to do.
function Koligilo:fixPluginPath()
    local okl, loaded = pcall(self.pluginLoadStatus, self)
    if not okl then
        logger.warn("koligilo: ścieżki wtyczek", loaded)
        return UIManager:show(InfoMessage:new{ text = _("Nie udało się odczytać ustawień ścieżek wtyczek KOReadera.") })
    end
    if loaded then
        return UIManager:show(InfoMessage:new{ text = _("KOReader już wczytuje wtyczki z katalogu koligilo. Nic nie trzeba zmieniać.") })
    end
    local grs = rawget(_G, "G_reader_settings")
    if not grs then return end
    local root = self:pluginRoot()
    local extra = self:extraPluginPaths()
    local shown_paths = type(extra) == "table" and table.concat(extra, ", ") or tostring(extra)
    local pv = self:pluginRootPreview()
    if #pv.dup_manual > 0 then
        local lines = { T(_("W katalogu %1 są wtyczki, które KOReader już wczytuje z innego katalogu (ręczna kopia albo dowiązanie):"), root), "" }
        for _i, r in ipairs(pv.dup_manual) do lines[#lines + 1] = preview_line(r) end
        lines[#lines + 1] = ""
        lines[#lines + 1] = _("Po dopisaniu katalogu KOReader wczytałby je dwa razy naraz. Usuń ręcznie drugą kopię albo dowiązanie (koligilo nie rusza plików poza swoim katalogiem) i spróbuj ponownie. Nic nie zostało zmienione.")
        return UIManager:show(InfoMessage:new{ text = table.concat(lines, "\n") })
    end
    local lines = {
        T(_("KOReader nie wczytuje wtyczek z katalogu %1, bo extra_plugin_paths = %2 (katalog danych jest dokładany tylko, gdy to ustawienie jest puste)."), root, shown_paths),
        "",
        _("Dopiszę ten katalog do extra_plugin_paths. Obecne ścieżki zostaną."),
    }
    if #pv.load > 0 then
        lines[#lines + 1] = ""
        lines[#lines + 1] = _("Po ponownym uruchomieniu KOReader zacznie wczytywać:")
        for _i, r in ipairs(pv.load) do lines[#lines + 1] = preview_line(r) end
    end
    if #pv.dup_managed > 0 then
        lines[#lines + 1] = ""
        lines[#lines + 1] = _("Te wtyczki koligilo mają już kopię w katalogu, z którego KOReader czyta dziś — usunę je z katalogu koligilo, żeby nie wczytały się dwa razy:")
        for _i, r in ipairs(pv.dup_managed) do lines[#lines + 1] = preview_line(r) end
    end
    local pending = self.settings:readSetting("plugin_pending_dirs")
    if type(pending) == "table" and #pending > 0 then
        lines[#lines + 1] = ""
        lines[#lines + 1] = T(_("Czekają jeszcze zmiany wtyczek z panelu: %1. Zalecane: wybierz „Nie teraz”, potem „Synchronizuj teraz” i zatwierdź zmiany, żeby te wtyczki były w docelowych wersjach, zanim KOReader zacznie je wczytywać."),
            table.concat(pending, ", "))
    end
    lines[#lines + 1] = ""
    lines[#lines + 1] = _("Wtyczki to programy z pełnym dostępem do czytnika.")
    UIManager:show(ConfirmBox:new{
        text = table.concat(lines, "\n"),
        ok_text = #pv.dup_managed > 0 and _("Usuń duplikaty i dopisz") or _("Dopisz katalog"),
        cancel_text = _("Nie teraz"),
        ok_callback = function()
            local results, failures = {}, {}
            for _i, r in ipairs(pv.dup_managed) do
                local okc, ok, err = pcall(self.applyPluginOp, self, "remove", { dir = r.dir })
                if not okc then ok, err = nil, tostring(ok) end
                results[#results + 1] = { dir = r.dir, action = "remove", status = ok and "ok" or "error", error = not ok and tostring(err) or nil }
                if not ok then failures[#failures + 1] = r.dir .. ": " .. tostring(err) end
            end
            self:addPluginResults(results)
            if #failures > 0 then
                return UIManager:show(InfoMessage:new{ text = _("Nie udało się usunąć duplikatów, więc ścieżek nie zmieniłem:") .. "\n" .. table.concat(failures, "\n") })
            end
            local new_paths = Sync.addPluginPath(self:extraPluginPaths(), root, ffiutil.realpath)
            grs:saveSetting("extra_plugin_paths", new_paths)
            grs:flush()
            logger.warn("koligilo: extra_plugin_paths →", table.concat(new_paths, ", "))
            self:askRestart(T(_("Dopisano %1 do ścieżek wtyczek KOReadera. KOReader musi się uruchomić ponownie, aby wczytać wtyczki koligilo."), root))
        end,
    })
end

local function inventory_list(inv)
    local out = {}
    for _k, v in pairs(inv) do
        out[#out + 1] = { dir = v.dir, name = v.name, fullname = v.fullname, version = v.version, managed = v.managed, sha256 = v.sha256, origin = v.origin }
    end
    table.sort(out, function(a, b) return a.dir < b.dir end)
    return out
end

-- Downloads a ZIP into memory (size limit); returns the content or nil, error.
local function download(url, token, limit, accept)
    limit = limit or PLUGIN_MAX_ZIP
    local chunks, size = {}, 0
    local sink = function(chunk)
        if chunk == nil then return 1 end
        size = size + #chunk
        if size > limit then return nil, _("za duży plik") end
        chunks[#chunks + 1] = chunk
        return 1
    end
    socketutil:set_timeout(socketutil.FILE_BLOCK_TIMEOUT, socketutil.FILE_TOTAL_TIMEOUT)
    local code, headers, status = socket.skip(1, http.request{
        url = url, method = "GET", sink = sink,
        headers = { ["Authorization"] = "Bearer " .. token, ["Accept"] = accept or "application/zip" },
    })
    socketutil:reset_timeout()
    if headers == nil then return nil, T(_("brak połączenia (%1)"), tostring(status or code)) end
    if code ~= 200 then
        if code == 403 then return nil, _("serwer odmówił (brak zgody albo plik nieprzypisany)") end
        return nil, T(_("serwer odpowiedział błędem HTTP %1"), code)
    end
    return table.concat(chunks)
end

-- Unpacks a ZIP into dest; every entry name checked (Sync.pluginEntryOK),
-- only files and directories (no links), limits as on the server.
-- opts (optional, dictionaries): max_unpacked, max_files, entry_ok(dir, path), skip(path) --
-- an entry for which skip returns true is skipped (not counted toward limits and not unpacked).
local function extract(Archiver, zip_path, dir, dest, opts)
    opts = opts or {}
    local max_unpacked, max_files = opts.max_unpacked or PLUGIN_MAX_UNPACKED, opts.max_files or PLUGIN_MAX_FILES
    local entry_ok = opts.entry_ok or Sync.pluginEntryOK
    local arc = Archiver.Reader:new()
    if not arc:open(zip_path) then return nil, T(_("nieczytelny ZIP (%1)"), tostring(arc.err)) end
    local entries, total = {}, 0
    for e in arc:iterate() do
        if not entry_ok(dir, e.path) then
            arc:close()
            return nil, T(_("niedozwolona ścieżka w ZIP-ie: %1"), e.path)
        end
        if e.mode ~= "file" and e.mode ~= "directory" then
            arc:close()
            return nil, T(_("niedozwolony typ wpisu w ZIP-ie (%1): %2"), e.mode, e.path)
        end
        if not (opts.skip and opts.skip(e.path)) then
            total = total + (tonumber(e.size) or 0)
            entries[#entries + 1] = { path = e.path, mode = e.mode }
            if total > max_unpacked or #entries > max_files then
                arc:close()
                return nil, _("ZIP po rozpakowaniu jest za duży")
            end
        end
    end
    if arc.err then
        arc:close()
        return nil, T(_("uszkodzony ZIP (%1)"), tostring(arc.err))
    end
    util.makePath(dest)
    local written = 0 -- TASK-70: we count the limit also from bytes actually written (the size in the ZIP header can be understated)
    for _i, e in ipairs(entries) do
        local rel = e.path:gsub("/$", ""):sub(#dir + 2)
        if rel ~= "" then
            local out = dest .. "/" .. rel
            if e.mode == "directory" then
                util.makePath(out)
            else
                util.makePath(out:match("^(.*)/[^/]*$"))
                if not arc:extractToPath(e.path, out) then
                    local err = arc.err
                    arc:close()
                    return nil, T(_("nie udało się rozpakować %1 (%2)"), e.path, tostring(err))
                end
                written = written + (tonumber(lfs.attributes(out, "size")) or 0)
                if written > max_unpacked then
                    arc:close()
                    return nil, _("ZIP po rozpakowaniu jest za duży")
                end
            end
        end
    end
    arc:close()
    return true
end

-- A single plan operation. Returns true or nil, message. Touches nothing
-- of a directory without the .koligilo marker nor koligilo.koplugin.
function Koligilo:applyPluginOp(action, p, Archiver)
    local root = self:pluginRoot()
    local dir = p.dir
    if not Sync.pluginDirOK(dir) then return nil, _("niedozwolona nazwa katalogu") end
    local target = root .. "/" .. dir
    local marker = target .. "/" .. Sync.PLUGIN_MARKER
    local base = plugin_base(dir)
    local new = root .. "/.koligilo-new-" .. base
    local old = root .. "/.koligilo-old-" .. base
    local zip = root .. "/.koligilo-dl-" .. base .. ".zip"

    -- we check the on-disk state once more right before the change
    if action == "remove" or action == "update" then
        if not is_dir(target) or not is_file(marker) then
            return nil, _("katalog nie ma znacznika .koligilo — nie ruszam wtyczki zainstalowanej ręcznie")
        end
    elseif action == "adopt" then
        -- TASK-97: only a regular directory in our data directory that no one else sees
        -- (the same check as in the plan, because time may have passed since the inventory)
        local lmode = lfs.symlinkattributes and lfs.symlinkattributes(target, "mode")
        if not is_dir(target) or lmode == "link" or dir == Sync.SELF_PLUGIN then
            return nil, _("tej wtyczki nie da się przejąć (to nie zwykły katalog w katalogu danych) — koligilo jej nie nadpisze")
        end
        if is_file(marker) and Sync.markerDecode(read_file(marker, 4096)).sha256 == p.sha256 then return true end
        local other = self:pluginElsewhere(dir)
        if other then
            return nil, T(_("na czytniku jest już ręcznie zainstalowana wtyczka o tej nazwie (w %1) — koligilo jej nie nadpisze"), other)
        end
    elseif lfs.attributes(target, "mode") ~= nil then
        -- TASK-66: "ręcznie zainstalowana" only for a directory WITHOUT a marker. A directory with
        -- a marker is ours (e.g. installed in a previous pass while the plan was computed
        -- from an older inventory): same version = nothing to do, different = swap as in an update.
        if not is_dir(target) or not is_file(marker) or dir == Sync.SELF_PLUGIN then
            return nil, _("na czytniku jest już ręcznie zainstalowana wtyczka o tej nazwie — koligilo jej nie nadpisze")
        end
        if Sync.markerDecode(read_file(marker, 4096)).sha256 == p.sha256 then return true end
    end
    if action == "install" then
        -- TASK-65/66: a second copy of the same name in another PluginLoader directory (built-in,
        -- extra_plugin_paths) would load TOGETHER with the first -- we do not install, we write nothing
        local other = self:pluginElsewhere(dir)
        if other then
            return nil, T(_("na czytniku jest już ręcznie zainstalowana wtyczka o tej nazwie (w %1) — koligilo jej nie nadpisze"), other)
        end
    end

    if action == "remove" then
        purge(old)
        local ok, err = os.rename(target, old)
        if not ok then return nil, T(_("nie udało się usunąć (%1)"), tostring(err)) end
        purge(old)
        return true
    end

    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    local body, derr = download(server .. p.url, token)
    if not body then return nil, derr end
    local got = require("ffi/sha2").sha256(body):lower()
    if got ~= p.sha256 then
        -- nothing was written: the old version untouched
        return nil, T(_("zła suma sha256 pobranego pliku (%1…) — instalacja przerwana"), got:sub(1, 12))
    end

    util.makePath(root)
    purge(new)
    purge(zip)
    local function cleanup() purge(new); purge(zip) end
    local ok, err = write_file(zip, body)
    body = nil -- luacheck: ignore
    if not ok then cleanup(); return nil, T(_("nie udało się zapisać pliku (%1)"), tostring(err)) end
    ok, err = extract(Archiver, zip, dir, new)
    if not ok then cleanup(); return nil, err end
    if not is_file(new .. "/main.lua") or not is_file(new .. "/_meta.lua") then
        cleanup()
        return nil, _("w ZIP-ie brakuje main.lua albo _meta.lua")
    end
    local meta = read_file(new .. "/_meta.lua", 65536)
    ok, err = write_file(new .. "/" .. Sync.PLUGIN_MARKER, Sync.markerEncode{
        sha256 = p.sha256, name = Sync.metaField(meta, "name") or p.name,
        version = Sync.metaField(meta, "version") or p.version,
    })
    if not ok then cleanup(); return nil, T(_("nie udało się zapisać znacznika (%1)"), tostring(err)) end
    purge(zip)

    -- atomic swap keeping a copy of the previous version
    purge(old)
    local had_old = is_dir(target)
    if had_old then
        ok, err = os.rename(target, old)
        if not ok then cleanup(); return nil, T(_("nie udało się odsunąć starej wersji (%1)"), tostring(err)) end
    end
    ok, err = os.rename(new, target)
    if not ok then
        if had_old then os.rename(old, target) end -- rollback
        cleanup()
        return nil, T(_("nie udało się podmienić katalogu (%1)"), tostring(err))
    end
    if had_old then
        if action == "adopt" and not is_file(old .. "/" .. Sync.PLUGIN_MARKER) then
            -- the previous, manual copy stays as the only backup (name without .koplugin, so
            -- KOReader does not load it); an older backup of this plugin is replaced
            local keep = root .. "/.koligilo-manual-" .. base
            purge(keep)
            if not os.rename(old, keep) then purge(old) end
        else
            purge(old)
        end
    end
    return true
end

--- Cleanup of one plugin's working directories (after an exception in applyPluginOp).
-- Never touches the *.koplugin directory itself.
function Koligilo:cleanupPluginWork(dir)
    if type(dir) ~= "string" or not Sync.pluginDirOK(dir) then return end
    local root, base = self:pluginRoot(), plugin_base(dir)
    purge(root .. "/.koligilo-new-" .. base)
    purge(root .. "/.koligilo-dl-" .. base .. ".zip")
end

---------------------------------------------------------------- sending a plugin to the server (TASK-13)
-- Plugins from outside the gallery (kopad, keyreader…) have to be taken from somewhere when the code
-- disappeared from the copy in dotfiles. The reader packs the directory into a ZIP and sends it
-- to the server; there it lands with the source "device" and requires admin acceptance
-- in the panel before it can be assigned to other readers (PC-004).

--- Directory names in the user's data directory that may be sent:
-- without built-ins (they are not in this directory) and without koligilo.koplugin
-- (Sync.pluginDirOK rejects both -- one for lacking the suffix, the other
-- directly by name).
function Koligilo:sendableInventory()
    local root = self:pluginRoot()
    local out = {}
    if not is_dir(root) then return out end
    for entry in lfs.dir(root) do
        if entry:sub(1, 1) ~= "." and entry:match("%.koplugin$") and Sync.pluginDirOK(entry)
            and is_dir(root .. "/" .. entry) then
            out[#out + 1] = entry
        end
    end
    table.sort(out)
    return out
end

--- List of relative file paths to pack from plugin directory `dir`
-- (recursively), skipping symlinks and the .koligilo marker
-- (Sync.pluginPackEntryOK -- pure logic, tested in tests/sync_test.lua).
function Koligilo:pluginPackList(dir)
    local base = self:pluginRoot() .. "/" .. dir
    local files = {}
    local function walk(rel)
        local abs = rel ~= "" and (base .. "/" .. rel) or base
        for entry in lfs.dir(abs) do
            if entry ~= "." and entry ~= ".." then
                local erel = rel ~= "" and (rel .. "/" .. entry) or entry
                local mode = lfs.attributes(abs .. "/" .. entry, "mode")
                if Sync.pluginPackEntryOK(erel, mode) then
                    if mode == "directory" then walk(erel) else files[#files + 1] = erel end
                end
            end
        end
    end
    walk("")
    table.sort(files)
    return files
end

--- Packs plugin directory `dir` into an in-memory ZIP (Archiver.Writer).
-- Returns the ZIP content or nil, message.
function Koligilo:packPlugin(Archiver, dir)
    local files = self:pluginPackList(dir)
    if #files == 0 then return nil, _("pusty katalog wtyczki") end
    local base = self:pluginRoot() .. "/" .. dir
    local zip_path = self:pluginRoot() .. "/.koligilo-send-" .. plugin_base(dir) .. ".zip"
    purge(zip_path)
    local wr = Archiver.Writer:new()
    if not wr:open(zip_path, "zip") then
        return nil, T(_("nie udało się utworzyć ZIP-a (%1)"), tostring(wr.err))
    end
    local ok, ferr = true, nil
    for _i, rel in ipairs(files) do
        local content = read_file(base .. "/" .. rel)
        if not content then ok, ferr = false, rel; break end
        if not wr:addFileFromMemory(dir .. "/" .. rel, content) then ok, ferr = false, wr.err; break end
    end
    wr:close()
    if not ok then
        purge(zip_path)
        return nil, T(_("nie udało się spakować %1"), tostring(ferr))
    end
    local body = read_file(zip_path)
    purge(zip_path)
    if not body then return nil, _("nie udało się odczytać spakowanego pliku") end
    return body
end

-- Sends a raw ZIP in the request body (not multipart) -- POST /api/v1/plugins.
local function upload_zip(url, token, body, ctype)
    local sink = {}
    socketutil:set_timeout(socketutil.FILE_BLOCK_TIMEOUT, socketutil.FILE_TOTAL_TIMEOUT)
    local code, headers, status = socket.skip(1, http.request{
        url = url, method = "POST", source = ltn12.source.string(body), sink = ltn12.sink.table(sink),
        headers = {
            ["Authorization"] = "Bearer " .. token, ["Content-Type"] = ctype or "application/zip",
            ["Content-Length"] = tostring(#body), ["Accept"] = "application/json",
        },
    })
    socketutil:reset_timeout()
    if headers == nil then return nil, nil, tostring(status or code) end
    local ok, data = pcall(JSON.decode, table.concat(sink))
    if not ok or type(data) ~= "table" then data = nil end
    return code, data
end

--- Packs and sends plugin `dir` to the server, after user confirmation.
function Koligilo:sendPluginToServer(dir)
    local has_archiver, Archiver = pcall(require, "ffi/archiver")
    if not has_archiver then
        UIManager:show(InfoMessage:new{ text = _("Ten czytnik nie potrafi pakować ZIP-ów (brak ffi/archiver).") })
        return
    end
    local msg = InfoMessage:new{ text = _("Pakuję i wysyłam…") }
    UIManager:show(msg)
    UIManager:forceRePaint()
    local packed_ok, body, perr = pcall(self.packPlugin, self, Archiver, dir)
    if not packed_ok then body, perr = nil, tostring(body) end
    if not body then
        UIManager:close(msg)
        UIManager:show(InfoMessage:new{ text = T(_("Nie udało się spakować wtyczki: %1"), perr) })
        return
    end
    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    local code, data, neterr = upload_zip(server .. "/api/v1/plugins", token, body)
    UIManager:close(msg)
    if code == 200 and data and data.plugin then
        UIManager:show(InfoMessage:new{ text = _("Wysłano. Zaakceptuj w panelu koligilo, zanim trafi na inne czytniki.") })
    else
        UIManager:show(InfoMessage:new{ text = T(_("Nie udało się wysłać wtyczki: %1"), error_text(code, data, neterr)) })
    end
end

function Koligilo:confirmSendPlugin(dir)
    UIManager:show(ConfirmBox:new{
        text = T(_("Wysłać wtyczkę „%1” na serwer koligilo?\n\nBędzie widoczna w panelu ze źródłem „urządzenie” i będzie wymagać akceptacji administratora, zanim będzie można zainstalować ją na innych czytnikach."), plugin_base(dir)),
        ok_text = _("Wyślij"),
        ok_callback = function() self:sendPluginToServer(dir) end,
    })
end

--- Items of the "Wyślij wtyczkę na serwer" submenu.
function Koligilo:sendPluginMenu()
    local dirs = self:sendableInventory()
    if #dirs == 0 then
        return { { text = _("Brak wtyczek do wysłania w katalogu danych"), enabled_func = function() return false end } }
    end
    local items = {}
    for _i, dir in ipairs(dirs) do
        items[#items + 1] = {
            text = plugin_base(dir),
            keep_menu_open = true,
            callback = function() self:confirmSendPlugin(dir) end,
        }
    end
    return items
end

local function plugin_label(p, with_old)
    local name = p.name and p.name ~= "" and p.name or plugin_base(p.dir)
    local v = p.version and p.version ~= "" and p.version or "?"
    if with_old then
        v = (p.old_version and p.old_version ~= "" and p.old_version or "?") .. " → " .. v
    end
    return T("  • %1 %2 (%3)", name, v, p.dir)
end

local function plan_text(plan, root_unloaded)
    local lines = { _("koligilo chce zmienić wtyczki na tym czytniku:") }
    local sections = {
        { "install", _("Zainstalować:") }, { "update", _("Zaktualizować:") },
        { "adopt", _("Przejąć ręcznie zainstalowane (zastąpić wersją z koligilo; dotychczasowa kopia zostaje w .koligilo-manual-…):") },
        { "remove", _("Usunąć:") },
    }
    for _i, s in ipairs(sections) do
        if #plan[s[1]] > 0 then
            lines[#lines + 1] = ""
            lines[#lines + 1] = s[2]
            for _j, p in ipairs(plan[s[1]]) do lines[#lines + 1] = plugin_label(p, s[1] == "update" or s[1] == "adopt") end
        end
    end
    lines[#lines + 1] = ""
    lines[#lines + 1] = _("Wtyczki to programy z pełnym dostępem do czytnika. Zgódź się tylko, jeśli to Ty przypisałeś je w panelu koligilo.")
    if root_unloaded then
        lines[#lines + 1] = ""
        lines[#lines + 1] = T(_("Uwaga: KOReader nie wczytuje katalogu %1 (ustawienie extra_plugin_paths go pomija). Wtyczki zostaną tam zainstalowane, ale zadziałają dopiero po dopisaniu katalogu: menu koligilo → „Uwaga: wtyczki koligilo nie są wczytywane…”."), root_unloaded)
    end
    return table.concat(lines, "\n")
end

function Koligilo:addPluginResults(list)
    if #list == 0 then return end
    local pending = self.settings:readSetting("plugin_results") or {}
    for _i, r in ipairs(list) do
        if #pending >= 200 then break end
        pending[#pending + 1] = r
    end
    self.settings:saveSetting("plugin_results", pending)
    self.settings:flush()
end

--- Plugin stage after settings sync. Returns true if it showed a window
-- (it then asks for a restart itself, also for changed settings).
function Koligilo:handlePlugins(target, inventory, silent, changed)
    local plan = Sync.pluginPlan(target, inventory)
    local errs = {}
    for _i, p in ipairs(plan.conflict) do
        errs[#errs + 1] = { dir = p.dir, sha256 = p.sha256, action = "install", status = "error", error = p.error }
    end
    for _i, p in ipairs(plan.invalid) do
        errs[#errs + 1] = { dir = p.dir, sha256 = p.sha256, action = "install", status = "error", error = p.error }
    end
    -- TASK-97: adoption of a manual plugin waits for consent on the reader; "pending" replaces in the panel
    -- the old error "ręcznie zainstalowana" (the newer result wins per directory). A server older than 0.13.2
    -- does not know the status and will show it as an error with the same text.
    for _i, p in ipairs(plan.adopt) do
        errs[#errs + 1] = { dir = p.dir, sha256 = p.sha256, action = "adopt", status = "pending",
            error = "ręczna wtyczka czeka na zgodę na przejęcie przez koligilo (na czytniku)" }
    end
    self:addPluginResults(errs)
    -- what is waiting for change (for the path-repair window, TASK-65: target state first)
    local pending = {}
    for _i, k in ipairs({ "install", "update", "adopt" }) do
        for _j, p in ipairs(plan[k]) do pending[#pending + 1] = p.dir end
    end
    self.settings:saveSetting("plugin_pending_dirs", #pending > 0 and pending or nil)
    self.settings:flush()
    if Sync.pluginPlanEmpty(plan) or plugin_dialog_open then return false end

    local key = Sync.pluginPlanKey(plan)
    -- a rejected plan does not return in the background on every Wi-Fi; manual sync asks again
    if silent and key == self.settings:readSetting("plugin_rejected_key") then return false end

    local has_archiver, Archiver = pcall(require, "ffi/archiver")
    if not has_archiver then
        logger.warn("koligilo: brak ffi/archiver", Archiver)
        self:addPluginResults(Sync.pluginResults(plan, "error", "KOReader bez modułu ffi/archiver (potrzebny v2025.08 lub nowszy)"))
        if not silent then
            UIManager:show(InfoMessage:new{ text = _("Ta wersja KOReadera nie umie rozpakować wtyczek (brak modułu ffi/archiver). Zaktualizuj KOReadera do wersji 2025.08 lub nowszej. Nic nie zostało zmienione.") })
        end
        return false
    end

    local function restart_or_done(text)
        if changed > 0 then
            text = text .. "\n\n" .. T(_("Pobrano też %1 zmienionych ustawień."), changed)
        end
        self:askRestart(text)
    end

    plugin_dialog_open = true
    UIManager:show(ConfirmBox:new{
        text = plan_text(plan, (function()
            local okl, loaded = pcall(self.pluginLoadStatus, self)
            if okl and loaded == false then return self:pluginRoot() end
        end)()),
        ok_text = _("Zmień wtyczki"),
        cancel_text = _("Nie teraz"),
        ok_callback = function()
            plugin_dialog_open = false
            self.settings:delSetting("plugin_rejected_key")
            NetworkMgr:runWhenOnline(function()
                local msg = InfoMessage:new{ text = _("Instaluję wtyczki…") }
                UIManager:show(msg)
                UIManager:forceRePaint()
                local results, n_ok, failures = {}, 0, {}
                for _i, action in ipairs({ "remove", "update", "adopt", "install" }) do
                    for _j, p in ipairs(plan[action]) do
                        local okc, ok, err = pcall(self.applyPluginOp, self, action, p, Archiver)
                        if not okc then
                            ok, err = nil, tostring(ok)
                            self:cleanupPluginWork(p.dir) -- an exception midway: no working directories left (TASK-66)
                        end
                        local r = { dir = p.dir, sha256 = p.sha256, action = action, status = ok and "ok" or "error" }
                        if ok then
                            n_ok = n_ok + 1
                        else
                            r.error = tostring(err)
                            failures[#failures + 1] = p.dir .. ": " .. r.error
                            logger.warn("koligilo: wtyczka", action, p.dir, err)
                        end
                        results[#results + 1] = r
                    end
                end
                UIManager:close(msg)
                self:addPluginResults(results)
                local text = T(_("Zmieniono wtyczki: %1."), n_ok)
                if #failures > 0 then
                    text = text .. "\n\n" .. _("Nie udało się:") .. "\n" .. table.concat(failures, "\n")
                end
                if n_ok > 0 or changed > 0 then
                    restart_or_done(text .. "\n\n" .. _("KOReader musi się uruchomić ponownie, aby wczytać wtyczki."))
                else
                    UIManager:show(InfoMessage:new{ text = text })
                end
            end)
        end,
        cancel_callback = function()
            plugin_dialog_open = false
            self.settings:saveSetting("plugin_rejected_key", key)
            self:addPluginResults(Sync.pluginResults(plan, "rejected"))
            if changed > 0 then
                self:askRestart(T(_("koligilo pobrał %1 zmienionych ustawień z innych urządzeń. KOReader musi się uruchomić ponownie, aby je zastosować."), changed))
            end
        end,
    })
    return true
end

---------------------------------------------------------------- self-update (TASK-39, PC-019)
-- koligilo.koplugin replaces itself, but only: (1) with consent from the reader menu,
-- (2) after confirmation in a window with version numbers, (3) to a HIGHER version, (4) from a zip
-- with the sha256 given by an authenticated server. The ordinary plugin installer
-- (applyPluginOp) STILL NEVER touches koligilo.koplugin -- this is a separate, narrower path.

--- Cleanup after the previous update: the old version lay in .koligilo-old-koligilo
-- (name without the .koplugin ending, so KOReader does not load it), in case
-- the new one did not start. Since init is running right now, the new version loaded.
function Koligilo:cleanupSelfUpdate()
    if restart_pending or not self.selfParent then return end
    local old = self.selfParent .. "/.koligilo-old-koligilo"
    if is_dir(old) then purge(old) end
end

--- Downloads, checks and swaps the plugin directory. Returns true or nil, message.
-- The old version stays untouched if anything along the way does not match.
function Koligilo:applySelfUpdate(info, Archiver)
    local parent, current = self.selfParent, self.selfVersion
    if not parent or not current then
        return nil, _("nie wiem, gdzie jest zainstalowane koligilo ani w jakiej wersji — zaktualizuj ręcznie")
    end
    if not Sync.versionNewer(info.version, current) then return nil, _("to nie jest nowsza wersja") end
    local dir = "koligilo.koplugin"
    local target = parent .. "/" .. dir
    local new = parent .. "/.koligilo-new-koligilo"
    local old = parent .. "/.koligilo-old-koligilo"
    local zip = parent .. "/.koligilo-dl-koligilo.zip"
    if not is_file(target .. "/main.lua") then return nil, _("nie widzę katalogu pluginu na dysku") end

    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    local body, derr = download(server .. info.url, token, Sync.SELF_MAX_ZIP)
    if not body then return nil, derr end
    local got = require("ffi/sha2").sha256(body):lower()
    if got ~= info.sha256 then
        return nil, T(_("zła suma sha256 pobranego pliku (%1…) — aktualizacja przerwana"), got:sub(1, 12))
    end

    local function cleanup() purge(new); purge(zip) end
    purge(new); purge(zip)
    local ok, err = write_file(zip, body)
    body = nil -- luacheck: ignore
    if not ok then cleanup(); return nil, T(_("nie udało się zapisać pliku (%1)"), tostring(err)) end
    ok, err = extract(Archiver, zip, dir, new)
    if not ok then cleanup(); return nil, err end
    for _i, f in ipairs({ "main.lua", "_meta.lua", "sync.lua" }) do
        if not is_file(new .. "/" .. f) then cleanup(); return nil, T(_("w ZIP-ie brakuje %1"), f) end
        -- loadfile only compiles the file (runs nothing); a broken plugin
        -- would leave the reader without koligilo, so we prefer to refuse before the swap
        local chunk, cerr = loadfile(new .. "/" .. f)
        if not chunk then cleanup(); return nil, T(_("błąd składni w %1: %2"), f, tostring(cerr)) end
    end
    if Sync.metaField(read_file(new .. "/_meta.lua", 65536), "version") ~= info.version then
        cleanup()
        return nil, _("wersja w pobranym pluginie nie zgadza się z zapowiedzianą")
    end
    purge(zip)

    purge(old)
    ok, err = os.rename(target, old)
    if not ok then cleanup(); return nil, T(_("nie udało się odsunąć starej wersji (%1)"), tostring(err)) end
    ok, err = os.rename(new, target)
    if not ok then
        os.rename(old, target) -- rollback
        cleanup()
        return nil, T(_("nie udało się podmienić katalogu (%1)"), tostring(err))
    end
    return true
end

--- Self-update stage after sync. Returns true if it showed a window
-- (it then takes care of the restart itself, also for changed settings).
function Koligilo:handleSelfUpdate(raw, silent, changed)
    local info, why = Sync.selfUpdateInfo(raw, self.selfVersion, self:isBetaChannel())
    if not info then
        if why then logger.warn("koligilo: wskazanie aktualizacji pluginu odrzucone:", why) end
        return false
    end
    if plugin_dialog_open or restart_pending then return false end
    -- we do not ask a second time about a rejected version in the background; manual sync asks again
    if silent and info.version == self.settings:readSetting("self_update_rejected") then return false end

    local has_archiver, Archiver = pcall(require, "ffi/archiver")
    if not has_archiver then
        logger.warn("koligilo: brak ffi/archiver", Archiver)
        if not silent then
            UIManager:show(InfoMessage:new{ text = _("Ta wersja KOReadera nie umie rozpakować aktualizacji (brak modułu ffi/archiver). Zaktualizuj KOReadera do wersji 2025.08 lub nowszej.") })
        end
        return false
    end

    plugin_dialog_open = true
    local beta_note = (Sync.versionParse(info.version) or {})[4] ~= 0 and ("\n\n" .. _("To wersja beta (testowa): może mieć błędy.")) or ""
    UIManager:show(ConfirmBox:new{
        text = T(_("Jest nowa wersja koligilo: %1 → %2.\n\nAktualizacja zastąpi program koligilo na tym czytniku plikiem pobranym z Twojego serwera (%3) i sprawdzonym sumą sha256. Ustawienia i parowanie zostają. Po instalacji KOReader musi się uruchomić ponownie.\n\nTo program z pełnym dostępem do czytnika — zgódź się tylko, jeśli sam wypuściłeś tę wersję."),
            self.selfVersion or "?", info.version, self.settings:readSetting("server") or "?") .. beta_note,
        ok_text = _("Aktualizuj"),
        cancel_text = _("Nie teraz"),
        ok_callback = function()
            plugin_dialog_open = false
            self.settings:delSetting("self_update_rejected")
            NetworkMgr:runWhenOnline(function()
                local msg = InfoMessage:new{ text = _("Aktualizuję koligilo…") }
                UIManager:show(msg)
                UIManager:forceRePaint()
                local okc, ok, err = pcall(self.applySelfUpdate, self, info, Archiver)
                if not okc then ok, err = nil, tostring(ok) end
                UIManager:close(msg)
                if ok then
                    restart_pending = true
                    local text = T(_("koligilo zaktualizowane do wersji %1. KOReader musi się uruchomić ponownie, aby ją wczytać."), info.version)
                    if changed > 0 then text = text .. "\n\n" .. T(_("Pobrano też %1 zmienionych ustawień."), changed) end
                    self:askRestart(text)
                else
                    logger.warn("koligilo: samoaktualizacja", err)
                    UIManager:show(InfoMessage:new{ text = T(_("Nie udało się zaktualizować koligilo — zostaje obecna wersja.\n\n%1"), tostring(err)) })
                end
            end)
        end,
        cancel_callback = function()
            plugin_dialog_open = false
            self.settings:saveSetting("self_update_rejected", info.version)
            self.settings:flush()
            if changed > 0 then
                self:askRestart(T(_("koligilo pobrał %1 zmienionych ustawień z innych urządzeń. KOReader musi się uruchomić ponownie, aby je zastosować."), changed))
            end
        end,
    })
    return true
end

---------------------------------------------------------------- fonts (TASK-36, PC-018)
-- The fonts/koligilo directory in KOReader's data (KOReader scans fonts/ recursively).
-- We touch only files from the .koligilo-fonts manifest.

function Koligilo:fontRoot() return DataStorage:getDataDir() .. "/fonts" end
function Koligilo:fontDir() return DataStorage:getDataDir() .. "/" .. Sync.FONT_DIR end

--- Manifest (file → sha256) and what actually lies in the directory (file → size).
function Koligilo:fontState()
    local dir = self:fontDir()
    local managed = Sync.fontManifestDecode(read_file(dir .. "/" .. Sync.FONT_MANIFEST, 1048576))
    local present = {}
    if is_dir(dir) then
        for entry in lfs.dir(dir) do
            if entry:sub(1, 1) ~= "." and Sync.fontNameOK(entry) and is_file(dir .. "/" .. entry) then
                present[entry] = lfs.attributes(dir .. "/" .. entry, "size")
            end
        end
    end
    return managed, present
end

--- Inventory for the server: managed files that really lie on disk.
function Koligilo:fontInventory()
    local managed, present = self:fontState()
    local list = {}
    for file, sha in pairs(managed) do
        if present[file] then list[#list + 1] = { file = file, sha256 = sha } end
    end
    table.sort(list, function(a, b) return a.file < b.file end)
    return list
end

function Koligilo:saveFontManifest(managed)
    local dir = self:fontDir()
    util.makePath(dir)
    return write_file_swap(dir .. "/" .. Sync.FONT_MANIFEST, Sync.fontManifestEncode(managed))
end

-- A single plan operation. Returns true or nil, message; the caller saves the manifest.
function Koligilo:applyFontOp(action, f, managed)
    local dir = self:fontDir()
    if not Sync.fontNameOK(f.file) then return nil, _("niedozwolona nazwa pliku") end
    local target = dir .. "/" .. f.file
    if action == "remove" then
        if managed[f.file] == nil then return nil, _("pliku nie ma w manifeście koligilo — nie ruszam czcionki dodanej ręcznie") end
        if is_file(target) then
            local ok, err = os.remove(target)
            if not ok then return nil, T(_("nie udało się usunąć (%1)"), tostring(err)) end
        end
        managed[f.file] = nil
        return true
    end
    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    local body, derr = download(server .. f.url, token, Sync.FONT_MAX_SIZE, "application/octet-stream")
    if not body then return nil, derr end
    local got = require("ffi/sha2").sha256(body):lower()
    if got ~= f.sha256 then
        return nil, T(_("zła suma sha256 pobranego pliku (%1…) — instalacja przerwana"), got:sub(1, 12))
    end
    if not Sync.fontMagicOK(f.file, body:sub(1, 4)) then return nil, _("to nie jest plik czcionki") end
    util.makePath(dir)
    local tmp = dir .. "/." .. f.file .. ".new"
    local ok, err = write_file(tmp, body)
    body = nil -- luacheck: ignore
    if not ok then purge(tmp); return nil, T(_("nie udało się zapisać pliku (%1)"), tostring(err)) end
    if action == "update" then os.remove(target) end -- rename onto an existing file does not always work (FAT/Android)
    ok, err = os.rename(tmp, target)
    if not ok then purge(tmp); return nil, T(_("nie udało się zapisać czcionki (%1)"), tostring(err)) end
    managed[f.file] = f.sha256
    return true
end

--- Font stage after settings sync. No asking (consent is in the menu).
-- Returns { n = how many changed, failures = { … }, deferred = how many wait for next time }.
function Koligilo:handleFonts(target)
    local managed, present = self:fontState()
    local plan = Sync.fontPlan(target, managed, present)
    for _i, p in ipairs(plan.conflict) do logger.warn("koligilo: czcionka", p.file, p.error) end
    for _i, p in ipairs(plan.invalid) do logger.warn("koligilo: czcionka", p.file, p.error) end
    local res = { n = 0, failures = {}, deferred = #plan.deferred }
    if Sync.fontPlanEmpty(plan) then return res end
    for _i, action in ipairs({ "remove", "update", "install" }) do
        for _j, f in ipairs(plan[action]) do
            local okc, ok, err = pcall(self.applyFontOp, self, action, f, managed)
            if not okc then ok, err = nil, tostring(ok) end
            if ok then
                res.n = res.n + 1
                self:saveFontManifest(managed) -- right away: an interruption must not orphan a file (TASK-88)
            else
                res.failures[#res.failures + 1] = f.file .. ": " .. tostring(err)
                logger.warn("koligilo: czcionka", action, f.file, err)
            end
        end
    end
    local ok, err = self:saveFontManifest(managed)
    if not ok then
        res.failures[#res.failures + 1] = T(_("manifest: %1"), tostring(err))
        logger.warn("koligilo: manifest czcionek", err)
    end
    return res
end

---------------------------------------------------------------- sending a font to the server

--- Fonts lying directly in fonts/ (not ours, not from subdirectories) that may be sent.
function Koligilo:sendableFonts()
    local root = self:fontRoot()
    local out = {}
    if not is_dir(root) then return out end
    for entry in lfs.dir(root) do
        local p = root .. "/" .. entry
        local size = is_file(p) and lfs.attributes(p, "size") or 0
        if Sync.fontNameOK(entry) and size >= 12 and size <= Sync.FONT_MAX_SIZE then
            out[#out + 1] = { file = entry, size = size }
        end
    end
    table.sort(out, function(a, b) return a.file:lower() < b.file:lower() end)
    return out
end

function Koligilo:sendFontToServer(file)
    local msg = InfoMessage:new{ text = _("Wysyłam…") }
    UIManager:show(msg)
    UIManager:forceRePaint()
    local body = read_file(self:fontRoot() .. "/" .. file)
    if not body or not Sync.fontMagicOK(file, body:sub(1, 4)) then
        UIManager:close(msg)
        UIManager:show(InfoMessage:new{ text = _("To nie wygląda na plik czcionki — nie wysyłam.") })
        return
    end
    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    local code, data, neterr = upload_zip(server .. "/api/v1/fonts?file=" .. file:gsub("[^%w%.%-_]", function(c)
        return string.format("%%%02X", c:byte())
    end), token, body, "application/octet-stream")
    UIManager:close(msg)
    if code == 200 and data and data.font then
        UIManager:show(InfoMessage:new{ text = _("Wysłano. Zaakceptuj w panelu koligilo, zanim trafi na inne czytniki.") })
    else
        UIManager:show(InfoMessage:new{ text = T(_("Nie udało się wysłać czcionki: %1"), error_text(code, data, neterr)) })
    end
end

function Koligilo:sendFontMenu()
    local list = self:sendableFonts()
    if #list == 0 then
        return { { text = _("Brak czcionek do wysłania w katalogu fonts"), enabled_func = function() return false end } }
    end
    local items = {}
    for _i, f in ipairs(list) do
        items[#items + 1] = {
            text = T(_("%1 (%2 KB)"), f.file, math.floor(f.size / 1024)),
            keep_menu_open = true,
            callback = function()
                UIManager:show(ConfirmBox:new{
                    text = T(_("Wysłać czcionkę „%1” na serwer koligilo?\n\nBędzie widoczna w panelu i wymaga akceptacji administratora, zanim trafi na inne czytniki."), f.file),
                    ok_text = _("Wyślij"),
                    ok_callback = function() self:sendFontToServer(f.file) end,
                })
            end,
        }
    end
    return items
end

---------------------------------------------------------------- dictionaries (TASK-55, PC-020)
-- The data/dict/koligilo directory in KOReader's data (KOReader scans data/dict recursively for .ifo).
-- We touch only directories from the .koligilo-dicts manifest. Download and unpacking go through
-- staging OUTSIDE data/dict, because an unfinished dictionary directory would be visible there to KOReader.

function Koligilo:dictDir() return DataStorage:getDataDir() .. "/" .. Sync.DICT_DIR end
function Koligilo:dictStaging() return DataStorage:getDataDir() .. "/data/.koligilo-dict-staging" end

--- Manifest (name → sha256) and what actually lies in the directory (name → true).
function Koligilo:dictState()
    local dir = self:dictDir()
    local managed = Sync.dictManifestDecode(read_file(dir .. "/" .. Sync.DICT_MANIFEST, 1048576))
    local present = {}
    if is_dir(dir) then
        for entry in lfs.dir(dir) do
            if entry:sub(1, 1) ~= "." and Sync.dictNameOK(entry) and is_dir(dir .. "/" .. entry) then
                present[entry] = true
            end
        end
    end
    return managed, present
end

--- Inventory for the server: managed dictionaries that really lie on disk.
function Koligilo:dictInventory()
    local managed, present = self:dictState()
    local list = {}
    for name, sha in pairs(managed) do
        if present[name] then list[#list + 1] = { name = name, sha256 = sha } end
    end
    table.sort(list, function(a, b) return a.name < b.name end)
    return list
end

function Koligilo:saveDictManifest(managed)
    local dir = self:dictDir()
    util.makePath(dir)
    return write_file_swap(dir .. "/" .. Sync.DICT_MANIFEST, Sync.dictManifestEncode(managed))
end

-- Downloads to a file (no buffering in memory -- a dictionary can be up to 300 MB) and computes sha256
-- incrementally. Returns sha256 (lowercase) and size, or nil, error, no_network.
local function download_to_file(url, token, dest, limit)
    local fh, oerr = io.open(dest, "wb")
    if not fh then return nil, T(_("nie udało się zapisać pliku (%1)"), tostring(oerr)) end
    local feed = require("ffi/sha2").sha256()
    local size, sink_err = 0, nil
    local sink = function(chunk)
        if chunk == nil or chunk == "" then return 1 end
        size = size + #chunk
        if size > limit then sink_err = _("za duży plik"); return nil, sink_err end
        local ok, werr = fh:write(chunk)
        if not ok then sink_err = T(_("nie udało się zapisać pliku (%1)"), tostring(werr)); return nil, sink_err end
        feed(chunk)
        return 1
    end
    socketutil:set_timeout(30, 1200)
    local code, headers, status = socket.skip(1, http.request{
        url = url, method = "GET", sink = sink,
        headers = { ["Authorization"] = "Bearer " .. token, ["Accept"] = "application/zip" },
    })
    socketutil:reset_timeout()
    fh:close()
    if headers == nil then
        purge(dest)
        if sink_err then return nil, sink_err end
        return nil, T(_("brak połączenia (%1)"), tostring(status or code)), true
    end
    if code ~= 200 then
        purge(dest)
        if code == 403 then return nil, _("serwer odmówił (brak zgody albo słownik niezaakceptowany)") end
        return nil, T(_("serwer odpowiedział błędem HTTP %1"), code)
    end
    return (feed() or ""):lower(), size
end

-- Whether the tree contains at least one .ifo file (a StarDict dictionary) -- a simple check after unpacking.
local function has_ifo(dir, depth)
    if depth > 6 or not is_dir(dir) then return false end
    for entry in lfs.dir(dir) do
        if entry ~= "." and entry ~= ".." then
            local p = dir .. "/" .. entry
            if is_file(p) and entry:lower():match("%.ifo$") then return true end
            if is_dir(p) and has_ifo(p, depth + 1) then return true end
        end
    end
    return false
end

-- A single plan operation. Returns true or nil, message, no_network; the caller saves the manifest.
function Koligilo:applyDictOp(action, f, managed)
    local name = f.name
    if not Sync.dictNameOK(name) then return nil, _("niedozwolona nazwa słownika") end
    local dir = self:dictDir()
    local target = dir .. "/" .. name
    if action == "remove" then
        if managed[name] == nil then return nil, _("słownika nie ma w manifeście koligilo — nie ruszam słownika dodanego ręcznie") end
        if is_dir(target) then
            ffiutil.purgeDir(target)
            if is_dir(target) then return nil, _("nie udało się usunąć katalogu słownika") end
        end
        managed[name] = nil
        return true
    end
    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    -- space: ZIP + unpacked (+ margin); no API in this KOReader = we do not check
    if type(util.diskUsage) == "function" then
        local okd, du = pcall(util.diskUsage, DataStorage:getDataDir())
        local avail = okd and type(du) == "table" and tonumber(du.available) or nil
        local need = (tonumber(f.size) or 0) + math.ceil((tonumber(f.unpacked) or 0) * 1.2)
        if avail and avail < need then
            return nil, T(_("za mało miejsca na dysku (potrzeba ok. %1 MB)"), math.ceil(need / 1048576))
        end
    end
    local staging = self:dictStaging()
    purge(staging) -- leftover from an interrupted operation
    util.makePath(staging)
    local function bail(msg, netfail) purge(staging); return nil, msg, netfail end
    local zip = staging .. "/dl.zip"
    local limit = math.min((tonumber(f.size) or 0) + 65536, Sync.DICT_MAX_ZIP)
    local got, derr, netfail = download_to_file(server .. f.url, token, zip, limit)
    if not got then return bail(derr, netfail) end
    if got ~= f.sha256 then
        return bail(T(_("zła suma sha256 pobranego pliku (%1…) — instalacja przerwana"), got:sub(1, 12)))
    end
    local has_archiver, Archiver = pcall(require, "ffi/archiver")
    if not has_archiver then return bail(_("brak ffi/archiver w tym KOReaderze")) end
    local newdir = staging .. "/new"
    local ok, err = extract(Archiver, zip, name, newdir, {
        max_unpacked = Sync.DICT_MAX_UNPACKED, max_files = Sync.DICT_MAX_FILES,
        entry_ok = Sync.dictEntryOK, skip = Sync.dictEntrySkip,
    })
    if not ok then return bail(err) end
    os.remove(zip) -- we free the space before the swap
    if not has_ifo(newdir, 0) then return bail(_("to nie jest słownik StarDict (brak pliku .ifo)")) end
    util.makePath(dir)
    local old = staging .. "/old"
    if is_dir(target) then
        if managed[name] == nil then return bail(_("katalog o tej nazwie już istnieje i nie jest zarządzany przez koligilo")) end
        ok, err = os.rename(target, old)
        if not ok then return bail(T(_("nie udało się zastąpić starego słownika (%1)"), tostring(err))) end
    end
    ok, err = os.rename(newdir, target)
    if not ok then
        if is_dir(old) then
            -- rollback: the old dictionary returns into place; if that fails too, we leave it in staging
            local back, berr = os.rename(old, target)
            if not back then
                return nil, T(_("nie udało się zainstalować słownika (%1); stary leży w %2 (%3)"), tostring(err), old, tostring(berr))
            end
        end
        return bail(T(_("nie udało się zainstalować słownika (%1)"), tostring(err)))
    end
    purge(staging)
    managed[name] = f.sha256
    return true
end

--- Dictionary stage after settings sync. No asking (consent is in the menu).
-- Returns { n = how many changed, failures = { … }, deferred = how many wait for next time,
-- conflicts = how many are blocked by a foreign directory with the same name }.
function Koligilo:handleDicts(target, silent)
    local managed, present = self:dictState()
    local plan = Sync.dictPlan(target, managed, present)
    for _i, p in ipairs(plan.conflict) do logger.warn("koligilo: słownik", p.name, p.error) end
    for _i, p in ipairs(plan.invalid) do logger.warn("koligilo: słownik", p.name, p.error) end
    local res = { n = 0, failures = {}, deferred = #plan.deferred, conflicts = #plan.conflict }
    if Sync.dictPlanEmpty(plan) then return res end
    for _i, p in ipairs(plan.forget) do managed[p.name] = nil end
    local total = #plan.remove + #plan.update + #plan.install
    local done, offline = 0, false
    for _i, action in ipairs({ "remove", "update", "install" }) do
        for _j, f in ipairs(plan[action]) do
            if offline then
                res.deferred = res.deferred + 1
            else
                done = done + 1
                local msg
                if action ~= "remove" and not silent then
                    msg = InfoMessage:new{ text = T(_("Pobieram słownik %1 (%2 z %3)…"), f.name, done, total) }
                    UIManager:show(msg)
                    UIManager:forceRePaint()
                end
                local okc, ok, err, netfail = pcall(self.applyDictOp, self, action, f, managed)
                if not okc then ok, err = nil, tostring(ok) end
                if msg then UIManager:close(msg) end
                if ok then
                    res.n = res.n + 1
                    -- right away, not after the whole batch: an interruption midway would leave
                    -- installed directories outside the manifest, i.e. "foreign" forever (TASK-88)
                    self:saveDictManifest(managed)
                else
                    res.failures[#res.failures + 1] = f.name .. ": " .. tostring(err)
                    logger.warn("koligilo: słownik", action, f.name, err)
                    if netfail then offline = true end -- subsequent attempts would only wait for timeouts
                end
            end
        end
    end
    local ok, err = self:saveDictManifest(managed)
    if not ok then
        res.failures[#res.failures + 1] = T(_("manifest: %1"), tostring(err))
        logger.warn("koligilo: manifest słowników", err)
    end
    return res
end

---------------------------------------------------------------- dictionaries with a book open (TASK-88)
-- KOReader has one thread: a foreground download would freeze reading. With a book
-- open it therefore runs in a child process; the result returns as short text through a pipe.

local function encode_dict_result(res)
    local lines = { string.format("%d %d", res.n, res.deferred) }
    for i = 1, math.min(#res.failures, 5) do -- the whole thing must fit in the pipe buffer
        lines[#lines + 1] = (tostring(res.failures[i]):gsub("[\r\n]", " ")):sub(1, 200)
    end
    return table.concat(lines, "\n")
end

local function decode_dict_result(data)
    local n, deferred = tostring(data or ""):match("^(%d+) (%d+)")
    if not n then return { n = 0, deferred = 0, failures = { _("pobieranie w tle zostało przerwane") } } end
    local res = { n = tonumber(n), deferred = tonumber(deferred), failures = {} }
    for line in data:gmatch("\n([^\n]+)") do res.failures[#res.failures + 1] = line end
    return res
end

--- Text about dictionaries for the post-sync window; nil = nothing to say.
function Koligilo:dictStatusText(res)
    local parts = {}
    local function later()
        return res.deferred > 0 and (" " .. T(_("Kolejne (%1) pobiorą się przy następnej synchronizacji."), res.deferred)) or ""
    end
    if res.running then
        parts[#parts + 1] = _("Słowniki wciąż pobierają się w tle.")
    elseif res.background and res.background > 0 then
        parts[#parts + 1] = T(_("Słowniki (%1) pobierają się w tle — możesz czytać dalej."), res.background) .. later()
    elseif res.waiting and res.waiting > 0 then
        parts[#parts + 1] = T(_("Słowniki (%1) czekają: wyjdź z książki i wybierz „Synchronizuj teraz”."), res.waiting + res.deferred)
    elseif res.n > 0 or #res.failures > 0 then
        local text = T(_("Zmieniono słowniki: %1. Pojawią się w KOReaderze po ponownym otwarciu książki."), res.n) .. later()
        if #res.failures > 0 then text = text .. "\n\n" .. _("Nie udało się:") .. "\n" .. table.concat(res.failures, "\n") end
        parts[#parts + 1] = text
    end
    if res.conflicts and res.conflicts > 0 then
        parts[#parts + 1] = T(_("Słowniki pominięte (%1): w data/dict/koligilo leżą już foldery o tych nazwach, których koligilo nie dodało. Usuń je, żeby pobrać."), res.conflicts)
    end
    return #parts > 0 and table.concat(parts, "\n\n") or nil
end

--- Returns true when the child process started; nil when it cannot (dictionaries will wait).
function Koligilo:startDictJob(target, silent)
    if type(ffiutil.runInSubProcess) ~= "function" then return nil end
    local pid, fd = ffiutil.runInSubProcess(function(_pid, write_fd)
        local ok, res = pcall(self.handleDicts, self, target, true)
        if not ok then res = { n = 0, deferred = 0, failures = { tostring(res) } } end
        ffiutil.writeToFD(write_fd, encode_dict_result(res), true)
    end, true)
    if not pid then
        logger.warn("koligilo: słowniki w tle", fd)
        return nil
    end
    dict_job = { pid = pid, fd = fd, silent = silent }
    if UIManager.preventStandby then UIManager:preventStandby() end
    UIManager:scheduleIn(DICT_POLL, function() self:pollDictJob() end)
    return true
end

function Koligilo:pollDictJob()
    local job = dict_job
    if not job then return end
    if not ffiutil.isSubProcessDone(job.pid) then
        UIManager:scheduleIn(DICT_POLL, function() self:pollDictJob() end)
        return
    end
    dict_job = nil
    local data = ffiutil.readAllFromFD(job.fd)
    if UIManager.allowStandby then UIManager:allowStandby() end
    if job.cancelled or plugin_stopped then return end
    local res = decode_dict_result(data)
    for _i, f in ipairs(res.failures) do logger.warn("koligilo: słownik w tle", f) end
    local text = self:dictStatusText(res)
    if not text then return end
    if not job.silent then
        UIManager:show(InfoMessage:new{ text = text })
    elseif res.n > 0 then
        -- after a silent sync only a toast, which does not interrupt reading
        local ok, Notification = pcall(require, "ui/widget/notification")
        if ok then UIManager:show(Notification:new{ text = T(_("Słowniki pobrane: %1"), res.n) }) end
    end
end

-- Abort (consent withdrawn, disconnect, plugin disabled). Only pollDictJob cleans up;
-- an unfinished staging is deleted by the next operation.
function Koligilo:stopDictJob()
    if not dict_job then return end
    dict_job.cancelled = true
    pcall(ffiutil.terminateSubProcess, dict_job.pid)
end

--- Dictionaries in sync: outside a book at once (with progress), with a book open in the background.
function Koligilo:syncDicts(target, silent)
    local res = { n = 0, failures = {}, deferred = 0, conflicts = 0 }
    if dict_job then
        res.running = true
        return res
    end
    if not self:isReading() then return self:handleDicts(target, silent) end
    local managed, present = self:dictState()
    local plan = Sync.dictPlan(target, managed, present)
    res.conflicts = #plan.conflict
    if Sync.dictPlanEmpty(plan) then return res end
    res.deferred = #plan.deferred
    local pending = #plan.install + #plan.update
    if self:startDictJob(target, silent) then res.background = pending else res.waiting = pending end
    return res
end

---------------------------------------------------------------- synchronization

-- allow_remote_deletes: the human confirmed on the reader that tombstones from the server may
-- delete many settings at once (safeguard, TASK-68.1); only from the safeguard window.
function Koligilo:sync(silent, after_move, allow_remote_deletes)
    -- TASK-70: an exception (e.g. an unexpected data shape) must not kill a KOReader event midway
    -- through its work nor leave the human without a word -- we log it and show it in non-silent mode
    local ok, err = pcall(self.syncRun, self, silent, after_move, allow_remote_deletes)
    if not ok then
        logger.warn("koligilo: błąd synchronizacji:", err)
        if not silent then
            UIManager:show(InfoMessage:new{ text = T(_("Synchronizacja przerwana błędem: %1"), tostring(err):sub(1, 200)) })
        end
    end
end

function Koligilo:syncRun(silent, after_move, allow_remote_deletes)
    -- plugin stopped or removed (stopPlugin / deletePluginSettings): we send nothing;
    -- manual sync says so plainly (TASK-85), silent sync says nothing
    if plugin_stopped then
        if not silent then UIManager:show(InfoMessage:new{ text = _("koligilo jest zatrzymane — uruchom KOReadera ponownie.") }) end
        return
    end
    -- after self-update the files on disk are new and those in memory old: we do nothing until restart
    if restart_pending then
        if not silent then self:askRestart(_("koligilo zostało zaktualizowane. KOReader musi się uruchomić ponownie.")) end
        return
    end
    local server, token = self.settings:readSetting("server"), self.settings:readSetting("token")
    if not token then return end
    local function fail(text)
        logger.warn("koligilo:", text)
        if not silent then UIManager:show(InfoMessage:new{ text = text }) end
    end

    -- consent for plugins comes only from the reader; no parameter = consent withdrawn
    local plugins_allowed = self.settings:isTrue("plugins_allowed")
    local fonts_allowed = self.settings:isTrue("fonts_allowed") -- as above: consent only from the reader
    local query = {}
    if plugins_allowed then query[#query + 1] = "plugins_allowed=1" end
    if fonts_allowed then query[#query + 1] = "fonts_allowed=1" end
    local dicts_allowed = self.settings:isTrue("dicts_allowed") -- as above: consent only from the reader
    if dicts_allowed then query[#query + 1] = "dicts_allowed=1" end
    local self_update_allowed = self.settings:isTrue("self_update_allowed")
    if self_update_allowed then query[#query + 1] = "self_update=1" end
    -- beta channel of the plugin (TASK-98): the server serves the beta only to whoever asks for it; stable = no parameter
    if self:isBetaChannel() then query[#query + 1] = "update_channel=beta" end
    -- consent to merging statistics and vocabulary builder: the panel only displays it (TASK-46)
    if self.settings:isTrue("merge_after_sync") then query[#query + 1] = "merge_after_sync=1" end
    if self.settings:isTrue("wallabag_after_sync") then query[#query + 1] = "wallabag_after_sync=1" end
    -- plugin version: the panel will show a reader with an old plugin (TASK-49); only a valid X.Y.Z
    if Sync.versionParse(self.selfVersion) then query[#query + 1] = "plugin_version=" .. self.selfVersion end
    -- screen: so that the panel can show a page preview even for a model it does not know
    local ok_screen, screen = pcall(function()
        local scr = Device.screen
        return Sync.screenParam(scr:getWidth(), scr:getHeight(), scr:getDPI(),
            scr.isColorScreen and scr:isColorScreen())
    end)
    if ok_screen and screen then query[#query + 1] = "screen=" .. screen end
    -- an earlier sync hold that could not be reported in a separate request (TASK-50)
    local blocked_rec = self.settings:readSetting("sync_blocked")
    local blocked = Sync.blockedCount(blocked_rec)
    if blocked then
        query[#query + 1] = "sync_blocked=" .. blocked
        if Sync.blockedKind(blocked_rec) then query[#query + 1] = "sync_blocked_kind=" .. Sync.blockedKind(blocked_rec) end
    end
    local code, remote, neterr, redirected = request("GET", server .. "/api/v1/sync"
        .. (#query > 0 and ("?" .. table.concat(query, "&")) or ""), token)
    -- TASK-15: data was moved to another server -- same token, new address.
    -- The old server is trusted (it knows our token), so we accept its
    -- pointer, but only in a safe form (Sync.movedURL) and once per sync.
    if code == 410 and remote and remote.moved_to then
        local new = not after_move and Sync.movedURL(server, remote.moved_to)
        if not new then
            return fail(T(_("Serwer koligilo wskazuje nowy adres, którego nie mogę przyjąć (%1). Połącz czytnik ponownie z menu koligilo."), tostring(remote.moved_to)))
        end
        logger.warn("koligilo: przeniesiono z", server, "na", new)
        self.settings:saveSetting("server", new)
        self.settings:flush()
        UIManager:show(InfoMessage:new{ text = T(_("koligilo przeniesiono na %1.\n\nTen czytnik synchronizuje się odtąd z nowym adresem — ponowne łączenie nie jest potrzebne."), new), timeout = 6 })
        return self:sync(silent, true, allow_remote_deletes)
    end
    if Sync.tokenRevoked(code, remote, redirected) then
        -- TASK-84: during silent sync nobody will see the message -- a trace in crash.log,
        -- because it can also be a foreign koligilo at the old address of a computer that changed its network address
        logger.warn("koligilo: UWAGA — serwer", server, "odpowiedział 401 (urządzenie nieznane); token skasowany. Jeśli komputer z panelem zmienił adres w sieci, połącz czytnik ponownie.")
        self.settings:delSetting("token")
        self.settings:flush()
        return fail(_("To urządzenie zostało odłączone w panelu koligilo. Połącz je ponownie z menu koligilo."))
    end
    if code == 401 then
        -- TASK-70: a 401 without koligilo JSON or after a redirect (Wi-Fi portal, proxy) is not proof of disconnection
        return fail(_("Odpowiedź 401 nie pochodzi z serwera koligilo (portal Wi-Fi? przekierowanie?). Token zostaje — spróbuj ponownie w innej sieci."))
    end
    if code ~= 200 then
        local text = T(_("Synchronizacja nie powiodła się: %1"), error_text(code, remote, neterr))
        if not code then -- no connection (not a server response): maybe the computer changed address (TASK-84)
            text = text .. "\n\n" .. _("Jeśli komputer z panelem zmienił adres w sieci: menu koligilo → Zmień adres serwera…")
        end
        return fail(text)
    end
    local rok, rerr = Sync.remoteOK(remote)
    if not rok then
        return fail(T(_("Serwer odpowiedział w nieoczekiwanym formacie (%1)."), rerr))
    end

    local files = self:loadFiles(remote.entries)
    local base = self.settings:readSetting("base") or {}
    local plan = Sync.plan(remote.entries, files, base, remote)

    local susp, n_del, kind = Sync.suspicious(plan, base, allow_remote_deletes)
    if susp then
        -- the panel should know why this reader is silent (TASK-50)
        self:reportBlocked(server, token, n_del, kind)
        -- we show it always, also in silent mode: it is something suspicious
        if kind == "remote" then
            -- tombstones from the server (TASK-68.1): a deletion done deliberately on another reader
            -- can be accepted, but only by a human decision here
            UIManager:show(ConfirmBox:new{
                text = T(_("koligilo wstrzymał synchronizację: serwer chce usunąć naraz %1 ustawień z tego urządzenia. Nic nie zostało wysłane ani zmienione.\n\nJeśli te ustawienia usunięto celowo na innym czytniku, możesz je usunąć także tutaj. Jeśli nie wiesz, skąd to się wzięło, wybierz „Nie usuwaj” i sprawdź panel koligilo."), n_del),
                ok_text = _("Usuń mimo to"),
                cancel_text = _("Nie usuwaj"),
                ok_callback = function()
                    NetworkMgr:runWhenOnline(function() self:sync(false, nil, true) end)
                end,
            })
        else
            UIManager:show(InfoMessage:new{ text = T(_("koligilo wstrzymał synchronizację: wyglądało na to, że %1 ustawień zniknęło naraz z tego urządzenia. Nic nie zostało wysłane ani zmienione.\n\nJeśli to zamierzone, zmień ustawienia pojedynczo albo wyłącz ich grupy w panelu."), n_del) })
        end
        return
    end

    local n_apply = 0
    for _k in pairs(plan.apply) do n_apply = n_apply + 1 end
    local n_up = #plan.delete
    for _k in pairs(plan.upload) do n_up = n_up + 1 end

    -- Sending first: if it fails, we change nothing locally
    -- and the base stays old -- the next attempt will compute the same thing.
    local body = { received = n_apply, note = platform_name() }
    if next(plan.upload) then body.set = plan.upload end
    if #plan.delete > 0 then body.delete = plan.delete end
    -- Plugin report: an error here must not break the settings sync.
    local inv_ok, inventory = pcall(self.pluginInventory, self)
    if not inv_ok then
        logger.warn("koligilo: inwentarz wtyczek", inventory)
        inventory = nil
    end
    local sent_results = self.settings:readSetting("plugin_results") or {}
    if inventory then
        local installed = inventory_list(inventory)
        -- empty Lua tables are encoded by JSON as {}, and Go expects a list -- we do not send empty ones
        if #installed > 0 then
            body.plugins = { installed = installed }
            if #sent_results > 0 then body.plugins.results = sent_results end
            -- TASK-65: whether KOReader loads the directory we install into at all
            local okl, loaded, extras = pcall(self.pluginLoadStatus, self)
            if okl then
                body.plugins.root = self:pluginRoot()
                body.plugins.root_loaded = loaded and true or false
                if #extras > 0 then body.plugins.extra_paths = extras end
            end
        end
    end
    if fonts_allowed then
        -- `reported` always: an empty Lua list would be encoded as {} (the server expects a list),
        -- and without a report the panel would not learn that the last font disappeared
        local fok, installed = pcall(self.fontInventory, self)
        if fok then
            body.fonts = { reported = true }
            if #installed > 0 then body.fonts.installed = installed end
        else
            logger.warn("koligilo: inwentarz czcionek", installed)
        end
    end
    if dicts_allowed then
        -- as with fonts: `reported` always, because an empty Lua list would be encoded as {}
        local dok, installed = pcall(self.dictInventory, self)
        if dok then
            body.dicts = { reported = true }
            if #installed > 0 then body.dicts.installed = installed end
        else
            logger.warn("koligilo: inwentarz słowników", installed)
        end
    end
    local c2, resp, neterr2 = request("POST", server .. "/api/v1/sync", token, body)
    if c2 ~= 200 then
        return fail(T(_("Wysyłanie ustawień nie powiodło się: %1"), error_text(c2, resp, neterr2)))
    end
    if body.plugins and body.plugins.results then
        self.settings:delSetting("plugin_results")
    end
    self.settings:delSetting("sync_blocked") -- successful sync (the server clears the report itself on write)
    for _i, id in ipairs(resp and resp.rejected or {}) do
        plan.base[id] = base[id] -- the server did not accept it -- we will try again
    end

    local dirty, changed = Sync.applyPlan(plan, files)
    for f in pairs(dirty) do
        local file = files[f]
        if file.obj then file.obj:flush() end
    end
    self.settings:saveSetting("base", plan.base)
    self.settings:saveSetting("last_sync", os.time())
    self.settings:flush()

    local skipped = 0
    for _k in pairs(plan.skipped) do skipped = skipped + 1 end
    if next(plan.skipped) then logger.warn("koligilo: pominięte", plan.skipped) end
    if next(plan.masked) then logger.warn("koligilo: nie wysłano kont z krótkotrwałym tokenem Dropbox", plan.masked) end

    -- Fonts: after settings, before plugins (those may show a window and end the sync).
    local font_res
    if fonts_allowed and type(remote.fonts) == "table" then
        local okf, res = pcall(self.handleFonts, self, remote.fonts)
        if okf then
            font_res = res
        else
            logger.warn("koligilo: czcionki", res)
            font_res = { n = 0, failures = { tostring(res):sub(1, 200) }, deferred = 0 }
        end
    end

    -- Dictionaries: with a book open in the background (TASK-88).
    local dict_res
    if dicts_allowed and type(remote.dicts) == "table" then
        local okd, res = pcall(self.syncDicts, self, remote.dicts, silent)
        if okd then
            dict_res = res
        else
            logger.warn("koligilo: słowniki", res)
            dict_res = { n = 0, failures = { tostring(res):sub(1, 200) }, deferred = 0 }
        end
    end

    -- Plugin stage only after settings and only with state from the server
    -- that the reader itself asked for. An exception does not break the sync.
    if plugins_allowed and inventory and type(remote.plugins) == "table" then
        local okp, shown = pcall(self.handlePlugins, self, remote.plugins, inventory, silent, changed)
        if not okp then
            logger.warn("koligilo: wtyczki", shown)
            self:addPluginResults({ { dir = "*", action = "install", status = "error", error = tostring(shown):sub(1, 200) } })
        elseif shown then
            return
        end
    end

    -- At the end, so as not to show two windows at once (plugins take precedence).
    if self_update_allowed and remote.self_update ~= nil then
        local oks, shown = pcall(self.handleSelfUpdate, self, remote.self_update, silent, changed)
        if not oks then logger.warn("koligilo: samoaktualizacja", shown) elseif shown then return end
    end

    local font_text
    if font_res and (font_res.n > 0 or #font_res.failures > 0) then
        font_text = T(_("Zmieniono czcionki: %1. Pojawią się w menu czcionek po ponownym uruchomieniu KOReadera."), font_res.n)
        if font_res.deferred > 0 then font_text = font_text .. " " .. T(_("Kolejne (%1) pobiorą się przy następnej synchronizacji."), font_res.deferred) end
        if #font_res.failures > 0 then font_text = font_text .. "\n\n" .. _("Nie udało się:") .. "\n" .. table.concat(font_res.failures, "\n") end
    end
    local dict_text = dict_res and self:dictStatusText(dict_res)
    if dict_text then
        font_text = font_text and (font_text .. "\n\n" .. dict_text) or dict_text
    end
    -- Shared databases (statistics, vocabulary builder): argument-less events = KOReader's silent merge.
    self:mergeSharedData(changed)
    self:wallabagAfterSync(changed)

    -- Changed fonts also require a restart (KOReader scans fonts/ at start), so
    -- they get the same window with the "Uruchom ponownie teraz" button as settings and plugins
    -- (TASK-99); returning to the current screen is done by restartNow.
    local fonts_changed = font_res and font_res.n > 0
    if changed > 0 or fonts_changed then
        if dict_job then
            font_text = (font_text and (font_text .. "\n\n") or "") .. _("Z ponownym uruchomieniem poczekaj, aż słowniki się pobiorą.")
        end
        local head = changed > 0
            and T(_("koligilo pobrał %1 zmienionych ustawień z innych urządzeń. KOReader musi się uruchomić ponownie, aby je zastosować."), changed)
            or _("koligilo zmienił czcionki. KOReader musi się uruchomić ponownie, aby je wczytać.")
        self:askRestart(head .. (font_text and ("\n\n" .. font_text) or ""))
    elseif font_text and not silent then
        UIManager:show(InfoMessage:new{ text = font_text })
    elseif not silent then
        local text = n_up > 0 and T(_("Wysłano %1 ustawień do innych urządzeń. Tu wszystko jest aktualne."), n_up)
            or _("Wszystko aktualne — nic do wysłania ani pobrania.")
        if skipped > 0 then text = text .. "\n\n" .. T(_("Pominięto %1 ustawień, których nie da się przenieść (szczegóły w crash.log)."), skipped) end
        UIManager:show(InfoMessage:new{ text = text, timeout = 4 })
    end
    self:showConsentsHint(silent)
end

-- A one-time notice after the first non-silent sync about where the consents are (TASK-46).
-- It enables nothing -- it only says that everything is off by default and where to change that.
function Koligilo:showConsentsHint(silent)
    if not Sync.consentsHintDue(self.settings:isTrue("consents_hint_shown"), silent) then return false end
    self.settings:makeTrue("consents_hint_shown")
    self.settings:flush()
    UIManager:show(InfoMessage:new{ text = _("Zgody koligilo: instalowanie wtyczek, czcionki, słowniki, aktualizacja koligilo, scalanie statystyk i pobieranie artykułów Wallabag są na tym czytniku domyślnie wyłączone. Nic nie zostało włączone.\n\nGdybyś chciał z nich skorzystać, włączysz je tu: Menu → Narzędzia → koligilo → Zgody. Panel koligilo ich nie włącza — zgodę zawsze daje się na czytniku.") })
    return true
end

-- Sync hold by the safeguard (TASK-50): first we remember it in the settings (in case
-- the report fails, it goes with the nearest sync that reaches the server),
-- then we report it with a light `report_only` request -- without values and without touching the rest of the state.
-- Returns true when the server accepted the report. A network error must not break anything else.
function Koligilo:reportBlocked(server, token, count, kind)
    local rec = Sync.blockedRecord(count, os.time(), kind)
    if not rec then return false end
    self.settings:saveSetting("sync_blocked", rec)
    self.settings:flush()
    local ok, code = pcall(request, "GET", server .. "/api/v1/sync?report_only=1&sync_blocked=" .. rec.deleted
        .. (rec.kind and ("&sync_blocked_kind=" .. rec.kind) or ""), token)
    if not ok or code ~= 200 then
        logger.warn("koligilo: zgłoszenie wstrzymanej synchronizacji", ok and code or "wyjątek")
        return false
    end
    return true
end

-- An exception in someone else's plugin (statistics, vocabulary builder) must not break the sync.
function Koligilo:mergeSharedData(changed)
    local events = Sync.mergeEvents(self.settings:isTrue("merge_after_sync"), changed)
    if #events == 0 then return end
    local Event = require("ui/event")
    for _i, name in ipairs(events) do
        local ok, err = pcall(function() UIManager:broadcastEvent(Event:new(name)) end)
        if not ok then logger.warn("koligilo: scalanie " .. name, err) end
    end
end

-- Whether the reader is in a book right now (ReaderUI.instance exists only while reading).
function Koligilo:isReading()
    local ok, ReaderUI = pcall(require, "apps/reader/readerui")
    return ok and ReaderUI ~= nil and ReaderUI.instance ~= nil
end

-- Downloading Wallabag articles (TASK-45): not silent, so only in the file manager.
function Koligilo:wallabagAfterSync(changed)
    local name = Sync.wallabagEvent(self.settings:isTrue("wallabag_after_sync"), changed, self:isReading())
    if not name then return false end
    local Event = require("ui/event")
    local ok, err = pcall(function() UIManager:broadcastEvent(Event:new(name)) end)
    if not ok then logger.warn("koligilo: " .. name, err) end
    return ok
end

function Koligilo:onNetworkConnected()
    if plugin_stopped or not self:isPaired() or not self.settings:nilOrTrue("auto_sync") then return end
    -- first sync only manually (askFirstSync / menu), not silently
    if not self.settings:readSetting("last_sync") then return end
    local last = self.settings:readSetting("last_sync") or 0
    -- a clock set back relative to the last sync (flat battery, date correction)
    -- must not disable the automatic sync until the old date is "caught up" (TASK-81)
    if not Sync.intervalPassed(last, os.time(), AUTO_SYNC_MIN_INTERVAL) then return end
    -- a moment to breathe: the network has only just come up, other plugins are syncing too
    UIManager:scheduleIn(5, function() self:sync(true) end)
end

-- Silent sync after wake-up (TASK-44): only when the network is ALREADY up -- we never
-- turn on Wi-Fi nor open windows (except the suspicious-sync window).
function Koligilo:shouldResumeSync()
    if plugin_stopped then return false end
    return Sync.shouldSyncOnResume(self:isPaired(), self.settings:nilOrTrue("auto_sync"), NetworkMgr:isOnline(),
        self.settings:readSetting("last_sync"), os.time(), AUTO_SYNC_MIN_INTERVAL)
end

function Koligilo:onResume()
    if self._resume_pending or not self:shouldResumeSync() then return end
    self._resume_pending = true
    UIManager:scheduleIn(RESUME_SYNC_DELAY, function()
        self._resume_pending = false
        -- after the delay decide anew: the network may have gone, and onNetworkConnected may have synced in time
        if self:shouldResumeSync() then self:sync(true) end
    end)
end

-- Silent sync after closing a book (TASK-94), the same conditions as after wake-up.
-- CloseDocument also fires on reload and on switching to another book, therefore after the delay
-- it starts only in the file manager (the restart window does not interrupt reading).
-- Exit from KOReader from an open book blocks nothing: the scheduled task simply does not run.
function Koligilo:onCloseDocument()
    if close_sync_pending or not self:shouldResumeSync() then return end
    close_sync_pending = true
    UIManager:scheduleIn(CLOSE_SYNC_DELAY, function()
        close_sync_pending = false
        local inst = newest_instance or self
        if not inst:isReading() and inst:shouldResumeSync() then inst:sync(true) end
    end)
end

return Koligilo

--[[--
Pure koligilo sync logic -- no dependency on KOReader
(tested outside the reader: tests/sync_test.lua, Lua 5.1–5.4 / LuaJIT).

Model: every synchronized value has an ID
    "<file>|<path.with.dots>"   (Key entry)
    "<file>#<top-level key>"      (Prefix entry -- not split on dots)
and its content is a deterministic Lua literal (serialize). Three-way merge:
L (local) / B (base from the last sync) / R (server).
--]]--

local Sync = {}

-- Hard blacklist: we NEVER read or write these keys,
-- even if the server (or a faulty catalog) asked for them. Key = file,
-- value = set of paths (matched by the first segment OR the whole path).
Sync.DEVICE_KEYS = {
    ["settings.reader.lua"] = {
        device_id = true, last_migration_date = true,
        home_dir = true, lastdir = true, lastfile = true, inbox_dir = true,
        download_dir = true, screenshot_dir = true, screensaver_dir = true,
        screensaver_image = true, wikipedia_save_dir = true, extra_plugin_paths = true,
        cover_image_path = true, cover_image_cache_path = true, cover_image_fallback_path = true,
        screen_dpi = true, custom_screen_dpi = true, dev_no_hw_dither = true,
        dev_no_sw_dither = true, closed_rotation_mode = true, fm_rotation_mode = true,
        lock_rotation = true, copt_rotation_mode = true,
        frontlight_intensity = true, frontlight_warmth = true, is_frontlight_on = true,
        night_mode = true,
        wifi_enable_action = true, wifi_disable_action = true, wifi_was_on = true,
        auto_restore_wifi = true, auto_disable_wifi = true,
        kindle_hall_effect_sensor_enabled = true, system_fonts = true,
        screensaver_cycle_index = true, httpinspector = true, SSH_port = true,
        -- TASK-68.1: keys with which a hostile server would open the reader to the network or swap
        -- the code source (names from KOReader v2026.07.2):
        -- SSH.koplugin: SSH server autostart, passwordless login, disabling "keys only"
        SSH_autostart = true, SSH_allow_no_password = true, SSH_key_only_auth = true,
        SSH_force_kill_clients = true,
        -- otamanager.lua: where to download KOReader updates from (an OTA package is code)
        ota_server = true, ota_channel = true,
        -- network/manager.lua: HTTP proxy for all traffic (eavesdropping, swapping downloads)
        http_proxy = true, http_proxy_enabled = true,
        -- terminal.koplugin: program launched as the terminal shell
        terminal_shell = true,
        -- calibre.koplugin: wireless connection (a server that uploads files to the reader)
        calibre_wireless = true, calibre_wireless_url = true,
        -- pluginloader.lua: which plugins load (enabling a disabled one = loading code)
        plugins_disabled = true, plugins_disable_external = true,
    },
    ["settings/wallabag.lua"] = { ["wallabag.directory"] = true, ["wallabag.access_token"] = true,
        ["wallabag.token_expiry"] = true },
    ["settings/koligilo.lua"] = { ["*"] = true },
    -- network/manager.lua: saved Wi-Fi networks with passwords (an added network = automatic
    -- connection to a foreign access point)
    ["settings/network.lua"] = { ["*"] = true },
}
-- prefixes of platform-dependent top-level keys (and, since TASK-68.1, future
-- SSH and OTA keys -- the same reasons as above)
Sync.DEVICE_PREFIXES = { "android_", "autowarmth_", "external_keyboard_", "SSH_", "ota_" }

---------------------------------------------------------------- serialization

local function sorted_keys(t)
    local nums, strs = {}, {}
    for k in pairs(t) do
        local tk = type(k)
        if tk == "number" then nums[#nums + 1] = k
        elseif tk == "string" then strs[#strs + 1] = k
        else return nil, "klucz typu " .. tk end
    end
    table.sort(nums)
    table.sort(strs)
    for _, s in ipairs(strs) do nums[#nums + 1] = s end
    return nums
end

local function quote(s)
    return '"' .. s:gsub('[%c"\\\127]', function(c)
        if c == '"' then return '\\"'
        elseif c == "\\" then return "\\\\"
        elseif c == "\n" then return "\\n"
        elseif c == "\r" then return "\\r"
        elseif c == "\t" then return "\\t"
        else return string.format("\\%03d", c:byte()) end
    end) .. '"'
end

local function num(n)
    if n ~= n or n == math.huge or n == -math.huge then return nil, "liczba nieskończona/NaN" end
    if n == math.floor(n) and math.abs(n) < 2^53 then return string.format("%d", n) end
    return string.format("%.17g", n)
end

--- Deterministic Lua literal (sorted keys). nil, err for non-portable types.
function Sync.serialize(v, depth)
    depth = depth or 0
    if depth > 32 then return nil, "za głęboko zagnieżdżone" end
    local t = type(v)
    if t == "string" then return quote(v)
    elseif t == "number" then return num(v)
    elseif t == "boolean" then return tostring(v)
    elseif t == "table" then
        local ks, err = sorted_keys(v)
        if not ks then return nil, err end
        local parts = {}
        for _, k in ipairs(ks) do
            local kk, ke
            if type(k) == "number" then kk, ke = num(k) else kk = quote(k) end
            if not kk then return nil, ke end
            local vv, ve = Sync.serialize(v[k], depth + 1)
            if not vv then return nil, ve end
            parts[#parts + 1] = "[" .. kk .. "]=" .. vv
        end
        return "{" .. table.concat(parts, ",") .. "}"
    end
    return nil, "typ " .. t
end

--- Parser of EXACTLY the serialize format -- no load(): data from the server is never code.
function Sync.deserialize(s)
    if type(s) ~= "string" then return nil, "nie napis" end
    local pos = 1
    local function ws() pos = s:find("[^ \t\r\n]", pos) or (#s + 1) end
    local value
    local function str()
        pos = pos + 1
        local buf = {}
        while true do
            local c = s:sub(pos, pos)
            if c == "" then error("niedomknięty napis") end
            if c == '"' then pos = pos + 1; break end
            if c == "\\" then
                local e = s:sub(pos + 1, pos + 1)
                if e == "n" then buf[#buf + 1] = "\n"; pos = pos + 2
                elseif e == "r" then buf[#buf + 1] = "\r"; pos = pos + 2
                elseif e == "t" then buf[#buf + 1] = "\t"; pos = pos + 2
                elseif e == '"' or e == "\\" then buf[#buf + 1] = e; pos = pos + 2
                elseif e:match("%d") then
                    local d = s:match("^%d%d?%d?", pos + 1)
                    local b = tonumber(d)
                    if b > 255 then error("zły kod znaku") end
                    buf[#buf + 1] = string.char(b); pos = pos + 1 + #d
                else error("nieznana sekwencja \\" .. e) end
            else
                local j = s:find('["\\]', pos) or (#s + 1)
                buf[#buf + 1] = s:sub(pos, j - 1); pos = j
            end
        end
        return table.concat(buf)
    end
    function value(depth)
        if depth > 32 then error("za głęboko") end
        ws()
        local c = s:sub(pos, pos)
        if c == '"' then return str()
        elseif c == "{" then
            pos = pos + 1
            local t = {}
            ws()
            if s:sub(pos, pos) == "}" then pos = pos + 1; return t end
            while true do
                ws()
                if s:sub(pos, pos) ~= "[" then error("oczekiwano [ na " .. pos) end
                pos = pos + 1
                local k = value(depth + 1)
                if type(k) ~= "string" and type(k) ~= "number" then error("zły klucz") end
                ws()
                if s:sub(pos, pos + 1) ~= "]=" then error("oczekiwano ]= na " .. pos) end
                pos = pos + 2
                t[k] = value(depth + 1)
                ws()
                local d = s:sub(pos, pos)
                pos = pos + 1
                if d == "}" then return t end
                if d ~= "," then error("oczekiwano , lub } na " .. (pos - 1)) end
            end
        elseif s:sub(pos, pos + 3) == "true" then pos = pos + 4; return true
        elseif s:sub(pos, pos + 4) == "false" then pos = pos + 5; return false
        else
            local n = s:match("^-?%d+%.?%d*[eE]?[-+]?%d*", pos)
            if not n or n == "" or n == "-" then error("nieoczekiwany znak na " .. pos) end
            pos = pos + #n
            local v = tonumber(n)
            if not v then error("zła liczba " .. n) end
            -- 1e999 → inf, and KOReader's dump would write "inf"/"-inf", i.e. an unreadable settings
            -- file (TASK-68.1). serialize never produces such numbers anyway.
            if v ~= v or v == math.huge or v == -math.huge then error("liczba nieskończona " .. n) end
            return v
        end
    end
    local ok, res = pcall(function()
        local v = value(0)
        ws()
        if pos <= #s then error("śmieci po wartości na " .. pos) end
        return v
    end)
    if not ok then return nil, tostring(res) end
    return res
end

---------------------------------------------------------------- paths

local function split(path)
    local out = {}
    for seg in path:gmatch("[^.]+") do out[#out + 1] = seg end
    return out
end

--- Splits an ID into (file, path segments, raw key, true for a Prefix entry) -- nil for garbage.
function Sync.parseID(id)
    if type(id) ~= "string" then return nil end
    -- the FIRST separator after the file name decides (TASK-81): a Prefix entry with a name
    -- containing a dash ("file#a|b") was taken for a Key entry of file "file#a" and silently skipped
    local f, sep, k = id:match("^([^|#]*)([|#])(.+)$")
    if not f then return nil end
    if sep == "|" then return f, split(k), k, false end
    return f, { k }, k, true
end

--- Whitelist of settings files (TASK-68.1). The file name lands in KOReader in the header
-- "-- <path>\n" (util.writeToFile in LuaSettings:flush), and the file is later read
-- via dofile -- a newline character in the name would turn the rest of the name into code. Hence only
-- settings.reader.lua and settings/<lowercase letters, digits, _ ->.lua: no dots (no ./ or ../),
-- no subdirectories and no uppercase (on FAT "settings/Koligilo.lua" is settings/koligilo.lua,
-- which would bypass DEVICE_KEYS). All files from catalog.go fit in this, the old kosync
-- (settings.reader.lua) and settings/kopad_device.lua.
function Sync.fileOK(f)
    if type(f) ~= "string" then return false end
    return f == "settings.reader.lua" or f:match("^settings/[a-z0-9_%-]+%.lua$") ~= nil
end

--- Whether a file may be opened at all: whitelist and no block on the whole file ("*").
function Sync.fileAllowed(f)
    if not Sync.fileOK(f) then return false end
    local deny = Sync.DEVICE_KEYS[f]
    return not (deny and deny["*"])
end

-- Whether a key hits a blocked path: the same one, its descendant (a.b.c under a.b) or
-- an ANCESTOR (the whole "wallabag" table contains wallabag.access_token). A Prefix entry is the whole
-- value of a top-level key, so any blocked path under that key blocks it.
local function denied(deny, raw, prefix)
    if deny["*"] then return true end
    for p in pairs(deny) do
        if raw == p then return true end
        if prefix then
            if p:match("^[^.]+") == raw then return true end
        elseif raw:sub(1, #p + 1) == p .. "." or p:sub(1, #raw + 1) == raw .. "." then
            return true
        end
    end
    return false
end

function Sync.isBlocked(id)
    -- control characters nowhere in the ID (a newline in a file name = code, see Sync.fileOK)
    if type(id) ~= "string" or id:find("%c") then return true end
    local f, segs, raw, prefix = Sync.parseID(id)
    if not f or not Sync.fileOK(f) then return true end
    -- Key entry: no empty segments ("a..b", "a.", ".") -- split would lose them and a different
    -- spelling would bypass the blacklist (wallabag..access_token = wallabag.access_token)
    if not prefix and (raw:find("..", 1, true) or raw:sub(1, 1) == "." or raw:sub(-1) == ".") then
        return true
    end
    if #segs == 0 then return true end
    local deny = Sync.DEVICE_KEYS[f]
    if deny and denied(deny, raw, prefix) then return true end
    if f == "settings.reader.lua" then
        for _, p in ipairs(Sync.DEVICE_PREFIXES) do
            if segs[1]:sub(1, #p) == p then return true end
        end
    end
    return false
end

function Sync.get(data, segs)
    local cur = data
    for _, s in ipairs(segs) do
        if type(cur) ~= "table" then return nil end
        cur = cur[s]
    end
    return cur
end

-- Replacing the contents of a table in place: KOReader modules hold references
-- to their settings tables (e.g. the footer) -- a new table would be invisible to them.
local function replace_in_place(old, new)
    for k in pairs(old) do if new[k] == nil then old[k] = nil end end
    for k, v in pairs(new) do old[k] = v end
end

function Sync.set(data, segs, v)
    local cur = data
    for i = 1, #segs - 1 do
        local s = segs[i]
        if type(cur[s]) ~= "table" then
            if v == nil then return end
            cur[s] = {}
        end
        cur = cur[s]
    end
    local last = segs[#segs]
    if type(v) == "table" and type(cur[last]) == "table" then
        replace_in_place(cur[last], v)
    else
        cur[last] = v
    end
end

---------------------------------------------------------------- session tokens

--- During a session KOReader overwrites IN PLACE a saved Dropbox account
-- (e.g. statistics.sync_server) with a short-lived token in `password` and the flag
-- `username = true`. Such a value is valid for a few hours and only on this
-- device -- it must not be sent to others nor treated as a user change.
function Sync.hasSessionToken(v, depth)
    depth = depth or 0
    if type(v) ~= "table" or depth > 8 then return false end
    if v.type == "dropbox" and v.username == true then return true end
    for _, x in pairs(v) do
        if type(x) == "table" and Sync.hasSessionToken(x, depth + 1) then return true end
    end
    return false
end

---------------------------------------------------------------- plan

--- KOReader Dispatcher actions that open the reader to the network (TASK-70). Gestures and profiles
-- assign actions by name, so a hostile server could supply a gesture "tap the corner → turn on the
-- SSH server" -- DEVICE_KEYS does not cover that, because it is a VALUE in the gestures table and not a
-- separate key. Values with such actions from the server are NOT accepted (the user's local
-- gestures stay, and the user can set them by hand on the reader). We check
-- a literal quoted string in the literal (key `["x"]` and value `"x"` -- also in
-- profiles' settings.order and in the kopad mapping), without deserialization. The list is narrow,
-- because this is an exact match (a user's profile name cannot cause a false alarm);
-- "toggle_ssh_server" is the name from SSH.koplugin (KOReader v2026.07), the others are
-- precautionary -- to be reviewed at every update of the KOReader settings map.
Sync.DANGEROUS_ACTIONS = {
    "toggle_ssh_server", "start_ssh_server",
    "toggle_http_inspector", "start_http_inspector", "toggle_httpinspector",
}

--- Name of a dangerous action that the `remote` literal contains and the local `localv` does not yet
-- (nil = none). An action the human set themselves on this reader does not block
-- gesture sync; only an action that was not here before blocks it.
function Sync.newDangerous(remote, localv)
    if type(remote) ~= "string" then return nil end
    for _, name in ipairs(Sync.DANGEROUS_ACTIONS) do
        local pat = '"' .. name .. '"'
        if remote:find(pat, 1, true) and not (type(localv) == "string" and localv:find(pat, 1, true)) then
            return name
        end
    end
end

--- Whether the GET /api/v1/sync response has the types Sync.plan works on (TASK-70).
-- JSON from the server (also a hostile one or a broken proxy) can bring anything;
-- a type error in the middle of the plan would abort the sync with an exception midway.
function Sync.remoteOK(remote)
    if type(remote) ~= "table" then return false, "odpowiedź nie jest obiektem" end
    if type(remote.entries) ~= "table" then return false, "brak listy wpisów" end
    if remote.values ~= nil then
        if type(remote.values) ~= "table" then return false, "wartości mają zły typ" end
        for id, v in pairs(remote.values) do
            if type(id) ~= "string" or type(v) ~= "string" then return false, "wartość o złym typie" end
        end
    end
    if remote.deleted ~= nil then
        if type(remote.deleted) ~= "table" then return false, "lista usunięć ma zły typ" end
        for _, id in ipairs(remote.deleted) do
            if type(id) ~= "string" then return false, "usunięcie o złym typie" end
        end
    end
    return true
end

-- An entry from the server with correct types (JSON can bring anything).
local function entry_ok(e)
    if type(e) ~= "table" or type(e.file) ~= "string" then return false end
    if e.prefix ~= nil then
        return type(e.prefix) == "string" and (e.except == nil or type(e.except) == "table")
    end
    return type(e.key) == "string"
end

local function entry_matches(e, id)
    if not entry_ok(e) then return false end
    if e.prefix then
        local f, k = id:match("^(.-)#(.+)$")
        if not f or f ~= e.file or k:sub(1, #e.prefix) ~= e.prefix then return false end
        for _, x in ipairs(e.except or {}) do if x == k then return false end end
        return true
    end
    return id == e.file .. "|" .. e.key
end

function Sync.allowed(entries, id)
    if Sync.isBlocked(id) then return false end
    for _, e in ipairs(entries) do
        if entry_matches(e, id) then return true end
    end
    return false
end

--[[--
Computes the sync plan.

@param entries  entries of enabled groups (from the server)
@param files    { [file] = { data = table, exists = bool, broken = bool } } -- local files
@param base     { [id] = literal } -- state from the last successful sync
@param remote   { values = {[id]=literal}, deleted = {id,...} }
@return plan = { upload = {[id]=literal}, delete = {id...}, apply = {[id]=literal|false},
                 base = new base, conflicts = n, skipped = {id=reason},
                 masked = {id=true} -- values with a Dropbox session token, not sent,
                 remote_deletes = n -- how many local values the server's tombstones will delete }
--]]--
function Sync.plan(entries, files, base, remote)
    local R = {}
    for id, v in pairs(remote.values or {}) do if type(v) == "string" then R[id] = v end end
    local tomb = {}
    for _, id in ipairs(remote.deleted or {}) do tomb[id] = true end

    -- set of IDs to consider: keys from the catalog + prefix matches local/remote/in base
    local ids = {}
    for _, e in ipairs(entries) do
        if not entry_ok(e) then -- garbage from the server: we skip it
        elseif e.key then ids[e.file .. "|" .. e.key] = true
        elseif e.prefix and files[e.file] then
            for k in pairs(files[e.file].data) do
                if type(k) == "string" then ids[e.file .. "#" .. k] = true end
            end
        end
    end
    for id in pairs(R) do ids[id] = true end
    for id in pairs(tomb) do ids[id] = true end
    for id in pairs(base) do ids[id] = true end

    local plan = { upload = {}, delete = {}, apply = {}, base = {}, conflicts = 0, skipped = {}, masked = {},
        remote_deletes = 0 }
    for id in pairs(ids) do
        if not Sync.allowed(entries, id) then
            -- group disabled or a device key: we forget the base,
            -- after the group is re-enabled the device will take the shared version
            goto continue
        end
        local f, segs = Sync.parseID(id)
        local file = files[f]
        if file and file.broken then
            -- the file exists but does not parse: we do NOT treat that as
            -- deleting all keys -- we touch nothing, the base stays
            plan.base[id] = base[id]
            plan.skipped[id] = "plik nieczytelny"
            goto continue
        end
        local B = base[id]
        local L
        if file then
            local lv = Sync.get(file.data, segs)
            if Sync.hasSessionToken(lv) then
                -- value corrupted by a KOReader session: we pretend that locally
                -- nothing changed -- we do not send it, and a real change
                -- from the server (e.g. an account entered in the panel) will be accepted anyway
                plan.masked[id] = true
                L = B
            elseif lv ~= nil then
                local s, err = Sync.serialize(lv)
                if not s then plan.skipped[id] = err; goto continue end
                L = s
            end
        end
        local has_remote = R[id] ~= nil or tomb[id]
        local Rv = R[id]
        local bad = Sync.newDangerous(Rv, L)
        if bad then
            -- a value from the server assigns an action that opens the network, which was not here before
            -- (Sync.DANGEROUS_ACTIONS): we do not accept it, do not overwrite the server with it
            -- and do not touch the base -- the human can set such an action themselves, on the reader
            plan.base[id] = base[id]
            plan.skipped[id] = "akcja otwierająca sieć (" .. bad .. ")"
            goto continue
        end

        if not has_remote then
            -- the server does not know this key: we send it if we have it
            if L ~= nil then plan.upload[id] = L end
            plan.base[id] = L
        elseif Rv == L then
            plan.base[id] = L
        else
            local localChanged = L ~= B
            local remoteChanged = Rv ~= B
            if localChanged and not remoteChanged then
                if L ~= nil then
                    plan.upload[id] = L
                elseif file and file.exists then
                    -- we propagate a deletion only when the file exists: a missing file
                    -- (e.g. an unused plugin) is not a user decision
                    plan.delete[#plan.delete + 1] = id
                end
                plan.base[id] = L
            else
                -- remote change (or two-sided -- the shared version wins)
                if localChanged then plan.conflicts = plan.conflicts + 1 end
                -- a tombstone from the server deletes a value that IS here (L ~= nil, because Rv ~= L):
                -- we count it toward the safeguard (Sync.suspicious); a missing file never gets here
                if Rv == nil then plan.remote_deletes = plan.remote_deletes + 1 end
                plan.apply[id] = Rv or false
                plan.base[id] = Rv
            end
        end
        ::continue::
    end
    table.sort(plan.delete)
    return plan
end

--- Safeguard: too many deletions at once = something broke (e.g. an unreadable file).
-- The same threshold in both directions (TASK-68.1): local deletions (plan.delete) and tombstones
-- from the server that would delete values present on the reader (plan.remote_deletes) -- a hostile
-- or broken server must not wipe settings in one move. allow_remote = the human
-- on the reader confirmed the deletion (applies only to tombstones from the server).
-- Returns true, deletion count, "local" | "remote" -- or false.
function Sync.suspicious(plan, base, allow_remote)
    local nbase = 0
    for _ in pairs(base) do nbase = nbase + 1 end
    if nbase < 6 then return false end
    if #plan.delete > nbase / 2 then return true, #plan.delete, "local" end
    local nr = plan.remote_deletes or 0
    if not allow_remote and nr > nbase / 2 then return true, nr, "remote" end
    return false
end

--- Applies plan.apply to local files; returns the set of changed files and the number of changes.
function Sync.applyPlan(plan, files)
    local dirty, n = {}, 0
    for id, v in pairs(plan.apply) do
        local f, segs = Sync.parseID(id)
        local val = nil
        if v then
            local err
            val, err = Sync.deserialize(v)
            if val == nil then
                plan.skipped[id] = "nieczytelna wartość z serwera: " .. tostring(err)
                plan.base[id] = nil
                goto continue
            end
        end
        files[f] = files[f] or { data = {}, exists = false }
        Sync.set(files[f].data, segs, val)
        dirty[f] = true
        n = n + 1
        ::continue::
    end
    return dirty, n
end

---------------------------------------------------------------- plugins (PC-004)
--
-- Plugin installer: pure logic. A plugin is code with full privileges,
-- so here we only compute WHAT needs to be done; main.lua asks the human for consent
-- and only then downloads, checks sha256 and swaps directories.
-- The ".koligilo" marker in a plugin directory = a plugin managed by koligilo.
-- Directories without a marker (manual, built-in) and koligilo.koplugin we do not touch.

Sync.PLUGIN_MARKER = ".koligilo"
Sync.SELF_PLUGIN = "koligilo.koplugin"

--- Whether a plugin directory name is acceptable (same as pluginDirRe in Go).
function Sync.pluginDirOK(dir)
    return type(dir) == "string" and #dir <= 72
        and dir:match("^[%w][%w%._%-]*%.koplugin$") ~= nil
        and dir:lower() ~= Sync.SELF_PLUGIN
end

local function sha_ok(s) return type(s) == "string" and #s == 64 and s:match("^[0-9a-f]+$") ~= nil end

-- URL relative to the server, without tricks (//host, .., \, control characters).
local function rel_url_ok(u)
    return type(u) == "string" and u:match("^/[%w%._%-/]+$") ~= nil
        and not u:find("//", 1, true) and not u:find("..", 1, true)
end

--- Installer plan.
-- target: list from GET /api/v1/sync (field "plugins") -- the FULL target state;
--   nil = the server gave no state (no consent / old server) → we do nothing.
-- inventory: dir → { managed = bool, sha256 = "..."? } -- state on the reader.
-- Returns { install, update, adopt, remove, conflict, invalid }; install/update/adopt elements
-- are entries from target (+ old_sha256 for update, old_version for update/adopt), remove/conflict/invalid
-- have at least dir. adopt (TASK-97) = a manual plugin from OUR directory (inv.adoptable) that the
-- server has in the target state: after confirmation on the reader it becomes managed (the old copy
-- stays as a backup); a manual one that may not be adopted (built-in, from extra_plugin_paths,
-- symlink) still yields conflict.
function Sync.pluginPlan(target, inventory)
    local plan = { install = {}, update = {}, adopt = {}, remove = {}, conflict = {}, invalid = {} }
    if type(target) ~= "table" then return plan end
    inventory = inventory or {}
    local wanted = {}
    for _, t in ipairs(target) do
        local dir = type(t) == "table" and t.dir or nil
        if type(t) ~= "table" or not Sync.pluginDirOK(dir) or not sha_ok(t.sha256) or not rel_url_ok(t.url) then
            plan.invalid[#plan.invalid + 1] = { dir = tostring(dir), sha256 = type(t) == "table" and t.sha256 or nil,
                error = "nieprawidłowy wpis wtyczki od serwera" }
        elseif wanted[dir] then
            plan.invalid[#plan.invalid + 1] = { dir = dir, sha256 = t.sha256, error = "wtyczka podana dwa razy" }
        else
            wanted[dir] = true
            local inv = inventory[dir]
            if inv == nil then
                plan.install[#plan.install + 1] = t
            elseif not inv.managed and inv.adoptable then
                local u = {}
                for k, v in pairs(t) do u[k] = v end
                u.old_version = inv.version
                plan.adopt[#plan.adopt + 1] = u
            elseif not inv.managed then
                -- a directory with this name exists but is not ours (manual/built-in)
                plan.conflict[#plan.conflict + 1] = { dir = dir, sha256 = t.sha256, name = t.name, version = t.version,
                    error = "na czytniku jest już ręcznie zainstalowana wtyczka o tej nazwie — koligilo jej nie nadpisze" }
            elseif inv.sha256 ~= t.sha256 then
                local u = {}
                for k, v in pairs(t) do u[k] = v end
                u.old_sha256, u.old_version = inv.sha256, inv.version
                plan.update[#plan.update + 1] = u
            end
        end
    end
    local dirs = {}
    for dir in pairs(inventory) do dirs[#dirs + 1] = dir end
    table.sort(dirs)
    for _, dir in ipairs(dirs) do
        local inv = inventory[dir]
        if inv.managed and not wanted[dir] and Sync.pluginDirOK(dir) then
            plan.remove[#plan.remove + 1] = { dir = dir, sha256 = inv.sha256, name = inv.name, version = inv.version }
        end
    end
    return plan
end

--- Whether the plan requires any change on the reader.
function Sync.pluginPlanEmpty(plan)
    return #plan.install == 0 and #plan.update == 0 and #plan.remove == 0 and #(plan.adopt or {}) == 0
end

--- Plan signature (to remember a refusal: we do not ask about the same thing in the background a second time).
function Sync.pluginPlanKey(plan)
    local parts = {}
    for _, k in ipairs({ "install", "update", "adopt", "remove" }) do
        for _, p in ipairs(plan[k] or {}) do parts[#parts + 1] = k .. ":" .. p.dir .. "@" .. tostring(p.sha256) end
    end
    return table.concat(parts, ",")
end

--- Results for the server: status for each plan operation (e.g. "rejected").
function Sync.pluginResults(plan, status, err)
    local out = {}
    for _, k in ipairs({ "install", "update", "adopt", "remove" }) do
        for _, p in ipairs(plan[k] or {}) do
            out[#out + 1] = { dir = p.dir, sha256 = p.sha256, action = k, status = status, error = err }
        end
    end
    return out
end

--- Whether a ZIP entry is safe: only <dir> or <dir>/…, without ..,
-- without absolute paths, backslashes, empty segments and control characters.
function Sync.pluginEntryOK(dir, path)
    if type(path) ~= "string" or path == "" or #path > 512 then return false end
    if path:find("[%c\\:]") then return false end
    local p = path:gsub("/$", "")
    if p == dir then return true end
    if p:sub(1, #dir + 1) ~= dir .. "/" then return false end
    for seg in (p .. "/"):gmatch("([^/]*)/") do
        if seg == "" or seg == "." or seg == ".." then return false end
    end
    return true
end

--- Whether a plugin directory entry may be packed into the ZIP sent to the server
-- (TASK-13, "Wyślij wtyczkę na serwer"): without symlinks and without koligilo
-- working files (the .koligilo marker -- if someone sent a managed
-- copy, it makes no sense to carry someone else's marker along with it).
-- rel: path inside the plugin directory (without the directory name, e.g. "lib/x.lua").
-- mode: "file" | "directory" | "link" | other (from lfs.attributes).
function Sync.pluginPackEntryOK(rel, mode)
    if type(rel) ~= "string" or rel == "" then return false end
    if mode ~= "file" and mode ~= "directory" then return false end
    local base = rel:match("([^/]+)$") or rel
    if base == Sync.PLUGIN_MARKER then return false end
    return true
end

-- Truncates to n bytes without splitting a UTF-8 character (fullname can be in Polish/Chinese).
local function clip_utf8(s, n)
    if #s <= n then return s end
    local cut = n
    while cut > 0 do
        local b = s:byte(cut + 1)
        if not b or b < 128 or b >= 192 then break end -- cut+1 starts a character, not its continuation
        cut = cut - 1
    end
    return s:sub(1, cut)
end

--- Origin of a plugin in the inventory (TASK-43): "builtin" (built into KOReader),
-- "manual" (uploaded by hand into the data directory) or nil when it cannot be determined.
-- The origin follows solely from WHICH DIRECTORY the entry lies in, so:
--   * the same installation and data directory (Kindle/Kobo) → nil (the server guesses by name),
--   * a plugin managed by koligilo → nil (its source is the server),
--   * lies in the data directory (also when it has a copy in the installation) → "manual",
--   * lies only in the installation directory → "builtin".
--   * lies in an extra_plugin_paths directory (TASK-65, e.g. /opt/…/plugins on the Deck) → "manual"
--     (always a manual copy: koligilo installs only into pluginRoot()).
function Sync.pluginOrigin(in_install, in_data, managed, same_dir, in_extra)
    if managed then return nil end
    if in_extra then return "manual" end
    if same_dir then return nil end
    if in_data then return "manual" end
    if in_install then return "builtin" end
    return nil
end

---------------------------------------------------------------- PluginLoader paths (TASK-65)
-- KOReader (frontend/pluginloader.lua, PluginLoader:_discover) scans:
--   1. "plugins" relative to cwd (built-in plugins, DEFAULT_PLUGIN_PATH),
--   2. extra_plugin_paths from settings.reader.lua: string or table, only EXISTING
--      directories and different from the string "plugins",
--   3. <data>/plugins/ -- ONLY when extra_plugin_paths == nil (and data ≠ "."); then
--      KOReader immediately writes { "<data>/plugins/" } as extra_plugin_paths.
-- Whoever manually entered their own path there (Steam Deck: /opt/koreader-shared/plugins/)
-- has disabled the data directory -- and koligilo installs exactly there (pluginRoot()).

--- Path for comparisons: realpath (when it exists), without trailing "/" (except "/" itself).
function Sync.pathNorm(p, realpath)
    if type(p) ~= "string" or p == "" then return nil end
    local r = realpath and realpath(p) or nil
    if type(r) ~= "string" or r == "" then r = p end
    r = r:gsub("/+$", "")
    if r == "" then r = "/" end
    return r
end

--- List of directories PluginLoader will scan, in its order. Returns a list
-- { path = <as in settings>, extra = true|nil, data = true|nil }.
-- extra = value of extra_plugin_paths (nil | string | table | garbage), data_dir =
-- DataStorage:getDataDir(), is_dir(p) → bool (injected, to test without lfs).
function Sync.pluginLookupDirs(extra, data_dir, is_dir)
    local out = { { path = "plugins", builtin = true } }
    if extra == nil then
        if data_dir and data_dir ~= "." then out[#out + 1] = { path = data_dir .. "/plugins/", data = true } end
        return out
    end
    if type(extra) == "string" then extra = { extra } end
    if type(extra) ~= "table" then return out end -- KOReader: logger.err and nothing more
    for _, p in ipairs(extra) do
        if type(p) == "string" and p ~= "plugins" and is_dir(p) then
            out[#out + 1] = { path = p, extra = true }
        end
    end
    return out
end

--- Whether the koligilo installation directory (root) is among the PluginLoader directories.
-- Returns loaded (bool) and the list of directories from extra_plugin_paths (for the inventory), already
-- normalized, without root and without the built-in directory. builtin = absolute directory
-- of built-in plugins (PluginLoader's string "plugins" resolved against its cwd).
function Sync.pluginRootStatus(root, builtin, extra, data_dir, is_dir, realpath)
    local root_n = Sync.pathNorm(root, realpath)
    local builtin_n = Sync.pathNorm(builtin, realpath)
    local loaded = root_n ~= nil and root_n == builtin_n -- Kindle/Kobo: data = KOReader directory
    local extras, seen = {}, {}
    for _, d in ipairs(Sync.pluginLookupDirs(extra, data_dir, is_dir)) do
        local n = d.builtin and builtin_n or Sync.pathNorm(d.path, realpath)
        if n and n == root_n then
            loaded = true
        elseif d.extra and n and n ~= builtin_n and not seen[n] then
            seen[n] = true
            extras[#extras + 1] = n
        end
    end
    return loaded, extras
end

--- New value of extra_plugin_paths with root appended (repair with consent, TASK-65).
-- Never removes existing paths; string → table; appends nothing when root
-- is already there (after normalization). Returns the new table and true when something was appended.
function Sync.addPluginPath(extra, root, realpath)
    local out = {}
    if type(extra) == "string" then
        out[1] = extra
    elseif type(extra) == "table" then
        for _, p in ipairs(extra) do out[#out + 1] = p end
    end
    local root_n = Sync.pathNorm(root, realpath)
    for _, p in ipairs(out) do
        if type(p) == "string" and Sync.pathNorm(p, realpath) == root_n then return out, false end
    end
    out[#out + 1] = (root:gsub("/+$", "")) .. "/"
    return out, true
end

--- A field from a plugin's _meta.lua read EXCLUSIVELY by a regular expression
-- (it is a foreign plugin's code -- never dofile/load). Only a simple literal "…"/'…',
-- also wrapped in gettext: fullname = _("X") / _ "X" (this is how KOReader's _meta.lua
-- and its plugins are written). Anything else (concatenation, a call) → nil.
function Sync.metaField(src, key, max)
    if type(src) ~= "string" then return nil end
    for _, q in ipairs({ '"', "'" }) do
        local lit = "([^" .. q .. "\n\\]*)" .. q
        local head = "%f[%w_]" .. key .. "%s*=%s*"
        local v = src:match(head .. q .. lit)
            or src:match(head .. "_%s*%(%s*" .. q .. lit)
            or src:match(head .. "_%s*" .. q .. lit)
        if v then return clip_utf8(v, max or 60) end
    end
    return nil
end

--- The .koligilo marker: simple key=value lines (no load).
function Sync.markerEncode(t)
    local lines = { "# koligilo: ten katalog jest zarządzany przez koligilo (PC-004)" }
    for _, k in ipairs({ "sha256", "name", "version" }) do
        if t[k] then lines[#lines + 1] = k .. "=" .. tostring(t[k]):gsub("[%c]", " ") end
    end
    return table.concat(lines, "\n") .. "\n"
end

function Sync.markerDecode(s)
    local t = {}
    for line in (s or ""):gmatch("[^\n]+") do
        local k, v = line:match("^(%w+)=(.*)$")
        if k == "sha256" then
            if sha_ok(v) then t.sha256 = v end
        elseif k == "name" or k == "version" then
            t[k] = v:sub(1, 60)
        end
    end
    return t
end

---------------------------------------------------------------- fonts (PC-018, TASK-36)
--
-- Fonts are data, not code: after a one-time consent in the menu we install them without
-- asking about each one, but only into <data>/fonts/koligilo/ and only so that
-- we touch files entered in the ".koligilo-fonts" manifest (manually added
-- fonts, also in this directory, we never overwrite or delete).

-- lowercase → the name as it lies on disk / in the manifest (with two spellings the
-- first in alphabetical order wins, so the result does not depend on pairs order)
local function lower_index(t)
    local idx = {}
    local names = {}
    for n in pairs(t) do names[#names + 1] = n end
    table.sort(names)
    for _, n in ipairs(names) do
        local l = n:lower()
        if idx[l] == nil then idx[l] = n end
    end
    return idx
end

Sync.FONT_DIR = "fonts/koligilo"           -- relative to KOReader's data directory
Sync.FONT_MANIFEST = ".koligilo-fonts"
Sync.FONT_MAX_SIZE = 40 * 1024 * 1024      -- same as fontMaxSize in Go
Sync.FONT_MAX_BATCH = 150 * 1024 * 1024    -- how many bytes we download in one sync

--- Font file name (like fontNameRe in Go): no path, no "..", sfnt extension.
function Sync.fontNameOK(name)
    if type(name) ~= "string" or #name > 100 or name:find("..", 1, true) then return false end
    if not name:match("^[%w][%w ._+()%-]*$") then return false end
    local ext = name:match("%.(%w+)$")
    ext = ext and ext:lower()
    return ext == "ttf" or ext == "otf" or ext == "ttc" or ext == "otc"
end

--- File header: TrueType, OpenType/CFF, "true" or a collection; collections only as .ttc/.otc.
function Sync.fontMagicOK(name, head)
    if type(head) ~= "string" or #head < 4 then return false end
    local m = head:sub(1, 4)
    local coll = m == "ttcf"
    if not (coll or m == "\0\1\0\0" or m == "OTTO" or m == "true") then return false end
    local ext = (name:match("%.(%w+)$") or ""):lower()
    return coll == (ext == "ttc" or ext == "otc")
end

--- Manifest: file=sha256 lines (no load).
function Sync.fontManifestEncode(m)
    local files = {}
    for f in pairs(m) do files[#files + 1] = f end
    table.sort(files)
    local lines = { "# koligilo: czcionki z tej listy są zarządzane przez koligilo (PC-018)" }
    for _, f in ipairs(files) do lines[#lines + 1] = f .. "=" .. m[f] end
    return table.concat(lines, "\n") .. "\n"
end

function Sync.fontManifestDecode(s)
    local m = {}
    for line in (s or ""):gmatch("[^\n]+") do
        local f, sha = line:match("^(.-)=(%x+)$")
        if f and Sync.fontNameOK(f) and sha_ok(sha) then m[f] = sha end
    end
    return m
end

--- Font sync plan.
-- target: list from GET /api/v1/sync (field "fonts") -- the FULL target state;
--   nil = the server gave no state (no consent / old server) → we do nothing.
-- managed: file → sha256 from the manifest; present: file → size (what actually lies in the directory).
-- Returns { install, update, remove, conflict, invalid, deferred }:
--   install/update are entries from target (+ old_sha256), remove has file and sha256,
--   conflict: a file with this name lies in our directory outside the manifest (we do not overwrite),
--   deferred: the per-sync download budget was exceeded (the rest at the next one).
function Sync.fontPlan(target, managed, present)
    local plan = { install = {}, update = {}, remove = {}, conflict = {}, invalid = {}, deferred = {} }
    if type(target) ~= "table" then return plan end
    managed, present = managed or {}, present or {}
    -- TASK-70: on FAT/exFAT (Kindle, Kobo, SD cards) and in macOS "Foo.ttf" and "foo.ttf" are one file,
    -- so we compare names case-insensitively (managedL/presentL: lowercase → name from disk).
    local managedL, presentL = lower_index(managed), lower_index(present)
    local wanted, budget = {}, Sync.FONT_MAX_BATCH
    local function take(list, t)
        local size = tonumber(t.size) or 0
        if size > budget then
            plan.deferred[#plan.deferred + 1] = t
        else
            budget = budget - size
            list[#list + 1] = t
        end
    end
    for _, t in ipairs(target) do
        local file = type(t) == "table" and t.file or nil
        local size = type(t) == "table" and tonumber(t.size) or nil
        local lc = type(file) == "string" and file:lower() or nil
        if type(t) ~= "table" or not Sync.fontNameOK(file) or not sha_ok(t.sha256) or not rel_url_ok(t.url)
            or not size or size < 12 or size > Sync.FONT_MAX_SIZE then
            plan.invalid[#plan.invalid + 1] = { file = tostring(file), sha256 = type(t) == "table" and t.sha256 or nil,
                error = "nieprawidłowy wpis czcionki od serwera" }
        elseif wanted[lc] then
            plan.invalid[#plan.invalid + 1] = { file = file, sha256 = t.sha256, error = "czcionka podana dwa razy" }
        else
            wanted[lc] = true
            local mname, pname = managedL[lc], presentL[lc]
            if mname == nil then
                if pname ~= nil then
                    plan.conflict[#plan.conflict + 1] = { file = file, sha256 = t.sha256,
                        error = "w katalogu czcionek koligilo leży już plik o tej nazwie, którego koligilo nie dodało — nie nadpisuję" }
                else
                    take(plan.install, t)
                end
            elseif mname ~= file then
                -- the same file from FAT/macOS's point of view, a different spelling: we do not rename silently
                plan.invalid[#plan.invalid + 1] = { file = file, sha256 = t.sha256,
                    error = "czcionka o tej nazwie jest już zainstalowana (" .. mname .. ") — różni się tylko wielkością liter" }
            elseif present[file] == nil then
                take(plan.install, t) -- the file vanished from disk, the manifest remained
            elseif managed[file] ~= t.sha256 or present[file] ~= size then
                local u = {}
                for k, v in pairs(t) do u[k] = v end
                u.old_sha256 = managed[file]
                take(plan.update, u)
            end
        end
    end
    local files = {}
    for f in pairs(managed) do files[#files + 1] = f end
    table.sort(files)
    for _, f in ipairs(files) do
        if not wanted[f:lower()] then plan.remove[#plan.remove + 1] = { file = f, sha256 = managed[f] } end
    end
    return plan
end

function Sync.fontPlanEmpty(plan)
    return #plan.install == 0 and #plan.update == 0 and #plan.remove == 0
end

---------------------------------------------------------------- dictionaries (PC-020, TASK-55)
--
-- A StarDict dictionary is data, not code -- provided it contains no
-- <dictionary>.lua file (KOReader executes it as code). There is one consent, in the reader menu;
-- we install only into <data>/data/dict/koligilo/<name>/ and touch only
-- directories entered in the ".koligilo-dicts" manifest. A manually added dictionary
-- (even with the same name) we neither overwrite nor delete.

Sync.DICT_DIR = "data/dict/koligilo"           -- relative to KOReader's data directory
Sync.DICT_MANIFEST = ".koligilo-dicts"
Sync.DICT_MAX_ZIP = 300 * 1024 * 1024          -- same as dictMaxZip in Go
Sync.DICT_MAX_UNPACKED = 1500 * 1024 * 1024    -- same as dictMaxUnpacked
Sync.DICT_MAX_FILES = 5000                     -- same as dictMaxFiles
Sync.DICT_SYNC_BUDGET = 150 * 1024 * 1024      -- how many bytes of ZIPs we download in one sync

--- Dictionary directory name (a byte-level mirror of checkDictName from dicts.go):
-- UTF-8 up to 96 characters, no control characters, / \ : * ? " < > |, no "..", no leading dot
-- and no trailing dot/space, no double space. Non-ASCII letters
-- are let through (the server decides) -- what matters is that no byte turns the name into a path.
function Sync.dictNameOK(name)
    if type(name) ~= "string" or name == "" or #name > 96 * 4 then return false end
    if name:find("..", 1, true) or name:find("  ", 1, true) then return false end
    if name:find('[%c/\\:*?"<>|]') then return false end
    if name:find("\194[\128-\159]") then return false end -- C1 control characters
    local first, last = name:sub(1, 1), name:sub(-1)
    if first == "." or first == " " or last == "." or last == " " then return false end
    local i, n, len = 1, 0, #name
    while i <= len do
        local b = name:byte(i)
        local extra
        if b < 0x80 then
            if not string.char(b):match("[%w ._+()'&,%-%[%]{}]") then return false end
            extra = 0
        elseif b >= 0xC2 and b <= 0xDF then extra = 1
        elseif b >= 0xE0 and b <= 0xEF then extra = 2
        elseif b >= 0xF0 and b <= 0xF4 then extra = 3
        else return false end
        for k = 1, extra do
            local c = name:byte(i + k)
            if not c or c < 0x80 or c > 0xBF then return false end
        end
        i, n = i + extra + 1, n + 1
        if n > 96 then return false end
    end
    return true
end

--- A dictionary ZIP entry: only <name>/… (rules as for plugins: no .., backslashes, control characters)
-- and path components safe on FAT/NTFS/Android: no : * ? " < > |, no trailing dot or space
-- (on FAT "x.lua." and "x.lua " end up as x.lua, i.e. code executed by KOReader).
-- false = the whole installation of this dictionary aborted, nothing lands on disk. The server does the same,
-- but is not a trust boundary.
function Sync.dictEntryOK(name, path)
    if not Sync.dictNameOK(name) or not Sync.pluginEntryOK(name, path) then return false end
    for seg in (path:gsub("/$", "") .. "/"):gmatch("([^/]*)/") do
        if seg:find('[:*?"<>|]') or seg:find("[%. ]$") then return false end
    end
    return true
end

local DICT_KEEP_EXT = {
    ifo = true, idx = true, dict = true, syn = true, css = true,
    png = true, jpg = true, jpeg = true, gif = true, svg = true, webp = true, bmp = true,
    ogg = true, oga = true, opus = true, mp3 = true, wav = true,
    woff = true, woff2 = true, ttf = true, otf = true,
    txt = true, md = true,
}
-- extensionless files with a license (CC BY-SA attribution); KOReader does not read them
local DICT_KEEP_NAME = {
    license = true, licence = true, copying = true, notice = true,
    attribution = true, readme = true, authors = true,
}
local DICT_KEEP_SUFFIX = { ".idx.gz", ".dict.dz", ".syn.dz", ".syn.gz" }

--- Whether a dictionary file may be unpacked: a whitelist of extensions (like dictKeepExt in dicts.go).
-- The rest (code, unknown formats) is skipped. The list must match dictFileKept in dicts.go. KOReader executes <dictionary>.lua as
-- code, so no ".lua" variant (letter case, .lua.gz, trailing dot/space) passes.
function Sync.dictEntryKeep(path)
    if type(path) ~= "string" then return false end
    local base = (path:match("([^/]*)$") or ""):lower()
    if base == "" or base:find("%.lua[%. ]*$") or base:find("%.lua%.") then return false end
    for _, suf in ipairs(DICT_KEEP_SUFFIX) do
        if base:sub(-#suf) == suf then return true end
    end
    if DICT_KEEP_NAME[base] then return true end
    local ext = base:match("%.([^%.]+)$")
    return ext ~= nil and DICT_KEEP_EXT[ext] == true
end

--- An entry to skip when unpacking (the inverse of the whitelist).
function Sync.dictEntrySkip(path) return not Sync.dictEntryKeep(path) end

--- Manifest: name=sha256 lines (no load).
function Sync.dictManifestEncode(m)
    local names = {}
    for n in pairs(m) do names[#names + 1] = n end
    table.sort(names)
    local lines = { "# koligilo: słowniki z tej listy są zarządzane przez koligilo (PC-020)" }
    for _, n in ipairs(names) do lines[#lines + 1] = n .. "=" .. m[n] end
    return table.concat(lines, "\n") .. "\n"
end

function Sync.dictManifestDecode(s)
    local m = {}
    for line in (s or ""):gmatch("[^\n]+") do
        local n, sha = line:match("^(.-)=(%x+)$")
        if n and Sync.dictNameOK(n) and sha_ok(sha) then m[n] = sha end
    end
    return m
end

--- Dictionary sync plan.
-- target: list from GET /api/v1/sync (field "dicts") -- the FULL target state;
--   nil = the server gave no state (no consent / old server) → we do nothing.
-- managed: name → sha256 from the manifest; present: name → true (the directory actually exists).
-- Returns { install, update, remove, forget, conflict, invalid, deferred }:
--   install/update are entries from target (update + old_sha256), remove = managed directories to
--   delete, forget = manifest entries without a directory (manifest cleanup only),
--   conflict: a directory with this name lies outside the manifest (we do not overwrite),
--   deferred: the per-sync download budget exceeded (the rest next time).
-- The budget counts ZIP sizes; the first dictionary in a sync may be downloaded even if larger
-- than the budget (otherwise a large dictionary would never get through).
function Sync.dictPlan(target, managed, present)
    local plan = { install = {}, update = {}, remove = {}, forget = {}, conflict = {}, invalid = {}, deferred = {} }
    if type(target) ~= "table" then return plan end
    managed, present = managed or {}, present or {}
    -- TASK-70: names are case-insensitive (FAT/exFAT, macOS) -- as in Sync.fontPlan
    local managedL, presentL = lower_index(managed), lower_index(present)
    local wanted, used = {}, 0
    local function take(list, t)
        local size = tonumber(t.size) or 0
        if used > 0 and used + size > Sync.DICT_SYNC_BUDGET then
            plan.deferred[#plan.deferred + 1] = t
        else
            used = used + size
            list[#list + 1] = t
        end
    end
    for _, t in ipairs(target) do
        local name = type(t) == "table" and t.name or nil
        local size = type(t) == "table" and tonumber(t.size) or nil
        local unpacked = type(t) == "table" and tonumber(t.unpacked) or nil
        local nameOK = Sync.dictNameOK(name)
        local lc = nameOK and name:lower() or nil
        local dup = nameOK and wanted[lc]
        -- a bad entry with a valid name is also "wanted": a server error must not delete an installed one
        if nameOK then wanted[lc] = true end
        if dup then
            plan.invalid[#plan.invalid + 1] = { name = name, sha256 = t.sha256, error = "słownik podany dwa razy" }
        elseif type(t) ~= "table" or not nameOK or not sha_ok(t.sha256) or not rel_url_ok(t.url)
            or not size or size < 1 or size > Sync.DICT_MAX_ZIP
            or not unpacked or unpacked < 0 or unpacked > Sync.DICT_MAX_UNPACKED then
            plan.invalid[#plan.invalid + 1] = { name = tostring(name), sha256 = type(t) == "table" and t.sha256 or nil,
                error = "nieprawidłowy wpis słownika od serwera" }
        elseif managedL[lc] == nil then
            if presentL[lc] then
                plan.conflict[#plan.conflict + 1] = { name = name, sha256 = t.sha256,
                    error = "w katalogu słowników koligilo leży już katalog o tej nazwie, którego koligilo nie dodało — nie nadpisuję" }
            else
                take(plan.install, t)
            end
        elseif managedL[lc] ~= name then
            plan.invalid[#plan.invalid + 1] = { name = name, sha256 = t.sha256,
                error = "słownik o tej nazwie jest już zainstalowany (" .. managedL[lc] .. ") — różni się tylko wielkością liter" }
        elseif not present[name] then
            take(plan.install, t) -- the directory vanished from disk, the manifest remained
        elseif managed[name] ~= t.sha256 then
            local u = {}
            for k, v in pairs(t) do u[k] = v end
            u.old_sha256 = managed[name]
            take(plan.update, u)
        end
    end
    local names = {}
    for n in pairs(managed) do names[#names + 1] = n end
    table.sort(names)
    for _, n in ipairs(names) do
        if not wanted[n:lower()] then
            local list = present[n] and plan.remove or plan.forget
            list[#list + 1] = { name = n, sha256 = managed[n] }
        end
    end
    return plan
end

function Sync.dictPlanEmpty(plan)
    return #plan.install == 0 and #plan.update == 0 and #plan.remove == 0 and #plan.forget == 0
end

---------------------------------------------------------------- HTTP responses (TASK-70)

Sync.RESPONSE_MAX = 16 * 1024 * 1024 -- upper limit of a JSON response from the server (request in main.lua)

--- An ltn12-style sink collecting chunks into `chunks` with a hard size limit; when exceeded it
-- returns nil, error (LuaSocket then aborts the request). A hostile server will not clog the reader's memory.
function Sync.limitedSink(chunks, limit)
    local size = 0
    return function(chunk)
        if chunk == nil then return 1 end
        size = size + #chunk
        if size > limit then return nil, "odpowiedź serwera jest za duża" end
        chunks[#chunks + 1] = chunk
        return 1
    end
end

--- Where the redirect `location` from address `url` leads and whether the token may be sent there.
-- The token goes on only to the same host (and port) without a downgrade from https to http. Returns
-- the new address, token_ok -- or nil for garbage (control characters, a different scheme).
-- Redirect codes that GET follows (TASK-85: also 308).
Sync.REDIRECT_CODES = { [301] = true, [302] = true, [303] = true, [307] = true, [308] = true }

--- The redirect target address to show a human (TASK-85): scheme and host[:port]
-- without a path, without control characters, at most 80 characters; nil when it cannot be determined.
function Sync.redirectLabel(url, location)
    local new = Sync.redirectURL(url, location)
    if not new then return nil end
    local scheme, hostport = new:match("^(https?)://([^/?#]+)")
    if not scheme then return nil end
    hostport = hostport:gsub("[%c%s]", ""):gsub("^.*@", "")
    if hostport == "" then return nil end
    return (scheme .. "://" .. hostport):sub(1, 80)
end

function Sync.redirectURL(url, location)
    if type(url) ~= "string" or type(location) ~= "string" or location:find("%c") or location == "" then return nil end
    local scheme, hostport, path = url:match("^(https?)://([^/?#]+)(.*)$")
    if not scheme then return nil end
    local new
    if location:match("^https?://") then new = location
    elseif location:sub(1, 2) == "//" then new = scheme .. ":" .. location
    elseif location:sub(1, 1) == "/" then new = scheme .. "://" .. hostport .. location
    else
        local dir = path:match("^([^?#]*/)") or "/"
        new = scheme .. "://" .. hostport .. dir .. location
    end
    local s2, h2 = new:match("^(https?)://([^/?#]+)")
    if not s2 then return nil end
    local keep = h2:lower() == hostport:lower() and not (scheme == "https" and s2 == "http")
    return new, keep
end

--- Whether a 401 response may be taken as "this device was disconnected in the panel" (and delete the token).
-- Only without a redirect on the way and with JSON in the shape of a koligilo error ({"error": "…"}):
-- a Wi-Fi portal, a proxy or a foreign page after a redirect can also answer 401.
function Sync.tokenRevoked(code, data, redirected)
    return code == 401 and not redirected and type(data) == "table" and type(data.error) == "string"
end

---------------------------------------------------------------- server migration

-- A host on a private network / Tailscale / mDNS -- there http is acceptable
-- (a computer at home), because the token does not leave in clear text to the internet.
local function private_host(host)
    if host == "localhost" or host:match("%.local$") or host:match("%.ts%.net$") then return true end
    local a, b = host:match("^(%d+)%.(%d+)%.%d+%.%d+$")
    a, b = tonumber(a), tonumber(b)
    if not a then return false end
    return a == 10 or a == 127 or (a == 192 and b == 168) or (a == 172 and b >= 16 and b <= 31)
        or (a == 100 and b >= 64 and b <= 127)
end

--- A private / Tailscale / mDNS host (regardless of letter case) where http is acceptable.
-- Mirror in Go: readerPrivateHost (readerurl.go, TASK-84).
function Sync.privateHost(host)
    return type(host) == "string" and private_host(host:lower()) or false
end

--- Addresses to try for an address typed by hand (TASK-84), in order:
-- with a protocol -- only that one, if it passes Sync.pairServerURL; without a protocol -- first
-- https, and http only for a private host (otherwise an https failure would shift the token
-- and the whole sync to clear text on the internet). An empty list = an unacceptable address.
function Sync.manualCandidates(input)
    if type(input) ~= "string" then return {} end
    local s = input:gsub("%s", ""):gsub("/+$", "")
    if s == "" then return {} end
    local out = {}
    if s:match("^[%a][%w+.-]*://") then
        out[1] = Sync.pairServerURL(s)
        return out
    end
    for _i, scheme in ipairs({ "https://", "http://" }) do
        local u = Sync.pairServerURL(scheme .. s)
        if u then out[#out + 1] = u end
    end
    return out
end

--- Server address to save when pairing (TASK-68.1): from a LAN reply
-- ("koligilo;<address>") or from the rendezvous point. Rules like Sync.movedURL without the
-- old address: http(s)://host[:port][/path], no login, queries or fragments,
-- http only to a private / Tailscale / .local address. Returns the address or nil.
function Sync.pairServerURL(u)
    return Sync.movedURL(nil, u)
end

--- Host[:port] of the server address -- this is what we show the human for confirmation.
function Sync.serverLabel(u)
    if type(u) ~= "string" then return "?" end
    local scheme, hostport = u:match("^(https?)://([^/]+)")
    if not hostport then return u end
    -- http is clear text: let that be visible when confirming
    return scheme == "http" and ("http://" .. hostport) or hostport
end

-- The old server answers 410 {moved_to} after the data migration (TASK-15).
-- Returns the new address or nil when it is unacceptable: only
-- http(s)://host[:port][/path], no login, queries or fragments; http
-- only when the old address was also http or the new host is private
-- (an https server cannot shift the token to clear text on the internet).
function Sync.movedURL(old, new)
    if type(new) ~= "string" or #new > 300 then return nil end
    new = new:gsub("/+$", "")
    local scheme, host, rest = new:match("^(https?)://([%w%.%-]+)(.*)$")
    if not scheme then return nil end
    local port, path = rest:match("^:(%d+)(.*)$")
    if port then
        port = tonumber(port)
        if port < 1 or port > 65535 then return nil end
    else
        path = rest
    end
    if path ~= "" and not path:match("^/[%w%-%._~/]*$") then return nil end
    if new == old then return nil end
    if scheme == "http" then
        local old_scheme = type(old) == "string" and old:match("^(https?)://")
        if old_scheme ~= "http" and not private_host(host:lower()) then return nil end
    end
    return new
end

-- Plugin self-update (TASK-39, PC-019) -----------------------------------
-- The server gives only the version, sha256 and size; the zip always lies at a single,
-- fixed address. We update only to a HIGHER version (no downgrade).
Sync.SELF_UPDATE_URL = "/koligilo.koplugin.zip"
-- beta channel (TASK-98): the server serves the plugin beta at a separate, equally fixed address
Sync.SELF_UPDATE_BETA_URL = "/koligilo.koplugin.beta.zip"
Sync.SELF_MAX_ZIP = 2 * 1024 * 1024 -- the plugin weighs about 0.2 MB; more is not our file

--- "0.8.1" → {0, 8, 1, 0}; "0.14.0-beta.2" → {0, 14, 0, 2} (fourth element = beta number,
-- 0 = stable release; TASK-98); anything else (other suffixes, "v", empty, beta.0) → nil.
-- Mirror of updParseVersion in selfupdate.go.
function Sync.versionParse(v)
    if type(v) ~= "string" or #v > 30 then return nil end
    local a, b, c, rest = v:match("^(%d%d?%d?%d?)%.(%d%d?%d?%d?)%.(%d%d?%d?%d?)(.*)$")
    if not a then return nil end
    local beta = 0
    if rest ~= "" then
        local n = rest:match("^%-beta%.(%d%d?%d?)$")
        if not n or tonumber(n) == 0 then return nil end
        beta = tonumber(n)
    end
    return { tonumber(a), tonumber(b), tonumber(c), beta }
end

--- Whether `new` is strictly newer than `cur`. An unrecognized number = no. For the same X.Y.Z
-- stable is newer than any beta, and beta.N than beta.M for N > M.
function Sync.versionNewer(new, cur)
    local n, c = Sync.versionParse(new), Sync.versionParse(cur)
    if not n or not c then return false end
    for i = 1, 3 do
        if n[i] ~= c[i] then return n[i] > c[i] end
    end
    if n[4] == c[4] then return false end
    if n[4] == 0 then return true end
    if c[4] == 0 then return false end
    return n[4] > c[4]
end

--- Whether it is worth silently syncing after the device wakes up (TASK-44). All
-- conditions at once: paired, auto_sync on, the network is ALREADY up (we never turn on Wi-Fi),
-- there has already been a sync (the first only manually) and the threshold since the last one has passed.
function Sync.shouldSyncOnResume(paired, auto_sync, online, last_sync, now, min_interval)
    if not paired or not auto_sync or not online then return false end
    if type(last_sync) ~= "number" or type(now) ~= "number" then return false end
    return Sync.intervalPassed(last_sync, now, min_interval)
end

--- Pairing polling: whether this many network errors in a row mean "the reader has no network" (TASK-85).
function Sync.netDown(fails)
    return type(fails) == "number" and fails >= 3
end

--- Whether the threshold since the last sync has passed. A clock set back into the past (now <
-- last_sync: flat battery, corrected date) counts as "passed" -- otherwise the
-- automation would stay silent until the clock catches up with the old date (TASK-81).
function Sync.intervalPassed(last_sync, now, min_interval)
    if type(last_sync) ~= "number" or type(now) ~= "number" then return false end
    local d = now - last_sync
    return d < 0 or d >= (min_interval or 0)
end

--- Response to pairing start (POST /api/v1/pair or /api/v1/rv): id and code must be
-- non-empty strings -- they then go into the polling address and the code window.
function Sync.pairStartOK(data)
    return type(data) == "table" and type(data.id) == "string" and data.id:match("^[%w%-_]+$") ~= nil
        and #data.id <= 128 and type(data.code) == "string" and data.code ~= "" and #data.code <= 32
        and not data.code:find("%c")
end

--- Validity time of a code from the server response in seconds; garbage → 600, range 30 s – 1 h.
function Sync.pairTTL(v)
    v = tonumber(v)
    if not v or v ~= v then return 600 end
    return math.max(30, math.min(3600, math.floor(v)))
end

--- Update pointer from the server (remote.self_update) → {version, sha256, url,
-- size} or nil. Second result: the reason when the pointer is faulty (nil without a reason =
-- everything is fine, there is just nothing newer). `allow_beta`: the reader itself chose the beta channel;
-- without it a version with -beta.N is rejected (the choice of the stable channel must be respected also when
-- the server points to a beta on its own).
function Sync.selfUpdateInfo(info, current, allow_beta)
    if type(info) ~= "table" then return nil end
    local parsed = Sync.versionParse(info.version)
    if not parsed then return nil, "zły numer wersji" end
    if parsed[4] ~= 0 and not allow_beta then return nil, "wersja beta przy kanale stabilnym" end
    if not Sync.versionNewer(info.version, current) then return nil end
    if not sha_ok(info.sha256) then return nil, "zła suma sha256" end
    if info.url ~= Sync.SELF_UPDATE_URL and info.url ~= Sync.SELF_UPDATE_BETA_URL then
        return nil, "nieoczekiwany adres pliku"
    end
    local size = tonumber(info.size)
    if not size or size < 1 or size > Sync.SELF_MAX_ZIP then return nil, "zły rozmiar pliku" end
    return { version = info.version, sha256 = info.sha256, url = info.url, size = size }
end

--- The parent directory in which koligilo.koplugin lies, from `debug.getinfo(1,"S").source`
-- of the main.lua file ("@/…/plugins/koligilo.koplugin/main.lua"). A different directory name
-- (a manual copy under another name) = nil: then we do not update.
function Sync.selfParentDir(source)
    if type(source) ~= "string" then return nil end
    return source:match("^@(.+)/koligilo%.koplugin/main%.lua$")
end

-- The `screen` sync parameter: resolution, ppi and whether the screen is color,
-- e.g. "1404x1872@227,c". From this the panel builds a page preview for a new reader
-- without knowing its model. Ranges as in parseScreen in Go (improbable
-- numbers are skipped instead of sent: the server would reject them anyway).
function Sync.screenParam(w, h, dpi, color)
    w, h, dpi = tonumber(w), tonumber(h), tonumber(dpi)
    if not (w and h and dpi) then return nil end
    w, h, dpi = math.floor(w + 0.5), math.floor(h + 0.5), math.floor(dpi + 0.5)
    if w < 200 or w > 10000 or h < 200 or h > 10000 or dpi < 50 or dpi > 1000 then return nil end
    return string.format("%dx%d@%d%s", w, h, dpi, color and ",c" or "")
end

--- KOReader events with which, after sync, koligilo merges the shared databases
--- (reading statistics and vocabulary builder). Sent WITHOUT an argument they trigger a silent merge
--- (statistics.koplugin / vocabbuilder.koplugin: `interactive` = nil), so they do not cover
--- the page. Without a cloud account set up both events do nothing.
--- Only with consent from the reader (`allowed`) and only when the sync did not change settings:
--- after changes KOReader asks for a restart anyway, and the merge will start at the next sync.
function Sync.mergeEvents(allowed, changed)
    if not allowed or (changed or 0) > 0 then return {} end
    return { "SyncBookStats", "SyncVocabBuilder" }
end

--- Event for downloading Wallabag articles after sync (TASK-45). Unlike
--- `mergeEvents` it is NOT silent: Wallabag:onSynchronizeWallabag shows progress windows and
--- a final "Sync finished" with no time limit, blocking the screen. Hence only with consent from the reader
--- (`allowed`), when the sync did not change settings and only outside a book (`reading`):
--- while reading nothing happens and nothing is queued for later.
function Sync.wallabagEvent(allowed, changed, reading)
    if not allowed or reading or (changed or 0) > 0 then return nil end
    return "SynchronizeWallabag"
end

--- Remembered sync hold (TASK-50): `{at, deleted}` in the plugin settings.
--- Returns the number of settings to report to the server (an integer 1..1000000) or nil -- a broken
--- or hand-modified entry must not produce garbage in the request.
function Sync.blockedCount(rec)
    if type(rec) ~= "table" then return nil end
    local n = rec.deleted
    if type(n) ~= "number" or n ~= math.floor(n) or n < 1 or n > 1000000 then return nil end
    return n
end

--- Entry to remember when the safeguard holds the sync (`deleted` = how many settings vanished).
function Sync.blockedRecord(deleted, now, kind)
    local rec = { at = now, deleted = deleted }
    if not Sync.blockedCount(rec) then return nil end
    -- TASK-70: where the deletions came from -- "remote" = tombstones from the server (otherwise: vanished from the reader)
    if kind == "remote" then rec.kind = "remote" end
    return rec
end

--- Kind of hold stored in the record: "remote" or nil (vanished locally).
function Sync.blockedKind(rec)
    if type(rec) == "table" and rec.kind == "remote" then return "remote" end
    return nil
end

--- Pairing code to display: 8 characters → "ABCD EFGH", 6 digits → "123 456" (TASK-71).
function Sync.prettyCode(code)
    code = tostring(code or "")
    local half = (#code == 8) and 4 or 3
    return code:sub(1, half) .. " " .. code:sub(half + 1)
end

--- Whether to show the one-time notice about consents (TASK-46): once, and never in a silent sync
--- (we do not cover reading with a window nobody ordered).
function Sync.consentsHintDue(already_shown, silent)
    return not already_shown and not silent
end

return Sync

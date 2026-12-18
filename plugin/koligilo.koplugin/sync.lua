--[[--
Czysta logika synchronizacji koligilo — bez zależności od KOReadera
(testowana poza czytnikiem: tests/sync_test.lua, Lua 5.1–5.4 / LuaJIT).

Model: każda synchronizowana wartość ma ID
    "<plik>|<ścieżka.z.kropkami>"   (wpis Key)
    "<plik>#<klucz top-level>"      (wpis Prefix — bez dzielenia po kropkach)
a jej treść to deterministyczny literał Lua (serialize). Scalanie trójstronne:
L (lokalnie) / B (baza z ostatniej synchronizacji) / R (serwer).
--]]--

local Sync = {}

-- Twarda czarna lista: tych kluczy NIGDY nie czytamy ani nie zapisujemy,
-- nawet gdyby serwer (albo błędny katalog) ich zażądał. Klucz = plik,
-- wartość = zbiór ścieżek (dopasowanie po pierwszym segmencie LUB całej ścieżce).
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
        -- TASK-68.1: klucze, którymi wrogi serwer otworzyłby czytnik na sieć albo podmienił
        -- źródło kodu (nazwy z KOReadera v2026.07.2):
        -- SSH.koplugin: autostart serwera SSH, logowanie bez hasła, wyłączenie „tylko klucze”
        SSH_autostart = true, SSH_allow_no_password = true, SSH_key_only_auth = true,
        SSH_force_kill_clients = true,
        -- otamanager.lua: skąd pobierać aktualizacje KOReadera (paczka OTA to kod)
        ota_server = true, ota_channel = true,
        -- network/manager.lua: pośrednik HTTP dla całego ruchu (podsłuch, podmiana pobrań)
        http_proxy = true, http_proxy_enabled = true,
        -- terminal.koplugin: program uruchamiany jako powłoka terminala
        terminal_shell = true,
        -- calibre.koplugin: połączenie bezprzewodowe (serwer, który wgrywa pliki na czytnik)
        calibre_wireless = true, calibre_wireless_url = true,
        -- pluginloader.lua: które wtyczki się wczytują (włączenie wyłączonej = ładowanie kodu)
        plugins_disabled = true, plugins_disable_external = true,
    },
    ["settings/wallabag.lua"] = { ["wallabag.directory"] = true, ["wallabag.access_token"] = true,
        ["wallabag.token_expiry"] = true },
    ["settings/koligilo.lua"] = { ["*"] = true },
    -- network/manager.lua: zapisane sieci Wi-Fi z hasłami (dopisana sieć = automatyczne
    -- łączenie z cudzym punktem dostępu)
    ["settings/network.lua"] = { ["*"] = true },
}
-- prefiksy kluczy top-level zależnych od platformy (i, od TASK-68.1, przyszłych kluczy
-- SSH i OTA — te same powody co wyżej)
Sync.DEVICE_PREFIXES = { "android_", "autowarmth_", "external_keyboard_", "SSH_", "ota_" }

---------------------------------------------------------------- serializacja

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

--- Deterministyczny literał Lua (posortowane klucze). nil, err dla typów nieprzenośnych.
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

--- Parser DOKŁADNIE formatu serialize — bez load(): dane z serwera nigdy nie są kodem.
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
            -- 1e999 → inf, a dump KOReadera zapisałby „inf”/„-inf”, czyli nieczytelny plik
            -- ustawień (TASK-68.1). serialize i tak takich liczb nie produkuje.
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

---------------------------------------------------------------- ścieżki

local function split(path)
    local out = {}
    for seg in path:gmatch("[^.]+") do out[#out + 1] = seg end
    return out
end

--- Rozbija ID na (plik, ścieżka-segmenty, surowy klucz, true dla wpisu Prefix) — nil dla śmieci.
function Sync.parseID(id)
    if type(id) ~= "string" then return nil end
    -- rozstrzyga PIERWSZY separator po nazwie pliku (TASK-81): wpis Prefix o nazwie
    -- z kreską („plik#a|b”) był brany za wpis Key pliku „plik#a” i po cichu pomijany
    local f, sep, k = id:match("^([^|#]*)([|#])(.+)$")
    if not f then return nil end
    if sep == "|" then return f, split(k), k, false end
    return f, { k }, k, true
end

--- Biała lista plików ustawień (TASK-68.1). Nazwa pliku ląduje w KOReaderze w nagłówku
-- „-- <ścieżka>\n” (util.writeToFile przy LuaSettings:flush), a plik jest potem czytany
-- przez dofile — znak nowej linii w nazwie zrobiłby z reszty nazwy kod. Dlatego tylko
-- settings.reader.lua i settings/<małe litery, cyfry, _ ->.lua: bez kropek (żadnych ./ i ../),
-- bez podkatalogów i bez wielkich liter (na FAT „settings/Koligilo.lua” to settings/koligilo.lua,
-- co ominęłoby DEVICE_KEYS). Mieszczą się w tym wszystkie pliki z catalog.go, stary kosync
-- (settings.reader.lua) i settings/kopad_device.lua.
function Sync.fileOK(f)
    if type(f) ~= "string" then return false end
    return f == "settings.reader.lua" or f:match("^settings/[a-z0-9_%-]+%.lua$") ~= nil
end

--- Czy plik wolno w ogóle otworzyć: biała lista i brak blokady całego pliku ("*").
function Sync.fileAllowed(f)
    if not Sync.fileOK(f) then return false end
    local deny = Sync.DEVICE_KEYS[f]
    return not (deny and deny["*"])
end

-- Czy klucz trafia w zablokowaną ścieżkę: ta sama, jej potomek (a.b.c pod a.b) albo
-- PRZODEK (cała tabela „wallabag” zawiera wallabag.access_token). Wpis Prefix to cała
-- wartość klucza top-level, więc blokuje go każda zablokowana ścieżka pod tym kluczem.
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
    -- znaki sterujące nigdzie w ID (nowa linia w nazwie pliku = kod, patrz Sync.fileOK)
    if type(id) ~= "string" or id:find("%c") then return true end
    local f, segs, raw, prefix = Sync.parseID(id)
    if not f or not Sync.fileOK(f) then return true end
    -- wpis Key: bez pustych segmentów („a..b”, „a.”, „.”) — split by je zgubił i inna
    -- pisownia ominęłaby czarną listę (wallabag..access_token = wallabag.access_token)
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

-- Podmiana zawartości tabeli w miejscu: moduły KOReadera trzymają referencje
-- do swoich tabel ustawień (np. stopka) — nowa tabela byłaby dla nich niewidoczna.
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

---------------------------------------------------------------- tokeny sesji

--- KOReader w trakcie sesji nadpisuje W MIEJSCU zapisane konto Dropbox
-- (np. statistics.sync_server) krótkotrwałym tokenem w `password` i flagą
-- `username = true`. Taka wartość jest ważna parę godzin i tylko na tym
-- urządzeniu — nie wolno jej wysłać innym ani uznać za zmianę użytkownika.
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

--- Akcje Dispatchera KOReadera, które otwierają czytnik na sieć (TASK-70). Gesty i profile
-- przypisują akcje po nazwie, więc wrogi serwer mógłby podać gest „dotknij rogu → włącz
-- serwer SSH” — kluczy DEVICE_KEYS to nie obejmuje, bo to WARTOŚĆ w tabeli gestów, a nie
-- osobny klucz. Wartości z takimi akcjami od serwera NIE są przyjmowane (lokalne gesty
-- użytkownika zostają, a on sam może je ustawić ręcznie na czytniku). Sprawdzamy
-- dosłowny napis w cudzysłowie w literale (klucz `["x"]` i wartość `"x"` — też w
-- settings.order profili i w mapowaniu kopad), bez deserializacji. Lista jest wąska,
-- bo to dopasowanie dokładne (nazwa profilu użytkownika nie może wywołać fałszywego alarmu);
-- „toggle_ssh_server” to nazwa z SSH.koplugin (KOReader v2026.07), pozostałe są
-- ostrożnościowe — do przeglądu przy każdej aktualizacji mapy ustawień KOReadera.
Sync.DANGEROUS_ACTIONS = {
    "toggle_ssh_server", "start_ssh_server",
    "toggle_http_inspector", "start_http_inspector", "toggle_httpinspector",
}

--- Nazwa niebezpiecznej akcji, którą literał `remote` zawiera, a lokalny `localv` jeszcze
-- nie (nil = brak takiej). Akcja, którą człowiek sam ustawił na tym czytniku, nie blokuje
-- synchronizacji gestów; blokuje ją dopiero akcja, której tu nie było.
function Sync.newDangerous(remote, localv)
    if type(remote) ~= "string" then return nil end
    for _, name in ipairs(Sync.DANGEROUS_ACTIONS) do
        local pat = '"' .. name .. '"'
        if remote:find(pat, 1, true) and not (type(localv) == "string" and localv:find(pat, 1, true)) then
            return name
        end
    end
end

--- Czy odpowiedź GET /api/v1/sync ma typy, na których działa Sync.plan (TASK-70).
-- JSON od serwera (także wrogiego albo zepsutego proxy) może przynieść cokolwiek;
-- błąd typu w środku planu przerwałby synchronizację wyjątkiem w połowie pracy.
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

-- Wpis od serwera o poprawnych typach (JSON może przynieść cokolwiek).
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
Wylicza plan synchronizacji.

@param entries  wpisy włączonych grup (z serwera)
@param files    { [plik] = { data = tabela, exists = bool, broken = bool } } — lokalne pliki
@param base     { [id] = literał } — stan z ostatniej udanej synchronizacji
@param remote   { values = {[id]=literał}, deleted = {id,...} }
@return plan = { upload = {[id]=literał}, delete = {id...}, apply = {[id]=literał|false},
                 base = nowa baza, conflicts = n, skipped = {id=powód},
                 masked = {id=true} — wartości z tokenem sesji Dropbox, nie wysyłane,
                 remote_deletes = n — ile lokalnych wartości usuną nagrobki z serwera }
--]]--
function Sync.plan(entries, files, base, remote)
    local R = {}
    for id, v in pairs(remote.values or {}) do if type(v) == "string" then R[id] = v end end
    local tomb = {}
    for _, id in ipairs(remote.deleted or {}) do tomb[id] = true end

    -- zbiór ID do rozważenia: klucze z katalogu + dopasowania prefiksów lokalnie/zdalnie/w bazie
    local ids = {}
    for _, e in ipairs(entries) do
        if not entry_ok(e) then -- śmieć od serwera: pomijamy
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
            -- grupa wyłączona albo klucz urządzenia: zapominamy bazę,
            -- po ponownym włączeniu grupy urządzenie przyjmie wersję wspólną
            goto continue
        end
        local f, segs = Sync.parseID(id)
        local file = files[f]
        if file and file.broken then
            -- plik istnieje, ale się nie parsuje: NIE traktujemy tego jak
            -- usunięcia wszystkich kluczy — nic nie ruszamy, baza zostaje
            plan.base[id] = base[id]
            plan.skipped[id] = "plik nieczytelny"
            goto continue
        end
        local B = base[id]
        local L
        if file then
            local lv = Sync.get(file.data, segs)
            if Sync.hasSessionToken(lv) then
                -- wartość zepsuta przez sesję KOReadera: udajemy, że lokalnie
                -- nic się nie zmieniło — nie wysyłamy jej, a prawdziwa zmiana
                -- z serwera (np. konto wpisane w panelu) i tak zostanie przyjęta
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
            -- wartość od serwera przypisuje akcję otwierającą sieć, której tu nie było
            -- (Sync.DANGEROUS_ACTIONS): nie przyjmujemy jej, nie nadpisujemy nią serwera
            -- i nie ruszamy bazy — człowiek może ustawić taką akcję sam, na czytniku
            plan.base[id] = base[id]
            plan.skipped[id] = "akcja otwierająca sieć (" .. bad .. ")"
            goto continue
        end

        if not has_remote then
            -- serwer nie zna tego klucza: dosyłamy, jeśli mamy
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
                    -- usunięcie propagujemy tylko, gdy plik istnieje: brak pliku
                    -- (np. plugin nieużywany) to nie decyzja użytkownika
                    plan.delete[#plan.delete + 1] = id
                end
                plan.base[id] = L
            else
                -- zmiana zdalna (albo obustronna — wygrywa wspólna wersja)
                if localChanged then plan.conflicts = plan.conflicts + 1 end
                -- nagrobek z serwera usuwa wartość, która tu JEST (L ~= nil, bo Rv ~= L):
                -- liczymy do bezpiecznika (Sync.suspicious); brak pliku nigdy tu nie trafia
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

--- Bezpiecznik: zbyt wiele usunięć naraz = coś się zepsuło (np. nieczytelny plik).
-- Ten sam próg dla obu kierunków (TASK-68.1): lokalne usunięcia (plan.delete) i nagrobki
-- z serwera, które skasowałyby wartości obecne na czytniku (plan.remote_deletes) — wrogi
-- albo zepsuty serwer nie może wyczyścić ustawień jednym ruchem. allow_remote = człowiek
-- na czytniku potwierdził usunięcie (dotyczy tylko nagrobków z serwera).
-- Zwraca true, liczba usunięć, "local" | "remote" — albo false.
function Sync.suspicious(plan, base, allow_remote)
    local nbase = 0
    for _ in pairs(base) do nbase = nbase + 1 end
    if nbase < 6 then return false end
    if #plan.delete > nbase / 2 then return true, #plan.delete, "local" end
    local nr = plan.remote_deletes or 0
    if not allow_remote and nr > nbase / 2 then return true, nr, "remote" end
    return false
end

--- Nanosi plan.apply na lokalne pliki; zwraca zbiór zmienionych plików i liczbę zmian.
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

---------------------------------------------------------------- wtyczki (PC-004)
--
-- Instalator wtyczek: czysta logika. Wtyczka to kod z pełnymi uprawnieniami,
-- więc tu tylko liczymy, CO trzeba zrobić; main.lua pyta człowieka o zgodę
-- i dopiero wtedy pobiera, sprawdza sha256 i podmienia katalogi.
-- Znacznik ".koligilo" w katalogu wtyczki = wtyczka zarządzana przez koligilo.
-- Katalogów bez znacznika (ręczne, wbudowane) i koligilo.koplugin nie ruszamy.

Sync.PLUGIN_MARKER = ".koligilo"
Sync.SELF_PLUGIN = "koligilo.koplugin"

--- Czy nazwa katalogu wtyczki jest dopuszczalna (tak jak pluginDirRe w Go).
function Sync.pluginDirOK(dir)
    return type(dir) == "string" and #dir <= 72
        and dir:match("^[%w][%w%._%-]*%.koplugin$") ~= nil
        and dir:lower() ~= Sync.SELF_PLUGIN
end

local function sha_ok(s) return type(s) == "string" and #s == 64 and s:match("^[0-9a-f]+$") ~= nil end

-- URL względny wobec serwera, bez sztuczek (//host, .., \, znaki sterujące).
local function rel_url_ok(u)
    return type(u) == "string" and u:match("^/[%w%._%-/]+$") ~= nil
        and not u:find("//", 1, true) and not u:find("..", 1, true)
end

--- Plan instalatora.
-- target: lista z GET /api/v1/sync (pole "plugins") — PEŁNY stan docelowy;
--   nil = serwer nie podał stanu (brak zgody / stary serwer) → nic nie robimy.
-- inventory: dir → { managed = bool, sha256 = "..."? } — stan na czytniku.
-- Zwraca { install, update, adopt, remove, conflict, invalid }; elementy install/update/adopt
-- to wpisy z target (+ old_sha256 przy update, old_version przy update/adopt), remove/conflict/invalid
-- mają co najmniej dir. adopt (TASK-97) = ręczna wtyczka z NASZEGO katalogu (inv.adoptable), którą
-- serwer ma w stanie docelowym: po potwierdzeniu na czytniku staje się zarządzana (stara kopia
-- zostaje w kopii zapasowej); ręczna, której nie wolno przejąć (wbudowana, z extra_plugin_paths,
-- dowiązanie), dalej daje conflict.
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
                -- katalog o tej nazwie istnieje, ale nie jest nasz (ręczny/wbudowany)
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

--- Czy plan wymaga jakiejkolwiek zmiany na czytniku.
function Sync.pluginPlanEmpty(plan)
    return #plan.install == 0 and #plan.update == 0 and #plan.remove == 0 and #(plan.adopt or {}) == 0
end

--- Podpis planu (do zapamiętania odmowy: tego samego nie pytamy w tle drugi raz).
function Sync.pluginPlanKey(plan)
    local parts = {}
    for _, k in ipairs({ "install", "update", "adopt", "remove" }) do
        for _, p in ipairs(plan[k] or {}) do parts[#parts + 1] = k .. ":" .. p.dir .. "@" .. tostring(p.sha256) end
    end
    return table.concat(parts, ",")
end

--- Wyniki dla serwera: status dla każdej operacji planu (np. "rejected").
function Sync.pluginResults(plan, status, err)
    local out = {}
    for _, k in ipairs({ "install", "update", "adopt", "remove" }) do
        for _, p in ipairs(plan[k] or {}) do
            out[#out + 1] = { dir = p.dir, sha256 = p.sha256, action = k, status = status, error = err }
        end
    end
    return out
end

--- Czy wpis ZIP-a jest bezpieczny: wyłącznie <dir> lub <dir>/…, bez ..,
-- bez ścieżek absolutnych, backslashy, pustych segmentów i znaków sterujących.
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

--- Czy wpis katalogu wtyczki wolno spakować do ZIP-a wysyłanego na serwer
-- (TASK-13, „Wyślij wtyczkę na serwer”): bez symlinków i bez plików
-- roboczych koligilo (znacznik .koligilo — gdyby ktoś wysyłał zarządzaną
-- kopię, nie ma sensu przenosić cudzego znacznika razem z nią).
-- rel: ścieżka wewnątrz katalogu wtyczki (bez nazwy katalogu, np. "lib/x.lua").
-- mode: "file" | "directory" | "link" | inne (z lfs.attributes).
function Sync.pluginPackEntryOK(rel, mode)
    if type(rel) ~= "string" or rel == "" then return false end
    if mode ~= "file" and mode ~= "directory" then return false end
    local base = rel:match("([^/]+)$") or rel
    if base == Sync.PLUGIN_MARKER then return false end
    return true
end

-- Obcina do n bajtów, nie rozcinając znaku UTF-8 (fullname bywa po polsku/chińsku).
local function clip_utf8(s, n)
    if #s <= n then return s end
    local cut = n
    while cut > 0 do
        local b = s:byte(cut + 1)
        if not b or b < 128 or b >= 192 then break end -- cut+1 zaczyna znak, nie jego ciąg dalszy
        cut = cut - 1
    end
    return s:sub(1, cut)
end

--- Pochodzenie wtyczki w inwentarzu (TASK-43): "builtin" (wbudowana w KOReadera),
-- "manual" (wgrana ręcznie do katalogu danych) albo nil, gdy nie da się ustalić.
-- Pochodzenie wynika wyłącznie z TEGO, W KTÓRYM KATALOGU wpis leży, więc:
--   * ten sam katalog instalacji i danych (Kindle/Kobo) → nil (serwer zgadnie po nazwie),
--   * wtyczka zarządzana przez koligilo → nil (jej źródłem jest serwer),
--   * jest w katalogu danych (także gdy ma kopię w instalacji) → "manual",
--   * jest tylko w katalogu instalacji → "builtin".
--   * leży w katalogu z extra_plugin_paths (TASK-65, np. /opt/…/plugins na Decku) → "manual"
--     (to zawsze ręczna kopia: koligilo instaluje wyłącznie do pluginRoot()).
function Sync.pluginOrigin(in_install, in_data, managed, same_dir, in_extra)
    if managed then return nil end
    if in_extra then return "manual" end
    if same_dir then return nil end
    if in_data then return "manual" end
    if in_install then return "builtin" end
    return nil
end

---------------------------------------------------------------- ścieżki PluginLoadera (TASK-65)
-- KOReader (frontend/pluginloader.lua, PluginLoader:_discover) przegląda:
--   1. "plugins" względem cwd (wtyczki wbudowane, DEFAULT_PLUGIN_PATH),
--   2. extra_plugin_paths z settings.reader.lua: string albo tabela, tylko ISTNIEJĄCE
--      katalogi i różne od napisu "plugins",
--   3. <dane>/plugins/ — WYŁĄCZNIE gdy extra_plugin_paths == nil (i dane ≠ "."); wtedy
--      KOReader od razu zapisuje { "<dane>/plugins/" } jako extra_plugin_paths.
-- Kto ręcznie wpisał tam własną ścieżkę (Steam Deck: /opt/koreader-shared/plugins/),
-- ten wyłączył katalog danych — a koligilo instaluje właśnie tam (pluginRoot()).

--- Ścieżka do porównań: realpath (gdy istnieje), bez końcowych "/" (oprócz samego "/").
function Sync.pathNorm(p, realpath)
    if type(p) ~= "string" or p == "" then return nil end
    local r = realpath and realpath(p) or nil
    if type(r) ~= "string" or r == "" then r = p end
    r = r:gsub("/+$", "")
    if r == "" then r = "/" end
    return r
end

--- Lista katalogów, które przejrzy PluginLoader, w jego kolejności. Zwraca listę
-- { path = <jak w ustawieniach>, extra = true|nil, data = true|nil }.
-- extra = wartość extra_plugin_paths (nil | string | tabela | śmieć), data_dir =
-- DataStorage:getDataDir(), is_dir(p) → bool (wstrzykiwane, żeby testować bez lfs).
function Sync.pluginLookupDirs(extra, data_dir, is_dir)
    local out = { { path = "plugins", builtin = true } }
    if extra == nil then
        if data_dir and data_dir ~= "." then out[#out + 1] = { path = data_dir .. "/plugins/", data = true } end
        return out
    end
    if type(extra) == "string" then extra = { extra } end
    if type(extra) ~= "table" then return out end -- KOReader: logger.err i nic więcej
    for _, p in ipairs(extra) do
        if type(p) == "string" and p ~= "plugins" and is_dir(p) then
            out[#out + 1] = { path = p, extra = true }
        end
    end
    return out
end

--- Czy katalog instalacji koligilo (root) jest wśród katalogów PluginLoadera.
-- Zwraca loaded (bool) i listę katalogów z extra_plugin_paths (do inwentarza), już
-- znormalizowanych, bez root i bez katalogu wbudowanych. builtin = bezwzględny katalog
-- wtyczek wbudowanych (napis "plugins" PluginLoadera rozwiązany względem jego cwd).
function Sync.pluginRootStatus(root, builtin, extra, data_dir, is_dir, realpath)
    local root_n = Sync.pathNorm(root, realpath)
    local builtin_n = Sync.pathNorm(builtin, realpath)
    local loaded = root_n ~= nil and root_n == builtin_n -- Kindle/Kobo: dane = katalog KOReadera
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

--- Nowa wartość extra_plugin_paths z dopisanym root (naprawa za zgodą, TASK-65).
-- Nigdy nie usuwa istniejących ścieżek; string → tabela; nic nie dopisuje, gdy root
-- już jest (po normalizacji). Zwraca nową tabelę i true, gdy coś dopisano.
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

--- Pole z _meta.lua wtyczki czytane WYŁĄCZNIE wyrażeniem regularnym
-- (to kod obcej wtyczki — nigdy dofile/load). Tylko prosty literał "…"/'…',
-- także w opakowaniu gettextu: fullname = _("X") / _ "X" (tak pisze _meta.lua
-- KOReader i jego wtyczki). Co innego (konkatenacja, wywołanie) → nil.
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

--- Znacznik .koligilo: proste linie klucz=wartość (bez load).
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

---------------------------------------------------------------- czcionki (PC-018, TASK-36)
--
-- Czcionki to dane, nie kod: po jednorazowej zgodzie w menu instalujemy je bez
-- pytania o każdą, ale wyłącznie do <dane>/fonts/koligilo/ i tylko tak, że
-- ruszamy pliki wpisane do manifestu ".koligilo-fonts" (ręcznie dodanych
-- czcionek, także w tym katalogu, nigdy nie nadpisujemy ani nie kasujemy).

-- mała litera → nazwa taka, jaka leży na dysku / w manifeście (przy dwóch pisowniach wygrywa
-- pierwsza w porządku alfabetycznym, żeby wynik nie zależał od kolejności pairs)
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

Sync.FONT_DIR = "fonts/koligilo"           -- względem katalogu danych KOReadera
Sync.FONT_MANIFEST = ".koligilo-fonts"
Sync.FONT_MAX_SIZE = 40 * 1024 * 1024      -- jak fontMaxSize w Go
Sync.FONT_MAX_BATCH = 150 * 1024 * 1024    -- ile bajtów pobieramy w jednej synchronizacji

--- Nazwa pliku czcionki (tak jak fontNameRe w Go): bez ścieżki, bez „..”, rozszerzenie sfnt.
function Sync.fontNameOK(name)
    if type(name) ~= "string" or #name > 100 or name:find("..", 1, true) then return false end
    if not name:match("^[%w][%w ._+()%-]*$") then return false end
    local ext = name:match("%.(%w+)$")
    ext = ext and ext:lower()
    return ext == "ttf" or ext == "otf" or ext == "ttc" or ext == "otc"
end

--- Nagłówek pliku: TrueType, OpenType/CFF, „true” albo kolekcja; kolekcje tylko jako .ttc/.otc.
function Sync.fontMagicOK(name, head)
    if type(head) ~= "string" or #head < 4 then return false end
    local m = head:sub(1, 4)
    local coll = m == "ttcf"
    if not (coll or m == "\0\1\0\0" or m == "OTTO" or m == "true") then return false end
    local ext = (name:match("%.(%w+)$") or ""):lower()
    return coll == (ext == "ttc" or ext == "otc")
end

--- Manifest: linie plik=sha256 (bez load).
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

--- Plan synchronizacji czcionek.
-- target: lista z GET /api/v1/sync (pole "fonts") — PEŁNY stan docelowy;
--   nil = serwer nie podał stanu (brak zgody / stary serwer) → nic nie robimy.
-- managed: plik → sha256 z manifestu; present: plik → rozmiar (co faktycznie leży w katalogu).
-- Zwraca { install, update, remove, conflict, invalid, deferred }:
--   install/update to wpisy z target (+ old_sha256), remove ma plik i sha256,
--   conflict: plik o tej nazwie leży w naszym katalogu poza manifestem (nie nadpisujemy),
--   deferred: przekroczono budżet pobierania na jedną synchronizację (reszta przy następnej).
function Sync.fontPlan(target, managed, present)
    local plan = { install = {}, update = {}, remove = {}, conflict = {}, invalid = {}, deferred = {} }
    if type(target) ~= "table" then return plan end
    managed, present = managed or {}, present or {}
    -- TASK-70: na FAT/exFAT (Kindle, Kobo, karty SD) i w macOS „Foo.ttf” i „foo.ttf” to jeden plik,
    -- więc nazwy porównujemy bez wielkości liter (managedL/presentL: mała litera → nazwa z dysku).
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
                -- ten sam plik z punktu widzenia FAT/macOS, inna pisownia: nie przemianowujemy po cichu
                plan.invalid[#plan.invalid + 1] = { file = file, sha256 = t.sha256,
                    error = "czcionka o tej nazwie jest już zainstalowana (" .. mname .. ") — różni się tylko wielkością liter" }
            elseif present[file] == nil then
                take(plan.install, t) -- plik zniknął z dysku, manifest został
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

---------------------------------------------------------------- słowniki (PC-020, TASK-55)
--
-- Słownik StarDict to dane, nie kod — pod warunkiem, że nie zawiera pliku
-- <słownik>.lua (KOReader wykonuje go jako kod). Zgoda jest jedna, w menu czytnika;
-- instalujemy wyłącznie do <dane>/data/dict/koligilo/<nazwa>/ i ruszamy tylko
-- katalogi wpisane do manifestu ".koligilo-dicts". Ręcznie dodanego słownika
-- (także o tej samej nazwie) nie nadpisujemy i nie kasujemy.

Sync.DICT_DIR = "data/dict/koligilo"           -- względem katalogu danych KOReadera
Sync.DICT_MANIFEST = ".koligilo-dicts"
Sync.DICT_MAX_ZIP = 300 * 1024 * 1024          -- jak dictMaxZip w Go
Sync.DICT_MAX_UNPACKED = 1500 * 1024 * 1024    -- jak dictMaxUnpacked
Sync.DICT_MAX_FILES = 5000                     -- jak dictMaxFiles
Sync.DICT_SYNC_BUDGET = 150 * 1024 * 1024      -- ile bajtów ZIP-ów pobieramy w jednej synchronizacji

--- Nazwa katalogu słownika (lustro checkDictName z dicts.go na poziomie bajtów):
-- UTF-8 do 96 znaków, bez znaków sterujących, / \ : * ? " < > |, bez „..”, bez kropki
-- na początku i kropki/spacji na końcu, bez podwójnej spacji. Litery spoza ASCII
-- przepuszczamy (rozstrzyga serwer) — ważne, że żaden bajt nie zrobi z nazwy ścieżki.
function Sync.dictNameOK(name)
    if type(name) ~= "string" or name == "" or #name > 96 * 4 then return false end
    if name:find("..", 1, true) or name:find("  ", 1, true) then return false end
    if name:find('[%c/\\:*?"<>|]') then return false end
    if name:find("\194[\128-\159]") then return false end -- sterujące C1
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

--- Wpis ZIP-a słownika: wyłącznie <name>/… (zasady jak dla wtyczek: bez .., backslashy, sterujących)
-- oraz składowe bezpieczne na FAT/NTFS/Androidzie: bez : * ? " < > |, bez kropki albo spacji na
-- końcu (na FAT „x.lua.” i „x.lua ” lądują jako x.lua, czyli kod wykonywany przez KOReadera).
-- false = cała instalacja tego słownika przerwana, nic nie ląduje na dysku. Serwer robi to samo,
-- ale nie jest granicą zaufania.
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
-- pliki bez rozszerzenia z licencją (atrybucja CC BY-SA); KOReader ich nie czyta
local DICT_KEEP_NAME = {
    license = true, licence = true, copying = true, notice = true,
    attribution = true, readme = true, authors = true,
}
local DICT_KEEP_SUFFIX = { ".idx.gz", ".dict.dz", ".syn.dz", ".syn.gz" }

--- Czy plik słownika wolno rozpakować: biała lista rozszerzeń (jak dictKeepExt w dicts.go).
-- Reszta (kod, nieznane formaty) jest pomijana. Lista musi zgadzać się z dictFileKept w dicts.go. KOReader wykonuje <słownik>.lua jako
-- kod, więc żaden wariant „.lua” (wielkość liter, .lua.gz, kropka/spacja na końcu) nie przejdzie.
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

--- Wpis do pominięcia przy rozpakowaniu (odwrotność białej listy).
function Sync.dictEntrySkip(path) return not Sync.dictEntryKeep(path) end

--- Manifest: linie nazwa=sha256 (bez load).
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

--- Plan synchronizacji słowników.
-- target: lista z GET /api/v1/sync (pole "dicts") — PEŁNY stan docelowy;
--   nil = serwer nie podał stanu (brak zgody / stary serwer) → nic nie robimy.
-- managed: nazwa → sha256 z manifestu; present: nazwa → true (katalog faktycznie istnieje).
-- Zwraca { install, update, remove, forget, conflict, invalid, deferred }:
--   install/update to wpisy z target (update + old_sha256), remove = zarządzane katalogi do
--   usunięcia, forget = wpisy manifestu bez katalogu (tylko sprzątanie manifestu),
--   conflict: katalog o tej nazwie leży poza manifestem (nie nadpisujemy),
--   deferred: przekroczony budżet pobierania na jedną synchronizację (reszta następnym razem).
-- Budżet liczy rozmiary ZIP-ów; pierwszy słownik w synchronizacji wolno pobrać nawet większy
-- niż budżet (inaczej duży słownik nigdy by nie przeszedł).
function Sync.dictPlan(target, managed, present)
    local plan = { install = {}, update = {}, remove = {}, forget = {}, conflict = {}, invalid = {}, deferred = {} }
    if type(target) ~= "table" then return plan end
    managed, present = managed or {}, present or {}
    -- TASK-70: nazwy bez wielkości liter (FAT/exFAT, macOS) — jak w Sync.fontPlan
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
        -- zły wpis o poprawnej nazwie też „jest chciany”: błąd serwera nie może skasować zainstalowanego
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
            take(plan.install, t) -- katalog zniknął z dysku, manifest został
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

---------------------------------------------------------------- odpowiedzi HTTP (TASK-70)

Sync.RESPONSE_MAX = 16 * 1024 * 1024 -- górny limit odpowiedzi JSON od serwera (request w main.lua)

--- Sink w stylu ltn12 zbierający kawałki do `chunks` z twardym limitem rozmiaru; po przekroczeniu
-- zwraca nil, błąd (LuaSocket przerywa wtedy żądanie). Wrogi serwer nie zapchnie pamięci czytnika.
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

--- Dokąd prowadzi przekierowanie `location` z adresu `url` i czy wolno tam wysłać token.
-- Token idzie dalej tylko na ten sam host (i port) bez zjazdu z https na http. Zwraca
-- nowy adres, może_token — albo nil dla śmieci (znaki sterujące, inny schemat).
-- Kody przekierowań, za którymi idzie GET (TASK-85: także 308).
Sync.REDIRECT_CODES = { [301] = true, [302] = true, [303] = true, [307] = true, [308] = true }

--- Adres docelowy przekierowania do pokazania człowiekowi (TASK-85): schemat i host[:port]
-- bez ścieżki, bez znaków sterujących, najwyżej 80 znaków; nil, gdy nie da się go ustalić.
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

--- Czy odpowiedź 401 wolno uznać za „to urządzenie odłączono w panelu” (i skasować token).
-- Tylko bez przekierowania po drodze i z JSON-em w kształcie błędu koligilo ({"error": "…"}):
-- portal Wi-Fi, proxy albo cudza strona po przekierowaniu też potrafią odpowiedzieć 401.
function Sync.tokenRevoked(code, data, redirected)
    return code == 401 and not redirected and type(data) == "table" and type(data.error) == "string"
end

---------------------------------------------------------------- przenosiny serwera

-- Host w sieci prywatnej / Tailscale / mDNS — tam http jest dopuszczalne
-- (komputer w domu), bo token nie wychodzi otwartym tekstem do internetu.
local function private_host(host)
    if host == "localhost" or host:match("%.local$") or host:match("%.ts%.net$") then return true end
    local a, b = host:match("^(%d+)%.(%d+)%.%d+%.%d+$")
    a, b = tonumber(a), tonumber(b)
    if not a then return false end
    return a == 10 or a == 127 or (a == 192 and b == 168) or (a == 172 and b >= 16 and b <= 31)
        or (a == 100 and b >= 64 and b <= 127)
end

--- Host prywatny / Tailscale / mDNS (bez względu na wielkość liter), gdzie http jest dopuszczalne.
-- Lustro w Go: readerPrivateHost (readerurl.go, TASK-84).
function Sync.privateHost(host)
    return type(host) == "string" and private_host(host:lower()) or false
end

--- Adresy do wypróbowania dla adresu wpisanego ręcznie (TASK-84), w kolejności:
-- z protokołem — tylko on, jeśli przechodzi Sync.pairServerURL; bez protokołu — najpierw
-- https, a http wyłącznie dla hosta prywatnego (inaczej awaria https przerzucałaby token
-- i całą synchronizację na otwarty tekst do internetu). Pusta lista = adres niedopuszczalny.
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

--- Adres serwera do zapisania przy parowaniu (TASK-68.1): z odpowiedzi w LAN
-- („koligilo;<adres>”) albo z punktu kontaktowego. Reguły jak w Sync.movedURL bez
-- starego adresu: http(s)://host[:port][/ścieżka], bez loginu, zapytań i fragmentów,
-- http tylko na adres prywatny / Tailscale / .local. Zwraca adres albo nil.
function Sync.pairServerURL(u)
    return Sync.movedURL(nil, u)
end

--- Host[:port] adresu serwera — to pokazujemy człowiekowi do potwierdzenia.
function Sync.serverLabel(u)
    if type(u) ~= "string" then return "?" end
    local scheme, hostport = u:match("^(https?)://([^/]+)")
    if not hostport then return u end
    -- http to otwarty tekst: niech będzie to widać przy potwierdzaniu
    return scheme == "http" and ("http://" .. hostport) or hostport
end

-- Stary serwer odpowiada 410 {moved_to} po przenosinach danych (TASK-15).
-- Zwraca nowy adres albo nil, gdy jest niedopuszczalny: tylko
-- http(s)://host[:port][/ścieżka], bez loginu, zapytań i fragmentów; http
-- wyłącznie gdy stary adres też był http albo nowy host jest prywatny
-- (serwer https nie może przerzucić tokenu otwartym tekstem do internetu).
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

-- Samoaktualizacja pluginu (TASK-39, PC-019) -----------------------------------
-- Serwer podaje tylko wersję, sha256 i rozmiar; zip leży zawsze pod jednym,
-- stałym adresem. Aktualizujemy wyłącznie do WYŻSZEJ wersji (bez downgrade'u).
Sync.SELF_UPDATE_URL = "/koligilo.koplugin.zip"
-- kanał beta (TASK-98): serwer podaje betę wtyczki pod osobnym, równie stałym adresem
Sync.SELF_UPDATE_BETA_URL = "/koligilo.koplugin.beta.zip"
Sync.SELF_MAX_ZIP = 2 * 1024 * 1024 -- plugin waży ok. 0,2 MB; więcej to nie nasz plik

--- "0.8.1" → {0, 8, 1, 0}; "0.14.0-beta.2" → {0, 14, 0, 2} (czwarty element = numer bety,
-- 0 = wydanie stabilne; TASK-98); wszystko inne (inne przyrostki, "v", puste, beta.0) → nil.
-- Lustro updParseVersion w selfupdate.go.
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

--- Czy `new` jest ściśle nowsze od `cur`. Nierozpoznany numer = nie. Przy tym samym X.Y.Z
-- stabilna jest nowsza od każdej bety, a beta.N od beta.M dla N > M.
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

--- Czy po wybudzeniu urządzenia warto po cichu zsynchronizować (TASK-44). Wszystkie
-- warunki naraz: sparowany, auto_sync włączone, sieć JUŻ jest (nigdy nie włączamy Wi-Fi),
-- była już jakaś synchronizacja (pierwsza tylko ręcznie) i minął próg od ostatniej.
function Sync.shouldSyncOnResume(paired, auto_sync, online, last_sync, now, min_interval)
    if not paired or not auto_sync or not online then return false end
    if type(last_sync) ~= "number" or type(now) ~= "number" then return false end
    return Sync.intervalPassed(last_sync, now, min_interval)
end

--- Odpytywanie parowania: czy tyle błędów sieci z rzędu znaczy „czytnik nie ma sieci” (TASK-85).
function Sync.netDown(fails)
    return type(fails) == "number" and fails >= 3
end

--- Czy od ostatniej synchronizacji minął próg. Zegar cofnięty w przeszłość (now <
-- last_sync: rozładowana bateria, poprawiona data) liczy się jako „minął” — inaczej
-- automat milczałby, aż zegar dogoni starą datę (TASK-81).
function Sync.intervalPassed(last_sync, now, min_interval)
    if type(last_sync) ~= "number" or type(now) ~= "number" then return false end
    local d = now - last_sync
    return d < 0 or d >= (min_interval or 0)
end

--- Odpowiedź na start parowania (POST /api/v1/pair albo /api/v1/rv): id i kod muszą
-- być niepustymi napisami — idą potem do adresu odpytywania i do okna z kodem.
function Sync.pairStartOK(data)
    return type(data) == "table" and type(data.id) == "string" and data.id:match("^[%w%-_]+$") ~= nil
        and #data.id <= 128 and type(data.code) == "string" and data.code ~= "" and #data.code <= 32
        and not data.code:find("%c")
end

--- Czas ważności kodu z odpowiedzi serwera w sekundach; śmieci → 600, zakres 30 s – 1 h.
function Sync.pairTTL(v)
    v = tonumber(v)
    if not v or v ~= v then return 600 end
    return math.max(30, math.min(3600, math.floor(v)))
end

--- Wskazanie aktualizacji od serwera (remote.self_update) → {version, sha256, url,
-- size} albo nil. Drugi wynik: powód, gdy wskazanie jest wadliwe (nil bez powodu =
-- wszystko w porządku, tylko nie ma nic nowszego). `allow_beta`: czytnik sam wybrał kanał beta;
-- bez tego wersja z -beta.N jest odrzucana (wybór kanału stabilnego ma być uszanowany także wtedy,
-- gdy serwer wskaże betę po swojemu).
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

--- Katalog nadrzędny, w którym leży koligilo.koplugin, z `debug.getinfo(1,"S").source`
-- pliku main.lua ("@/…/plugins/koligilo.koplugin/main.lua"). Inna nazwa katalogu
-- (ręczna kopia pod inną nazwą) = nil: wtedy nie aktualizujemy.
function Sync.selfParentDir(source)
    if type(source) ~= "string" then return nil end
    return source:match("^@(.+)/koligilo%.koplugin/main%.lua$")
end

-- Parametr `screen` synchronizacji: rozdzielczość, ppi i czy ekran jest kolorowy,
-- np. "1404x1872@227,c". Po tym panel buduje podgląd strony dla nowego czytnika
-- bez znajomości jego modelu. Zakresy jak w parseScreen w Go (nieprawdopodobne
-- liczby pomijamy zamiast wysyłać: serwer i tak by je odrzucił).
function Sync.screenParam(w, h, dpi, color)
    w, h, dpi = tonumber(w), tonumber(h), tonumber(dpi)
    if not (w and h and dpi) then return nil end
    w, h, dpi = math.floor(w + 0.5), math.floor(h + 0.5), math.floor(dpi + 0.5)
    if w < 200 or w > 10000 or h < 200 or h > 10000 or dpi < 50 or dpi > 1000 then return nil end
    return string.format("%dx%d@%d%s", w, h, dpi, color and ",c" or "")
end

--- Zdarzenia KOReadera, którymi po synchronizacji koligilo scala się wspólne bazy
--- (statystyki czytania i słowniczek). Wysłane BEZ argumentu uruchamiają ciche scalanie
--- (statistics.koplugin / vocabbuilder.koplugin: `interactive` = nil), więc nie zasłaniają
--- strony. Bez ustawionego konta w chmurze oba zdarzenia nic nie robią.
--- Tylko za zgodą z czytnika (`allowed`) i tylko gdy synchronizacja nie zmieniła ustawień:
--- po zmianach KOReader i tak prosi o restart, a scalanie ruszy przy następnej synchronizacji.
function Sync.mergeEvents(allowed, changed)
    if not allowed or (changed or 0) > 0 then return {} end
    return { "SyncBookStats", "SyncVocabBuilder" }
end

--- Zdarzenie pobrania artykułów Wallabag po synchronizacji (TASK-45). W odróżnieniu od
--- `mergeEvents` NIE jest ciche: Wallabag:onSynchronizeWallabag pokazuje okna postępu i
--- końcowe „Sync finished” bez limitu czasu, blokując ekran. Dlatego tylko za zgodą z czytnika
--- (`allowed`), gdy synchronizacja nie zmieniła ustawień i tylko poza książką (`reading`):
--- w trakcie czytania nic się nie dzieje i nic nie jest kolejkowane na później.
function Sync.wallabagEvent(allowed, changed, reading)
    if not allowed or reading or (changed or 0) > 0 then return nil end
    return "SynchronizeWallabag"
end

--- Zapamiętane wstrzymanie synchronizacji (TASK-50): `{at, deleted}` w ustawieniach wtyczki.
--- Zwraca liczbę ustawień do zgłoszenia serwerowi (całkowitą 1..1000000) albo nil — zepsuty
--- albo ręcznie zmieniony wpis nie może wyprodukować śmieci w zapytaniu.
function Sync.blockedCount(rec)
    if type(rec) ~= "table" then return nil end
    local n = rec.deleted
    if type(n) ~= "number" or n ~= math.floor(n) or n < 1 or n > 1000000 then return nil end
    return n
end

--- Wpis do zapamiętania, gdy bezpiecznik wstrzyma synchronizację (`deleted` = ile ustawień zniknęło).
function Sync.blockedRecord(deleted, now, kind)
    local rec = { at = now, deleted = deleted }
    if not Sync.blockedCount(rec) then return nil end
    -- TASK-70: skąd wzięły się usunięcia — „remote” = nagrobki z serwera (inaczej: zniknęły z czytnika)
    if kind == "remote" then rec.kind = "remote" end
    return rec
end

--- Rodzaj wstrzymania zapisany w rekordzie: "remote" albo nil (zniknęło lokalnie).
function Sync.blockedKind(rec)
    if type(rec) == "table" and rec.kind == "remote" then return "remote" end
    return nil
end

--- Kod parowania do wyświetlenia: 8 znaków → „ABCD EFGH”, 6 cyfr → „123 456” (TASK-71).
function Sync.prettyCode(code)
    code = tostring(code or "")
    local half = (#code == 8) and 4 or 3
    return code:sub(1, half) .. " " .. code:sub(half + 1)
end

--- Czy pokazać jednorazową informację o zgodach (TASK-46): raz, i nigdy w cichej synchronizacji
--- (nie zasłaniamy czytania oknem, którego nikt nie zamawiał).
function Sync.consentsHintDue(already_shown, silent)
    return not already_shown and not silent
end

return Sync

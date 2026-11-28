// Mapowanie przycisków gamepada dla wtyczki KOPad (TASK-25, TASK-26, TASK-27;
// decyzje PC-010, PC-011, PC-012, PC-014). Czysta logika edytora z panelu — bez DOM,
// testowana w node (tests/padmap_test.js), w stylu preview.js.
//
// Wspólna wartość: settings/kopad.lua, klucz `padmap`
//   { version = 1,
//     layouts = { <układ> = { <kontrolka> = "<rola>" } },
//     actions = { <rola> = "<akcja>" },
//     quick = { <zestaw> = { <kierunek> = "<akcja>" } } }
// to NADPISANIA względem wbudowanych domyślnych: `layouts` — który fizyczny
// przycisk jest którą rolą (osobno dla układu pada), `actions` — co rola robi
// w czytaniu (wspólne dla wszystkich układów, bo dotyczy roli, nie kontrolki),
// `quick` — koło szybkich akcji pod prawą gałką (PC-021, kopad TASK-26): zestaw
// `reading` (czytanie) i `files` (przeglądarka plików); zestaw obecny w wartości
// zastępuje wbudowany w całości, kierunek bez akcji jest pusty.
// Słownik (układy, kontrolki, role, akcje) jest kontraktem z wtyczką kopad (padmap.lua)
// i z serwerem (padmap.go) — zmiana wymaga zmiany we wszystkich trzech
// miejscach; zgodność z serwerem pilnuje TestPadmapVocabularyMatchesPanel.
//
// Zapis wartości idzie przez luaSerialize (web/lua.js), więc literał jest bajt
// w bajt taki jak Sync.serialize na czytniku (klucze tekstowe, posortowane).
"use strict";

// W node (testy) i18n.js nie jest ładowany przez stronę — bez katalogu t() zwraca polski klucz.
if (typeof t === "undefined" && typeof require !== "undefined") require("./i18n.js");

const Padmap = (() => {
  const LUA = typeof luaSerialize !== "undefined" ? { luaSerialize, luaParse }
    : (typeof require !== "undefined" ? require("./lua.js") : null);

  const ID = "settings/kopad.lua|padmap";
  const VERSION = 1;

  // Kolejność jak w interfejsie (valve na końcu — dodany w TASK-26).
  const LAYOUT_IDS = ["xbox", "playstation", "nintendo", "valve"];
  // Kontrolki fizyczne: pozycje SDL3 (te same na każdym padzie).
  const CONTROL_IDS = ["south", "east", "west", "north", "back", "start",
    "lshoulder", "rshoulder", "ltrigger", "rtrigger"];
  // Role kopad (etykiety Xbox).
  const ROLE_IDS = ["a", "b", "x", "y", "select", "start", "lb", "rb", "lt", "rt"];

  // Akcje roli w czytaniu (PC-014), pogrupowane jak w interfejsie (grupy to tylko
  // prezentacja — <optgroup> w panelu; słownikiem jest spłaszczona lista ACTION_IDS).
  // Znaczenie każdej opisuje padmap.lua (ACTION_ORDER) po stronie wtyczki.
  const ACTION_GROUPS = [
    { label: t("Strony"), ids: ["next_page", "prev_page", "pages_forward_10", "pages_back_10", "next_chapter", "prev_chapter", "first_page", "last_page", "back_location", "forward_location", "goto_page", "skim"] },
    { label: t("Menu"), ids: ["top_menu", "footer_menu", "config_menu"] },
    { label: t("Książka"), ids: ["toc", "bookmarks", "toggle_bookmark", "next_bookmark", "prev_bookmark", "book_map", "page_browser", "fulltext_search", "book_status", "book_info", "reading_progress"] },
    { label: t("Biblioteka"), ids: ["history", "file_browser", "last_book", "favorites", "collections"] },
    { label: t("Zaznaczanie i słownik"), ids: ["sentence_select", "highlights", "word_walk", "crosshair", "dict_lookup"] },
    { label: t("Wygląd i ekran"), ids: ["font_bigger", "font_smaller", "zoom_in", "zoom_out", "zoom_fit_width", "zoom_fit_page", "night_mode", "rotate", "full_refresh", "frontlight_toggle", "frontlight_up", "frontlight_down"] },
    { label: t("Inne"), ids: ["screenshot", "cheat_sheet", "x_modifier", "none"] },
  ];
  const ACTION_IDS = ACTION_GROUPS.flatMap(g => g.ids);

  // Co rola robi w czytaniu bez nadpisania (padmap.lua DEFAULT_ACTIONS). B: brak
  // identyfikatora akcji (null); od kopad TASK-11 wraca do poprzedniego miejsca.
  // Start = config_menu od kopad TASK-13 (wcześniej footer_menu).
  const DEFAULT_ACTIONS = {
    a: "sentence_select", b: null, x: "x_modifier", y: "highlights",
    select: "top_menu", start: "config_menu",
    lb: "prev_page", rb: "next_page", lt: "prev_page", rt: "next_page",
  };

  const ACTION_LABELS = {
    next_page: t("Następna strona"),
    prev_page: t("Poprzednia strona"),
    pages_forward_10: t("10 stron do przodu"),
    pages_back_10: t("10 stron do tyłu"),
    next_chapter: t("Następny rozdział"),
    prev_chapter: t("Poprzedni rozdział"),
    first_page: t("Początek książki"),
    last_page: t("Koniec książki"),
    back_location: t("Wróć do poprzedniego miejsca"),
    forward_location: t("Naprzód do następnego miejsca"),
    goto_page: t("Idź do strony…"),
    skim: t("Przeglądanie (skok po książce)"),
    top_menu: t("Menu górne (ustawienia)"),
    footer_menu: t("Tryb paska stopki (przełącz)"),
    config_menu: t("Menu dolne (czcionka, marginesy)"),
    toc: t("Spis treści"),
    bookmarks: t("Zakładki"),
    toggle_bookmark: t("Dodaj / usuń zakładkę na stronie"),
    next_bookmark: t("Następna zakładka"),
    prev_bookmark: t("Poprzednia zakładka"),
    book_map: t("Mapa książki"),
    page_browser: t("Przeglądarka stron"),
    fulltext_search: t("Szukaj w tekście"),
    book_status: t("Status książki"),
    book_info: t("Informacje o książce"),
    reading_progress: t("Postęp czytania (statystyki)"),
    history: t("Historia"),
    file_browser: t("Przeglądarka plików"),
    last_book: t("Poprzednia książka"),
    favorites: t("Ulubione"),
    collections: t("Kolekcje"),
    sentence_select: t("Wybór zdania"),
    highlights: t("Podświetlenia"),
    word_walk: t("Chodzenie po słowach"),
    crosshair: t("Celownik"),
    dict_lookup: t("Szukaj w słowniku…"),
    font_bigger: t("Większa czcionka"),
    font_smaller: t("Mniejsza czcionka"),
    zoom_in: t("Powiększ (PDF)"),
    zoom_out: t("Pomniejsz (PDF)"),
    zoom_fit_width: t("Dopasuj do szerokości tekstu (PDF)"),
    zoom_fit_page: t("Dopasuj całą stronę (PDF)"),
    night_mode: t("Tryb nocny"),
    rotate: t("Obróć ekran"),
    full_refresh: t("Odśwież ekran"),
    frontlight_toggle: t("Podświetlenie ekranu: włącz / wyłącz"),
    frontlight_up: t("Podświetlenie ekranu: jaśniej"),
    frontlight_down: t("Podświetlenie ekranu: ciemniej"),
    screenshot: t("Zrzut ekranu"),
    cheat_sheet: t("Ściągawka przycisków"),
    x_modifier: t("Modyfikator X (kombinacje)"),
    none: t("Nic (przycisk nie działa)"),
  };
  // Koło szybkich akcji (PC-021): kierunki zgodnie z ruchem wskazówek zegara od góry
  // (kolejność wycinków koła), zestawy i to, co jest w nich wbudowane (padmap.lua).
  const QUICK_DIRS = ["up", "up_right", "right", "down_right", "down", "down_left", "left", "up_left"];
  const QUICK_DIR_LABELS = {
    up: t("↑ w górę"), up_right: t("↗ w górę w prawo"), right: t("→ w prawo"), down_right: t("↘ w dół w prawo"),
    down: t("↓ w dół"), down_left: t("↙ w dół w lewo"), left: t("← w lewo"), up_left: t("↖ w górę w lewo"),
  };
  const QUICK_SETS = ["reading", "files"];
  const QUICK_SET_LABELS = { reading: t("Czytanie (EPUB i PDF)"), files: t("Przeglądarka plików") };
  // W przeglądarce plików nie ma otwartej książki: tylko biblioteka, menu i ekran.
  const QUICK_FILES_ACTIONS = ["history", "favorites", "collections", "last_book", "top_menu", "file_browser",
    "night_mode", "rotate", "full_refresh", "frontlight_toggle", "frontlight_up", "frontlight_down",
    "screenshot", "cheat_sheet"];
  const DEFAULT_QUICK = {
    reading: { up: "toc", up_right: "toggle_bookmark", right: "forward_location", down_right: "book_map",
      down: "footer_menu", down_left: "history", left: "back_location", up_left: "fulltext_search" },
    files: { up: "history", up_right: "favorites", right: "collections", down: "last_book",
      left: "top_menu", up_left: "file_browser" },
  };
  // Czy akcja może stać w zestawie (x_modifier nigdy; `none` = pusty kierunek).
  function quickAllowed(set, a) {
    if (!ACTION_IDS.includes(a) || a === "x_modifier") return false;
    return set !== "files" || a === "none" || QUICK_FILES_ACTIONS.includes(a);
  }

  // Opis domyślnego zachowania roli, której domyślnie nie przypisuje żadna akcja.
  const NO_ACTION_LABEL = t("Bez akcji KOPada");

  const IDENTITY = {
    south: "a", east: "b", west: "x", north: "y", back: "select", start: "start",
    lshoulder: "lb", rshoulder: "rb", ltrigger: "lt", rtrigger: "rt",
  };

  // Wbudowane nadpisania względem tożsamości (kopad: padmap.lua, M.LAYOUTS).
  // Nintendo: drukowane A jest na wschodzie, więc rola idzie za nadrukiem.
  // Valve: pozycje jak w Xboksie (tożsamość), różnią się tylko drukowane etykiety.
  const DEFAULTS = {
    xbox: {},
    playstation: {},
    nintendo: { east: "a", south: "b", north: "x", west: "y" },
    valve: {},
  };

  const LAYOUT_LABELS = {
    xbox: t("Xbox / ogólny"),
    playstation: t("PlayStation (DualShock / DualSense)"),
    nintendo: t("Nintendo (A/B i X/Y zamienione)"),
    valve: t("Valve (Steam Deck / Steam Controller)"),
  };
  const LAYOUT_SHORT = { xbox: "Xbox", playstation: "PlayStation", nintendo: "Nintendo", valve: "Valve" };

  // Etykiety DRUKOWANE na danym padzie — dla pozycji (south = dolny przycisk itd.).
  const PRINTED = {
    xbox: { south: "A", east: "B", west: "X", north: "Y", back: t("Wstecz"), start: "Start",
      lshoulder: "LB", rshoulder: "RB", ltrigger: "LT", rtrigger: "RT" },
    playstation: { south: "✕", east: "○", west: "□", north: "△", back: "Create/Share", start: "Options",
      lshoulder: "L1", rshoulder: "R1", ltrigger: "L2", rtrigger: "R2" },
    nintendo: { south: "B", east: "A", west: "Y", north: "X", back: "−", start: "+",
      lshoulder: "L", rshoulder: "R", ltrigger: "ZL", rtrigger: "ZR" },
    valve: { south: "A", east: "B", west: "X", north: "Y", back: t("Widok"), start: "Menu",
      lshoulder: "L1", rshoulder: "R1", ltrigger: "L2", rtrigger: "R2" },
  };
  // Zapis czytany przez czytnik ekranu (symbole nie zawsze są wymawiane).
  const PRINTED_SPOKEN = {
    playstation: { south: t("krzyżyk"), east: t("kółko"), west: t("kwadrat"), north: t("trójkąt") },
    nintendo: { back: t("minus"), start: t("plus") },
  };

  const POSITIONS = {
    south: t("dolny przycisk"), east: t("prawy przycisk"), west: t("lewy przycisk"), north: t("górny przycisk"),
    back: t("środkowy lewy"), start: t("środkowy prawy"),
    lshoulder: t("lewy bumper"), rshoulder: t("prawy bumper"), ltrigger: t("lewy spust"), rtrigger: t("prawy spust"),
  };

  // Role: nazwy Xbox jak w dokumentacji kopad.
  const ROLE_NAMES = {
    a: "A", b: "B", x: "X", y: "Y", lb: "LB", rb: "RB",
    select: "Select", start: "Start", lt: "LT", rt: "RT",
  };
  // Krótki opis akcji do etykiety roli („RB (następna strona)”).
  const ACTION_SHORT = {
    next_page: t("następna strona"),
    prev_page: t("poprzednia strona"),
    pages_forward_10: t("10 stron dalej"),
    pages_back_10: t("10 stron wstecz"),
    next_chapter: t("następny rozdział"),
    prev_chapter: t("poprzedni rozdział"),
    first_page: t("początek książki"),
    last_page: t("koniec książki"),
    back_location: t("poprzednie miejsce"),
    forward_location: t("następne miejsce"),
    goto_page: t("idź do strony"),
    skim: t("przeglądanie"),
    top_menu: t("menu górne"),
    footer_menu: t("tryb stopki"),
    config_menu: t("menu dolne"),
    toc: t("spis treści"),
    bookmarks: t("zakładki"),
    toggle_bookmark: t("zakładka na stronie"),
    next_bookmark: t("następna zakładka"),
    prev_bookmark: t("poprzednia zakładka"),
    book_map: t("mapa książki"),
    page_browser: t("przeglądarka stron"),
    fulltext_search: t("szukanie w tekście"),
    book_status: t("status książki"),
    book_info: t("informacje o książce"),
    reading_progress: t("postęp czytania"),
    history: t("historia"),
    file_browser: t("pliki"),
    last_book: t("poprzednia książka"),
    favorites: t("ulubione"),
    collections: t("kolekcje"),
    sentence_select: t("wybór zdania"),
    highlights: t("podświetlenia"),
    word_walk: t("chodzenie po słowach"),
    crosshair: t("celownik"),
    dict_lookup: t("słownik"),
    font_bigger: t("większa czcionka"),
    font_smaller: t("mniejsza czcionka"),
    zoom_in: t("powiększenie"),
    zoom_out: t("pomniejszenie"),
    zoom_fit_width: t("szerokość tekstu"),
    zoom_fit_page: t("cała strona"),
    night_mode: t("tryb nocny"),
    rotate: t("obrót ekranu"),
    full_refresh: t("odświeżenie ekranu"),
    frontlight_toggle: t("podświetlenie ekranu"),
    frontlight_up: t("jaśniejszy ekran"),
    frontlight_down: t("ciemniejszy ekran"),
    screenshot: t("zrzut ekranu"),
    cheat_sheet: t("ściągawka"),
    x_modifier: t("modyfikator"),
    none: t("nic"),
  };

  const isLayout = id => LAYOUT_IDS.includes(id);

  const actionLabel = a => a == null ? NO_ACTION_LABEL : (ACTION_LABELS[a] || String(a));

  const printed = (layout, ctl) => PRINTED[layout][ctl];
  const printedSpoken = (layout, ctl) => (PRINTED_SPOKEN[layout] || {})[ctl] || PRINTED[layout][ctl];
  // Nazwa roli z krótkim opisem tego, co robi w czytaniu: domyślnie albo według
  // `actions` (efektywne akcje z effectiveActions) — opis nie kłamie po przestawieniu.
  const roleName = role => ROLE_NAMES[role] || String(role);
  function roleLabel(role, actions) {
    const name = roleName(role);
    const a = actions ? actions[role] : DEFAULT_ACTIONS[role];
    return a == null ? name : `${name} (${ACTION_SHORT[a] || a})`;
  }
  // Etykiety domyślne (bez nadpisań akcji).
  const ROLE_LABELS = Object.fromEntries(ROLE_IDS.map(r => [r, roleLabel(r)]));

  // Domyślne mapowanie układu: tożsamość + wbudowane nadpisania.
  function defaultMap(layout) {
    if (!isLayout(layout)) throw new Error(t("nieznany układ %1", layout));
    return { ...IDENTITY, ...DEFAULTS[layout] };
  }

  // Mapowanie efektywne układu: domyślne + nadpisania z `layouts` (kontrolki
  // niewymienione zachowują domyślne — tak samo jak w kopad).
  function effective(layouts, layout) {
    return { ...defaultMap(layout), ...((layouts && layouts[layout]) || {}) };
  }

  // --- akcje (rola → akcja w czytaniu) ---

  // Akcje efektywne: domyślne + nadpisania; wartość null = „bez akcji KOPada” (B).
  function effectiveActions(actions) {
    const out = {};
    for (const r of ROLE_IDS) {
      const v = actions && actions[r];
      out[r] = v !== undefined && ACTION_IDS.includes(v) ? v : DEFAULT_ACTIONS[r];
    }
    return out;
  }

  // Minimalne nadpisania: tylko role, których akcja różni się od domyślnej.
  function actionOverrides(map) {
    const out = {};
    for (const r of ROLE_IDS) if (map[r] != null && map[r] !== DEFAULT_ACTIONS[r]) out[r] = map[r];
    return out;
  }

  // Role zmienione względem domyślnych (w kolejności ROLE_IDS).
  const changedActions = map => ROLE_IDS.filter(r => (map[r] ?? null) !== DEFAULT_ACTIONS[r]);

  // `map` różni się od zapisanych nadpisań `actions`?
  function actionsDiffer(actions, map) {
    const a = effectiveActions(actions);
    return ROLE_IDS.some(r => (a[r] ?? null) !== (map[r] ?? null));
  }

  const hasActions = actions => !!actions && ROLE_IDS.some(r => actions[r] != null);

  // --- koło szybkich akcji (zestaw → kierunek → akcja) ---

  // Koło efektywne: {reading: {kierunek: akcja|null}, files: {...}}. Zestaw nieobecny
  // w `quick` = wbudowany; obecny = tylko to, co wymienia (reszta pusta).
  function effectiveQuick(quick) {
    const out = {};
    for (const set of QUICK_SETS) {
      const src = quick && quick[set] !== undefined ? quick[set] : DEFAULT_QUICK[set];
      out[set] = {};
      for (const d of QUICK_DIRS) {
        const a = src[d];
        out[set][d] = a != null && a !== "none" && quickAllowed(set, a) ? a : null;
      }
    }
    return out;
  }

  const quickSetSame = (set, m) => QUICK_DIRS.every(d => (m[d] ?? null) === (DEFAULT_QUICK[set][d] ?? null));

  // Minimalne nadpisania: tylko zestawy różne od wbudowanych, w nich tylko niepuste kierunki.
  function quickOverrides(map) {
    const out = {};
    for (const set of QUICK_SETS) {
      const m = map[set] || {};
      if (quickSetSame(set, m)) continue;
      out[set] = {};
      for (const d of QUICK_DIRS) if (m[d] != null) out[set][d] = m[d];
    }
    return out;
  }

  // Zestawy zmienione względem wbudowanych.
  const changedQuick = map => QUICK_SETS.filter(set => !quickSetSame(set, map[set] || {}));

  // `map` różni się od zapisanego `quick`?
  function quickDiffer(quick, map) {
    const a = effectiveQuick(quick);
    return QUICK_SETS.some(set => QUICK_DIRS.some(d => (a[set][d] ?? null) !== ((map[set] || {})[d] ?? null)));
  }

  const hasQuick = quick => !!quick && QUICK_SETS.some(set => quick[set] !== undefined);

  // Fizyczne kontrolki, które w układzie `layout` (mapowanie `map`) pełnią daną rolę —
  // żeby przy roli „RB” pokazać, jaki przycisk jest nią na tym padzie.
  const controlsFor = (map, role) => CONTROL_IDS.filter(c => map[c] === role);

  // Minimalne nadpisania: tylko kontrolki różniące się od domyślnych układu.
  function overrides(layout, map) {
    const def = defaultMap(layout), out = {};
    for (const c of CONTROL_IDS) if (map[c] !== undefined && map[c] !== def[c]) out[c] = map[c];
    return out;
  }

  // Kontrolki zmienione względem domyślnych układu (w kolejności CONTROL_IDS).
  function changed(layout, map) {
    const def = defaultMap(layout);
    return CONTROL_IDS.filter(c => map[c] !== def[c]);
  }

  // `map` zmieniło układ względem zapisanych nadpisań `layouts`?
  function differs(layouts, layout, map) {
    const a = effective(layouts, layout);
    return CONTROL_IDS.some(c => a[c] !== map[c]);
  }

  // Nowe `layouts`: układ `layout` zastąpiony nadpisaniami z `map`, reszta układów
  // (też tych, których użytkownik nie otworzył) nietknięta. Pusty układ znika.
  function withLayout(layouts, layout, map) {
    const next = {};
    for (const id of LAYOUT_IDS) if (id !== layout && layouts && layouts[id] && Object.keys(layouts[id]).length) next[id] = { ...layouts[id] };
    const ov = overrides(layout, map);
    if (Object.keys(ov).length) next[layout] = ov;
    return next;
  }

  const hasOverrides = layouts => !!layouts && LAYOUT_IDS.some(id => layouts[id] && Object.keys(layouts[id]).length);

  // Wartość do zapisu (obiekt JS dla luaSerialize) albo null, gdy ani żaden układ,
  // ani akcje, ani koło nie mają nadpisań — wtedy wartość się USUWA, a nie zostawia
  // szkielet. `actions` i `quick` są opcjonalne; tylko niepuste wchodzą do wartości
  // (zestaw koła może być pustą tabelą: koło bez akcji to też nadpisanie).
  function toValue(layouts, actions, quick) {
    const hasL = hasOverrides(layouts), hasA = hasActions(actions), hasQ = hasQuick(quick);
    if (!hasL && !hasA && !hasQ) return null;
    const out = { version: VERSION };
    if (hasL) {
      out.layouts = {};
      for (const id of LAYOUT_IDS) if (layouts[id] && Object.keys(layouts[id]).length) out.layouts[id] = { ...layouts[id] };
    }
    if (hasA) {
      out.actions = {};
      for (const r of ROLE_IDS) if (actions[r] != null) out.actions[r] = actions[r];
    }
    if (hasQ) {
      out.quick = {};
      for (const set of QUICK_SETS) {
        if (quick[set] === undefined) continue;
        out.quick[set] = {};
        for (const d of QUICK_DIRS) if (quick[set][d] != null) out.quick[set][d] = quick[set][d];
      }
    }
    return out;
  }

  function toLiteral(layouts, actions, quick) {
    const v = toValue(layouts, actions, quick);
    return v === null ? null : LUA.luaSerialize(v);
  }

  // --- czytanie ---

  const tbl = v => v instanceof Map ? v : null;
  const q = x => typeof x === "string" ? JSON.stringify(x) : String(x instanceof Map ? "(tabela)" : x);

  // Wartość z luaParse (Map) → {state:"ok", layouts, actions} albo {state:"bad", reason}.
  // Ścisłość jak w serwerze (padmap.go) — to, co serwer odrzuciłby przy zapisie,
  // jest tu „bad”, więc panel nie nadpisze po cichu niezrozumiałych danych.
  function fromValue(v) {
    const top = tbl(v);
    if (!top) return { state: "bad", reason: t("wartość nie jest tabelą") };
    for (const k of top.keys()) {
      if (k !== "version" && k !== "layouts" && k !== "actions" && k !== "quick") return { state: "bad", reason: t("nieznany klucz %1 w padmap", q(k)) };
    }
    if (top.get("version") !== VERSION) {
      return { state: "bad", reason: t("wersja %1 zamiast %2 — KOPad zignoruje całość", top.has("version") ? q(top.get("version")) : t("(brak)"), VERSION) };
    }
    const layouts = {};
    if (top.has("layouts")) {
      const L = tbl(top.get("layouts"));
      if (!L) return { state: "bad", reason: t("layouts nie jest tabelą") };
      for (const [name, ov] of L) {
        if (typeof name !== "string" || !isLayout(name)) return { state: "bad", reason: t("nieznany układ %1", q(name)) };
        const O = tbl(ov);
        if (!O) return { state: "bad", reason: t("układ %1 nie jest tabelą", q(name)) };
        const map = {};
        for (const [ctl, role] of O) {
          if (typeof ctl !== "string" || !CONTROL_IDS.includes(ctl)) return { state: "bad", reason: t("nieznana kontrolka %1 w układzie %2", q(ctl), q(name)) };
          if (typeof role !== "string" || !ROLE_IDS.includes(role)) return { state: "bad", reason: t("nieznana rola %1 dla %2 w układzie %3", q(role), q(ctl), q(name)) };
          map[ctl] = role;
        }
        if (Object.keys(map).length) layouts[name] = map;
      }
    }
    const actions = {};
    if (top.has("actions")) {
      const A = tbl(top.get("actions"));
      if (!A) return { state: "bad", reason: t("actions nie jest tabelą") };
      for (const [role, act] of A) {
        if (typeof role !== "string" || !ROLE_IDS.includes(role)) return { state: "bad", reason: t("nieznana rola %1 w actions", q(role)) };
        if (typeof act !== "string" || !ACTION_IDS.includes(act)) return { state: "bad", reason: t("nieznana akcja %1 dla roli %2", q(act), q(role)) };
        actions[role] = act;
      }
    }
    const quick = {};
    if (top.has("quick")) {
      const Q = tbl(top.get("quick"));
      if (!Q) return { state: "bad", reason: t("quick nie jest tabelą") };
      for (const [set, dirs] of Q) {
        if (typeof set !== "string" || !QUICK_SETS.includes(set)) return { state: "bad", reason: t("nieznany zestaw %1 w quick", q(set)) };
        const D = tbl(dirs);
        if (!D) return { state: "bad", reason: t("zestaw %1 w quick nie jest tabelą", q(set)) };
        quick[set] = {};
        for (const [d, act] of D) {
          if (typeof d !== "string" || !QUICK_DIRS.includes(d)) return { state: "bad", reason: t("nieznany kierunek %1 w quick.%2", q(d), set) };
          if (typeof act !== "string" || !quickAllowed(set, act)) return { state: "bad", reason: t("akcja %1 niedozwolona w quick.%2", q(act), set) };
          if (act !== "none") quick[set][d] = act;
        }
      }
    }
    return { state: "ok", layouts, actions, quick };
  }

  // Literał → to samo co fromValue; brak literału = brak wartości.
  function parse(lit) {
    if (lit === undefined || lit === null) return { state: "absent", layouts: {}, actions: {}, quick: {} };
    let v;
    try { v = LUA.luaParse(lit); } catch (e) { return { state: "bad", reason: t("to nie jest poprawny literał Lua: %1", e.message) }; }
    return fromValue(v);
  }

  // Opis mapowania dla czytnika ekranu (aria-label sylwetki).
  function describe(layout, map, actions) {
    const parts = CONTROL_IDS.map(c => t("%1 (%2) działa jak %3", printedSpoken(layout, c), POSITIONS[c], roleLabel(map[c], actions)));
    return t("Sylwetka pada, układ %1. %2.", LAYOUT_SHORT[layout], parts.join("; "));
  }

  return {
    ID, VERSION, LAYOUT_IDS, CONTROL_IDS, ROLE_IDS, ACTION_IDS, ACTION_GROUPS, IDENTITY, DEFAULTS, DEFAULT_ACTIONS,
    LAYOUT_LABELS, LAYOUT_SHORT, ACTION_LABELS, PRINTED, POSITIONS, ROLE_LABELS,
    printed, printedSpoken, roleName, roleLabel, actionLabel, defaultMap, effective, overrides, changed, differs,
    effectiveActions, actionOverrides, changedActions, actionsDiffer, hasActions, controlsFor,
    withLayout, hasOverrides, toValue, toLiteral, fromValue, parse, describe,
    QUICK_DIRS, QUICK_DIR_LABELS, QUICK_SETS, QUICK_SET_LABELS, QUICK_FILES_ACTIONS, DEFAULT_QUICK,
    quickAllowed, effectiveQuick, quickOverrides, changedQuick, quickDiffer, hasQuick,
  };
})();

if (typeof module !== "undefined") module.exports = Padmap;

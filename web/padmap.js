// Gamepad button mapping for the KOPad plugin (TASK-25, TASK-26, TASK-27;
// decisions PC-010, PC-011, PC-012, PC-014). Pure editor logic from the panel -- no DOM,
// tested in node (tests/padmap_test.js), in the style of preview.js.
//
// Shared value: settings/kopad.lua, key `padmap`
//   { version = 1,
//     layouts = { <layout> = { <control> = "<role>" } },
//     actions = { <role> = "<action>" },
//     quick = { <set> = { <direction> = "<action>" } } }
// are OVERRIDES relative to the built-in defaults: `layouts` -- which physical
// button is which role (separately per pad layout), `actions` -- what a role does
// in reading (shared by all layouts, because it concerns the role, not the control),
// `quick` -- the quick-actions wheel under the right stick (PC-021, kopad TASK-26): the sets
// `reading` and `files` (file browser); a set present in the value
// replaces the built-in one entirely, a direction with no action is empty.
// The vocabulary (layouts, controls, roles, actions) is a contract with the kopad plugin (padmap.lua)
// and with the server (padmap.go) -- a change requires changing all three
// places; consistency with the server is enforced by TestPadmapVocabularyMatchesPanel.
//
// The value is written through luaSerialize (web/lua.js), so the literal is byte
// for byte the same as Sync.serialize on the reader (string keys, sorted).
"use strict";

// In node (tests) the page does not load i18n.js -- without a catalog t() returns the Polish key.
if (typeof t === "undefined" && typeof require !== "undefined") require("./i18n.js");

const Padmap = (() => {
  const LUA = typeof luaSerialize !== "undefined" ? { luaSerialize, luaParse }
    : (typeof require !== "undefined" ? require("./lua.js") : null);

  const ID = "settings/kopad.lua|padmap";
  const VERSION = 1;

  // Order as in the UI (valve last -- added in TASK-26).
  const LAYOUT_IDS = ["xbox", "playstation", "nintendo", "valve"];
  // Physical controls: SDL3 positions (the same on every pad).
  const CONTROL_IDS = ["south", "east", "west", "north", "back", "start",
    "lshoulder", "rshoulder", "ltrigger", "rtrigger"];
  // kopad roles (Xbox labels).
  const ROLE_IDS = ["a", "b", "x", "y", "select", "start", "lb", "rb", "lt", "rt"];

  // Role actions in reading (PC-014), grouped as in the UI (the groups are only
  // presentation -- <optgroup> in the panel; the vocabulary is the flat ACTION_IDS list).
  // The meaning of each is described by padmap.lua (ACTION_ORDER) on the plugin side.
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

  // What a role does in reading without an override (padmap.lua DEFAULT_ACTIONS). B: no
  // action identifier (null); since kopad TASK-11 it returns to the previous place.
  // Start = config_menu since kopad TASK-13 (earlier footer_menu).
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
  // Quick-actions wheel (PC-021): directions clockwise from the top
  // (the order of the wheel slices), sets and what is built into them (padmap.lua).
  const QUICK_DIRS = ["up", "up_right", "right", "down_right", "down", "down_left", "left", "up_left"];
  const QUICK_DIR_LABELS = {
    up: t("↑ w górę"), up_right: t("↗ w górę w prawo"), right: t("→ w prawo"), down_right: t("↘ w dół w prawo"),
    down: t("↓ w dół"), down_left: t("↙ w dół w lewo"), left: t("← w lewo"), up_left: t("↖ w górę w lewo"),
  };
  const QUICK_SETS = ["reading", "files"];
  const QUICK_SET_LABELS = { reading: t("Czytanie (EPUB i PDF)"), files: t("Przeglądarka plików") };
  // The file browser has no open book: only the library, menu and screen.
  const QUICK_FILES_ACTIONS = ["history", "favorites", "collections", "last_book", "top_menu", "file_browser",
    "night_mode", "rotate", "full_refresh", "frontlight_toggle", "frontlight_up", "frontlight_down",
    "screenshot", "cheat_sheet"];
  const DEFAULT_QUICK = {
    reading: { up: "toc", up_right: "toggle_bookmark", right: "forward_location", down_right: "book_map",
      down: "footer_menu", down_left: "history", left: "back_location", up_left: "fulltext_search" },
    files: { up: "history", up_right: "favorites", right: "collections", down: "last_book",
      left: "top_menu", up_left: "file_browser" },
  };
  // Whether an action can sit in a set (x_modifier never; `none` = an empty direction).
  function quickAllowed(set, a) {
    if (!ACTION_IDS.includes(a) || a === "x_modifier") return false;
    return set !== "files" || a === "none" || QUICK_FILES_ACTIONS.includes(a);
  }

  // Description of the default behaviour of a role to which no action is assigned by default.
  const NO_ACTION_LABEL = t("Bez akcji KOPada");

  const IDENTITY = {
    south: "a", east: "b", west: "x", north: "y", back: "select", start: "start",
    lshoulder: "lb", rshoulder: "rb", ltrigger: "lt", rtrigger: "rt",
  };

  // Built-in overrides relative to identity (kopad: padmap.lua, M.LAYOUTS).
  // Nintendo: the printed A is on the east, so the role follows the print.
  // Valve: positions as on Xbox (identity), only the printed labels differ.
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

  // Labels PRINTED on a given pad -- for positions (south = the bottom button etc.).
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
  // Text read by a screen reader (symbols are not always pronounced).
  const PRINTED_SPOKEN = {
    playstation: { south: t("krzyżyk"), east: t("kółko"), west: t("kwadrat"), north: t("trójkąt") },
    nintendo: { back: t("minus"), start: t("plus") },
  };

  const POSITIONS = {
    south: t("dolny przycisk"), east: t("prawy przycisk"), west: t("lewy przycisk"), north: t("górny przycisk"),
    back: t("środkowy lewy"), start: t("środkowy prawy"),
    lshoulder: t("lewy bumper"), rshoulder: t("prawy bumper"), ltrigger: t("lewy spust"), rtrigger: t("prawy spust"),
  };

  // Roles: Xbox names as in the kopad documentation.
  const ROLE_NAMES = {
    a: "A", b: "B", x: "X", y: "Y", lb: "LB", rb: "RB",
    select: "Select", start: "Start", lt: "LT", rt: "RT",
  };
  // Short description of an action for the role label ("RB (następna strona)").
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
  // Role name with a short description of what it does in reading: default or according to
  // `actions` (effective actions from effectiveActions) -- the description does not lie after a rebind.
  const roleName = role => ROLE_NAMES[role] || String(role);
  function roleLabel(role, actions) {
    const name = roleName(role);
    const a = actions ? actions[role] : DEFAULT_ACTIONS[role];
    return a == null ? name : `${name} (${ACTION_SHORT[a] || a})`;
  }
  // Default labels (without action overrides).
  const ROLE_LABELS = Object.fromEntries(ROLE_IDS.map(r => [r, roleLabel(r)]));

  // Default layout mapping: identity + built-in overrides.
  function defaultMap(layout) {
    if (!isLayout(layout)) throw new Error(t("nieznany układ %1", layout));
    return { ...IDENTITY, ...DEFAULTS[layout] };
  }

  // Effective layout mapping: defaults + overrides from `layouts` (controls
  // not listed keep their defaults -- the same as in kopad).
  function effective(layouts, layout) {
    return { ...defaultMap(layout), ...((layouts && layouts[layout]) || {}) };
  }

  // --- actions (role -> action in reading) ---

  // Effective actions: defaults + overrides; value null = "no KOPad action" (B).
  function effectiveActions(actions) {
    const out = {};
    for (const r of ROLE_IDS) {
      const v = actions && actions[r];
      out[r] = v !== undefined && ACTION_IDS.includes(v) ? v : DEFAULT_ACTIONS[r];
    }
    return out;
  }

  // Minimal overrides: only roles whose action differs from the default.
  function actionOverrides(map) {
    const out = {};
    for (const r of ROLE_IDS) if (map[r] != null && map[r] !== DEFAULT_ACTIONS[r]) out[r] = map[r];
    return out;
  }

  // Roles changed relative to the defaults (in ROLE_IDS order).
  const changedActions = map => ROLE_IDS.filter(r => (map[r] ?? null) !== DEFAULT_ACTIONS[r]);

  // Does `map` differ from the saved `actions` overrides?
  function actionsDiffer(actions, map) {
    const a = effectiveActions(actions);
    return ROLE_IDS.some(r => (a[r] ?? null) !== (map[r] ?? null));
  }

  const hasActions = actions => !!actions && ROLE_IDS.some(r => actions[r] != null);

  // --- quick-actions wheel (set -> direction -> action) ---

  // Effective wheel: {reading: {direction: action|null}, files: {...}}. A set absent
  // from `quick` = built-in; present = only what it lists (the rest empty).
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

  // Minimal overrides: only sets different from the built-in ones, within them only non-empty directions.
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

  // Sets changed relative to the built-in ones.
  const changedQuick = map => QUICK_SETS.filter(set => !quickSetSame(set, map[set] || {}));

  // Does `map` differ from the saved `quick`?
  function quickDiffer(quick, map) {
    const a = effectiveQuick(quick);
    return QUICK_SETS.some(set => QUICK_DIRS.some(d => (a[set][d] ?? null) !== ((map[set] || {})[d] ?? null)));
  }

  const hasQuick = quick => !!quick && QUICK_SETS.some(set => quick[set] !== undefined);

  // Physical controls that play a given role in layout `layout` (mapping `map`) --
  // so that next to the "RB" role we can show which button is it on this pad.
  const controlsFor = (map, role) => CONTROL_IDS.filter(c => map[c] === role);

  // Minimal overrides: only controls differing from the layout defaults.
  function overrides(layout, map) {
    const def = defaultMap(layout), out = {};
    for (const c of CONTROL_IDS) if (map[c] !== undefined && map[c] !== def[c]) out[c] = map[c];
    return out;
  }

  // Controls changed relative to the layout defaults (in CONTROL_IDS order).
  function changed(layout, map) {
    const def = defaultMap(layout);
    return CONTROL_IDS.filter(c => map[c] !== def[c]);
  }

  // Did `map` change the layout relative to the saved `layouts` overrides?
  function differs(layouts, layout, map) {
    const a = effective(layouts, layout);
    return CONTROL_IDS.some(c => a[c] !== map[c]);
  }

  // New `layouts`: layout `layout` replaced with the overrides from `map`, the other layouts
  // (also those the user has not opened) untouched. An empty layout disappears.
  function withLayout(layouts, layout, map) {
    const next = {};
    for (const id of LAYOUT_IDS) if (id !== layout && layouts && layouts[id] && Object.keys(layouts[id]).length) next[id] = { ...layouts[id] };
    const ov = overrides(layout, map);
    if (Object.keys(ov).length) next[layout] = ov;
    return next;
  }

  const hasOverrides = layouts => !!layouts && LAYOUT_IDS.some(id => layouts[id] && Object.keys(layouts[id]).length);

  // The value to save (a JS object for luaSerialize) or null when neither a layout,
  // nor actions, nor the wheel has overrides -- then the value is REMOVED, and no
  // skeleton is left. `actions` and `quick` are optional; only non-empty ones go into the value
  // (a wheel set may be an empty table: a wheel with no actions is also an override).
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

  // --- reading ---

  const tbl = v => v instanceof Map ? v : null;
  const q = x => typeof x === "string" ? JSON.stringify(x) : String(x instanceof Map ? "(tabela)" : x);

  // Value from luaParse (Map) -> {state:"ok", layouts, actions} or {state:"bad", reason}.
  // Strictness as on the server (padmap.go) -- what the server would reject on save
  // is "bad" here, so the panel will not silently overwrite data it does not understand.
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

  // Literal -> the same as fromValue; no literal = no value.
  function parse(lit) {
    if (lit === undefined || lit === null) return { state: "absent", layouts: {}, actions: {}, quick: {} };
    let v;
    try { v = LUA.luaParse(lit); } catch (e) { return { state: "bad", reason: t("to nie jest poprawny literał Lua: %1", e.message) }; }
    return fromValue(v);
  }

  // Mapping description for a screen reader (aria-label of the silhouette).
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

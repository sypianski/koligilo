// koligilo panel - vanilla JS, no dependencies. Two modes:
//  • desktop (`koligilo`): /api/local/* exists; in desktop mode (TASK-15)
//    /api/admin/* is served by the built-in server, in "Mój serwer" (my server) mode by a proxy
//    with the token attached by the local process,
//  • server (`koligilo serve`): admin token in localStorage.
"use strict";

const app = document.getElementById("app");

// "Wtyczki" (plugins) view (TASK-33): one page with a matrix, the add wizard in a sheet
// (S.addSheet). The plugins' own settings are sections of "Ustawienia czytników" (reader settings; PLUG_SECS, TASK-74).
// TASK-74: the plugins' own settings (Rosetta, AI Assistant, KOPad) are sections of "Ustawienia czytników"
// (S.valSec = pl-…), not a separate screen under Plugins. For the user they are also "reader settings".
const PLUG_SECS = ["pl-rosetta", "pl-assistant", "pl-kopad"];
const plugSecOpen = id => S.tab === "wspolne" && S.valSec === id;
function openPlugSec(id) { S.valSec = id; S.valEx = null; S.valQ = ""; secReveal = true; showTab("wspolne"); }
const STEPS_KEY = "koligilo.plugSteps"; // "Zrozumiano" (understood) on the "Trzy kroki" (three steps) note (remembered in this browser)
function stepsGet() { try { return localStorage.getItem(STEPS_KEY) !== "0"; } catch { return true; } }
const PLUGOTHER_KEY = "koligilo.plugOther"; // "Pokaż ręczne i wbudowane" (show manual and built-in) in the plugin matrix (TASK-77)
function plugOtherGet() { try { return localStorage.getItem(PLUGOTHER_KEY) === "1"; } catch { return false; } }
function stepsSet(on) { try { localStorage.setItem(STEPS_KEY, on ? "1" : "0"); } catch {} }

const S = {
  mode: null,          // "desktop" | "serve"
  local: null,         // /api/local/config: {mode, chosen, server, public_url, moved_to, …}
  state: null,         // /api/admin/state
  tab: "urzadzenia",
  error: null,
  wizardChoice: "local",
  srvMsg: null,        // "Aplikacja" (app) view: {sec, ok, text} - result of an action under its button in section sec (srvNote)
  upd: null,           // /api/local/update: state of checking for and downloading a new app version (TASK-76), desktop mode only
  updHide: null,       // version the user postponed with the "Później" (later) button (besides being remembered in localStorage)
  updMsg: null,        // error of the last banner action
  updBusy: false,      // "Sprawdź teraz" (check now) in progress in settings
  addrEdit: false,     // "Aplikacja" view -> Server: the "change address" field is expanded
  srvCopied: null,     // "Aplikacja" view: result of "Kopiuj" (copy) next to the address for readers ("ok" | "fail")
  srvBusy: false,
  busy: false,
  usb: null,           // {readers, adb} - desktop mode only
  usbBusy: null,       // id of the reader being paired
  usbMsg: null,
  addReader: null,     // adding a reader (TASK-59, TASK-78): {step: 1|2, way: "usb"|"url"|"zip" (how the plugin is DELIVERED), picked, privOpen, copied, open}; null = closed, default step 1
  pairDismissed: [],   // ids of pairing requests dismissed with Esc/a click on the dialog backdrop (TASK-78); then a single "Pokaż kod" (show code) line remains
  pairErr: null,       // error from approving/rejecting a request, shown in the request dialog
  devMenu: null,       // id of the reader with the "⋯" menu open (TASK-59)
  howOpen: {},         // expanded "Szczegóły" (details) of topics in "Jak to działa" (how it works): topic id -> bool
  devOpen: {},         // expanded rows of the reader list: id -> bool (no entry = only a new reader is open)
  devEdit: null,       // open bar under a reader row: {id, mode: "rename"|"forget", name, busy, error} (TASK-29)
  rvCode: "",          // code being typed in from the reader
  rvFound: null,       // {name, platform, ...} after the code is checked
  rvMsg: null,
  rvBusy: false,
  acc: null,           // /api/admin/accounts
  dr: {},              // drafts of account forms (survive re-rendering)
  accOpen: null,       // service whose form dialog is open in the "Konta" (accounts) view: "kosync" | "wallabag" | "cloud" | "opds" | "targets" | "rosetta" (TASK-31)
  accMsg: {},          // per-form messages: {ok, text}
  accFilter: "all",    // service list filter: "all" | "warn" | "partial" (not persisted)
  accMenu: null,       // open ⋯ menu in the sub-accounts table: "cloud:<i>"
  accDone: null,       // {text}: save confirmation after the form dialog closes
  accBusy: null,       // which form is being saved
  accTesting: null,    // path of the "Sprawdź połączenie" (check connection) in progress (TASK-31)
  valDrafts: {},       // value editors: id -> {type, text, bool, error, isNew}
  valMsg: {},          // per-value messages: {ok, text}
  valBusy: null,       // id of the value being saved/loaded
  valNew: {},          // drafts of new values (key outside the catalog): groupId -> {key, type, text, bool, error}
  valSec: null,        // section selected in the index of the "Ustawienia czytników" view (KO section id, null = first, TASK-32)
  valQ: "",           // "Szukaj ustawienia" (search setting) field in the "Ustawienia czytników" view (TASK-32)
  valSel: null,        // selected setting (id) - opens the page preview panel (TASK-23, web/preview.js)
  valFull: {},         // full literals of truncated previews: id -> {t, lit}
  valAdv: false,       // is the "Zaawansowane" (advanced) section expanded?
  valOpen: {},         // expanded categories/descriptions in the settings view: key -> true
  valEx: null,         // expanded setting row (id) - one at a time (TASK-32)
  valDev: null,        // reader selected on the "Pokaż dla" (show for) bar (id) or null = all (TASK-32)
  rgScope: "",         // reader group whose point of view "Ustawienia czytników" is edited from; "" = shared (TASK-90)
  rg: { edit: null, del: null, busy: false, error: null, msg: null }, // "Grupy czytników" (reader groups) card in "Urządzenia" (devices) (TASK-90): edit {id|null, name, scoped: [catalog group ids]}, del = id of the group to delete
  grp: { cats: { wyglad: true }, rows: {}, menu: null, snack: null, never: false, busy: false }, // "Co synchronizować" (what to sync) view (TASK-30): expanded sections and rows, open "⋯" menu, "Cofnij" (undo) bar
  ctl: {},             // drafts of numeric/text control fields: id(+part) -> text
  pad: { view: "btn", layout: "xbox", drafts: {}, fresh: false, msg: null, busy: false, actDraft: null, actMsg: null, qDraft: null, qMsg: null }, // gamepad mapping editor (TASK-25): drafts layout -> {control: role}; actDraft (TASK-27) role -> in-reading action; qDraft (kopad TASK-26) set -> {direction: action}

  // plugins (TASK-10/11); TASK-33: one page + the "Dodaj wtyczkę" (add plugin) sheet,
  // TASK-20: favourite stars.
  plugins: null,       // /api/admin/plugins -> list of PluginVersion
  fontView: "lib",     // inner tab of "Czcionki" (fonts): "lib" | "cat" | "dev" (TASK-38)
  fontScript: "all",   // script filter in the recommended catalog
  fontOpen: {},        // expanded families in the Library: name -> true
  fontAddedOpen: false, // expanded "Dodane" (added) list in the catalog
  dicts: null,         // /api/admin/dicts -> StarDict dictionaries in the store (TASK-55)
  dictJobs: {},        // downloads from the catalog in progress or failed: catalog id -> {state, error, done, total}
  dictCat: null,       // KOReader dictionary catalog (GET /api/admin/dict-catalog, loaded once)
  dictSheet: false,    // "Dodaj słownik" (add dictionary) sheet (catalog), TASK-58
  dictQ: "", dictIn: [], dictOut: [], dictLangOpen: null, dictLangQ: { in: "", out: "" }, dictLangHi: 0, dictTab: "cat", dictOrigin: "", dictOnly: false, // catalog filters (languages: lists of codes)
  dictShown: 50,       // how many catalog rows are drawn ("Pokaż więcej" = show more)
  dictPick: new Set(), // selected in the catalog (id) - "Pobierz zaznaczone" (download selected), TASK-58
  dictSel: new Set(),  // selected in the library (sha256) - "Usuń zaznaczone" (delete selected), TASK-60
  dictSort: "size",    // catalog order: "size" (largest) | "name" (A-Z), TASK-60
  dictMsg: null,       // message {ok, text}
  dictBusy: false,     // upload in progress
  plugSteps: stepsGet(), // is the "Trzy kroki" note visible?
  addSheet: null,      // "Dodaj wtyczkę" sheet: see newSheet()
  plugFlash: null,     // Set of directories of freshly added plugins: the matrix row is highlighted for a few seconds (TASK-54)
  plugToast: null,     // message after adding plugins (at the bottom of the page, disappears on its own)
  plugSel: null,       // plugin selected in the "Zainstalowane" (installed) matrix: {dir, dev|null} (TASK-33)
  plugMsg: null,       // message after saving assignments: {ok, text}
  favBusy: null,       // key of the favourite being saved
  favOnly: false,      // "Tylko ulubione" (favourites only) filter in the "Zainstalowane" matrix (TASK-20 AC2)
  otherQ: "",          // "Szukaj wśród" (search among) field for manual and built-in plugins (TASK-77)
  plugOther: plugOtherGet(), // show manual and built-in plugins as grey matrix rows (remembered in the browser)
  builtinOpen: false,  // are the "Wbudowane w KOReadera" (built into KOReader) rows expanded?
  plugFilter: "all",   // matrix filter by state: all | attn | wait | upd | consent | bad
  plugLegend: false,   // is the symbol legend expanded?
  plugFrom: null,      // id of the button that opened the details drawer (focus returns there after Esc)
  gallery: null,       // /api/admin/gallery -> {repos, total, page, updated_at, note, stale}
  galQ: "",
  galSort: "stars",
  galFilter: "all",     // filter of gallery results in the "Dodaj wtyczkę" sheet: all | author | panel | update
  galPage: 1,
  galBusy: false,
  uploadBusy: false,
  uploadMsg: null,
  devPluginBusy: null,
  approveBusy: null,    // sha of the reader's version being approved (TASK-12 addendum)

  // gallery plugin updates (TASK-12)
  galUpdates: null,     // /api/admin/gallery/updates -> {updates, updated_at, note}
  galUpdatesBusy: false,
  galUpdateBusy: null,  // repo being updated
  galUpdateMsg: {},     // per repo: {ok, text}
};

// ---------------------------------------------------------------- DOM

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const kid of kids.flat(Infinity)) {
    if (kid == null || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
}

// ---------------------------------------------------------------- app shell (TASK-16)
// Icons: our own SVG paths (constant strings, no server data), no libraries.
// Theme only - view tabs carry text labels only (icons alone did not tell what is where).

const ICONS = {
  auto: '<circle cx="12" cy="12" r="8"/><path d="M12 4a8 8 0 0 0 0 16z" fill="currentColor"/>',
  light: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"/>',
  dark: '<path d="M19.5 14.5A7.5 7.5 0 0 1 9.5 4.5a7.5 7.5 0 1 0 10 10z"/>',
};
function icon(name) {
  const s = h("span", { class: "ico", "aria-hidden": "true" });
  s.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">${ICONS[name]}</svg>`;
  return s.firstChild;
}

// Views: [id, label, counter?]. Order = Alt+1…9 shortcuts. "Aplikacja"
// (formerly "Ustawienia" in the sidebar footer) is an ordinary tab; "Ustawienia czytników"
// is the former "Wspólne ustawienia" (shared settings) - two different things, so two different names.
// TASK-33: "Wtyczki" is a single page (matrix + "Dodaj wtyczkę" sheet, see
// pluginsTab()). TASK-26: "Ustawienia
// czytników" are device/KOReader settings; the plugins' own settings (e.g.
// KOPad button mapping) are separate sections in the "Ustawienia czytników" index (TASK-74).
const VIEWS = [
  ["urzadzenia", t("Urządzenia"), st => st.devices.length, n => tp(n, "czytnik połączony", "czytniki połączone", "czytników połączonych")],
  ["grupy", t("Co synchronizować")],
  ["konta", t("Konta")],
  ["wspolne", t("Ustawienia czytników"), st => st.values.filter(v => !v.deleted).length, n => tp(n, "wspólne ustawienie", "wspólne ustawienia", "wspólnych ustawień")],
  ["zawartosc", t("Zawartość")],
  ["jak", t("Jak to działa")],
  ["ustawienia", t("Aplikacja")],
];

// "Zawartość" (content, TASK-73): one navigation entry for plugins, fonts and dictionaries. The views still have
// their own ids (S.tab, #wtyczki etc.), so refresh and old addresses work unchanged; the navigation
// tab and the header are shared, and inner tabs switch between the views.
const CONTENT_VIEWS = [
  ["wtyczki", t("Wtyczki"), () => null], // the state does not carry the plugin count without a separate request
  ["czcionki", t("Czcionki"), st => (st.fonts || []).length],
  ["slowniki", t("Słowniki"), () => (S.dicts || []).length],
];
const CONTENT_IDS = CONTENT_VIEWS.map(v => v[0]);
const navOf = tab => CONTENT_IDS.includes(tab) ? "zawartosc" : tab;
function contentTabs(st) {
  const go = (id, focus) => { showTab(id); if (focus) document.getElementById("ctab-" + id)?.focus(); };
  return h("div", { class: "tabs ctabs", role: "tablist", "aria-label": t("Zawartość") },
    CONTENT_VIEWS.map(([id, label, count], i) => {
      const n = count(st), cur = S.tab === id;
      return h("button", {
        type: "button", role: "tab", id: "ctab-" + id, "aria-selected": String(cur), "aria-controls": "view-body",
        tabindex: cur ? "0" : "-1", class: "tab" + (cur ? " selected" : ""), onclick: () => go(id),
        onkeydown: ev => {
          const d = { ArrowRight: 1, ArrowLeft: -1 }[ev.key], home = ev.key === "Home", end = ev.key === "End";
          if (d == null && !home && !end) return;
          ev.preventDefault();
          go(CONTENT_IDS[home ? 0 : end ? CONTENT_IDS.length - 1 : (i + d + CONTENT_IDS.length) % CONTENT_IDS.length], true);
        },
      }, label, n ? ` (${n})` : "");
    }));
}

// Theme: "auto" (per prefers-color-scheme) | "light" (paper) | "dark" (inverted e-ink).
// Caption under the view header (TASK-29): one line instead of an intro card. A view with no entry has none.
function plPl(n, one, few, many) { return tp(n, one, few, many); } // logic in i18n.js
const VIEW_SUB = {
  urzadzenia: st => st.devices.length === 0 ? t("Nie połączono jeszcze żadnego czytnika")
    : `${st.devices.length} ${tp(st.devices.length, "czytnik połączony", "czytniki połączone", "czytników połączonych")}`,
  wspolne: () => t("Wspólna wersja ustawień. Czytnik bez wpisu zostaje przy własnym."),
  czcionki: st => fontSentence(st.fonts || []),
  slowniki: () => S.dicts ? dictSentence(S.dicts.filter(d => d.active && d.approved)) : "",
};
// The view's main action, on the right of the header (TASK-69; formerly each view put it somewhere else).
const VIEW_ACT = {
  wtyczki: () => h("button", { type: "button", id: "b-add", class: "primary view-act", onclick: () => openAddSheet("galeria") }, t("＋ Dodaj wtyczkę")),
  czcionki: () => h("button", { type: "button", class: "primary view-act", id: "b-font-add", disabled: S.fontBusy,
    onclick: () => { if (S.fontView !== "lib") { S.fontView = "lib"; render(); } document.getElementById("f-font-files")?.click(); } }, t("＋ Dodaj czcionki")),
  slowniki: () => h("button", { type: "button", class: "primary view-act", id: "b-dict-add", onclick: openDictSheet }, t("＋ Dodaj słownik")),
  // narrower window (≤1100 px): the preview does not fit beside the list, so it opens on demand as a panel (TASK-73)
  // scope, search and (on a narrower window) the preview button sit in the header (TASK-32)
  wspolne: () => h("div", { class: "vh-ctl" },
    rgScopeMenu(),
    KOMAP && findBar(),
    !PV_WIDE.matches && !PLUG_SECS.includes(S.valSec) && h("button", {
      type: "button", class: "view-act", id: "b-pv", "aria-expanded": String(!!S.pvNarrow), "aria-controls": "pv",
      onclick: () => pvNarrowSet(!S.pvNarrow),
    }, S.pvNarrow ? t("Zamknij podgląd") : t("Podgląd strony"))),
};

const THEME_KEY = "koligilo.theme";
function themeGet() { try { return localStorage.getItem(THEME_KEY) || "auto"; } catch { return "auto"; } }
function themeApply(t) {
  if (t === "light" || t === "dark") document.documentElement.dataset.theme = t;
  else delete document.documentElement.dataset.theme;
}
function themeSet(t) {
  try { if (t === "auto") localStorage.removeItem(THEME_KEY); else localStorage.setItem(THEME_KEY, t); } catch {}
  themeApply(t); render();
  document.querySelector(`#theme [data-t="${t}"]`)?.focus();
}
const THEME_OPTS = [["auto", t("Jak w systemie")], ["light", t("Jasny")], ["dark", t("Ciemny")]];
// Theme radiogroup - a node rebuilt on every render of the Settings view
// (unlike the former renderTheme(), which mutated a fixed #theme outside #app).
function themeControl() {
  const cur = themeGet();
  return h("div", { id: "theme", class: "theme", role: "radiogroup", "aria-label": t("Motyw") },
    THEME_OPTS.map(([t, label], i) => h("button", {
      type: "button", role: "radio", "aria-checked": String(cur === t), "aria-label": label, title: label,
      "data-t": t, tabindex: cur === t ? "0" : "-1", onclick: () => themeSet(t),
      onkeydown: ev => {
        const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key];
        if (d) { ev.preventDefault(); themeSet(THEME_OPTS[(i + d + THEME_OPTS.length) % THEME_OPTS.length][0]); }
      },
    }, icon(t), h("span", {}, label))));
}
themeApply(themeGet());

// Wizard only on first launch - the built-in server is already running then.
function needsWizard() { return S.mode === "desktop" && !(S.local?.chosen && S.local?.configured); }

// Tabs always have a label (no icon-only tabs). When the bar is too narrow it scrolls
// horizontally: on a view change the active tab lands in the middle, and on an ordinary
// refresh (every 3 s) it stays where the user put it. A dimmed edge
// (.more-l / .more-r) says there are more tabs on that side.
let navShownTab = null;
function navFit() {
  const nav = document.getElementById("nav");
  nav.classList.toggle("more-l", nav.scrollLeft > 4);
  nav.classList.toggle("more-r", nav.scrollLeft + nav.clientWidth < nav.scrollWidth - 4);
}
document.getElementById("nav").addEventListener("scroll", navFit, { passive: true });
window.addEventListener("resize", navFit);

function renderNav() {
  const ready = !!S.state && !needsWizard() && !(S.mode === "serve" && !adminToken());
  document.getElementById("shell").classList.toggle("bare", !ready);
  const nav = document.getElementById("nav");
  if (!ready) { nav.replaceChildren(); navShownTab = null; navFit(); return; }
  const keep = nav.scrollLeft;
  nav.replaceChildren(h("ul", {}, VIEWS.map(([id, label, count, what], i) => {
    const n = count ? count(S.state) : 0;
    const waiting = id === "urzadzenia" && S.state.pending.length > 0;
    // the counter always comes with a description of what it refers to (TASK-73): a bare number in parentheses said nothing
    const cnt = n > 0 && `${n} ${what(n)}`;
    // the screen-reader name also carries the counter and the "waiting" dot (TASK-69; the label alone lost them)
    const name = [label, cnt, waiting && t("czytnik czeka na połączenie")].filter(Boolean).join(", ");
    return h("li", {},
      h("button", {
        type: "button", class: "nav-item", id: "nav-" + id, "data-view": id, "aria-label": name,
        "aria-current": navOf(S.tab) === id ? "page" : null, "aria-keyshortcuts": "Alt+" + (i + 1),
        title: (cnt ? `${label}: ${cnt}` : label) + ` (Alt+${i + 1})`, onclick: () => showTab(id),
      },
        h("span", { class: "label", "data-t": label }, label), // data-t reserves the width of the bold label (TASK-74)
        waiting && h("span", { class: "pend", title: t("Czytnik czeka na połączenie") }),
        n > 0 && h("span", { class: "count" }, n)));
  })));
  nav.scrollLeft = keep;
  if (navShownTab !== S.tab) {
    const cur = nav.querySelector('[aria-current="page"]');
    if (cur) nav.scrollLeft = cur.offsetLeft - (nav.clientWidth - cur.offsetWidth) / 2;
    navShownTab = S.tab;
  }
  navFit();
}

// A screen reader hears only changes (TASK-73): the footer re-renders every 3 s, so it is not
// an aria-live region; the message goes to the hidden #live when the connection state changes or
// a new sync arrives (not on every "5 min temu" -> "6 min temu" change).
const liveSeen = {};
function announce(kind, key, text) {
  if (liveSeen[kind] === key) return;
  const first = !(kind in liveSeen);
  liveSeen[kind] = key;
  if (!first) document.getElementById("live").textContent = text;
}

function renderSync() {
  const el = document.getElementById("sync");
  const last = (S.state?.devices || []).filter(d => d.last_sync).sort((a, b) => new Date(b.last_sync.at) - new Date(a.last_sync.at))[0];
  const text = !S.state ? "" : last ? t("Ostatnia synchronizacja: %1 (%2)", ago(last.last_sync.at), last.name || last.model) : t("Jeszcze bez synchronizacji");
  if (el.textContent !== text) el.textContent = text;
  if (last) announce("sync", last.last_sync.at, text);
}

function explain(...paras) {
  return h("div", { class: "explain" }, paras.map(p => h("p", {}, p)));
}

// An intro that only takes up space above the content once read: a <details> with a one-sentence
// heading (it holds the gist, so even collapsed it still says something). Expanded by default until the
// user collapses it; the choice is remembered in this browser (localStorage), and when
// storage does not work - in page memory, so the 3 s refresh does not expand it back.
const FOLD_KEY = "koligilo.fold.";
const foldMem = {};
// The explanation is expanded on the first visit and collapsed from the next one (fresh panel load), unless
// the user expanded it themselves (TASK-74: on a phone the expanded one filled the whole first screen on every visit).
function foldOpen(key) {
  if (key in foldMem) return foldMem[key];
  try {
    const v = localStorage.getItem(FOLD_KEY + key);
    if (v === null) { localStorage.setItem(FOLD_KEY + key, "0"); foldMem[key] = true; return true; }
    return v !== "0";
  } catch { return true; }
}
function explainFold(key, title, ...paras) {
  return h("details", {
    class: "explain fold", open: foldOpen(key),
    ontoggle: ev => {
      const now = ev.target.open;
      if (now === foldOpen(key)) return;
      foldMem[key] = now;
      try { localStorage.setItem(FOLD_KEY + key, now ? "1" : "0"); } catch {}
    },
  }, h("summary", {}, title), paras.map(p => h("p", {}, p)));
}

function ago(iso) {
  if (!iso || iso.startsWith("0001")) return t("nigdy");
  const s = (Date.now() - new Date(iso)) / 1000;
  if (s < 60) return t("przed chwilą");
  if (s < 3600) return t("%1 min temu", Math.round(s / 60));
  if (s < 86400) return t("%1 godz. temu", Math.round(s / 3600));
  return new Date(iso).toLocaleDateString(I18n.lang() === "en" ? "en-GB" : "pl-PL", { day: "numeric", month: "long", year: "numeric" });
}

// ---------------------------------------------------------------- API

function adminToken() {
  try { return localStorage.getItem("koligilo.admin") || ""; } catch { return ""; }
}

// Header that guard() (desktop.go) requires on every /api/* request in desktop
// mode: simple cross-site requests (form, <img>, <script src>) cannot
// set it without a CORS preflight, and the panel never answers with
// Access-Control-Allow-*, so a foreign page will not get permission for it. In server
// mode (koligilo serve) the header is harmless - the server ignores it.
const HDR = "X-Koligilo";
// Panel language for the server (i18n.go translates the error/message fields and the group catalog based on this header).
const LANGH = () => ({ "X-Koligilo-Lang": I18n.lang() });

async function api(method, path, body) {
  const headers = { "Content-Type": "application/json", [HDR]: "1", ...LANGH() };
  if (S.mode === "serve") headers.Authorization = "Bearer " + adminToken();
  const r = await fetch(path, { method, headers, body: body ? JSON.stringify(body) : undefined });
  let data = null;
  try { data = await r.json(); } catch { /* empty response */ }
  if (!r.ok) {
    const e = new Error((data && data.error) || `HTTP ${r.status}`);
    e.status = r.status;
    throw e;
  }
  return data;
}

// apiRaw: like api(), but does not throw on an HTTP error - needed where the body
// of the error carries extra fields (e.g. "candidates" when installing from the gallery).
async function apiRaw(method, path, body) {
  const headers = { "Content-Type": "application/json", [HDR]: "1", ...LANGH() };
  if (S.mode === "serve") headers.Authorization = "Bearer " + adminToken();
  const r = await fetch(path, { method, headers, body: body ? JSON.stringify(body) : undefined });
  let data = null;
  try { data = await r.json(); } catch { /* empty response */ }
  return { ok: r.ok, status: r.status, data };
}

// apiUpload: multipart/form-data (plugin ZIP) - api() forces JSON, so this is
// a separate function. No Content-Type header: the browser adds the boundary itself.
async function apiUpload(path, formData) {
  const headers = { [HDR]: "1", ...LANGH() };
  if (S.mode === "serve") headers.Authorization = "Bearer " + adminToken();
  const r = await fetch(path, { method: "POST", headers, body: formData });
  let data = null;
  try { data = await r.json(); } catch { /* empty response */ }
  if (!r.ok) {
    const e = new Error((data && data.error) || `HTTP ${r.status}`);
    e.status = r.status;
    throw e;
  }
  return data;
}

async function detectMode() {
  const r = await fetch("/api/local/config", { headers: { [HDR]: "1", ...LANGH() } });
  if (r.ok) { S.mode = "desktop"; S.local = await r.json(); }
  else S.mode = "serve";
}

async function loadLocal() {
  try { S.local = await (await fetch("/api/local/config", { headers: { [HDR]: "1", ...LANGH() } })).json(); } catch { /* the previous one stays */ }
}

// Background refresh does not overlap a running one (TASK-85): on "Urządzenia" with a cable one
// pass waits for adb, and setInterval every 3 s does not wait for the previous one.
let refreshBusy = 0;
async function refresh(opt = {}) {
  if (opt.background && refreshBusy) return;
  refreshBusy++;
  try { return await refreshNow(opt); } finally { refreshBusy--; }
}

async function refreshNow(opt = {}) {
  if (S.mode === "desktop") await loadLocal();
  if (needsWizard()) return render();
  if (S.mode === "serve" && !adminToken()) return render();
  try {
    S.state = await api("GET", "/api/admin/state");
    rgApplyScope();
    S.error = null;
    if (S.tab === "wspolne") await valLoadFull();
    if (plugSecOpen("pl-kopad")) await padLoadFull(); // the full padmap (565 characters) exceeds the 400-character preview
    await dictsLoad(); // light list + jobs; counter in the navigation and the "Słowniki" (dictionaries) tab
    if (S.tab === "slowniki") await dictCatLoad();
    if (S.tab === "czcionki") {
      try { S.fontCat = (await api("GET", "/api/admin/font-catalog")).families; } catch (e) { S.fontCat = S.fontCat || null; S.error = e.message; }
    }
    if (S.tab === "konta" || S.tab === "grupy" || plugSecOpen("pl-rosetta")) { // the Rosetta section hints at a missing Rosetta key (TASK-42), "Co synchronizować" at a missing account (TASK-51)
      try { S.acc = await api("GET", "/api/admin/accounts"); } catch (e) { S.acc = null; S.error = e.message; }
    }
    if (S.tab === "wtyczki") {
      try { S.plugins = (await api("GET", "/api/admin/plugins")).plugins; } catch (e) { S.plugins = null; S.error = e.message; }
    }
    if (S.tab === "wtyczki" && !S.galUpdates) {
      try { S.galUpdates = await api("GET", "/api/admin/gallery/updates"); } catch (e) { S.galUpdates = null; S.error = e.message; }
    }
    if (S.tab === "wtyczki" && S.addSheet && S.addSheet.src === "galeria") {
      const qs = new URLSearchParams({ q: S.galQ, sort: S.galSort, page: String(S.galPage) });
      try { S.gallery = await api("GET", "/api/admin/gallery?" + qs); } catch (e) { S.gallery = null; S.error = e.message; }
    }
    if (usbWanted()) {
      try { S.usb = await (await fetch("/api/local/usb", { headers: { [HDR]: "1", ...LANGH() } })).json(); } catch { S.usb = null; }
    }
  } catch (e) {
    if (e.status === 401 && S.mode === "serve") {
      try { localStorage.removeItem("koligilo.admin"); } catch {}
      S.error = t("Token administratora nie pasuje — wklej go ponownie.");
    } else {
      S.error = e.message;
    }
  }
  // background refresh (every 3 s) does not re-render the panel when nothing changed: re-rendering
  // loses the screen reader's position and scrolls its page from the top again (TASK-73)
  if (opt.background && viewPrint() === lastPrint) return;
  render();
}

// ---------------------------------------------------------------- render

// Fingerprint of what is visible: the whole S (server data and view state), the language and the current minute (relative times).
let lastPrint = "";
function viewPrint() {
  try { return JSON.stringify(S) + "|" + I18n.lang() + "|" + Math.floor(Date.now() / 60000); } catch { return String(Math.random()); }
}

// Focus after re-rendering (TASK-73): an element with an id is found by id, and one without by position among
// the focusable elements of #app and by caption (label + text), so the keyboard does not return to the page start.
const FOCUSABLE = 'button, a[href], input, select, textarea, summary, [tabindex]:not([tabindex="-1"])';
function focusSig(el) {
  return el.tagName + "|" + (el.getAttribute("aria-label") || "") + "|" + (el.getAttribute("name") || "") + "|" + (el.textContent || "").trim().slice(0, 60);
}
function focusKey() {
  const el = document.activeElement;
  if (!el || el === app || !app.contains(el)) return null;
  if (el.id) return { id: el.id };
  return { i: [...app.querySelectorAll(FOCUSABLE)].indexOf(el), sig: focusSig(el) };
}
function focusRestore(k) {
  if (!k) return;
  let el = k.id ? document.getElementById(k.id) : null;
  if (!el && k.sig) {
    const list = [...app.querySelectorAll(FOCUSABLE)];
    el = list[k.i] && focusSig(list[k.i]) === k.sig ? list[k.i] : list.find(x => focusSig(x) === k.sig);
  }
  el?.focus({ preventScroll: true });
}

function render() {
  const focused = focusKey();
  const scroll = app.scrollTop;
  const sheetBody = app.querySelector(".sheet-body"), sheetScroll = sheetBody ? sheetBody.scrollTop : 0;
  const langList = app.querySelector(".langlist"), langScroll = langList ? langList.scrollTop : 0;
  const pmx = app.querySelector(".pmx-wrap"), pmxScroll = pmx ? pmx.scrollLeft : 0; // plugin matrix scrolls horizontally
  const gsc = app.querySelector(".grp-scroll"), gscL = gsc ? gsc.scrollLeft : 0, gscT = gsc ? gsc.scrollTop : 0; // the "Co synchronizować" table both ways
  const stb = app.querySelector(".sectabs"), stbL = stb ? stb.scrollLeft : 0; // tabs of the "Ustawienia czytników" sections
  app.replaceChildren();
  renderConn();
  renderNav();
  renderSync();
  if (needsWizard()) app.append(wizard());
  else if (S.mode === "serve" && !adminToken()) app.append(login());
  else if (!S.state) app.append(S.error ? errorCard(S.error) : h("p", { class: "loading" }, t("Łączę z serwerem…")));
  else app.append(main());
  document.getElementById("ver").textContent = "koligilo " + (S.state ? S.state.version : "");
  app.scrollTop = scroll;
  const sheetBodyNew = app.querySelector(".sheet-body");
  if (sheetBodyNew) sheetBodyNew.scrollTop = sheetScroll;
  const langListNew = app.querySelector(".langlist");
  if (langListNew) langListNew.scrollTop = langScroll;
  const pmxNew = app.querySelector(".pmx-wrap");
  if (pmxNew) pmxNew.scrollLeft = pmxScroll;
  const gscNew = app.querySelector(".grp-scroll");
  if (gscNew) { gscNew.scrollLeft = gscL; gscNew.scrollTop = gscT; grpShadows(gscNew); }
  const stbNew = app.querySelector(".sectabs");
  if (stbNew) {
    stbNew.scrollLeft = stbL;
    if (secReveal) { secReveal = false; stbNew.querySelector('[aria-current="true"]')?.scrollIntoView({ inline: "nearest", block: "nearest" }); }
    secShadows(stbNew.parentElement);
  }
  focusRestore(focused);
  syncPairDialog(); // the pairing request dialog lives outside #app
  syncAccDialog(); // the service form dialog ("Konta") too
  lastPrint = viewPrint();
  // the preview panel lives outside #app (frames do not reload every 3 s)
  // TASK-32: in "Ustawienia czytników" the preview is there from the start (on the selected setting or "Rozmiar czcionki"),
  // but only on a wide window (below 1100 px there is no room and it is hidden, not laid over the list).
  if (typeof Preview !== "undefined") {
    if (S.pvNarrow && (S.tab !== "wspolne" || PV_WIDE.matches)) pvNarrowSet(false, true);
    // plugin sections (TASK-74) do not change the book page, so the preview does not stand beside them and take space from the editor
    if (S.tab === "wspolne" && !PLUG_SECS.includes(S.valSec) && S.state && !needsWizard() && pvAvail()) {
      if (Preview.isOpen()) Preview.update(pvSettings(), S.state.devices, S.state.fonts); else pvOpenDefault();
    } else Preview.close();
    if (S.tab === "wspolne") pvThumbWatch(); // "Po" (after) thumbnail in the open row (TASK-32)
  }
}

function renderConn() {
  const c = document.getElementById("conn");
  if (S.mode === "desktop" ? needsWizard() : !adminToken()) { c.hidden = true; return; }
  c.hidden = false;
  const local = S.mode === "desktop" && S.local.mode === "local";
  const bad = !!S.error || (local && !S.local.device_up);
  c.className = "conn" + (bad ? " bad" : "");
  const text = local
    ? (S.local.device_up ? [t("Ten komputer jest serwerem"), h("span", { class: "conn-more" }, " · ", t("czytniki: "), S.local.public_url || t("brak adresu w sieci"))]
      : [t("Serwer na tym komputerze nie działa")])
    : S.mode === "desktop"
      ? [S.error ? t("Własny serwer nie odpowiada: ") : t("Własny serwer: "), S.local.server]
      : [S.error ? t("Brak połączenia z ") : t("Połączono z "), location.origin];
  const dot = h("span", { class: "dot" }), label = h("span", {}, ...text);
  announce("conn", (bad ? "bad|" : "ok|") + label.textContent, label.textContent);
  // desktop mode: the whole indicator leads to Settings -> Server (the former separate
  // "Zmień" button is gone, TASK-18); in serve mode there is nothing to change - only text remains.
  if (S.mode === "desktop") {
    c.replaceChildren(h("button", { type: "button", onclick: () => showTab("ustawienia"), title: t("Aplikacja → Serwer") }, dot, label));
  } else {
    c.replaceChildren(dot, label);
  }
}

function errorCard(msg) {
  return h("div", { class: "card" },
    h("h2", {}, t("Nie mogę pobrać danych")),
    h("p", { class: "err" }, msg),
    h("p", { class: "muted" }, t("Sprawdzam ponownie co kilka sekund. Jeśli serwer stoi na VPS-ie, upewnij się, że działa (np. "), h("code", {}, "systemctl status koligilo"), ")."));
}

// ------------------------------------------------ wizard (desktop mode)

const TRANSPORTS = [
  {
    id: "local", name: t("Ten komputer"), badge: t("Polecane"),
    for: t("Nic nie trzeba stawiać ani wpisywać — ten komputer sam jest serwerem."),
    plus: [t("Działa od razu: czytnik w tej samej sieci Wi-Fi znajdzie go sam"),
      t("Twoje dane zostają na tym komputerze"),
      t("Później możesz przenieść wszystko na własny serwer bez ponownego łączenia czytników")],
    minus: [t("Czytniki synchronizują się tylko wtedy, gdy ten komputer jest włączony i widoczny (ta sama sieć albo Tailscale) — do tego czasu zmiany czekają na czytniku")],
  },
  {
    id: "server", name: t("Mój serwer"),
    for: t("Masz VPS albo inny komputer, który stoi stale włączony."),
    plus: [t("Zmiany dochodzą z każdego miejsca, niezależnie od tego komputera"),
      t("Twoje dane nie trafiają do żadnej firmy")],
    minus: [t("Serwer trzeba raz postawić i utrzymywać (jedna binarka: koligilo serve)")],
  },
  {
    id: "dropbox", name: "Dropbox", soon: true,
    for: t("Nie masz serwera, masz (albo założysz) darmowe konto Dropbox."),
    plus: [t("Nic nie trzeba stawiać — logujesz się raz w przeglądarce"),
      t("Działa z każdego miejsca, nie tylko w domowej sieci")],
    minus: [t("Pliki leżą u zewnętrznej firmy (hasła szyfrujemy przed wysłaniem)"),
      t("Wolniejsze: czytniki sprawdzają zmiany co jakiś czas")],
  },
  {
    id: "webdav", name: t("WebDAV (np. Koofr)"), soon: true,
    for: t("Nie masz serwera i wolisz otwarty standard — np. darmowe 10 GB w Koofr."),
    plus: [t("Otwarty standard, wielu dostawców (Koofr, Nextcloud…)"),
      t("Ten sam serwer mogą używać statystyki czytania KOReadera")],
    minus: [t("Adres i hasło trzeba raz wpisać w panelu"),
      t("Szybkość zależy od dostawcy")],
  },
];

function wizard() {
  const choice = TRANSPORTS.find(tr => tr.id === S.wizardChoice);
  return h("section", { class: "wizard" },
    h("h2", {}, t("Gdzie mają spotykać się Twoje czytniki?")),
    explain(
      t("koligilo potrzebuje miejsca, przez które urządzenia wymieniają ustawienia. Czytniki rzadko są włączone jednocześnie, więc nie mogą rozmawiać bezpośrednio — zostawiają zmiany w tym miejscu, a pozostałe odbierają je, gdy tylko połączą się z Wi-Fi."),
      t("Wybór możesz później zmienić. Ustawienia na czytnikach nie zależą od niego.")),
    h("div", { class: "options", role: "radiogroup" },
      TRANSPORTS.map(tr => h("button", {
        class: "option" + (S.wizardChoice === tr.id ? " selected" : ""),
        role: "radio", "aria-checked": String(S.wizardChoice === tr.id),
        disabled: tr.soon, onclick: () => { S.wizardChoice = tr.id; render(); },
      },
        h("h3", {}, tr.name, tr.badge && h("span", { class: "badge" }, tr.badge), tr.soon && h("span", { class: "badge soon" }, t("wkrótce"))),
        h("p", { class: "for" }, tr.for),
        h("ul", {}, tr.plus.map(p => h("li", { class: "plus" }, p)), tr.minus.map(m => h("li", { class: "minus" }, m))),
      ))),
    choice.id === "local" && h("div", { class: "row" },
      h("button", { class: "primary", disabled: S.busy, onclick: () => setMode("local") }, t("Zacznij na tym komputerze"))),
    choice.id === "server" && serverForm(),
    S.error && choice.id === "local" && h("p", { class: "err" }, S.error),
  );
}

function serverForm() {
  return h("form", { class: "card", onsubmit: saveServer },
    h("h3", { style: "margin-top:0" }, t("Połącz z serwerem")),
    h("label", { class: "field" },
      h("span", {}, t("Adres serwera")),
      h("input", { type: "text", id: "f-server", name: "server", placeholder: "koligilo.twojadomena.pl", autocomplete: "url", required: true }),
      h("small", {}, t("Ten sam adres, pod którym czytniki będą widziały serwer. Przy parowaniu panel sam poda go czytnikom w tej sieci Wi-Fi."))),
    h("label", { class: "field" },
      h("span", {}, t("Token administratora")),
      h("input", { type: "password", id: "f-token", name: "token", placeholder: "kol-…", autocomplete: "off", required: true }),
      h("small", {}, t("Serwer wypisuje go jeden raz, przy pierwszym uruchomieniu "), h("code", {}, "koligilo serve"), t(". Zostaje tylko na tym komputerze."))),
    h("div", { class: "row" }, h("button", { class: "primary", type: "submit", disabled: S.busy }, S.busy ? t("Sprawdzam…") : t("Sprawdź i połącz"))),
    S.error && h("p", { class: "err" }, S.error));
}

async function saveServer(ev) {
  ev.preventDefault();
  const f = ev.target;
  S.busy = true; S.error = null; render();
  try {
    await api("POST", "/api/local/config", { server: f.server.value, admin_token: f.token.value });
    await loadLocal();
    S.state = null;
    keptField.server = null; keptField.token = "";
  } catch (e) {
    S.error = e.message;
  }
  S.busy = false;
  await refresh();
  if (S.error) {
    // keep the typed values after an error
    const s = document.getElementById("f-server"); if (s) s.value = f.server.value;
  }
}

async function setMode(mode) {
  S.busy = true; S.error = null; render();
  try { S.local = await api("POST", "/api/local/mode", { mode }); S.state = null; }
  catch (e) { S.error = e.message; }
  S.busy = false;
  await refresh();
}

// ------------------------------------------------ "Ustawienia" (settings) view (TASK-18)
// Appearance (theme) + Server (the former separate "Serwer" view, TASK-15) + About -
// one entry in the sidebar footer instead of a loose theme switch and a mode button.

// TASK-35: the "Aplikacja" view is one page with cards one under another (user's choice, 2026-12-09):
// Server, Data (computer only), Panel and About. No tabs - nothing is hidden. The card title does not
// repeat the view name. The result of an action (S.srvMsg = {sec, ok, text}) stands right under its button, in section
// `sec` (srvNote); it disappears on a view change, an error stays until "Zamknij" (close).
function ustawieniaTab() {
  const desktop = S.mode === "desktop";
  return h("div", { class: "appcards" },
    appCard("serwer", t("Serwer"), desktop ? serverTab() : serverTabServe()),
    desktop && appCard("dane", t("Dane"), dataPane()),
    appCard("panel", t("Panel"), panelPane()),
    appCard("oapp", t("O aplikacji"), aboutPane()));
}

function appCard(id, title, body) {
  return h("section", { class: "card appcard", id: "appcard-" + id, "aria-labelledby": "appcard-" + id + "-t" },
    h("h2", { id: "appcard-" + id + "-t" }, title), body);
}

// Message after an action right under its button. An error (role=alert) has "Zamknij", a success disappears on a view change.
function srvNote(sec) {
  const m = S.srvMsg;
  if (!m || m.sec !== sec) return null;
  return h("p", { class: "srvnote " + (m.ok ? "ok" : "err"), role: m.ok ? "status" : "alert" },
    m.text,
    !m.ok && h("button", { type: "button", class: "srvnote-x", onclick: () => { S.srvMsg = null; render(); } }, t("Zamknij")));
}

// List of facts: label and value in two columns (one under the other on a narrow window).
function factList(rows) {
  return h("dl", { class: "facts" },
    rows.filter(Boolean).map(([k, v]) => [h("dt", {}, k), h("dd", {}, v)]));
}

// Appearance and language in one block (TASK-73, user's choice: theme and language side by side, one caption).
// The language was only in the footer, the theme only here; the footer stays as a shortcut to the language.
function panelPane() {
  return h("div", {},
    h("section", { class: "appsec" },
      h("h3", {}, t("Wygląd")),
      h("div", { class: "lookrow" },
        h("div", { class: "lookgrp" }, h("span", { class: "lookl", "aria-hidden": "true" }, t("Motyw")), themeControl()),
        h("div", { class: "lookgrp" }, h("span", { class: "lookl", "aria-hidden": "true" }, t("Język")), langControl())),
      h("p", { class: "muted small" }, t("Motyw jest zapamiętywany w tej przeglądarce. Zmiana języka przeładowuje panel; ten sam przełącznik jest w stopce (PL | EN)."))),
    S.mode === "desktop" && updSettings());
}
const LANG_OPTS = [["pl", "Polski"], ["en", "English"]]; // language names always in their own language
function langControl() {
  const cur = I18n.lang();
  return h("div", { class: "theme", role: "radiogroup", "aria-label": t("Język") },
    LANG_OPTS.map(([l, label], i) => h("button", {
      type: "button", role: "radio", "aria-checked": String(cur === l), lang: l, "data-t": l,
      tabindex: cur === l ? "0" : "-1", onclick: () => { if (l !== cur) I18n.setLang(l); },
      onkeydown: ev => {
        const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key];
        if (d) { ev.preventDefault(); I18n.setLang(LANG_OPTS[(i + d + LANG_OPTS.length) % LANG_OPTS.length][0]); }
      },
    }, h("span", {}, label))));
}

// ------------------------------------------------ app updates (TASK-76)
// Desktop mode only: the local server asks GitHub for the latest release (fixed address, rarely, cached)
// and on request downloads the file to the Downloads directory. It installs and runs nothing - consent is
// always an explicit click here. `koligilo serve` has no such routes, so the panel shows nothing.

const UPD_LATER_KEY = "koligilo.upd.later";
const UPD_LATER_MS = 24 * 3600 * 1000;
const UPD_PAGE = "https://github.com/sypianski/koligilo/";

function updLater(ver) {
  if (S.updHide === ver) return true;
  try {
    const [v, at] = (localStorage.getItem(UPD_LATER_KEY) || "").split("|");
    return v === ver && Date.now() - Number(at) < UPD_LATER_MS;
  } catch { return false; }
}

function updPostpone(ver) {
  S.updHide = ver;
  try { localStorage.setItem(UPD_LATER_KEY, ver + "|" + Date.now()); } catch { /* stays in page memory */ }
  render();
}

// Stores the server's response and re-renders the panel only when something changed.
function updSet(d) {
  const before = JSON.stringify(S.upd);
  S.upd = d;
  if (JSON.stringify(d) !== before) render();
  if (d.download && d.download.state === "running") updPoll();
}

let updTimer = null;
function updPoll() {
  if (updTimer) return;
  updTimer = setTimeout(async () => { updTimer = null; await updLoad(); }, 1000);
}

async function updLoad(method = "GET", path = "/api/local/update", body) {
  if (S.mode !== "desktop") return;
  try {
    const r = await apiRaw(method, path, body);
    if (r.ok && r.data && r.data.current) { updSet(r.data); return r; }
    return r;
  } catch { /* no response: the previous state stays */ }
}

async function updCheckNow() {
  S.updBusy = true; render();
  await updLoad("POST", "/api/local/update/check");
  S.updBusy = false; render();
}

async function updSetEnabled(on) {
  if (!on && !await askConfirm(t("Wyłączyć sprawdzanie nowych wersji? Panel przestanie pytać GitHuba o wydania. Włączysz je z powrotem w Aplikacja → Panel."), t("Wyłącz sprawdzanie"))) { render(); return; }
  await updLoad("POST", "/api/local/update/settings", { enabled: on });
  render();
}

// TASK-98: app update channel (stable / beta). Readers that chose beta themselves in their menu
// get the beta plugin from the server regardless of this setting.
async function updSetChannel(ch) {
  const u = S.upd;
  if (u && u.channel === ch) return;
  if (ch === "beta" && !await askConfirm(
    t("Przełączyć na kanał beta? Dostaniesz wcześniejsze wersje do wypróbowania; mogą mieć błędy. Do wersji stabilnej wrócisz tym samym przełącznikiem, ale instalacja nowszej bety nie cofa się sama."), t("Włącz betę"))) { render(); return; }
  S.updMsg = null;
  const body = u && u.managed ? { channel: ch } : { enabled: !u || u.enabled, channel: ch };
  const r = await updLoad("POST", "/api/local/update/settings", body);
  if (r && !r.ok) S.updMsg = (r.data && r.data.error) || t("Nie udało się zmienić kanału.");
  else if (!(u && u.managed)) await updLoad("POST", "/api/local/update/check");
  render();
}

// Channel switch: two radio options + one plain-language sentence.
function updChannelPicker() {
  const u = S.upd;
  const ch = (u && u.channel) || "stable";
  const opt = (v, label) => h("label", { class: "row", style: "font-weight:400" },
    h("input", { type: "radio", name: "upd-channel", value: v, checked: ch === v, onchange: () => updSetChannel(v) }), label);
  return h("div", { class: "updchan", role: "radiogroup", "aria-label": t("Kanał aktualizacji") },
    h("div", { class: "small" }, h("b", {}, t("Kanał aktualizacji"))),
    opt("stable", t("Stabilny")),
    opt("beta", t("Beta (wcześniejsze wersje do wypróbowania)")),
    h("p", { class: "muted small" }, t("Beta to wersje przed wydaniem — mogą mieć błędy. Czytniki, które same wybrały betę w swoim menu koligilo, dostaną wtyczkę beta od tego serwera.")),
    S.updMsg && h("p", { class: "err small", role: "alert" }, S.updMsg));
}

async function updDownload() {
  const u = S.upd;
  if (!u || !u.available) return;
  if (!u.verified && !await askConfirm(
    t("Pobrać bez sprawdzenia sumy?\n\nTo wydanie nie publikuje sumy kontrolnej, więc nie da się potwierdzić, że plik jest taki, jak go wydano. Plik trafi do katalogu Pobrane i niczego nie uruchomi."), t("Pobierz bez weryfikacji"))) return;
  S.updMsg = null;
  const r = await updLoad("POST", "/api/local/update/download", { version: u.version, allow_unverified: !u.verified });
  if (r && !r.ok) { S.updMsg = (r.data && r.data.error) || t("Nie udało się rozpocząć pobierania."); render(); }
}

function updBanner() {
  const u = S.upd;
  if (S.mode !== "desktop" || needsWizard() || !u || u.managed || !u.enabled || !u.available) return null; // managed: the banner is replaced by Sparkle
  const dl = u.download && u.download.version === u.version ? u.download : {};
  if (!dl.state && updLater(u.version)) return null;
  const link = u.url && u.url.startsWith(UPD_PAGE)
    ? h("a", { href: u.url, target: "_blank", rel: "noopener noreferrer" }, t("Co nowego"))
    : null;
  let body, acts;
  if (dl.state === "running") {
    body = [t("Pobieram…"), " ", dl.total > 0 ? h("progress", { max: dl.total, value: dl.got, "aria-label": t("Postęp pobierania") }) : null,
      dl.total > 0 ? " " + Math.floor(100 * dl.got / dl.total) + "%" : null];
    acts = [];
  } else if (dl.state === "done") {
    body = [h("span", { class: "ok" }, u.verified ? t("Pobrano i sprawdzono sumę sha256.") : t("Pobrano (bez sprawdzenia sumy — wydanie jej nie publikuje).")),
      " ", t("Plik: "), h("code", {}, dl.path),
      h("span", { class: "muted small upd-hint" }, t("Otwórz go, żeby zainstalować nową wersję — koligilo niczego nie uruchamia samo."))];
    acts = [h("button", { type: "button", onclick: () => updPostpone(u.version) }, t("Zamknij"))];
  } else {
    const err = dl.state === "error" ? dl.error : S.updMsg;
    body = [u.supported
      ? t("Plik do pobrania: %1 (%2 MB).", u.asset, (u.size / 1048576).toFixed(1))
      : t("Dla tego systemu nie ma gotowego pliku — otwórz stronę wydania."),
      err && h("span", { class: "err upd-hint", role: "alert" }, err)];
    acts = [
      u.supported && h("button", { type: "button", class: "primary", onclick: updDownload }, t("Pobierz")),
      h("button", { type: "button", onclick: () => updPostpone(u.version) }, t("Później")),
      h("button", { type: "button", onclick: () => updSetEnabled(false) }, t("Wyłącz sprawdzanie"))];
  }
  return h("section", { class: "card upd", role: "region", "aria-label": t("Aktualizacja aplikacji") },
    h("div", { class: "upd-main" },
      h("p", { class: "upd-t" }, h("strong", {}, t("Dostępna wersja %1", u.version)), u.prerelease && h("span", { class: "badge warn", title: t("To wersja beta — może mieć błędy.") }, t("beta")), " ", h("span", { class: "muted small" }, t("(masz %1)", u.current)), " ", link),
      h("p", { class: "upd-body" }, body),
      u.notes && h("details", { class: "upd-notes" }, h("summary", {}, t("Notatki wydania (po angielsku)")), h("pre", {}, u.notes))),
    h("div", { class: "row upd-acts" }, acts));
}

// Section in Aplikacja -> Panel (user's choice): one status line with the version ("koligilo X · aktualna ·
// sprawdzono …", with a new version "Pobierz" and "Co nowego"), the description collapsed under "Co wysyła aplikacja?".
// The banner above the view (updBanner) stays; on macOS with Sparkle (managed) there is one paragraph about the app menu.
function updSettings() {
  const u = S.upd;
  if (u && u.managed) { // macOS: Sparkle in the app (menu "Sprawdź aktualizacje…"); the panel proposes nothing
    return h("section", { class: "appsec" },
      h("h3", {}, t("Aktualizacje")),
      h("p", { class: "muted small" }, t("Aktualizacje obsługuje aplikacja (Sparkle). Sprawdzisz je w menu koligilo → „Sprawdź aktualizacje…”; tam też włączysz lub wyłączysz automatyczne sprawdzanie. Instalacja zawsze wymaga Twojej zgody.")),
      updChannelPicker());
  }
  const on = !u || u.enabled;
  const cur = (u && u.current) || (S.state && S.state.version) || "";
  const dl = u && u.download && u.download.version === u.version ? u.download : {};
  const link = u && u.url && u.url.startsWith(UPD_PAGE)
    ? h("a", { href: u.url, target: "_blank", rel: "noopener noreferrer" }, t("Co nowego")) : null;
  let line, avail = false;
  if (!u) line = t("koligilo %1 · jeszcze nie sprawdzono", cur);
  else if (u.error) line = ["koligilo " + cur, " · ", h("span", { class: "err" }, u.error)];
  else if (u.available) { avail = true; line = [h("b", {}, t("koligilo %1 · dostępna wersja %2", cur, u.version)), u.prerelease && h("span", { class: "badge warn", title: t("To wersja beta — może mieć błędy.") }, t("beta"))]; }
  else if (!on) line = t("koligilo %1 · sprawdzanie wyłączone", cur);
  else if (u.checked_at) line = t("koligilo %1 · aktualna · sprawdzono %2", cur, ago(u.checked_at));
  else line = t("koligilo %1 · jeszcze nie sprawdzono", cur);
  return h("section", { class: "appsec" },
    h("h3", {}, t("Aktualizacje")),
    h("div", { class: "statline" + (avail ? " avail" : "") },
      h("span", { class: "dot", "aria-hidden": "true" }),
      h("span", { class: "grow", role: "status" }, line),
      avail && link,
      avail && u.supported && h("button", { type: "button", class: "primary", disabled: dl.state === "running", onclick: updDownload }, t("Pobierz")),
      h("button", { type: "button", disabled: S.updBusy, onclick: updCheckNow }, S.updBusy ? t("Sprawdzam…") : t("Sprawdź teraz"))),
    h("label", { class: "row", style: "font-weight:400" },
      h("input", { type: "checkbox", checked: on, onchange: ev => updSetEnabled(ev.target.checked) }),
      t("Sprawdzaj nowe wersje aplikacji")),
    updChannelPicker(),
    h("details", { class: "updinfo" },
      h("summary", {}, t("Co wysyła aplikacja?")),
      h("p", { class: "muted small" }, t("Aplikacja pyta GitHub o najnowsze wydanie (stały adres, nie częściej niż co 6 godzin, bez wysyłania Twoich danych). Pobranie zawsze wymaga Twojego kliknięcia; plik trafia do katalogu Pobrane i niczego nie instaluje."))));
}

// "O aplikacji" (about) card (user's choice): app and plugin version, license, links, and below it a list of
// keyboard shortcuts permanently on the page (the same as in the "? skróty" window, which stays). Addresses from the README.
const APP_SITE = "https://sypian.ski/koligilo/";
const APP_ISSUES = "https://github.com/sypianski/koligilo/issues";
const APP_LICENSE = "https://github.com/sypianski/koligilo/blob/main/LICENSE";
function extLink(href, text) { return h("a", { href, target: "_blank", rel: "noopener noreferrer" }, text); }
function aboutPane() {
  const st = S.state || {};
  const remote = S.mode === "desktop" && S.local && S.local.mode === "remote";
  // app version = the panel process; st.version is the version of the server the panel talks to (in "Mój serwer" mode it may differ)
  const app = S.mode === "desktop" ? ((S.upd && S.upd.current) || st.version) : st.version;
  return h("div", {},
    h("section", { class: "appsec" },
      factList([
        [t("Wersja aplikacji"), app || "—"],
        remote && st.version && st.version !== app && [t("Wersja serwera"), st.version],
        st.server_plugin_version && [t("Wtyczka w zestawie"), st.server_plugin_version],
        st.beta_plugin && st.beta_plugin.version && [t("Wtyczka beta na serwerze"), st.beta_plugin.version + (st.beta_plugin.checked_at ? " · " + t("sprawdzono %1", ago(st.beta_plugin.checked_at)) : "")],
        st.beta_plugin && st.beta_plugin.error && [t("Wtyczka beta na serwerze"), h("span", { class: "err" }, st.beta_plugin.error)],
        [t("Licencja"), extLink(APP_LICENSE, "GNU AGPL v3")],
        [t("Strona projektu"), extLink(APP_SITE, "sypian.ski/koligilo")],
        [t("Uwagi"), h("button", { type: "button", class: "linkbtn", id: "about-fb", onclick: openFeedback }, t("Napisz uwagę w aplikacji"))],
        [t("Zgłoś problem"), extLink(APP_ISSUES, "github.com/sypianski/koligilo/issues")],
      ])),
    h("section", { class: "appsec" },
      h("h3", {}, t("Skróty klawiszowe")),
      shortcutsList()));
}

// Server mode (VPS, koligilo serve): the panel manages the server it runs on -
// there is no "server change" as in desktop mode (S.local), the section is trimmed down.
function serverPane() { return S.mode === "desktop" ? serverTab() : serverTabServe(); }

function serverTabServe() {
  return h("div", {},
    h("div", { class: "statline" },
      h("span", { class: "dot" }),
      h("span", { class: "grow" }, h("b", {}, t("Połączono z %1", location.origin)),
        h("span", { class: "muted" }, t(" · token administratora jest zapamiętany tylko w tej przeglądarce"))),
      h("button", { type: "button", onclick: forgetToken }, t("Zapomnij token"))),
    h("section", { class: "appsec" },
      h("h3", {}, t("Kopia danych serwera")),
      h("p", { class: "muted small" }, t("Urządzenia, ustawienia czytników, wtyczki i galeria w jednym pliku .tar.gz. Wczytasz ją na innym serwerze poleceniem "), h("code", {}, "koligilo import --data KATALOG plik.tar.gz"), "."),
      h("button", { onclick: downloadServerExport }, t("Pobierz kopię serwera")),
      srvNote("kopia")));
}

// "Zapomnij token" (forget token, TASK-35): removes the token from this browser and returns to the login screen. The server changes nothing.
// The token is shown only on the server's first launch, so we warn that it cannot be recovered from the panel.
async function forgetToken() {
  if (!await askConfirm(t("Zapomnieć token administratora w tej przeglądarce? Żeby wrócić do panelu, trzeba będzie wkleić go ponownie — serwer pokazał go tylko przy pierwszym uruchomieniu, a ten panel nie potrafi go odtworzyć."), t("Zapomnij token"), true)) return;
  try { localStorage.removeItem("koligilo.admin"); } catch {}
  S.state = null; S.error = null; S.srvMsg = null;
  refresh();
}

function shortcutsList() {
  return h("dl", { class: "shortcuts" },
    h("dt", {}, h("kbd", {}, "Alt"), "+", h("kbd", {}, "1"), "…", h("kbd", {}, String(VIEWS.length))), h("dd", {}, t("przełącz zakładkę")),
    h("dt", {}, h("kbd", {}, "/")), h("dd", {}, t("szukaj w galerii wtyczek (otwiera „Dodaj wtyczkę”)")),
    h("dt", {}, h("kbd", {}, "←"), " ", h("kbd", {}, "→"), " ", h("kbd", {}, "Home"), " ", h("kbd", {}, "End")), h("dd", {}, t("po zakładkach, gdy jest na nich fokus")),
    h("dt", {}, h("kbd", {}, "?")), h("dd", {}, t("ta lista skrótów")));
}

// Shortcuts window (TASK-35): the "? skróty" button in the footer and the "?" key. Native <dialog> - focus stays in the window,
// Esc closes, after closing focus returns to where it was opened from.
function openKeys() {
  const d = document.getElementById("keys-dialog");
  if (d.open) return;
  d.replaceChildren(
    h("div", { class: "sheet-head" },
      h("h2", { id: "keys-title" }, t("Skróty klawiszowe")),
      h("button", { type: "button", "aria-label": t("Zamknij"), onclick: () => d.close() }, "×")),
    h("div", { class: "keys-body" }, shortcutsList()));
  d.showModal();
}
document.getElementById("keys-btn").addEventListener("click", openKeys);
document.getElementById("keys-dialog").addEventListener("click", ev => { if (ev.target === ev.currentTarget) ev.currentTarget.close(); }); // click on the backdrop

// ------------------------------------------------ in-app feedback form (TASK-93)
// The "Uwagi" (feedback) button in the footer and the row in Aplikacja -> O aplikacji open a window with a form. In desktop mode
// the local server sends it (POST /api/local/feedback: it computes the proof-of-work itself and sends to fidbekilo on sypian.ski ->
// GitHub Issues), because fidbekilo allows CORS only from sypian.ski. Nothing is sent without clicking "Wyślij" (send); version,
// system and view name are attached only with consent and are shown before sending. In server mode (koligilo serve)
// the form cannot be sent from here, so the window points to the sypian.ski/fidbek page. The window is outside #app, so
// refreshing the view does not touch it; the draft survives closing the window (FB) and disappears after sending.
// User's choice (koligilo-uwagi-ux series, 2026-12-09): the text itself first + "Więcej opcji" (more options), kind as a segmented switch,
// "Tylko autor" (author only) as one field, technical data as a list, sticky window footer, a message in the panel after sending.
const FB_MAX = 4000;
const FB_FORM_URL = "https://sypian.ski/fidbek/";
const FB = { kind: "inne", text: "", contact: "", priv: false, diag: true, more: false, busy: false, err: null, info: null };

const fbDialog = () => document.getElementById("feedback-dialog");
function fbViewId() { return /^[a-z0-9][a-z0-9_-]{0,63}$/.test(S.tab || "") ? S.tab : ""; }
function fbViewLabel() {
  const v = VIEWS.find(x => x[0] === S.tab) || CONTENT_VIEWS.find(x => x[0] === S.tab);
  return v ? v[1] : "";
}

// Draft from the window's fields into FB (before re-rendering and closing).
function fbCapture() {
  const d = fbDialog(), ta = d.querySelector("#fb-text");
  if (!ta) return;
  FB.text = ta.value;
  FB.contact = d.querySelector("#fb-contact").value;
  FB.diag = d.querySelector("#fb-diag").checked;
  FB.priv = d.querySelector("#fb-priv").checked;
  FB.more = d.querySelector("#fb-more").open;
  const k = d.querySelector('input[name="fb-kind"]:checked');
  if (k) FB.kind = k.value;
}

// Kind as a segmented switch on real radio inputs (arrows, focus and reading with no extra code).
function fbSegOpt(value, label) {
  return h("label", { class: "segopt" }, h("input", { type: "radio", name: "fb-kind", value, checked: FB.kind === value }), h("span", {}, label));
}

// Sentence under the text field: what will happen after the click. It changes together with consent for technical data.
const fbNoteText = () => FB.diag
  ? t("Wyślemy tylko po kliknięciu „Wyślij”, razem z wersją i systemem (zmienisz to w „Więcej opcji”).")
  : t("Wyślemy tylko po kliknięciu „Wyślij”.");

function fbForm() {
  const info = FB.info || {};
  const note = h("span", { id: "fb-note" }, fbNoteText());
  const count = h("span", { id: "fb-count" }, FB.text.length + " / " + FB_MAX);
  const text = h("textarea", {
    id: "fb-text", rows: "6", maxlength: String(FB_MAX), "aria-describedby": "fb-note fb-count",
    placeholder: t("Co się stało, czego brakuje albo co by pomogło?"),
    oninput: ev => { count.textContent = ev.target.value.length + " / " + FB_MAX; },
    onkeydown: ev => { if (ev.key === "Enter" && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); fbSend(); } },
  }, FB.text);
  // "Więcej opcji" opens right away when anything differs from the defaults (nothing should stay hidden from the writer).
  const open = FB.more || FB.kind !== "inne" || FB.contact !== "" || FB.priv || !FB.diag;
  return h("form", { class: "fb-form", novalidate: true, onsubmit: ev => { ev.preventDefault(); fbSend(); } },
    h("fieldset", { class: "fb-set", id: "fb-set" },
      h("label", { class: "field", style: "margin:0 0 4px" }, h("span", {}, t("Treść")), text),
      h("p", { class: "muted small fbrow" }, note, count),
      h("details", { class: "fb-more", id: "fb-more", open },
        h("summary", {}, t("Więcej opcji"), " ", h("span", { class: "muted small" }, t("rodzaj · kontakt · kto zobaczy · dane"))),
        h("fieldset", { class: "fbkind" }, h("legend", {}, t("Rodzaj")),
          h("div", { class: "seg fbseg" }, fbSegOpt("blad", t("Błąd")), fbSegOpt("pomysl", t("Pomysł")), fbSegOpt("inne", t("Coś innego")))),
        h("label", { class: "field" }, h("span", {}, t("Kontakt (opcjonalnie)")),
          h("input", { type: "text", id: "fb-contact", maxlength: "200", autocomplete: "off", value: FB.contact }),
          h("small", {}, t("E-mail albo inny sposób, jeśli chcesz dostać odpowiedź. Nigdy nie trafia do publicznego zgłoszenia."))),
        h("div", { class: "field" },
          h("label", { class: "opt" }, h("input", { type: "checkbox", id: "fb-priv", checked: FB.priv }), h("span", {}, t("Tylko autor (prywatnie)"))),
          h("small", {}, t("Domyślnie zgłoszenie jest publiczne na GitHubie (sypianski/koligilo)."))),
        h("div", { class: "field" },
          h("label", { class: "opt" }, h("input", {
            type: "checkbox", id: "fb-diag", checked: FB.diag,
            onchange: ev => { FB.diag = ev.target.checked; document.getElementById("fb-note").textContent = fbNoteText(); },
          }), h("span", {}, t("Dołącz dane techniczne"))),
          h("ul", { class: "fbdata" },
            h("li", {}, t("wersja aplikacji: %1", info.version || "—")),
            h("li", {}, t("system: %1", info.system || "—")),
            fbViewLabel() && h("li", {}, t("widok panelu: %1", fbViewLabel())))))),
    // The window footer sits outside the scrolling area, so "Wyślij" and the error message are always in frame.
    h("div", { class: "fb-foot" },
      FB.err && h("p", { class: "srvnote err", role: "alert", id: "fb-err" }, FB.err),
      h("div", { class: "row cf-acts" },
        h("button", { type: "button", id: "fb-cancel", disabled: FB.busy, onclick: fbClose }, t("Anuluj")),
        h("button", { type: "submit", id: "fb-send", class: "primary", disabled: FB.busy }, FB.busy ? t("Wysyłam…") : t("Wyślij")))));
}

// Server mode: there is no way to send from here (the report would go from the server's address), so we point to the form page.
function fbExternal() {
  const v = S.state && S.state.version;
  const href = FB_FORM_URL + "?app=koligilo" + (v ? "&v=" + encodeURIComponent(v) : "");
  return h("div", { class: "keys-body fb-body" },
    h("p", {}, t("Formularz uwag wysyła się z aplikacji na komputerze. Tutaj otwórz go na stronie projektu.")),
    h("div", { class: "row cf-acts" },
      h("a", { class: "btn primary", href, target: "_blank", rel: "noopener noreferrer", id: "fb-ext" }, t("Otwórz formularz uwag")),
      h("a", { class: "btn", href: APP_ISSUES, target: "_blank", rel: "noopener noreferrer" }, t("GitHub Issues"))));
}

function fbDraw() {
  const d = fbDialog();
  d.replaceChildren(
    h("div", { class: "sheet-head" },
      h("h2", { id: "fb-title" }, t("Uwagi o koligilo")),
      h("button", { type: "button", "aria-label": t("Zamknij"), disabled: FB.busy, onclick: fbClose }, "×")),
    S.mode !== "desktop" ? fbExternal() : fbForm());
}
function fbFocus(id) { document.getElementById(id)?.focus(); }

async function openFeedback() {
  const d = fbDialog();
  if (d.open) return;
  if (S.mode === "desktop" && !FB.info) {
    try { const r = await apiRaw("GET", "/api/local/feedback"); if (r.ok && r.data) FB.info = r.data; } catch { /* preview without a version */ }
  }
  if (d.open) return;
  FB.err = null;
  fbDraw();
  d.showModal();
  fbFocus(S.mode !== "desktop" ? "fb-ext" : "fb-text");
}

function fbClose() {
  if (FB.busy) return;
  fbCapture();
  fbDialog().close();
}

// After sending the window closes, and a short message stays in the panel (with a link to the public issue).
// The message stays longer when the cursor or focus is on it, and has its own "×".
let fbToastTimer = null;
function fbToast(res) {
  const box = document.getElementById("fb-toast");
  clearTimeout(fbToastTimer);
  const hide = () => { box.hidden = true; box.replaceChildren(); };
  const arm = () => { clearTimeout(fbToastTimer); fbToastTimer = setTimeout(hide, 10000); };
  box.replaceChildren(
    h("span", {}, res.priv ? t("✓ Uwaga wysłana prywatnie") : t("✓ Uwaga wysłana")),
    res.url && extLink(res.url, t("zgłoszenie na GitHubie")),
    h("button", { type: "button", "aria-label": t("Zamknij"), onclick: hide }, "×"));
  box.hidden = false;
  box.onmouseenter = box.onfocusin = () => clearTimeout(fbToastTimer);
  box.onmouseleave = box.onfocusout = arm;
  arm();
}

async function fbSend() {
  fbCapture();
  if (FB.busy) return;
  if (FB.text.trim().length < 3) {
    FB.err = t("Napisz, co się stało albo co zmienić (co najmniej 3 znaki).");
    fbDraw(); fbFocus("fb-text"); return;
  }
  FB.busy = true; FB.err = null;
  const d = fbDialog();
  document.getElementById("fb-set").disabled = true;
  const btn = document.getElementById("fb-send");
  btn.disabled = true; btn.textContent = t("Wysyłam…");
  document.getElementById("fb-cancel").disabled = true;
  d.querySelector(".sheet-head button").disabled = true;
  const err = document.getElementById("fb-err"); if (err) err.remove();
  let r = null;
  try {
    r = await apiRaw("POST", "/api/local/feedback", { kind: FB.kind, text: FB.text, contact: FB.contact, private: FB.priv, diag: FB.diag, view: FB.diag ? fbViewId() : "" });
  } catch { /* no response from the local server */ }
  FB.busy = false;
  if (r && r.ok && r.data && r.data.ok) {
    FB.text = ""; FB.contact = ""; FB.kind = "inne"; // privacy and data consent stay as the user set them
    d.close();
    fbToast({ priv: !!r.data.private, url: typeof r.data.url === "string" ? r.data.url : "" });
  } else {
    FB.err = (r && r.data && r.data.error) || t("Nie udało się wysłać uwagi — sprawdź, czy aplikacja działa, i spróbuj jeszcze raz.");
    fbDraw(); fbFocus("fb-text");
  }
}

document.getElementById("fb-btn").addEventListener("click", openFeedback);
document.getElementById("feedback-dialog").addEventListener("click", ev => { if (ev.target === ev.currentTarget && !FB.busy) fbClose(); });
document.getElementById("feedback-dialog").addEventListener("cancel", ev => { if (FB.busy) ev.preventDefault(); else fbCapture(); });

// Confirmation in a panel window instead of the system confirm() (TASK-69). Native <dialog> outside #app, so
// the 3 s view refresh does not close it. text: first paragraph = the question (heading), the rest after \n\n = body;
// ok: the verb on the button ("Usuń", "Przenieś dane"), danger: irreversible action (red). Focus starts
// on "Anuluj" (cancel), Esc and a backdrop click cancel, after closing focus returns to where it came from. Returns Promise<bool>.
function askConfirm(text, ok, danger = false) {
  const d = document.getElementById("confirm-dialog");
  const back = document.activeElement, backId = back && back.id;
  const [head, ...rest] = String(text).split("\n\n");
  return new Promise(resolve => {
    let answer = false;
    const close = v => { answer = v; d.close(); };
    // refreshing may have replaced the button with a new node in the meantime; then we look it up by id
    d.onclose = () => { resolve(answer); (back && back.isConnected ? back : backId && document.getElementById(backId))?.focus(); };
    d.onclick = ev => { if (ev.target === d) close(false); };
    d.replaceChildren(
      h("h2", { id: "cf-title" }, head),
      rest.length > 0 && h("div", { id: "cf-body", class: "cf-body" }, rest.map(par => h("p", {}, par))),
      h("div", { class: "row cf-acts" },
        h("button", { type: "button", id: "cf-cancel", onclick: () => close(false) }, t("Anuluj")),
        h("button", { type: "button", id: "cf-ok", class: danger ? "danger" : "primary", onclick: () => close(true) }, ok)));
    d.setAttribute("aria-describedby", rest.length ? "cf-body" : "");
    d.showModal();
    document.getElementById("cf-cancel").focus();
  });
}

// ------------------------------------------------ "Serwer" section (desktop mode, TASK-15)

// Values typed into this view's fields survive re-rendering (render() builds the DOM anew, e.g. every minute
// because of relative times); we keep them outside S so that typing itself does not trigger re-renders.
const keptField = { puburl: "", server: null, token: "" };

// Segmented mode switch. A change needs confirmation (switchMode), so the arrows only move focus,
// and Space/Enter selects - otherwise arrowing alone would open the question dialog.
function modeSeg() {
  const L = S.local, opts = [["local", t("Ten komputer")], ["remote", t("Mój serwer")]];
  return h("div", { class: "seg modeseg", role: "radiogroup", "aria-label": t("Gdzie działa serwer") },
    opts.map(([id, label], i) => h("button", {
      type: "button", role: "radio", id: "mode-" + id, "aria-checked": String(L.mode === id),
      tabindex: L.mode === id ? "0" : "-1", disabled: S.srvBusy, onclick: () => switchMode(id),
      onkeydown: ev => {
        const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key];
        if (d) { ev.preventDefault(); document.getElementById("mode-" + opts[(i + d + opts.length) % opts.length][0])?.focus(); }
      },
    }, label)));
}

async function copyReaderURL(url) {
  let ok = false;
  try { await navigator.clipboard.writeText(url); ok = true; }
  catch {
    try { // fallback when the panel is served over http outside localhost (the Clipboard API requires a secure context)
      const ta = h("textarea", { "aria-hidden": "true", style: "position:fixed;left:-9999px;top:0" });
      ta.value = url; document.body.append(ta); ta.select(); ok = document.execCommand("copy"); ta.remove();
    } catch { ok = false; }
  }
  S.srvCopied = ok ? "ok" : "fail";
  render();
  setTimeout(() => { if (S.srvCopied) { S.srvCopied = null; render(); } }, 3000);
}

// "Czytniki: 3 · ostatnia synchronizacja 4 min temu (Kobo)" - from data the panel already has in the server state.
function readersFact() {
  const devs = (S.state && S.state.devices) || [];
  const last = devs.filter(d => d.last_sync).sort((a, b) => new Date(b.last_sync.at) - new Date(a.last_sync.at))[0];
  return devs.length + " " + tp(devs.length, "czytnik", "czytniki", "czytników")
    + (last ? " · " + t("ostatnia synchronizacja %1 (%2)", ago(last.last_sync.at), last.name || last.model) : "");
}

function serverTab() {
  const L = S.local, local = L.mode === "local", edit = !!S.addrEdit;
  return h("div", { class: "srvbody" },
    modeSeg(),
    h("p", { class: "muted small" }, local
      ? t("Serwer działa tutaj; nic nie trzeba stawiać. Czytniki synchronizują się tylko, gdy ten komputer jest włączony i widoczny (Wi-Fi albo Tailscale) — do tego czasu zmiany czekają na czytniku.")
      : L.server ? t("Panel rozmawia z %1. Dane tego komputera leżą nietknięte — w każdej chwili wrócisz do trybu „Ten komputer”.", L.server) : t("VPS albo inny stale włączony komputer.")),
    L.moved_to && h("section", { class: "appsec" },
      h("h3", {}, t("Dane tego komputera przeniesiono")),
      h("p", {}, t("Czytniki, które zgłoszą się tutaj, dostają nowy adres: "), h("code", {}, L.moved_to), t(" — i same się przepinają, bez ponownego łączenia.")),
      local && h("button", { disabled: S.srvBusy, onclick: stopRedirect }, t("Przestań przekierowywać"))),
    factList(local ? [
      L.device_error && [t("Stan"), h("span", { class: "err", role: "alert" }, L.device_error)],
      [t("Adres dla czytników"), h("span", { class: "factline" },
        h("code", {}, L.public_url || t("(nie znam adresu tego komputera w sieci)")),
        L.public_override && h("span", { class: "muted small" }, t("wpisany ręcznie")),
        L.public_url && h("button", { type: "button", class: "linkbtn", id: "addr-copy", onclick: () => copyReaderURL(L.public_url) }, t("Kopiuj")),
        h("button", {
          type: "button", class: "linkbtn", id: "addr-edit", "aria-expanded": String(edit), "aria-controls": "addr-form",
          onclick: () => { S.addrEdit = !edit; render(); if (S.addrEdit) document.getElementById("f-puburl")?.focus(); },
        }, t("zmień adres")),
        S.srvCopied && h("span", { class: "muted small", role: "status" },
          S.srvCopied === "ok" ? t("Skopiowano") : t("Nie udało się skopiować — zaznacz adres i skopiuj ręcznie.")))],
      L.device_port && [t("Port czytników"), L.device_port + " (TCP)"],
      L.data_dir && [t("Katalog danych"), h("code", {}, L.data_dir)],
      [t("Czytniki"), readersFact()],
    ] : [
      [t("Serwer"), h("code", {}, L.server || "—")],
      [t("Czytniki"), readersFact()],
    ]),
    local && edit && h("form", { id: "addr-form", class: "appsec hform", onsubmit: savePublicURL },
      !L.public_override && h("p", { class: "muted small" }, t("Adres wykryty automatycznie: z sieci lokalnej (Wi-Fi/Ethernet); Tailscale tylko wtedy, gdy komputer nie ma innej sieci. Czytnik z Tailscale? Wpisz tu adres 100.x.")),
      h("label", { class: "field hrow" }, h("span", {}, t("Adres dla czytników")),
        h("input", { type: "text", name: "url", id: "f-puburl", placeholder: "http://192.168.1.10:" + (L.device_port || 7210),
          value: keptField.puburl, oninput: ev => { keptField.puburl = ev.target.value; } })),
      h("div", { class: "hacts" },
        h("button", { type: "submit", disabled: S.srvBusy }, t("Zapisz adres")),
        L.public_override && h("button", { type: "button", disabled: S.srvBusy, onclick: () => savePublicURL(null, "") }, t("Wykrywaj sam")))),
    srvNote("serwer"));
}

// "Dane" (data) card (desktop mode): two numbered steps. The backup comes first (TASK-69): before a migration, first the
// safe, reversible action. Migration to your own server is a dialog with an address and a token (openMoveDialog).
function dataPane() {
  const L = S.local, local = L.mode === "local";
  const step = (n, title, desc, ...acts) => h("li", {},
    h("b", { "aria-hidden": "true" }, String(n)),
    h("div", {}, h("strong", { class: "stt" }, title), h("span", { class: "stsub" }, desc), ...acts));
  return h("div", {},
    h("ol", { class: "acsteps datasteps" },
      step(1, t("Zachowaj kopię danych tego komputera"),
        [t("Urządzenia, ustawienia czytników, wtyczki i galeria w jednym pliku .tar.gz ("), h("code", {}, L.data_dir), t("). Na serwerze wczytasz ją poleceniem "), h("code", {}, "koligilo import --data KATALOG plik.tar.gz"), "."],
        h("button", { type: "button", onclick: downloadExport }, t("Pobierz kopię")),
        srvNote("kopia")),
      local
        ? step(2, t("Przenieś na mój serwer"),
            t("Urządzenia, ustawienia czytników i wtyczki trafią na serwer. Czytniki przy następnej synchronizacji same dostaną nowy adres — nie trzeba ich łączyć od nowa. Ten komputer zostanie panelem serwera."),
            h("button", { type: "button", class: "primary", id: "f-moveopen", disabled: S.srvBusy, onclick: openMoveDialog }, t("Przenieś na mój serwer…")),
            srvNote("przenies"))
        : step(2, t("Przenieś dane na ten komputer"),
            t("Urządzenia, ustawienia i wtyczki z serwera trafią tutaj, a serwer zacznie kierować czytniki pod adres tego komputera. Potem czytniki synchronizują się tylko, gdy ten komputer jest włączony i widoczny."),
            h("button", { type: "button", class: "primary", disabled: S.srvBusy, onclick: moveHere }, S.srvBusy ? t("Przenoszę…") : t("Przenieś na ten komputer")),
            srvNote("przenies"))),
    !local && h("form", { class: "appsec hform", onsubmit: saveServer },
      h("h3", {}, t("Inny serwer")),
      h("label", { class: "field hrow" }, h("span", {}, t("Adres serwera")),
        h("input", { type: "text", id: "f-server", name: "server", required: true,
          value: keptField.server ?? (S.local.server || ""), oninput: ev => { keptField.server = ev.target.value; } })),
      h("label", { class: "field hrow" }, h("span", {}, t("Token administratora")),
        h("input", { type: "password", id: "f-token", name: "token", placeholder: "kol-…", autocomplete: "off", required: true,
          value: keptField.token, oninput: ev => { keptField.token = ev.target.value; } })),
      h("div", { class: "hacts" }, h("button", { type: "submit", disabled: S.busy }, t("Sprawdź i połącz")))));
}

// Migration dialog to your own server. Native <dialog> outside #app (like askConfirm): the 3 s view refresh does not
// close it or clear the typed token. The backdrop does not close it (we do not lose the typed token to an accidental click),
// Esc and "Anuluj" do; while the migration runs nothing closes the dialog. The error stays in the dialog, under the button.
function openMoveDialog() {
  let d = document.getElementById("move-dialog");
  if (!d) {
    d = h("dialog", { id: "move-dialog", class: "confirm-dialog move-dialog", "aria-labelledby": "mv-title", "aria-describedby": "mv-desc" });
    document.body.append(d);
  }
  if (d.open) return;
  const L = S.local;
  d.onclose = () => { d.replaceChildren(); document.getElementById("f-moveopen")?.focus(); };
  d.oncancel = ev => { if (S.srvBusy) ev.preventDefault(); };
  d.replaceChildren(
    h("h2", { id: "mv-title" }, t("Przenieś na mój serwer")),
    h("p", { id: "mv-desc", class: "muted small mv-desc" }, t("Urządzenia, ustawienia czytników i wtyczki trafią na serwer. Czytniki przy następnej synchronizacji same dostaną nowy adres — nie trzeba ich łączyć od nowa. Ten komputer zostanie panelem serwera.")),
    h("form", { id: "mv-form", class: "hform", onsubmit: moveOut },
      h("label", { class: "field hrow" }, h("span", {}, t("Adres serwera")),
        h("input", { type: "text", id: "f-mvserver", name: "server", placeholder: "koligilo.twojadomena.pl", autocomplete: "url", required: true, value: L.server || "" })),
      h("label", { class: "field hrow" }, h("span", {}, t("Token administratora")),
        h("input", { type: "password", id: "f-mvtoken", name: "token", placeholder: "kol-…", autocomplete: "off", required: true }),
        h("small", {}, t("Serwer wypisuje go jeden raz, przy pierwszym uruchomieniu "), h("code", {}, "koligilo serve"), t(". Zostaje tylko na tym komputerze."))),
      h("p", { id: "mv-err", class: "err", role: "alert", hidden: true }),
      h("div", { class: "hacts" },
        h("button", { type: "button", id: "mv-cancel", onclick: () => d.close() }, t("Anuluj")),
        h("button", { type: "submit", id: "mv-go", class: "primary" }, t("Przenieś dane")))));
  d.showModal();
}

// sec: card section under whose button the result will appear (srvNote)
async function srvDo(fn, sec) {
  S.srvBusy = true; S.srvMsg = null; render();
  try { S.srvMsg = { ...(await fn()), sec }; } catch (e) { S.srvMsg = { ok: false, text: e.message, sec }; }
  S.srvBusy = false;
  S.state = null;
  await refresh();
}

async function switchMode(mode) {
  if (mode === S.local.mode) return;
  if (mode === "remote" && !S.local.server) {
    S.srvMsg = { sec: "serwer", ok: false, text: t("Podaj adres i token swojego serwera w karcie „Dane” (krok 2: „Przenieś na mój serwer”) albo wybierz go w kreatorze.") };
    render();
    const b = document.getElementById("f-moveopen");
    if (b) { b.scrollIntoView({ block: "center" }); b.focus({ preventScroll: true }); }
    return;
  }
  const q = mode === "local"
    ? t("Przełączyć na „Ten komputer”? Panel pokaże dane tego komputera, a czytniki połączone z serwerem dalej będą synchronizować się z serwerem. Żeby przenieść je tutaj, użyj „Przenieś dane na ten komputer”.")
    : t("Przełączyć panel na Twój serwer? Czytniki połączone z tym komputerem nie będą się synchronizować, dopóki nie wrócisz do tego trybu albo nie przeniesiesz danych („Przenieś na mój serwer”). Dane tego komputera zostaną nietknięte.");
  if (!await askConfirm(q, t("Przełącz"))) return;
  srvDo(async () => { await api("POST", "/api/local/mode", { mode }); return { ok: true, text: t("Przełączono.") }; }, "serwer");
}

function savePublicURL(ev, value) {
  if (ev) ev.preventDefault();
  const url = value ?? ev.target.url.value;
  S.addrEdit = false; keptField.puburl = "";
  srvDo(async () => { await api("POST", "/api/local/public-url", { url }); return { ok: true, text: t("Zapisano adres dla czytników.") }; }, "serwer");
}

// Migration: needs_replace = the target already has data; we ask and retry with replace.
async function moveCall(path, body) {
  const r = await apiRaw("POST", path, body);
  if (r.ok) return r.data;
  if (r.data && r.data.needs_replace && !body.replace
    && await askConfirm((r.data.error || "") + "\n\n" + t("Zastąpić je? Kopia starego stanu zostanie w katalogu danych (.pre-import-…)."), t("Zastąp"), true)) {
    return moveCall(path, { ...body, replace: true });
  }
  throw new Error((r.data && r.data.error) || `HTTP ${r.status}`);
}

function importedText(out) {
  const i = out.imported || {};
  return t("Przeniesiono: %1 urządzeń, %2 wartości, %3 wtyczek. Czytniki przy następnej synchronizacji same przejdą na nowy adres.", i.devices, i.values, i.plugins);
}

async function moveOut(ev) {
  ev.preventDefault();
  const f = ev.target, d = document.getElementById("move-dialog");
  const body = { server: f.server.value, admin_token: f.token.value };
  // the heaviest panel action: it repoints all readers, so we ask with the address and the number of readers (TASK-73)
  const n = (S.state?.devices || []).length;
  if (!await askConfirm(t("Przenieść dane na %1?\n\nCzytniki (%2) przy najbliższej synchronizacji przejdą na ten serwer. Ten komputer przestanie przyjmować synchronizację i będzie tylko wskazywał czytnikom nowy adres. Wrócić można przyciskiem „Przenieś na ten komputer”.\n\nNajpierw warto zachować kopię: przycisk „Pobierz kopię” w kroku 1 karty „Dane”.",
    body.server.trim() || "?", n), t("Przenieś dane"))) return;
  const go = document.getElementById("mv-go"), err = document.getElementById("mv-err");
  err.hidden = true; go.disabled = true; go.textContent = t("Przenoszę…");
  S.srvBusy = true; S.srvMsg = null; render();
  let ok = false;
  try {
    S.srvMsg = { sec: "przenies", ok: true, text: importedText(await moveCall("/api/local/move", body)) };
    ok = true;
  } catch (e) {
    err.textContent = e.message; err.hidden = false; // the error stays in the dialog, under the button
    go.disabled = false; go.textContent = t("Przenieś dane");
  }
  S.srvBusy = false;
  if (ok) { d.close(); S.state = null; }
  await refresh();
}

async function moveHere() {
  if (!await askConfirm(t("Przenieść dane z serwera na ten komputer? Serwer zacznie kierować czytniki pod adres tego komputera (%1).", S.local.public_url || "?"), t("Przenieś na ten komputer"))) return;
  srvDo(async () => ({ ok: true, text: importedText(await moveCall("/api/local/move-here", {})) }), "przenies");
}

async function stopRedirect() {
  if (!await askConfirm(t("Przestać kierować czytniki na %1? Czytniki, które się tu zgłoszą, znowu będą synchronizować się z tym komputerem.", S.local.moved_to), t("Przestań przekierowywać"))) return;
  srvDo(async () => { await api("POST", "/api/admin/moved", { moved_to: "" }); return { ok: true, text: t("Przekierowanie wyłączone.") }; }, "serwer");
}

async function downloadArchive(path, name, headers) {
  try {
    const r = await fetch(path, { headers: { [HDR]: "1", ...LANGH(), ...headers } });
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    const a = h("a", { href: URL.createObjectURL(await r.blob()), download: `${name}-${new Date().toISOString().slice(0, 10)}.tar.gz` });
    document.body.append(a); a.click(); a.remove();
  } catch (e) { S.srvMsg = { sec: "kopia", ok: false, text: t("Nie udało się pobrać kopii: %1", e.message) }; render(); }
}

function downloadExport() { return downloadArchive("/api/local/export", "koligilo-komputer"); }

// server mode: the same file as `GET /api/admin/export`, with the token in a header (a plain link could not send it)
function downloadServerExport() { return downloadArchive("/api/admin/export", "koligilo-serwer", { Authorization: "Bearer " + adminToken() }); }

// ------------------------------------------------ login (server mode)

function login() {
  return h("form", { class: "card", onsubmit: ev => {
    ev.preventDefault();
    try { localStorage.setItem("koligilo.admin", ev.target.token.value.trim()); } catch {}
    refresh();
  } },
    h("h2", { style: "margin-top:0" }, t("Panel serwera koligilo")),
    explain(t("Ten panel działa na serwerze. Żeby nim zarządzać, wklej token administratora — serwer wypisał go przy pierwszym uruchomieniu. Token zostanie zapamiętany w tej przeglądarce.")),
    h("label", { class: "field" }, h("span", {}, t("Token administratora")),
      h("input", { type: "password", name: "token", id: "f-login", placeholder: "kol-…", required: true })),
    h("button", { class: "primary", type: "submit" }, t("Wejdź")),
    S.error && h("p", { class: "err" }, S.error));
}

// ------------------------------------------------ main view

function main() {
  const st = S.state;
  // navigation is drawn by renderNav() in the tab bar; here only the view header
  const view = VIEWS.find(v => v[0] === navOf(S.tab)) || VIEWS[0];
  const content = CONTENT_IDS.includes(S.tab);
  const sub = VIEW_SUB[S.tab] && VIEW_SUB[S.tab](st);
  return h("div", { class: "view", role: "region", "aria-labelledby": "view-title" },
    // one header template for all views (TASK-69): title with "?" and the main action in one row,
    // below them one line of view state
    h("header", { class: "view-head", "data-drag": true },
      h("div", { class: "vh-t" }, h("h1", { id: "view-title" }, view[1]), HOW_HELP[S.tab] && helpMark(HOW_HELP[S.tab])),
      VIEW_ACT[S.tab] && VIEW_ACT[S.tab](st),
      content && h("div", { class: "vh-tabs" }, contentTabs(st)),
      sub && h("p", { class: "sub", id: "view-sub" }, sub)),
    updBanner(),
    pairNotice(st.pending),
    S.error && h("p", { class: "err" }, S.error),
    h("div", { id: "view-body", role: content ? "tabpanel" : null, "aria-labelledby": content ? "ctab-" + S.tab : null },
      { urzadzenia: devicesTab, grupy: groupsTab, konta: accountsTab, wspolne: valuesTab,
        wtyczki: pluginsTab, czcionki: fontsTab, slowniki: dictsTab, jak: howTab, ustawienia: ustawieniaTab }[S.tab]()));
}

function pairBanner(p, hl = "h3") {
  // TASK-29: compact banner - code, name and buttons in one line, the warning sentence stays
  // (approval is always manual and requires comparing the code with the reader's screen).
  // TASK-78: the banner now stands only in column A of step 2 of the "Dodaj czytnik" (add reader) sheet (where the user waits for this request);
  // elsewhere the request appears in a dialog (pairDialog)
  return h("section", { class: "card pair", "aria-live": "polite" },
    h("div", { class: "code", "aria-label": t("Kod parowania %1", p.code.split("").join(" ")) }, p.code),
    h("div", { class: "what" },
      h(hl, {}, t("„%1” chce dołączyć", p.name || p.model),
        h("span", { class: "muted small" }, " ", [p.platform, p.ko_version && "KOReader " + p.ko_version].filter(Boolean).join(" · "))),
      h("p", { class: "muted small" }, t("Porównaj kod z tym na ekranie czytnika. Jeśli jest inny albo nikt teraz niczego nie łączy — odrzuć."))),
    h("div", { class: "row pair-acts" },
      h("button", { class: "primary", onclick: () => decide(p.id, true) }, t("Kody się zgadzają, połącz")),
      h("button", { onclick: () => decide(p.id, false) }, t("Odrzuć"))));
}

// A pairing request is a dialog above every view (TASK-78): comparing the code needs concentration, and a banner on the page
// taught people not to see it. The native <dialog id="pair-dialog"> sits outside #app, so the 3 s refresh does not close it;
// we rebuild the content only when the request list (key) changes, so as not to steal focus. Esc and a backdrop click set the
// request aside (S.pairDismissed): one line with "Pokaż kod" (pairNotice) remains. Approval is always manual.
let pairBusy = false;
function pairPending() {
  return S.state ? S.state.pending.filter(p => !S.pairDismissed.includes(p.id)) : [];
}
// the request sits in the sheet (column A of step 2) when the user is waiting for it there; everywhere else it is the dialog
function pairInSheet() {
  const st = addState();
  return (addSheetOpen() || (addInline() && st.picked)) && st.step === 2;
}
// "Prośba o połączenie" UX: the code stays large in one bar; under the name a warning when the same model is already on the list
// (only information from data the panel has - the decision still rests on comparing the code); under the code a sentence on where on the reader
// the code is and what happens after "połącz"; several requests at once form a list with each one's code (4 rows, the rest scrolls).
function pairDate(iso) {
  const d = new Date(iso);
  const o = { day: "numeric", month: "long" };
  if (d.getFullYear() !== new Date().getFullYear()) o.year = "numeric";
  return d.toLocaleDateString(I18n.lang() === "en" ? "en-GB" : "pl-PL", o);
}
function pairSameModel(p) {
  const m = String(p.model || "").trim().toLowerCase();
  if (!m || !S.state) return null;
  const same = S.state.devices.filter(d => String(d.model || "").trim().toLowerCase() === m);
  same.sort((x, y) => String(y.paired_at).localeCompare(String(x.paired_at)));
  return same[0] || null;
}
function pairSameNote(p) {
  const d = pairSameModel(p);
  if (!d) return null;
  return h("p", { class: "pd-same", role: "note" },
    t("Ten sam model co u „%1” (połączony %2). Jeśli to ten czytnik, powstanie nowy wpis — stary możesz potem zapomnieć.", d.name || d.model, pairDate(d.paired_at)));
}
function pairHelp() {
  return [
    h("p", { class: "pd-ask" }, t("Porównaj kod z ekranem czytnika. Inny? Odrzuć.")),
    h("p", { class: "muted small pd-help" }, t("Kod jest na czytniku: "), h("b", {}, MENU_PATH_PAIR)),
    h("p", { class: "muted small pd-help" }, t("Po połączeniu czytnik zapyta o pierwszą synchronizację. Bez Twojej zgody na czytniku nic się nie zmieni.")),
  ];
}
function pairMeta(p) {
  return [platformName(p.platform), p.ko_version && "KOReader " + p.ko_version].filter(Boolean).join(" · ");
}
function pairDialogBody(list) {
  if (list.length > 1) return pairListBody(list);
  const p = list[0], meta = pairMeta(p);
  return [
    h("h2", { id: "pd-title" }, t("„%1” chce dołączyć", p.name || p.model)),
    meta && h("p", { class: "muted small pd-meta" }, meta),
    pairSameNote(p),
    h("div", { class: "pd-code", role: "img", "aria-label": t("Kod parowania %1", String(p.code).split("").join(" ")) }, p.code),
    ...pairHelp(),
    S.pairErr && h("p", { class: "err", role: "alert" }, S.pairErr),
    h("div", { class: "row cf-acts pd-acts" },
      h("button", { type: "button", id: "pd-reject", onclick: () => decide(p.id, false) }, t("Odrzuć")),
      h("button", { type: "button", id: "pd-ok", class: "primary", onclick: () => decide(p.id, true) }, t("Kody się zgadzają, połącz"))),
  ];
}
// several requests: each row has its own code and its own "Połącz"/"Odrzuć"; focus starts on "Odrzuć" of the first row
function pairListBody(list) {
  return [
    h("h2", { id: "pd-title" }, t("Prośby o połączenie: %1", list.length)),
    h("ul", { class: "pd-list", tabindex: "-1" }, list.map((p, i) => {
      const meta = [p.model && p.model !== p.name ? p.model : "", pairMeta(p)].filter(Boolean).join(" · ");
      return h("li", { class: "pd-row", "aria-label": p.name || p.model },
        h("div", { class: "pd-who" },
          h("b", {}, p.name || p.model),
          meta && h("span", { class: "muted small" }, meta),
          pairSameNote(p)),
        h("span", { class: "pd-rcode", role: "img", "aria-label": t("Kod parowania %1", String(p.code).split("").join(" ")) }, p.code),
        h("div", { class: "row pd-racts" },
          h("button", { type: "button", id: i === 0 ? "pd-reject" : "pd-reject-" + p.id, onclick: () => decide(p.id, false) }, t("Odrzuć")),
          h("button", { type: "button", class: "primary", id: i === 0 ? "pd-ok" : "pd-ok-" + p.id, onclick: () => decide(p.id, true) }, t("Połącz"))));
    })),
    ...pairHelp(),
    S.pairErr && h("p", { class: "err", role: "alert" }, S.pairErr),
  ];
}
function syncPairDialog() {
  const d = document.getElementById("pair-dialog");
  if (!d) return;
  const ready = S.state && !needsWizard() && !(S.mode === "serve" && !adminToken());
  if (ready) S.pairDismissed = S.pairDismissed.filter(id => S.state.pending.some(p => p.id === id)); // dismissed ones that have since disappeared
  const list = ready ? pairPending() : [];
  if (!list.length || pairInSheet()) {
    if (d.open) { d.dataset.quiet = "1"; d.close(); }
    if (!list.length) S.pairErr = null; // the error concerned a request that no longer exists
    return;
  }
  const key = list.map(p => p.id + ":" + p.code).join("|") + "|" + (S.pairErr || "");
  if (d.open && d.dataset.key === key) return;
  const hadFocus = d.open && d.contains(document.activeElement);
  // the dialog pops up while someone is typing in a field (TASK-85): for a moment Enter and space do not click the dialog's buttons
  const ae = document.activeElement;
  const typing = !d.open && ae && (ae.tagName === "TEXTAREA" || (ae.tagName === "INPUT" && !["checkbox", "radio", "button", "submit"].includes(ae.type)));
  d.dataset.key = key;
  d.classList.toggle("pd-many", list.length > 1);
  d.replaceChildren(...pairDialogBody(list).filter(Boolean)); // replaceChildren would turn false and null into strings
  if (typing) d.dataset.guardUntil = String(Date.now() + PAIR_KEY_GUARD_MS);
  if (!d.open) { d.showModal(); document.getElementById("pd-reject")?.focus(); }
  else if (hadFocus) document.getElementById("pd-reject")?.focus();
}
const PAIR_KEY_GUARD_MS = 700;
{
  const d = document.getElementById("pair-dialog");
  // Enter clicks on keydown, space on keyup - we hold both back in the protection window
  const guard = ev => {
    if ((ev.key === "Enter" || ev.key === " ") && Date.now() < Number(d.dataset.guardUntil || 0)) {
      ev.preventDefault(); ev.stopPropagation();
    }
  };
  d?.addEventListener("keydown", guard, true);
  d?.addEventListener("keyup", guard, true);
  d?.addEventListener("close", () => {
    if (d.dataset.quiet) { delete d.dataset.quiet; return; } // closed by the panel (request resolved or it is in the sheet)
    if (!S.state) return;
    S.pairErr = null;
    S.pairDismissed = [...new Set([...S.pairDismissed, ...S.state.pending.map(p => p.id)])];
    render();
  });
  d?.addEventListener("click", ev => { if (ev.target === d) d.close(); });
}

// A dismissed request is one line (TASK-69, TASK-78); "Pokaż kod" reopens the dialog, "Odrzuć" rejects without opening it.
// The countdown is computed from the request date and the server's fixed deadline (pairTTL = 10 min); with several, from the oldest.
const PAIR_TTL_MIN = 10;
function pairLeft(pending) {
  const t0 = Math.min(...pending.map(p => Date.parse(p.created)).filter(n => !isNaN(n)));
  if (!isFinite(t0)) return null;
  const left = Math.ceil((t0 + PAIR_TTL_MIN * 60000 - Date.now()) / 60000);
  return Math.min(PAIR_TTL_MIN, Math.max(0, left));
}
async function rejectAll(ids) { for (const id of ids) await decide(id, false); }
function pairNotice(pending) {
  if (!pending.length || pairInSheet() || pairPending().length) return null;
  const who = pending.length === 1 ? t("„%1” czeka na połączenie", pending[0].name || pending[0].model)
    : t("%1 %2 na połączenie", pending.length, tp(pending.length, "czytnik czeka", "czytniki czekają", "czytników czeka"));
  const left = pairLeft(pending);
  const exp = left === null ? "" : left < 1 ? t("wygasa za chwilę") : t("wygasa za %1 min", left);
  const ids = pending.map(p => p.id);
  return h("p", { class: "pair-note", role: "status" },
    h("span", { class: "pend", "aria-hidden": "true" }), who, exp && " · " + exp, " · ",
    h("button", { type: "button", class: "linkbtn", id: "pair-show", onclick: () => { S.pairDismissed = []; render(); } }, t("Pokaż kod")), " · ",
    h("button", { type: "button", class: "linkbtn", id: "pair-reject", onclick: () => rejectAll(ids) }, ids.length > 1 ? t("Odrzuć wszystkie") : t("Odrzuć")));
}

// Pairing requests must get through even when the full background refresh is stopped (TASK-81): focus in a text
// field - and a code cell gets it by itself - or the "Konta" / "Wtyczki" tab. Without this the reader
// showed a code while the panel "waited for a request" until the request expired.
let pendBusy = false;
async function pollPending() {
  if (pendBusy || pairBusy || !S.state || needsWizard() || (S.mode === "serve" && !adminToken())) return;
  pendBusy = true;
  try {
    const st = await api("GET", "/api/admin/state");
    const key = l => (l || []).map(p => p.id + ":" + p.code).join("|");
    if (!S.state || key(st.pending) === key(S.state.pending)) return;
    S.state.pending = st.pending || [];
    if (!pairInSheet()) return syncPairDialog();
    // the request is in column A of the sheet: re-render preserving focus (field state is in S)
    const a = document.activeElement, id = a && a.id;
    const sel = a && a.tagName === "INPUT" && typeof a.selectionStart === "number" ? [a.selectionStart, a.selectionEnd] : null;
    render();
    const b = id && document.getElementById(id);
    if (b && b !== document.activeElement) {
      b.focus();
      if (sel) { try { b.setSelectionRange(sel[0], sel[1]); } catch { /* field without a selection */ } }
    }
  } catch { /* no network: next attempt in 3 s */ } finally { pendBusy = false; }
}

async function decide(id, approve) {
  if (pairBusy) return;
  pairBusy = true; S.pairErr = null;
  const p = S.state.pending.find(x => x.id === id);
  let closed = false, err = null;
  try {
    await api("POST", `/api/admin/pair/${id}`, { approve });
    if (approve) {
      // no jump to "Co synchronizować" (TASK-78): from another tab we return to Devices, where the new card waits
      if (S.tab !== "urzadzenia") showTab("urzadzenia");
      closed = addSheetOpen();
      pairedDone({ ok: true, text: t("Połączono „%1”. Na czytniku pojawi się pytanie o pierwszą synchronizację.", (p && (p.name || p.model)) || t("czytnik")) });
    }
  } catch (e) { err = e.message; S.error = e.message; S.pairErr = e.message; }
  // lock until the refresh ends (TASK-81): the dialog shows the resolved request until the
  // new state arrives, and a second click gave a 409 and an error that lingered on to the next request
  try { await refresh(); } finally { pairBusy = false; }
  // refresh() clears S.error, and an expired request disappears from the list together with the dialog - without this a click ended without a word
  if (err && !S.error) { S.error = err; render(); }
  if (closed) document.getElementById("b-add-reader")?.focus();
}
// after pairing the sheet closes, and "✓ Połączono …" (addDoneNote) and the new reader card stay above the list
function pairedDone(msg) {
  S.rvMsg = msg;
  if (addSheetOpen()) S.addReader = null;
}

// ------------------------------------------------ tab: devices

function devicesTab() {
  const devs = S.state.devices;
  if (S.devEdit && !devs.some(d => d.id === S.devEdit.id)) S.devEdit = null; // the reader disappeared (e.g. forgotten elsewhere)
  if (S.devMenu && !devs.some(d => d.id === S.devMenu)) S.devMenu = null;
  // no bars above the list: the warning sits on the reader itself (the "uwaga" badge), "Dodaj czytnik" at the end of the list
  return h("section", { class: "devs-view" },
    addDoneNote(),
    devs.length ? deviceList(devs) : addReaderInline(),
    devs.length > 0 && readerGroupsCard(),
    consentTable(devs),
    addSheetOpen() && addReaderSheet());
}

// TASK-78 -> "Dodaj czytnik" UX: two steps with two different questions. Step 1 "Wtyczka na czytnik": HOW TO DELIVER the plugin
// package to the reader (a USB cable does it itself, an address in the reader's browser, a ZIP file moved by hand) - the network
// matters here not for the method but for the address. Step 2 "Połącz": two PAIRING paths side by side (A: a request on the same
// network, B: an 8-character code via the rendezvous point); a cable finishes the job already in step 1. The stages are a bar (not clickable):
// (1) method and plugin, (2) connection, (3) first sync; from 1 to 2 you go with "Dalej" (next).
// S.addReader: {step: 1|2, way: "usb"|"url"|"zip", picked, privOpen, copied, open}; open = sheet (the empty-state card
// has no open); picked = the user chose a method on the first-reader welcome (without it an empty list shows the welcome).
function addDefaultWay() { return S.mode === "desktop" ? "usb" : "url"; }
function addState() { return S.addReader || { step: 1, way: addDefaultWay(), picked: false, privOpen: false, copied: null, open: false }; }
function setAdd(patch) { S.addReader = { ...addState(), ...patch }; return render(); }
function addSheetOpen() { return S.tab === "urzadzenia" && !!S.addReader?.open && S.state.devices.length > 0; }
function addInline() { return S.tab === "urzadzenia" && S.state.devices.length === 0; }
function usbWanted() {
  if (S.mode !== "desktop" || S.tab !== "urzadzenia" || S.usbBusy) return false;
  return (addSheetOpen() || (addInline() && addState().picked)) && addState().way === "usb" && addState().step === 1;
}
function openAddReader() {
  S.rvMsg = null; S.usbMsg = null; S.rvFound = null; S.rvCode = "";
  S.addReader = { step: 1, way: addDefaultWay(), picked: true, privOpen: false, copied: null, open: true };
  const p = usbWanted() ? refresh() : render();
  Promise.resolve(p).then(() => document.getElementById("addr-way-" + addState().way)?.focus());
}
function closeAddReader() { S.addReader = null; render(); document.getElementById("b-add-reader")?.focus(); }

const ADD_STAGES = [[1, t("Sposób i plugin")], [2, t("Połączenie")], [3, t("Pierwsza synchronizacja")]];
// Stage 3 is current when the reader has already connected and there has been no first sync yet (the sheet with the list
// closes itself then, so the stage 3 bar is visible only in the empty-state card).
function addStages() {
  const done = [S.rvMsg, S.usbMsg].some(m => m && m.ok);
  const cur = done ? 3 : addState().step;
  return h("ol", { class: "stages", "aria-label": t("Etapy dodawania czytnika") },
    ADD_STAGES.map(([n, label]) => {
      const k = n < cur ? "done" : n === cur ? "cur" : "todo";
      return h("li", { class: "stg " + k, "aria-current": k === "cur" ? "step" : null },
        h("span", { class: "stgm", "aria-hidden": "true" }, k === "done" ? "✓" : k === "cur" ? "●" : "○"),
        h("span", { class: "stgl" }, label),
        k === "done" && h("span", { class: "sr" }, " (", t("zrobione"), ")"));
    }));
}

function setWay(way, picked) {
  Promise.resolve(setAdd(picked ? { way, picked: true } : { way })).then(() => usbWanted() ? refresh() : null)
    .then(() => document.getElementById("addr-way-" + way)?.focus());
}
// Ways of DELIVERING the plugin to the reader (step 1). [id, name, badge, sentence, "Potrzeba: …" (needs), big word on the welcome]
function wayDefs() {
  const desk = S.mode === "desktop";
  return [
    desk && ["usb", t("Kabel USB"), t("najprostszy"), t("Wtyczka i adres serwera wgrywają się same, w każdej sieci."),
      t("kabel USB (Android: też adb)"), "USB"],
    ["url", t("Adres w przeglądarce czytnika"), null, t("Wpisujesz adres w przeglądarce czytnika, pobierasz plik i rozpakowujesz go."),
      t("przeglądarka na czytniku, która sięga tego komputera"), "URL"],
    ["zip", t("Plik ZIP z komputera"), null, t("Pobierasz plik na komputer i przenosisz go na czytnik sam: kablem, kartą SD albo przez chmurę."),
      t("sposób na przeniesienie pliku na czytnik"), "ZIP"],
  ].filter(Boolean);
}
// Step 1 as a vertical list of cards (accordion): the selected card expands its own steps, the rest stay collapsed. The shape of the
// ◉/○ mark and the outline carry the selection, not colour.
function wayCards() {
  const cur = addState().way;
  return h("div", { class: "waylist" }, wayDefs().map(([id, name, badge, desc, need]) => {
    const on = cur === id;
    return h("section", { class: "wayc" + (on ? " selected" : ""), "aria-labelledby": "addr-wayh-" + id },
      h("h3", { id: "addr-wayh-" + id },
        h("button", { type: "button", id: "addr-way-" + id, class: "wayhead", "aria-expanded": String(on), "aria-controls": on ? "addr-detail" : null, onclick: () => on || setWay(id) },
          h("span", { class: "wmark", "aria-hidden": "true" }, on ? "◉" : "○"),
          h("span", { class: "wname" }, name),
          badge && h("span", { class: "badge fresh-b" }, badge),
          h("span", { class: "wdesc" }, desc),
          h("span", { class: "wneed" }, t("Potrzeba: %1", need)))),
      on && h("div", { class: "way-detail", id: "addr-detail" }, wayDetail(id)));
  }));
}
function wayDetail(way) {
  return way === "usb" ? [
    usbBody(),
    h("p", { class: "muted small" }, t("Z kablem krok 2 odpada: czytnik dostaje adres serwera i łączy się sam — na czytniku zostaje potwierdzić pierwszą synchronizację.")),
  ] : way === "url" ? manualPlugin() : zipPlugin();
}

// Step 1: delivery methods one under another. A cable also does step 2, hence the sentence and no "Dalej: połącz".
function addStep1() {
  const desk = S.mode === "desktop";
  return [
    h("p", { class: "muted", style: "margin-top:0" }, t("Najpierw wtyczka koligilo musi trafić na czytnik. Wybierz, jak ją tam dostarczysz.")),
    wayCards(),
    !desk && h("p", { class: "muted small" }, t("Kabel USB jest dostępny tylko w aplikacji koligilo na komputerze.")),
  ];
}

// Address to retype on the reader: large monospaced type, IP address and port emphasised (easier without mistakes on a small e-ink keyboard).
function bigURL(url) {
  let u = null;
  try { u = new URL(url); } catch { /* unparsable address: plain text */ }
  if (!u) return h("code", { class: "plugurl big", id: "addr-url" }, url);
  return h("code", { class: "plugurl big", id: "addr-url" }, u.protocol + "//",
    h("b", { class: "pu-host" }, u.hostname), u.port && [":", h("b", { class: "pu-port" }, u.port)], u.pathname + u.search);
}
// Uploading the plugin through the reader's browser: the address with a "Kopiuj" (copy) button.
function manualPlugin() {
  const url = serverURL() + "/koligilo.koplugin.zip", cp = addState().copied;
  return [
    h("ol", { class: "steps" },
      h("li", {}, t("W przeglądarce czytnika wpisz ten adres (dokładnie, małe litery):"),
        h("div", { class: "copyrow" },
          bigURL(url),
          h("button", { type: "button", id: "addr-copy", onclick: () => copyPluginURL(url) }, t("Kopiuj")),
          h("span", { class: "muted small", role: "status" },
            cp === "ok" ? t("Skopiowano") : cp === "fail" ? t("Nie udało się skopiować — zaznacz adres i skopiuj ręcznie.") : "")),
        h("p", { class: "muted small", style: "margin:4px 0 0" }, t("Adres działa tam, skąd przeglądarka czytnika sięga tego komputera. Gdy nie sięga, pobierz plik ZIP i przenieś go sam."))),
      h("li", {}, t("Rozpakuj pobrany plik do "), h("code", {}, "koreader/plugins/"), t(" (na Androidzie: "), h("code", {}, "/sdcard/koreader/plugins/"), ")."),
      h("li", {}, t("Uruchom KOReader ponownie."))),
    h("p", { class: "muted small" }, t("Plugin koligilo instalujesz na czytniku raz. Potem krok 2 łączy go z tym panelem.")),
  ];
}
// Uploading the plugin as a file: you download it to the computer and move it to the reader however you like.
function zipPlugin() {
  const url = serverURL() + "/koligilo.koplugin.zip";
  return [
    h("ol", { class: "steps" },
      h("li", {}, h("a", { class: "btn", id: "addr-zip", href: url, download: "koligilo.koplugin.zip" }, t("Pobierz koligilo.koplugin.zip")),
        h("p", { class: "muted small", style: "margin:4px 0 0" }, t("Plik trafi do folderu pobranych plików na tym komputerze."))),
      h("li", {}, t("Przenieś plik na czytnik: kablem USB w trybie dysku, kartą SD albo przez chmurę, i rozpakuj go do "), h("code", {}, "koreader/plugins/"),
        t(" (na Androidzie: "), h("code", {}, "/sdcard/koreader/plugins/"), ")."),
      h("li", {}, t("Uruchom KOReader ponownie."))),
    h("p", { class: "muted small" }, t("Plugin koligilo instalujesz na czytniku raz. Potem krok 2 łączy go z tym panelem.")),
  ];
}
async function copyPluginURL(url) {
  let ok = false;
  try { await navigator.clipboard.writeText(url); ok = true; }
  catch {
    try { // fallback when the panel is served over http outside localhost (the Clipboard API requires a secure context)
      const ta = h("textarea", { "aria-hidden": "true", style: "position:fixed;left:-9999px;top:0" });
      ta.value = url; document.body.append(ta); ta.select(); ok = document.execCommand("copy"); ta.remove();
    } catch { ok = false; }
  }
  setAdd({ copied: ok ? "ok" : "fail" });
  setTimeout(() => { if (S.addReader && S.addReader.copied) { S.addReader.copied = null; render(); } }, 3000);
}

// Step 2: the reader has the plugin and reports in. Two PAIRING paths side by side, regardless of how the plugin reached
// the reader (A: a request on the same network, B: an 8-character code via the rendezvous point). A request from state.pending in column A
// is the same request as in the dialog; approval is still manual only, after comparing the code with the reader's screen.
function addStep2() {
  const pend = S.state.pending;
  const colA = h("section", { class: "branch", "aria-labelledby": "br-a" },
    h("h3", { id: "br-a" }, h("span", { class: "bmark", "aria-hidden": "true" }, "A"), t("Ta sama sieć Wi-Fi")),
    h("p", { class: "muted small" }, t("Czytnik sam znajdzie ten komputer. Prośba z czterocyfrowym kodem do porównania pojawi się tutaj.")),
    pend.length ? pend.map(p => pairBanner(p, "h4"))
      : h("p", { class: "addr-wait", role: "status" }, h("span", { class: "pend pulse", "aria-hidden": "true" }), t("Czekam na zgłoszenie czytnika…")));
  const colB = h("section", { class: "branch", "aria-labelledby": "br-b" },
    h("h3", { id: "br-b" }, h("span", { class: "bmark", "aria-hidden": "true" }, "B"), t("Dwie różne sieci (uczelnia, hotel, VPN)")),
    h("p", { class: "muted small" }, t("Czytnik pokaże kod z 8 znaków. Wpisz go tutaj:")),
    codeForm(),
    contactNote());
  return [
    h("ol", { class: "steps" },
      h("li", {}, t("Na czytniku: "), h("b", {}, MENU_PATH_PAIR)),
      h("li", {}, t("Czytnik połączy się jedną z dwóch dróg:"))),
    h("div", { class: "branches two" }, colA, colB),
    h("ol", { class: "steps", style: "counter-reset: s 2" },
      h("li", {}, t("Na czytniku potwierdź pierwszą synchronizację. Gotowe."))),
  ];
}
// The pairing-by-code rendezvous point as it is actually set on the server (TASK-84; the
// `rendezvous` field of the state: "" = this server). The plugin uses koligilo.sypian.ski by default - any other
// point requires setting `rendezvous` on the reader. An older server does not know the field: default.
const DEFAULT_RV_HOST = "koligilo.sypian.ski";
function rvInfo() {
  const r = S.state && S.state.rendezvous;
  const hostOf = u => { try { return new URL(u).host; } catch { return u || ""; } };
  if (r === undefined || r === null) return { kind: "author", host: DEFAULT_RV_HOST };
  const url = r === "" ? (S.state.public_url || "") : r;
  const host = hostOf(url);
  if (host.toLowerCase() === DEFAULT_RV_HOST) return { kind: "author", host };
  return { kind: r === "" ? "self" : "own", host: host || t("ten serwer"), url };
}
// Rendezvous note: one sentence, full text on click (TASK-78).
function contactNote() {
  const open = addState().privOpen, rv = rvInfo();
  const short = rv.kind === "author" ? t("Kod idzie przez serwer autora koligilo, najwyżej 10 minut, tylko w pamięci.")
    : rv.kind === "self" ? t("Kod idzie przez ten serwer (%1), najwyżej 10 minut, tylko w pamięci.", rv.host)
    : t("Kod idzie przez punkt kontaktowy %1, najwyżej 10 minut, tylko w pamięci.", rv.host);
  const more = rv.kind === "author"
    ? t("Kod przechodzi przez punkt kontaktowy koligilo.sypian.ski — serwer autora koligilo. Na czas parowania (najwyżej 10 minut, tylko w pamięci) trafia tam model czytnika oraz adres tego komputera i klucz dla czytnika; po odebraniu przez czytnik są kasowane. Ustawień ani książek ten serwer nie widzi. W tej samej sieci Wi-Fi albo po kablu parowanie go nie używa.")
    : t("Na czas parowania (najwyżej 10 minut, tylko w pamięci) trafia tam model czytnika oraz adres serwera i klucz dla czytnika. Czytnik musi używać tego samego punktu kontaktowego: w pliku settings/koligilo.lua na czytniku ustaw rendezvous = \"%1\" — bez tego czytnik pokaże kod z serwera autora koligilo i ten panel go nie znajdzie. W tej samej sieci Wi-Fi albo po kablu parowanie go nie używa.", rv.url || rv.host);
  return h("div", { class: "cnote" },
    h("p", { class: "muted small" }, short, " ",
      h("button", { type: "button", class: "linkbtn", id: "addr-priv", "aria-expanded": String(open), "aria-controls": "addr-priv-more",
        onclick: () => setAdd({ privOpen: !open }) }, open ? t("Co dokładnie? ▾") : t("Co dokładnie? ▸"))),
    h("p", { class: "muted small", id: "addr-priv-more", hidden: !open }, more));
}
// One path to the plugin's menu on the reader (TASK-73): further steps are appended to it instead of writing
// an own shortcut in every string ("menu koligilo", "Narzędzia → koligilo").
const MENU_PATH = t("Menu → Narzędzia → koligilo — synchronizacja ustawień");
const MENU_PATH_PAIR = MENU_PATH + " → " + t("Połącz z komputerem…");

function addBody() {
  return h("div", { id: "addr-panel-" + addState().step, class: "addr-panel" }, addState().step === 1 ? addStep1() : addStep2());
}
// Footer: a large primary button with a "Potem: …" (then) line, "Zamknij" (and in step 2 "← Wstecz") as quiet links on the left.
function addFoot(sheet) {
  const st = addState();
  const close = sheet && h("button", { type: "button", class: "linkbtn", id: "addr-close2", onclick: closeAddReader }, t("Zamknij"));
  // from the cable "Dalej" leads to step 2 for a reader with a plugin installed earlier (it connects through step 2)
  const next = h("button", { type: "button", class: "primary big", id: "addr-next",
    onclick: () => Promise.resolve(setAdd({ step: 2 })).then(() => document.getElementById("f-rvc-0")?.focus()) },
    st.way === "usb" ? t("Plugin już jest: połącz bez kabla →") : t("Dalej: połącz →"));
  const back = h("button", { type: "button", class: "linkbtn", id: "addr-back", onclick: () => Promise.resolve(setAdd({ step: 1 })).then(() => usbWanted() && refresh()) }, t("← Wstecz"));
  const ways = !sheet && S.state.devices.length === 0 && st.step === 1
    && h("button", { type: "button", class: "linkbtn", id: "addr-ways", onclick: () => setAdd({ picked: false }) }, t("← Inne sposoby"));
  return st.step === 1
    ? [h("span", { class: "foot-l" }, close, ways), h("span", { class: "foot-r" }, h("span", { class: "muted foot-next" }, t("Potem: kod na ekranie czytnika")), next)]
    : [h("span", { class: "foot-l" }, back, close), h("span", { class: "foot-r" }, h("span", { class: "muted foot-next" }, t("Potem: na czytniku potwierdzasz pierwszą synchronizację")))];
}

function addReaderSheet() {
  return h("div", { class: "sheet-back", onmousedown: ev => { if (ev.target === ev.currentTarget) closeAddReader(); } },
    h("div", { class: "sheet addsheet addr", role: "dialog", "aria-modal": "true", "aria-labelledby": "addr-title" },
      h("header", { class: "sheet-head" },
        h("h2", { id: "addr-title" }, t("Dodaj czytnik")),
        h("button", { type: "button", id: "addr-close", "aria-label": t("Zamknij"), onclick: closeAddReader }, "×")),
      addStages(),
      h("div", { class: "sheet-body" }, addBody()),
      h("footer", { class: "sheet-foot addr-foot" }, h("div", { class: "row" }, addFoot(true)))));
}

// Empty list: the same content in a card on the page, without "Zamknij".
function addReaderInline() {
  if (!addState().picked) return addWelcome();
  return h("section", { class: "card addr-inline", style: "margin-bottom:var(--card-gap)" },
    h("h2", { style: "margin-top:0" }, t("Połącz pierwszy czytnik")),
    h("p", { class: "muted small", style: "margin-top:0" }, t("Każdy czytnik po połączeniu z Wi-Fi sam wysyła swoje zmiany i odbiera zmiany z pozostałych.")),
    addStages(),
    addBody(),
    h("div", { class: "row addr-foot" }, addFoot(false)));
}

// Empty-list welcome: title, one sentence and large choices (plugin delivery methods); further steps only after a choice.
function addWelcome() {
  const defs = wayDefs();
  return h("section", { class: "welcome", "aria-labelledby": "wel-t" },
    h("h2", { id: "wel-t" }, t("Połącz pierwszy czytnik")),
    h("p", { class: "wel-sub" }, t("Najpierw wtyczka koligilo musi trafić na czytnik. Wybierz, jak ją tam dostarczysz — resztę pokażemy po wyborze.")),
    h("div", { class: "wel-cards" + (defs.length === 2 ? " two" : "") }, defs.map(([id, name, badge, desc, , word]) =>
      h("button", { type: "button", class: "wel-card", id: "addr-way-" + id, onclick: () => setWay(id, true) },
        h("span", { class: "wel-word", "aria-hidden": "true" }, word),
        h("b", { class: "wel-name" }, name, badge && h("span", { class: "badge fresh-b" }, badge)),
        h("span", { class: "wel-desc" }, desc),
        h("span", { class: "wel-go" }, t("Wybierz ›"))))),
    h("p", { class: "muted small wel-steps" }, t("Krok 1 z 3 — potem: połączenie, pierwsza synchronizacja")));
}

// After the first reader connects the empty-state card disappears, so we show the result ("Połączono …")
// as one sentence above the list until you close it. After connecting with a list the sheet closes itself (TASK-78),
// and the new reader stands on the list as a "nowy · czeka na pierwszą synchronizację" card.
function addDoneNote() {
  const m = [S.rvMsg, S.usbMsg].find(x => x && x.ok);
  if (!m || addSheetOpen() || addInline()) return null;
  return h("p", { class: "dnote", role: "status" }, "✓ " + m.text + " ",
    h("button", { type: "button", class: "linkbtn", onclick: () => { S.rvMsg = null; S.usbMsg = null; render(); } }, "OK"));
}

// Code from the reader: 8 characters in 4+4 cells (digits 2-9 and letters without I, L, O) or - from an older rendezvous point -
// 6 digits. The panel checks the code itself after the eighth character (6 digits: after a paste or Enter - while typing it is unknown whether
// it is already the whole code). S.rvCode is always normalised (uppercase, no spaces, contiguous, up to 8 characters); the cells
// only display it. Typing does not call render() (it would lose focus), unless the reader card or the message disappears.
const RV_LEN = 8;
function codeForm() {
  const code = rvNorm();
  const box = i => h("input", {
    type: "text", id: "f-rvc-" + i, class: "rvbox", inputmode: "text", autocomplete: "off", autocapitalize: "characters",
    spellcheck: "false", maxlength: "1", "aria-label": t("Znak %1 z %2", i + 1, RV_LEN), value: code[i] || "",
    oninput: ev => rvBoxInput(i, ev), onkeydown: ev => rvBoxKey(i, ev), onpaste: ev => rvBoxPaste(i, ev), onfocus: ev => ev.target.select() });
  const idx = [0, 1, 2, 3, 4, 5, 6, 7];
  return h("div", { class: "codeform" },
    h("div", { class: "rvboxes", role: "group", "aria-labelledby": "rv-lbl" },
      h("span", { id: "rv-lbl", class: "sr" }, t("Kod z czytnika")),
      idx.slice(0, 4).map(box), h("span", { class: "rvsep", "aria-hidden": "true" }, "–"), idx.slice(4).map(box),
      S.rvBusy && h("span", { class: "muted small", role: "status" }, t("Sprawdzam…"))),
    h("p", { class: "muted small" }, t("Kod sprawdzę sam po ósmym znaku. Starszy, sześciocyfrowy kod: wklej go albo naciśnij Enter.")),
    S.rvFound && h("div", { class: "row rvfound" },
      h("div", { style: "flex:1" }, t("Czytnik: "), h("b", {}, S.rvFound.name || S.rvFound.model || "?"),
        h("span", { class: "muted small" }, " · ", [S.rvFound.platform, S.rvFound.ko_version && "KOReader " + S.rvFound.ko_version].filter(Boolean).join(" · "))),
      h("button", { class: "primary", id: "f-rvclaim", disabled: S.rvBusy, onclick: rvClaim }, S.rvBusy ? t("Łączę…") : t("To mój czytnik, połącz")),
      h("button", { onclick: () => { S.rvFound = null; S.rvCode = ""; render(); document.getElementById("f-rvc-0")?.focus(); } }, t("Anuluj"))),
    S.rvMsg && h("p", { class: S.rvMsg.ok ? "" : "err", role: S.rvMsg.ok ? "status" : "alert" }, S.rvMsg.text));
}

function rvNorm() { return S.rvCode.toUpperCase().replace(/[^0-9A-Z]/g, ""); }
function rvValid(c) { return /^\d{6}$/.test(c) || /^[2-9A-HJKMNP-Z]{8}$/.test(c); }

// Saving the code and focus; fromPaste: a pasted six-digit code is checked right away (the eighth character will not arrive).
function rvApply(raw, focusAt, fromPaste) {
  const code = raw.toUpperCase().replace(/[^0-9A-Z]/g, "").slice(0, RV_LEN);
  const changed = code !== S.rvCode, stale = !!(S.rvFound || S.rvMsg);
  S.rvCode = code;
  if (changed) { S.rvFound = null; S.rvMsg = null; }
  if (changed && stale) render(); // the reader card and message concerned the previous code; focus returns by cell id
  else for (let k = 0; k < RV_LEN; k++) { const el = document.getElementById("f-rvc-" + k); if (el) el.value = code[k] || ""; }
  document.getElementById("f-rvc-" + Math.max(0, Math.min(RV_LEN - 1, focusAt)))?.focus();
  if (code.length === RV_LEN || (fromPaste && /^\d{6}$/.test(code))) rvLookup();
}
function rvBoxInput(i, ev) {
  const v = ev.target.value, chars = v.toUpperCase().replace(/[^0-9A-Z]/g, "");
  const j = Math.min(i, S.rvCode.length); // cells are filled in order, with no gaps
  if (!chars) return rvApply(v === "" ? S.rvCode.slice(0, j) + S.rvCode.slice(j + 1) : S.rvCode, j, false); // deleted, or a character outside the code
  rvApply(S.rvCode.slice(0, j) + chars + S.rvCode.slice(j + chars.length), j + chars.length, false);
}
function rvBoxKey(i, ev) {
  if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
  const go = k => document.getElementById("f-rvc-" + Math.max(0, Math.min(RV_LEN - 1, k)))?.focus();
  if (ev.key === "Backspace") {
    ev.preventDefault();
    const j = i < S.rvCode.length ? i : S.rvCode.length - 1; // empty cell: deletes the previous character
    if (j >= 0) rvApply(S.rvCode.slice(0, j) + S.rvCode.slice(j + 1), j, false);
  } else if (ev.key === "ArrowLeft") { ev.preventDefault(); go(i - 1); }
  else if (ev.key === "ArrowRight") { ev.preventDefault(); go(i + 1); }
  else if (ev.key === "Enter") { ev.preventDefault(); rvLookup(); }
}
function rvBoxPaste(i, ev) {
  ev.preventDefault();
  const txt = ((ev.clipboardData || window.clipboardData)?.getData("text") || "").toUpperCase().replace(/[^0-9A-Z]/g, "");
  if (!txt) return;
  // the whole code (6 or 8 characters) always from the start; a shorter fragment is appended from the current cell
  const code = txt.length >= 6 || i === 0 ? txt : S.rvCode.slice(0, Math.min(i, S.rvCode.length)) + txt;
  rvApply(code, Math.min(code.length, RV_LEN - 1), true);
}

async function rvLookup() {
  if (S.rvBusy) return;
  const code = rvNorm();
  if (!rvValid(code)) { S.rvMsg = { ok: false, text: t("Kod ma osiem znaków (litery i cyfry, bez 0, 1, I, L, O) albo sześć cyfr.") }; return render(); }
  S.rvBusy = true; S.rvMsg = null; render();
  let found = null, msg = null;
  try { found = await api("GET", `/api/admin/rv/${code}`); }
  catch (e) { msg = { ok: false, text: e.message }; }
  S.rvBusy = false;
  if (rvNorm() === code) { S.rvFound = found; S.rvMsg = msg; } // the code may have changed while the question was in flight
  render();
  if (S.rvFound) document.getElementById("f-rvclaim")?.focus();
  const now = rvNorm();
  if (now !== code && now.length === RV_LEN) return rvLookup();
}

async function rvClaim() {
  const code = rvNorm();
  const name = S.rvFound && S.rvFound.name; // changing a character in a cell during a request resets S.rvFound (TASK-81)
  S.rvBusy = true; render();
  let closed = false;
  try {
    await api("POST", `/api/admin/rv/${code}/claim`);
    closed = addSheetOpen();
    // with a code the reader learns the server address only now and must still confirm it (TASK-83);
    // on the local network it confirms the address before the request, so there "Połączono" is true right away
    pairedDone({ ok: true, text: t("Zatwierdzono „%1”. Potwierdź połączenie na czytniku — potem zapyta o pierwszą synchronizację.", name || t("czytnik")) });
    S.rvFound = null; S.rvCode = "";
  } catch (e) { S.rvMsg = { ok: false, text: e.message }; }
  S.rvBusy = false;
  await refresh();
  if (closed) document.getElementById("b-add-reader")?.focus();
}

function usbBody() {
  const readers = S.usb?.readers || [];
  return h("div", { class: "usb" },
    h("p", { class: "muted small", style: "margin-top:0" },
      t("Podłącz czytnik do tego komputera kablem USB. koligilo wgra plugin i zapisze na czytniku adres serwera — na czytniku zostaje tylko potwierdzić pierwszą synchronizację. Działa w każdej sieci, także uczelnianej.")),
    !S.usb ? h("p", { class: "muted" }, t("Szukam podłączonych czytników…"))
      : readers.length === 0
        // no reader is a waiting state, not an error (TASK-74): it is the first thing a new user sees
        ? [h("p", { class: "addr-wait", role: "status" }, h("span", { class: "pend pulse", "aria-hidden": "true" }), t("Czekam na czytnik podłączony kablem…")),
            h("ul", { class: "muted small usb-help" },
              h("li", {}, t("Kobo, Kindle i PocketBook: podłącz i wybierz na czytniku tryb dysku USB.")),
              h("li", {}, S.usb.adb ? t("Android (Bigme, Boox, telefon): włącz debugowanie USB w opcjach programisty.")
                : t("Android (Bigme, Boox, telefon): włącz debugowanie USB w opcjach programisty i zainstaluj na komputerze adb (Android platform-tools).")))]
        : readers.map(r => h("div", { class: "row", style: "justify-content:space-between;padding:8px 0;border-top:1px solid var(--line)" },
            h("div", {}, h("b", {}, r.label), h("div", { class: "muted small" },
              r.unauthorized ? t("Android, przez adb · potwierdź debugowanie USB na ekranie urządzenia")
                : [r.kind === "android" ? t("Android, przez adb") : t("dysk USB"), r.paired ? t(" · już ma konfigurację koligilo") : ""])),
            // device without USB debugging consent (TASK-85): a hint only, no pairing
            !r.unauthorized && h("button", { class: r.paired ? "" : "primary", disabled: !!S.usbBusy, onclick: () => pairUSB(r) },
              S.usbBusy === r.id ? t("Łączę…") : r.paired ? t("Połącz ponownie") : t("Połącz ten czytnik")))),
    S.usbMsg && h("p", { class: S.usbMsg.ok ? "" : "err" }, S.usbMsg.text));
}

async function pairUSB(r) {
  if (r.paired && !await askConfirm(t("„%1” ma już konfigurację koligilo. Połączyć go od nowa? Powstanie nowy wpis urządzenia — stary możesz potem zapomnieć. Zgody na czytniku trzeba będzie dać ponownie; automatyczna synchronizacja i punkt kontaktowy zostają.", r.label), t("Połącz od nowa"))) return;
  S.usbBusy = r.id; S.usbMsg = null; render();
  let closed = false;
  try {
    const out = await api("POST", "/api/local/usb/pair", { id: r.id });
    closed = addSheetOpen();
    S.usbMsg = { ok: true, text: out.message };
    if (closed) S.addReader = null; // as after a code: the sheet closes, "✓ …" and the new reader card stay above the list (TASK-78)
  } catch (e) {
    S.usbMsg = { ok: false, text: e.message };
  }
  S.usbBusy = null;
  await refresh();
  if (closed) document.getElementById("b-add-reader")?.focus();
}

// Reader sync state (TASK-29): "cicho" (quiet) = last sync older than QUIET_DAYS.
// A reader lying in a drawer over the weekend should not light up, hence a week. It uses data
// the server already returns (last_sync), so no field is added.
const QUIET_DAYS = 7;
const FRESH_DAYS = 7; // this many days after connecting, a reader without a sync counts as "nowy" (new) (TASK-78)
function syncHealth(d) {
  const ls = d.last_sync;
  // TASK-50: the plugin's safeguard held the sync; goes away after the first successful one (the server clears the report)
  const sb = d.sync_blocked;
  if (sb && sb.count > 0) {
    const n = sb.count, w = tp(n, "ustawienie", "ustawienia", "ustawień");
    // TASK-70: "remote" = tombstones from the server (deleted deliberately on another reader or the server is wrong);
    // no kind = the settings vanished from the reader itself
    if (sb.kind === "remote") {
      return { k: "stop", text: t("wstrzymana: serwer chce usunąć %1 %2", n, w), what: t("serwer chce usunąć %1 %2", n, w),
        title: t("Wtyczka wstrzymała synchronizację %1: serwer chciał usunąć naraz %2 %3 z tego czytnika. Nic nie zostało wysłane ani zmienione. Usunięcie trzeba potwierdzić na czytniku — sprawdź tutaj, czy to celowe.", ago(sb.at), n, w) };
    }
    return { k: "stop", text: t("wstrzymana: zniknęło %1 %2", n, w), what: t("zniknęło %1 %2", n, w),
      title: t("Wtyczka wstrzymała synchronizację %1: %2 %3 zniknęło naraz z tego czytnika. Nic nie zostało wysłane ani zmienione. Zmień ustawienia pojedynczo albo wyłącz ich grupy.", ago(sb.at), n, w) };
  }
  if (!ls) return { k: "na", text: t("jeszcze nie synchronizował"), title: t("Połączony %1", ago(d.paired_at)) };
  const days = Math.floor((Date.now() - new Date(ls.at)) / 86400000);
  if (days >= QUIET_DAYS) return { k: "warn", text: t("cicho od %1 dni", days), title: t("Ostatnia synchronizacja: %1", ago(ls.at)) };
  return { k: "ok", text: ago(ls.at), title: t("Ostatnio widziany %1", ago(d.last_seen)) };
}
// dot (the shape carries the state without colour) + word; the dot is redundant for screen readers because the word says the same
function healthCell(d) {
  const x = syncHealth(d);
  return h("span", { class: "hcell", title: x.title }, h("span", { class: "hdot " + x.k, "aria-hidden": "true" }), h("span", { class: "hword " + x.k }, x.text));
}

// TASK-49: koligilo plugin version on the reader. Numeric comparison by X.Y.Z (0.10.0 > 0.9.9),
// not textual; an unrecognised number is not considered older.
function verParts(v) {
  // X.Y.Z or X.Y.Z-beta.N (TASK-98); the fourth element is the beta number, 0 = stable release
  const m = /^(\d{1,4})\.(\d{1,5})\.(\d{1,6})(?:-beta\.(\d{1,3}))?$/.exec(v || "");
  return m ? [+m[1], +m[2], +m[3], m[4] ? +m[4] : 0] : null;
}
function verOlder(a, b) {
  const x = verParts(a), y = verParts(b);
  if (!x || !y) return false;
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] < y[i];
  if (x[3] === y[3]) return false;
  if (y[3] === 0) return true;  // stable is newer than any beta
  if (x[3] === 0) return false;
  return x[3] < y[3];
}
// TASK-59 -> "Urządzenia" UX: readers in a dense table (one line per reader: Czytnik, Stan, koligilo, Dostaje, ⋯),
// because cards were 150-180 px and a long name pushed out the neighbouring card. Address, warnings and hints are in the row's
// expansion (▸); below 760 px the row becomes a card (CSS). Renaming and "Zapomnij" (forget) are in the "⋯" menu;
// the confirmation bar (S.devEdit) expands under the row, so the edit state lives in S and the 3 s refresh does not close it.

// Reader consents: solid frame and ✓ = allowed, "brak" (none) = not (the shape carries the state, not colour). Consent is given only
// on the reader (koligilo menu -> Zgody; PC-004, PC-018, PC-019, PC-020) - the panel does not set it, only describes it.
// The third element = short column header (full name in the tooltip).
const DEV_CONSENTS = [
  ["plugins_allowed", t("Wtyczki"), t("Wtyczki")], ["fonts_allowed", t("Czcionki"), t("Czcionki")], ["dicts_allowed", t("Słowniki"), t("Słowniki")],
  ["self_update_allowed", t("Aktualizacja koligilo"), t("Aktualizacja")], ["merge_after_sync", t("Scalanie statystyk"), t("Statystyki")], ["wallabag_after_sync", "Wallabag", "Wallabag"],
];
// Reader consents in one place (TASK-73): a reader x consent table under the list in "Urządzenia"
// with one menu path. Fixed columns: the first 218 px (name truncated with an ellipsis, full in the tooltip), six equal
// narrow ones; below 760 px only granted consents as chips and a grey "N brak: …" line.
const CONSENT_PATH = () => MENU_PATH + " → " + t("Zgody");
function consentTable(devs) {
  if (!devs.length) return null;
  const mark = on => on
    ? h("span", { class: "cyes" }, h("span", { "aria-hidden": "true" }, "✓"), h("span", { class: "sr" }, t("tak")))
    : h("span", { class: "cno" }, t("brak")); // same word as "brak zgody" (no consent) in "Zawartość" (TASK-74)
  return h("section", { class: "card consents", "aria-labelledby": "cons-title" },
    h("h2", { id: "cons-title" }, t("Zgody na czytnikach")),
    h("p", { class: "muted small" }, t("Co koligilo wolno robić na danym czytniku. Zgodę daje się wyłącznie na czytniku (%1), panel jej nie włącza.", CONSENT_PATH())),
    h("table", { class: "ctable" },
      h("thead", {}, h("tr", {}, h("th", { scope: "col" }, t("Czytnik")), DEV_CONSENTS.map(([, l, short]) => h("th", { scope: "col", title: l }, short)))),
      h("tbody", {}, devs.map(d => {
        const miss = DEV_CONSENTS.filter(([k]) => !d[k]);
        return h("tr", {},
          h("th", { scope: "row", title: d.name || d.model }, d.name || d.model),
          DEV_CONSENTS.map(([k, l]) => h("td", { class: d[k] ? "g1" : "g0", "data-l": l }, mark(!!d[k]))),
          // narrow window only: one quiet line instead of six "brak"
          h("td", { class: "cmiss" }, miss.length === DEV_CONSENTS.length ? t("żadnej zgody") + " · " : "",
            miss.length ? t("%1 brak: %2", miss.length, miss.map(([, l]) => l).join(", ")) : ""));
      }))));
}

// ------------------------------------------------ reader groups (TASK-90)
//
// Readers with a similar screen (small readers, tablet) get their own values for selected catalog groups - by default
// "wygląd" (appearance: font, margins, footer); the rest of the settings stay shared by all. Not to be confused with the
// "Co synchronizować" groups (those are catalog SETTINGS groups). The "Grupy czytników" card in "Urządzenia" creates and changes
// groups, and the "Ustawienia czytników" view has a switch for whose point of view is being edited (S.rgScope).
// The server provides in reader_groups[].values a ready list of "how a reader of this group sees it", so the panel only
// substitutes it for state.values (rgApplyScope), and saves get `group` (valuesPost).

const rgGroups = () => S.state?.reader_groups || [];
const rgCur = () => rgGroups().find(g => g.id === S.rgScope) || null;
// the server refuses groups with accounts and credentials (readerGroupScopable in readergroups.go) - the same rule here
const rgScopable = g => !g.secret && g.category !== "konta";
const rgCatName = id => S.state.catalog.find(g => g.id === id)?.name || id;
const devName = id => S.state.devices.find(d => d.id === id)?.name;

function rgApplyScope() {
  const st = S.state;
  if (!st) return;
  if (S.rgScope && !rgCur()) S.rgScope = ""; // the group was deleted (elsewhere or here)
  if (S.rgScope) st.values = rgCur().values;
}
function valuesPost(body) { return api("POST", "/api/admin/values", S.rgScope ? { ...body, group: S.rgScope } : body); }
function valuesGet(id) { return api("GET", "/api/admin/values/" + encodeURIComponent(id) + (S.rgScope ? "?group=" + encodeURIComponent(S.rgScope) : "")); }

function rgPick(id) {
  S.rgScope = id; S.valFull = {}; S.valDrafts = {}; S.valMsg = {};
  rgApplyScope();
  render();
  document.getElementById("f-rgscope")?.focus();
}

// The "Ustawienia dla" (settings for) scope as a large menu in the view header, next to the search field (TASK-32). Without groups it is absent.
function rgScopeMenu() {
  const gs = rgGroups();
  if (!gs.length) return null;
  return h("label", { class: "vscope" },
    h("span", {}, t("Ustawienia dla")),
    h("select", { id: "f-rgscope", onchange: ev => rgPick(ev.target.value),
      title: t("Wspólne wartości: czytniki bez grupy i ustawienia, których grupy nie mają osobno. Wybierz grupę, żeby zmienić jej własne.") },
      h("option", { value: "", selected: !S.rgScope || null }, t("Wspólne")),
      gs.map(g => h("option", { value: g.id, selected: S.rgScope === g.id || null }, g.name))));
}

// One line under the scope, only when a reader group is selected: what it has separately and who is in it.
function rgScopeNote() {
  const cur = rgCur();
  if (!cur) return null;
  return h("p", { class: "small muted rgnote" },
    t("Osobne dla tej grupy: %1. Reszta jest wspólna dla wszystkich czytników — zmiana tutaj zmieni ją także tam. Czytniki w grupie: %2.",
      cur.scoped.map(rgCatName).join(", ") || t("nic"), cur.devices.map(devName).filter(Boolean).join(", ") || t("jeszcze żaden")));
}

// In the group view: a setting from a catalog group that this group does not have separately is shared by all readers.
function rgSharedBadge(id) {
  const g = rgCur();
  if (!g) return null;
  const cg = groupOfId(id);
  return cg && !g.scoped.includes(cg)
    ? h("span", { class: "small muted rgshared", title: t("Ta grupa nie ma tego ustawienia osobno — zmiana dotyczy wszystkich czytników.") }, t("wspólne dla wszystkich"))
    : null;
}

function rgEditStart(g) {
  S.rg.edit = g ? { id: g.id, name: g.name, scoped: [...g.scoped] } : { id: null, name: "", scoped: S.state.catalog.filter(c => rgScopable(c) && c.category === "wyglad").map(c => c.id) };
  S.rg.del = null; S.rg.error = null; S.rg.msg = null;
  render();
  document.getElementById("f-rgname")?.focus();
}
function rgEditCancel() { S.rg.edit = null; S.rg.error = null; render(); }

async function rgSave() {
  const E = S.rg.edit, name = E.name.trim();
  if (!name) { S.rg.error = t("Podaj nazwę grupy."); return render(); }
  S.rg.busy = true; S.rg.error = null; render();
  try {
    if (E.id) await api("POST", "/api/admin/reader-groups/" + E.id, { name, scoped: E.scoped });
    else {
      const r = await api("POST", "/api/admin/reader-groups", { name, scoped: E.scoped });
      S.rg.msg = t("Grupa „%1” gotowa. Przypisz do niej czytniki w menu „⋯” przy czytniku („Przenieś do grupy”) albo w polu „Grupa” po rozwinięciu wiersza.", r.group.name);
    }
    S.rg.edit = null;
  } catch (e) { S.rg.error = e.message; }
  S.rg.busy = false;
  await refresh();
}

async function rgDelete(g) {
  S.rg.busy = true; S.rg.error = null; render();
  try {
    const r = await api("DELETE", "/api/admin/reader-groups/" + g.id);
    S.rg.del = null;
    S.rg.msg = t("Usunięto grupę „%1”.", g.name) + (r.released ? " " + t("Jej czytniki dostają teraz wartości wspólne.") : "");
  } catch (e) { S.rg.error = e.message; }
  S.rg.busy = false;
  await refresh();
}

async function rgAssign(d, group) {
  S.rg.error = null;
  try {
    await api("POST", `/api/admin/devices/${d.id}/reader-group`, { group });
    S.rg.msg = group
      ? t("„%1” jest w grupie „%2”. Przy najbliższej synchronizacji przejmie jej ustawienia.", d.name, rgGroups().find(g => g.id === group)?.name || "")
      : t("„%1” nie jest już w żadnej grupie. Przy najbliższej synchronizacji dostanie wartości wspólne.", d.name);
  } catch (e) { S.rg.error = e.message; }
  await refresh();
}

function rgEditForm() {
  const E = S.rg.edit, cats = (S.state.categories || []).map(c => ({ ...c, groups: S.state.catalog.filter(g => g.category === c.id && rgScopable(g)) })).filter(c => c.groups.length);
  const toggle = (id, on) => { E.scoped = on ? [...new Set([...E.scoped, id])] : E.scoped.filter(x => x !== id); };
  return h("form", { class: "dedit rgform", onsubmit: ev => { ev.preventDefault(); rgSave(); },
      onkeydown: ev => { if (ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); rgEditCancel(); } } },
    h("label", { for: "f-rgname", class: "dlabel" }, t("Nazwa grupy (np. „Małe czytniki”)")),
    h("input", { type: "text", id: "f-rgname", value: E.name, autocomplete: "off", maxlength: "40", style: "max-width:300px", oninput: ev => { E.name = ev.target.value; } }),
    h("fieldset", { class: "rgscope" },
      h("legend", {}, t("Ustawienia osobne dla tej grupy")),
      h("p", { class: "muted small" }, t("Zaznaczone grupy ustawień mają w tej grupie własne wartości. Reszta zostaje wspólna dla wszystkich czytników. Konta i dane logowania są zawsze wspólne.")),
      cats.map(c => h("div", { class: "rgcat" }, h("b", { class: "small" }, c.name),
        c.groups.map(g => h("label", { class: "rgchk" },
          h("input", { type: "checkbox", checked: E.scoped.includes(g.id), onchange: ev => toggle(g.id, ev.target.checked) }), " ", g.name))))),
    h("div", { class: "row" },
      h("button", { type: "submit", class: "primary", disabled: S.rg.busy }, S.rg.busy ? t("Zapisuję…") : t("Zapisz")),
      h("button", { type: "button", onclick: rgEditCancel }, t("Anuluj"))));
}

function readerGroupsCard() {
  const gs = rgGroups(), E = S.rg.edit;
  const row = g => {
    const del = S.rg.del === g.id;
    return h("li", { class: "rgrow" },
      h("div", { class: "rgmain" },
        h("b", { class: "rgname" }, g.name), " ",
        h("span", { class: "muted small" }, g.devices.length
          ? `${g.devices.length} ${tp(g.devices.length, "czytnik", "czytniki", "czytników")}: ${g.devices.map(devName).filter(Boolean).join(", ")}`
          : t("żaden czytnik jeszcze tu nie należy")),
        h("div", { class: "muted small" }, t("Osobne: %1", g.scoped.map(rgCatName).join(", ") || t("nic (grupa niczego nie zmienia)")))),
      h("div", { class: "rgacts" },
        h("button", { type: "button", onclick: () => { S.rgScope = g.id; S.valFull = {}; rgApplyScope(); showTab("wspolne"); } }, t("Ustawienia")),
        h("button", { type: "button", onclick: () => rgEditStart(g) }, t("Zmień")),
        h("button", { type: "button", class: "danger", onclick: () => { S.rg.del = del ? null : g.id; S.rg.edit = null; render(); } }, t("Usuń…"))),
      del && h("div", { class: "dedit" },
        h("div", { class: "row" },
          h("div", { style: "flex:1;min-width:200px" }, h("b", {}, t("Usunąć grupę „%1”?", g.name)), " ",
            t("Jej osobne ustawienia przepadną, a czytniki z grupy dostaną wartości wspólne.")),
          h("button", { type: "button", class: "danger", disabled: S.rg.busy, onclick: () => rgDelete(g) }, S.rg.busy ? t("Usuwam…") : t("Usuń grupę")),
          h("button", { type: "button", onclick: () => { S.rg.del = null; render(); } }, t("Anuluj")))));
  };
  return h("section", { class: "card rgcard", "aria-labelledby": "rg-title" },
    h("h2", { id: "rg-title" }, t("Grupy czytników")),
    h("p", { class: "muted small" }, t("Czytniki o podobnym ekranie (np. małe czytniki i tablet) mogą mieć własne marginesy, rozmiar czcionki i resztę wyglądu. Każda grupa ma osobne wartości wybranych ustawień, a czytnik bez grupy dostaje wartości wspólne.")),
    gs.length > 0 && h("ul", { class: "rglist" }, gs.map(row)),
    S.rg.msg && h("p", { class: "small", role: "status" }, "✓ ", S.rg.msg),
    S.rg.error && h("p", { class: "err", role: "alert" }, S.rg.error),
    E ? rgEditForm() : h("div", { class: "row" }, h("button", { type: "button", id: "f-rgnew", onclick: () => rgEditStart(null) }, gs.length ? t("＋ Nowa grupa") : t("＋ Utwórz pierwszą grupę"))));
}

// Group choice on the reader card (only when any groups exist).
function deviceReaderGroup(d) {
  const gs = rgGroups();
  if (!gs.length) return null;
  return h("label", { class: "small rgsel" }, t("Grupa:"), " ",
    h("select", { "aria-label": t("Grupa czytników dla %1", d.name), onchange: ev => rgAssign(d, ev.target.value) },
      [h("option", { value: "", selected: !d.reader_group }, t("bez grupy"))].concat(gs.map(g => h("option", { value: g.id, selected: d.reader_group === g.id }, g.name)))));
}

// TASK-65: KOReader on the reader does not load the directory koligilo installs plugins into
// (extra_plugin_paths set without the data directory). The fix is only on the reader (PC-004).
const ROOT_UNLOADED_SHORT = t("wtyczki koligilo nie są wczytywane");
function rootUnloadedTitle(d) {
  const extra = (d.plugin_extra_paths || []).join(", ");
  // The whole phrase ("katalogu /path" / "katalogu wtyczek koligilo") as one string: the fallback name
  // cannot be a complement inserted after "katalogu", because word order differs in English.
  const dir = d.plugin_root ? t("katalogu %1", d.plugin_root) : t("katalogu wtyczek koligilo");
  return extra
    ? t("KOReader na tym czytniku nie wczytuje %1 (extra_plugin_paths = %2), więc zainstalowane przez koligilo wtyczki nie działają. Na czytniku: %3 → „Uwaga: wtyczki koligilo nie są wczytywane — napraw…”.", dir, extra, MENU_PATH)
    : t("KOReader na tym czytniku nie wczytuje %1, więc zainstalowane przez koligilo wtyczki nie działają. Na czytniku: %2 → „Uwaga: wtyczki koligilo nie są wczytywane — napraw…”.", dir, MENU_PATH);
}
function rootUnloadedBadge(d) {
  // the full explanation also for the screen reader (the title tooltip is not reachable from the keyboard)
  return d.plugin_root_unloaded && h("span", { class: "badge warn", title: rootUnloadedTitle(d) }, ROOT_UNLOADED_SHORT, h("span", { class: "sr" }, ". " + rootUnloadedTitle(d)));
}

// koligilo plugin version on the reader (TASK-49); an old plugin does not report a number.
// The update hint sits in the expansion of each older reader (there is no bar above the list any more).
const devOlder = d => !!d.plugin_version && verOlder(d.plugin_version, S.state?.server_plugin_version);
function updateHint(d) {
  return d.self_update_allowed ? t("czytnik zaproponuje aktualizację przy następnej synchronizacji")
    : t("aby zaktualizować, na czytniku: %1 → Pozwól aktualizować koligilo", CONSENT_PATH());
}

// "Co czytnik dostaje" (what the reader gets) instead of counters from the last sync (formerly "Wysłał / pobrał 0 / 3"):
// how many catalog groups are enabled and how many plugins are assigned. The data is already in /api/admin/state.
const devScopeNums = d => { const cat = S.state.catalog || []; return { n: cat.filter(g => d.groups[g.id]).length, total: cat.length, np: Object.keys(d.plugins || {}).length }; };
function deviceScope(d) {
  const { n, total, np } = devScopeNums(d);
  return t("dostaje %1 z %2 %3", n, total, tp(total, "grupy", "grup", "grup")) + " · "
    + (np === 0 ? t("bez wtyczek") : `${np} ${tp(np, "wtyczka", "wtyczki", "wtyczek")}`);
}
// short version for the "Dostaje" column
function deviceScopeShort(d) {
  const { n, total, np } = devScopeNums(d);
  return t("%1 z %2", n, total) + " " + tp(total, "grupy", "grup", "grup") + " · "
    + (np === 0 ? t("bez wtyczek") : `${np} ${tp(np, "wtyczka", "wtyczki", "wtyczek")}`);
}

// raw platform id from the reader ("kindle", "android") -> a human name (TASK-74)
const PLATFORM_NAMES = { kindle: "Kindle", kobo: "Kobo", pocketbook: "PocketBook", android: "Android", linux: "Linux",
  macos: "macOS", darwin: "macOS", windows: "Windows", remarkable: "reMarkable", cervantes: "Cervantes", sony: "Sony PRS" };
function platformName(p) { return p ? PLATFORM_NAMES[String(p).toLowerCase()] || p : null; }

// Reader list: one dense table. When reader groups exist (TASK-90), rows stand under group headings
// ("Małe czytniki · 3 czytniki" + Zmień), "Bez grupy" (no group) at the end; without groups there is one block with no heading.
// Assignment to a group: "⋯" menu -> "Przenieś do grupy" or the "Grupa" field in the row's expansion.
function deviceList(devs) {
  const gs = rgGroups(), blocks = [];
  if (gs.length) {
    const known = new Set(gs.map(g => g.id));
    gs.forEach(g => { const m = devs.filter(d => d.reader_group === g.id); if (m.length) blocks.push({ g, devs: m }); });
    const rest = devs.filter(d => !known.has(d.reader_group));
    if (rest.length) blocks.push({ g: null, devs: rest });
  } else blocks.push({ g: undefined, devs });
  const count = n => `${n} ${tp(n, "czytnik", "czytniki", "czytników")}`;
  const head = b => b.g === undefined ? null : h("tbody", { class: "rdt-g" }, h("tr", {},
    h("th", { scope: "colgroup", colspan: "5" },
      h("div", { class: "rdt-gh" },
        h("b", {}, b.g ? b.g.name : t("Bez grupy")), " ",
        h("span", { class: "muted small" }, count(b.devs.length), " · ",
          b.g ? t("osobne: %1", b.g.scoped.map(rgCatName).join(", ") || t("nic")) : t("wartości wspólne")),
        b.g && h("button", { type: "button", class: "linkbtn", "aria-label": t("Zmień grupę „%1”", b.g.name), onclick: () => rgEditStart(b.g) }, t("Zmień"))))));
  return h("div", { class: "rdt-box" },
    h("div", { class: "rdt-wrap" },
      h("table", { class: "rdt" },
        h("caption", { class: "sr" }, t("Połączone czytniki")),
        h("thead", {}, h("tr", {},
          h("th", { scope: "col", class: "c-nm" }, t("Czytnik")), h("th", { scope: "col", class: "c-st" }, t("Stan")),
          h("th", { scope: "col", class: "c-ko" }, "koligilo"), h("th", { scope: "col", class: "c-sc" }, t("Dostaje")),
          h("th", { scope: "col", class: "c-act" }, h("span", { class: "sr" }, t("Operacje")))),
        ),
        blocks.map(b => [head(b), b.devs.map(deviceRows)]))),
    h("button", { type: "button", class: "addtile", id: "b-add-reader", onclick: openAddReader }, t("＋ Dodaj czytnik")));
}

function deviceMenu(d) {
  const open = S.devMenu === d.id, gs = rgGroups(), cur = gs.find(g => g.id === d.reader_group);
  const item = (mode, label, cls) => h("button", {
    type: "button", role: "menuitem", class: cls || "", id: `f-dev-${d.id}-${mode}`,
    "aria-label": `${label} ${d.name}`, onclick: () => devEditStart(d, mode),
  }, label);
  const assign = (id, label, aria) => h("button", { type: "button", role: "menuitem", id: `f-dev-${d.id}-grp-${id || "none"}`, "aria-label": aria,
    onclick: async () => { S.devMenu = null; await rgAssign(d, id); document.getElementById(`f-dev-${d.id}-menu`)?.focus(); } }, label);
  return h("div", { class: "dmenu" },
    h("button", {
      type: "button", class: "grp-more", id: `f-dev-${d.id}-menu`, "aria-haspopup": "menu", "aria-expanded": String(open),
      "aria-label": t("Operacje na urządzeniu %1", d.name), title: t("Operacje na urządzeniu"),
      onclick: ev => { ev.stopPropagation(); devMenuToggle(d); },
    }, "⋯"),
    open && h("div", { class: "cmenu", role: "menu", "aria-label": t("Operacje na urządzeniu %1", d.name), onkeydown: devMenuKey },
      item("rename", t("Zmień nazwę")),
      gs.filter(g => g !== cur).map(g => assign(g.id, t("Przenieś do grupy „%1”", g.name), t("Przenieś „%1” do grupy „%2”", d.name, g.name))),
      cur && assign("", t("Usuń z grupy „%1”", cur.name), t("Usuń „%1” z grupy „%2”", d.name, cur.name)),
      item("forget", t("Zapomnij"), "danger")));
}

// One reader = one <tbody>: a row with facts and (when expanded) a row with details.
// "uwaga" (attention) = anything that needs a look: silence or a held sync, an older koligilo version, a problematic address,
// an unloaded plugin directory. A new reader without a sync (TASK-78) has a dashed background and is expanded by default.
function deviceRows(d) {
  const E = S.devEdit && S.devEdit.id === d.id ? S.devEdit : null, did = "dd-" + d.id;
  const hs = syncHealth(d), fresh = hs.k === "na" && Date.now() - new Date(d.paired_at) < FRESH_DAYS * 86400000;
  const old = devOlder(d), aw = addrWarning(d, hs), cur = S.state.server_plugin_version;
  const attn = hs.k === "stop" || hs.k === "warn" || old || !!aw || !!d.plugin_root_unloaded;
  const open = !!E || (S.devOpen[d.id] ?? fresh);
  // we omit the model when it repeats the name ("Steam Deck" next to "Linux · Steam Deck")
  const model = d.model && d.model !== d.name ? d.model : null, plat = platformName(d.platform);
  const meta = [plat && !(model || d.name || "").toLowerCase().startsWith(plat.toLowerCase()) ? plat : null, model, "KOReader " + (d.ko_version || "?")].filter(Boolean).join(" · ");
  const name = d.name || d.model;
  const tog = () => { S.devOpen[d.id] = !open; if (!S.devOpen[d.id]) { if (S.devEdit?.id === d.id) S.devEdit = null; } render(); document.getElementById("dt-" + d.id)?.focus(); };
  const ver = d.plugin_version
    ? [h("span", { class: "nw" }, d.plugin_version), old && h("span", { class: "badge warn", title: t("starsza wersja, na serwerze %1", cur) }, t("starsza")),
      d.update_channel === "beta" && h("span", { class: "badge key", title: t("Ten czytnik wybrał kanał beta (menu koligilo na czytniku).") }, t("beta"))]
    : h("span", { class: "muted", title: t("koligilo: nieznana wersja (stara wtyczka)") }, t("nieznana"));
  return h("tbody", { class: "rdt-dev" + (open ? " open" : "") },
    h("tr", { class: "rdt-r" + (fresh ? " fresh" : "") + (attn ? " attn" : "") },
      h("th", { scope: "row", class: "c-nm" },
        h("div", { class: "nmw" },
          h("button", { type: "button", class: "rdt-tog", id: "dt-" + d.id, "aria-expanded": String(open), "aria-controls": open ? did : null,
            "aria-label": t("Szczegóły czytnika %1", name), onclick: tog }, open ? "▾" : "▸"),
          h("div", { class: "nm" },
            h("div", { class: "nm1" }, h("b", { title: name }, name),
              attn && h("span", { class: "badge warn uw", title: t("Ten czytnik wymaga uwagi. Rozwiń wiersz (▸), żeby zobaczyć szczegóły.") }, t("uwaga"))),
            h("span", { class: "small muted sub", title: meta }, meta)))),
      h("td", { class: "c-st", "data-l": t("Stan") },
        fresh ? [h("span", { class: "badge fresh-b", title: hs.title }, "○ ", t("nowy")), " ", h("span", { class: "small" }, t("czeka na synchronizację"))] : healthCell(d),
        aw && h("div", { class: "small warnline" }, "⚠ ", aw.short)),
      h("td", { class: "c-ko", "data-l": "koligilo" }, ver),
      h("td", { class: "c-sc small", "data-l": t("Dostaje"), title: t("Grupy ustawień włączone na tym czytniku i wtyczki, które mu przypisano. Zmienisz to w „Co synchronizować” i „Wtyczki”.") }, deviceScopeShort(d)),
      h("td", { class: "c-act" }, deviceMenu(d))),
    open && h("tr", { class: "rdt-d", id: did },
      h("td", { colspan: "5" },
        h("div", { class: "rdt-dd" },
          fresh && h("div", { class: "dfresh" }, h("button", { type: "button", class: "linkbtn", onclick: () => showTab("grupy") }, t("Wybierz, co synchronizować ›"))),
          hs.k === "stop" && h("div", { class: "warn-note small", role: "note" }, "⚠ ", hs.title),
          d.plugin_root_unloaded && h("div", { class: "warn-note small", role: "note" }, "⚠ ", rootUnloadedTitle(d)),
          old && h("div", { class: "small" }, "↻ ", t("starsza wersja, na serwerze %1", cur), ": ", updateHint(d)),
          d.update_channel === "beta" && h("div", { class: "small muted" }, t("Kanał beta: ten czytnik sam go wybrał. Zmienisz to w menu koligilo na czytniku.")),
          readerAddrNote(d, hs),
          h("div", { class: "muted small" }, deviceScope(d)),
          deviceReaderGroup(d),
          firewallHint(d, hs),
          E && deviceEditBar(d)))));
}

// The address the reader uses to reach the server (seen_host from the server). An old Tailscale address (100.x) saved
// on a reader without Tailscale is the most common cause of "Sync failed: timeout", so we show it plainly.
const TS_RE = /^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\./;
function addrWarning(d, hs) {
  const host = d.seen_host;
  if (!host) return null;
  const ip = host.replace(/:\d+$/, "");
  const L = S.mode === "desktop" && S.local && S.local.mode === "local" ? S.local : null;
  const cur = L && L.public_url ? L.public_url.replace(/^https?:\/\//, "") : "";
  const never = hs.k === "na";
  if (TS_RE.test(ip)) {
    return { short: t("adres Tailscale"), long: t("To adres Tailscale. Czytnik bez Tailscale tam nie dotrze („Sync failed: timeout”). Sparuj go od nowa (ta wersja podaje adres z sieci lokalnej) albo wpisz właściwy adres w „Adres dla czytników”.") };
  }
  if (never && cur && cur !== host) {
    return { short: t("inny adres komputera"), long: t("Komputer podaje teraz inny adres (%1). Jeśli synchronizacja się nie udaje, sparuj czytnik od nowa.", cur) };
  }
  return null;
}
function readerAddrNote(d, hs) {
  const host = d.seen_host;
  if (!host) return null;
  const warn = addrWarning(d, hs);
  return h("div", { class: "small " + (warn ? "" : "muted"), title: t("Adres serwera, pod którym ten czytnik ostatnio dotarł do komputera albo który dostał przy parowaniu.") },
    t("Łączy się pod adresem "), h("code", {}, host),
    warn && h("div", { class: "warn-note", role: "note" }, "⚠ ", warn.long));
}

// Windows: the reader responded via discovery (UDP) but never synced after pairing - usually the firewall
// blocks the sync port (TCP 7210). This is a hint (not certainty), so we show the command, not a verdict.
function firewallHint(d, hs) {
  const L = S.mode === "desktop" ? S.local : null;
  if (!L || L.os !== "windows" || !L.last_discovery || hs.k !== "na") return null;
  if (Date.now() - new Date(d.paired_at) < 90000) return null;
  const cmd = 'netsh advfirewall firewall add rule name="koligilo TCP" dir=in action=allow protocol=TCP localport=7210 profile=any\n'
    + 'netsh advfirewall firewall add rule name="koligilo UDP" dir=in action=allow protocol=UDP localport=47470 profile=any';
  return h("details", { class: "fwhint small" },
    h("summary", {}, t("Czytnik widzi komputer, ale nie synchronizuje się — zapora Windows?")),
    h("p", { class: "muted small" }, t("Wykrywanie działa (UDP), a synchronizacja (TCP 7210) może być blokowana przez Zaporę Windows. Wklej w PowerShellu uruchomionym jako administrator:")),
    h("pre", {}, cmd),
    h("button", { type: "button", onclick: () => { navigator.clipboard?.writeText(cmd); } }, t("Kopiuj")));
}

function deviceEditBar(d) {
  const E = S.devEdit;
  const cancel = h("button", { type: "button", id: "f-devcancel", onclick: devEditCancel }, t("Anuluj"));
  const onkey = ev => { if (ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); devEditCancel(); } };
  if (E.mode === "rename") {
    return h("div", { class: "dedit", onkeydown: onkey },
      h("form", { class: "row", onsubmit: ev => { ev.preventDefault(); devRenameSave(d); } },
        h("label", { for: "f-devname", class: "dlabel" }, t("Nowa nazwa (np. „Kobo w sypialni”)")),
        h("input", { type: "text", id: "f-devname", value: E.name, autocomplete: "off", style: "max-width:300px",
          oninput: ev => { E.name = ev.target.value; } }),
        h("button", { type: "submit", class: "primary", id: "f-devsave", disabled: E.busy }, E.busy ? t("Zapisuję…") : t("Zapisz")),
        cancel,
        E.error && h("span", { class: "err", role: "alert" }, E.error)));
  }
  return h("div", { class: "dedit", onkeydown: onkey },
    h("div", { class: "row" },
      h("div", { style: "flex:1;min-width:200px" }, h("b", {}, t("Zapomnieć „%1”?", d.name)), " ",
        t("Urządzenie przestanie się synchronizować. Jego ustawienia zostaną takie, jakie są. Żeby je znowu połączyć, trzeba będzie sparować je od nowa.")),
      h("button", { type: "button", class: "danger", id: "f-devforget", disabled: E.busy, onclick: () => devForget(d) }, E.busy ? t("Zapominam…") : t("Zapomnij")),
      cancel,
      E.error && h("span", { class: "err", role: "alert" }, E.error)));
}

function devMenuToggle(d) {
  S.devMenu = S.devMenu === d.id ? null : d.id;
  render();
  if (S.devMenu) document.getElementById(`f-dev-${d.id}-rename`)?.focus();
}
function devMenuKey(ev) {
  const d = { ArrowDown: 1, ArrowUp: -1 }[ev.key];
  if (d == null) return;
  ev.preventDefault();
  const items = [...ev.currentTarget.querySelectorAll("button")], i = items.indexOf(document.activeElement);
  items[(i + d + items.length) % items.length].focus();
}
document.addEventListener("click", ev => {
  if (S.devMenu && !ev.target.closest(".dmenu")) { S.devMenu = null; if (S.tab === "urzadzenia") render(); }
});
document.addEventListener("keydown", ev => {
  if (ev.key === "Escape" && S.devMenu) {
    const id = `f-dev-${S.devMenu}-menu`;
    S.devMenu = null; render(); document.getElementById(id)?.focus();
  }
});

// Focus: on "forget" it lands on "Anuluj" (not on the irreversible button), on rename in the field.
function devEditStart(d, mode) {
  S.devMenu = null; S.devOpen[d.id] = true;
  S.devEdit = { id: d.id, mode, name: d.name, busy: false, error: null };
  render();
  const el = document.getElementById(mode === "rename" ? "f-devname" : "f-devcancel");
  el?.focus();
  if (mode === "rename") el?.select();
}

function devEditCancel() {
  const E = S.devEdit;
  S.devEdit = null;
  render();
  if (E) document.getElementById(`f-dev-${E.id}-menu`)?.focus(); // return to the "⋯" the bar was opened from
}

function serverURL() {
  if (S.mode !== "desktop") return S.state?.public_url || location.origin;
  // "Mój serwer": the address the server sees itself under (public_url), not the panel's address (TASK-84)
  return S.local?.mode === "local" ? (S.local.public_url || "") : (S.state?.public_url || S.local?.server || "");
}

async function devRenameSave(d) {
  const E = S.devEdit, name = E.name.trim();
  if (!name) { E.error = t("Nazwa nie może być pusta."); return render(); }
  if (name === d.name) return devEditCancel();
  E.busy = true; E.error = null; render();
  try { await api("POST", `/api/admin/devices/${d.id}/rename`, { name }); S.devEdit = null; }
  catch (e) { E.busy = false; E.error = e.message; }
  refresh();
}

async function devForget(d) {
  const E = S.devEdit;
  E.busy = true; E.error = null; render();
  try { await api("DELETE", `/api/admin/devices/${d.id}`); S.devEdit = null; }
  catch (e) { E.busy = false; E.error = e.message; }
  refresh();
}

// ------------------------------------------------ tab: groups (TASK-30)
//
// Table of groups x devices with collapsible sections (categories from catalog.go; a collapsed section shows "k/n"
// enabled), a row collapsed to name and markers (description and warning on click), an "na 2 z 3" (on 2 of 3) counter,
// an "Wszystkie" (all) column and a "⋯" menu in the column header ("Ustaw jak…", "Przywróć domyślne"). Every change
// ends with a bar with "Cofnij" (S.grp.snack). Below 760 px cards of groups replace the table (CSS only).
// Changes to several cells are consecutive requests (not atomic), so "Cofnij" restores the previous values.

let grpSnackTimer = null;

function grpCount(g, devices) {
  return { n: devices.filter(d => d.groups[g.id]).length, t: devices.length };
}

function grpChip(g, devices) {
  const { n, t: tot } = grpCount(g, devices);
  if (n === 0) return h("span", { class: "cn zero" }, t("wyłączona wszędzie"));
  if (n === 1 && tot > 1) return h("span", { class: "cn one" }, t("tylko 1 z %1, nic się nie dzieli", tot));
  return h("span", { class: "cn" }, t("na %1 z %2", n, tot));
}

// Group row badges are small marks with a tooltip and a description for the screen reader ("Co synchronizować" UX):
// 🔑 = passwords or tokens, ⚠ = a warning from the catalog (its text is in the tooltip and in the expanded row).
function grpMarks(g) {
  return [
    g.secret && h("span", { class: "gm gm-key", role: "img", title: t("Zawiera hasła lub tokeny"), "aria-label": t("Zawiera hasła lub tokeny") }, "🔑"),
    g.warning && h("span", { class: "gm gm-warn", role: "img", title: g.warning, "aria-label": t("Uwaga: %1", g.warning) }, "⚠"),
  ];
}

function grpDetail(g) {
  return [h("div", { class: "gdesc" }, g.description), g.warning && h("div", { class: "gwarn" }, "⚠ ", g.warning)];
}

// TASK-51: an account group is enabled on a reader, but nothing is entered in "Konta" - the reader will get nothing.
function grpAccHint(g, devices) {
  const a = ACCOUNTS.find(x => x.group === g.id);
  if (!a || !S.acc || accInfo(a.id).conf) return null;
  const on = devices.filter(d => d.groups[g.id]).map(d => d.name);
  if (!on.length) return null;
  return h("div", { class: "gacc small", role: "note" },
    h("span", {}, t("⚠ Grupa włączona, ale konto nie jest skonfigurowane")), h("span", { class: "muted" }, ` (${on.join(", ")})`), " ",
    h("button", { type: "button", class: "linkbtn", onclick: () => { S.accOpen = a.id; showTab("konta"); } }, t("Przejdź do Kont")));
}

// Table columns: readers from a reader group (reader_group, TASK-90) collapse into ONE group column, readers without a group
// stay as separate columns ("Co synchronizować" UX). The group column's switch acts on all its readers.
function grpCols(devices) {
  const gs = rgGroups(), known = new Set(gs.map(g => g.id)), cols = [];
  for (const g of gs) {
    const devs = devices.filter(d => d.reader_group === g.id);
    if (devs.length) cols.push({ key: "rg:" + g.id, group: true, name: g.name, devs });
  }
  for (const d of devices) if (!known.has(d.reader_group)) cols.push({ key: "d:" + d.id, group: false, name: d.name, devs: [d] });
  return cols;
}
// state of a settings group in the column: enabled on all readers of the column / on none / on some
function grpColState(col, gid) {
  const n = col.devs.filter(d => d.groups[gid]).length;
  return n === 0 ? "off" : n === col.devs.length ? "on" : "part";
}
const nReaders = n => `${n} ${tp(n, "czytnik", "czytniki", "czytników")}`;

function grpNameCell(g, devices) {
  const open = !!S.grp.rows[g.id], id = "grp-row-" + g.id;
  return h("th", { scope: "row", class: "gn" },
    h("div", { class: "gname" },
      h("button", {
        type: "button", class: "grp-tog", id, title: g.name, "aria-expanded": String(open), "aria-controls": open ? id + "-more" : null,
        onclick: () => { S.grp.rows[g.id] = !open; render(); },
      }, h("span", { class: "car", "aria-hidden": "true" }, open ? "▾" : "▸"), h("span", { class: "gnm" }, g.name)),
      h("span", { class: "gms" }, grpMarks(g))));
}
// row with description and warning under the group: a band across the full width of the view (stuck to the left while scrolling)
function grpDetailRow(g, devices, span, alt) {
  const open = !!S.grp.rows[g.id], acc = grpAccHint(g, devices);
  if (!open && !acc) return null;
  return h("tr", { class: "gdet" + (alt ? " alt" : "") },
    h("td", { colspan: String(span) }, h("div", { class: "gdwrap", id: open ? "grp-row-" + g.id + "-more" : null }, acc, open && grpDetail(g))));
}

// Column switch: plain for a reader, three-state for a reader group (all / some / none); a tap sets all.
function grpSwitch(g, col, ro) {
  const st = grpColState(col, g.id);
  const input = h("input", {
    type: "checkbox", checked: st === "on", disabled: S.grp.busy || ro,
    "aria-label": col.group ? t("%1 na %2 (%3)", g.name, col.name, nReaders(col.devs.length)) : t("%1 na %2", g.name, col.name),
    onchange: ev => grpToggleCol(g, col, ev.target.checked),
  });
  input.indeterminate = st === "part";
  return h("label", { class: "switch" + (st === "part" ? " part" : ""), title: `${g.name} — ${col.name}` }, input, h("span", {}));
}

// "Wszystkie" column: three states (everywhere / partly / nowhere). A click sets everywhere or nowhere.
// Under the switch a "5/5" counter (how many readers have the group); "1 z N" and "0" have a tooltip like the former marker.
function grpAllSwitch(g, devices, ro) {
  const { n, t: tot } = grpCount(g, devices);
  const input = h("input", {
    type: "checkbox", checked: tot > 0 && n === tot, disabled: S.grp.busy || ro,
    "aria-label": t("%1 na wszystkich urządzeniach", g.name),
    onchange: ev => {
      const on = ev.target.checked;
      grpApply(devices.filter(d => !!d.groups[g.id] !== on).map(d => grpChange(g, d, on)),
        on ? t("Włączono „%1” na wszystkich urządzeniach.", g.name) : t("Wyłączono „%1” na wszystkich urządzeniach.", g.name));
    },
  });
  input.indeterminate = n > 0 && n < tot;
  const note = n === 0 ? t("wyłączona wszędzie") : n === 1 && tot > 1 ? t("tylko 1 z %1, nic się nie dzieli", tot) : t("na %1 z %2", n, tot);
  return h("div", { class: "allc" },
    h("label", { class: "switch" + (input.indeterminate ? " part" : ""), title: t("Wszystkie urządzenia") }, input, h("span", {})),
    h("span", { class: "cn" + (n === 0 ? " zero" : n === 1 && tot > 1 ? " one" : ""), title: note, "aria-label": note }, `${n}/${tot}`));
}

// Category row: a three-state switch for the whole category (everywhere / some / nowhere) - several requests like "Wszystkie" in a group,
// with a "Cofnij" bar. Enabling a category with key-bearing groups needs confirmation (the same credentials reach the readers).
function grpCatState(c, devices) {
  let on = 0; const all = c.groups.length * devices.length;
  for (const g of c.groups) for (const d of devices) if (d.groups[g.id]) on++;
  return on === 0 ? "off" : on === all ? "on" : "part";
}
function grpCatSwitch(c, devices, ro) {
  const st = grpCatState(c, devices);
  const input = h("input", {
    type: "checkbox", checked: st === "on", disabled: S.grp.busy || ro,
    "aria-label": t("Cała kategoria „%1” na wszystkich urządzeniach", c.name),
    onchange: async ev => {
      const on = ev.target.checked, el = ev.target;
      const ch = [];
      for (const g of c.groups) for (const d of devices) if (!!d.groups[g.id] !== on) ch.push(grpChange(g, d, on));
      const secrets = on ? [...new Set(ch.filter(x => (S.state.catalog.find(g => g.id === x.group) || {}).secret).map(x => x.groupName))] : [];
      if (secrets.length && !await askConfirm(t("Włączyć całą kategorię „%1” na wszystkich urządzeniach?\n\nZawiera grupy z hasłami lub tokenami (%2) — trafią na wszystkie czytniki.", c.name, secrets.join(", ")), t("Włącz kategorię"))) { el.checked = !on; return render(); }
      grpApply(ch, on ? t("Włączono kategorię „%1” na wszystkich urządzeniach.", c.name) : t("Wyłączono kategorię „%1” na wszystkich urządzeniach.", c.name));
    },
  });
  input.indeterminate = st === "part";
  return h("label", { class: "switch" + (st === "part" ? " part" : ""), title: t("Cała kategoria") }, input, h("span", {}));
}

function grpChange(g, d, on) {
  return { dev: d.id, devName: d.name, group: g.id, groupName: g.name, on, was: !on };
}

function grpToggleCol(g, col, on) {
  grpApply(col.devs.filter(d => !!d.groups[g.id] !== on).map(d => grpChange(g, d, on)), on
    ? t("Włączono „%1” na %2. Przyjmie wersję wspólną przy najbliższej synchronizacji.", g.name, col.name)
    : t("Wyłączono „%1” na %2. Ustawienia z tej grupy zostają na urządzeniu, ale przestają się synchronizować.", g.name, col.name));
}

// Performs the changes one by one; on success it shows a bar with "Cofnij" (the reversed changes). undo=true: no bar.
async function grpApply(changes, text, undo) {
  clearTimeout(grpSnackTimer);
  if (!changes.length) {
    S.grp.snack = { text: t("Bez zmian — wszystko już jest tak ustawione.") };
    return grpSnackShow();
  }
  S.grp.busy = true; S.grp.snack = null; render();
  try {
    for (const c of changes) await api("POST", `/api/admin/devices/${c.dev}/groups`, { group: c.group, on: c.on });
    S.grp.snack = undo ? { text: t("Cofnięto.") } : { text, undo: changes.map(c => ({ ...c, on: c.was, was: c.on })) };
  } catch (e) {
    S.error = e.message;
  }
  S.grp.busy = false;
  grpSnackShow();
  refresh();
}

function grpSnackShow() {
  clearTimeout(grpSnackTimer);
  grpSnackTimer = setTimeout(() => { S.grp.snack = null; if (S.tab === "grupy") render(); }, 12000);
  if (S.tab === "grupy") render();
}

function grpSnack() {
  const sn = S.grp.snack;
  if (!sn) return null;
  return h("div", { class: "snack", role: "status", "aria-live": "polite" },
    h("span", { class: "grow" }, sn.text),
    sn.undo && h("button", { type: "button", id: "grp-undo", onclick: () => grpApply(sn.undo, "", true) }, t("Cofnij")),
    h("button", { type: "button", class: "snack-x", "aria-label": t("Zamknij"), onclick: () => { S.grp.snack = null; render(); } }, "×"));
}

// "⋯" menu in the column header: copies the layout from another column (a reader or a reader group; its first reader is the model)
// or restores the catalog group defaults. In a reader group column it acts on all its readers.
function grpMenu(col, cols, catalog) {
  const open = S.grp.menu === col.key, id = "grp-more-" + col.key;
  const items = [];
  const others = cols.filter(x => x.key !== col.key);
  const changes = pick => col.devs.flatMap(d => catalog.filter(g => !!d.groups[g.id] !== !!pick(g)).map(g => grpChange(g, d, !!pick(g))));
  if (others.length) {
    items.push(h("span", { class: "cmenu-h" }, t("Ustaw jak…")));
    for (const o of others) items.push(h("button", {
      type: "button", role: "menuitem", class: "s",
      onclick: () => {
        S.grp.menu = null;
        const ch = changes(g => o.devs[0].groups[g.id]);
        grpApply(ch, t("Ustawiono „%1” jak „%2”: %3 %4.", col.name, o.name, ch.length, tp(ch.length, "zmiana", "zmiany", "zmian")));
      },
    }, o.name));
  }
  items.push(h("button", {
    type: "button", role: "menuitem",
    onclick: () => {
      S.grp.menu = null;
      const ch = changes(g => g.default);
      grpApply(ch, t("Przywrócono domyślne grupy na „%1”: %2 %3.", col.name, ch.length, tp(ch.length, "zmiana", "zmiany", "zmian")));
    },
  }, t("Przywróć domyślne")));
  return [
    h("button", {
      type: "button", class: "grp-more", id, "aria-haspopup": "menu", "aria-expanded": String(open),
      "aria-label": t("Operacje na urządzeniu %1", col.name), title: t("Operacje na urządzeniu"),
      onclick: ev => { ev.stopPropagation(); S.grp.menu = open ? null : col.key; render(); },
    }, "⋯"),
    open && h("div", { class: "cmenu", role: "menu", "aria-label": t("Operacje na urządzeniu %1", col.name) }, items),
  ];
}
document.addEventListener("click", ev => {
  if (S.grp.menu && !ev.target.closest(".cmenu")) { S.grp.menu = null; if (S.tab === "grupy") render(); }
});
document.addEventListener("click", ev => {
  if (S.accMenu && !ev.target.closest(".cmenu")) { S.accMenu = null; if (S.tab === "konta") render(); }
});
document.addEventListener("keydown", ev => {
  if (ev.key === "Escape" && S.grp.menu) {
    const id = "grp-more-" + S.grp.menu; // S.grp.menu is the column key: "d:<reader>" or "rg:<reader group>"
    S.grp.menu = null; render(); document.getElementById(id)?.focus();
  }
});

function grpSections(catalog) {
  const cats = (S.state.categories || []).map(c => ({ ...c, groups: catalog.filter(g => g.category === c.id) }))
    .filter(c => c.groups.length);
  const known = new Set(cats.flatMap(c => c.groups.map(g => g.id)));
  const rest = catalog.filter(g => !known.has(g.id));
  if (rest.length) cats.push({ id: "_inne", name: t("Inne"), groups: rest });
  return cats;
}

// Explanations stand under the table ("Co synchronizować" UX): one card in two columns - how sync works
// and what stays on the device (the whole list, no collapsing).
function grpExplain(never) {
  return h("section", { class: "card grp-expl", "aria-label": t("Jak działa synchronizacja") },
    h("div", {},
      h("h3", {}, t("Jak działa synchronizacja")),
      h("p", {}, t("Włączona grupa działa w obie strony: urządzenie wysyła swoje zmiany i przyjmuje cudze.")),
      h("p", { class: "muted small" }, t("Gdy włączasz grupę na urządzeniu, które już ma swoje wartości, przy najbliższej synchronizacji przyjmie wersję wspólną. Jeśli dwa urządzenia zmienią to samo ustawienie w międzyczasie, wygrywa zmiana, która pierwsza dotrze na serwer."))),
    h("div", {},
      h("h3", {}, t("%1 %2 na każdym urządzeniu osobno", never.length, tp(never.length, "ustawienie zostaje", "ustawienia zostają", "ustawień zostaje"))),
      h("p", { class: "muted small" }, t("Tych ustawień koligilo nigdy nie przenosi, nawet gdyby ktoś próbował:")),
      h("ul", {}, never.map(n => h("li", {}, h("b", {}, n.name), ": ", n.reason)))));
}

function groupsTab() {
  const { catalog, devices, never } = S.state;
  const nGroups = n => `${n} ${tp(n, "grupa", "grupy", "grup")}`;
  const sections = grpSections(catalog);
  if (devices.length === 0) {
    // empty state: a table skeleton with one "Nowy czytnik" (new reader) column (catalog defaults, read-only)
    const proto = { id: "_new", name: t("Nowy czytnik"), groups: Object.fromEntries(catalog.map(g => [g.id, !!g.default])) };
    const cols = [{ key: "new", group: false, name: proto.name, devs: [proto] }];
    return h("section", { class: "grp" },
      h("section", { class: "card grp-empty" },
        h("p", {}, t("Na razie nie ma połączonych urządzeń. Poniżej tak będzie wyglądała tabela po sparowaniu pierwszego czytnika — kolumna pokazuje ustawienia domyślne, które dostanie nowy czytnik.")),
        h("button", { type: "button", class: "primary", id: "b-add-reader", onclick: () => showTab("urzadzenia") }, t("Dodaj czytnik"))),
      groupMatrix(catalog, [proto], sections, nGroups, cols, true), groupCards(cols, sections, nGroups, [proto], true),
      grpExplain(never));
  }
  const cols = grpCols(devices);
  return h("section", { class: "grp" },
    groupMatrix(catalog, devices, sections, nGroups, cols, false), groupCards(cols, sections, nGroups, devices, false),
    grpExplain(never),
    grpSnack());
}

// Table ("Co synchronizować" UX): a 280 px name column stuck to the left, 112 px columns scrolling horizontally (a shadow
// on the edge says there is more), dense one-line rows with stripes on every other row. Scrolling is in a frame of limited
// height so that the column header stays in view when scrolling down.
function groupMatrix(catalog, devices, sections, nGroups, cols, ro) {
  const hasRg = rgGroups().length > 0;
  const head = h("thead", {}, h("tr", {},
    h("th", { scope: "col", class: "gn" }, t("Ustawienia")),
    h("th", { scope: "col", class: "hc" }, t("Wszystkie")),
    cols.map(col => h("th", { scope: "col", class: "hc" + (col.group ? " hg" : ""), title: col.group ? col.devs.map(d => d.name).join(", ") : col.name },
      h("span", { class: "hcname" }, col.name),
      h("div", { class: "hcn" },
        col.group ? h("span", { class: "hcl" }, nReaders(col.devs.length)) : h("span", { class: "hcl" }, hasRg ? t("bez grupy") : ""),
        !ro && grpMenu(col, cols, catalog))))));
  const span = cols.length + 2;
  let band = 0;
  const body = h("tbody", {}, sections.map(c => {
    const open = !!S.grp.cats[c.id], id = "grp-cat-" + c.id;
    return [
      h("tr", { class: "sh" },
        h("th", { scope: "rowgroup", class: "gn" },
          h("button", {
            type: "button", class: "grp-tog", id,  "aria-expanded": String(open),
            onclick: () => { S.grp.cats[c.id] = !open; render(); },
          }, h("span", { class: "car", "aria-hidden": "true" }, open ? "▾" : "▸"), c.name),
          h("span", { class: "muted small" }, " · ", nGroups(c.groups.length))),
        h("td", { class: "cell" }, grpCatSwitch(c, devices, ro)),
        cols.map(col => {
          const k = c.groups.filter(g => grpColState(col, g.id) === "on").length, n = c.groups.length;
          const part = c.groups.some(g => grpColState(col, g.id) === "part");
          return h("td", { class: "cell small frac" + (k < n ? " inc" : "") + (k === 0 && !part ? " zero" : ""),
            "aria-label": t("%1 na %2: włączone %3 z %4", c.name, col.name, k, n) }, h("span", {}, `${k}/${n}`));
        })),
      open && c.groups.map(g => {
        const alt = band++ % 2 === 1;
        return [
          h("tr", { class: "gr" + (alt ? " alt" : "") },
            grpNameCell(g, devices),
            h("td", { class: "cell" }, grpAllSwitch(g, devices, ro)),
            cols.map(col => h("td", { class: "cell" }, grpSwitch(g, col, ro)))),
          grpDetailRow(g, devices, span, alt),
        ];
      }),
    ];
  }));
  const colgroup = h("colgroup", {}, h("col", { style: "width:280px" }), h("col", { style: "width:112px" }), cols.map(() => h("col", { style: "width:112px" })));
  return h("div", { class: "card grp-wrap grp-table" },
    h("div", { class: "grp-sc" },
      h("div", { class: "grp-scroll", tabindex: "-1" },
        h("table", { class: "matrix grp-matrix", style: `width:${280 + 112 * (cols.length + 1)}px`, "aria-label": t("Co synchronizować") }, colgroup, head, body))));
}
// shadow on the scroll frame edges: left when scrolled, right when there is still something to the right
function grpShadows(el) {
  const sc = el.parentElement;
  sc.classList.toggle("gs-l", el.scrollLeft > 1);
  sc.classList.toggle("gs-r", el.scrollLeft + el.clientWidth < el.scrollWidth - 1);
}
document.addEventListener("scroll", ev => { if (ev.target.classList && ev.target.classList.contains("grp-scroll")) grpShadows(ev.target); }, true);

// Narrow window: each group is a card; under the name a row of reader chips - "✓ Kobo" (enabled), "◐" (some readers of the group), just the label
// (disabled); a tap toggles. The state is carried by the mark and fill, not colour alone. Readers from a reader group are one group chip.
// The description and warning expand as in the table (the same S.grp.rows state), because 23 expanded descriptions took several thousand pixels on a phone (TASK-73).
function groupCards(cols, sections, nGroups, devices, ro) {
  return h("div", { class: "grp-cards" }, sections.map(c => [
    h("div", { class: "sech" }, c.name, h("span", { class: "muted small" }, " · ", nGroups(c.groups.length))),
    c.groups.map(g => { const open = !!S.grp.rows[g.id], id = "grp-card-" + g.id; return h("div", { class: "gcard" },
      h("div", { class: "gname" },
        h("button", {
          type: "button", class: "grp-tog", id, "aria-expanded": String(open), "aria-controls": open ? id + "-more" : null,
          onclick: () => { S.grp.rows[g.id] = !open; render(); },
        }, h("span", { class: "car", "aria-hidden": "true" }, open ? "▾" : "▸"), g.name),
        grpMarks(g), grpChip(g, devices)),
      grpAccHint(g, devices),
      open && h("div", { id: id + "-more" }, grpDetail(g)),
      h("div", { class: "toks", role: "group", "aria-label": t("Czytniki dla grupy „%1”", g.name) }, cols.map(col => {
        const st = grpColState(col, g.id), label = col.group ? `${col.name} (${col.devs.length})` : col.name;
        return h("button", {
          type: "button", role: "switch", class: "gtok " + st, "aria-checked": st === "part" ? "mixed" : String(st === "on"), disabled: S.grp.busy || ro,
          title: `${g.name} — ${col.name}`, onclick: () => grpToggleCol(g, col, st !== "on"),
        }, h("span", { class: "gtm", "aria-hidden": "true" }, st === "on" ? "✓" : st === "part" ? "◐" : ""), label);
      }))); }),
  ]));
}

// ------------------------------------------------ tab: accounts (TASK-31)
//
// One list of rows instead of five open forms: ● name, a "kto
// dostaje" (who gets it) badge, a summary; the whole header expands the row (TASK-74). One row is open at a time (S.accOpen);
// form drafts live in S.dr, so neither collapsing the row nor a refresh deletes them.
// This tab does not refresh in the background (see setInterval at the end of the file).

// State labels and catalog groups from which rows compute "who gets it" (devices[].groups).
const ACCOUNTS = [
  // why: one "what for" sentence in the collapsed row when there is no account yet (TASK-73; previously every empty
  // row repeated "nie skonfigurowane" (not configured), which the view caption already says once)
  { id: "kosync", name: t("Postęp czytania (kosync)"), short: "kosync", group: "konto_kosync",
    why: t("Każdy czytnik otworzy książkę w miejscu, w którym przerwano lekturę na innym."),
    desc: t("Dzięki temu każdy czytnik otworzy książkę na stronie, na której przerwano lekturę na innym. Konto zakładasz raz — np. w KOReaderze: Narzędzia → Synchronizacja postępu → Zarejestruj.") },
  { id: "wallabag", name: "Wallabag", short: "Wallabag", group: "konto_wallabag",
    why: t("Artykuły odłożone do przeczytania później, na każdym czytniku."),
    desc: t("Client ID i secret założysz w Wallabagu: Zarządzanie klientami API → Utwórz nowego klienta. Folder pobierania artykułów zostaje osobny na każdym czytniku.") },
  { id: "cloud", name: t("Konta w chmurze"), short: t("konta w chmurze"), plural: true, group: "konta_chmura",
    why: t("Dropbox, WebDAV albo FTP, z których czytniki pobierają książki."),
    desc: t("To samo co Menu → Chmura w KOReaderze: miejsca, z których czytnik pobiera książki i w których statystyki oraz słowniczek trzymają wspólną bazę. Na czytnikach pojawią się pod tymi samymi nazwami.") },
  { id: "opds", name: t("Katalogi OPDS"), short: t("katalogi OPDS"), plural: true, group: "konto_opds",
    why: t("Biblioteki książek (np. Calibre, Project Gutenberg) dostępne z każdego czytnika."),
    desc: t("To ten sam spis co Menu → OPDS w KOReaderze: katalogi książek (np. Calibre, Project Gutenberg), z których czytnik pobiera pliki. Czytniki dostaną ich nazwy, adresy i loginy z hasłami. Pobrane pliki, kolejka synchronizacji i lokalne foldery zostają na każdym urządzeniu osobno.") },
  { id: "targets", name: t("Statystyki i słowniczek"), short: t("statystyki i słowniczek"), plural: true, group: "konto_statystyki",
    desc: t("Statystyki czytania i słowniczek (w KOReaderze: Kreator słownictwa) mogą być wspólne dla wszystkich czytników. Tu wybierasz, na którym koncie w chmurze leży ich wspólna baza; scalanie robi KOReader, kiedy każesz mu to zrobić na czytniku.") },
  { id: "rosetta", name: t("Klucze API do tłumaczenia (Rosetta)"), short: "Rosetta", group: "rosetta_klucze",
    why: t("Potrzebne tylko do tłumaczenia modelem AI; Google Translate działa bez klucza."),
    desc: t("Rosetta tłumaczy strony na żywo. Google Translate działa bez żadnych kluczy; dostęp do modelu AI jest potrzebny tylko wtedy, gdy wybierzesz w ustawieniach wtyczki tłumaczenie „Model AI” (albo „Gotowy przekład” z modelem na brakujące akapity). Klucz to sekret — włączaj tę grupę tylko między urządzeniami, którym ufasz.") },
];

function hostOf(url) {
  try { const u = new URL(url); return u.host + (u.pathname !== "/" ? u.pathname.replace(/\/$/, "") : ""); } catch { return url || ""; }
}

// Service state from S.acc: {conf, sum, warn}. "warn" is a state needing attention (Dropbox short-lived token).
function accInfo(id) {
  const a = S.acc || {}, why = (ACCOUNTS.find(x => x.id === id) || {}).why;
  const cloud = a.cloud || [];
  if (id === "kosync") {
    const k = a.kosync;
    return k ? { conf: true, sum: [k.username, k.server ? hostOf(k.server) : t("serwer KOReadera")].filter(Boolean).join(" · ") }
      : { conf: false, sum: why };
  }
  if (id === "wallabag") {
    const w = a.wallabag;
    return w ? { conf: true, sum: [w.username, hostOf(w.server_url)].filter(Boolean).join(" · ") }
      : { conf: false, sum: why };
  }
  if (id === "cloud") {
    if (!cloud.length) return { conf: false, sum: a.cloud_error || why };
    const broken = cloud.some(c => c.broken);
    return { conf: true, warn: broken,
      sum: cloud.map(c => { const ct = CLOUD_TYPES[c.type] || c.type; return ct === c.name ? c.name : `${c.name} (${ct})`; }).join(" · ")
        + (broken ? t(" · ⚠ wymaga ponownego połączenia") : "") };
  }
  if (id === "opds") {
    const l = a.opds || [];
    return l.length ? { conf: true, sum: l.map(o => o.title).join(" · ") }
      : { conf: false, sum: a.opds_error || why };
  }
  if (id === "targets") {
    const tg = a.targets || {};
    const parts = TARGETS.map(([which]) => tg[which]
      ? `${TARGET_SHORT[which]} → ${tg[which].name}, ${tg[which].folder || "/"}` : null);
    const on = parts.filter(Boolean);
    if (!on.length) return { conf: false, sum: cloud.length ? t("Wspólne statystyki czytania i słowniczek dla wszystkich czytników. Wybierz konto, na którym leży ich baza.") : t("Wspólne statystyki czytania i słowniczek. Najpierw dodaj konto w chmurze.") };
    const off = TARGETS.filter(([which]) => !tg[which]).map(([which]) => TARGET_SHORT[which] + " " + (which === "statystyki" ? t("wyłączone") : t("wyłączony")));
    const broken = TARGETS.some(([which]) => tg[which]?.broken);
    return { conf: true, warn: broken,
      sum: [...on, ...off].join(" · ") + (broken ? t(" · ⚠ wymaga ponownego połączenia") : "") };
  }
  const r = a.rosetta;
  return r ? { conf: true, sum: [r.ai_base_url && hostOf(r.ai_base_url), r.ai_model].filter(Boolean).join(" · ") || t("klucz zapisany") }
    : { conf: false, sum: why };
}

// How many readers get the group: {n, total, on:[names], off:[names]} or null with no readers.
function accReach(group) {
  const devs = S.state.devices || [];
  if (!devs.length) return null;
  const on = devs.filter(d => d.groups && d.groups[group]).map(d => d.name || d.model);
  const off = devs.filter(d => !(d.groups && d.groups[group])).map(d => d.name || d.model);
  return { n: on.length, total: devs.length, on, off };
}

// Service scope only as an exception (TASK-31): when it covers all readers the row stays silent; with partial
// scope "⚠ tylko Kobo, Onyx" (only Kobo, Onyx) stands, with a "zmień" (change) link to "Co synchronizować" (events are clicked, nothing shows on hover).
function reachNote(a, conf) {
  if (!conf) return null;
  const r = accReach(a.group);
  if (!r || r.n === r.total) return null;
  const names = r.on.slice(0, 3).join(", ") + (r.on.length > 3 ? " +" + (r.on.length - 3) : "");
  const title = t("Dostają: %1.", r.on.join(", ") || t("nikt")) + " " + t("Grupa wyłączona na: %1 (zakładka „Co synchronizować”).", r.off.join(", "));
  return h("span", { class: "reachw", title },
    h("span", { class: "reachw-t" }, "⚠ ", r.n === 0 ? t("nikt nie dostaje") : t("tylko %1", names)),
    h("button", { type: "button", class: "linkbtn reachw-ch", onclick: ev => { ev.stopPropagation(); showTab("grupy"); } }, t("zmień")));
}

// Form draft: on the first render filled from the server, then it lives
// in S.dr until saved or cancelled.
function draft(name, init) {
  if (!S.dr[name]) S.dr[name] = init();
  return S.dr[name];
}

function field(d, key, label, o = {}) {
  const id = `f-${o.form || "acc"}-${key}`;
  return h("label", { class: "field hrow" },
    h("span", {}, label),
    h("input", {
      id, type: o.type || "text", value: d[key] ?? "", placeholder: o.placeholder,
      autocomplete: o.type === "password" ? "new-password" : "off", spellcheck: "false",
      oninput: ev => { d[key] = ev.target.value; },
    }),
    o.hint && h("small", {}, o.hint));
}

// Secret field. A saved secret is "•••••••• zapisane [Zmień]" (the server returns only has_*, never the value);
// the input field appears only after "Zmień" (change). An empty field on save still means "no change".
function secretField(d, key, label, o = {}) {
  d._chg = d._chg || {};
  if (!o.saved || d._chg[key]) {
    const id = `f-${o.form || "acc"}-${key}`;
    return h("div", {},
      field(d, key, label, { form: o.form, type: "password", hint: o.hint,
        placeholder: o.saved ? t("wpisz nowe — puste zostawia zapisane") : "" }),
      o.saved && h("button", { type: "button", class: "linkbtn small hindent", onclick: () => {
        d._chg[key] = false; d[key] = ""; render(); } }, t("Anuluj zmianę")));
  }
  return h("div", { class: "field hrow" },
    h("span", {}, label),
    h("div", { class: "secret-saved" },
      h("span", { class: "dots", role: "img", "aria-label": t("zapisane, ukryte") }, "••••••••"),
      h("span", { class: "muted small" }, t("zapisane")),
      h("button", { type: "button", id: `f-${o.form || "acc"}-${key}-chg`, onclick: () => {
        d._chg[key] = true; render();
        document.getElementById(`f-${o.form || "acc"}-${key}`)?.focus();
      } }, t("Zmień"))),
    o.hint && h("small", {}, o.hint));
}

function accMsg(name) {
  const m = S.accMsg[name];
  return m && h("p", { class: m.ok ? "ok" : "err" }, m.text);
}

// Services with one form: after a successful save the dialog closes, and the confirmation stands above the list (S.accDone).
// Cloud accounts and OPDS catalogs are a list of sub-accounts - the dialog stays on the list, the message is under it.
const ACC_SINGLE = ["kosync", "wallabag", "rosetta", "targets"];
function accDone(name, text) {
  const a = ACCOUNTS.find(x => x.id === name);
  S.accMsg[name] = null; S.accOpen = null;
  S.accDone = { text: (a ? a.name : name) + ": " + text };
}

async function accSave(name, method, path, body, after) {
  S.accBusy = name; S.accMsg[name] = null; render();
  try {
    await api(method, path, body);
    delete S.dr[name];
    const saved = t("Zapisane. Czytniki z włączoną grupą dostaną to przy najbliższej synchronizacji.");
    if (ACC_SINGLE.includes(name)) accDone(name, method === "DELETE" ? t("konto usunięte. Czytniki zauważą to przy najbliższej synchronizacji.") : saved);
    else S.accMsg[name] = { ok: true, text: saved };
    if (after) after();
  } catch (e) {
    S.accMsg[name] = { ok: false, text: e.message };
  }
  S.accBusy = null;
  refresh();
}

// "Sprawdź połączenie" (TASK-31): the server logs in to the SAVED account (not to what is in the form),
// so with unsaved changes the message says so. The result never contains passwords.
async function accTest(msgKey, path, label, dirty) {
  S.accTesting = path; S.accMsg[msgKey] = null; render();
  try {
    const r = await api("POST", path);
    let text = (label ? label + ": " : "") + r.message;
    if (dirty) text += t(" Sprawdzono zapisane dane — zmian z formularza jeszcze nie zapisano.");
    S.accMsg[msgKey] = { ok: !!r.ok, text };
  } catch (e) {
    S.accMsg[msgKey] = { ok: false, text: (label ? label + ": " : "") + e.message };
  }
  S.accTesting = null;
  render();
}

function testBtn(msgKey, path, label, dirty, text = t("Sprawdź połączenie")) {
  const busy = S.accTesting === path;
  return h("button", { type: "button", id: "test" + path.replace(/[^a-z0-9]+/gi, "-"), disabled: !!S.accTesting || S.accBusy === msgKey,
    onclick: () => accTest(msgKey, path, label, typeof dirty === "function" ? dirty() : dirty) }, busy ? t("Sprawdzam…") : text);
}

// Save on top, "Usuń konto z czytników" as a link on the right under a rule. Deletion cannot be undone
// (values go out as tombstones, and the browser does not have the secrets), so the confirmation stays.
function accActions(name, o) {
  return h("div", { class: "row endrow" },
    h("button", { class: "primary", type: "submit", disabled: S.accBusy === name }, t("Zapisz")),
    o.cur && o.test && testBtn(name, o.test, "", o.dirty),
    h("span", { class: "grow" }),
    o.cur && h("button", { type: "button", class: "linkbtn danger", onclick: async () => {
      if (await askConfirm(o.confirm, t("Usuń konto"), true)) accSave(name, "DELETE", o.path);
    } }, t("Usuń konto z czytników")));
}

// Service state mark (TASK-31): ✓ configured, ⚠ needs attention, an empty mark (the space stays) for unconfigured.
// The state is carried by shape, not colour, and the screen reader gets a description.
function accMark(info) {
  if (info.warn) return h("span", { class: "amark warn", role: "img", "aria-label": t("wymaga uwagi") }, "⚠");
  if (info.conf) return h("span", { class: "amark ok", role: "img", "aria-label": t("skonfigurowane") }, "✓");
  return h("span", { class: "amark", "aria-hidden": "true" });
}

// First launch: the same rows, but grouped by purpose, not by technical name.
const ACC_SECTIONS = [
  [t("Książki i postęp czytania"), ["kosync", "cloud", "opds", "wallabag"]],
  [t("Wspólne dane czytników"), ["targets"]],
  [t("Tłumaczenie"), ["rosetta"]],
];

function openAcc(id) {
  S.accOpen = id; S.accDone = null; S.accMenu = null; render();
}

function accountsTab() {
  if (!S.acc) return h("p", { class: "loading" }, t("Wczytuję konta…"));
  const rows = ACCOUNTS.map(a => ({ a, info: accInfo(a.id) }));
  const anyConf = rows.some(x => x.info.conf);
  const devs = (S.state.devices || []).length;
  const partial = x => {
    const r = x.info.conf && accReach(x.a.group);
    return !!r && r.n < r.total;
  };
  const warn = rows.filter(x => x.info.warn), part = rows.filter(partial);
  const filters = [["all", t("Wszystkie %1", rows.length), rows],
    warn.length && ["warn", t("Wymagają uwagi %1", warn.length), warn],
    part.length && ["partial", t("Nie dochodzą do wszystkich %1", part.length), part]].filter(Boolean);
  // a filter that has emptied (a repaired service) returns to "Wszystkie"
  const cur = filters.find(f => f[0] === S.accFilter) || filters[0];
  const done = S.accDone && h("p", { class: "ok accdone", role: "status" },
    h("span", { class: "grow" }, S.accDone.text),
    h("button", { type: "button", class: "snack-x", "aria-label": t("Zamknij"), onclick: () => { S.accDone = null; render(); } }, "×"));
  return h("section", {},
    done,
    warn.length > 0 && h("div", { class: "accwarn", role: "group", "aria-label": t("Wymaga uwagi") },
      warn.map(({ a }) => h("div", { class: "accwarn-i" },
        h("span", { class: "grow" }, "⚠ ", t("%1 — wymaga ponownego połączenia", a.name)),
        h("button", { type: "button", id: "acc-fix-" + a.id, onclick: () => openAcc(a.id) }, t("Napraw"))))),
    anyConf
      ? [filters.length > 1 && h("div", { class: "toks accfilt", role: "group", "aria-label": t("Pokaż usługi") },
          filters.map(([id, text]) => h("button", { type: "button", class: "gtok" + (cur[0] === id ? " on" : ""),
            "aria-pressed": String(cur[0] === id), onclick: () => { S.accFilter = id; render(); } }, text))),
        h("div", { class: "card acclist" }, cur[2].map(x => accRow(x.a))),
        devs === 0 && h("p", { class: "muted small acc-foot" }, t("Nie sparowano jeszcze żadnego czytnika."))]
      : ACC_SECTIONS.map(([title, ids]) => h("section", { class: "accsec" },
          h("h2", { class: "accsec-h" }, title),
          h("div", { class: "card acclist nodots" }, ids.map(id => accRow(ACCOUNTS.find(a => a.id === id)))))),
    h("p", { class: "muted small acc-foot" }, t("Hasła i tokeny nigdy nie wracają do przeglądarki.")));
}

// Service row: two lines (name + scope only as an exception, summary below), state mark on the left,
// verb on the right. A click on the whole header opens the dialog with the form (accDialog).
function accRow(a) {
  const info = accInfo(a.id);
  const verb = info.conf ? t("Edytuj") : a.id === "targets" && (S.acc.cloud || []).length ? t("Ustaw") : t("Dodaj");
  return h("div", { class: "accrow", "data-acc": a.id },
    // the whole header handles the click: Enter/Space on the button also gives a click event here
    h("div", { class: "acch", onclick: () => openAcc(a.id) },
      accMark(info),
      h("div", { class: "grow" },
        h("button", { type: "button", class: "acc-tog", id: "acc-btn-" + a.id, "aria-haspopup": "dialog" }, a.name),
        reachNote(a, info.conf),
        h("div", { class: "muted small" + (info.warn ? " warnline" : "") }, info.sum)),
      h("span", { class: "accverb", "aria-hidden": "true" }, verb)));
}

// Service form dialog: a native <dialog> outside #app (like "Przenieś na mój serwer"). Typed values live
// in the S.dr drafts, so rebuilding the content (render() builds the DOM anew) loses nothing; focus, selection
// and scroll we restore by hand. The dialog backdrop does not close it (we do not lose typed input to an accidental click),
// Esc and "Zamknij" do; while saving nothing closes the dialog.
function accCloseDialog() {
  const d = document.getElementById("acc-dialog");
  if (d && d.open) d.close();
}

function accDialogBody(a) {
  return [
    h("div", { class: "acd-head" },
      h("h2", { id: "acd-title" }, a.name),
      h("button", { type: "button", id: "acd-close", class: "acd-x", "aria-label": t("Zamknij"), onclick: accCloseDialog }, "×")),
    h("p", { class: "muted small acd-desc" }, a.desc),
    h("div", { class: "acd-body hform", id: "acc-body-" + a.id },
      { kosync: kosyncForm, wallabag: wallabagForm, cloud: cloudBody, opds: opdsBody, targets: targetsBody, rosetta: rosettaForm }[a.id]()),
  ];
}

function syncAccDialog() {
  let d = document.getElementById("acc-dialog");
  const a = S.tab === "konta" && S.acc && S.state && ACCOUNTS.find(x => x.id === S.accOpen);
  if (!a) { if (d && d.open) d.close(); return; }
  if (!d) {
    d = h("dialog", { id: "acc-dialog", class: "confirm-dialog acc-dialog", "aria-labelledby": "acd-title" });
    d.oncancel = ev => {
      if (S.accBusy) { ev.preventDefault(); return; }
      if (S.accMenu) { // Esc first closes the ⋯ menu
        ev.preventDefault();
        const id = "acc-more-" + S.accMenu.replace(":", "-");
        S.accMenu = null; render(); document.getElementById(id)?.focus();
      }
    };
    d.onclose = () => {
      const id = S.accOpen;
      S.accOpen = null; S.accMenu = null; d.replaceChildren();
      (id && document.getElementById("acc-btn-" + id) || document.getElementById("view-title"))?.focus?.();
    };
    document.body.append(d);
  }
  const wasOpen = d.open, same = wasOpen && d.dataset.acc === a.id;
  const ae = document.activeElement, inside = wasOpen && d.contains(ae);
  let fk = null;
  if (inside) {
    const list = [...d.querySelectorAll(FOCUSABLE)];
    fk = { id: ae.id, i: list.indexOf(ae), sig: focusSig(ae),
      s: typeof ae.selectionStart === "number" ? [ae.selectionStart, ae.selectionEnd] : null };
  }
  const scroll = d.scrollTop;
  d.dataset.acc = a.id;
  d.replaceChildren(...accDialogBody(a).filter(Boolean));
  if (!wasOpen) d.showModal();
  if (same) d.scrollTop = scroll;
  let el = null;
  if (fk) {
    const list = [...d.querySelectorAll(FOCUSABLE)];
    el = (fk.id && document.getElementById(fk.id)) || (list[fk.i] && focusSig(list[fk.i]) === fk.sig ? list[fk.i] : list.find(x => focusSig(x) === fk.sig));
  } else if (!same) {
    el = d.querySelector(".acd-body input:not([type=checkbox]), .acd-body select, .acd-body button");
  }
  if (el) {
    el.focus({ preventScroll: true });
    if (fk && fk.s && el.setSelectionRange && !el.disabled) { try { el.setSelectionRange(fk.s[0], fk.s[1]); } catch {} }
  }
}

function checkboxField(d, key, label) {
  return h("label", { class: "row hindent", style: "font-weight:400" },
    h("input", { type: "checkbox", checked: !!d[key], onchange: ev => { d[key] = ev.target.checked; } }),
    label);
}

function selectField(d, key, label, options) {
  return h("label", { class: "field hrow" },
    h("span", {}, label),
    h("select", { value: String(d[key]), onchange: ev => { d[key] = Number(ev.target.value); } },
      options.map(([val, text]) => h("option", { value: String(val), selected: d[key] === val }, text))));
}

// changedOnly: only fields the user actually changed relative to
// what was loaded from GET (d._orig) - the rest stays absent from the PUT body, so
// the server (setXxxPtr/setIntPtr - see accounts.go) does not touch them. Without this
// saving just the login/password would overwrite e.g. sync_forward with the default value,
// losing the real enum synced from the reader (TASK-21 fix).
function changedOnly(d, keys) {
  const out = {};
  for (const k of keys) {
    if (JSON.stringify(d[k]) !== JSON.stringify(d._orig[k])) out[k] = d[k];
  }
  return out;
}

// Labels as in kosync.koplugin (SYNC_STRATEGY / CHECKSUM_METHOD) - these fields
// are numeric enums, NOT bool/string (see the comment in accounts.go).
const SYNC_STRATEGY_OPTS = [[1, t("Pytaj")], [2, t("Po cichu")], [3, t("Nigdy")]];
const CHECKSUM_METHOD_OPTS = [[0, t("Zawartość pliku (binarnie)")], [1, t("Nazwa pliku")]];

function kosyncForm() {
  const cur = S.acc.kosync;
  const extraKeys = ["auto_sync", "sync_forward", "sync_backward", "checksum_method"];
  // Gaps (null from GET - unconfigured or an unexpected type in the state)
  // we show as KOReader defaults, but _orig remembers them in
  // that form too, so until the user touches the select, nothing is sent.
  const extra = { auto_sync: cur?.auto_sync ?? false, sync_forward: cur?.sync_forward ?? 1,
    sync_backward: cur?.sync_backward ?? 3, checksum_method: cur?.checksum_method ?? 0 };
  const d = draft("kosync", () => ({ server: cur?.server || "", username: cur?.username || "", password: "",
    ...extra, _orig: extra }));
  return h("form", { class: "accform", onsubmit: ev => { ev.preventDefault();
      accSave("kosync", "PUT", "/api/admin/accounts/kosync",
        { server: d.server, username: d.username, password: d.password, ...changedOnly(d, extraKeys) }); } },
    field(d, "server", t("Serwer"), { form: "ks", placeholder: t("puste = serwer KOReadera (sync.koreader.rocks)") }),
    field(d, "username", t("Login"), { form: "ks" }),
    secretField(d, "password", t("Hasło"), { form: "ks", saved: cur?.has_password,
      hint: t("Serwer przechowuje tylko skrót hasła, nie samo hasło, tak jak KOReader.") }),
    h("details", { class: "help" },
      h("summary", {}, t("Więcej opcji")),
      checkboxField(d, "auto_sync", t("Automatyczna synchronizacja postępu")),
      selectField(d, "sync_forward", t("Przeskok do nowszej pozycji (na innym czytniku przeczytano dalej)"), SYNC_STRATEGY_OPTS),
      selectField(d, "sync_backward", t("Przeskok do starszej pozycji (na innym czytniku jest wcześniej)"), SYNC_STRATEGY_OPTS),
      selectField(d, "checksum_method", t("Metoda sumy kontrolnej"), CHECKSUM_METHOD_OPTS)),
    accActions("kosync", { cur, test: "/api/admin/accounts/kosync/test",
      dirty: () => !!(d.password || d.username !== (cur?.username || "") || d.server !== (cur?.server || "")),
      path: "/api/admin/accounts/kosync", confirm: t("Usunąć konto kosync ze wszystkich czytników?") }),
    accMsg("kosync"));
}

function wallabagForm() {
  const cur = S.acc.wallabag;
  const extraKeys = ["filter_tag", "ignore_tags", "auto_tags", "articles_per_sync",
    "is_delete_finished", "is_delete_read", "is_auto_delete", "send_review_as_tags"];
  const extra = { filter_tag: cur?.filter_tag ?? "", ignore_tags: cur?.ignore_tags ?? "",
    auto_tags: cur?.auto_tags ?? "", articles_per_sync: cur?.articles_per_sync ?? "",
    is_delete_finished: cur?.is_delete_finished ?? false, is_delete_read: cur?.is_delete_read ?? false,
    is_auto_delete: cur?.is_auto_delete ?? false, send_review_as_tags: cur?.send_review_as_tags ?? false };
  const d = draft("wallabag", () => ({ server_url: cur?.server_url || "", client_id: cur?.client_id || "",
    client_secret: "", username: cur?.username || "", password: "", ...extra, _orig: extra }));
  return h("form", { class: "accform", onsubmit: ev => { ev.preventDefault();
      accSave("wallabag", "PUT", "/api/admin/accounts/wallabag",
        { server_url: d.server_url, client_id: d.client_id, client_secret: d.client_secret,
          username: d.username, password: d.password, ...changedOnly(d, extraKeys) }); } },
    field(d, "server_url", t("Serwer"), { form: "wb", placeholder: "https://app.wallabag.it" }),
    h("div", { class: "grid2" },
      field(d, "client_id", "Client ID", { form: "wb" }),
      secretField(d, "client_secret", "Client secret", { form: "wb", saved: cur?.has_client_secret })),
    h("div", { class: "grid2" },
      field(d, "username", t("Login"), { form: "wb" }),
      secretField(d, "password", t("Hasło"), { form: "wb", saved: cur?.has_password })),
    h("details", { class: "help" },
      h("summary", {}, t("Więcej opcji")),
      field(d, "filter_tag", t("Tag filtrujący"), { form: "wb" }),
      field(d, "ignore_tags", t("Ignorowane tagi"), { form: "wb" }),
      field(d, "auto_tags", t("Automatyczne tagi"), { form: "wb" }),
      field(d, "articles_per_sync", t("Artykułów na synchronizację"), { form: "wb" }),
      checkboxField(d, "is_delete_finished", t("Usuwaj ukończone")),
      checkboxField(d, "is_delete_read", t("Usuwaj przeczytane")),
      checkboxField(d, "is_auto_delete", t("Automatyczne usuwanie")),
      checkboxField(d, "send_review_as_tags", t("Wysyłaj ocenę jako tagi"))),
    accActions("wallabag", { cur, test: "/api/admin/accounts/wallabag/test",
      dirty: () => !!(d.password || d.client_secret || d.username !== (cur?.username || "") || d.client_id !== (cur?.client_id || "")
        || d.server_url !== (cur?.server_url || "")),
      path: "/api/admin/accounts/wallabag", confirm: t("Usunąć konto Wallabag ze wszystkich czytników?") }),
    accMsg("wallabag"));
}

const CLOUD_TYPES = { dropbox: "Dropbox", webdav: "WebDAV", ftp: "FTP" };

// Sub-accounts table (TASK-31): name · type · address · folder · state, fixed widths, address truncated with an ellipsis
// (full in the tooltip); "Edytuj" and the ⋯ menu with "Sprawdź połączenie" and "Usuń". The test concerns only the saved account.
function accMoreMenu(key, label, items) {
  const open = S.accMenu === key, id = "acc-more-" + key.replace(":", "-");
  return [
    h("button", { type: "button", class: "grp-more", id, "aria-haspopup": "menu", "aria-expanded": String(open),
      "aria-label": t("Więcej: %1", label), title: t("Więcej"),
      onclick: ev => { ev.stopPropagation(); S.accMenu = open ? null : key; render(); } }, "⋯"),
    open && h("div", { class: "cmenu", role: "menu", "aria-label": t("Więcej: %1", label) },
      items.map(([text, fn, cls]) => h("button", { type: "button", role: "menuitem", class: cls || "",
        onclick: () => { S.accMenu = null; fn(); } }, text))),
  ];
}

function cloudBody() {
  const list = S.acc.cloud || [];
  const d = S.dr.cloud;
  if (d) return h("div", {}, cloudForm(d, list[d.index]), accMsg("cloud"));
  const testing = S.accTesting && S.accTesting.startsWith("/api/admin/accounts/cloud/");
  return h("div", {},
    S.acc.cloud_error && h("p", { class: "err" }, S.acc.cloud_error),
    list.length === 0 && h("p", { class: "muted" }, t("Brak kont. Dodaj pierwsze — albo zsynchronizuj czytnik, który już je ma.")),
    list.length > 0 && h("div", { class: "acct-wrap" }, labelCells(h("table", { class: "acct" },
      h("thead", {}, h("tr", {},
        h("th", {}, t("Nazwa")), h("th", {}, t("Typ")), h("th", {}, t("Adres")), h("th", {}, t("Folder")), h("th", {}, t("Stan")),
        h("th", {}, h("span", { class: "sr" }, t("Operacje"))))),
      h("tbody", {}, list.map((c, i) => {
        const addr = c.type === "dropbox" ? t("aplikacja %1", c.app_key || "?") : c.address || "";
        const full = [addr, c.type !== "dropbox" && c.username].filter(Boolean).join(" · ");
        return h("tr", {},
          h("td", { class: "an" }, h("b", {}, c.name)),
          h("td", {}, CLOUD_TYPES[c.type] || c.type),
          h("td", { class: "aa", title: full }, h("span", {}, addr)),
          h("td", { class: "af", title: c.folder || "/" }, h("span", {}, c.folder || "/")),
          h("td", { class: "as" }, c.broken
            ? h("span", { class: "astat warn", title: t("Ten czytnik zapisał tylko krótkotrwały token Dropboxa — połącz konto ponownie (Edytuj).") }, h("span", { "aria-hidden": "true" }, "⚠ "), t("połącz ponownie"))
            : h("span", { class: "astat" }, h("span", { "aria-hidden": "true" }, "✓ "), t("zapisane"))),
          h("td", { class: "acta", "data-label": "" },
            h("button", { type: "button", id: "acc-edit-cloud-" + i, onclick: () => { S.dr.cloud = cloudDraft(c, i); S.accMsg.cloud = null; S.accMenu = null; render(); } }, t("Edytuj")),
            accMoreMenu("cloud:" + i, c.name, [
              [t("Sprawdź połączenie"), () => accTest("cloud", `/api/admin/accounts/cloud/${i}/test`, c.name, false)],
              [t("Usuń"), async () => {
                if (await askConfirm(t("Usunąć konto „%1” ze wszystkich czytników?", c.name), t("Usuń"), true)) accSave("cloud", "DELETE", `/api/admin/accounts/cloud/${i}`);
              }, "danger"]])));
      }))))),
    testing && h("p", { class: "muted", role: "status" }, t("Sprawdzam…")),
    h("div", { class: "row", style: "margin-top:12px" },
      h("button", { type: "button", id: "acc-add-cloud", onclick: () => { S.dr.cloud = cloudDraft(null, -1); S.accMsg.cloud = null; render(); } }, t("+ Dodaj konto"))),
    accMsg("cloud"));
}

function cloudDraft(c, i) {
  return { index: i, type: c?.type || "dropbox", name: c?.name || "", folder: c?.folder || "/",
    address: c?.address || "", username: c?.username || "", password: "",
    app_key: c?.app_key || "", app_secret: "", code: "", refresh_token: "", manual: false };
}

function dropboxAuthURL(key) {
  return "https://www.dropbox.com/oauth2/authorize?" + new URLSearchParams({
    client_id: key.trim(), response_type: "code", token_access_type: "offline" });
}

// State of the add-account steps, computed from the draft: [{done}], and "current" is the first one not done.
function cloudStepState(d, cur) {
  if (d.type !== "dropbox") return [{ done: true }, { done: !!d.address.trim() }];
  const needToken = !cur || !cur.has_password || cur.broken;
  const haveKey = !!d.app_key.trim();
  const haveKeys = haveKey && (!!d.app_secret || !!cur?.has_app_secret);
  const connected = !needToken || !!d.code.trim() || !!d.refresh_token.trim();
  return [{ done: true }, { done: haveKey }, { done: haveKeys }, { done: connected && haveKeys }];
}

// Sets the ✓/number and the steps' class in an already built form - called on every typed character,
// because re-rendering the view would take focus and swallow a click on the neighbouring button.
function applyCloudSteps(root, d, cur) {
  const st = cloudStepState(d, cur), now = st.findIndex(x => !x.done);
  root.querySelectorAll("ol.acsteps > li").forEach((li, i) => {
    const x = st[i]; if (!x) return;
    li.className = x.done ? "done" : i === now ? "cur" : "";
    li.querySelector(":scope > b").textContent = x.done ? "✓" : String(i + 1);
    const sr = li.querySelector(".sr"); if (sr) sr.textContent = x.done ? t(" (zrobione)") : "";
  });
}

// Form step: the instruction stands by the step, and the marker (✓ or number) is set by applyCloudSteps.
function cloudStep(n, title, ...kids) {
  return h("li", {}, h("b", { "aria-hidden": "true" }, String(n)),
    h("div", {}, h("b", { class: "st" }, title, h("span", { class: "sr" })), ...kids));
}

function cloudForm(d, cur) {
  const isNew = d.index < 0;
  const dropbox = d.type === "dropbox";
  const steps = [];
  steps.push(cloudStep(1, t("Typ konta"),
    isNew
      ? h("div", { class: "row", role: "radiogroup", "aria-label": t("Typ konta"), style: "margin-top:4px" },
          Object.entries(CLOUD_TYPES).map(([ty, label]) => h("button", {
            type: "button", role: "radio", "aria-checked": String(d.type === ty),
            class: d.type === ty ? "primary" : "", onclick: () => { d.type = ty; render(); },
          }, label)))
      : h("p", { class: "muted small" }, CLOUD_TYPES[d.type] || d.type)));
  if (dropbox) {
    const needToken = !cur || !cur.has_password || cur.broken;
    steps.push(cloudStep(2, t("Utwórz aplikację w Dropboxie"),
      h("small", { class: "stsub" },
        t("Otwórz "), h("a", { href: "https://www.dropbox.com/developers/apps", target: "_blank", rel: "noopener" }, "dropbox.com/developers/apps"),
        t(" → Create app → Scoped access → App folder → dowolna nazwa (np. „koreader-twoje-imie”). W zakładce Permissions zaznacz files.metadata.read, files.content.read i files.content.write, potem Submit. Masz już aplikację dla KOReadera? Użyj tej samej — czytniki zobaczą te same pliki."))));
    steps.push(cloudStep(3, t("Wpisz App key i App secret"),
      h("small", { class: "stsub" }, t("Z zakładki Settings aplikacji.")),
      h("div", { class: "grid2" },
        field(d, "app_key", "App key", { form: "cl" }),
        secretField(d, "app_secret", "App secret", { form: "cl", saved: cur?.has_app_secret }))));
    steps.push(cloudStep(4, needToken ? t("Połącz z Dropboxem") : t("Połączenie z Dropboxem"),
      !needToken && h("small", { class: "stsub" }, t("Konto jest połączone. Połącz ponownie tylko, jeśli czytniki zgłaszają błąd logowania.")),
      h("div", { class: "row" },
        h("button", { type: "button", disabled: !d.app_key.trim(), id: "f-cl-open", onclick: () => window.open(dropboxAuthURL(d.app_key), "_blank", "noopener") },
          t("1. Otwórz Dropbox i kliknij „Zezwól”")),
        h("input", { id: "f-cl-code", type: "text", value: d.code, placeholder: t("2. wklej kod z Dropboxa"), autocomplete: "off",
          "aria-label": t("Kod z Dropboxa"), style: "flex:1;min-width:200px", oninput: ev => { d.code = ev.target.value; } })),
      h("small", { class: "stsub" }, t("Kod działa raz i tylko kilka minut — zapisz konto zaraz po wklejeniu. "),
        h("a", { href: "#", onclick: ev => { ev.preventDefault(); d.manual = !d.manual; render(); } },
          d.manual ? t("Ukryj pole refresh tokenu") : t("Mam już refresh token"))),
      d.manual && field(d, "refresh_token", "Refresh token", { form: "cl", type: "password" })));
  } else {
    steps.push(cloudStep(2, t("Adres i dane logowania"),
      field(d, "address", t("Adres"), { form: "cl", placeholder: d.type === "webdav" ? "https://app.koofr.net/dav/Koofr" : "ftp://example.com" }),
      h("div", { class: "grid2" },
        field(d, "username", t("Login"), { form: "cl" }),
        secretField(d, "password", t("Hasło"), { form: "cl", saved: cur?.has_password }))));
  }
  const form = h("form", { class: "subform", onsubmit: ev => { ev.preventDefault();
      accSave("cloud", "POST", "/api/admin/accounts/cloud", d); },
      // the "Otwórz Dropbox" button unlocks when there is an App key - without re-rendering
      oninput: ev => {
        applyCloudSteps(ev.currentTarget, d, cur);
        const open = ev.currentTarget.querySelector("#f-cl-open"); if (open) open.disabled = !d.app_key.trim();
      } },
    h("h4", {}, isNew ? t("Nowe konto") : t("Edycja: %1", cur?.name)),
    h("ol", { class: "acsteps" }, steps),
    field(d, "name", t("Nazwa"), { form: "cl", placeholder: dropbox ? "Dropbox" : t("np. Koofr"),
      hint: t("Tak konto będzie się nazywać w menu Chmura na czytnikach.") }),
    field(d, "folder", t("Folder startowy"), { form: "cl", placeholder: "/", hint: t("Gdzie czytnik otworzy to konto w menu Chmura.") }),
    h("div", { class: "row" },
      h("button", { class: "primary", type: "submit", disabled: S.accBusy === "cloud" },
        S.accBusy === "cloud" ? t("Zapisuję…") : t("Zapisz konto")),
      h("button", { type: "button", onclick: () => { delete S.dr.cloud; S.accMsg.cloud = null; render(); } }, t("Anuluj"))));
  applyCloudSteps(form, d, cur);
  return form;
}

// OPDS catalogs (TASK-48): a simple list + a name/address/login/password form. Fields not present here
// (raw_names, sync, sync_dir…) the server leaves unchanged in the saved entry.
function opdsBody() {
  const list = S.acc.opds || [];
  const d = S.dr.opds;
  if (d) return h("div", {}, opdsForm(d, list[d.index]), accMsg("opds"));
  return h("div", {},
    S.acc.opds_error && h("p", { class: "err" }, S.acc.opds_error),
    list.length === 0 && h("p", { class: "muted" }, t("Brak katalogów. Dodaj pierwszy — albo zsynchronizuj czytnik, który już je ma.")),
    list.length > 0 && h("div", { class: "acct-wrap" }, labelCells(h("table", { class: "acct opds" },
      h("thead", {}, h("tr", {},
        h("th", {}, t("Nazwa")), h("th", {}, t("Adres")), h("th", {}, t("Login")),
        h("th", {}, h("span", { class: "sr" }, t("Operacje"))))),
      h("tbody", {}, list.map((o, i) => h("tr", {},
        h("td", { class: "an" }, h("b", {}, o.title)),
        h("td", { class: "aa", title: o.url }, h("span", {}, hostOf(o.url))),
        h("td", { class: "af", title: o.username || "" }, h("span", {}, o.username || "—")),
        h("td", { class: "acta", "data-label": "" },
          h("button", { type: "button", id: "acc-edit-opds-" + i, onclick: () => { S.dr.opds = opdsDraft(o, i); S.accMsg.opds = null; render(); } }, t("Edytuj")),
          h("button", { type: "button", class: "danger", onclick: async () => {
            if (await askConfirm(t("Usunąć katalog „%1” ze wszystkich czytników?", o.title), t("Usuń"), true)) accSave("opds", "DELETE", `/api/admin/accounts/opds/${i}`);
          } }, t("Usuń"))))))))),
    h("div", { class: "row", style: "margin-top:12px" },
      h("button", { type: "button", id: "acc-add-opds", onclick: () => { S.dr.opds = opdsDraft(null, -1); S.accMsg.opds = null; render(); } }, t("+ Dodaj katalog"))),
    accMsg("opds"));
}

function opdsDraft(o, i) {
  return { index: i, title: o?.title || "", url: o?.url || "", username: o?.username || "", password: "" };
}

function opdsForm(d, cur) {
  const isNew = d.index < 0;
  return h("form", { class: "subform", onsubmit: ev => { ev.preventDefault();
      accSave("opds", "POST", "/api/admin/accounts/opds", d); } },
    h("h4", {}, isNew ? t("Nowy katalog") : t("Edycja: %1", cur?.title)),
    field(d, "title", t("Nazwa"), { form: "op", placeholder: t("np. Calibre"),
      hint: t("Tak katalog będzie się nazywać w menu OPDS na czytnikach.") }),
    field(d, "url", t("Adres katalogu"), { form: "op", placeholder: "https://calibre.example.com/opds",
      hint: t("Adres http:// albo https://. Bez przedrostka KOReader też dopisuje http://.") }),
    h("div", { class: "grid2" },
      field(d, "username", t("Login"), { form: "op", hint: t("Zostaw puste, jeśli katalog nie wymaga logowania.") }),
      secretField(d, "password", t("Hasło"), { form: "op", saved: cur?.has_password,
        hint: t("Po wyczyszczeniu loginu hasło też jest usuwane.") })),
    h("div", { class: "row" },
      h("button", { class: "primary", type: "submit", disabled: S.accBusy === "opds" },
        S.accBusy === "opds" ? t("Zapisuję…") : t("Zapisz katalog")),
      h("button", { type: "button", onclick: () => { delete S.dr.opds; S.accMsg.opds = null; render(); } }, t("Anuluj"))));
}

const TARGETS = [
  ["statystyki", t("Statystyki czytania"), t("Wspólna baza statystyk (czas czytania, strony, kalendarz).")],
  ["slowniczek", t("Słowniczek"), t("Wspólna lista słówek do powtórek (w KOReaderze: Kreator słownictwa).")],
];
// Short name in the account summary ("statystyki → Koofr, /") - a separate string, not the first word
// of the translated label (in English it would come out as "reading").
const TARGET_SHORT = { statystyki: t("statystyki"), slowniczek: t("słowniczek") };

function targetDraft(which) {
  const cur = S.acc.targets?.[which];
  const on = !!cur, account = cur && cur.account >= 0 ? cur.account : 0, folder = cur?.folder || "";
  return draft("t-" + which, () => ({ on, account, folder, _orig: { on, account, folder } }));
}

function targetDirty(d) {
  return d.on !== d._orig.on || (d.on && (Number(d.account) !== Number(d._orig.account) || d.folder !== d._orig.folder));
}

// Statistics and vocabulary builder save separately (two routes, PUT or DELETE when turning off), but with one
// button: we send only what changed. An error of one does not block the other.
async function targetsSave() {
  S.accBusy = "targets"; S.accMsg.targets = null; render();
  const errs = [];
  for (const [which, label] of TARGETS) {
    const d = S.dr["t-" + which];
    if (!d || !targetDirty(d)) continue;
    try {
      if (d.on) await api("PUT", `/api/admin/accounts/target/${which}`, { account: Number(d.account), folder: d.folder });
      else await api("DELETE", `/api/admin/accounts/target/${which}`);
      delete S.dr["t-" + which];
    } catch (e) { errs.push(`${label}: ${e.message}`); }
  }
  if (errs.length) S.accMsg.targets = { ok: false, text: errs.join(" · ") };
  else accDone("targets", t("Zapisane. Czytniki z włączoną grupą dostaną to przy najbliższej synchronizacji."));
  S.accBusy = null;
  refresh();
}

// Typing in the folder field does not re-render the view (it would lose the cursor) - it only enables "Zapisz zmiany".
function targetsDirtyUI(form, ds) {
  const b = form?.querySelector("button.primary");
  if (b) b.disabled = !ds.some(targetDirty);
}

function targetsBody() {
  const list = S.acc.cloud || [];
  if (list.length === 0) {
    return h("p", { class: "muted" }, t("Najpierw dodaj konto w chmurze — to na nim będą leżeć wspólne pliki. "),
      h("button", { type: "button", class: "linkbtn", onclick: () => { S.accOpen = "cloud"; render(); } }, t("Przejdź do kont w chmurze")));
  }
  const ds = TARGETS.map(([which]) => targetDraft(which));
  const dirty = ds.some(targetDirty);
  return h("form", { class: "accform", onsubmit: ev => { ev.preventDefault(); targetsSave(); } },
    h("ol", { class: "steps tgsteps" },
      h("li", {}, h("b", {}, t("Wybierz, co ma być wspólne. ")),
        t("Włącz statystyki i/lub słowniczek, wskaż konto i folder. Folder ma być ten sam dla wszystkich czytników (np. /koreader) i najlepiej już istnieć na koncie.")),
      h("li", {}, h("b", {}, t("Zapisz. ")),
        t("Czytniki z włączoną grupą „Synchronizacja statystyk i słowniczka” dostaną ustawienie przy najbliższej synchronizacji koligilo (%1 → Synchronizuj teraz).", MENU_PATH)),
      h("li", {}, h("b", {}, t("Na czytniku włącz scalanie. ")),
        t("KOReader sam z siebie nie scala tych baz. Najprościej raz na każdym czytniku zaznaczyć „Scalaj statystyki i słowniczek po synchronizacji” (%1); wtedy dzieje się to po każdej synchronizacji. Ręcznie: Statystyki czytania → Synchronizuj teraz oraz Kreator słownictwa → Synchronizacja w chmurze → Synchronizuj teraz (albo gest „Statystyki czytania: synchronizuj”).", CONSENT_PATH()))),
    TARGETS.map(([which, label, desc], i) => {
      const d = ds[i], cur = S.acc.targets?.[which];
      return h("div", { class: "tgl" + (d.on ? "" : " off") },
        switchCtl(label, d.on, on => { d.on = on; render(); }, "t-" + which),
        h("div", { class: "what" }, h("b", {}, label), h("div", { class: "muted small" }, desc),
          cur?.account < 0 && h("div", { class: "err small" }, t("Zapisane konto nie ma już odpowiednika na liście — wybierz konto i zapisz.")),
          cur?.broken && h("div", { class: "err small" }, t("⚠ Zapisany jest krótkotrwały token — wybierz konto ponownie i zapisz."))),
        h("div", { class: "tgfields" },
          h("label", { class: "tgf" }, h("span", {}, t("Konto w chmurze")),
            h("select", { disabled: !d.on, onchange: ev => { d.account = ev.target.value; targetsDirtyUI(ev.target.form, ds); } },
              list.map((c, j) => h("option", { value: j, selected: Number(d.account) === j || undefined }, `${c.name} (${CLOUD_TYPES[c.type] || c.type})`)))),
          h("label", { class: "tgf" }, h("span", {}, t("Folder na koncie")),
            h("input", { id: `f-t-${which}`, type: "text", value: d.folder, placeholder: t("np. /koreader"), disabled: !d.on,
              autocomplete: "off", spellcheck: "false", oninput: ev => { d.folder = ev.target.value; targetsDirtyUI(ev.target.form, ds); } })),
          // TASK-51: the server checks the SAVED target (account and folder), not what is in the fields
          d.on && cur && h("div", { class: "tgtest" },
            testBtn("targets", `/api/admin/accounts/target/${which}/test`, label, () => targetDirty(d), t("Sprawdź folder")))));
    }),
    h("div", { class: "row", style: "margin-top:10px" },
      h("button", { class: "primary", type: "submit", disabled: !dirty || S.accBusy === "targets" },
        S.accBusy === "targets" ? t("Zapisuję…") : t("Zapisz zmiany")),
      h("span", { class: "muted small" }, t("Wyłączony przełącznik usuwa ustawienie z czytników; zapisane na koncie pliki zostają."))),
    accMsg("targets"));
}

// Ready addresses of OpenAI-compatible providers (Rosetta sends a request in the chat/completions format
// with a Bearer header). The button only fills in the address and a sample model in the fields - you still have to save.
const ROSETTA_PRESETS = [
  { name: "OpenRouter", url: "https://openrouter.ai/api/v1/chat/completions", model: "google/gemini-2.5-flash" },
  { name: "OpenAI", url: "https://api.openai.com/v1/chat/completions", model: "gpt-4o-mini" },
];

function rosettaForm() {
  const cur = S.acc.rosetta;
  const extraKeys = ["ai_base_url", "ai_model", "ai_max_tokens", "ai_temperature"];
  const extra = { ai_base_url: cur?.ai_base_url ?? "", ai_model: cur?.ai_model ?? "",
    ai_max_tokens: cur?.ai_max_tokens ?? "", ai_temperature: cur?.ai_temperature ?? "" };
  const d = draft("rosetta", () => ({ ...extra, _orig: extra, api_key: "" }));
  return h("form", { class: "accform", onsubmit: ev => { ev.preventDefault();
      accSave("rosetta", "PUT", "/api/admin/accounts/rosetta", { ...changedOnly(d, extraKeys), api_key: d.api_key }); } },
    h("div", { class: "row rpresets" },
      h("span", { class: "muted small" }, t("Szybki start:")),
      ROSETTA_PRESETS.map(p => h("button", { type: "button", onclick: () => { d.ai_base_url = p.url; d.ai_model = p.model; render(); } }, p.name)),
      h("span", { class: "muted small" }, t("wpisuje adres i przykładowy model — klucz zdobywasz u dostawcy."))),
    field(d, "ai_base_url", t("Adres API"), { form: "ro", placeholder: "https://openrouter.ai/api/v1/chat/completions",
      hint: t("Pełny adres, który kończy się na /chat/completions. Zadziała każdy dostawca zgodny z OpenAI. Puste = OpenRouter.") }),
    field(d, "ai_model", t("Model"), { form: "ro", placeholder: "google/gemini-2.5-flash",
      hint: t("Nazwa modelu dokładnie tak, jak podaje ją dostawca. Puste = google/gemini-2.5-flash.") }),
    secretField(d, "api_key", t("Klucz API"), { form: "ro", saved: cur?.has_api_key,
      hint: t("Klucz z konta u dostawcy. Trafia na czytniki, które mają włączoną grupę „Rosetta: klucze API”.") }),
    h("details", { class: "rmore" },
      h("summary", {}, t("Więcej opcji (zwykle zostaw puste)")),
      h("div", { class: "grid2" },
        field(d, "ai_max_tokens", t("Limit tokenów"), { form: "ro", placeholder: "4096",
          hint: t("Najdłuższa odpowiedź modelu. Przy długich stronach podnieś.") }),
        field(d, "ai_temperature", t("Temperatura"), { form: "ro", placeholder: "0.3",
          hint: t("0–2. Niska wartość to wierniejszy, mniej „kreatywny” przekład.") }))),
    accActions("rosetta", { cur, test: "/api/admin/accounts/rosetta/test",
      dirty: () => !!d.api_key || Object.keys(changedOnly(d, extraKeys)).length > 0,
      path: "/api/admin/accounts/rosetta", confirm: t("Usunąć klucze API Rosetty ze wszystkich czytników?") }),
    h("p", { class: "muted small" }, t("Język tłumaczenia, wybór Google/AI i wygląd panelu ustawiasz w "),
      h("button", { type: "button", class: "linkbtn", onclick: () => openPlugSec("pl-rosetta") }, t("Ustawienia czytników → Rosetta")), "."),
    accMsg("rosetta"));
}

// ------------------------------------------------ tab: reader settings (formerly "shared")

// Lua literals: luaQuote/luaSerialize/luaParse are in web/lua.js (a mirror of
// Sync.serialize, test: tests/luaser_test.js). The raw editor ("Zaawansowane")
// for tables accepts a literal typed directly - the server validates it.

// Returns a string or null if the literal is not a simple quoted string
// (e.g. it has an unknown escape sequence) - then the editor falls back to raw mode.
function luaUnquoteString(lit) {
  if (typeof lit !== "string" || lit.length < 2 || lit[0] !== '"' || lit[lit.length - 1] !== '"') return null;
  const inner = lit.slice(1, -1);
  let out = "", i = 0;
  while (i < inner.length) {
    const c = inner[i];
    if (c !== "\\") { out += c; i++; continue; }
    const e = inner[i + 1];
    if (e === "n") { out += "\n"; i += 2; }
    else if (e === "r") { out += "\r"; i += 2; }
    else if (e === "t") { out += "\t"; i += 2; }
    else if (e === '"' || e === "\\") { out += e; i += 2; }
    else if (e >= "0" && e <= "9") {
      let j = i + 1, k = 0;
      while (j < inner.length && k < 3 && inner[j] >= "0" && inner[j] <= "9") { j++; k++; }
      out += String.fromCharCode(parseInt(inner.slice(i + 1, j), 10));
      i = j;
    } else return null;
  }
  return out;
}

const NUM_RE = /^-?\d+(\.\d+)?([eE][-+]?\d+)?$/;

function detectType(literal) {
  if (literal === "true" || literal === "false") return "bool";
  if (literal[0] === '"') return "string";
  if (NUM_RE.test(literal)) return "number";
  return "raw"; // a table or something the simple-field editor does not understand
}

function catalogGroup(id) {
  return S.state.catalog.find(g => g.id === id);
}

function valMsgFor(id) {
  const m = S.valMsg[id];
  return m && h("p", { class: (m.ok ? "ok" : "err") + " small" }, m.text);
}

// --- editing/deleting an existing value ---

async function valEdit(v) {
  const g = catalogGroup(v.group);
  if (g && g.secret) {
    // Passwords never return to the browser - the field starts empty.
    S.valDrafts[v.id] = { type: "string", text: "", error: null, isNew: false, secret: true };
    return render();
  }
  S.valBusy = v.id; render();
  try {
    const full = await valuesGet(v.id);
    const ty = detectType(full.value);
    let text = full.value;
    let type = ty;
    if (ty === "string") {
      const s = luaUnquoteString(full.value);
      if (s == null) type = "raw"; else text = s;
    }
    S.valDrafts[v.id] = { type, text, bool: full.value === "true", error: null, isNew: false };
  } catch (e) {
    S.valMsg[v.id] = { ok: false, text: e.message };
  }
  S.valBusy = null; render();
}

function valCancel(id) {
  delete S.valDrafts[id];
  render();
}

function draftLiteral(d) {
  if (d.type === "bool") return d.bool ? "true" : "false";
  if (d.type === "number") return d.text.trim();
  if (d.type === "string") return luaQuote(d.text);
  return d.text; // raw - a literal typed directly, validated by the server
}

async function valSave(id, d) {
  const literal = draftLiteral(d);
  S.valBusy = id; d.error = null; render();
  try {
    await valuesPost({ set: { [id]: literal } });
    delete S.valDrafts[id];
    delete S.valNew[groupOfId(id)];
    S.valMsg[id] = { ok: true, text: t("Zapisane. Czytniki z włączoną grupą dostaną to przy najbliższej synchronizacji.") };
  } catch (e) {
    d.error = e.message; // keep the typed text - the user does not lose work
  }
  S.valBusy = null; refresh();
}

async function valDelete(id) {
  if (!await askConfirm(t("Usunąć tę wartość (%1)?\n\nPozostałe urządzenia też ją usuną przy najbliższej synchronizacji.", id), t("Usuń"), true)) return;
  S.valBusy = id; render();
  try { await valuesPost({ delete: [id] }); delete S.valDrafts[id]; }
  catch (e) { S.valMsg[id] = { ok: false, text: e.message }; }
  S.valBusy = null; refresh();
}

function groupOfId(id) {
  const g = S.state.catalog.find(g => g.entries.some(e => e.key != null ? id === e.file + "|" + e.key
    : id.startsWith(e.file + "#") && (id.slice(e.file.length + 1).startsWith(e.prefix || ""))));
  return g && g.id;
}

// Editor of a simple/raw literal - shared by editing and adding.
function valueEditor(id, d, onSave) {
  const typeSelect = !d.secret && h("select", { "aria-label": t("Typ wartości"), value: d.type,
    onchange: ev => { d.type = ev.target.value; render(); } },
    ["string", "number", "bool", "raw"].map(ty => h("option", { value: ty, selected: d.type === ty },
      { string: t("tekst"), number: t("liczba"), bool: t("prawda/fałsz"), raw: t("tabela (składnia Lua)") }[ty])));
  let field;
  if (d.secret) {
    field = h("input", { type: "password", autocomplete: "new-password", value: d.text,
      placeholder: t("nowa wartość — zostaw puste, żeby anulować"),
      oninput: ev => { d.text = ev.target.value; } });
  } else if (d.type === "bool") {
    field = h("label", { class: "row", style: "font-weight:400" },
      h("input", { type: "checkbox", checked: d.bool, onchange: ev => { d.bool = ev.target.checked; } }),
      d.bool ? t("prawda") : t("fałsz"));
  } else if (d.type === "raw") {
    field = h("textarea", { rows: 4, style: "width:100%;font-family:var(--mono);font-size:0.78125rem",
      oninput: ev => { d.text = ev.target.value; } }, d.text);
  } else {
    field = h("input", { type: "text", inputmode: d.type === "number" ? "decimal" : undefined,
      value: d.text, oninput: ev => { d.text = ev.target.value; } });
  }
  return h("div", { class: "valedit" },
    typeSelect,
    field,
    h("div", { class: "row", style: "margin-top:8px" },
      h("button", { class: "primary", disabled: S.valBusy === id, onclick: () => onSave(d) },
        S.valBusy === id ? t("Zapisuję…") : t("Zapisz")),
      h("button", { type: "button", onclick: () => { delete S.valDrafts[id]; delete S.valNew[groupOfId(id) || id]; render(); } }, t("Anuluj"))),
    d.error && h("p", { class: "err small" }, d.error));
}

function valueRow(v) {
  const [file, key] = v.id.includes("|") ? v.id.split("|") : v.id.split("#");
  const d = S.valDrafts[v.id];
  return h("div", { class: "vrow" + (v.deleted ? " deleted" : "") },
    h("div", { class: "k" }, h("span", { class: "f" }, file), key),
    h("div", {},
      d
        ? valueEditor(v.id, d, dd => valSave(v.id, dd))
        : h("div", {},
            h("pre", {}, v.deleted ? t("(usunięte)") : v.preview),
            h("div", { class: "meta" }, t("z: %1 · %2", v.from || t("urządzenia, które już usunięto"), ago(v.t))),
            h("div", { class: "row", style: "margin-top:6px" },
              h("button", { disabled: S.valBusy === v.id, onclick: () => valEdit(v) },
                S.valBusy === v.id ? t("Wczytuję…") : (v.deleted ? t("Przywróć / ustaw od nowa") : t("Edytuj"))),
              !v.deleted && h("button", { class: "danger", disabled: S.valBusy === v.id, onclick: () => valDelete(v.id) }, t("Usuń"))),
            valMsgFor(v.id))));
}

// --- adding a new value for a catalog ID that does not exist yet ---

function missingKeys(g, activeIds) {
  return g.entries.filter(e => e.key != null && !activeIds.has(e.file + "|" + e.key));
}

function addKeyButton(g, e) {
  const id = e.file + "|" + e.key;
  return h("button", { onclick: () => {
    S.valDrafts[id] = { type: "string", text: "", error: null, isNew: true, secret: !!g.secret };
    render();
  } }, `+ ${e.key}`);
}

function newPrefixForm(g) {
  const d = S.valNew[g.id] || (S.valNew[g.id] = { key: "", type: "string", text: "", bool: false, error: null });
  const prefixEntry = g.entries.find(e => e.prefix != null);
  if (!prefixEntry) return null;
  const id = prefixEntry.file + "#" + d.key.trim();
  return h("div", { class: "newval" },
    h("div", { class: "row" },
      h("input", { type: "text", placeholder: t("nazwa klucza (np. copt_status_line)"), value: d.key,
        oninput: ev => { d.key = ev.target.value; } })),
    d.key.trim() && valueEditor(id, d, dd => {
      if (!dd.key.trim()) { dd.error = t("podaj nazwę klucza"); render(); return; }
      valSave(id, dd);
    }));
}

// Raw view (the former literal editor) - in "Zaawansowane", collapsed by default.
function advancedValues(catalog, values) {
  const byGroup = new Map(catalog.map(g => [g.id, []]));
  for (const v of values) (byGroup.get(v.group) || byGroup.set(v.group, []).get(v.group)).push(v);
  const activeIds = new Set(values.filter(v => !v.deleted).map(v => v.id));
  const relevant = catalog.filter(g => byGroup.get(g.id).length || missingKeys(g, activeIds).length || g.entries.some(e => e.prefix != null));
  return relevant.map(g => {
    const missing = missingKeys(g, activeIds);
    return h("div", { class: "card vgroup" },
      h("h2", {}, g.name),
      byGroup.get(g.id).map(valueRow),
      missing.length > 0 && h("div", { class: "row", style: "margin-top:10px" }, missing.map(e => addKeyButton(g, e))),
      g.entries.some(e => e.prefix != null) && newPrefixForm(g));
  });
}

// ------------------------------------------------ settings in plain language (TASK-22)
//
// The KO map (web/koreader_opts.js, generated from KOReader pinned to a tag)
// says how KOReader names a key, what presets and ranges it has. A control
// builds a JS value, and saving goes ONLY through luaSerialize (web/lua.js),
// so that the literal is byte for byte the same as Sync.serialize on the reader.
//
// The map comes in two language versions from the same tag: KO (web/koreader_opts.js,
// Polish translation) and KO_EN (web/koreader_opts_en.js, KOReader's original strings).
// Both have an identical shape (tests/ko_opts_parity_test.js); chosen once, at load time.
const KOMAP = (typeof I18n !== "undefined" && I18n.lang() === "en" && typeof KO_EN !== "undefined") ? KO_EN
  : (typeof KO !== "undefined" ? KO : null);

// value ID for (file, key) per the catalog - null when the key is not synced
// or belongs to a group with credentials (those live in "Konta").
function idFor(file, key) {
  for (const g of S.state.catalog) {
    if (g.secret) continue;
    for (const e of g.entries) {
      if (e.file !== file) continue;
      if (e.key != null && e.key === key) return file + "|" + key;
      if (e.prefix != null && e.key == null && key.startsWith(e.prefix) && !(e.except || []).includes(key)) return file + "#" + key;
    }
  }
  return null;
}

const PREVIEW_MAX = 400; // the server truncates the preview to 400 characters (clip in store.go)
const clipped = v => Array.from(v.preview || "").length >= PREVIEW_MAX;

// Full literals for the given (known) keys whose preview is truncated.
async function valLoadFor(known) {
  for (const v of S.state.values) {
    if (v.deleted || !known.has(v.id) || !clipped(v) || S.valFull[v.id]?.t === v.t) continue;
    try { S.valFull[v.id] = { t: v.t, lit: (await valuesGet(v.id)).value }; }
    catch { /* stays "loading" - we will retry on the next refresh */ }
  }
}

// "Ustawienia czytników" view: keys known to the KOReader map (e.g. footer).
async function valLoadFull() {
  if (!KOMAP) return;
  await valLoadFor(new Set(KOMAP.opts.map(o => idFor(o.file, o.key)).filter(Boolean)));
}

// KOPad section in "Ustawienia czytników": the KOPad padmap can be longer than the preview (400 characters).
async function padLoadFull() {
  if (typeof Padmap !== "undefined") await valLoadFor(new Set([Padmap.ID]));
}

// Current value as a JS object: {state: "absent"|"loading"|"ok"|"bad", value}
function currentValue(v) {
  if (!v || v.deleted) return { state: "absent" };
  let lit = v.preview;
  if (clipped(v)) {
    if (S.valFull[v.id]?.t !== v.t) return { state: "loading" };
    lit = S.valFull[v.id].lit;
  }
  try { return { state: "ok", value: luaParse(lit) }; } catch { return { state: "bad" }; }
}

async function ctlSave(id, value, focusKey) {
  let literal;
  try { literal = luaSerialize(value); } catch (e) { S.valMsg[id] = { ok: false, text: e.message }; return render(); }
  S.valBusy = id; render();
  try {
    await valuesPost({ set: { [id]: literal } });
    const lack = devLacking(id, S.state.devices);
    S.valMsg[id] = { ok: true, text: lack.length
      ? t("Zapisane — ale %1 %2 tego (grupa wyłączona).%3", lack.map(d => d.name).join(", "), lack.length > 1 ? t("nie dostaną") : t("nie dostanie"), lack.length < S.state.devices.length ? t(" Pozostałe czytniki dostaną to przy najbliższej synchronizacji.") : "")
      : t("Zapisane — czytniki dostaną to przy najbliższej synchronizacji.") };
    pvCand(id, undefined);
    for (const k of Object.keys(S.ctl)) if (k === id || k.startsWith(id + "~")) delete S.ctl[k];
  } catch (e) {
    S.valMsg[id] = { ok: false, text: e.message };
  }
  S.valBusy = null;
  await refresh();
  if (focusKey) app.querySelector(`[data-fk="${CSS.escape(focusKey)}"]`)?.focus();
}

async function ctlReset(id, label) {
  if (!await askConfirm(t("Usunąć wspólną wartość „%1”?\n\nCzytniki usuną ją u siebie i wrócą do ustawienia domyślnego KOReadera.", label), t("Usuń"), true)) return;
  S.valBusy = id; render();
  try { await valuesPost({ delete: [id] }); delete S.valMsg[id]; }
  catch (e) { S.valMsg[id] = { ok: false, text: e.message }; }
  S.valBusy = null; refresh();
}

// Selecting a row (click/focus) opens the page preview panel (TASK-23).
// We change the class in place: a full render() would take focus from the keyboard.
function valSelect(id) {
  if (S.valSel !== id) {
    S.valSel = id;
    for (const el of app.querySelectorAll(".srow")) el.classList.toggle("sel", el.dataset.id === id);
  }
  pvOpen(id);
}

// ------------------------------------------------ page preview (TASK-23)

// map sections that change the page's look (file lists and statistics do not)
const PV_SECTIONS = new Set(["font", "layout", "doc", "tweaks", "footer"]);

// Current shared values of known options (KOReader key -> JS value);
// no key = the preview takes KOReader's default.
function pvSettings() {
  const out = {};
  if (!KOMAP || !S.state) return out;
  const byId = new Map(S.state.values.map(v => [v.id, v]));
  for (const o of KOMAP.opts) {
    const id = idFor(o.file, o.key);
    const cv = id ? currentValue(byId.get(id)) : { state: "absent" };
    if (cv.state === "ok") out[o.key] = cv.value;
  }
  return out;
}

const PV_WIDE = window.matchMedia("(min-width: 1101px)");
PV_WIDE.addEventListener("change", () => { if (S.tab === "wspolne") render(); });
// the preview stands beside the list on a wide window, and on a narrower one only after "Podgląd strony" (page preview, S.pvNarrow)
function pvAvail() { return PV_WIDE.matches || !!S.pvNarrow; }
function pvNarrowSet(on, quiet) {
  S.pvNarrow = on;
  document.getElementById("shell").classList.toggle("pv-narrow", on);
  if (quiet) return;
  render();
  if (on) document.getElementById("pv")?.focus();
  else document.getElementById("b-pv")?.focus();
}
document.addEventListener("keydown", ev => {
  if (ev.key === "Escape" && S.pvNarrow && !document.querySelector("dialog[open]")) { ev.preventDefault(); pvNarrowSet(false); }
});

// The setting the preview starts on: the last selected one, and without it "Rozmiar czcionki" (font size).
function pvOpenDefault() {
  if (!KOMAP) return;
  const o = KOMAP.opts.find(x => S.valSel && idFor(x.file, x.key) === S.valSel && PV_SECTIONS.has(x.section))
    || KOMAP.opts.find(x => x.key === "copt_font_size");
  const id = o && idFor(o.file, o.key);
  if (id) Preview.open({ id, key: o.key, label: o.label, settings: pvSettings(), devices: S.state.devices, fonts: S.state.fonts });
}

function pvOpen(id) {
  if (typeof Preview === "undefined" || !KOMAP || !S.state || !pvAvail()) return;
  const o = KOMAP.opts.find(x => idFor(x.file, x.key) === id);
  if (!o || !PV_SECTIONS.has(o.section)) return;
  if (Preview.isOpen() && Preview.current() === id) return;
  Preview.open({ id, key: o.key, label: o.label, settings: pvSettings(), devices: S.state.devices, fonts: S.state.fonts });
}

// Typefaces from the font library for the page preview (TASK-89): the bytes go through fetch with the panel header
// (like the samples in the "Czcionki" tab), and the browser gets them twice: as a FontFace in the panel window
// (line-height measurement) and as a blob: address for the preview frame (@font-face). Once per sha.
const pvFontCache = new Map();
function pvFontLoad(f) {
  if (pvFontCache.has(f.sha256)) return pvFontCache.get(f.sha256);
  const headers = { [HDR]: "1", ...LANGH() };
  if (S.mode === "serve") headers.Authorization = "Bearer " + adminToken();
  const name = "kgpv-" + f.sha256.slice(0, 12);
  const p = fetch(`/api/admin/fonts/${f.sha256}/file`, { headers })
    .then(r => { if (!r.ok) throw new Error("HTTP " + r.status); return r.arrayBuffer(); })
    .then(async buf => {
      const face = await new FontFace(name, buf.slice(0)).load();
      document.fonts.add(face);
      return { name, url: URL.createObjectURL(new Blob([buf], { type: "font/ttf" })) };
    })
    .catch(() => null);
  pvFontCache.set(f.sha256, p);
  return p;
}
if (typeof Preview !== "undefined") Preview.setFontLoader(pvFontLoad);

// the "after" value before saving: hovering/focus on a preset, typing; undefined = none
function pvCand(id, value) {
  if (typeof Preview === "undefined") return;
  // hovering over a style-tweak or footer switch in a row whose preview does not show it yet (TASK-89):
  // switch the preview to that setting, otherwise the "after" value would be silently skipped
  if (value !== undefined && Preview.isOpen() && Preview.current() !== id) valSelect(id);
  Preview.candidate(id, value);
}
const pvHover = (id, value) => ({ onmouseenter: () => pvCand(id, value), onmouseleave: () => pvCand(id, undefined) });

const fmtNum = (n, unit) => (typeof n === "number" ? String(n).replace(".", ",") : String(n)) + (unit ? " " + unit : "");
function fmtValue(o, x) {
  const i = (o.values || []).findIndex(p => luaSame(p, x));
  if (i >= 0) return o.labels[i];
  const l = luaList(x);
  if (l) return l.map(n => fmtNum(n)).join(" / ") + (o.unit ? " " + o.unit : "");
  return typeof x === "number" ? fmtNum(x, o.unit) : String(x);
}

// Segmented buttons (role=radiogroup): arrows move focus, Space/Enter selects.
function segmented(o, id, cur, disabled) {
  const idx = o.values.findIndex(p => luaSame(p, cur));
  const focusIdx = idx >= 0 ? idx : 0;
  return h("div", { class: "seg", role: "radiogroup", "aria-label": o.label },
    o.values.map((p, i) => h("button", {
      type: "button", role: "radio", "aria-checked": String(i === idx), disabled,
      tabindex: i === focusIdx ? "0" : "-1", "data-fk": id + "#" + i, ...pvHover(id, p),
      onfocus: () => { valSelect(id); pvCand(id, p); }, onblur: () => pvCand(id, undefined),
      title: o.unit && !o.labels[i].includes(o.unit) ? o.labels[i] + " " + o.unit : null,
      onclick: () => { if (i !== idx) ctlSave(id, p, id + "#" + i); },
      onkeydown: ev => {
        const d = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key];
        if (!d) return;
        ev.preventDefault();
        const sib = ev.currentTarget.parentNode.children;
        sib[(i + d + sib.length) % sib.length].focus();
      },
    }, o.labels[i])));
}

function numField(id, part, spec, cur, label, onval) {
  const k = id + "~" + part;
  const text = S.ctl[k] ?? (cur == null ? "" : String(cur));
  return h("label", { class: "num" },
    label && h("span", {}, label),
    h("input", { type: "number", inputmode: "decimal", min: spec.min, max: spec.max, step: spec.step || "any",
      value: text, "data-fk": k, "aria-label": label || t("Wartość"),
      oninput: ev => { S.ctl[k] = ev.target.value; if (onval) onval(); } }),
    spec.unit && h("span", { class: "unit" }, spec.unit));
}

function numValue(text, spec) {
  const n = Number(String(text).replace(",", "."));
  if (String(text).trim() === "" || !Number.isFinite(n)) return { err: t("wpisz liczbę") };
  if (spec.min != null && n < spec.min) return { err: t("najmniej %1", spec.min) };
  if (spec.max != null && n > spec.max) return { err: t("najwięcej %1", spec.max) };
  return { n };
}

// Custom value outside the presets (more_options in KOReader): a number or a left/right pair.
function customEditor(o, id, cur, disabled) {
  const c = o.custom;
  const pair = c.pair ? (luaList(cur) || luaList(o.default) || []) : null;
  // live in the preview as long as the number is within range
  const live = () => {
    if (c.pair) {
      const a = numValue(S.ctl[id + "~l"] ?? pair[0], c.left), b = numValue(S.ctl[id + "~r"] ?? pair[1], c.right);
      return pvCand(id, a.err || b.err ? undefined : [a.n, b.n]);
    }
    const a = numValue(S.ctl[id + "~v"] ?? cur, c);
    pvCand(id, a.err ? undefined : a.n);
  };
  const save = () => {
    if (c.pair) {
      const a = numValue(S.ctl[id + "~l"] ?? pair[0], c.left), b = numValue(S.ctl[id + "~r"] ?? pair[1], c.right);
      if (a.err || b.err) { S.valMsg[id] = { ok: false, text: a.err || b.err }; return render(); }
      return ctlSave(id, [a.n, b.n], id + "~l");
    }
    const a = numValue(S.ctl[id + "~v"] ?? cur, c);
    if (a.err) { S.valMsg[id] = { ok: false, text: a.err }; return render(); }
    ctlSave(id, a.n, id + "~v");
  };
  return h("form", { class: "custom", onsubmit: ev => { ev.preventDefault(); save(); } },
    c.pair
      ? [numField(id, "l", { ...c.left, unit: c.unit }, pair[0], c.left.label || t("lewy"), live),
         numField(id, "r", { ...c.right, unit: c.unit }, pair[1], c.right.label || t("prawy"), live)]
      : numField(id, "v", c, typeof cur === "number" ? cur : o.default, o.values.length ? t("Własna") : null, live),
    h("button", { type: "submit", disabled }, t("Ustaw")));
}

// Text value (language code, font name): a field with suggestions (o.suggest = [[value, description]]).
// Saving goes through ctlSave -> luaSerialize, like any other control.
function textCtl(o, id, cur, disabled) {
  const k = id + "~t", list = o.suggest ? "dl-" + id.replace(/\W/g, "_") : null;
  const shown = S.ctl[k] ?? (typeof cur === "string" ? cur : (o.default ?? ""));
  const save = () => {
    const val = String(S.ctl[k] ?? shown).trim();
    if (!val && !o.allowEmpty) { S.valMsg[id] = { ok: false, text: t("wpisz wartość") }; return render(); }
    ctlSave(id, val, k);
  };
  return h("form", { class: "custom", onsubmit: ev => { ev.preventDefault(); save(); } },
    h("input", { type: "text", list, value: shown, placeholder: o.placeholder, "data-fk": k, "aria-label": o.label,
      autocomplete: "off", spellcheck: "false", oninput: ev => { S.ctl[k] = ev.target.value; } }),
    list && h("datalist", { id: list }, o.suggest.map(([v, l]) => h("option", { value: v }, l))),
    h("button", { type: "submit", disabled }, t("Ustaw")));
}

function switchCtl(label, checked, onchange, fk, disabled, extra) {
  return h("label", { class: "switch", ...extra },
    h("input", { type: "checkbox", role: "switch", checked, disabled, "aria-label": label, "data-fk": fk,
      onchange: ev => onchange(ev.target.checked) }),
    h("span", {}));
}

function fontCtl(o, id, cur, disabled) {
  const k = id + "~f";
  const known = new Set();
  for (const v of S.state.values) {
    if (v.deleted || !/#(cre_font|fallback_font)$|\|(cre_font|fallback_font)$/.test(v.id)) continue;
    try { const x = luaParse(v.preview); if (typeof x === "string") known.add(x); } catch { /* skip */ }
  }
  const listId = "fonts-" + o.key;
  return h("form", { class: "custom", onsubmit: ev => {
      ev.preventDefault();
      const name = (S.ctl[k] ?? cur ?? "").trim();
      if (!name) { S.valMsg[id] = { ok: false, text: t("podaj nazwę czcionki") }; return render(); }
      ctlSave(id, name, k);
    } },
    h("input", { type: "text", list: listId, value: S.ctl[k] ?? (typeof cur === "string" ? cur : ""), "data-fk": k,
      "aria-label": o.label, placeholder: t("nazwa czcionki, np. Noto Serif"),
      oninput: ev => { S.ctl[k] = ev.target.value; pvCand(id, ev.target.value.trim() || undefined); } }),
    h("datalist", { id: listId }, [...known].sort().map(f => h("option", { value: f }))),
    h("button", { type: "submit", disabled }, t("Ustaw")));
}

// Style tweaks: a set of id -> true. Unchecking removes the key; unknown ids are left untouched.
function tweaksCtl(o, id, cur, disabled) {
  const on = cur instanceof Map ? cur : new Map();
  const set = (tid, val) => {
    const next = new Map(on);
    if (val) next.set(tid, true); else next.delete(tid);
    ctlSave(id, next, id + "~" + tid);
  };
  const cats = new Map();
  for (const tw of KOMAP.tweaks) {
    const top = tw.cat ? tw.cat.split(" › ")[0] : "—";
    (cats.get(top) || cats.set(top, []).get(top)).push(tw);
  }
  const knownIds = new Set(KOMAP.tweaks.map(tw => tw.id));
  const extra = [...on.keys()].filter(k => typeof k === "string" && !knownIds.has(k));
  const toggled = tk => { const next = new Map(on); if (on.get(tk) === true) next.delete(tk); else next.set(tk, true); return next; };
  const item = (tk, label, desc, sub) => h("label", { class: "tweak", title: desc || null, ...pvHover(id, toggled(tk)) },
    h("input", { type: "checkbox", checked: on.get(tk) === true, disabled, "data-fk": id + "~" + tk,
      onchange: ev => set(tk, ev.target.checked) }),
    h("span", {}, label, sub && h("span", { class: "muted small" }, " · " + sub)));
  // TASK-32: enabled tweaks on top (with "×"), all 120 in a collapsed category list
  const known = new Map(KOMAP.tweaks.map(tw => [tw.id, tw]));
  const order = new Map(KOMAP.tweaks.map((tw, i) => [tw.id, i]));
  const enabled = [...on.keys()].filter(k => on.get(k) === true)
    .sort((a, b) => (order.has(a) ? order.get(a) : 1e6) - (order.has(b) ? order.get(b) : 1e6) || String(a).localeCompare(String(b)));
  const enabledRow = tid => {
    const tw = known.get(tid);
    const title = tw ? tw.title : tid, sub = tw && tw.cat ? tw.cat.split(" › ").join(" › ") : t("spoza KOReadera %1", KOMAP.version);
    return h("div", { class: "twr", ...pvHover(id, toggled(tid)) },
      h("span", { class: "grow" }, title, h("span", { class: "muted small" }, " · " + sub)),
      h("button", { type: "button", class: "twx", disabled, "aria-label": t("Wyłącz: %1", title), title: t("Wyłącz"), "data-fk": id + "~" + tid, onclick: () => set(tid, false) }, "×"));
  };
  const allOpen = !!S.valOpen["tw:all"];
  return h("div", { class: "tweaks" },
    h("div", { class: "twon" },
      h("p", { class: "muted small", style: "margin:2px 0 4px" }, enabled.length ? t("Włączone wspólnie (%1)", enabled.length) : t("Żadna poprawka nie jest włączona wspólnie.")),
      enabled.map(enabledRow)),
    h("details", { class: "twall", open: allOpen || null, ontoggle: ev => { S.valOpen["tw:all"] = ev.target.open; } },
      h("summary", {}, t("Wszystkie poprawki (%1)", KOMAP.tweaks.length)),
      [...cats].map(([cat, list]) => {
        const n = list.filter(tw => on.get(tw.id) === true).length;
        const ok = "tw:" + cat;
        return h("details", { open: !!S.valOpen[ok] || null, ontoggle: ev => { S.valOpen[ok] = ev.target.open; } },
          h("summary", {}, cat, n > 0 && h("span", { class: "cnt" }, String(n))),
          list.map(tw => item(tw.id, tw.title, tw.desc, tw.cat.includes(" › ") ? tw.cat.split(" › ").slice(1).join(" › ") : null)));
      })),
    extra.length > 0 && h("details", { open: !!S.valOpen["tw:?"] || null, ontoggle: ev => { S.valOpen["tw:?"] = ev.target.open; } },
      h("summary", {}, t("Spoza KOReadera %1", KOMAP.version), h("span", { class: "cnt" }, String(extra.length))),
      extra.map(tk => item(tk, tk, t("Poprawka użytkownika albo z innej wersji KOReadera")))));
}

// Footer: a settings table - switches for known fields, the rest stays unchanged.
function flagsCtl(o, id, cur, disabled) {
  const fm = cur instanceof Map ? cur : new Map();
  const put = (k, val, fk) => { const next = new Map(fm); next.set(k, val); ctlSave(id, next, fk); };
  return h("div", { class: "flags" },
    o.flags.filter(f => fm.has(f.k)).map(f => {
      const val = fm.get(f.k) === true;
      return h("div", { class: "flag", ...pvHover(id, new Map(fm).set(f.k, !val)) },
        switchCtl(f.label, f.invert ? !val : val, c => put(f.k, f.invert ? !c : c, id + "~" + f.k), id + "~" + f.k, disabled),
        h("span", {}, f.label));
    }),
    (o.nums || []).filter(n => typeof fm.get(n.k) === "number").map(n => h("form", { class: "custom", onsubmit: ev => {
        ev.preventDefault();
        const a = numValue(S.ctl[id + "~" + n.k] ?? fm.get(n.k), n);
        if (a.err) { S.valMsg[id] = { ok: false, text: a.err }; return render(); }
        put(n.k, a.n, id + "~" + n.k);
      } }, numField(id, n.k, n, fm.get(n.k), n.label), h("button", { type: "submit", disabled }, t("Ustaw")))));
}

function control(o, id, cv) {
  const disabled = S.valBusy === id;
  const cur = cv.value;
  if (cv.state === "loading") return h("p", { class: "muted small" }, t("Wczytuję…"));
  if (cv.state === "bad") return h("p", { class: "muted small" }, t("Tej wartości nie da się tu pokazać — zobacz „Zaawansowane”."));
  // We edit tables (footer, tweaks) only when a shared value already exists:
  // a partial table would overwrite KOReader's defaults on the reader.
  if ((o.kind === "flags" || o.kind === "tweaks") && cv.state === "absent")
    return h("p", { class: "muted small" }, t("Brak wspólnej wartości — pojawi się po pierwszej synchronizacji czytnika z włączoną grupą."));
  switch (o.kind) {
    case "switch":
      return switchCtl(o.label, luaSame(cur ?? o.default, o.on), c => ctlSave(id, c ? o.on : o.off, id + "~s"), id + "~s", disabled,
        pvHover(id, luaSame(cur ?? o.default, o.on) ? o.off : o.on));
    case "bool":
      return switchCtl(o.label, (cur ?? o.default) === true, c => ctlSave(id, c, id + "~s"), id + "~s", disabled);
    case "choice": {
      const shown = cur ?? o.default;
      const known = o.values.some(p => luaSame(p, shown));
      return h("div", { class: "choice" },
        o.values.length > 0 && segmented(o, id, shown, disabled),
        !known && shown != null && o.values.length > 0 && h("span", { class: "own" }, t("własna: %1", fmtValue(o, shown))),
        o.custom && customEditor(o, id, shown, disabled));
    }
    case "text": return textCtl(o, id, cur, disabled);
    case "font": return fontCtl(o, id, cur, disabled);
    case "tweaks": return tweaksCtl(o, id, cur, disabled);
    case "flags": return flagsCtl(o, id, cur, disabled);
  }
  return null;
}

// Description from KOReader: blocks (string = paragraph, array = list). The first block
// is always visible, the rest under "więcej" (more) - no <details> triangles.
function helpText(o, id) {
  if (!o.help || !o.help.length) return null;
  const block = b => Array.isArray(b) ? h("ul", {}, b.map(x => h("li", {}, x))) : h("p", {}, b);
  const k = "help:" + id, open = !!S.valOpen[k], rest = o.help.slice(1);
  return h("div", { class: "shelp", id: "help-" + id },
    block(o.help[0]),
    rest.length > 0 && open && rest.map(block),
    rest.length > 0 && h("button", { type: "button", class: "more", "aria-expanded": String(open),
      onclick: ev => { ev.stopPropagation(); S.valOpen[k] = !open; render(); } }, open ? t("mniej") : t("więcej")));
}

// TASK-32: a collapsed row is a dot (● shared, ○ unset), the name and value as text;
// the description, control and source expand under it (one open at a time: S.valEx).
// Section tables (footer, tweaks) always stay expanded.
function valueText(o, cv) {
  if (cv.state === "loading") return "…";
  if (cv.state === "bad") return t("nie do pokazania");
  const x = cv.state === "ok" ? cv.value : (o.kind === "bool" ? false : o.default);
  if (x === undefined || x === null) return "—";
  if (o.kind === "switch") return luaSame(x, o.on) ? t("włączone") : t("wyłączone");
  if (o.kind === "bool") return x === true ? t("włączone") : t("wyłączone");
  const fv = fmtValue(o, x);
  return o.unit && /^[-+−]?\d/.test(fv) && !fv.includes(o.unit) ? fv + " " + o.unit : fv; // the unit only for numbers, not for "średni" (medium)/"brak" (none)
}

// Readers that will NOT get the setting because its group is off (off by default
// are e.g. "Rozmiar czcionki", "Marginesy" and "Wybór czcionek").
function devLacking(id, devices) {
  const g = groupOfId(id);
  return g ? devices.filter(d => d.groups && d.groups[g] === false) : [];
}
// Readers selected on the "Pokaż dla" bar; with a single reader always that one.
function devPicked() {
  const ds = S.state.devices;
  return ds.length === 1 ? ds : ds.filter(d => d.id === S.valDev);
}

function settingMeta(o, id, v, cv, def) {
  const set = cv.state !== "absent";
  return h("div", { class: "meta" },
    set ? t("z: %1 · %2", v.from || t("urządzenia, które już usunięto"), ago(v.t)) : (def != null ? t("domyślnie: %1", def) : t("nie ustawiono")),
    set && h("button", { type: "button", class: "linkish", disabled: S.valBusy === id,
      onclick: ev => { ev.stopPropagation(); ctlReset(id, o.label); } }, t("usuń")));
}

function lackNote(id) {
  const lack = devLacking(id, S.state.devices);
  if (!lack.length) return null;
  const g = catalogGroup(groupOfId(id));
  return h("p", { class: "lack small" },
    t("%1 %2 tego: grupa „%3” jest wyłączona. ", lack.map(d => d.name).join(", "), lack.length > 1 ? t("nie dostaną") : t("nie dostanie"), g ? g.name : groupOfId(id)),
    t("Możesz ustawić wartość — zapisze się, ale nie rozpropaguje na "), lack.length > 1 ? t("te czytniki") : t("ten czytnik"), ". ",
    h("button", { type: "button", class: "linkish", onclick: () => showTab("grupy") }, t("Włącz w „Co synchronizować”")));
}

function settingRow(o, id, v, secLabel) {
  const cv = currentValue(v);
  const set = cv.state !== "absent";
  // one table per section (footer, tweaks) - without a repeated name, always expanded
  const wide = (o.kind === "flags" || o.kind === "tweaks") && o.label === secLabel;
  const def = o.default !== undefined ? fmtValue(o, o.default) : null;
  const dim = devLacking(id, devPicked()).length > 0;
  const cls = "srow" + (S.valSel === id ? " sel" : "") + (set ? "" : " absent") + (wide ? " wide" : "") + (dim ? " dim" : "");
  if (wide) {
    return h("div", { class: cls, "data-id": id, "aria-label": o.label, onfocusin: () => valSelect(id), onclick: () => valSelect(id) },
      h("div", { class: "sc" }, rgSharedBadge(id), control(o, id, cv), lackNote(id), settingMeta(o, id, v, cv, def), valMsgFor(id)));
  }
  const open = S.valEx === id;
  const text = valueText(o, cv) + (set ? "" : t(" (domyślnie)"));
  return h("div", { class: cls + (open ? " open" : ""), "data-id": id },
    h("button", { type: "button", class: "srow-h", "aria-expanded": String(open), "aria-controls": "sb-" + id, "data-fk": id + "~h",
        title: set ? t("z: %1 · %2", v.from || t("urządzenia, które już usunięto"), ago(v.t)) : null,
        onclick: () => {
          S.valEx = open ? null : id;
          if (!open) valSelect(id);
          render();
          app.querySelector(`[data-fk="${CSS.escape(id + "~h")}"]`)?.focus();
        } },
      h("span", { class: "sdot " + (set ? "on" : "off"), role: "img", "aria-label": set ? t("wspólne") : t("nieustawione") }),
      h("span", { class: "sname" }, o.label),
      rgSharedBadge(id),
      dim && h("span", { class: "slack" }, t("nie dostaje")),
      h("span", { class: "sval" + (set ? "" : " def") }, text),
      h("span", { class: "chev", "aria-hidden": "true" })),
    open && h("div", { class: "srow-b", id: "sb-" + id, onfocusin: () => valSelect(id) },
      h("div", { class: "srow-bc" },
        helpText(o, id),
        h("div", { class: "sc" }, control(o, id, cv), lackNote(id), settingMeta(o, id, v, cv, def), valMsgFor(id))),
      pvThumb(o, id)));
}

// "Po" thumbnail in the open row (TASK-32): a snapshot of the same page the preview panel draws (the "Po" frame,
// after footnotes and the status bar are laid out), shrunk to about 150 px. Only for page-look settings and only
// when the preview is on that setting; it does not replace the page preview (modes, screen, pages stay in its panel).
// The preview frame reloads on every value change, so the thumbnail is refreshed by that frame's load event.
const PV_THUMB_W = 150;
let pvThumbCache = null, pvThumbObs = null;
function pvThumb(o, id) {
  if (typeof Preview === "undefined" || !PV_SECTIONS.has(o.section) || !pvAvail() || !Preview.isOpen() || Preview.current() !== id) return null;
  const fig = h("figure", { class: "pvthumb", "aria-hidden": "true", "data-id": id, title: t("Miniatura strony po zmianie — pełny podgląd jest obok") },
    h("div", { class: "pvthumb-s" }), h("figcaption", {}, t("Po")));
  pvThumbPaint(fig);
  return fig;
}
function pvThumbPaint(fig) {
  const box = fig.querySelector(".pvthumb-s"), id = fig.dataset.id;
  const src = document.querySelector('#pv-stage [data-w="po"] iframe');
  let snap = null;
  try {
    const d = src && src._pv && src.contentDocument;
    if (d && d.body && d.querySelector(".pages")) {
      snap = { id, html: "<!doctype html>" + d.documentElement.outerHTML, w: parseFloat(src.style.width), h: parseFloat(src.style.height) };
      pvThumbCache = snap;
    }
  } catch { snap = null; }
  if (!snap && pvThumbCache && pvThumbCache.id === id) snap = pvThumbCache; // the frame is still loading: the last snapshot of this setting
  if (!snap || !(snap.w > 0) || !(snap.h > 0)) { fig.hidden = true; return; }
  fig.hidden = false;
  const k = Math.min(1, PV_THUMB_W / snap.w);
  box.style.width = Math.floor(snap.w * k) + "px"; box.style.height = Math.floor(snap.h * k) + "px";
  let fr = box.firstChild;
  if (!fr) { fr = h("iframe", { sandbox: "allow-same-origin", tabindex: "-1", title: "" }); box.append(fr); }
  fr.style.width = snap.w + "px"; fr.style.height = snap.h + "px"; fr.style.transform = `scale(${k})`;
  if (fr._html !== snap.html) { fr._html = snap.html; fr.srcdoc = snap.html; }
}
function pvThumbSync() { for (const fig of app.querySelectorAll(".pvthumb")) pvThumbPaint(fig); }
// preview frames are created and destroyed outside render() (mode change); we observe the scene and hook into each one's load
function pvThumbWatch() {
  const stage = document.getElementById("pv-stage");
  if (!stage) return;
  if (!pvThumbObs || pvThumbObs._stage !== stage) {
    if (pvThumbObs) pvThumbObs.disconnect();
    pvThumbObs = new MutationObserver(() => pvThumbWatch());
    pvThumbObs._stage = stage;
    pvThumbObs.observe(stage, { childList: true });
  }
  for (const fr of stage.querySelectorAll("iframe")) if (!fr._kgw) { fr._kgw = true; fr.addEventListener("load", pvThumbSync); }
  pvThumbSync();
}

// "Pokaż dla": a row of reader chips just above the settings list (TASK-32) - where it filters. Choosing a reader
// dims the settings that reader will not get. The chips wrap, so they hold any number of readers.
function deviceBar(mapped, byId) {
  const ds = S.state.devices;
  if (ds.length === 0) return null;
  if (S.valDev && !ds.some(d => d.id === S.valDev)) S.valDev = null;
  const pick = ds.length === 1 ? ds[0] : ds.find(d => d.id === S.valDev);
  const n = (list) => [...mapped].filter(id => byId.get(id) && !byId.get(id).deleted && devLacking(id, list).length > 0).length;
  const chip = (d) => {
    const on = d ? d.id === pick?.id : !pick;
    return h("button", { type: "button", class: "gtok" + (on ? " on" : ""), "aria-pressed": String(on), "data-fk": "dev~" + (d ? d.id : "all"),
      onclick: () => { S.valDev = d ? d.id : null; render(); app.querySelector(`[data-fk="${CSS.escape("dev~" + (d ? d.id : "all"))}"]`)?.focus(); } },
      d ? d.name : t("Wszystkie"));
  };
  const k = pick ? n([pick]) : n(ds);
  const note = pick
    ? (k > 0 ? t("%1 nie dostaje %2 %3 (grupa wyłączona)", pick.name, k, tp(k, "ustawienie", "ustawienia", "ustawień")) : t("%1 dostaje wszystkie ustawione wartości", pick.name))
    : (k > 0 ? t("%1 %2 na każdy czytnik — wybierz czytnik, żeby zobaczyć które", k, tp(k, "ustawienie nie trafia", "ustawienia nie trafiają", "ustawień nie trafia")) : t("Każdy czytnik dostaje wszystkie ustawione wartości"));
  return h("div", { class: "devbar devchips" },
    h("span", { class: "muted small" }, t("Pokaż dla:")),
    h("div", { class: "toks", role: "group", "aria-label": t("Pokaż dla czytnika") }, (ds.length > 1 ? [chip(null)] : []).concat(ds.map(chip))),
    h("span", { class: "small " + (k > 0 ? "lack" : "muted") }, note));
}

// ---- search (TASK-32): setting names and descriptions, style tweaks (title, description, category), status-bar flags.
// Comparison ignores case and diacritics; every word of the query must match.
const searchNorm = s => String(s).toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/ł/g, "l");
const SEARCH_MAX_TWEAKS = 30;

function searchHits(q) {
  const words = searchNorm(q).split(/\s+/).filter(Boolean);
  if (!words.length || !KOMAP) return null;
  const all = hay => { const h = searchNorm(hay); return words.every(w => h.includes(w)); };
  const hits = [];
  const byName = x => all(x.kind === "tweak" ? x.t.title : x.kind === "flag" ? x.f.label : x.o.label) ? 0 : 1; // matches in the name before matches in the description
  for (const sec of KOMAP.sections) {
    for (const o of KOMAP.opts.filter(x => x.section === sec.id)) {
      const id = idFor(o.file, o.key);
      if (!id) continue;
      if (o.kind === "tweaks") {
        for (const t of KOMAP.tweaks) if (all(`${t.title} ${t.desc || ""} ${t.cat || ""}`)) hits.push({ kind: "tweak", o, id, t, sec });
      } else if (o.kind === "flags") {
        for (const f of o.flags) if (all(f.label)) hits.push({ kind: "flag", o, id, f, sec });
      } else if (all(`${o.label} ${(o.help || []).flat().join(" ")}`)) hits.push({ kind: "opt", o, id, sec });
    }
  }
  return hits.map((x, i) => [byName(x), i, x]).sort((a, b) => a[0] - b[0] || a[1] - b[1]).map(a => a[2]);
}

// A style tweak as a search result: the switch works as in the tweaks table (ctlSave on the whole table).
function tweakHit(h_, byId) {
  const { o, id, t: tw } = h_, cv = currentValue(byId.get(id));
  const editable = cv.state === "ok" && cv.value instanceof Map;
  const on = editable ? cv.value : new Map();
  const sub = tw.cat ? tw.cat.split(" › ").join(" › ") : null;
  const next = () => { const m = new Map(on); if (on.get(tw.id) === true) m.delete(tw.id); else m.set(tw.id, true); return m; };
  return h("label", { class: "tweak", title: tw.desc || null, ...pvHover(id, next()) },
    h("input", { type: "checkbox", checked: on.get(tw.id) === true, disabled: !editable || S.valBusy === id, "data-fk": id + "~" + tw.id,
      onchange: ev => ctlSave(id, (() => { const m = new Map(on); if (ev.target.checked) m.set(tw.id, true); else m.delete(tw.id); return m; })(), id + "~" + tw.id) }),
    h("span", {}, tw.title, sub && h("span", { class: "muted small" }, " · " + sub),
      !editable && h("span", { class: "muted small" }, t(" · brak wspólnej wartości"))));
}

function flagHit(h_, byId) {
  const { o, id, f } = h_, cv = currentValue(byId.get(id));
  const fm = cv.state === "ok" && cv.value instanceof Map ? cv.value : null;
  if (!fm || !fm.has(f.k)) return h("div", { class: "flag muted" }, h("span", {}, f.label, t(" · brak wspólnej wartości")));
  const val = fm.get(f.k) === true;
  return h("div", { class: "flag", ...pvHover(id, new Map(fm).set(f.k, !val)) },
    switchCtl(f.label, f.invert ? !val : val, c => ctlSave(id, new Map(fm).set(f.k, f.invert ? !c : c), id + "~" + f.k), id + "~" + f.k, S.valBusy === id),
    h("span", {}, f.label));
}

function findBar() {
  return h("div", { class: "vfind" },
    h("input", { type: "search", id: "f-valq", "aria-label": t("Szukaj ustawienia"), placeholder: t("Szukaj ustawienia…"), value: S.valQ,
      oninput: ev => {
        const pos = ev.target.selectionStart;
        S.valQ = ev.target.value; render();
        const el = document.getElementById("f-valq");
        if (el) { el.focus(); el.setSelectionRange(pos, pos); }
      } }),
    S.valQ && h("button", { type: "button", onclick: () => { S.valQ = ""; render(); document.getElementById("f-valq")?.focus(); } }, t("Wyczyść")));
}

// Results replace the sections (the same rows cannot stand twice with the same expansion id).
// Grouped by section with a counter ("Układ strony · 3"); the section label is not repeated at every result (TASK-32).
function searchResults(hits, byId) {
  const shown = [], tw = hits.filter(x => x.kind === "tweak");
  let skipped = 0;
  for (const x of hits) {
    if (x.kind === "tweak" && tw.indexOf(x) >= SEARCH_MAX_TWEAKS) { skipped++; continue; }
    shown.push(x);
  }
  const groups = new Map();
  for (const x of hits) {
    if (!groups.has(x.sec.id)) groups.set(x.sec.id, { sec: x.sec, n: 0, items: [] });
    groups.get(x.sec.id).n++;
  }
  for (const x of shown) groups.get(x.sec.id).items.push(x);
  return h("section", { class: "card sgroup", "aria-label": t("Wyniki szukania") },
    h("h2", {}, t("Trafienia (%1)", hits.length)),
    hits.length === 0 && h("p", { class: "muted" }, t("Nic nie pasuje do „%1”.", S.valQ.trim())),
    [...groups.values()].map(g => h("div", { class: "hitgrp" },
      h("h3", { class: "hitgrp-h" }, g.sec.label, h("span", { class: "muted" }, " · " + g.n)),
      g.items.map(x => h("div", { class: "hit" },
        x.kind === "opt" ? settingRow(x.o, x.id, byId.get(x.id), null) : x.kind === "tweak" ? tweakHit(x, byId) : flagHit(x, byId))))),
    skipped > 0 && h("p", { class: "muted small" }, t("… i %1 %2 — zawęź szukanie.", skipped, tp(skipped, "poprawka więcej", "poprawki więcej", "poprawek więcej"))));
}

// Section counter in the index: [set, all]. Tweaks and flags count enabled items, not the row.
function sectionCount(opts, byId) {
  let n = 0, total = 0;
  for (const o of opts) {
    const id = idFor(o.file, o.key);
    const cv = id ? currentValue(byId.get(id)) : { state: "absent" };
    if (o.kind === "tweaks") { total += KOMAP.tweaks.length; if (cv.state === "ok" && cv.value instanceof Map) n += KOMAP.tweaks.filter(t => cv.value.get(t.id) === true).length; }
    else if (o.kind === "flags") { total += o.flags.length; if (cv.state === "ok" && cv.value instanceof Map) n += o.flags.filter(f => cv.value.get(f.k) === true).length; }
    else { total += 1; if (cv.state !== "absent") n += 1; }
  }
  return [n, total];
}

// Section index (TASK-32): one horizontally scrolling row of tabs above the list; the list gets the full column width.
// Edges beyond which there are more tabs are hinted by the ‹ and › marks (secShadows); the active tab is revealed after selection.
let secReveal = false;
function sectionTabs(secs, cur) {
  const pick = id => { S.valSec = id; S.valEx = null; secReveal = true; render(); app.querySelector(`[data-fk="${CSS.escape("sec~" + id)}"]`)?.focus({ preventScroll: true }); };
  const lbl = ([n, t]) => `${n}/${t}`;
  return h("div", { class: "sectabs-wrap" },
    h("nav", { class: "sectabs", "aria-label": t("Sekcje ustawień") }, secs.map((x, i) => [
      x.plug && !secs[i - 1]?.plug && h("span", { class: "sectabs-h", "aria-hidden": "true" }, t("Wtyczki")),
      h("button", { type: "button", class: "sectab" + (x.count[0] === 0 ? " zero" : ""), "aria-current": x.sec.id === cur.sec.id ? "true" : null, "data-fk": "sec~" + x.sec.id,
        onclick: () => pick(x.sec.id),
        title: t("%1 z %2 ustawionych wspólnie", x.count[0], x.count[1]) },
        x.plug ? h("span", { class: "sr" }, t("Wtyczka") + " ") : null, x.sec.label, h("small", {}, lbl(x.count)))])),
    h("span", { class: "sectabs-l", "aria-hidden": "true" }, "‹"),
    h("span", { class: "sectabs-r", "aria-hidden": "true" }, "›"));
}
function secShadows(wrap) {
  const sc = wrap.querySelector(".sectabs");
  if (!sc) return;
  wrap.classList.toggle("st-l", sc.scrollLeft > 2);
  wrap.classList.toggle("st-r", sc.scrollLeft + sc.clientWidth < sc.scrollWidth - 2);
}
document.addEventListener("scroll", ev => { const sc = ev.target; if (sc.classList && sc.classList.contains("sectabs")) secShadows(sc.parentElement); }, true);
window.addEventListener("resize", () => { for (const w of document.querySelectorAll(".sectabs-wrap")) secShadows(w); });

// The section's settings list in two blocks (TASK-32): "Ustawione wspólnie" (set in common) on top, "Zostaje domyślne" (stays default) collapsed.
// Adding a setting from the defaults block is the same row (after saving it moves up by itself). When nothing is set,
// the defaults block is expanded so the section does not look empty.
function valBlocks(secId, items) {
  const set = items.filter(x => x.set), def = items.filter(x => !x.set);
  const key = "def:" + secId, open = S.valOpen[key] ?? set.length === 0;
  return [
    set.length > 0 && h("div", { class: "vblock" },
      h("h3", { class: "vblock-h" }, t("Ustawione wspólnie"), h("span", { class: "muted" }, " · " + set.length)),
      set.map(x => x.el)),
    set.length === 0 && def.length > 0 && h("p", { class: "muted small vblock-none" }, t("W tej sekcji nic nie jest ustawione wspólnie — czytniki zostają przy swoich wartościach.")),
    def.length > 0 && h("details", { class: "vblock vdef", open: open || null, ontoggle: ev => { S.valOpen[key] = ev.target.open; } },
      h("summary", {}, t("Zostaje domyślne"), h("span", { class: "muted" }, " · " + def.length)),
      def.map(x => x.el)),
  ];
}

function valuesTab() {
  // Secret groups (accounts/credentials) live only in the "Konta" tab (TASK-21 AC1).
  const catalog = S.state.catalog.filter(g => !g.secret);
  const secretGroups = new Set(S.state.catalog.filter(g => g.secret).map(g => g.id));
  const values = S.state.values.filter(v => !secretGroups.has(v.group));
  const byId = new Map(values.map(v => [v.id, v]));
  const hasKO = !!KOMAP;
  const mapped = new Set();
  // Sections: we build rows for all (the badge and the "Zaawansowane" counter count from `mapped`), but show one (index, TASK-32).
  const secs = hasKO ? KOMAP.sections.map(sec => {
    const opts = KOMAP.opts.filter(o => o.section === sec.id);
    const rows = opts.map(o => {
      const id = idFor(o.file, o.key);
      if (!id) return null;
      mapped.add(id);
      return { el: settingRow(o, id, byId.get(id), sec.label), set: currentValue(byId.get(id)).state !== "absent" };
    }).filter(Boolean);
    return rows.length ? { sec, rows, count: sectionCount(opts, byId) } : null;
  }).filter(Boolean) : [];
  secs.push(...pluginSections(byId));
  const curSec = secs.find(x => x.sec.id === S.valSec) || secs[0];
  const sections = curSec && h("div", { class: "valwrap" },
    sectionTabs(secs, curSec),
    deviceBar(mapped, byId),
    curSec.plug ? h("div", { class: "valmain plugsec" }, curSec.body())
      : h("section", { class: "card sgroup valmain", "aria-label": curSec.sec.label }, h("h2", {}, curSec.sec.label), valBlocks(curSec.sec.id, curSec.rows)));
  // the KOPad padmap has its own editor in the KOPad section (TASK-26, TASK-74); here
  // it stays only as a raw value in "Zaawansowane" but does not count toward the badge
  if (typeof Padmap !== "undefined") mapped.add(Padmap.ID);
  // Rosetta settings also have their own section (TASK-40)
  for (const o of ROSETTA_OPTS) { const id = idFor(ROSETTA_FILE, o.key); if (id) mapped.add(id); }
  // ...and the AI Assistant (TASK-47)
  for (const o of ASSISTANT_OPTS) { const id = idFor(ASSISTANT_FILE, o.key); if (id) mapped.add(id); }
  const unmapped = values.filter(v => !v.deleted && !mapped.has(v.id)).length;
  const hits = searchHits(S.valQ);
  return h("section", {},
    rgScopeNote(),
    hits ? [deviceBar(mapped, byId), searchResults(hits, byId)] : sections,
    h("details", { class: "card adv", open: S.valAdv || null, ontoggle: ev => { S.valAdv = ev.target.open; } },
      h("summary", {}, t("Zaawansowane: wszystkie wartości w surowej postaci"),
        unmapped > 0 && h("span", { class: "cnt", title: t("wartości spoza mapy KOReadera") }, String(unmapped))),
      h("p", { class: "muted small" }, t("Wszystkie wspólne wartości z identyfikatorami plików i kluczy, także te, których nie ma w mapie nazw KOReadera. Zmiana tutaj działa tak, jakby zrobiono ją na innym czytniku.")),
      advancedValues(catalog, values)),
    hasKO && h("p", { class: "muted small kover" },
      t("Nazwy i opisy: KOReader %1, tłumaczenie polskie (koreader-translations %2).", KOMAP.version, KOMAP.l10n.slice(0, 7))));
}

// ------------------------------------------------ gamepad: KOPad button mapping (TASK-25)
//
// Shared value settings/kopad.lua|padmap (PC-011, PC-014): overrides relative to
// the default layout mapping (`layouts`: button -> role) and relative to the default
// in-reading role actions (`actions`: role -> action, TASK-27) and the quick-action wheel under
// the right stick (`quick`: set -> direction -> action, PC-021, kopad TASK-26). The logic (reading,
// effective mapping, diffs, literal assembly) is in web/padmap.js and tested
// in node; here only the DOM.
// The layout editing draft lives in S.pad.drafts, the action draft in S.pad.actDraft, the wheel draft in
// S.pad.qDraft - they survive re-renders from state refresh. All three tabs
// save THE SAME value, so every save assembles the literal from fresh server state
// and preserves the other saved parts (and none touches others' unsaved drafts).

// State of the saved value: {state: "loading"|"absent"|"ok"|"bad", layouts, reason}
function padSaved() {
  const v = S.state.values.find(x => x.id === Padmap.ID);
  const cv = currentValue(v);
  if (cv.state === "loading") return { state: "loading", layouts: {}, actions: {}, quick: {} };
  if (cv.state === "absent") return { state: "absent", layouts: {}, actions: {}, quick: {} };
  if (cv.state === "bad") return { state: "bad", reason: t("zapisu nie da się odczytać") };
  return Padmap.fromValue(cv.value);
}

// Layouts we build the save on; null = the value is unreadable and we did not start from scratch.
function padBase(saved) {
  if (saved.state === "ok" || saved.state === "absent") return saved.layouts;
  return S.pad.fresh ? {} : null;
}

// Saved action overrides (role -> action); with "zacznij od zera" (start from scratch) empty.
function padSavedActions(saved) {
  return saved.state === "ok" || saved.state === "absent" ? (saved.actions || {}) : {};
}

// Saved wheel overrides (set -> direction -> action); with "zacznij od zera" empty.
function padSavedQuick(saved) {
  return saved.state === "ok" || saved.state === "absent" ? (saved.quick || {}) : {};
}

// Effective actions to display: the draft (not yet saved) or saved + defaults.
// Role labels in both cards are computed from them, so they do not lie after rearranging.
function padActs(saved) {
  return S.pad.actDraft || Padmap.effectiveActions(padSavedActions(saved));
}

function padSvg(layout, map, acts) {
  const P = Padmap;
  const lab = c => P.printed(layout, c);
  const chg = new Set(P.changed(layout, map));
  const g = (c, shape, text) => `<g class="pctl${chg.has(c) ? " chg" : ""}" data-ctl="${c}">${shape}${text}</g>`;
  const rect = (x, y, w, hh) => `<rect x="${x}" y="${y}" width="${w}" height="${hh}" rx="6"/>`;
  const circ = (x, y, r) => `<circle cx="${x}" cy="${y}" r="${r}"/>`;
  const txt = (x, y, t, cls) => `<text x="${x}" y="${y}"${cls ? ` class="${cls}"` : ""}>${t}</text>`;
  const svg = `<svg viewBox="0 0 360 232" class="padsvg" role="img" aria-label="${P.describe(layout, map, acts).replace(/"/g, "&quot;")}">
<path class="pbody" d="M92 70H268C300 70 318 96 332 150C342 190 338 212 316 214C296 216 286 196 270 176C260 164 252 160 236 160H124C108 160 100 164 90 176C74 196 64 216 44 214C22 212 18 190 28 150C42 96 60 70 92 70Z"/>
<g class="pdeco">${circ(92, 108, 17)}${circ(92, 108, 7)}${circ(222, 142, 14)}${circ(222, 142, 6)}<path d="M130 130v24M118 142h24"/></g>
${g("ltrigger", rect(58, 20, 56, 20), txt(86, 31, lab("ltrigger")))}
${g("rtrigger", rect(246, 20, 56, 20), txt(274, 31, lab("rtrigger")))}
${g("lshoulder", rect(50, 45, 72, 17), txt(86, 54, lab("lshoulder")))}
${g("rshoulder", rect(238, 45, 72, 17), txt(274, 54, lab("rshoulder")))}
${g("back", circ(150, 98, 9), txt(150, 120, lab("back"), "sm"))}
${g("start", circ(210, 98, 9), txt(210, 120, lab("start"), "sm"))}
${g("north", circ(270, 86, 11), txt(270, 86, lab("north"), "face"))}
${g("south", circ(270, 128, 11), txt(270, 128, lab("south"), "face"))}
${g("west", circ(249, 107, 11), txt(249, 107, lab("west"), "face"))}
${g("east", circ(291, 107, 11), txt(291, 107, lab("east"), "face"))}
</svg>`;
  const holder = h("div", { class: "padsvgbox" });
  holder.innerHTML = svg; // only constant labels from padmap.js, no server data
  const el = holder.firstChild;
  // a click on a control in the silhouette moves focus to its list (keyboard and screen reader have the select)
  for (const node of el.querySelectorAll("[data-ctl]")) {
    node.addEventListener("click", () => document.getElementById(`padsel-${layout}-${node.dataset.ctl}`)?.focus());
  }
  return el;
}

// A row under the cursor or with focus lights the matching button on the diagram (TASK-41). Just a class marker,
// no render(), so it does not interrupt editing; the shape (a thicker outline) carries it also without colour.
function padHl(c, on) { document.querySelector(`.padsvg [data-ctl="${c}"]`)?.classList.toggle("hl", on); }

function padRow(layout, c, map, acts) {
  const P = Padmap, id = `padsel-${layout}-${c}`;
  const def = P.defaultMap(layout)[c], changed = map[c] !== def;
  return h("div", { class: "padrow" + (changed ? " chg" : ""),
    onmouseenter: () => padHl(c, true), onmouseleave: () => padHl(c, false),
    onfocusin: () => padHl(c, true), onfocusout: () => padHl(c, false) },
    h("label", { for: id },
      h("span", { class: "pk" }, P.printed(layout, c)),
      h("span", { class: "muted small" }, P.POSITIONS[c])),
    h("select", { id, onchange: ev => { S.pad.drafts[layout] = { ...map, [c]: ev.target.value }; render(); } },
      P.ROLE_IDS.map(r => h("option", { value: r, selected: map[c] === r }, P.roleLabel(r, acts) + (r === def ? t(" — domyślnie") : "")))),
    changed && h("span", { class: "padnote muted small" }, t("● zmienione · domyślnie: ") + P.roleLabel(def, acts) + " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => { S.pad.drafts[layout] = { ...map, [c]: def }; render(); } }, t("↺ przywróć"))));
}

const PAD_LAYOUT_NOTES = {
  xbox: t("Przyciski mają tu te same nazwy co role KOPada."),
  playstation: t("Pozycje jak w Xboksie: ✕ to dolny przycisk (rola A). Różnią się tylko symbole."),
  nintendo: t("Drukowane A jest po prawej, więc domyślnie rola A leży pod prawym przyciskiem (A↔B i X↔Y zamienione względem Xboksa)."),
  valve: t("Pozycje jak w Xboksie, różnią się tylko etykiety (Widok i Menu zamiast Wstecz i Start, L1/R1, L2/R2). Pady Valve mają też tylne przyciski L4/L5/R4/R5, których KOPad nie obsługuje, więc nie da się ich tu przemapować."),
};

function padTablist(base) {
  const ids = Padmap.LAYOUT_IDS;
  return h("div", { class: "tabs", role: "tablist", "aria-label": t("Układ pada") },
    ids.map((id, i) => {
      const sel = S.pad.layout === id;
      const map = S.pad.drafts[id], dirty = !!map && Padmap.differs(base, id, map);
      const n = Padmap.changed(id, map || Padmap.effective(base, id)).length;
      return h("button", {
        type: "button", role: "tab", id: "padtab-" + id, "aria-selected": String(sel),
        "aria-controls": "padpanel", tabindex: sel ? "0" : "-1", class: "tab" + (sel ? " selected" : ""),
        onclick: () => { S.pad.layout = id; S.pad.msg = null; render(); },
        onkeydown: ev => {
          const d = { ArrowRight: 1, ArrowLeft: -1 }[ev.key];
          if (d == null && ev.key !== "Home" && ev.key !== "End") return;
          ev.preventDefault();
          const nid = ids[ev.key === "Home" ? 0 : ev.key === "End" ? ids.length - 1 : (i + d + ids.length) % ids.length];
          S.pad.layout = nid; S.pad.msg = null; render();
          document.getElementById("padtab-" + nid)?.focus();
        },
      }, Padmap.LAYOUT_SHORT[id],
        n > 0 && h("span", { class: "cnt", title: t("%1 z 10 kontrolek zmienionych względem domyślnych", n) }, String(n)),
        dirty && h("span", { class: "dirty", title: t("niezapisane zmiany") }, "●", h("span", { class: "sr" }, t(" niezapisane zmiany"))));
    }));
}

async function padSave(layout) {
  const P = S.pad, saved = padSaved(), base = padBase(saved);
  const map = P.drafts[layout];
  if (!map || base === null) return;
  // value assembled from FRESH server state: other layouts stay untouched
  const lit = Padmap.toLiteral(Padmap.withLayout(base, layout, map), padSavedActions(saved), padSavedQuick(saved));
  P.busy = true; P.msg = null; render();
  try {
    if (lit === null) {
      if (saved.state !== "absent") await valuesPost({ delete: [Padmap.ID] });
    } else {
      await valuesPost({ set: { [Padmap.ID]: lit } });
    }
    delete P.drafts[layout];
    P.fresh = false;
    P.msg = { ok: true, text: lit === null
      ? t("Zapisane — ani żaden układ, ani żadna akcja nie ma już nadpisań, więc wspólna wartość została usunięta. Czytniki wrócą do domyślnych mapowań.")
      : t("Zapisane — czytniki z włączoną grupą „KOPad” dostaną to przy najbliższej synchronizacji.") };
  } catch (e) {
    P.msg = { ok: false, text: e.message };
  }
  P.busy = false;
  await refresh();
  document.getElementById("padtab-" + layout)?.focus();
}

// Short card intro (TASK-41): one sentence and a link to the "Jak to działa" topic. The "KOPad" group state stays,
// because without it the mapping will not reach the reader.
function padIntro(k) {
  const on = S.state.devices.filter(d => d.groups && d.groups.kopad).map(d => d.name);
  const text = k === 1 ? t("Wybierz układ pada i ustaw rolę każdej kontrolki. Zapisujemy tylko różnice względem domyślnych.")
    : k === 3 ? t("Wychylenie prawej gałki otwiera koło z akcjami: kierunek wskazuje wycinek, A go uruchamia, B zamyka. Puste kierunki znikają z koła.")
    : t("Ustaw, co rola robi podczas czytania. Akcja należy do roli, nie do przycisku.");
  return [
    h("p", { class: "muted small padintro" }, text + " ", h("button", { type: "button", class: "linkbtn", onclick: () => showHow("kopad") }, t("Jak to działa ›"))),
    k === 1 && h("p", { class: "muted small padintro" }, on.length ? t("Grupa „KOPad” jest włączona na: %1.", on.join(", "))
      : t("Grupa „KOPad” nie jest włączona na żadnym urządzeniu — włącz ją w „Co synchronizować”, żeby mapowanie dotarło na czytnik."))];
}

// Content of the "Przyciski" (buttons) tab of the KOPad card (TASK-41: formerly a separate card).
function padmapBody() {
  if (typeof Padmap === "undefined") return null;
  const g = catalogGroup("kopad");
  if (!g || g.secret) return null;
  const P = S.pad, saved = padSaved(), base = padBase(saved), acts = padActs(saved);
  const head = padIntro(1);
  if (saved.state === "loading") return [head, h("p", { class: "muted small" }, t("Wczytuję…"))];
  if (base === null) {
    return [head,
      h("div", { class: "padwarn", role: "alert" },
        h("p", {}, h("strong", {}, t("Zapisana wartość mapowania jest w formacie, którego ten edytor nie rozumie"))),
        h("p", { class: "small" }, t("Powód: %1. Nie zmieniam jej po cichu — możesz ją obejrzeć w Ustawienia czytników → „Zaawansowane” (klucz kopad.lua | padmap) albo zacząć od zera: pierwszy zapis zastąpi dotychczasową wartość.", saved.reason)),
        h("button", { type: "button", onclick: () => { P.fresh = true; P.drafts = {}; P.actDraft = null; P.qDraft = null; render(); } }, t("Zacznij od zera")))];
  }
  const L = P.layout, map = P.drafts[L] || Padmap.effective(base, L);
  const dirty = !!P.drafts[L] && Padmap.differs(base, L, P.drafts[L]);
  const modified = Padmap.changed(L, map).length > 0;
  return [head,
    P.fresh && saved.state === "bad" && h("div", { class: "padwarn" },
      h("p", { class: "small" }, t("Zaczynasz od zera: pierwszy zapis zastąpi zapisaną wartość, której edytor nie rozumiał.")),
      h("button", { type: "button", onclick: () => { P.fresh = false; P.drafts = {}; P.actDraft = null; P.qDraft = null; render(); } }, t("Wróć bez zmian"))),
    padTablist(base),
    h("div", { id: "padpanel", role: "tabpanel", "aria-labelledby": "padtab-" + L, class: "padpanel" },
      h("p", { class: "muted small" }, Padmap.LAYOUT_LABELS[L] + ". " + PAD_LAYOUT_NOTES[L]),
      h("div", { class: "padgrid" },
        padSvg(L, map, acts),
        h("div", { class: "padlist" }, Padmap.CONTROL_IDS.map(c => padRow(L, c, map, acts)))),
      h("div", { class: "row padactions" },
        h("button", { type: "button", class: "primary", disabled: !dirty || P.busy, onclick: () => padSave(L) },
          P.busy ? t("Zapisuję…") : t("Zapisz układ")),
        h("button", { type: "button", disabled: !dirty || P.busy, onclick: () => { delete P.drafts[L]; P.msg = null; render(); } }, t("Odrzuć zmiany")),
        h("button", { type: "button", disabled: !modified || P.busy, onclick: () => { P.drafts[L] = Padmap.defaultMap(L); P.msg = null; render(); } },
          t("Przywróć domyślne")),
        dirty && h("span", { class: "muted small" }, t("Niezapisane zmiany."))),
      P.msg && h("p", { class: (P.msg.ok ? "ok" : "err") + " small", role: "status" }, P.msg.text))];
}

// ------------------------------------------------ gamepad: role actions in reading (TASK-27, PC-014)
//
// The second layer after the layout: role -> action. It concerns the ROLE, not the control, so it is shared
// by all layouts; KOPad applies it only in "pure reading" (no selection,
// dictionary or menu), in other situations the role does what it always did.

// Which printed buttons play the given role on the layout selected in the layouts card.
function padRoleHint(layout, role) {
  const P = Padmap, base = padBase(padSaved());
  const map = S.pad.drafts[layout] || (base ? P.effective(base, layout) : P.defaultMap(layout));
  const ctl = P.controlsFor(map, role);
  return t("%1: %2", P.LAYOUT_SHORT[layout], ctl.length ? ctl.map(c => P.printed(layout, c)).join(", ") : t("żaden przycisk"));
}

function padActRow(role, map) {
  const P = Padmap, id = `padact-${role}`;
  const def = P.DEFAULT_ACTIONS[role], cur = map[role] ?? null, changed = cur !== def;
  // B has no default KOPad action (KOReader's Back works) - it has a separate "domyślnie" (default) entry
  const opt = (a, text) => h("option", { value: a === null ? "" : a, selected: cur === a }, text);
  return h("div", { class: "padrow" + (changed ? " chg" : "") },
    h("label", { for: id },
      h("span", { class: "pk" }, P.roleName(role)),
      h("span", { class: "muted small" }, padRoleHint(S.pad.layout, role))),
    h("select", { id, onchange: ev => { S.pad.actDraft = { ...map, [role]: ev.target.value === "" ? null : ev.target.value }; S.pad.actMsg = null; render(); } },
      def === null ? opt(null, P.actionLabel(null) + t(" — domyślnie")) : null,
      P.ACTION_GROUPS.map(g => h("optgroup", { label: g.label },
        g.ids.map(a => opt(a, P.ACTION_LABELS[a] + (a === def ? t(" — domyślnie") : "")))))),
    changed && h("span", { class: "padnote muted small" }, t("● zmienione · domyślnie: ") + P.actionLabel(def) + " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => { S.pad.actDraft = { ...map, [role]: def }; S.pad.actMsg = null; render(); } }, t("↺ przywróć"))));
}

async function padSaveActions() {
  const P = S.pad, saved = padSaved(), base = padBase(saved);
  if (!P.actDraft || base === null) return;
  // value assembled from FRESH server state: saved layouts stay untouched
  const lit = Padmap.toLiteral(base, Padmap.actionOverrides(P.actDraft), padSavedQuick(saved));
  P.busy = true; P.actMsg = null; render();
  try {
    if (lit === null) {
      if (saved.state !== "absent") await valuesPost({ delete: [Padmap.ID] });
    } else {
      await valuesPost({ set: { [Padmap.ID]: lit } });
    }
    P.actDraft = null;
    P.fresh = false;
    P.actMsg = { ok: true, text: lit === null
      ? t("Zapisane — ani żadna akcja, ani żaden układ nie ma już nadpisań, więc wspólna wartość została usunięta. Czytniki wrócą do domyślnych.")
      : t("Zapisane — czytniki z włączoną grupą „KOPad” dostaną to przy najbliższej synchronizacji.") };
  } catch (e) {
    P.actMsg = { ok: false, text: e.message };
  }
  P.busy = false;
  await refresh();
  document.getElementById("padact-save")?.focus();
}

// Content of the "Akcje w czytaniu" (actions in reading) tab of the KOPad card.
function padActionsBody() {
  if (typeof Padmap === "undefined" || typeof Padmap.ACTION_IDS === "undefined") return null;
  const g = catalogGroup("kopad");
  if (!g || g.secret) return null;
  const P = S.pad, saved = padSaved(), base = padBase(saved);
  const head = padIntro(2);
  if (saved.state === "loading") return [head, h("p", { class: "muted small" }, t("Wczytuję…"))];
  if (base === null) {
    return [head, h("p", { class: "muted small", role: "status" }, t("Zapisana wartość mapowania jest w formacie, którego ten edytor nie rozumie — rozwiąż to w zakładce „Przyciski”."))];
  }
  const savedActs = padSavedActions(saved);
  const map = P.actDraft || Padmap.effectiveActions(savedActs);
  const dirty = !!P.actDraft && Padmap.actionsDiffer(savedActs, P.actDraft);
  const modified = Padmap.changedActions(map).length > 0;
  return [head,
    h("div", { class: "padlist" }, Padmap.ROLE_IDS.map(r => padActRow(r, map))),
    h("div", { class: "row padactions" },
      h("button", { type: "button", id: "padact-save", class: "primary", disabled: !dirty || P.busy, onclick: () => padSaveActions() },
        P.busy ? t("Zapisuję…") : t("Zapisz akcje")),
      h("button", { type: "button", disabled: !dirty || P.busy, onclick: () => { P.actDraft = null; P.actMsg = null; render(); } }, t("Odrzuć zmiany")),
      h("button", { type: "button", disabled: !modified || P.busy, onclick: () => { P.actDraft = { ...Padmap.DEFAULT_ACTIONS }; P.actMsg = null; render(); } },
        t("Przywróć domyślne")),
      dirty && h("span", { class: "muted small" }, t("Niezapisane zmiany."))),
    P.actMsg && h("p", { class: (P.actMsg.ok ? "ok" : "err") + " small", role: "status" }, P.actMsg.text)];
}

// ------------------------------------------------ gamepad: quick-action wheel (kopad TASK-26, PC-021)
//
// The right stick in reading (EPUB and PDF) and in the file browser opens a wheel; each of the eight
// directions is one action or nothing. A set different from the built-in one is saved IN FULL.

function padQuickRow(set, d, m) {
  const P = Padmap, id = `padq-${set}-${d}`;
  const def = P.DEFAULT_QUICK[set][d] ?? null, cur = m[d] ?? null, changed = cur !== def;
  const opt = (a, text) => h("option", { value: a === null ? "" : a, selected: cur === a }, text);
  const pick = v => { const q = S.pad.qDraft || P.effectiveQuick(padSavedQuick(padSaved()));
    S.pad.qDraft = { ...q, [set]: { ...q[set], [d]: v } }; S.pad.qMsg = null; render(); };
  return h("div", { class: "padrow" + (changed ? " chg" : "") },
    h("label", { for: id }, h("span", { class: "pk" }, P.QUICK_DIR_LABELS[d])),
    h("select", { id, onchange: ev => pick(ev.target.value === "" ? null : ev.target.value) },
      opt(null, t("— pusto") + (def === null ? t(" — domyślnie") : "")),
      P.ACTION_GROUPS.map(g => {
        const ids = g.ids.filter(a => a !== "none" && P.quickAllowed(set, a));
        return ids.length ? h("optgroup", { label: g.label },
          ids.map(a => opt(a, P.ACTION_LABELS[a] + (a === def ? t(" — domyślnie") : "")))) : null;
      })),
    changed && h("span", { class: "padnote muted small" }, t("● zmienione · domyślnie: ") + (def === null ? t("pusto") : P.ACTION_LABELS[def]) + " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => pick(def) }, t("↺ przywróć"))));
}

async function padSaveQuick() {
  const P = S.pad, saved = padSaved(), base = padBase(saved);
  if (!P.qDraft || base === null) return;
  // value assembled from FRESH server state: saved layouts and actions stay untouched
  const lit = Padmap.toLiteral(base, padSavedActions(saved), Padmap.quickOverrides(P.qDraft));
  P.busy = true; P.qMsg = null; render();
  try {
    if (lit === null) {
      if (saved.state !== "absent") await valuesPost({ delete: [Padmap.ID] });
    } else {
      await valuesPost({ set: { [Padmap.ID]: lit } });
    }
    P.qDraft = null;
    P.fresh = false;
    P.qMsg = { ok: true, text: lit === null
      ? t("Zapisane — nic w mapowaniu nie różni się już od domyślnych, więc wspólna wartość została usunięta. Czytniki wrócą do wbudowanego koła.")
      : t("Zapisane — czytniki z włączoną grupą „KOPad” dostaną to przy najbliższej synchronizacji.") };
  } catch (e) {
    P.qMsg = { ok: false, text: e.message };
  }
  P.busy = false;
  await refresh();
  document.getElementById("padq-save")?.focus();
}

// Content of the "Koło szybkich akcji" (quick-action wheel) tab of the KOPad card.
function padQuickBody() {
  if (typeof Padmap === "undefined" || typeof Padmap.QUICK_DIRS === "undefined") return null;
  const g = catalogGroup("kopad");
  if (!g || g.secret) return null;
  const P = S.pad, saved = padSaved(), base = padBase(saved);
  const head = padIntro(3);
  if (saved.state === "loading") return [head, h("p", { class: "muted small" }, t("Wczytuję…"))];
  if (base === null) {
    return [head, h("p", { class: "muted small", role: "status" }, t("Zapisana wartość mapowania jest w formacie, którego ten edytor nie rozumie — rozwiąż to w zakładce „Przyciski”."))];
  }
  const savedQ = padSavedQuick(saved);
  const map = P.qDraft || Padmap.effectiveQuick(savedQ);
  const dirty = !!P.qDraft && Padmap.quickDiffer(savedQ, P.qDraft);
  const modified = Padmap.changedQuick(map).length > 0;
  return [head,
    Padmap.QUICK_SETS.map(set => [
      h("h4", { class: "padqhead" }, Padmap.QUICK_SET_LABELS[set]),
      set === "files" && h("p", { class: "muted small" }, t("Tu nie ma otwartej książki, więc do wyboru są tylko akcje biblioteki, menu i ekranu.")),
      h("div", { class: "padlist" }, Padmap.QUICK_DIRS.map(d => padQuickRow(set, d, map[set])))]),
    h("div", { class: "row padactions" },
      h("button", { type: "button", id: "padq-save", class: "primary", disabled: !dirty || P.busy, onclick: () => padSaveQuick() },
        P.busy ? t("Zapisuję…") : t("Zapisz koło")),
      h("button", { type: "button", disabled: !dirty || P.busy, onclick: () => { P.qDraft = null; P.qMsg = null; render(); } }, t("Odrzuć zmiany")),
      h("button", { type: "button", disabled: !modified || P.busy, onclick: () => { P.qDraft = Padmap.effectiveQuick({}); P.qMsg = null; render(); } },
        t("Przywróć domyślne")),
      dirty && h("span", { class: "muted small" }, t("Niezapisane zmiany."))),
    P.qMsg && h("p", { class: (P.qMsg.ok ? "ok" : "err") + " small", role: "status" }, P.qMsg.text)];
}

// One KOPad card with the "Przyciski", "Akcje w czytaniu" and "Koło szybkich akcji" tabs (TASK-41). The drafts of both live in S.pad,
// so switching tabs does not lose them; the "unsaved" dot stands on the tab with an unsaved change.
const PAD_VIEWS = [["btn", t("Przyciski")], ["act", t("Akcje w czytaniu")], ["quick", t("Koło szybkich akcji")]];
function showPadView(id) { S.pad.view = id; render(); document.getElementById("padview-" + id)?.focus(); }
function kopadCard() {
  const btn = padmapBody();
  if (!btn) return h("p", { class: "muted" }, t("Ten serwer nie zna ustawień KOPada."));
  const act = padActionsBody(), quick = padQuickBody();
  const v = act && S.pad.view === "act" ? "act" : quick && S.pad.view === "quick" ? "quick" : "btn";
  const saved = padSaved(), base = padBase(saved);
  const dirty = { btn: !!base && Object.keys(S.pad.drafts).some(id => Padmap.differs(base, id, S.pad.drafts[id])),
    act: !!base && !!S.pad.actDraft && Padmap.actionsDiffer(padSavedActions(saved), S.pad.actDraft),
    quick: !!base && !!S.pad.qDraft && Padmap.quickDiffer(padSavedQuick(saved), S.pad.qDraft) };
  return h("section", { class: "card padcard", "aria-label": "KOPad" },
    act && h("div", { class: "tabs", role: "tablist", "aria-label": t("Karta KOPada") },
      PAD_VIEWS.map(([id, label], i) => h("button", {
        type: "button", role: "tab", id: "padview-" + id, "aria-selected": String(v === id), "aria-controls": "padviewpanel",
        tabindex: v === id ? "0" : "-1", class: "tab" + (v === id ? " selected" : ""),
        onclick: () => showPadView(id),
        onkeydown: ev => {
          const d = { ArrowRight: 1, ArrowLeft: -1 }[ev.key];
          if (d == null && ev.key !== "Home" && ev.key !== "End") return;
          ev.preventDefault();
          showPadView(PAD_VIEWS[ev.key === "Home" ? 0 : ev.key === "End" ? PAD_VIEWS.length - 1 : (i + d + PAD_VIEWS.length) % PAD_VIEWS.length][0]);
        },
      }, label, dirty[id] && h("span", { class: "dirty", title: t("niezapisane zmiany") }, "●", h("span", { class: "sr" }, t(" niezapisane zmiany")))))),
    h("div", { id: "padviewpanel", role: act ? "tabpanel" : null, "aria-labelledby": act ? "padview-" + v : null, class: v === "act" || v === "quick" ? "actcard" : "" },
      v === "act" ? act : v === "quick" ? quick : btn));
}

// ------------------------------------------------ tab: how it works

// TASK-34: "Jak to działa" (how it works) - separate topics instead of one wall of text. Order and content approved in
// the selector (wybor/jak). The example and table take names from the panel's real state.
function howNames() {
  const d = (S.state?.devices || []).map(x => x.name || x.model).filter(Boolean);
  return [d[0] || t("pierwszy czytnik"), d[1] || t("drugi czytnik")];
}
function howServerName() {
  return S.mode === "desktop" && S.local?.mode === "local" ? t("Ten komputer") : t("Twój serwer");
}
// "Who sees what" table: the ✓ and - marks (shape carries the answer, not colour), first column 40%, three equal centred ones.
// Longer sentences from cells are footnotes 1-3 under the table; the description is also in the cell tooltip and in the screen-reader text.
function howTable() {
  const fn = [], mark = (on, note) => {
    const n = note ? fn.push(note) : 0;
    return h("td", { class: "how-sym " + (on ? "yes" : "no"), title: note || (on ? t("tak") : t("nie")) },
      h("span", { "aria-hidden": "true" }, on ? "✓" : "–"), h("span", { class: "sr" }, on ? t("tak") : t("nie")),
      n > 0 && h("sup", { class: "how-fnref" }, String(n), h("span", { class: "sr" }, " (", t("przypis %1", n), ": ", note, ")")));
  };
  const row = (label, ...c) => h("tr", {}, h("th", { scope: "row" }, label), c);
  const rows = [
    row(t("Ustawienia i adresy kont"), mark(true), mark(true), mark(false)),
    row(t("Hasła Wallabag i kosync"), mark(true), mark(true, S.mode === "desktop" && S.local?.mode === "local" ? t("Hasła leżą na tym komputerze.") : t("Hasła leżą na Twoim serwerze.")), mark(false)),
    row(t("Książki"), mark(true), mark(false, t("koligilo nie rusza książek.")), mark(false)),
    row(t("Model czytnika, adres serwera, klucz"), mark(true), mark(true), mark(true, t("Tylko do 10 min, w pamięci, i tylko przy parowaniu kodem z innej sieci."))),
  ];
  return [
    h("table", { class: "how-table sym" },
      h("thead", {}, h("tr", {}, h("th", { scope: "col" }, t("Co")), h("th", { scope: "col" }, t("Czytnik")), h("th", { scope: "col" }, howServerName()), h("th", { scope: "col" }, t("Serwer autora")))),
      h("tbody", {}, rows)),
    h("ol", { class: "how-fn small muted" }, fn.map(x => h("li", {}, x))),
  ];
}
// A long topic: the first paragraph (the gist and consent on the reader) is always visible, the rest in "Szczegóły" (details).
// The open state lives in S.howOpen, because render() replaces the whole DOM.
function howMore(id, summary, ...body) {
  return h("details", { class: "how-more", open: !!S.howOpen[id], ontoggle: ev => { S.howOpen[id] = ev.target.open; } }, h("summary", {}, summary), body);
}
// Example sync flow as three steps side by side (number, actor in bold at the start; in a column on a narrow window).
// When reader groups exist (TASK-90), the example shows two readers from different groups: a setting within a group's scope is saved
// in the values of the sender's group (Store.Apply -> spaceLocked), so a reader from another group does not get it, and settings outside
// the groups' scope (e.g. gestures) are shared by all.
function howFlow() {
  const qn = n => t("„%1”", n);
  const server = S.mode === "desktop" && S.local?.mode === "local" ? t("ten komputer") : t("serwer");
  const devs = S.state?.devices || [], gs = rgGroups().filter(g => g.scoped.length && devs.some(d => d.reader_group === g.id));
  const gA = gs[0], A = gA && devs.find(d => d.reader_group === gA.id), B = gA && devs.find(d => d.reader_group !== gA.id);
  const step = (n, actor, ...text) => h("li", { class: "how-step" }, h("span", { class: "how-n", "aria-hidden": "true" }, String(n)),
    h("p", {}, h("b", {}, actor), " ", text));
  if (!gA || !B) {
    const [a, b] = howNames();
    return [
      h("p", {}, t("Przykład: zmieniasz ustawienie stopki na czytniku „%1”.", a)),
      h("ol", { class: "how-ex how-steps" },
        step(1, qn(a), t("po połączeniu z Wi-Fi (albo po „Synchronizuj teraz”) wysyła tę zmianę na %1.", server)),
        step(2, qn(b), t("przy swojej synchronizacji ją pobiera. Nie musi być wtedy włączony ten sam czytnik.")),
        step(3, qn(b), t("prosi o ponowne uruchomienie KOReadera i dopiero wtedy ma nową stopkę.")))];
  }
  const what = rgCatName(gA.scoped[0]), C = devs.find(d => d.reader_group === gA.id && d.id !== A.id), gB = rgGroups().find(g => g.id === B.reader_group);
  return [
    h("p", {}, t("Przykład z grupami czytników: zmieniasz ustawienie „%1” na czytniku „%2” z grupy „%3”.", what, A.name || A.model, gA.name)),
    h("ol", { class: "how-ex how-steps" },
      step(1, qn(A.name || A.model), t("po połączeniu z Wi-Fi (albo po „Synchronizuj teraz”) wysyła tę zmianę na %1. Zapisuje się w wartościach grupy „%2”, bo ta grupa ma „%3” osobno.", server, gA.name, what)),
      step(2, qn(B.name || B.model), gB ? t("przy swojej synchronizacji nie dostaje tej zmiany: ma własne wartości „%1” z grupy „%2”. Ustawienia poza grupami, np. gesty, dostaje tak samo jak każdy czytnik.", what, gB.name)
        : t("przy swojej synchronizacji nie dostaje tej zmiany: nie ma grupy, więc dostaje wartości wspólne. Ustawienia poza grupami, np. gesty, dostaje tak samo jak każdy czytnik.")),
      step(3, C ? qn(C.name || C.model) : t("Inny czytnik z grupy „%1”", gA.name), t("pobiera tę zmianę przy swojej synchronizacji i prosi o ponowne uruchomienie KOReadera, dopiero wtedy ma nowe ustawienie.")))];
}
const HOW_TOPICS = [
  ["why", t("Po co to jest"), t("Po co"), () => [
    h("p", {}, t("KOReader każe wpisywać adresy i hasła na każdym urządzeniu osobno, a gesty, stopka i słowniki w ogóle się nie przenoszą. koligilo rozwozi je za Ciebie."))]],
  ["pair", t("Jak dodać czytnik"), t("Nowy czytnik"), () => [
    h("p", {}, t("Najprościej kablem USB: plugin wgra się sam. Bez kabla wgraj plugin na czytnik raz ręcznie, a potem połącz go z tym panelem — w tej samej sieci Wi-Fi albo kodem z innej sieci: "),
      h("b", {}, MENU_PATH_PAIR), t(". Wszystkie kroki są w "),
      h("button", { type: "button", class: "linkbtn", onclick: () => showTab("urzadzenia") }, t("Urządzenia → Dodaj czytnik")), ".")]],
  ["flow", t("Jak przebiega synchronizacja"), t("Przebieg"), () => howFlow()],
  ["conf", t("Gdy dwa czytniki zmienią to samo"), t("Konflikty"), () => [
    h("p", {}, t("Jeśli dwa czytniki zmienią to samo ustawienie w międzyczasie, wygrywa zmiana, która pierwsza dotrze na serwer. Drugi czytnik przy następnej synchronizacji przyjmie wersję wspólną."))]],
  ["books", t("Co z postępem czytania i książkami?"), t("Książki"), () => [
    h("p", {}, t("Postęp czytania i statystyki dalej synchronizuje sam KOReader. koligilo tylko ustawia mu adres serwera i login. Książek nie rusza: do tego służy np. Syncthing albo Calibre."))]],
  ["plug", t("Wtyczki"), t("Wtyczki"), () => [
    h("p", {}, t("W panelu przypisujesz czytnikowi wtyczki, ale instaluje je dopiero sam czytnik. Najpierw włączasz na nim „Pozwól instalować wtyczki”, potem potwierdzasz każdą instalację i aktualizację. Wtyczka to program z pełnym dostępem do czytnika, więc koligilo nigdy nie instaluje jej bez Twojej zgody na czytniku."))]],
  ["rosetta", t("Tłumaczenie na żywo (Rosetta)"), t("Rosetta"), () => [
    h("p", {}, t("Rosetta tłumaczy stronę na żywo i pokazuje przekład w panelu pod tekstem. Ustawienia (język, sposób tłumaczenia, wygląd panelu) są w "),
      h("button", { type: "button", class: "linkbtn", onclick: () => openPlugSec("pl-rosetta") }, t("Ustawienia czytników → Rosetta")),
      t(" i trafiają na czytniki, które mają włączoną grupę „Rosetta: ustawienia tłumaczenia”. Dostęp do modelu AI (adres, model, klucz) wpisujesz osobno, w "),
      h("button", { type: "button", class: "linkbtn", onclick: () => { S.accOpen = "rosetta"; showTab("konta"); } }, t("Konta → Rosetta")), ".")]],
  ["fonts", t("Czcionki"), t("Czcionki"), () => [
    h("p", {}, t("Czcionki to zwykłe pliki: koligilo rozsyła je jako dane, nie jako kod. Czytnik dostaje je dopiero wtedy, gdy sam na to pozwolisz: "), h("b", {}, CONSENT_PATH() + " → " + t("Synchronizuj czcionki")), t(". Zgodę da się włączyć tylko na czytniku, nigdy z panelu.")),
    howMore("fonts", t("Szczegóły: skąd pliki, limity, czytniki"),
      h("p", {}, t("Czcionki to zwykłe pliki (TTF, OTF), więc koligilo rozsyła je jako dane, nie jako kod. Wgrywasz je w panelu albo dodajesz z katalogu polecanych: serwer pobiera je wtedy sam, z przypiętych adresów autorów, i odrzuca plik o innej sumie niż w katalogu.")),
      h("ul", {},
        h("li", {}, t("Pliki trafiają do katalogu fonts/koligilo i pojawiają się w KOReaderze po jego ponownym uruchomieniu. Czcionek dodanych ręcznie koligilo nie rusza.")),
        h("li", {}, t("Nowy plik o tej samej nazwie zastępuje poprzedni na czytnikach. Limit to 40 MB na plik i 150 MB pobrań na jedną synchronizację.")),
        h("li", {}, t("Czcionka wysłana z czytnika czeka na Twoją akceptację w panelu, zanim trafi na inne urządzenia.")),
        h("li", {}, t("W zakładce „Czytniki” możesz wyłączyć rodzinę na wybranym czytniku. Dostaje ją wtedy tylko reszta, a ten czytnik usuwa jej pliki (tylko te od koligilo) przy następnej synchronizacji."))))]],
  ["dicts", t("Słowniki"), t("Słowniki"), () => [
    h("p", {}, t("Słowniki StarDict to zwykłe pliki: koligilo rozsyła je jako dane, nie jako kod. Czytnik dostaje je dopiero wtedy, gdy sam na to pozwolisz: "), h("b", {}, CONSENT_PATH() + " → " + t("Synchronizuj słowniki")), t(". Zgodę da się włączyć tylko na czytniku, nigdy z panelu.")),
    howMore("dicts", t("Szczegóły: skąd pliki, co wycina serwer, limity"),
      h("p", {}, t("Słowniki StarDict (te, których używa KOReader w oknie tłumaczenia) to zwykłe pliki, więc koligilo rozsyła je jako dane, nie jako kod. Możesz je wgrać (archiwum zip, tar.gz, tar.bz2, tar.zst albo luźne pliki .ifo, .idx i .dict.dz) albo pobrać z katalogu, który pochodzi z listy samego KOReadera.")),
      h("p", {}, t("Pobiera Twój serwer, w chwili kliknięcia, i robi to w tle (duże słowniki mają dziesiątki MB). Adresy z katalogu często wskazują „najnowsze wydanie”, więc zawartość może się zmienić od ostatniego razu. Serwer sprawdza, że to naprawdę StarDict, a pliki spoza słownika wycina, w tym .lua: KOReader uruchamia je jako kod, a kod koligilo instaluje wyłącznie za potwierdzeniem na czytniku.")),
      h("ul", {},
        h("li", {}, t("Słowniki trafiają do katalogu data/dict/koligilo i są widoczne w KOReaderze po jego ponownym uruchomieniu. Słowników dodanych ręcznie koligilo nie rusza.")),
        h("li", {}, t("Każdy czytnik ze zgodą dostaje wszystkie słowniki z panelu. Limit to 300 MB na słownik i 150 MB pobrań na jedną synchronizację, więc duży zestaw dociąga się w kilku.")),
        h("li", {}, t("Nowa wersja słownika o tej samej nazwie zastępuje starą na czytnikach. „Aktualizuj” w katalogu pobiera go ponownie.")),
        h("li", {}, t("Kolejność słowników i wyłączone słowniki to osobna grupa „Słowniki” w „Co synchronizować”; ta zakładka dostarcza same pliki."))))]],
  ["kopad", t("Gamepad (KOPad)"), t("KOPad"), () => [
    h("p", {}, t("Zakładka „Przyciski”: wybierz układ pada, który Cię interesuje, i ustaw, jaką rolę pełni każda kontrolka. Role mają nazwy z Xboksa, tak jak w dokumentacji KOPada (np. „A” to dolny przycisk). Zapisujemy tylko różnice względem domyślnego mapowania układu.")),
    h("p", {}, t("Który układ ma pad na danym urządzeniu, wybierasz na nim samym (menu KOPada → „Gamepad layout (this device)”); włączenie KOPada też zostaje lokalne. Krzyżak, drążki, Guide, L3 i R3 nie są przemapowywane.")),
    howMore("kopad", t("Szczegóły: akcje w czytaniu i działanie na czytniku"),
      h("p", {}, t("Zakładka „Akcje w czytaniu”: tu ustawiasz, co dana rola robi, gdy po prostu czytasz książkę, np. RB może otwierać menu górne (a w nim ustawienia) zamiast przewracać stronę. Akcja należy do roli, nie do konkretnego przycisku, więc zostaje, gdy zmienisz pad albo układ. Pod nazwą roli widać, który przycisk pełni ją na układzie wybranym w zakładce „Przyciski”.")),
      h("p", {}, t("Zmiana działa tylko w czytaniu, bez otwartego zaznaczenia, słownika i menu. Tam rola robi to samo co zawsze (RB rozszerza zaznaczenie i przełącza kategorie menu, LT/RT zmieniają stronę menu), a kombinacje z X (X + krzyżak, X + LB/RB) zostają bez zmian. W przeglądarce plików przyciski działają jak dotąd.")),
      h("p", { class: "muted small" }, t("Mapowanie dociera na czytnik tylko wtedy, gdy grupa „KOPad” jest włączona w „Co synchronizować”.")))]],
  ["sec", t("Bezpieczeństwo"), t("Bezpieczeństwo"), () => [
    h("div", { class: "how-tw" }, howTable()),
    h("ul", {},
      h("li", {}, t("Każdy czytnik ma własny klucz; „Zapomnij” unieważnia go od razu.")),
      h("li", {}, t("Czytnik nie uruchamia niczego z serwera: ustawienia to same dane."))),
    h("p", { class: "muted small" }, t("Szyfrowanie haseł przed wysłaniem w trybie Dropbox/WebDAV: wkrótce. Własny punkt kontaktowy zamiast serwera autora: opis w README."))]],
  ["fail", t("Gdy coś pójdzie nie tak"), t("Awarie"), () => [
    h("p", {}, t("Gdy naraz zniknie ponad połowa synchronizowanych ustawień (np. uszkodzony plik), czytnik wstrzymuje synchronizację i nic nie wysyła. Nieczytelnych plików nie traktuje jak pustych."))]],
];
// "Twoja konfiguracja" (your configuration) bar: the answer to "why does my reader not see the changes" depends on the mode.
// The data is already in the panel state (the window footer shows the same), nothing extra comes in.
function howFacts() {
  const st = S.state, local = S.mode === "desktop" && S.local?.mode === "local";
  const head = local ? t("Ten komputer jest serwerem")
    : S.mode === "desktop" ? t("Czytniki łączą się z własnym serwerem") : t("Ten panel działa na serwerze");
  const addr = local ? (S.local.public_url || t("brak adresu w sieci")) : S.mode === "desktop" ? S.local.server : location.origin;
  const last = (st.devices || []).filter(d => d.last_sync).sort((a, b) => new Date(b.last_sync.at) - new Date(a.last_sync.at))[0];
  const rule = local ? t("Czytniki synchronizują się tylko wtedy, gdy ten komputer jest włączony i widoczny w sieci.")
    : S.mode === "desktop" ? t("Czytniki łączą się z serwerem bezpośrednio, a ten komputer jest tylko panelem.")
      : t("Czytniki łączą się z tym serwerem bezpośrednio.");
  return h("div", { class: "how-facts" },
    h("dl", { class: "how-tiles" },
      h("div", {}, h("dt", {}, t("Gdzie działa")), h("dd", {}, h("b", {}, head))),
      h("div", {}, h("dt", {}, t("Adres dla czytników")), h("dd", {}, h("code", {}, addr))),
      h("div", {}, h("dt", {}, t("Czytniki")), h("dd", {}, h("b", {}, VIEW_SUB.urzadzenia(st)),
        last && h("div", { class: "muted small" }, t("ostatnia synchronizacja %1", ago(last.last_sync.at)))))),
    h("p", { class: "muted small" }, rule));
}
// "?" by the view header (TASK-34) opens the "Jak to działa" topic in a window above the current view (TASK-74),
// so the task context is not lost; "Cały przewodnik" (whole guide) still leads to the tab. Views without an entry have none.
const HOW_HELP = { urzadzenia: "pair", grupy: "conf", wspolne: "conf", konta: "books", wtyczki: "plug", czcionki: "fonts", slowniki: "dicts" };
function helpMark(topic) {
  const tit = HOW_TOPICS.find(x => x[0] === topic)[1];
  return h("button", {
    type: "button", class: "help-q", id: "help-q", title: t("Jak to działa: %1", tit), "aria-haspopup": "dialog",
    "aria-label": t("Jak to działa: %1", tit), onclick: () => openHelp(topic),
  }, "?");
}
// The help window lives outside #app (like the confirmation), so the 3 s refresh does not close it.
function openHelp(topic) {
  const d = document.getElementById("help-dialog"), tp_ = HOW_TOPICS.find(x => x[0] === topic);
  if (!d || !tp_) return showHow(topic);
  const [, title, , body] = tp_;
  d.replaceChildren(
    h("div", { class: "sheet-head" },
      h("h2", { id: "help-title" }, title),
      h("button", { type: "button", "aria-label": t("Zamknij"), onclick: () => d.close() }, "×")),
    // buttons in the content lead to other views, so they close the window first
    h("div", { class: "keys-body prose", onclick: ev => { if (ev.target.closest("button, a")) d.close(); } }, body()),
    h("div", { class: "row help-foot" },
      h("button", { type: "button", onclick: () => { d.close(); showHow(topic); } }, t("Cały przewodnik ›"))));
  d.onclose = () => document.getElementById("help-q")?.focus();
  d.showModal();
}
document.getElementById("help-dialog")?.addEventListener("click", ev => { if (ev.target === ev.currentTarget) ev.currentTarget.close(); });
// Jumping to a topic: from the index, and from "?" by the headers of other views (showHow) also from another tab.
function howGo(id) { S.howTopic = id; S.howScroll = id; render(); }
function showHow(id) { S.howTopic = id; S.howScroll = id; showTab("jak"); }
function howTab() {
  const cur = S.howTopic || HOW_TOPICS[0][0];
  if (S.howScroll) {
    const id = S.howScroll; S.howScroll = null;
    // a topic must not slide under the sticky view header (TASK-73); its height depends on the window width
    requestAnimationFrame(() => {
      const el = document.getElementById("how-" + id);
      if (!el) return;
      const pad = parseFloat(getComputedStyle(app).scrollPaddingTop) || 0; // is added to scroll-margin
      el.style.scrollMarginTop = Math.max(0, (document.querySelector(".view-head")?.offsetHeight || 0) + 12 - pad) + "px";
      el.scrollIntoView({ block: "start" });
    });
  }
  const nav = Object.fromEntries(HOW_TOPICS.map(x => [x[0], x[2]]));
  const wrap = h("div", { class: "how-wrap" },
    h("nav", { class: "how-toc", "aria-label": t("Tematy") },
      HOW_GROUPS.map(([label, ids], gi) => h("div", { class: "how-tg", role: "group", "aria-labelledby": "how-tg-" + gi },
        h("div", { class: "how-tgh", id: "how-tg-" + gi }, label),
        ids.map(id => h("button", {
          type: "button", "data-how": id, "aria-current": id === cur ? "true" : null, onclick: () => howGo(id),
        }, nav[id]))))),
    h("section", { class: "card prose how" },
      howFacts(),
      HOW_TOPICS.map(([id, title, , body], i) => h("div", { class: "how-topic", id: "how-" + id },
        h("h2", i === 0 ? { style: "margin-top:0" } : {}, title), body()))));
  setTimeout(howTrack, 0); // after insertion into the DOM
  return wrap;
}
// Topic index in three groups (Podstawy, Funkcje, Bezpieczeństwo); all ids from HOW_TOPICS must be here.
const HOW_GROUPS = [
  [t("Podstawy"), ["why", "pair", "flow", "conf", "books"]],
  [t("Funkcje"), ["plug", "rosetta", "fonts", "dicts", "kopad"]],
  [t("Bezpieczeństwo"), ["sec", "fail"]],
];
// The highlight in the index follows the topic being read (IntersectionObserver on the scrolling #app); without IntersectionObserver
// only the one chosen from the index is highlighted. The observer is rebuilt after every render() (the DOM is replaced), and the mark
// is set directly on the buttons so that scrolling does not call render().
let howObs = null;
function howMark(id) {
  S.howTopic = id;
  document.querySelectorAll(".how-toc button[data-how]").forEach(b => {
    if (b.dataset.how === id) b.setAttribute("aria-current", "true"); else b.removeAttribute("aria-current");
  });
}
function howTrack() {
  howObs?.disconnect(); howObs = null;
  if (S.tab !== "jak" || typeof IntersectionObserver === "undefined") return;
  const tops = [...app.querySelectorAll(".how-topic")];
  if (!tops.length) return;
  // entry band: from the bottom edge of the sticky header to about 45% of the window height; the topic being read = the first in the band
  const top = (document.querySelector(".view-head")?.offsetHeight || 0) + 16, vis = new Set();
  howObs = new IntersectionObserver(es => {
    es.forEach(e => e.isIntersecting ? vis.add(e.target.id) : vis.delete(e.target.id));
    const atEnd = app.scrollTop + app.clientHeight >= app.scrollHeight - 2;
    const cur = atEnd ? tops[tops.length - 1] : tops.find(el => vis.has(el.id));
    if (cur) howMark(cur.id.slice(4));
  }, { root: app, rootMargin: `-${top}px 0px -55% 0px` });
  tops.forEach(el => howObs.observe(el));
}

// ------------------------------------------------ tab: plugins (TASK-11)
//
// A device x plugin table: for each device we put together the target
// state (d.plugins: directory -> sha256, set by the panel) with the reader's reported
// inventory (d.plugin_inventory) and the latest operation results
// (d.plugin_results). "Managed" comes solely from the reader (the
// .koligilo marker) - the panel never guesses it. Removal from the panel is allowed only for
// plugins that are (or will be) managed by koligilo (PC-004, AC TASK-11.2).

function pluginByHash(sha) {
  return (S.plugins || []).find(v => v.sha256 === sha);
}

// Plugin names "in human terms". `fullname` from _meta.lua is what KOReader shows
// in its menu ("Simple UI", "KOPad"); the directory name (SimpleUI.koplugin) is a
// technical detail - it goes in fine print underneath, not in the heading.
// Order of sources: the newest version in the store -> the reader's inventory (newer plugins
// report fullname also for built-in and manual plugins) -> the directory name without ".koplugin".
const pluginBase = dir => String(dir || "").replace(/\.koplugin$/i, "");
const pluginVerName = v => (v && v.fullname) || pluginBase(v && v.dir);
function pluginTitle(dir) {
  const v = (S.plugins || []).filter(x => x.dir === dir && x.fullname)
    .sort((a, b) => String(b.added).localeCompare(String(a.added)))[0];
  if (v) return v.fullname;
  for (const d of (S.state && S.state.devices) || []) {
    const p = (d.plugin_inventory || []).find(x => x.dir === dir && x.fullname);
    if (p) return p.fullname;
  }
  return pluginBase(dir);
}
const nameKey = s => String(s).toLowerCase().replace(/[^a-z0-9]/g, "");
// Name + (only if it adds something) the directory name: "KOPad" does not need the suffix
// "kopad.koplugin", but "Simple UI" - "SimpleUI.koplugin" - does.
function pluginLabel(dir, title = pluginTitle(dir)) {
  return [h("span", { class: "pname" }, title),
    nameKey(title) !== nameKey(pluginBase(dir)) && h("small", { class: "pdir", title: t("Nazwa katalogu wtyczki na czytniku") }, dir)];
}
// Gallery repository: fullname if the plugin is already in the store; otherwise the name
// of the repository without "koreader-"/".koplugin" and without hyphens ("koreader-kopad" -> "Kopad").
function galleryTitle(full) {
  const prefix = String(full).toLowerCase() + "@";
  const v = (S.plugins || []).find(x => x.fullname && x.source === "galeria" && (x.source_ref || "").toLowerCase().startsWith(prefix));
  if (v) return v.fullname;
  const raw = String(full).split("/").pop();
  const words = raw.replace(/\.koplugin$/i, "").replace(/^koreader[-_.]?/i, "").replace(/[-_.]+/g, " ").trim();
  return words ? words[0].toUpperCase() + words.slice(1) : raw;
}

// Plugin tables in a narrow window (≤ 620 px, see style.css) fall apart into "cards":
// each cell gets a label from its column's header (data-label -> ::before),
// and the header itself stays in the DOM for screen readers.
function labelCells(table) {
  const heads = [...table.querySelectorAll("thead th")].map(th => th.textContent);
  for (const tr of table.querySelectorAll("tbody tr")) [...tr.children].forEach((td, i) => { if (!td.hasAttribute("data-label")) td.setAttribute("data-label", heads[i] || ""); }); // a ready label (e.g. just the reader's name) wins over the header text
  return table;
}
// TASK-33: "Wtyczki" is one page - the "Zainstalowane" (installed) matrix, the "Trzy kroki" note
// and the "Dodaj wtyczkę" button (sheet, see addSheet()). "Ustawienia wtyczek"
// (TASK-26) is a separate screen with a back button. The panel only assigns the target
// state - installation is always confirmed by the reader anyway (PC-004).

function setSteps(on) {
  S.plugSteps = on;
  stepsSet(on);
  render();
}

function stepsCard() {
  return h("section", { class: "card steps3", "aria-labelledby": "steps3-title" },
    h("h2", { id: "steps3-title" }, t("Jak dodać wtyczki na czytnik: trzy kroki")),
    h("ol", { class: "steps" },
      h("li", {}, h("b", {}, t("Na czytniku pozwól na wtyczki. ")),
        t("%1 → Zgody → Pozwól instalować wtyczki. Raz na każdy czytnik — z panelu się tego nie da.", MENU_PATH)),
      h("li", {}, h("b", {}, t("W panelu wybierz wtyczki. ")),
        t("„Dodaj wtyczkę”: z galerii (możesz wybrać kilka naraz), z pliku .zip albo spośród tych, które panel już ma, a potem zaznacz czytniki. Panel tylko wskazuje, co ma być zainstalowane.")),
      h("li", {}, h("b", {}, t("Na czytniku zatwierdź. ")),
        t("Wybierz „Synchronizuj teraz” i potwierdź listę wtyczek — dopiero wtedy czytnik je instaluje."))),
    h("p", { class: "muted small" }, t("Wtyczka to kod Lua z pełnymi uprawnieniami na czytniku, dlatego koligilo nigdy nie instaluje jej samo.")),
    h("button", { type: "button", id: "b-steps-ok", onclick: () => setSteps(false) }, t("Zrozumiano")));
}

function pluginsTab() {
  // the "Jak to działa? Trzy kroki" link and the note are in the bar under the table (plugBar, installedPanel)
  return h("section", {},
    !S.plugins ? h("p", { class: "loading" }, t("Wczytuję wtyczki…")) : installedPanel(),
    S.addSheet && addSheet(),
    S.plugToast && plugToastBox());
}

// ------------------------------------------------ tab: installed (TASK-33)
//
// One plugin x reader matrix instead of the former "Wg urządzeń" (by device) and "Wg wtyczek" (by plugin).
// A cell is the state from the summary: target state (d.plugins: directory -> sha256, set by
// the panel), the inventory reported by the reader (d.plugin_inventory) and the latest
// operation results (d.plugin_results). "Managed" comes solely from the reader (the
// .koligilo marker) - the panel does not guess it. From the panel only managed plugins may be removed
// (PC-004, AC TASK-11.2); manual and built-in ones are only shown. Installation is
// always confirmed by the reader anyway, so the panel only assigns.

const SYNC_HINT = t("Na czytniku: %1 → Synchronizuj teraz, potem zatwierdź listę wtyczek.", MENU_PATH);
// cell state: a sentence and a hint on what to do (state icon: PLUG_ICON, the shape carries the state also without colour)
const PLUG_STATE = {
  ok: { text: t("zainstalowana") },
  upd: { text: t("nowsza wersja czeka na potwierdzenie na czytniku"), hint: SYNC_HINT },
  wait: { text: t("czeka na potwierdzenie na czytniku"), hint: SYNC_HINT },
  consent: { text: t("czytnik jeszcze nie pozwolił na wtyczki"), hint: t("Na czytniku: %1 → Zgody → Pozwól instalować wtyczki.", MENU_PATH) },
  rm: { text: t("usunięcie czeka na potwierdzenie na czytniku"), hint: SYNC_HINT },
  rejected: { text: t("odrzucona na czytniku"), hint: t("Przypisz ją ponownie albo usuń z czytnika.") },
  err: { text: t("błąd na czytniku") },
  manual: { text: t("ręczna lub wbudowana — koligilo jej nie rusza") }, // when the reader reported the origin: plugStateText/ORIGIN_TEXT
  none: { text: t("nie ma na tym czytniku") },
};
const CONSENT_SHORT = t("czytnik jeszcze nie pozwolił na wtyczki");

function plugCell(d, dir) {
  const inv = (d.plugin_inventory || []).find(p => p.dir === dir);
  const sha = (d.plugins || {})[dir];
  // TASK-66: the reader sends the operation result only at the next sync, and the inventory
  // from the same report is fresher than it. When the inventory already has the target version
  // (managed), an error/refusal from an earlier run is stale - we do not show it.
  let res = (d.plugin_results || []).find(r => r.dir === dir);
  if (res && res.status !== "ok" && sha && inv && inv.managed && inv.sha256 === sha) res = null;
  // TASK-97: "pending" = the reader sees a manual copy and waits for consent to adopt it - not an error,
  // the state follows from the inventory and the assignment (a "newer" cell, sentence in plugStateText)
  if (res && res.status === "pending") res = null;
  const tv = sha ? pluginByHash(sha) : null;
  let k = "none";
  if (res && res.status === "error") k = "err";
  else if (res && res.status === "rejected") k = "rejected";
  else if (sha && !d.plugins_allowed) k = "consent";
  else if (sha && inv && inv.sha256 === sha) k = "ok";
  else if (sha && inv) k = "upd";
  else if (sha) k = "wait";
  else if (inv) k = inv.managed ? "rm" : "manual";
  return { k, inv, sha, tv, res, canRemove: !!sha && (!inv || inv.managed) };
}
function plugVer(c) {
  const tv = c.tv ? (c.tv.version || c.sha.slice(0, 12)) : "";
  const i = c.inv ? (c.inv.version || "?") : "";
  if (c.k === "upd" || ((c.k === "consent" || c.k === "rejected") && i && tv && i !== tv)) return `${i} → ${tv || "?"}`;
  if (c.k === "wait" || c.k === "consent") return tv ? "→ " + tv : i;
  return i || tv;
}
// TASK-43: the reader reports the plugin's origin - "builtin" | "manual" | absent (undetermined).
const ORIGIN_TEXT = {
  builtin: t("wbudowana w KOReadera — koligilo jej nie rusza"),
  manual: t("ręczna — koligilo jej nie rusza"),
};
function plugStateText(c) {
  if (c.k === "err") return t("błąd na czytniku: %1", (c.res && c.res.error) || "?");
  if (c.k === "manual" && c.inv && ORIGIN_TEXT[c.inv.origin]) return ORIGIN_TEXT[c.inv.origin];
  // TASK-97: the plugin is assigned and a manual copy lies on the reader - adoption requires consent on the reader
  if (c.k === "upd" && c.inv && !c.inv.managed) return t("ręczna kopia na czytniku — przejęcie przez koligilo czeka na potwierdzenie na czytniku");
  return PLUG_STATE[c.k].text;
}
// How to hand a manual plugin over to koligilo management (the way already exists, TASK-13; consent always on the reader, PC-004).
const TAKEOVER_HINT = t("Żeby zarządzać taką wtyczką razem z koligilo: gdy jest już w panelu (np. z galerii), przypisz ją do tego czytnika — czytnik zapyta, czy przejąć ręczną kopię (kopia zapasowa zostaje). Gdy jej w panelu nie ma: na czytniku %1 → Wyślij wtyczkę na serwer… → wybierz ją; potem zatwierdź ją tutaj w tabeli (przycisk „Zaakceptuj”). Przejęcia nie da się zrobić z panelu bez zgody na czytniku.", MENU_PATH);

function latestApproved(dir) {
  return (S.plugins || []).filter(v => v.dir === dir && v.approved)
    .sort((a, b) => String(b.added).localeCompare(String(a.added)))[0];
}
function pendingVersions(dir) { return (S.plugins || []).filter(v => v.dir === dir && v.source === "urządzenie" && !v.approved); }
function updateFor(dir) {
  const u = S.galUpdates && (S.galUpdates.updates || []).find(x => x.dir === dir && x.update_available);
  return u || null;
}

// Matrix rows: plugins from the store, assigned anywhere or managed by
// koligilo on some reader. The rest of the inventory (manual and BUILT-IN - several dozen
// per reader) goes into a collapsed list under the table.
function pluginRows() {
  const devs = S.state.devices, managed = new Set((S.plugins || []).map(v => v.dir));
  for (const d of devs) {
    Object.keys(d.plugins || {}).forEach(x => managed.add(x));
    (d.plugin_inventory || []).filter(p => p.managed).forEach(p => managed.add(p.dir));
  }
  // other: dir -> { ids: readers, builtin: whether EVERY reporter considered it built-in }.
  // Manual on at least one reader, or origin undetermined (old plugin, Kindle/Kobo
  // without recognition by name) -> lands among the manual ones (TASK-43).
  const other = new Map();
  for (const d of devs) for (const p of d.plugin_inventory || []) {
    if (managed.has(p.dir)) continue;
    if (!other.has(p.dir)) other.set(p.dir, { ids: new Set(), builtin: true });
    const o = other.get(p.dir);
    o.ids.add(d.id);
    if (p.origin !== "builtin") o.builtin = false;
  }
  const versions = S.plugins || [];
  const rows = [...managed].sort((a, b) => {
    const fa = dirIsFavorite(a, versions.filter(v => v.dir === a)), fb = dirIsFavorite(b, versions.filter(v => v.dir === b));
    return (fb - fa) || pluginTitle(a).localeCompare(pluginTitle(b), "pl");
  }).filter(dir => !S.favOnly || dirIsFavorite(dir, versions.filter(v => v.dir === dir)));
  return { rows, other };
}

// State icons (TASK-77): inline SVG, 2 px outline in the state colour; the state is carried by SHAPE, not colour - a full circle with a
// mark = present, arrow = newer, dashed outline = waiting (dots) / no consent (!) / removal pending (-) / absent (+),
// rounded square = manual, ✕ = error or rejected. Constant strings, no server data (innerHTML is safe).
const PLUG_ICON = {
  ok: '<circle class="f" cx="10" cy="10" r="9"/><path class="k" d="M6 10.3l2.9 2.9 5.3-5.8"/>',
  upd: '<circle cx="10" cy="10" r="8.2"/><path d="M10 14.2V6M6.6 9.4 10 6l3.4 3.4"/>',
  wait: '<circle class="d" cx="10" cy="10" r="8.2"/><circle class="dot" cx="6.3" cy="10" r="1.15"/><circle class="dot" cx="10" cy="10" r="1.15"/><circle class="dot" cx="13.7" cy="10" r="1.15"/>',
  consent: '<circle class="d" cx="10" cy="10" r="8.2"/><path d="M10 5.9v4.7"/><circle class="dot" cx="10" cy="14" r="1.15"/>',
  rm: '<circle class="d" cx="10" cy="10" r="8.2"/><path d="M6.4 10h7.2"/>',
  rejected: '<circle cx="10" cy="10" r="8.2"/><path d="M7.1 7.1l5.8 5.8M12.9 7.1l-5.8 5.8"/>',
  manual: '<rect x="2.3" y="2.3" width="15.4" height="15.4" rx="4"/><rect class="dot" x="7.3" y="7.3" width="5.4" height="5.4" rx="1.3"/>',
  none: '<circle class="d" cx="10" cy="10" r="8.2"/><path d="M10 6.6v6.8M6.6 10h6.8"/>',
};
PLUG_ICON.err = PLUG_ICON.rejected;
function plugGlyph(k) {
  const el = h("span", { class: "pg s-" + k, "aria-hidden": "true" }); // s-: no collision with .upd (the app update banner)
  el.innerHTML = '<svg viewBox="0 0 20 20" focusable="false">' + PLUG_ICON[k] + '</svg>';
  return el;
}

// Shortened symbol names in the legend; the full sentences (PLUG_STATE.text) are in cell tooltips and plugin details.
const PLUG_SHORT = { ok: t("jest"), upd: t("nowsza"), wait: t("czeka"), consent: t("brak zgody"), manual: t("ręczna") };
const PLUG_ATTN = new Set(["upd", "wait", "consent", "rm", "rejected", "err"]);

// "Needs attention" row: something waits on the reader or an error, there is a gallery update
// or a version from the reader awaits approval in the panel.
function plugNeedsAttn(dir, devs) {
  return !!updateFor(dir) || pendingVersions(dir).length > 0 || devs.some(d => PLUG_ATTN.has(plugCell(d, dir).k));
}

// Matrix filters (TASK-77): state chips instead of a sentence; the predicate says whether a row (plugin) has that state in any cell.
const PLUG_FILTERS = {
  attn: (dir, devs) => plugNeedsAttn(dir, devs),
  wait: (dir, devs) => devs.some(d => { const k = plugCell(d, dir).k; return k === "wait" || k === "rm"; }),
  upd: (dir, devs) => !!updateFor(dir) || devs.some(d => plugCell(d, dir).k === "upd"),
  consent: (dir, devs) => devs.some(d => plugCell(d, dir).k === "consent"),
  bad: (dir, devs) => devs.some(d => { const k = plugCell(d, dir).k; return k === "err" || k === "rejected"; }),
};
// a filter that still shows something (after a state change the counter may drop to zero - then we return to "Wszystkie")
function plugFilterEff(rows, devs) {
  const f = PLUG_FILTERS[S.plugFilter];
  return f && rows.some(dir => f(dir, devs)) ? S.plugFilter : "all";
}

// Matrix filters as tabs with counters (like in "Czcionki"; "Wtyczki" UX): numbers from the same cells the former
// state sentence counted from (nothing new in the data). The "Wszystkie" (all) tab is always there; the rest only when there is something to show.
function plugFilterBar(rows, devs, flt) {
  const cnt = {};
  for (const dir of rows) for (const d of devs) { const k = plugCell(d, dir).k; cnt[k] = (cnt[k] || 0) + 1; }
  const n = k => cnt[k] || 0;
  const nAttn = rows.filter(dir => plugNeedsAttn(dir, devs)).length;
  const nc = devs.filter(d => !d.plugins_allowed).length;
  const nWait = n("wait") + n("rm"), nBad = n("err") + n("rejected");
  const lab = (icon, text) => h("span", { class: "ptlab" }, icon && plugGlyph(icon), text);
  const items = [
    nAttn > 0 && ["attn", lab(null, t("Wymaga uwagi")), nAttn],
    nWait > 0 && ["wait", lab("wait", t("Czeka")), nWait],
    n("upd") > 0 && ["upd", lab("upd", t("Aktualizacje")), n("upd")],
    n("consent") > 0 && ["consent", lab("consent", t("Bez zgody")), nc],
    nBad > 0 && ["bad", lab("err", t("Błędy")), nBad],
  ].filter(Boolean);
  if (items.length === 0) return h("p", { class: "plugsent", id: "plug-sentence" }, t("Wszystko zainstalowane na czytnikach ze zgodą."));
  const list = [["all", lab(null, t("Wszystkie")), rows.length], ...items];
  return h("div", { id: "plug-sentence" }, subTabs(list, flt, {
    label: t("Filtr wtyczek wg stanu"), idp: "plugtab-", panel: "plug-panel",
    go: id => { S.plugFilter = id; render(); document.getElementById("plugtab-" + id)?.focus(); } }));
}

// Plugin x reader matrix ("Wtyczki" UX): the name column stuck on the left (position: sticky), reader columns
// scrolling horizontally instead of being squeezed; the reader header is a short name, an "4/6" counter (installed of assigned)
// and a thin progress bar. Managed rows with remarks on top. Behind the "Pokaż ręczne i wbudowane" chip, grey rows of plugins
// koligilo does not touch join the managed rows (TASK-77, the former two blocks under the table).
function plugDevHead(d) {
  const targets = Object.keys(d.plugins || {});
  const n = targets.length, ok = targets.filter(dir => plugCell(d, dir).k === "ok").length;
  const warns = [!d.plugins_allowed && (CONSENT_SHORT + ". " + PLUG_STATE.consent.hint), d.plugin_root_unloaded && (ROOT_UNLOADED_SHORT + ". " + rootUnloadedTitle(d))].filter(Boolean);
  const cnt = n ? t("Zainstalowane: %1 z %2 przypisanych", ok, n) : t("Brak przypisanych wtyczek");
  return h("th", { scope: "col", class: "cell dh" + (warns.length ? " warncol" : ""), title: [d.name, cnt, ...warns].join(" — ") },
    h("span", { class: "dhn" }, d.name),
    h("span", { class: "dhc", "aria-hidden": "true" }, n ? [h("b", {}, ok), "/" + n] : "–"),
    n > 0 && h("span", { class: "dhbar", "aria-hidden": "true" }, h("i", { style: `width:${Math.round(100 * ok / n)}%` })),
    h("span", { class: "sr" }, ". " + cnt + (warns.length ? ". " + warns.join(". ") : "")));
}
function pluginTable(rows, devs, other, flt) {
  const pred = PLUG_FILTERS[flt];
  const shown = pred ? rows.filter(dir => pred(dir, devs)) : rows;
  if (S.plugSel && !shown.includes(S.plugSel.dir)) { S.plugSel = null; S.plugFrom = null; } // the row disappeared (filter, state change)
  const need = shown.filter(dir => plugNeedsAttn(dir, devs)), rest = shown.filter(dir => !need.includes(dir));
  const both = !pred && need.length > 0 && rest.length > 0;
  const grp = (label, n) => h("tr", { class: "grp" }, h("th", { scope: "colgroup", colspan: String(devs.length + 1) }, h("span", { class: "grpl" }, `${label} (${n})`)));
  return h("div", { class: "matrix-wrap pmx-wrap", id: "plug-panel", role: "tabpanel", "aria-label": t("Wtyczki na czytnikach"), tabindex: "-1" },
    h("table", { class: "matrix pmx dense wide", style: `min-width:${15 + devs.length * 7.5}em`, "aria-label": t("Wtyczki na czytnikach") },
      h("thead", {}, h("tr", {}, h("th", { scope: "col", class: "pn" }, t("Wtyczka")), devs.map(plugDevHead))),
      h("tbody", {},
        both && grp(t("Wymaga uwagi na czytniku"), need.length), need.map(dir => pluginMatrixRow(dir, devs)),
        both && grp(t("Bez zmian"), rest.length), rest.map(dir => pluginMatrixRow(dir, devs)),
        !pred && S.plugOther && plugOtherRows(other, devs))));
}

// "Outside koligilo" rows (TASK-43/TASK-77): manual (and undetermined) always, KOReader built-ins (several dozen per reader)
// collapsed into one row with "rozwiń" (expand). They only show what readers reported; no panel -> reader action (PC-004).
function plugOtherRows(other, devs) {
  const q = S.otherQ.trim().toLowerCase(), span = devs.length + 1;
  const items = [...other].map(([dir, o]) => ({ dir, ids: o.ids, builtin: o.builtin, label: pluginTitle(dir) }))
    .filter(x => !q || (x.label + " " + x.dir).toLowerCase().includes(q))
    .sort((a, b) => a.label.localeCompare(b.label, "pl"));
  const manual = items.filter(x => !x.builtin), builtin = items.filter(x => x.builtin);
  const row = x => h("tr", { class: "other" },
    h("th", { scope: "row", class: "pn" }, h("span", { class: "pnl", title: x.label }, x.label)),
    devs.map(d => {
      if (!x.ids.has(d.id)) return h("td", { class: "cell" }, h("span", { class: "muted", title: `${d.name}: ${t("brak")}`, "aria-label": `${d.name}: ${x.label} — ${t("brak")}` }, "·"));
      const label = `${d.name}: ${x.label} — ${x.builtin ? ORIGIN_TEXT.builtin : ORIGIN_TEXT.manual}`;
      return h("td", { class: "cell" }, h("span", { class: "pcell static", role: "img", title: label, "aria-label": label }, plugGlyph("manual")));
    }));
  const open = S.builtinOpen || q !== "";
  return [
    manual.length > 0 && h("tr", { class: "grp" }, h("th", { scope: "colgroup", colspan: String(span) }, h("span", { class: "grpl" }, t("Ręczne na czytnikach (%1)", manual.length)))),
    manual.map(row),
    builtin.length > 0 && h("tr", { class: "grp" }, h("th", { scope: "colgroup", colspan: String(span) }, h("span", { class: "grpl" },
      h("button", { type: "button", id: "b-builtin", class: "linkbtn", "aria-expanded": String(open), disabled: q !== "",
        onclick: () => { S.builtinOpen = !S.builtinOpen; render(); } },
        t("Wbudowane w KOReadera (%1)", builtin.length), " · ", open ? t("zwiń") : t("rozwiń"))))),
    open && builtin.map(row),
    items.length === 0 && h("tr", {}, h("td", { colspan: String(span), class: "muted" }, t("Nic nie pasuje do „%1”.", S.otherQ.trim()))),
  ];
}

// Quiet bar under the table (TASK-77, "Wtyczki" UX): one line - update-check state, links (check again,
// favourites, manual and built-in, legend, "Jak to działa?"), search among manual ones. The legend and the "Trzy kroki" note expand under it.
function plugBar(other, fresh) {
  const g = S.galUpdates;
  const nUpd = (g && (g.updates || []).filter(u => u.update_available).length) || 0;
  const checked = g && g.updated_at && !g.updated_at.startsWith("0001");
  const status = !g ? t("Aktualizacji z galerii jeszcze nie sprawdzano w tej sesji.")
    : nUpd ? t("%1 %2.", nUpd, tp(nUpd, "wtyczka ma nowszą wersję", "wtyczki mają nowszą wersję", "wtyczek ma nowszą wersję"))
    : checked ? t("Aktualizacje z galerii sprawdzone %1 — wszystkie wtyczki są aktualne.", ago(g.updated_at))
    : t("Wszystkie wtyczki z galerii są aktualne.");
  const nOther = other.size;
  return h("div", { class: "row plugbar" },
    h("span", { class: "muted small" }, status),
    h("button", { type: "button", class: "linkbtn small", disabled: S.galUpdatesBusy, onclick: checkGalleryUpdates },
      S.galUpdatesBusy ? t("Sprawdzam…") : g ? t("Sprawdź ponownie") : t("Sprawdź aktualizacje")),
    h("button", { type: "button", class: "linkbtn small favlink", "aria-pressed": String(!!S.favOnly), title: t("Pokaż tylko ulubione wtyczki"),
      onclick: () => { S.favOnly = !S.favOnly; render(); } }, t("★ Ulubione")),
    nOther > 0 && h("button", { type: "button", id: "b-other", class: "linkbtn small", "aria-pressed": String(!!S.plugOther),
      title: t("Wtyczki, których koligilo nie rusza: ręczne i wbudowane w KOReadera"),
      onclick: () => { S.plugOther = !S.plugOther; try { localStorage.setItem(PLUGOTHER_KEY, S.plugOther ? "1" : "0"); } catch {} render(); } },
      t("Pokaż ręczne i wbudowane (%1)", nOther)),
    nOther > 0 && S.plugOther && h("input", { type: "search", id: "f-otherq", class: "otherq", "aria-label": t("Szukaj wśród ręcznych i wbudowanych"),
      placeholder: t("Szukaj wśród %1…", nOther), value: S.otherQ,
      oninput: ev => {
        const pos = ev.target.selectionStart;
        S.otherQ = ev.target.value; render();
        const el = document.getElementById("f-otherq");
        if (el) { el.focus(); el.setSelectionRange(pos, pos); }
      } }),
    h("span", { class: "spacer" }),
    h("button", { type: "button", id: "plug-legend-sum", class: "linkbtn small", "aria-expanded": String(!!S.plugLegend),
      onclick: () => { S.plugLegend = !S.plugLegend; render(); } }, h("span", { class: "qmark", "aria-hidden": "true" }, "?"), " ", t("Znaczenie znaków")),
    !fresh && h("button", { type: "button", id: "b-steps", class: "linkbtn small", "aria-expanded": String(!!S.plugSteps),
      onclick: () => setSteps(!S.plugSteps) }, t("Jak to działa? Trzy kroki")));
}
function plugLegend() {
  return h("div", { class: "legend small muted" },
    ["ok", "upd", "wait", "consent", "manual"].map(k => h("span", { title: PLUG_STATE[k].text }, plugGlyph(k), PLUG_SHORT[k])),
    h("span", { title: PLUG_STATE.err.text }, plugGlyph("err"), t("błąd")),
    h("span", { title: t("Trafia do każdego nowego czytnika i do wszystkich obecnych") }, plugBadge("shared"), t("wspólna")),
    h("span", { title: t("Nowsza wersja w galerii") }, plugBadge("gal"), t("nowsza w galerii")),
    h("span", { title: t("Wtyczka wysłana z czytnika czeka na Twoją akceptację") }, plugBadge("accept"), t("do akceptacji")));
}

function installedPanel() {
  const devs = S.state.devices, { rows, other } = pluginRows();
  const versions = S.plugins || [];
  const extraFav = favoriteReposNotInstalled(versions);
  const msg = S.plugMsg;
  // empty store (TASK-73): a message on top, without the favourites filter and update checking,
  // which do nothing with zero plugins
  const empty = versions.length === 0 && rows.length === 0 && devs.length > 0;
  const flt = plugFilterEff(rows, devs);
  const showTable = rows.length > 0 || (S.plugOther && other.size > 0 && devs.length > 0);
  const fresh = freshDevices().length > 0; // new readers have a step bar, so the general "trzy kroki" note would repeat it
  const bar = !empty && plugBar(other, fresh);
  return h("div", { class: "plugmatrix" },
    empty && h("p", { class: "plug-empty" }, t("Panel nie ma jeszcze żadnej wtyczki. Zacznij od „Dodaj wtyczkę”: galeria podpowiada wtyczki do KOReadera, a wtyczkę możesz też wysłać z czytnika.")),
    msg && h("p", { class: (msg.ok ? "ok" : "err") + " small", role: "status" }, msg.text),
    freshTable(freshDevices()),
    devs.length === 0
      ? h("p", { class: "muted" }, t("Brak połączonych urządzeń. Dodaj czytnik w zakładce „Urządzenia”."))
      : !showTable
        ? !empty && h("p", { class: "muted" }, S.favOnly ? t("Brak ulubionych wtyczek w magazynie.") : t("Żadna wtyczka z panelu nie jest jeszcze przypisana do czytnika."))
        : [rows.length > 0 && plugFilterBar(rows, devs, flt), pluginTable(rows, devs, other, flt)],
    bar,
    S.plugLegend && rows.length > 0 && plugLegend(),
    S.plugSteps && !fresh && stepsCard(),
    showTable && S.plugOther && other.size > 0 && h("p", { class: "muted small takeover" },
      t("koligilo nie rusza ręcznych ani wbudowanych wtyczek. Żeby zarządzać ręczną razem z koligilo: na czytniku %1 → Wyślij wtyczkę na serwer…, potem zatwierdź ją tutaj w tabeli. Wbudowanych nie da się przejąć.", MENU_PATH) + " " +
      t("Czytnik, który nie rozróżnia katalogów (np. Kindle, Kobo) albo ma starszy plugin, nie zgłasza pochodzenia — wtedy wbudowana wtyczka spoza naszej listy też może trafić tutaj.")),
    !S.favOnly && extraFav.length > 0 && h("section", { class: "card", style: "margin-top:var(--card-gap)" },
      h("h2", { style: "margin-top:0" }, t("Ulubione z galerii (jeszcze niezainstalowane)")),
      h("p", { class: "muted small", style: "margin-top:0" }, t("Gwiazdka nie instaluje wtyczki — to tylko zakładka.")),
      extraFav.map(full => h("div", { class: "row", style: "justify-content:space-between;align-items:center;padding:6px 0;border-top:1px solid var(--line)" },
        h("div", { style: "display:flex;align-items:center;gap:8px" }, favStar("gh:" + full),
          h("span", {}, h("span", { class: "pname" }, galleryTitle(full)), h("small", { class: "pdir" }, full))),
        h("button", { type: "button", onclick: () => openGalleryFor(full) }, t("Znajdź w galerii"))))));
}

// ------------------------------------------------ new readers: the "3 kroki" (3 steps) table (TASK-33, TASK-69)
//
// A reader that has no koligilo plugin yet (neither assigned nor installed)
// gets a row in the steps table above the matrix: consent on the reader -> plugin choice -> approval on
// the reader. Step 2 is a shortcut for the same POST /api/admin/devices/{id}/plugins as the + in the matrix
// ("Jak <inny czytnik>", "Wszystkie z magazynu") or the "Dodaj wtyczkę" sheet for one reader.
// Consent (step 1) and approval (step 3) are given only on the reader - the panel just shows them (PC-004).

const NOPLUG_KEY = "koligilo.noPlugins.";
function noPlugGet(id) { try { return localStorage.getItem(NOPLUG_KEY + id) === "1"; } catch { return false; } }
function noPlugSet(id) { try { localStorage.setItem(NOPLUG_KEY + id, "1"); } catch {} render(); }

function freshDevices() {
  return S.state.devices.filter(d => !noPlugGet(d.id) && !(d.plugin_inventory || []).some(p => p.managed));
}

// set to assign "as on another reader": only versions the panel has approved
function plugSetFrom(other) {
  const out = {};
  for (const [dir, sha] of Object.entries(other.plugins || {})) if (pluginByHash(sha) && pluginByHash(sha).approved) out[dir] = sha;
  return out;
}
function plugSetAll() {
  const out = {};
  for (const dir of new Set((S.plugins || []).filter(v => v.approved).map(v => v.dir))) out[dir] = latestApproved(dir).sha256;
  return out;
}

// TASK-69 -> "Wtyczki" UX: every new reader is one bar - the name, and under it three steps side by side (consent, plugins,
// approval). Steps 1 and 3 are done only on the reader (PC-004), the bar merely describes them; in step 2 the buttons
// do not wrap. The reader's menu path appears once, in the sentence above the bars.
function freshTable(devs) {
  if (!devs.length) return null;
  const all = plugSetAll(), nAll = Object.keys(all).length;
  const st = (ok, text) => h("span", { class: "fst" + (ok ? " done" : "") }, ok ? "✓ " : "", text);
  const L = [t("1. Zgoda na czytniku"), t("2. Wtyczki w panelu"), t("3. Zatwierdzenie na czytniku")];
  const step = (label, body, cls) => h("li", { class: "fstep" + (cls ? " " + cls : "") }, h("span", { class: "fsl" }, label), body);
  return h("section", { class: "card fresh", "aria-labelledby": "fresh-title" },
    h("h2", { id: "fresh-title" }, tp(devs.length, "Czytnik bez wtyczek", "Czytniki bez wtyczek", "Czytniki bez wtyczek")),
    h("p", { class: "muted small" }, t("Kroki 1 i 3 robisz na czytniku (%1): najpierw Zgody → Pozwól instalować wtyczki, a po wyborze wtyczek Synchronizuj teraz i zatwierdź listę. Wtyczka to kod z pełnymi uprawnieniami na czytniku, dlatego koligilo nigdy nie instaluje jej samo.", MENU_PATH)),
    h("ul", { class: "fstrip" }, devs.map(d => {
      const targets = Object.keys(d.plugins || {}), picked = targets.length > 0;
      const done3 = picked && targets.every(dir => plugCell(d, dir).k === "ok");
      const busy = S.devPluginBusy === d.id;
      const others = S.state.devices.filter(o => o.id !== d.id)
        .map(o => ({ o, set: plugSetFrom(o) })).filter(x => Object.keys(x.set).length > 0).slice(0, 2);
      return h("li", { class: "fdev" },
        h("div", { class: "fhead" }, h("b", { class: "fname" }, d.name),
          h("button", { type: "button", class: "linkbtn small", "aria-label": t("Oznacz czytnik %1: bez wtyczek", d.name), onclick: () => noPlugSet(d.id) }, t("Oznacz: bez wtyczek"))),
        h("ol", { class: "fsteps" },
          step(L[0], st(d.plugins_allowed, d.plugins_allowed ? t("zgoda") : t("brak zgody"))),
          step(L[1], picked ? st(true, targets.map(pluginTitle).join(", "))
            : h("div", { class: "row fresh-acts" },
              others.map(x => h("button", { type: "button", disabled: busy, onclick: () => saveDevicePlugins(d, x.set) },
                t("Jak %1 (%2)", x.o.name, Object.keys(x.set).length))),
              nAll > 0 && h("button", { type: "button", disabled: busy, onclick: () => saveDevicePlugins(d, all) }, t("Wszystkie z magazynu (%1)", nAll)),
              h("button", { type: "button", disabled: busy, onclick: () => openAddSheet(nAll > 0 ? "magazyn" : "galeria", null, [d.id]) }, t("Wybierz…"))), "fmid"),
          step(L[2], st(done3, done3 ? t("zatwierdzone") : picked ? t("czeka na synchronizację") : t("po kroku 2")))));
    })));
}

// Marks in a plugin row are icons with a tooltip and a screen-reader description ("Wtyczki" UX); the shape carries meaning, not colour.
// Constant strings, no server data (innerHTML is safe).
const PLUG_BADGE = {
  shared: '<path d="M3 7h13M13 4l3 3-3 3M17 13H4M7 10l-3 3 3 3"/>',
  gal: '<path d="M10 16.5V5M5.2 9.6 10 4.8l4.8 4.8"/>',
  accept: '<rect x="2.6" y="2.6" width="14.8" height="14.8" rx="3.5"/><path d="M6.4 10.4l2.5 2.5 4.7-5.2"/>',
};
function plugBadge(kind, label, extra) {
  const el = h("span", { class: "pb pb-" + kind + (label ? "" : " pb-dec"), ...(label ? { role: "img", "aria-label": label, title: label } : { "aria-hidden": "true" }), ...(extra || {}) });
  el.innerHTML = '<svg viewBox="0 0 20 20" focusable="false">' + PLUG_BADGE[kind] + '</svg>';
  return el;
}

function pluginMatrixRow(dir, devs) {
  const upd = updateFor(dir), pend = pendingVersions(dir);
  const sel = S.plugSel && S.plugSel.dir === dir;
  const shared = !!(S.state.shared_plugins || {})[dir];
  const ver = (latestApproved(dir) || {}).version || "", title = pluginTitle(dir);
  const detId = "pdet-" + dir;
  const accBusy = pend.length === 1 && S.approveBusy === pend[0].sha256;
  const row = h("tr", { class: (sel ? "sel" : "") + (S.plugFlash && S.plugFlash.has(dir) ? " flash" : "") },
    h("th", { scope: "row", class: "pn" },
      // one line: star, name, version; marks at the end of the row. The plugin directory only in the tooltip and in details.
      h("span", { class: "pmname" }, favStar("dir:" + dir),
        h("button", { type: "button", id: "pn-" + dir, class: "linkbtn pmopen", title: title + " — " + dir, "aria-expanded": String(!!(sel && !S.plugSel.dev)),
          "aria-controls": sel ? detId : null, onclick: () => plugSelect(dir, null) }, title),
        ver && h("span", { class: "pver" }, ver),
        h("span", { class: "pbadges" },
          // "wspólna" (shared) only as a state mark (TASK-77); toggled in the plugin details
          shared && plugBadge("shared", t("Wspólna: trafia do każdego nowego czytnika i do wszystkich obecnych. Przełącznik jest w szczegółach wtyczki.")),
          upd && plugBadge("gal", t("Nowsza wersja w galerii: %1", upd.latest_tag || upd.latest_sha.slice(0, 7)), { class: "pb pb-gal warn" }),
          // a version from the reader awaits approval: one icon in the row (approval is still only in the panel, PC-004)
          pend.length === 1 && h("button", { type: "button", class: "pb pb-accept pb-act warn", disabled: accBusy,
            title: accBusy ? t("Akceptuję…") : t("Zaakceptuj: wtyczka wysłana z czytnika czeka na Twoją akceptację"),
            "aria-label": accBusy ? t("Akceptuję…") : t("Zaakceptuj %1: wtyczka wysłana z czytnika czeka na Twoją akceptację", title),
            onclick: () => approvePlugin(pend[0]) }, plugBadge("accept")),
          pend.length > 1 && h("button", { type: "button", class: "pb pb-accept pb-act warn", title: t("Do akceptacji: %1", pend.length),
            "aria-label": t("%1: do akceptacji %2 wersji wysłanych z czytników — otwórz szczegóły", title, pend.length),
            onclick: () => plugSelect(dir, null) }, plugBadge("accept"), h("b", { class: "pbn", "aria-hidden": "true" }, pend.length))))),
    devs.map(d => {
      const c = plugCell(d, dir), on = S.plugSel && S.plugSel.dir === dir && S.plugSel.dev === d.id;
      const wc = !d.plugins_allowed || d.plugin_root_unloaded ? " warncol" : "";
      // only a mark in the cell; the version is in the description (tooltip, screen reader) and in the details
      const v = plugVer(c);
      let label = `${d.name}: ${title} — ${plugStateText(c)}` + (v ? ` (${v})` : "");
      if (d.plugin_root_unloaded) label += ". " + ROOT_UNLOADED_SHORT;
      if (c.k === "none") {
        const lv = latestApproved(dir);
        return h("td", { class: "cell" + wc }, lv
          ? h("button", { type: "button", class: "pcell none", title: t("Przypisz %1 do %2", lv.version || lv.sha256.slice(0, 12), d.name),
              "aria-label": t("Przypisz %1 %2 do %3", title, lv.version || "", d.name), disabled: S.devPluginBusy === d.id,
              onclick: () => saveDevicePlugins(d, { ...(d.plugins || {}), [dir]: lv.sha256 }) }, plugGlyph("none"))
          : h("span", { class: "muted", "aria-label": label, title: t("Brak zaakceptowanej wersji") }, "–"));
      }
      return h("td", { class: "cell" + wc }, h("button", { type: "button", id: `pc-${dir}-${d.id}`, class: "pcell s-" + c.k + (on ? " on" : ""), title: label, "aria-label": label,
        "aria-expanded": String(on), "aria-controls": on ? detId : null, onclick: () => plugSelect(dir, d.id) }, plugGlyph(c.k)));
    }));
  // details expand in place: a full-width band under the clicked row, one at a time ("Wtyczki" UX)
  return sel ? [row, h("tr", { class: "pdrow" }, h("td", { colspan: String(devs.length + 1) }, plugDetail(detId)))] : row;
}

// Shared plugins (PC-017): one list for all readers. Changing the list adds the entry
// to the target state of every paired reader and every new one; removal from the list uninstalls
// nothing. Consent and installation confirmation are still given only by the reader (PC-004).
async function saveShared(next, okText) {
  S.sharedBusy = true; S.plugMsg = null; render();
  try {
    const out = await api("POST", "/api/admin/shared-plugins", { plugins: next });
    S.plugMsg = { ok: true, text: okText(out.changed || []) };
  } catch (e) {
    S.plugMsg = { ok: false, text: e.message };
  }
  S.sharedBusy = false;
  await refresh();
}

async function toggleShared(dir) {
  const shared = { ...(S.state.shared_plugins || {}) }, name = pluginTitle(dir);
  if (shared[dir]) {
    delete shared[dir];
    return saveShared(shared, () => t("„%1” nie jest już wspólna: nowe czytniki jej nie dostaną, a czytniki, które ją mają, ją zachowują.", name));
  }
  const v = latestApproved(dir);
  if (!v) { S.plugMsg = { ok: false, text: t("„%1” nie ma zaakceptowanej wersji w panelu — zaakceptuj ją najpierw.", name) }; return render(); }
  if (!await askConfirm(t("Dodać „%1” do wtyczek wspólnych?\n\nTrafi do wszystkich czytników (%2) i do każdego nowego. Czytnik i tak poprosi o potwierdzenie instalacji.", name, S.state.devices.length), t("Dodaj do wspólnych"))) return;
  shared[dir] = v.sha256;
  return saveShared(shared, ch => t("„%1” jest wspólna.", name) + (ch.length ? " " + t("Dopisano ją czytnikom: %1.", ch.join(", ")) + " " + SYNC_HINT : " " + t("Wszystkie czytniki już ją mają.")));
}

function plugSelect(dir, dev) {
  const same = S.plugSel && S.plugSel.dir === dir && S.plugSel.dev === dev;
  if (same) return plugClose();
  S.plugSel = { dir, dev };
  S.plugFrom = dev ? `pc-${dir}-${dev}` : `pn-${dir}`;
  S.plugMsg = null;
  render();
  const c = document.getElementById("pd-close");
  c?.focus({ preventScroll: true });
  c?.closest(".pdrow")?.scrollIntoView({ block: "nearest" });
}
// closing the expanded details: focus returns to the cell (or the name) it was opened from
function plugClose() {
  const from = S.plugFrom;
  S.plugSel = null; S.plugFrom = null;
  render();
  if (from) document.getElementById(from)?.focus();
}
document.addEventListener("keydown", ev => {
  if (ev.key === "Escape" && S.plugSel && S.tab === "wtyczki" && !S.addSheet && !document.querySelector("dialog[open]")) {
    ev.preventDefault(); plugClose();
  }
});

// Plugin details (TASK-77 -> "Wtyczki" UX): a band expanded in place under the clicked row (instead of a drawer on the right):
// the selected plugin (and reader) - the full state sentence with a hint, the "wspólna" switch, versions in the store,
// update, approval and removal. Non-modal: the table beside it still works, Esc closes, and the open state (S.plugSel)
// survives the 3 s re-renders. The inner band is stuck to the left edge (sticky), so when the matrix scrolls
// horizontally the details stay in view.
function plugDetail(id) {
  const { dir, dev } = S.plugSel;
  const d = dev ? S.state.devices.find(x => x.id === dev) : null;
  if (dev && !d) { S.plugSel = null; return null; }
  const versions = (S.plugins || []).filter(v => v.dir === dir)
    .sort((a, b) => String(b.added).localeCompare(String(a.added)));
  const c = d ? plugCell(d, dir) : null, upd = updateFor(dir);
  const shared = !!(S.state.shared_plugins || {})[dir];
  return h("div", { class: "plugdetail pdinline", id, role: "region", "aria-label": t("Szczegóły wtyczki: %1", pluginTitle(dir)) },
    h("div", { class: "pdwrap" },
    h("div", { class: "row", style: "justify-content:space-between;align-items:flex-start;flex-wrap:nowrap" },
      h("h2", { style: "margin:0" }, pluginTitle(dir), h("small", { class: "pdir", title: t("Nazwa katalogu wtyczki na czytniku") }, dir), d && h("span", { class: "muted" }, " " + t("na %1", d.name))),
      h("button", { type: "button", id: "pd-close", onclick: plugClose }, t("Zamknij"))),
    c && h("p", { class: "pdstate" }, plugGlyph(c.k), " ", h("b", {}, plugStateText(c)), plugVer(c) && h("span", { class: "vv" }, " · " + plugVer(c)),
      PLUG_STATE[c.k].hint && h("span", { class: "muted small", style: "display:block;margin-top:2px" }, PLUG_STATE[c.k].hint)),
    h("div", { class: "pdshared" },
      h("button", { type: "button", class: "chip pin" + (shared ? " on" : ""), "aria-pressed": String(shared), disabled: S.sharedBusy,
        title: shared ? t("Wspólna: trafia do każdego nowego czytnika i do wszystkich obecnych. Kliknij, żeby przestać (czytniki zachowują ją).")
          : t("Dodaj do wtyczek wspólnych: trafi do wszystkich czytników i do każdego nowego."),
        onclick: () => toggleShared(dir) }, t("⇄ wspólna")),
      h("span", { class: "muted small" }, t("Trafia do wszystkich czytników i do każdego nowego."))),
    c && c.k === "manual" && h("p", { class: "muted small" },
      (c.inv && c.inv.origin === "builtin" ? t("Wbudowana w KOReadera.") : c.inv && c.inv.origin === "manual" ? t("Zainstalowana ręcznie.") : t("Zainstalowana ręcznie albo wbudowana w KOReadera."))
      + " " + t("koligilo jej nie aktualizuje ani nie usuwa.") + (!c.inv || c.inv.origin !== "builtin" ? " " + TAKEOVER_HINT : "")),
    c && c.k !== "manual" && h("div", { class: "row" },
      c.canRemove && h("button", { type: "button", class: "danger", disabled: S.devPluginBusy === d.id, onclick: () => removeDevicePlugin(d, dir) }, t("Usuń z czytnika")),
      !c.canRemove && c.sha && h("span", { class: "muted small" }, t("Zainstalowana ręcznie — nie da się usunąć z panelu."))),
    upd && updateRow(upd),
    versions.length > 0 && h("div", { class: "matrix-wrap" }, labelCells(h("table", { class: "matrix plugins" },
      h("thead", {}, h("tr", {}, h("th", {}, t("Wersja w panelu")), h("th", {}, t("Źródło")), h("th", {}, t("Pochodzenie")), h("th", {}, t("Stan")), h("th", {}, t("Akcje")))),
      h("tbody", {}, versions.map(v => {
        const pending = v.source === "urządzenie" && !v.approved, isTarget = d && (d.plugins || {})[dir] === v.sha256;
        return h("tr", {},
          h("td", {}, v.version || v.sha256.slice(0, 12)),
          h("td", {}, PLUG_SRC[v.source] || v.source),
          h("td", { class: "muted small" }, v.source_ref || "—"),
          h("td", {}, pending ? h("span", { class: "badge warn" }, t("czeka na akceptację")) : isTarget ? h("span", { class: "ok" }, t("przypisana")) : h("span", { class: "ok" }, t("zaakceptowana"))),
          h("td", {}, pending
            ? h("button", { type: "button", class: "primary", disabled: S.approveBusy === v.sha256, onclick: () => approvePlugin(v) }, S.approveBusy === v.sha256 ? t("Akceptuję…") : t("Zaakceptuj"))
            : d && !isTarget && h("button", { type: "button", disabled: S.devPluginBusy === d.id,
                onclick: () => saveDevicePlugins(d, { ...(d.plugins || {}), [dir]: v.sha256 }) }, t("Przypisz do %1", d.name))));
      })))))));
}

// Plugins -> "Ustawienia wtyczek" (plugin settings, TASK-26): the plugins' own settings, separate from
// "Ustawienia czytników" (device/KOReader). Each plugin is a section with a header -
// for now only KOPad (gamepad button mapping, PC-011/PC-012). The edit state
// (S.pad.drafts) lives in S, so it survives background refresh (the interval at the bottom of the file
// refreshes this tab, though not the other "Wtyczki" tabs).
// Plugin sections in the "Ustawienia czytników" index (TASK-74): [{sec, body, count, plug}]. A section appears
// only when the server knows the plugin's group; the counter as with KOReader sections (set / all).
function pluginSections(byId) {
  const cnt = (file, opts) => { let n = 0; for (const o of opts) { const id = idFor(file, o.key); if (id && currentValue(byId.get(id)).state !== "absent") n++; } return [n, opts.length]; };
  const out = [];
  if (catalogGroup("rosetta_ustawienia")) out.push({ sec: { id: "pl-rosetta", label: "Rosetta" }, body: rosettaSettingsSection, count: cnt(ROSETTA_FILE, ROSETTA_OPTS), plug: true });
  if (catalogGroup("asystent")) out.push({ sec: { id: "pl-assistant", label: t("Asystent AI") }, body: assistantSettingsSection, count: cnt(ASSISTANT_FILE, ASSISTANT_OPTS), plug: true });
  if (typeof Padmap !== "undefined" && catalogGroup("kopad")) {
    const pv = byId.get(Padmap.ID), has = pv && currentValue(pv).state !== "absent";
    out.push({ sec: { id: "pl-kopad", label: "KOPad" }, body: () => h("section", { "aria-labelledby": "plugset-kopad" },
      h("h2", { id: "plugset-kopad" }, t("KOPad: gamepad")), kopadCard()), count: [has ? 1 : 0, 1], plug: true });
  }
  return out;
}

// --- Rosetta: translation settings (TASK-40) ---
//
// The catalog group "rosetta_ustawienia" (settings/rosetta.lua) so far had only raw
// values in "Zaawansowane". Here the same keys get ordinary controls (the same as in
// "Ustawienia czytników": settingRow/control -> ctlSave -> luaSerialize). Default values
// are the plugin's defaults (rosetta_config.lua). API keys and the model address are a separate group
// (secret) and live in "Konta" -> Rosetta; formatting_mode, font_size and book__* stay outside the panel.
const ROSETTA_FILE = "settings/rosetta.lua";
const ROSETTA_LANGS = [["auto", t("wykryj automatycznie")], ["pl", t("polski")], ["en", t("angielski")], ["de", t("niemiecki")], ["fr", t("francuski")],
  ["es", t("hiszpański")], ["it", t("włoski")], ["la", t("łacina")], ["el", t("grecki")], ["ru", t("rosyjski")], ["ar", t("arabski")], ["fa", t("perski")], ["tr", t("turecki")]];
const ROSETTA_OPTS = [
  { key: "backend", kind: "choice", label: t("Skąd bierze się tłumaczenie"), default: "google",
    values: ["google", "ai", "aligned"], labels: ["Google Translate", t("Model AI"), t("Gotowy przekład")],
    help: [t("Google Translate działa od razu i nie wymaga klucza. Model AI tłumaczy z kontekstem (poprzednia i następna strona) i potrzebuje dostępu do modelu — wpisz go w „Konta” → Rosetta."),
      t("„Gotowy przekład” podaje ludzkie tłumaczenie z pliku parallel-aligned.json obok książki (paraligilo); akapity, których w nim brakuje, tłumaczy model AI, więc i tu przyda się klucz.")] },
  { key: "source_lang", kind: "text", label: t("Język oryginału"), default: "auto", suggest: ROSETTA_LANGS, placeholder: "auto",
    help: [t("Kod języka książki (np. la, el, ar) albo „auto”, żeby wtyczka sama go wykryła.")] },
  { key: "target_lang", kind: "text", label: t("Język tłumaczenia"), default: "en", suggest: ROSETTA_LANGS, placeholder: "pl",
    help: [t("Kod języka, na który tłumaczysz (np. pl). Wtyczka domyślnie tłumaczy na angielski.")] },
  { key: "auto_translate", kind: "switch", label: t("Tłumacz od razu po otwarciu strony"), default: true, on: true, off: false,
    help: [t("Wyłączone: panel tłumaczenia pokazuje tekst dopiero po ręcznym wywołaniu tłumaczenia.")] },
  { key: "panel_height_ratio", kind: "choice", label: t("Wysokość panelu tłumaczenia"), default: 0.5,
    values: [0.3, 0.4, 0.5, 0.6], labels: ["30%", "40%", "50%", "60%"], custom: { min: 0.2, max: 0.8, step: 0.05 },
    help: [t("Jaką część ekranu zajmuje panel z tłumaczeniem, jako ułamek: 0,5 to połowa ekranu.")] },
  { key: "font_size_percent", kind: "choice", label: t("Rozmiar tekstu w panelu"), default: 100, unit: "%",
    values: [70, 80, 90, 100, 110], labels: ["70", "80", "90", "100", "110"], custom: { min: 40, max: 200, step: 5 },
    help: [t("Rozmiar czcionki w panelu jako procent rozmiaru czcionki książki (100 = taki sam).")] },
  { key: "line_spacing_override", kind: "choice", label: t("Interlinia w panelu"), default: 0, unit: "%",
    values: [0, 100, 120, 130, 150], labels: [t("jak w książce"), "100", "120", "130", "150"], custom: { min: 50, max: 200, step: 5 },
    help: [t("„Jak w książce” zostawia interlinię książki; liczba to własna interlinia w procentach.")] },
  { key: "paragraph_indent_chars", kind: "choice", label: t("Wcięcie akapitu w panelu"), default: 0, unit: t("znaki"),
    values: [0, 2, 4, 6], labels: [t("brak"), "2", "4", "6"], custom: { min: 0, max: 20, step: 1 },
    help: [t("Ile spacji dopisać na początku każdego akapitu tłumaczenia.")] },
  { key: "font_override", kind: "text", label: t("Czcionka panelu"), default: "", allowEmpty: true, placeholder: t("jak w książce"),
    help: [t("Nazwa czcionki dokładnie tak, jak w KOReaderze (np. Alegreya Sans). Puste pole: czcionka książki.")] },
  { key: "anchor_min_confidence", kind: "choice", label: t("Próg pewności dopasowania"), default: 0,
    values: [0, 0.5, 0.8], labels: [t("pokaż wszystko"), "0,5", "0,8"], custom: { min: 0, max: 1, step: 0.05 },
    help: [t("Dotyczy tylko „Gotowego przekładu”: pary akapitów dopasowane z mniejszą pewnością są pomijane. 0 pokazuje każdą parę, także niepewną.")] },
  { key: "clear_cache_on_start", kind: "switch", label: t("Czyść pamięć tłumaczeń przy starcie"), default: false, on: true, off: false,
    help: [t("Opcja diagnostyczna: po każdym uruchomieniu KOReadera tłumaczenia zapisane na czytniku znikają i wtyczka tłumaczy strony od nowa.")] },
];

function rosettaSettingsSection() {
  const g = catalogGroup("rosetta_ustawienia");
  if (!g) return null;
  const byId = new Map(S.state.values.map(v => [v.id, v]));
  const items = ROSETTA_OPTS.map(o => {
    const id = idFor(ROSETTA_FILE, o.key);
    return id && { el: settingRow(o, id, byId.get(id), ""), set: currentValue(byId.get(id)).state !== "absent" };
  }).filter(Boolean);
  // the "Model AI" and "Gotowy przekład" backends (a model for missing paragraphs) need a key from "Konta"
  const bid = idFor(ROSETTA_FILE, "backend"), bcv = currentValue(bid && byId.get(bid));
  const backend = bcv.state === "ok" ? bcv.value : "google";
  const noKey = S.acc && (backend === "ai" || backend === "aligned") && !S.acc.rosetta?.has_api_key;
  return h("section", { "aria-labelledby": "plugset-rosetta" },
    h("h2", { id: "plugset-rosetta" }, "Rosetta"),
    h("div", { class: "card sgroup rosettaset" },
      plugContext("rosetta_ustawienia", items, { accounts: true }),
      noKey && h("div", { class: "padwarn", role: "alert" },
        h("p", {}, h("strong", {}, t("Brakuje klucza do modelu AI"))),
        h("p", { class: "small" }, backend === "ai" ? t("Wybrano tłumaczenie modelem AI, a w „Konta” nie ma zapisanego klucza, więc Rosetta nie przetłumaczy żadnej strony. ")
          : t("Akapity, których nie ma w gotowym przekładzie, tłumaczy model AI, a w „Konta” nie ma zapisanego klucza. "),
          h("button", { type: "button", class: "linkbtn", onclick: () => { S.accOpen = "rosetta"; showTab("konta"); } }, t("Dodaj klucz")))),
      valBlocks("pl-rosetta", items)));
}

// Plugin section context bar instead of an intro paragraph (TASK-32): who gets the group, shortcuts to "Co synchronizować"
// and (Rosetta) to the keys in "Konta", a counter of shared settings. The plugin description is in "Jak to działa".
function plugContext(group, items, o = {}) {
  const ds = S.state.devices, on = ds.filter(d => d.groups && d.groups[group]);
  const off = ds.filter(d => !(d.groups && d.groups[group]));
  const warn = ds.length > 0 && on.length < ds.length;
  const reach = !ds.length ? t("Nie sparowano jeszcze żadnego czytnika.")
    : ds.length === 1 ? (on.length ? t("Trafia na jedyny czytnik.") : t("Nie trafia na jedyny czytnik."))
    : on.length === 0 ? t("Nie trafia na żaden czytnik")
    : on.length === ds.length ? t("Trafia na wszystkie czytniki (%1)", ds.length)
    : t("Trafia na %1 z %2 czytników", on.length, ds.length);
  return h("div", { class: "plugctx", role: "group", "aria-label": t("Kontekst sekcji") },
    h("span", { class: "plugctx-r" + (warn ? " warn" : ""), title: ds.length ? t("Dostają: %1.", on.map(d => d.name).join(", ") || t("nikt")) + (off.length ? " " + t("Grupa wyłączona na: %1 (zakładka „Co synchronizować”).", off.map(d => d.name).join(", ")) : "") : null },
      warn ? "⚠ " : "", reach),
    h("button", { type: "button", class: "linkbtn", onclick: () => showTab("grupy") }, t("Co synchronizować")),
    o.accounts && h("button", { type: "button", class: "linkbtn", onclick: () => { S.accOpen = "rosetta"; showTab("konta"); } }, t("Klucze API w Konta")),
    h("span", { class: "muted small plugctx-n" }, t("Ustawione wspólnie: %1 z %2", items.filter(x => x.set).length, items.length)));
}

// --- AI Assistant: settings of the assistant plugin (TASK-47) ---
//
// The catalog group "asystent" (settings/assistant.lua). Default values checked in the plugin's source
// (assistant_settings.lua / assistant_dialog.lua: readSetting("key", default)). Fields without a
// confirmed default (provider, languages) we do not fill in: the panel shows "nie ustawiono" (not set).
// API keys and the provider list are configuration.lua in the plugin directory on the reader - outside the
// koligilo catalog, so they never travel. previous_config_ai_provider is the plugin's internal marker
// (stays in "Zaawansowane").
const ASSISTANT_FILE = "settings/assistant.lua";
const ASSISTANT_LANGS = [["Polish", t("polski")], ["English", t("angielski")], ["German", t("niemiecki")], ["French", t("francuski")],
  ["Spanish", t("hiszpański")], ["Italian", t("włoski")], ["Latin", t("łacina")], ["Greek", t("grecki")], ["Russian", t("rosyjski")], ["Arabic", t("arabski")]];
const ASSISTANT_OPTS = [
  { key: "provider", kind: "text", label: t("Dostawca AI"), placeholder: t("np. openai"),
    help: [t("Nazwa wpisu z listy dostawców w configuration.lua na czytniku (np. openai, anthropic). Jeśli czytnik nie ma dostawcy o takiej nazwie, wtyczka wybierze innego i nadpisze to ustawienie — dlatego włączaj to tylko, gdy czytniki mają te same nazwy dostawców."),
      t("Gdy zmienisz dostawcę domyślnego w configuration.lua, wtyczka przy następnym uruchomieniu przełączy się na niego niezależnie od tej wartości.")] },
  { key: "response_language", kind: "text", label: t("Język odpowiedzi AI"), suggest: ASSISTANT_LANGS, placeholder: t("język interfejsu"),
    help: [t("Język, w którym AI ma odpowiadać (nazwa po angielsku trafia do zapytania, np. Polish). Nie ustawiono: język interfejsu KOReadera. Żeby wrócić do tego stanu, użyj „usuń” pod kontrolką.")] },
  { key: "dict_language", kind: "text", label: t("Język słownika"), suggest: ASSISTANT_LANGS, placeholder: t("język interfejsu"),
    help: [t("Język objaśnień w oknie słownika AI. Nie ustawiono: język interfejsu KOReadera. Żeby wrócić do tego stanu, użyj „usuń” pod kontrolką.")] },
  { key: "dict_popup_show_dictionary", kind: "switch", label: t("„Słownik (AI)” w oknie słownika"), default: true, on: true, off: false,
    help: [t("Dodaje przycisk Słownik (AI) do okna, które otwiera się po dotknięciu słowa w słowniku KOReadera.")] },
  { key: "dict_popup_show_wikipedia", kind: "switch", label: t("„Wikipedia (AI)” w oknie słownika"), default: true, on: true, off: false,
    help: [t("Dodaje przycisk Wikipedia (AI) do tego samego okna.")] },
  { key: "use_stream_mode", kind: "switch", label: t("Odpowiedź na żywo (strumień)"), default: true, on: true, off: false,
    help: [t("Odpowiedź pojawia się słowo po słowie, w miarę jak AI ją pisze. Wyłączone: czytnik czeka na całość.")] },
  { key: "stream_mode_auto_scroll", kind: "switch", label: t("Przewijaj odpowiedź w trakcie pisania"), default: true, on: true, off: false,
    help: [t("Ma znaczenie tylko przy odpowiedzi na żywo: okno samo przewija się za nowym tekstem.")] },
  { key: "large_stream_dialog", kind: "switch", label: t("Duże okno odpowiedzi na żywo"), default: true, on: true, off: false,
    help: [t("Ma znaczenie tylko przy odpowiedzi na żywo: okno strumienia zajmuje większą część ekranu.")] },
  { key: "auto_copy_asked_question", kind: "switch", label: t("Kopiuj zadane pytanie do schowka"), default: true, on: true, off: false,
    help: [t("Po wysłaniu pytania jego treść trafia do schowka czytnika. Działa tylko na urządzeniach, które mają schowek.")] },
];

function assistantSettingsSection() {
  const g = catalogGroup("asystent");
  if (!g) return null;
  const byId = new Map(S.state.values.map(v => [v.id, v]));
  const items = ASSISTANT_OPTS.map(o => {
    const id = idFor(ASSISTANT_FILE, o.key);
    return id && { el: settingRow(o, id, byId.get(id), ""), set: currentValue(byId.get(id)).state !== "absent" };
  }).filter(Boolean);
  return h("section", { "aria-labelledby": "plugset-assistant" },
    h("h2", { id: "plugset-assistant" }, t("Asystent AI")),
    h("div", { class: "card sgroup assistantset" },
      plugContext("asystent", items),
      h("p", { class: "muted small padintro" },
        t("Klucze API i lista dostawców leżą w pliku configuration.lua w katalogu wtyczki na czytniku (assistant.koplugin) i NIE są synchronizowane — każdy czytnik wpisujesz osobno.")),
      valBlocks("pl-assistant", items)));
}
// --- favourites (TASK-20) ---
//
// Stars stay on top of the "Zainstalowane" matrix (the "Tylko ulubione" filter)
// and in the "Dodaj wtyczkę" sheet. Favourite != installation: it is only a bookmark.

function isFav(key) { return !!(S.state && S.state.favorites && S.state.favorites.includes(key)); }

async function toggleFavorite(key, on) {
  S.favBusy = key; render();
  try { await api(on ? "PUT" : "DELETE", "/api/admin/plugins/favorites", { key }); }
  catch (e) { S.error = e.message; }
  S.favBusy = null;
  refresh();
}

function favStar(key) {
  const on = isFav(key);
  const what = key.startsWith("gh:") ? galleryTitle(key.slice(3)) : key.startsWith("dir:") ? pluginTitle(key.slice(4)) : key;
  return h("button", {
    type: "button", class: "star" + (on ? " on" : ""), "aria-pressed": String(on), disabled: S.favBusy === key,
    "aria-label": on ? t("Usuń z ulubionych: %1", what) : t("Dodaj do ulubionych: %1", what),
    title: on ? t("Ulubione — kliknij, żeby usunąć") : t("Dodaj do ulubionych"),
    onclick: ev => { ev.stopPropagation(); toggleFavorite(key, !on); },
  }, on ? "★" : "☆");
}

// dirGalleryRepos: gallery repositories from which any
// version of this directory comes (usually one; monorepo - irrelevant for favourites).
function dirGalleryRepos(versions) {
  const set = new Set();
  for (const v of versions) {
    if (v.source === "galeria" && v.source_ref) {
      const at = v.source_ref.lastIndexOf("@");
      if (at > 0) set.add(v.source_ref.slice(0, at).toLowerCase());
    }
  }
  return [...set];
}

// dirIsFavorite: a directory counts as a favourite when starred
// directly ("dir:") or when the gallery repository it comes from is a favourite.
function dirIsFavorite(dir, versions) {
  if (isFav("dir:" + dir)) return true;
  return dirGalleryRepos(versions).some(full => isFav("gh:" + full));
}

// favoriteReposNotInstalled: favourite gallery repositories that are not yet
// in the store - favourite != installation (TASK-20), so they may hang here
// with no assigned version.
function favoriteReposNotInstalled(versions) {
  const installed = new Set(dirGalleryRepos(versions));
  return (S.state.favorites || [])
    .filter(k => k.startsWith("gh:"))
    .map(k => k.slice(3))
    .filter(full => !installed.has(full.toLowerCase()))
    .sort();
}

function openGalleryFor(full) {
  openAddSheet("galeria", full);
}
async function approvePlugin(v) {
  if (!await askConfirm(
    t("Zaakceptować „%1” (katalog %2, wersja %3) przysłaną z czytnika (%4)?", pluginVerName(v), v.dir, v.version || v.sha256.slice(0, 12), v.source_ref) + "\n\n" +
    t("To kod z czytnika, nie z galerii ani z ręcznego uploadu — po akceptacji będzie można przypisać go INNYM urządzeniom. Sprawdź, czy to na pewno wtyczka, której się spodziewasz."), t("Zaakceptuj"))) return;
  S.approveBusy = v.sha256; render();
  try {
    await api("POST", `/api/admin/plugins/${v.sha256}/approve`);
  } catch (e) {
    S.error = e.message;
  }
  S.approveBusy = null;
  refresh();
}
function updateRow(u) {
  const key = u.repo;
  const busy = S.galUpdateBusy === key;
  const msg = S.galUpdateMsg[key];
  return h("article", { class: "card", style: "margin-bottom:10px" },
    h("h4", { style: "margin:0 0 4px" }, u.dir ? pluginLabel(u.dir) : galleryTitle(u.repo), " ",
      h("span", { class: "badge warn" }, t("dostępna aktualizacja"))),
    h("p", { class: "muted small", style: "margin:0 0 6px" },
      `${u.current_version || u.current_sha.slice(0, 12)} → ${u.latest_tag || u.latest_sha.slice(0, 12)}` +
      (u.published_at && !u.published_at.startsWith("0001") ? " · " + t("opublikowano %1", ago(u.published_at)) : "")),
    u.changelog && h("details", {},
      h("summary", {}, "Changelog"),
      h("pre", { class: "changelog" }, u.changelog)),
    h("p", { class: "muted small" },
      h("a", { href: u.html_url, target: "_blank", rel: "noopener" }, t("Repozytorium / release na GitHubie ↗"))),
    h("p", { class: "muted small", style: "margin:0 0 8px" },
      t("Aktualizacja instaluje nowy sha do magazynu i podmienia go w stanie docelowym urządzeń, które miały starą wersję. Czytnik i tak zapyta o osobną zgodę na instalację.")),
    h("button", { class: "primary", disabled: busy, onclick: () => applyGalleryUpdate(u) }, busy ? t("Aktualizuję…") : t("Aktualizuj")),
    msg && h("p", { class: msg.ok ? "ok" : "err" }, msg.text));
}

async function checkGalleryUpdates() {
  S.galUpdatesBusy = true; render();
  try {
    S.galUpdates = await api("POST", "/api/admin/gallery/updates/check");
  } catch (e) {
    S.error = e.message;
  }
  S.galUpdatesBusy = false;
  render();
}

async function applyGalleryUpdate(u) {
  S.galUpdateBusy = u.repo; S.galUpdateMsg[u.repo] = null; render();
  try {
    const out = await api("POST", "/api/admin/gallery/update", { repo: u.repo });
    const devs = out.devices && out.devices.length ? " " + t("Zaktualizowano cel u: %1.", out.devices.join(", ")) : " " + t("Żadne urządzenie nie miało jeszcze przypisanej starej wersji.");
    S.galUpdateMsg[u.repo] = { ok: true, text: t("Zainstalowano %1.", out.plugin.version || out.plugin.sha256.slice(0, 12)) + devs };
  } catch (e) {
    S.galUpdateMsg[u.repo] = { ok: false, text: e.message };
  }
  S.galUpdateBusy = null;
  await checkGalleryUpdates();
  refresh();
}

// A .zip file with a plugin (drop zone in the sheet): uploaded right after the drop or the file
// choice, and the sheet moves to step 2 with this plugin (the uploaded version is approved right away).
async function uploadPlugin(files) {
  files = [...(files || [])];
  const file = files[0];
  if (!file) { S.uploadMsg = { ok: false, text: t("Wybierz plik .zip.") }; return render(); }
  if (!/\.zip$/i.test(file.name)) { S.uploadMsg = { ok: false, text: t("„%1” to nie jest plik .zip.", file.name) }; return render(); }
  S.uploadBusy = true; S.uploadMsg = null; render();
  let out = null;
  try {
    const fd = new FormData();
    fd.append("file", file);
    out = await apiUpload("/api/admin/plugins", fd);
  } catch (e) {
    S.uploadMsg = { ok: false, text: e.message };
  }
  S.uploadBusy = false;
  const sh = S.addSheet;
  if (out && sh) {
    Object.assign(sh, newSheet("magazyn"), { devices: sh.devices, picks: sh.picks, shared: sh.shared, sha: out.plugin.sha256, step: 2 });
    sh.msg = { ok: true, text: t("Wgrano „%1” (%2).", pluginVerName(out.plugin), out.plugin.version || out.plugin.sha256.slice(0, 12)) + (files.length > 1 ? " " + t("Wgrałem tylko pierwszy plik — pozostałe wgraj osobno.") : "") };
  }
  await refresh();
  document.getElementById(out ? "sh-go" : "f-plugin-pick")?.focus();
}
async function removeDevicePlugin(d, dir) {
  if (!await askConfirm(t("Usunąć wtyczkę „%1” z celu urządzenia „%2”?\n\nPrzy najbliższej synchronizacji czytnik poprosi o potwierdzenie odinstalowania.", pluginTitle(dir), d.name), t("Usuń"), true)) return;
  const next = { ...(d.plugins || {}) };
  delete next[dir];
  await saveDevicePlugins(d, next);
}

async function saveDevicePlugins(d, next) {
  S.devPluginBusy = d.id; S.plugMsg = null; render();
  try {
    await api("POST", `/api/admin/devices/${d.id}/plugins`, { plugins: next });
    S.plugMsg = { ok: true, text: t("Zapisane dla „%1”. Czytnik poprosi o potwierdzenie przy najbliższej synchronizacji.", d.name) };
  } catch (e) {
    S.plugMsg = { ok: false, text: e.message };
  }
  S.devPluginBusy = null;
  refresh();
}

// ------------------------------------------------ tab: plugin gallery (TASK-10)
//
// "Dostępna aktualizacja" (update available): since TASK-12 this is data from the server (GET
// /api/admin/gallery/updates - comparing the release/commit sha with the sha
// pinned in source_ref, see gallery.go CheckUpdates), not a heuristic
// on the _meta.lua version number. Until S.galUpdates loads (or for a
// repo not yet checked), an approximation by tag remains - simple
// and cheap, with no extra request to GitHub.

function galleryVersionsFor(repo) {
  const prefix = repo.full_name.toLowerCase() + "@";
  return (S.plugins || []).filter(v => v.source === "galeria" && (v.source_ref || "").toLowerCase().startsWith(prefix));
}

function galleryUpdateAvailable(repo, versions) {
  if (S.galUpdates) {
    const u = (S.galUpdates.updates || []).find(x => x.repo.toLowerCase() === repo.full_name.toLowerCase());
    if (u) return u.update_available;
  }
  if (!repo.latest_release || versions.length === 0) return false;
  const tag = repo.latest_release.replace(/^v/i, "").toLowerCase();
  return !versions.some(v => (v.version || "").replace(/^v/i, "").toLowerCase() === tag);
}

async function refreshGallery() {
  S.galBusy = true; render();
  try { await api("POST", "/api/admin/gallery/refresh"); }
  catch (e) { S.error = e.message; }
  S.galBusy = false;
  refresh();
}

// ------------------------------------------------ "Dodaj wtyczkę" sheet (TASK-33, TASK-54)
//
// A two-step wizard: 1) source (tiles: gallery / own .zip file / already in the panel) and plugin
// choice - several can be selected at once from the gallery - 2) readers, warning and "Dodaj" (add). These are the same
// calls as before (gallery/install, plugins, devices/{id}/plugins, shared-plugins), so PC-004
// is unchanged: assignment is a target state, and the reader confirms installation. Before installing plugins
// from outside koligilo, a full warning about external code stands (one for the whole selection).
// The sheet lives in S.addSheet (survives re-renders; render() restores scroll and focus).
// The gallery selection (sh.picks) survives search, page change and source change; from the store one
// plugin is chosen (sh.sha). Gallery installs go one after another, and assignment is one write per reader with
// ALL the new plugins at once - consecutive writes from the same device state would overwrite the previous ones.

function newSheet(src) {
  return { src, picks: [], sha: null, devices: null, shared: false, busy: false, prog: null, msg: null, step: 1 };
}

function openAddSheet(src, q, devIds) {
  S.addSheet = newSheet(src || "galeria");
  if (devIds) { S.addSheet.devices = new Set(devIds); S.addSheet.forDev = devIds.length === 1 ? devIds[0] : null; }
  if (q != null) { S.galQ = q; S.galPage = 1; }
  render(); // the sheet right away; the gallery (GitHub) loads in the background
  return refresh().then(() => document.getElementById(S.addSheet && S.addSheet.src === "galeria" ? "f-galq" : "sh-close")?.focus());
}

function closeAddSheet() {
  S.addSheet = null;
  render();
  document.getElementById("b-add")?.focus();
}

function sheetSrc(id) {
  const sh = S.addSheet;
  Object.assign(sh, newSheet(id), { devices: sh.devices, picks: sh.picks, shared: sh.shared });
  S.uploadMsg = null;
  return refresh().then(() => document.getElementById(id === "galeria" ? "f-galq" : "sh-src-" + id)?.focus());
}

// readers selected by default: those that already allowed plugins (the rest would wait for consent anyway)
function sheetDevices(sh) {
  if (!sh.devices) sh.devices = new Set(S.state.devices.filter(d => d.plugins_allowed).map(d => d.id));
  return sh.devices;
}

// selected plugins: from the gallery (sh.picks) or one from the store (sh.sha)
function sheetPicked(sh) {
  if (sh.src === "galeria") return sh.picks.map(pk => ({ name: galleryTitle(pk.repo.full_name), pk }));
  if (sh.src === "magazyn" && sh.sha) {
    const v = (S.plugins || []).find(x => x.sha256 === sh.sha);
    return v ? [{ name: pluginVerName(v), v }] : [];
  }
  return [];
}
const sheetStep2 = sh => sh.step === 2 && sheetPicked(sh).length > 0;

function sheetGoStep(n) {
  const sh = S.addSheet;
  sh.step = n; sh.msg = null;
  render();
  document.getElementById(n === 2 ? "sh-go" : "sh-next")?.focus();
}

// Sources (TASK-54): the most common route is the gallery, so the sheet starts with its search field, and the other two sources
// are links under it. In the ".zip" and "z panelu" (from the panel) views one line returns to the gallery and shows the other source.
function sheetSrcLinks(sh) {
  const link = (id, label) => h("button", { type: "button", id: "sh-src-" + id, class: "linkbtn", disabled: sh.busy, onclick: () => sheetSrc(id) }, label);
  const zip = link("zip", t("wgraj plik .zip")), store = link("magazyn", t("wybierz z panelu"));
  return h("p", { class: "muted small shsrcs" },
    sh.src === "galeria" ? [t("Albo:"), " ", zip, " · ", store]
      : [link("galeria", t("← Szukaj w galerii")), " · ", sh.src === "zip" ? store : zip]);
}

function addSheet() {
  const sh = S.addSheet, s2 = sheetStep2(sh);
  return h("div", { class: "sheet-back", onmousedown: ev => { if (ev.target === ev.currentTarget && !sh.busy) closeAddSheet(); } },
    h("div", { class: "sheet addsheet" + (sh.src !== "zip" ? " tall" : ""), role: "dialog", "aria-modal": "true", "aria-labelledby": "sheet-title" },
      h("header", { class: "sheet-head" },
        // opened from a reader row ("Wybierz…", TASK-73): the header says which reader it is for
        h("h2", { id: "sheet-title" }, sheetForName(sh) ? t("Dodaj wtyczkę: %1", sheetForName(sh)) : t("Dodaj wtyczkę")),
        h("button", { type: "button", id: "sh-close", "aria-label": t("Zamknij"), disabled: sh.busy, onclick: closeAddSheet }, "×")),
      h("div", { class: "sheet-body" },
        s2 ? [sheetCards(sh), sheetDevTable(sh)] : sh.src === "galeria" ? sheetGallery(sh) : sh.src === "zip" ? sheetZip(sh) : sheetStore(sh)),
      sheetFoot(sh)));
}

function sheetForName(sh) {
  const d = sh.forDev && S.state.devices.find(x => x.id === sh.forDev);
  // only as long as the reader selection is still that single one (step 2 lets you change it)
  return d && (!sh.devices || (sh.devices.size === 1 && sh.devices.has(d.id))) ? (d.name || d.model) : null;
}

// Gallery result filters (TASK-54): chips with counters computed from the current page's results; they replace the
// "Od autora koligilo" and "Społeczność" section headings. The choice survives search.
const GAL_FILTERS = [["all", t("Wszystkie")], ["author", t("od autora koligilo")], ["panel", t("w panelu")], ["update", t("nowa wersja")]];
function galItems(g) {
  const promo = (g.promoted || []).length > 0 && g.page === 1 ? g.promoted.map(r => ({ r, promoted: true })) : [];
  return [...promo, ...(g.repos || []).map(r => ({ r, promoted: false }))];
}
function galMatch(it, f) {
  if (f === "author") return it.promoted;
  const versions = galleryVersionsFor(it.r);
  if (f === "panel") return versions.length > 0;
  if (f === "update") return galleryUpdateAvailable(it.r, versions);
  return true;
}

function sheetGallery(sh) {
  const g = S.gallery;
  const items = g ? galItems(g) : [];
  const flt = GAL_FILTERS.some(([id]) => id === S.galFilter) ? S.galFilter : "all";
  const shown = items.filter(it => galMatch(it, flt));
  return h("div", {},
    h("form", { class: "row shsearch", onsubmit: ev => { ev.preventDefault(); S.galPage = 1; refresh().then(() => document.getElementById("f-galq")?.focus()); } },
      h("input", { type: "search", id: "f-galq", "aria-label": t("Szukaj wtyczek"), "aria-keyshortcuts": "/", value: S.galQ,
        placeholder: t("szukaj po nazwie lub opisie  ( / )"), style: "flex:1;min-width:180px",
        oninput: ev => { S.galQ = ev.target.value; } }),
      h("span", { class: "dseg", role: "group", "aria-label": t("Sortowanie") },
        [["stars", t("gwiazdki")], ["updated", t("ostatnia aktualizacja")]].map(([id, label]) => h("button", { type: "button", "aria-pressed": String(S.galSort === id),
          onclick: () => { if (S.galSort !== id) { S.galSort = id; S.galPage = 1; refresh(); } } }, label))),
      h("button", { type: "submit" }, t("Szukaj")),
      h("span", { class: "badge warn shcode", tabindex: "0", title: t("Wtyczki spoza koligilo to cudzy kod. Ostrzeżenie pojawi się przed dodaniem. Możesz wybrać kilka wtyczek naraz — wybór zostaje przy szukaniu i zmianie strony.") }, t("⚠ cudzy kod"))),
    sheetSrcLinks(sh),
    !g ? h("p", { class: "loading" }, t("Wczytuję galerię…")) : [
      g.note && h("p", { class: "muted small" }, g.note),
      g.stale && h("p", { class: "muted small" }, t("Dane mogą być nieaktualne (starsze niż 24 h)."), " ",
        h("button", { type: "button", class: "linkbtn", disabled: S.galBusy, onclick: refreshGallery }, S.galBusy ? t("Odświeżam…") : t("Odśwież z GitHuba"))),
      h("div", { class: "fchips shfilters", role: "group", "aria-label": t("Filtr wyników") }, GAL_FILTERS.map(([id, label]) => {
        const n = items.filter(it => galMatch(it, id)).length;
        if (!n && id !== "all" && flt !== id) return null; // an empty filter gives nothing
        return h("button", { type: "button", "aria-pressed": String(flt === id), onclick: () => { S.galFilter = id; render(); } }, `${label} (${n})`);
      })),
      shown.length === 0
        ? h("p", { class: "muted" }, items.length > 0 ? t("Nic nie pasuje do tego filtra.") : t("Nic nie znaleziono."))
        : h("div", { class: "shlist" }, shown.map(it => sheetRepoRow(it.r, it.promoted))),
      h("div", { class: "row", style: "margin-top:10px" },
        h("span", { class: "muted small" }, t("Repozytoria: %1, strona %2", g.total, g.page) + (g.updated_at && !g.updated_at.startsWith("0001") ? " · " + t("odświeżono %1", ago(g.updated_at)) : "")),
        S.galPage > 1 && h("button", { type: "button", onclick: () => { S.galPage--; refresh(); } }, t("← Wstecz")),
        g.total > g.page * 30 && h("button", { type: "button", onclick: () => { S.galPage++; refresh(); } }, t("Więcej wyników →")))]);
}

// One line per plugin (~34 px): star, name, badges, description with an ellipsis, ★ N, ↗ and "Wybierz" (choose). The repository, update
// and release are in the row's tooltip, the full description in the description tooltip.
function sheetRepoRow(repo, promoted) {
  const sh = S.addSheet, on = sh.picks.some(p => p.repo.full_name === repo.full_name);
  const versions = galleryVersionsFor(repo), update = galleryUpdateAvailable(repo, versions);
  const id = "sh-r-" + repo.full_name.replace(/\W/g, "_");
  const tip = t("%1 · ★ %2 · aktualizacja %3", repo.full_name, repo.stars, ago(repo.pushed_at)) + (repo.latest_release ? ` · release ${repo.latest_release}` : "");
  return h("div", { class: "shrow cmp" + (on ? " on" : ""), title: tip },
    favStar("gh:" + repo.full_name),
    h("b", { class: "shname" }, galleryTitle(repo.full_name)),
    promoted && h("span", { class: "badge soft", title: t("od autora koligilo") }, t("autor")),
    versions.length > 0 && h("span", { class: "badge" }, t("w panelu")),
    update && h("span", { class: "badge warn" }, t("nowa wersja")),
    h("span", { class: "small shdesc1", title: repo.description || "" }, repo.description || h("span", { class: "muted" }, t("(brak opisu)"))),
    h("span", { class: "small shstars", "aria-label": t("%1 gwiazdek", repo.stars) }, "★ " + repo.stars),
    h("a", { href: repo.html_url || `https://github.com/${repo.full_name}`, target: "_blank", rel: "noopener", class: "shgh",
      title: repo.full_name, "aria-label": t("Repozytorium %1 na GitHubie", repo.full_name) }, "↗"),
    h("button", { type: "button", id, class: on ? "primary" : "", "aria-pressed": String(on), disabled: sh.busy,
      onclick: () => sheetTogglePick(repo, promoted) }, on ? t("✓ Wybrano") : t("Wybierz")));
}

function sheetTogglePick(repo, promoted) {
  const sh = S.addSheet, i = sh.picks.findIndex(p => p.repo.full_name === repo.full_name);
  if (i >= 0) sh.picks.splice(i, 1);
  else sh.picks.push({ repo, promoted, path: "", candidates: null, err: null });
  sh.msg = null;
  render();
}

// Own .zip file (TASK-54): a drop bar in one line (button, limits) and a sentence that a plugin is code with full
// privileges. The file is still uploaded right after choosing and moves on to the reader choice.
function sheetZip(sh) {
  const over = (ev, on) => { ev.preventDefault(); ev.currentTarget.classList.toggle("over", on); };
  return h("div", {},
    sheetSrcLinks(sh),
    h("div", { class: "fdrop", id: "f-plugin-drop", role: "group", "aria-label": t("Własny plik .zip"),
      ondragover: ev => over(ev, true), ondragleave: ev => over(ev, false),
      ondrop: ev => { over(ev, false); uploadPlugin(ev.dataTransfer.files); } },
      h("b", {}, S.uploadBusy ? t("Wgrywam…") : t("Przeciągnij plik .zip tutaj")),
      h("button", { type: "button", id: "f-plugin-pick", class: "primary", disabled: S.uploadBusy, onclick: () => document.getElementById("f-plugin-zip").click() }, t("Wybierz plik…")),
      h("input", { type: "file", id: "f-plugin-zip", accept: ".zip", hidden: true, "aria-label": t("Plik .zip wtyczki"),
        onchange: ev => uploadPlugin(ev.target.files) }),
      h("span", { class: "muted small fdrop-l" }, t("Jeden katalog *.koplugin w pliku .zip, do 20 MB. Wgra się od razu, potem wybierzesz czytniki."))),
    h("p", { class: "plugin-warn shzipwarn", role: "note" }, h("b", {}, t("⚠ Wtyczka to kod z pełnymi uprawnieniami.") + " "),
      t("Na czytniku ma dostęp do plików, sieci i ustawień. Wgrywaj tylko pliki od ludzi, którym ufasz — czytnik i tak zapyta o zgodę przed instalacją.")),
    S.uploadMsg && h("p", { class: S.uploadMsg.ok ? "ok" : "err", role: "status" }, S.uploadMsg.text));
}

// plugins the panel already has and can assign (accepted versions only)
const SRC_LABEL = { upload: t("wgrany plik .zip"), galeria: t("z galerii"), "urządzenie": t("z czytnika") };
// The "Źródło" (source) column in plugin details: in Polish it is still the raw protocol value (plugins.go: Src*),
// but through t(), so it does not stay Polish in the English panel. Values in the data unchanged.
const PLUG_SRC = { upload: t("upload"), galeria: t("galeria"), "urządzenie": t("urządzenie") };
function sheetStoreDirs() {
  const by = new Map();
  for (const v of (S.plugins || []).filter(x => x.approved)) {
    if (!by.has(v.dir)) by.set(v.dir, []);
    by.get(v.dir).push(v);
  }
  for (const vs of by.values()) vs.sort((a, b) => String(b.added).localeCompare(String(a.added)));
  return [...by].sort((a, b) => pluginTitle(a[0]).localeCompare(pluginTitle(b[0]), "pl"));
}

// "Już w panelu" (already in the panel) as a table (TASK-54): plugin, version (many versions = one column with numbers), source, on how many readers
// it is set as the target ("3 z 4") and the choice. Version details are in the Plugins screen's drawer.
function sheetStore(sh) {
  const dirs = sheetStoreDirs(), devs = S.state.devices;
  if (!S.plugins) return h("p", { class: "loading" }, t("Wczytuję wtyczki z panelu…"));
  if (dirs.length === 0) return h("div", {}, sheetSrcLinks(sh), h("p", { class: "muted" }, t("Panel nie ma jeszcze żadnych wtyczek — dodaj wtyczkę z galerii albo wgraj plik .zip.")));
  const ver = v => v.version || v.sha256.slice(0, 12);
  return h("div", {},
    sheetSrcLinks(sh),
    h("div", { class: "shstore-wrap" }, labelCells(h("table", { class: "shstore" },
      h("thead", {}, h("tr", {}, h("th", {}, t("Wtyczka")), h("th", {}, t("Wersja")), h("th", {}, t("Źródło")), h("th", {}, t("Na czytnikach")),
        h("th", {}, h("span", { class: "sr" }, t("Wybór"))))),
      h("tbody", {}, dirs.map(([dir, vs]) => {
        const cur = vs.find(v => v.sha256 === sh.sha), on = !!cur, id = "sh-s-" + dir.replace(/\W/g, "_");
        const have = devs.filter(d => (d.plugins || {})[dir]).length;
        return h("tr", { class: on ? "on" : "" },
          h("td", { class: "fn" }, h("b", {}, pluginLabel(dir))),
          h("td", { title: vs.map(v => `${ver(v)} · ${SRC_LABEL[v.source] || v.source}${v.source_ref ? " · " + v.source_ref : ""}`).join("\n") },
            on && vs.length > 1
              ? h("select", { "aria-label": t("Wersja"), onchange: ev => { sh.sha = ev.target.value; render(); } },
                vs.map(v => h("option", { value: v.sha256, selected: v.sha256 === sh.sha || undefined }, `${ver(v)} · ${SRC_LABEL[v.source] || v.source}`)))
              : vs.slice(0, 2).map(ver).join(" · ") + (vs.length > 2 ? " …" : "")),
          h("td", {}, SRC_LABEL[(cur || vs[0]).source] || (cur || vs[0]).source),
          h("td", {}, devs.length ? t("%1 z %2", have, devs.length) : "—"),
          h("td", { class: "acta", "data-label": "" }, h("button", { type: "button", id, class: on ? "primary" : "", "aria-pressed": String(on), disabled: sh.busy,
            onclick: () => { sh.sha = on ? null : vs[0].sha256; sh.msg = null; render(); } }, on ? t("✓ Wybrano") : t("Wybierz"))));
      }))))));
}

// step 2, left part: cards of selected plugins (from the gallery: with "×" and, when the repository has several *.koplugin directories, a directory choice)
function sheetCards(sh) {
  if (sh.src !== "galeria") {
    const x = sheetPicked(sh)[0], v = x.v;
    return h("div", {}, h("div", { class: "shcard" }, h("b", {}, x.name),
      h("div", { class: "muted small" }, `${v.version || v.sha256.slice(0, 12)} · ${SRC_LABEL[v.source] || v.source}`)));
  }
  return h("div", {}, sh.picks.map(pk => {
    const r = pk.repo, name = galleryTitle(r.full_name);
    return h("div", { class: "shcard" + (pk.err ? " bad" : "") },
      h("div", { class: "row", style: "flex-wrap:nowrap;align-items:flex-start" },
        h("div", { class: "grow" },
          h("div", {}, h("b", {}, name), pk.promoted && h("span", { class: "badge soft" }, t("od autora koligilo"))),
          h("div", { class: "muted small" }, `${r.full_name} · ★ ${r.stars}` + (r.latest_release ? ` · release ${r.latest_release}` : "")),
          h("div", { class: "small shdesc" }, r.description || h("span", { class: "muted" }, t("(brak opisu)")))),
        h("button", { type: "button", class: "shx", "aria-label": t("Usuń „%1” z wyboru", name), disabled: sh.busy,
          onclick: () => sheetTogglePick(r, pk.promoted) }, "×")),
      pk.candidates && h("label", { class: "field" },
        h("span", {}, t("Wiele katalogów *.koplugin w repozytorium — wybierz jeden:")),
        h("select", { disabled: sh.busy, onchange: ev => { pk.path = ev.target.value; } },
          pk.candidates.map(c => h("option", { value: c === "." ? "" : c, selected: (pk.path === (c === "." ? "" : c)) || undefined }, c)))),
      pk.needsDir && h("label", { class: "field" },
        h("span", {}, t("Nazwa katalogu wtyczki (bez .koplugin):")),
        h("input", { type: "text", value: pk.dir || "", maxlength: 62, spellcheck: "false", autocapitalize: "off", disabled: sh.busy,
          placeholder: pk.dirHint || "", "aria-label": t("Nazwa katalogu wtyczki"),
          oninput: ev => { pk.dir = ev.target.value; } }),
        h("span", { class: "muted small" }, t("Repozytorium nie mówi, jak ma się nazywać katalog. Wpisz nazwę z instrukcji autora (zwykle tak się nazywa plik .koplugin w jego wydaniu)."))),
      pk.err && h("p", { class: "err small", role: "alert", style: "margin:6px 0 0" }, pk.err));
  }));
}

function sheetBtnLabel(sh, nPlug, nDev) {
  const w = nPlug > 1 ? `${nPlug} ${tp(nPlug, "wtyczkę", "wtyczki", "wtyczek")}` : "";
  if (sh.shared) return w ? t("Dodaj %1 dla wszystkich", w) : t("Dodaj dla wszystkich");
  if (nDev > 0) return w ? t("Dodaj %1 na %2 %3", w, nDev, tp(nDev, "czytnik", "czytniki", "czytników")) : t("Dodaj na %1 %2", nDev, tp(nDev, "czytnik", "czytniki", "czytników"));
  return w ? t("Dodaj %1 do panelu", w) : t("Dodaj do panelu");
}

// Step 2 (TASK-54): readers as a table - checkbox, consent, plugins the reader already has as a target, and a remark. A reader without consent
// can also be selected (it is a target state), but installation is approved only by the reader (PC-004). "Wspólna" is the last row.
function sheetDevTable(sh) {
  const devs = S.state.devices, chosen = sheetDevices(sh);
  if (devs.length === 0) return h("p", { class: "muted small", style: "margin:8px 0 0" }, t("Brak połączonych czytników — wtyczka trafi tylko do panelu."));
  const toggle = id => { if (chosen.has(id)) chosen.delete(id); else chosen.add(id); render(); document.getElementById("sh-d-" + id)?.focus(); };
  const dirs = sh.src === "galeria" ? [] : sheetPicked(sh).map(x => x.v.dir);
  return h("div", { class: "shdev-wrap" },
    h("h3", { class: "shhead" }, t("Dla których czytników")),
    labelCells(h("table", { class: "shdev", "aria-label": t("Dla których czytników") },
      h("thead", {}, h("tr", {}, h("th", {}, h("span", { class: "sr" }, t("Wybór"))), h("th", {}, t("Czytnik")), h("th", {}, t("Zgoda")), h("th", {}, t("Już ma")), h("th", {}, t("Uwaga")))),
      h("tbody", {},
        devs.map(d => {
          const on = sh.shared || chosen.has(d.id), has = Object.keys(d.plugins || {}).map(pluginTitle);
          const note = !d.plugins_allowed ? t("trafi tam, gdy czytnik pozwoli")
            : dirs.some(dir => (d.plugins || {})[dir]) ? t("ma już tę wtyczkę — dostanie wybraną wersję") : "";
          return h("tr", { class: on ? "on" : "" },
            h("td", { class: "ctr", "data-label": "" }, h("input", { type: "checkbox", id: "sh-d-" + d.id, checked: on, disabled: sh.busy || sh.shared,
              "aria-label": t("Dodaj na: %1", d.name), onchange: () => toggle(d.id) })),
            h("td", { class: "fn" }, h("b", {}, d.name)),
            h("td", {}, d.plugins_allowed
              ? h("span", { class: "fmark on", title: CONSENT_SHORT }, "●", h("span", { class: "sr" }, t("zgoda")))
              : h("span", { class: "fmark off", title: CONSENT_SHORT + ". " + PLUG_STATE.consent.hint }, "○", h("span", { class: "sr" }, t("brak zgody")))),
            h("td", { class: "shhas", title: has.join(", ") }, has.length ? `${has.length}: ${has.join(", ")}` : "—"),
            h("td", { class: "small" + (d.plugins_allowed ? "" : " muted") }, note));
        }),
        h("tr", { class: sh.shared ? "on" : "" },
          h("td", { class: "ctr", "data-label": "" }, h("input", { type: "checkbox", id: "sh-shared", checked: sh.shared, disabled: sh.busy,
            "aria-label": t("★ wspólna"), onchange: ev => { sh.shared = ev.target.checked; render(); document.getElementById("sh-shared")?.focus(); } })),
          h("td", { class: "fn" }, h("b", {}, t("★ wspólna"))),
          h("td", {}),
          h("td", { class: "small muted", colspan: "2", "data-label": "" }, t("Dla wszystkich czytników, także przyszłych")))))));
}

function sheetWarn(sh) {
  const comm = sh.src === "galeria" ? sh.picks.filter(p => !p.promoted) : [];
  if (comm.length === 0) return null;
  const one = comm.length === 1;
  return h("div", { class: "plugin-warn", role: "note", style: "padding:10px 12px;border-radius:8px" },
    h("b", {}, (one ? t("⚠ To cudzy kod.") : t("⚠ To cudzy kod (%1 z wybranych wtyczek: %2).", comm.length, comm.map(p => galleryTitle(p.repo.full_name)).join(", "))) + " "),
    one
      ? t("Napisał go ktoś spoza koligilo i KOReadera. Na czytniku ma pełny dostęp do plików, sieci i ustawień. Zajrzyj do repozytorium, zanim klikniesz „Dodaj”. Czytnik i tak zapyta o zgodę przed instalacją.")
      : t("Napisali go ludzie spoza koligilo i KOReadera. Na czytniku mają pełny dostęp do plików, sieci i ustawień. Zajrzyj do repozytoriów, zanim klikniesz „Dodaj”. Czytnik i tak zapyta o zgodę przed instalacją."));
}

// A sentence about foreign code in the step 1 footer (TASK-54): the warning stays visible at the choice, the full one is in step 2.
const sheetCodeLine = () => h("p", { class: "small shcodeline" }, h("b", {}, t("⚠ Wtyczki spoza koligilo to cudzy kod.") + " "), t("Pełne ostrzeżenie zobaczysz przed dodaniem."));

function sheetFoot(sh) {
  if (sh.src === "zip") return null;
  const picked = sheetPicked(sh), n = picked.length;
  const msg = sh.msg && h("p", { class: sh.msg.ok ? "ok" : "err", role: "status" }, sh.msg.text);
  const code = sh.src === "galeria" && !sheetStep2(sh) && sheetCodeLine();
  if (n === 0) return h("footer", { class: "sheet-foot" }, code,
    h("p", { class: "muted small" }, sh.src === "galeria" ? t("Kliknij „Wybierz” przy jednej lub kilku wtyczkach.") : t("Kliknij „Wybierz” przy wtyczce.")), msg);
  if (!sheetStep2(sh)) return h("footer", { class: "sheet-foot" }, code,
    h("div", { class: "row shpick" },
      // selected plugins as chips with "×": undoing the choice without going back to the row in the list
      h("span", { class: "shchips grow", role: "group", "aria-label": t("Wybrane wtyczki") }, picked.map(x => h("span", { class: "fchip" },
        h("span", { class: "fchip-s" }, x.name),
        h("button", { type: "button", class: "fchip-x", "aria-label": t("Usuń „%1” z wyboru", x.name), disabled: sh.busy,
          onclick: () => { if (x.pk) sheetTogglePick(x.pk.repo, x.pk.promoted); else { sh.sha = null; sh.msg = null; render(); } } }, "×")))),
      h("button", { type: "button", id: "sh-next", class: "primary", onclick: () => sheetGoStep(2) }, t("Dalej (%1)", n)),
      h("button", { type: "button", disabled: sh.busy, onclick: closeAddSheet }, t("Anuluj"))),
    msg);
  const nDev = S.state.devices.filter(d => sheetDevices(sh).has(d.id)).length;
  return h("footer", { class: "sheet-foot" },
    sheetWarn(sh),
    h("div", { class: "row" },
      h("button", { type: "button", disabled: sh.busy, onclick: () => sheetGoStep(1) }, t("← Wstecz")),
      h("button", { type: "button", id: "sh-go", class: "primary", disabled: sh.busy || (sh.src !== "galeria" && nDev === 0 && !sh.shared), onclick: sheetSubmit },
        sh.busy ? (sh.prog || t("Pracuję…")) : sheetBtnLabel(sh, sh.src === "galeria" ? n : 1, nDev)),
      h("button", { type: "button", disabled: sh.busy, onclick: closeAddSheet }, t("Anuluj"))),
    msg);
}

// Message after adding (at the bottom of the page, disappears on its own) and a brief highlight of the new matrix rows.
let plugToastTimer = null, plugFlashTimer = null;
function plugToast(text) {
  S.plugToast = text;
  clearTimeout(plugToastTimer);
  plugToastTimer = setTimeout(() => { S.plugToast = null; render(); }, 12000);
}
function plugFlash(dirs) {
  S.plugFlash = new Set(dirs);
  clearTimeout(plugFlashTimer);
  plugFlashTimer = setTimeout(() => { S.plugFlash = null; render(); }, 5000);
}
function plugToastBox() {
  return h("div", { class: "toast", role: "status" },
    h("span", { class: "grow" }, S.plugToast),
    h("button", { type: "button", "aria-label": t("Zamknij komunikat"), onclick: () => { S.plugToast = null; render(); } }, "×"));
}

async function sheetSubmit() {
  const sh = S.addSheet;
  sh.busy = true; sh.msg = null; sh.prog = null; render();
  const added = [], failed = []; // added: {pk?, plugin}; failed: pk with an error
  if (sh.src === "galeria") {
    const todo = [...sh.picks];
    for (const [i, pk] of todo.entries()) {
      pk.err = null;
      if (todo.length > 1) { sh.prog = t("Pobieram %1 z %2…", i + 1, todo.length); render(); }
      const body = { repo: pk.repo.full_name };
      if (pk.repo.latest_release) body.ref = pk.repo.latest_release;
      if (pk.path) body.path = pk.path;
      if (pk.needsDir && pk.dir && pk.dir.trim()) body.dir = pk.dir.trim();
      try {
        const res = await apiRaw("POST", "/api/admin/gallery/install", body);
        if (res.ok) { added.push({ pk, plugin: res.data.plugin }); continue; }
        if (res.status === 400 && res.data && res.data.candidates) {
          pk.candidates = res.data.candidates;
          if (!pk.path) pk.path = pk.candidates[0] === "." ? "" : pk.candidates[0];
        }
        if (res.status === 400 && res.data && res.data.needs_dir) {
          // the server asks for the directory name: a field on the card, a hint from the repo name entered only as a placeholder
          const first = !pk.needsDir;
          pk.needsDir = true;
          pk.dirHint = res.data.suggested_dir || "";
          if (first) pk.dir = pk.dirHint; // the first time the hint is a value to correct, it does not guess silently
        }
        pk.err = (res.data && res.data.error) || `HTTP ${res.status}`;
      } catch (e) { pk.err = e.message; }
      failed.push(pk);
    }
  } else {
    const v = (S.plugins || []).find(x => x.sha256 === sh.sha);
    if (v) added.push({ plugin: v });
  }
  // one assignment per reader with all the new plugins at once
  const names = [], errs = [];
  const add = Object.fromEntries(added.map(x => [x.plugin.dir, x.plugin.sha256]));
  if (added.length && sh.shared) {
    const r = await apiRaw("POST", "/api/admin/shared-plugins", { plugins: { ...(S.state.shared_plugins || {}), ...add } });
    if (r.ok) names.push(...((r.data && r.data.changed) || [])); else errs.push(t("wtyczki wspólne: %1", (r.data && r.data.error) || r.status));
  } else if (added.length) {
    for (const devId of sheetDevices(sh)) {
      const d = S.state.devices.find(x => x.id === devId);
      if (!d) continue;
      const r = await apiRaw("POST", `/api/admin/devices/${devId}/plugins`, { plugins: { ...(d.plugins || {}), ...add } });
      if (r.ok) names.push(d.name); else errs.push(`${d.name}: ${(r.data && r.data.error) || r.status}`);
    }
  }
  sh.busy = false; sh.prog = null;
  const one = added.length === 1 ? added[0].plugin : null;
  const what = one ? t("„%1” (%2)", pluginVerName(one), one.version || one.sha256.slice(0, 12))
    : `${added.length} ${tp(added.length, "wtyczkę", "wtyczki", "wtyczek")}: ${added.map(x => pluginVerName(x.plugin)).join(", ")}`;
  if (sh.src === "galeria") { const ok = new Set(added.map(x => x.pk)); sh.picks = sh.picks.filter(p => !ok.has(p)); }
  if (failed.length || errs.length) {
    const parts = [];
    if (added.length) parts.push(errs.length ? t("Dodano %1, ale nie udało się przypisać do: %2.", what, errs.join("; "))
      : names.length ? t("Dodano %1 i przypisano do: %2.", what, names.join(", ")) : t("Dodano %1 do panelu.", what));
    if (failed.length) parts.push(t("Nie udało się dodać: %1 — szczegóły na kartach powyżej.", failed.map(pk => galleryTitle(pk.repo.full_name)).join(", ")));
    sh.msg = { ok: false, text: parts.join(" ") };
    render();
    refresh();
    return;
  }
  S.addSheet = null;
  S.plugSel = null;
  S.plugMsg = null;
  plugFlash(added.map(x => x.plugin.dir));
  plugToast(names.length
    ? (sh.shared ? t("Dodano %1 jako wspólne i przypisano do: %2.", what, names.join(", ")) : t("Dodano %1 i przypisano do: %2.", what, names.join(", "))) + " " + SYNC_HINT
    : sh.shared ? t("Dodano %1 jako wspólne — wszystkie czytniki już je mają.", what)
    : added.length > 1 ? t("Dodano %1 do panelu. Przypisz je czytnikom w tabeli (znak ＋).", what)
    : t("Dodano %1 do panelu. Przypisz ją czytnikom w tabeli (znak ＋).", what));
  await refresh();
  document.querySelector("tr.flash")?.scrollIntoView({ block: "center" }); // the middle, so that the message at the bottom does not cover the row
  document.getElementById("b-add")?.focus();
}

// ---------------------------------------------------------------- start

// ------------------------------------------------ tab: fonts (TASK-36, PC-018)
//
// TTF/OTF files go to readers that enabled "Synchronizuj czcionki" (sync fonts) in the koligilo menu.
// A font is data, not code, so there is no confirmation of every change on the reader - consent is
// single and only there (the panel cannot enable it). Font choice in a book is a separate group
// "Wybór czcionek" in "Co synchronizować"; this tab delivers just the files.

function fmtSize(n) {
  if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1).replace(".", I18n.lang() === "en" ? "." : ",") + " MB";
  return Math.max(1, Math.round(n / 1024)) + " KB";
}
const FONT_SRC = { upload: t("wgrana z panelu"), "urządzenie": t("z czytnika"), "katalog": t("z katalogu polecanych") };
const FONT_SCRIPTS = [["all", t("Wszystkie")], ["lat", t("Łacina")], ["cyr", t("Cyrylica")], ["grc", t("Greka")], ["ara", t("Arabski")], ["ipa", "IPA"], ["acc", t("Dostępność")]];

// TASK-38: the "Czcionki" tab in three inner views (Biblioteka · Katalog · Czytniki), with a "czeka na akceptację"
// (awaiting approval) banner above them. Order and variants approved in the selector (wybor/czcionki-panel).

// File family: from the server (f.family), and without it guessed from the name ("Literata-Bold.ttf" -> "Literata").
function fontFamily(f) {
  if (f.family) return f.family;
  if (f.source === "katalog" && f.source_ref) return f.source_ref; // the catalog stores the family name here
  const stem = f.file.replace(/\.[^.]+$/, "");
  return (stem.split("-")[0].replace(/_/g, " ").trim()) || stem;
}
function fontGroups(fonts) {
  const m = new Map();
  for (const f of fonts) {
    const n = fontFamily(f);
    if (!m.has(n)) m.set(n, { name: n, files: [] });
    m.get(n).files.push(f);
  }
  return [...m.values()].map(g => {
    g.files.sort((a, b) => a.file.localeCompare(b.file));
    g.size = g.files.reduce((n, f) => n + f.size, 0);
    g.pending = g.files.filter(f => !f.approved);
    g.active = g.files.filter(f => f.active);
    const f0 = g.files[0];
    g.src = (FONT_SRC[f0.source] || f0.source) + (f0.source === "urządzenie" && f0.source_ref ? " · " + f0.source_ref.replace(/ \(.*\)$/, "") : "");
    return g;
  }).sort((a, b) => a.name.localeCompare(b.name, "pl"));
}

async function uploadFonts(files) {
  files = [...(files || [])];
  if (!files.length) { S.fontMsg = { ok: false, text: t("Wybierz plik czcionki (.ttf, .otf, .ttc, .otc).") }; return render(); }
  S.fontBusy = true; S.fontMsg = null; render();
  const done = [], bad = [];
  for (const f of files) {
    try {
      const fd = new FormData();
      fd.append("file", f);
      await apiUpload("/api/admin/fonts", fd);
      done.push(f.name);
    } catch (e) { bad.push(`${f.name}: ${e.message}`); }
  }
  S.fontBusy = false;
  S.fontMsg = bad.length
    ? { ok: false, text: (done.length ? t("Wgrano %1.", done.length) + " " : "") + t("Nie udało się: %1", bad.join("; ")) }
    : { ok: true, text: t("Wgrano: %1. Trafią na czytniki przy ich następnej synchronizacji.", done.join(", ")) };
  await refresh();
}

// Recommended catalog (TASK-37): the server itself downloads files from pinned addresses and checks their sums.
async function addCatalogFamilies(fams) {
  S.fontCatBusy = fams.map(f => f.id); S.fontMsg = null; render();
  let added = 0;
  const bad = [];
  for (const f of fams) {
    try { added += (await api("POST", `/api/admin/font-catalog/${f.id}`)).added; }
    catch (e) { bad.push(`${f.name}: ${e.message}`); }
  }
  S.fontCatBusy = null;
  const names = fams.map(f => f.name).join(", ");
  S.fontMsg = bad.length
    ? { ok: false, text: t("Nie udało się pobrać: %1", bad.join("; ")) }
    : { ok: true, text: t("Dodano: %1 (%2 %3). Trafią na czytniki przy ich następnej synchronizacji.", names, added, tp(added, "plik", "pliki", "plików")) };
  await refresh();
}

async function approveFonts(list) {
  const bad = [];
  for (const f of list) {
    try { await api("POST", `/api/admin/fonts/${f.sha256}/approve`); } catch (e) { bad.push(`${f.file}: ${e.message}`); }
  }
  S.fontMsg = bad.length ? { ok: false, text: t("Nie udało się zaakceptować: %1", bad.join("; ")) }
    : { ok: true, text: list.length === 1 ? t("Zaakceptowano „%1”.", list[0].file) : t("Zaakceptowano %1 %2.", list.length, tp(list.length, "plik", "pliki", "plików")) };
  return refresh();
}

async function deleteFonts(list, what) {
  const n = list.length;
  if (!await askConfirm(n === 1
    ? t("Usunąć czcionkę „%1” z panelu?\n\nCzytniki, które ją mają, usuną ten plik przy najbliższej synchronizacji (czcionek dodanych ręcznie to nie dotyczy).", list[0].file)
    : t("Usunąć „%1” (%2 %3) z panelu?\n\nCzytniki, które je mają, usuną te pliki przy najbliższej synchronizacji (czcionek dodanych ręcznie to nie dotyczy).", what, n, tp(n, "plik", "pliki", "plików")), t("Usuń"), true)) return;
  const bad = [];
  for (const f of list) {
    try { await api("DELETE", `/api/admin/fonts/${f.sha256}`); } catch (e) { bad.push(`${f.file}: ${e.message}`); }
  }
  S.fontMsg = bad.length ? { ok: false, text: t("Nie udało się usunąć: %1", bad.join("; ")) }
    : { ok: true, text: n === 1 ? t("Usunięto „%1”.", list[0].file) : t("Usunięto „%1” (%2 %3).", what, n, tp(n, "plik", "pliki", "plików")) };
  return refresh();
}

function fontBanner(pending) {
  if (!pending.length) return null;
  const n = pending.length, first = pending[0];
  const who = (first.source_ref || tp(1, "czytnik", "czytniki", "czytników")).replace(/ \(.*\)$/, "");
  const text = n === 1 ? t("1 czcionka od czytnika czeka na akceptację: %1 (%2)", first.file, who)
    : t("%1 %2 od czytników czeka na akceptację: %3 i %4 %5", n, tp(n, "czcionka", "czcionki", "czcionek"), first.file, n - 1, tp(n - 1, "inna", "inne", "innych"));
  return h("div", { class: "font-banner", role: "status" },
    h("span", { class: "grow" }, h("b", {}, text)),
    h("button", { type: "button", id: "b-font-approve", onclick: () => approveFonts(pending) }, n === 1 ? t("Zaakceptuj") : t("Zaakceptuj wszystkie")),
    h("button", { type: "button", class: "ghost", onclick: () => deleteFonts(pending, t("czcionki od czytników")) }, t("Usuń")));
}

// One state sentence under the title: how many files, who is waiting, what needs attention.
function fontSentence(fonts) {
  const active = fonts.filter(f => f.active), pending = fonts.filter(f => !f.approved);
  const devs = S.state.devices || [];
  const reported = d => d.font_report_at && !d.font_report_at.startsWith("0001");
  const p = [];
  const fams = new Set(fonts.filter(f => f.approved).map(fontFamily)).size;
  p.push(active.length ? t("%1 %2 z %3 %4", active.length, tp(active.length, "plik", "pliki", "plików"), fams, tp(fams, "rodziny", "rodzin", "rodzin")) : t("brak czcionek w panelu"));
  const wait = devs.filter(d => d.fonts_allowed && active.length && !reported(d)).length;
  if (wait) p.push(t("%1 %2 na pierwszą synchronizację", wait, tp(wait, "czytnik czeka", "czytniki czekają", "czytników czeka")));
  const noc = devs.filter(d => !d.fonts_allowed).length;
  if (noc) p.push(t("brak zgody: %1", `${noc} ${tp(noc, "czytnik", "czytniki", "czytników")}`));
  if (pending.length) p.push(t("%1 %2 na akceptację", pending.length, tp(pending.length, "czcionka czeka", "czcionki czekają", "czcionek czeka")));
  return p.join(" · ");
}

const FONT_VIEWS = [["lib", t("Biblioteka")], ["cat", t("Katalog")], ["dev", t("Czytniki")]];
function showFontView(id) { S.fontView = id; render(); document.getElementById("fonttab-" + id)?.focus(); }
// Sub-navigation inside a view (TASK-69: one component instead of buttons and indexes in various styles).
// list: [[id, label, counter?]], go(id): switches; arrows, Home and End as in the tab bar.
function subTabs(list, cur, { label, idp, panel, go }) {
  return h("div", { class: "tabs", role: "tablist", "aria-label": label },
    list.map(([id, text, n], i) => h("button", {
      type: "button", role: "tab", id: idp + id, "aria-selected": String(cur === id),
      "aria-controls": panel, tabindex: cur === id ? "0" : "-1", class: "tab" + (cur === id ? " selected" : ""),
      onclick: () => go(id),
      onkeydown: ev => {
        const d = { ArrowRight: 1, ArrowLeft: -1 }[ev.key], home = ev.key === "Home", end = ev.key === "End";
        if (d == null && !home && !end) return;
        ev.preventDefault();
        go(list[home ? 0 : end ? list.length - 1 : (i + d + list.length) % list.length][0]);
      },
    }, text, n != null && ` (${n})`)));
}
function fontTablist(cur, counts) {
  return subTabs(FONT_VIEWS.map(([id, label]) => [id, label, counts[id]]), cur, { label: t("Czcionki"), idp: "fonttab-", panel: "fontpanel", go: showFontView });
}

// A thin drop bar in one line (TASK-38): dashed frame, label, "Wybierz pliki…" (choose files), limits. The zone still accepts
// dropped files. The file input has id f-font-files, because the "Dodaj czcionki" button in the view header clicks it too.
function fontDropzone() {
  const over = (ev, on) => { ev.preventDefault(); ev.currentTarget.classList.toggle("over", on); };
  return h("div", { class: "fdrop", id: "f-drop", role: "group", "aria-label": t("Wgraj czcionkę"),
    ondragover: ev => over(ev, true), ondragleave: ev => over(ev, false),
    ondrop: ev => { over(ev, false); uploadFonts(ev.dataTransfer.files); } },
    h("b", {}, S.fontBusy ? t("Wgrywam…") : t("Przeciągnij tu pliki czcionek")),
    h("button", { type: "button", disabled: S.fontBusy, onclick: () => document.getElementById("f-font-files").click() }, t("Wybierz pliki…")),
    h("input", { type: "file", id: "f-font-files", accept: ".ttf,.otf,.ttc,.otc", multiple: true, hidden: true, "aria-label": t("Pliki czcionek"),
      onchange: ev => uploadFonts(ev.target.files) }),
    h("span", { class: "muted small fdrop-l" }, t("TTF, OTF, TTC, OTC, do 40 MB każdy. Nowy plik o tej samej nazwie zastępuje poprzedni."), " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => showHow("fonts") }, t("Jak to działa ›"))));
}

// Typeface sample (TASK-38): the bytes come from GET /api/admin/fonts/{sha}/file through
// fetch with the panel header (the admin token must not end up in <link>/@font-face),
// and the browser gets them as a FontFace from a buffer. We load only one file per
// family (the base style), once per sha.
const FONT_SAMPLE = "Zażółć gęślą jaźń · Pchnąć w tę łódź jeża · 0123456789";
const fontFaces = new Map(); // sha -> family name | Promise | null (did not work out)
function sampleFile(g) {
  const plain = f => !/bold|italic|oblique|black|light|thin|medium|semibold|heavy/i.test(f.file);
  return g.files.find(f => /regular|roman|book/i.test(f.file) && plain(f)) || g.files.find(plain) || g.files[0];
}
function loadFontFace(f) {
  if (fontFaces.has(f.sha256)) return Promise.resolve(fontFaces.get(f.sha256));
  const headers = { [HDR]: "1", ...LANGH() };
  if (S.mode === "serve") headers.Authorization = "Bearer " + adminToken();
  const name = "kg-" + f.sha256.slice(0, 12);
  const p = fetch(`/api/admin/fonts/${f.sha256}/file`, { headers })
    .then(r => { if (!r.ok) throw new Error("HTTP " + r.status); return r.arrayBuffer(); })
    .then(buf => new FontFace(name, buf).load())
    .then(face => { document.fonts.add(face); fontFaces.set(f.sha256, name); return name; })
    .catch(() => { fontFaces.set(f.sha256, null); return null; });
  fontFaces.set(f.sha256, p);
  return p;
}
function fontSample(g) {
  const f = sampleFile(g);
  if (!f) return null;
  const el = h("div", { class: "fsample muted", "aria-hidden": "true" }, FONT_SAMPLE);
  const apply = name => { if (name) { el.style.fontFamily = `"${name}", serif`; el.classList.remove("muted"); } else el.hidden = true; };
  const cur = fontFaces.get(f.sha256);
  if (typeof cur === "string" || cur === null) apply(cur);
  else loadFontFace(f).then(apply);
  return el;
}

// File style from its name ("Atkinson-BoldItalic.ttf" -> "Bold Italic"); without a hyphen it is Regular. Order: Regular, Italic,
// Bold, Bold Italic, the rest alphabetically. This is only the chip label - the family is computed by fontFamily (matching fontFamilyName in Go).
function fontStyleOf(f) {
  const stem = f.file.replace(/\.[^.]+$/, ""), i = stem.lastIndexOf("-");
  const st = (i >= 0 ? stem.slice(i + 1) : "Regular").replace(/([a-z])([A-Z])/g, "$1 $2").replace(/_/g, " ").trim();
  return st || "Regular";
}
const FONT_STYLE_ORDER = ["regular", "italic", "bold", "bold italic"];
function fontStyleRank(f) { const i = FONT_STYLE_ORDER.indexOf(fontStyleOf(f).toLowerCase()); return i < 0 ? 99 : i; }

// Family in the library (TASK-38): name, badge and meta in the header, a large typeface sample below. "Pliki" (files) expands chips
// (style and size) with "×" that delete one file after confirmation; the full file name is in the tooltip.
function fontFamilyItem(g) {
  const open = !!S.fontOpen[g.name], n = g.files.length;
  const badge = g.pending.length ? h("span", { class: "badge warn" }, t("czeka na akceptację"))
    : g.active.length ? h("span", { class: "badge" }, t("na czytnikach"))
      : h("span", { class: "badge soon", title: t("Jest nowsza wersja pliku o tej samej nazwie") }, t("zastąpiona"));
  const files = [...g.files].sort((a, b) => fontStyleRank(a) - fontStyleRank(b) || a.file.localeCompare(b.file));
  return h("div", { class: "flib" + (open ? " open" : "") },
    h("div", { class: "flib-h" },
      h("b", { class: "flib-n" }, g.name), badge,
      h("span", { class: "muted small flib-m" }, `${n} ${tp(n, "plik", "pliki", "plików")} · ${fmtSize(g.size)} · ${g.src}`),
      h("span", { class: "grow" }),
      h("button", { type: "button", class: "linkbtn", "aria-expanded": String(open),
        onclick: () => { S.fontOpen[g.name] = !open; render(); } }, open ? t("Pliki ▾") : t("Pliki ▸")),
      h("button", { type: "button", class: "linkbtn danger", onclick: () => deleteFonts(g.files, g.name) }, n > 1 ? t("Usuń rodzinę") : t("Usuń"))),
    fontSample(g),
    open && h("div", { class: "fchipsrow" }, files.map(f => h("span", { class: "fchip" + (f.approved ? "" : " pend"), title: f.file + (f.approved ? "" : " — " + t("czeka na akceptację")) },
      h("span", { class: "fchip-s" }, fontStyleOf(f)),
      h("span", { class: "muted small" }, fmtSize(f.size)),
      h("button", { type: "button", class: "fchip-x", "aria-label": t("Usuń plik %1", f.file), onclick: () => deleteFonts([f], f.file) }, "×")))));
}

function fontLibraryPane(fonts) {
  const groups = fontGroups(fonts);
  return [
    fontDropzone(),
    h("section", { class: "card" },
      h("h2", { style: "margin-top:0" }, t("Czcionki w panelu")),
      groups.length === 0
        ? h("p", { class: "muted" }, t("Nic tu jeszcze nie ma. Wgraj plik, dodaj kroje z katalogu albo wyślij czcionkę z czytnika (%1 → Wyślij czcionkę na serwer…).", MENU_PATH))
        : h("div", { class: "flist" }, groups.map(fontFamilyItem)))];
}

// Catalog typeface sample (TASK-73): only on click. The base-style file is taken
// from the library when the family is already in the panel, otherwise from the pinned catalog
// address (this is the only panel request outside its own server, so the button tooltip says so) and we check
// the sha256 sum from the catalog. The bytes go only into a FontFace in this browser.
const catSamples = {}; // family id -> "busy" | FontFace name | "err"
async function loadCatalogSample(f) {
  const sm = f.sample;
  if (!sm) return;
  catSamples[f.id] = "busy"; render();
  try {
    let name = null;
    if ((S.state.fonts || []).some(x => x.sha256 === sm.sha256 && x.approved !== false)) name = await loadFontFace({ sha256: sm.sha256 });
    if (!name) {
      const r = await fetch(sm.url, { credentials: "omit", referrerPolicy: "no-referrer" });
      if (!r.ok) throw new Error("HTTP " + r.status);
      const buf = await r.arrayBuffer();
      if (crypto.subtle) {
        const hex = [...new Uint8Array(await crypto.subtle.digest("SHA-256", buf))].map(b => b.toString(16).padStart(2, "0")).join("");
        if (hex !== sm.sha256) throw new Error("sha256");
      }
      name = "kgc-" + sm.sha256.slice(0, 12);
      document.fonts.add(await new FontFace(name, buf).load());
    }
    catSamples[f.id] = name || "err";
  } catch { catSamples[f.id] = "err"; }
  render();
}
// In the catalog table the sample replaces the one-line description (after clicking "Próbka"); the error fits in this line too.
function catalogLine(f, withDesc) {
  const st = f.sample ? catSamples[f.id] : null;
  if (st === "err") return h("div", { class: "fdesc muted small", title: t("Próbki nie udało się wczytać (brak internetu albo plik się zmienił).") }, t("Próbki nie udało się wczytać (brak internetu albo plik się zmienił)."));
  if (st && st !== "busy") return h("div", { class: "fdesc fsample", style: `font-family:"${st}", serif`, "aria-hidden": "true" }, FONT_SAMPLE);
  return withDesc ? h("div", { class: "fdesc muted small", title: f.description }, f.description) : null;
}
function catalogSampleBtn(f) {
  if (!f.sample) return null;
  const st = catSamples[f.id];
  if (st && st !== "busy" && st !== "err") return null;
  return h("button", { type: "button", class: "linkbtn small", disabled: st === "busy",
    title: t("Wczytuje jeden plik (%1) do tej przeglądarki: z panelu, jeśli krój już tu jest, inaczej z GitHuba.", f.sample.file),
    onclick: () => loadCatalogSample(f) }, st === "busy" ? t("Wczytuję…") : t("Próbka"));
}

// Recommended catalog as a table (TASK-38): the family with a one-line description, script, size, license and actions in the last column.
function fontCatalogTable(list, busy, added) {
  return h("div", { class: "fcat-wrap" }, labelCells(h("table", { class: "fcat" },
    h("thead", {}, h("tr", {}, h("th", {}, t("Rodzina")), h("th", {}, t("Pismo")), h("th", {}, t("Rozmiar")), h("th", {}, t("Licencja")),
      h("th", {}, h("span", { class: "sr" }, t("Operacje"))))),
    h("tbody", {}, list.map(f => {
      const done = f.have === f.files, working = busy.includes(f.id);
      return h("tr", {},
        h("td", { class: "fn" }, h("b", {}, f.name), catalogLine(f, !added)),
        h("td", { title: f.scripts }, f.scripts),
        h("td", {}, fmtSize(f.size)),
        h("td", {}, h("a", { href: f.source, target: "_blank", rel: "noopener noreferrer", class: "small" }, f.license)),
        h("td", { class: "acta", "data-label": "" }, catalogSampleBtn(f),
          h("button", { type: "button", disabled: done || busy.length > 0, onclick: () => addCatalogFamilies([f]) },
            done ? t("Dodana") : working ? t("Pobieram…") : f.have > 0 ? t("Dopełnij") : t("Dodaj"))));
    })))));
}

function fontCatalogPane() {
  const cat = S.fontCat, busy = S.fontCatBusy || [];
  if (!cat) return h("p", { class: "loading" }, t("Wczytuję katalog…"));
  const done = f => f.have === f.files, sc = S.fontScript || "all";
  const hasTag = (f, id) => id === "all" || (f.tags || []).includes(id);
  const starterTodo = cat.filter(f => f.starter && !done(f));
  const added = cat.filter(done), todo = cat.filter(f => !done(f) && hasTag(f, sc));
  return h("section", { class: "card" },
    h("h2", { style: "margin-top:0" }, t("Polecane do czytania")),
    h("p", { class: "muted small", style: "margin-top:0" }, t("Kroje o otwartej licencji (SIL OFL), po cztery style. Serwer pobiera je sam z przypiętych adresów."), " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => showHow("fonts") }, t("Jak to działa ›"))),
    h("div", { class: "fchips", role: "group", "aria-label": t("Filtr pisma") }, FONT_SCRIPTS.map(([id, label]) => {
      const n = cat.filter(f => !done(f) && hasTag(f, id)).length;
      if (!n && sc !== id) return null; // an empty filter gives nothing
      return h("button", { type: "button", "aria-pressed": String(sc === id), onclick: () => { S.fontScript = id; render(); } }, `${label} (${n})`);
    })),
    cat.some(f => f.starter) && h("div", { class: "row", style: "margin-bottom:8px" },
      h("button", { type: "button", class: "primary", disabled: busy.length > 0 || starterTodo.length === 0, onclick: () => addCatalogFamilies(starterTodo) },
        starterTodo.length === 0 ? t("Zestaw startowy jest dodany")
          : busy.length ? t("Pobieram…") : t("Dodaj zestaw startowy (%1 · %2)", starterTodo.map(f => f.name).join(", "), fmtSize(starterTodo.reduce((n, f) => n + f.size, 0))))),
    added.length > 0 && h("div", {},
      h("button", { type: "button", class: "linkbtn", "aria-expanded": String(!!S.fontAddedOpen), onclick: () => { S.fontAddedOpen = !S.fontAddedOpen; render(); } },
        (S.fontAddedOpen ? "▾" : "▸") + " " + t("Dodane (%1): %2", added.length, added.map(f => f.name).join(", "))),
      S.fontAddedOpen && fontCatalogTable(added, busy, true)),
    todo.length === 0 ? h("p", { class: "muted" }, sc === "all" ? t("Wszystko z katalogu jest już dodane.") : t("Wszystko z tego filtra jest już dodane."))
      : fontCatalogTable(todo, busy, false));
}

// Readers as a table (TASK-38): consent as a mark, a "14/18" bar, remarks. There is one consent instruction, under the table
// (consent is given only by the reader, PC-018), not repeated in every row.
function fontDeviceInfo(d, active) {
  const inv = new Map((d.font_inventory || []).map(x => [x.file, x.sha256]));
  const have = active.filter(f => inv.get(f.file) === f.sha256).length;
  const reported = d.font_report_at && !d.font_report_at.startsWith("0001");
  let note, cls = "muted small";
  if (!d.fonts_allowed) note = t("brak zgody");
  else if (!active.length) note = t("w panelu nie ma jeszcze czcionek");
  else if (!reported) note = t("czeka na pierwszą synchronizację");
  else if (have === active.length) { note = t("wszystkie zainstalowane"); cls = "ok small"; }
  else note = t("reszta przy następnej synchronizacji");
  return { have, reported, note, cls };
}
function fontDevicesTable(devs, active) {
  const noc = devs.some(d => !d.fonts_allowed);
  return [
    h("div", { class: "fdev-wrap" }, labelCells(h("table", { class: "fdev" },
      h("thead", {}, h("tr", {}, h("th", {}, t("Czytnik")), h("th", {}, t("Zgoda")), h("th", {}, t("Zainstalowane")), h("th", {}, t("Uwagi")))),
      h("tbody", {}, devs.map(d => {
        const i = fontDeviceInfo(d, active), tot = active.length;
        const shown = d.fonts_allowed && tot > 0 && i.reported;
        return h("tr", {},
          h("td", { class: "fn" }, h("b", {}, d.name)),
          h("td", {}, d.fonts_allowed
            ? h("span", { class: "fmark on", title: t("zgoda na czcionki jest") }, "●", h("span", { class: "sr" }, t("zgoda")))
            : h("span", { class: "fmark off", title: t("brak zgody na czcionki") }, "○", h("span", { class: "sr" }, t("brak zgody")))),
          h("td", {}, shown
            ? h("span", { class: "fbar", title: `${i.have}/${tot}` },
              h("span", { class: "fbar-t", role: "img", "aria-label": `${i.have}/${tot}` }, h("span", { style: `width:${Math.round(100 * i.have / tot)}%` })),
              h("span", { class: "small" }, `${i.have}/${tot}`))
            : h("span", { class: "muted" }, "—")),
          h("td", {}, h("span", { class: i.cls }, i.note)));
      }))))),
    noc && h("p", { class: "muted small fdev-help" }, t("Zgodę włącza się tylko na czytniku: %1 → Synchronizuj czcionki.", CONSENT_PATH()))];
}

// Family assignment to readers (TASK-38): the switch turns a family off only
// as a target-state filter - the reader will remove its files from the koligilo manifest
// at the next sync. A reader without font consent gets "brak" (none) (as in the consent table).
async function assignFont(dev, family, on, text) {
  try {
    await api("POST", "/api/admin/fonts/assign", { device: dev, family, on });
    S.fontMsg = { ok: true, text };
  } catch (e) { S.fontMsg = { ok: false, text: t("Nie udało się: %1", e.message) }; }
  return refresh();
}

function fontSwitch(checked, label, onchange, part) {
  const inp = h("input", { type: "checkbox", checked, "aria-label": label, onchange });
  if (part) inp.indeterminate = true;
  return h("label", { class: "switch" + (part ? " part" : ""), title: label }, inp, h("span", {}));
}
// Dense grid (TASK-38): equal-width columns (table-layout: fixed), the reader name on one line with an ellipsis,
// under it "zgoda" / "brak zgody" (consent / no consent), cells without consent are "-", "Wszystkie" before the readers. Readers of one group are not
// collapsed here (fonts do not depend on groups). A narrow window gets family cards (fontMatrixCards).
function fontMatrix(groups, devs) {
  const on = (d, name) => !(d.fonts_off || []).includes(name);
  const ready = devs.filter(d => d.fonts_allowed);
  const allOf = g => {
    const n = ready.filter(d => on(d, g.name)).length;
    return { n, checked: ready.length > 0 && n === ready.length, part: n > 0 && n < ready.length };
  };
  const allChange = g => ev => assignFont("*", g.name, ev.target.checked,
    ev.target.checked ? t("Włączono „%1” na wszystkich czytnikach.", g.name) : t("Wyłączono „%1” na wszystkich czytnikach.", g.name));
  const devChange = (d, g) => ev => assignFont(d.id, g.name, ev.target.checked, ev.target.checked
    ? t("Włączono „%1” na %2. Pliki trafią na czytnik przy następnej synchronizacji.", g.name, d.name)
    : t("Wyłączono „%1” na %2. Czytnik usunie jej pliki przy następnej synchronizacji.", g.name, d.name));
  const head = h("thead", {}, h("tr", {},
    h("th", { scope: "col", class: "fm-first" }, t("Rodzina")),
    ready.length > 0 && h("th", { scope: "col", class: "fm-c" }, t("Wszystkie")),
    devs.map(d => h("th", { scope: "col", class: "fm-c", title: d.name },
      h("span", { class: "fm-dn" }, d.name),
      h("span", { class: "fm-ds" + (d.fonts_allowed ? "" : " no") }, d.fonts_allowed ? t("zgoda") : t("brak zgody"))))));
  const rows = groups.map(g => {
    const a = allOf(g);
    return h("tr", {},
      h("th", { scope: "row", class: "gname fm-first" }, g.name),
      ready.length > 0 && h("td", { class: "cell" }, fontSwitch(a.checked, t("%1 na wszystkich czytnikach", g.name), allChange(g), a.part)),
      devs.map(d => h("td", { class: "cell" }, !d.fonts_allowed
        ? h("span", { class: "cno", title: t("brak zgody na czcionki") }, "—", h("span", { class: "sr" }, t("brak zgody na czcionki")))
        : fontSwitch(on(d, g.name), t("%1 na %2", g.name, d.name), devChange(d, g)))));
  });
  const cards = groups.map(g => {
    const a = allOf(g);
    return h("div", { class: "fm-card" },
      h("div", { class: "fm-card-h" }, h("b", { class: "grow" }, g.name),
        ready.length > 0 && h("label", { class: "fm-all" }, h("span", { class: "small" }, t("wszystkie")), fontSwitch(a.checked, t("%1 na wszystkich czytnikach", g.name), allChange(g), a.part))),
      devs.map(d => h("div", { class: "fm-row" }, h("span", { class: "fm-rn", title: d.name }, d.name),
        d.fonts_allowed ? fontSwitch(on(d, g.name), t("%1 na %2", g.name, d.name), devChange(d, g))
          : h("span", { class: "muted small" }, t("brak zgody")))));
  });
  return h("div", { class: "fmatrix" },
    h("div", { class: "matrix-wrap fm-table" },
      h("table", { class: "matrix fm", "aria-label": t("Rodziny czcionek na czytnikach") }, head, h("tbody", {}, rows))),
    h("div", { class: "fm-cards" }, cards));
}

function fontDevicesPane(active, fonts) {
  const devs = S.state.devices, groups = fontGroups(fonts).filter(g => g.active.length);
  return [
    h("section", { class: "card" },
      h("h2", { style: "margin-top:0" }, t("Czytniki")),
      devs.length === 0 ? h("p", { class: "muted" }, t("Nie połączono jeszcze żadnego czytnika."))
        : fontDevicesTable(devs, active)),
    devs.length > 0 && groups.length > 0 && h("section", { class: "card" },
      h("h2", { style: "margin-top:0" }, t("Co gdzie")),
      h("p", { class: "muted small", style: "margin-top:0" }, t("Domyślnie każdy czytnik ze zgodą dostaje wszystkie rodziny. Wyłącz rodzinę tam, gdzie jej nie chcesz.")),
      fontMatrix(groups, devs))];
}

function fontsTab() {
  const fonts = S.state.fonts || [];
  const active = fonts.filter(f => f.active);
  const pending = fonts.filter(f => !f.approved);
  const cur = FONT_VIEWS.some(([id]) => id === S.fontView) ? S.fontView : "lib";
  const body = cur === "lib" ? fontLibraryPane(fonts) : cur === "cat" ? fontCatalogPane() : fontDevicesPane(active, fonts);
  return h("div", {},
    fontBanner(pending),
    fontTablist(cur, { lib: fonts.length, dev: S.state.devices.length }),
    S.fontMsg && h("p", { class: S.fontMsg.ok ? "ok" : "err", role: "status" }, S.fontMsg.text),
    h("div", { id: "fontpanel", role: "tabpanel", "aria-labelledby": "fonttab-" + cur }, body));
}

// ------------------------------------------------ tab: dictionaries (TASK-55, PC-020)
//
// StarDict dictionaries go to readers that enabled "Synchronizuj słowniki" (sync dictionaries) in the koligilo menu.
// Like fonts: data, not code, one consent and only on the reader. Sources: upload from the panel or
// a catalog from the KOReader list - the server then downloads the file itself, in the background (that is minutes and tens of MB,
// so POST only starts a job, and the panel polls /api/admin/dicts every 2 s while any is running).
// Logic without the DOM (filters, reader state, progress) is in web/dicts.js.

const DICT_SRC = { upload: t("wgrany z panelu"), "katalog": t("z katalogu KOReadera") };
const DICT_PAGE = 50;
const DICT_ARCHIVE = /\.(zip|tar|tgz|tar\.gz|tar\.bz2|tar\.zst)$/i;

let langNames = null;
try { langNames = new Intl.DisplayNames([I18n.lang() === "en" ? "en" : "pl"], { type: "language" }); } catch { /* old browsers: the codes stay */ }
// Languages the browser does not name (it returns just the code): classical ones occurring in the dictionary catalog.
const LANG_FALLBACK = { grc: t("starogrecki"), ang: t("staroangielski"), ota: t("osmańsko-turecki") };
function langName(code) {
  if (!code) return "";
  // The browser returns an unknown code as the code itself (sometimes shortened to 2 letters) - then ours stays.
  try { const n = langNames && langNames.of(code); return n && !/^[a-z]{2,3}$/i.test(n) ? n : LANG_FALLBACK[code] || code; } catch { return LANG_FALLBACK[code] || code; }
}
const fmtCount = n => Number(n).toLocaleString(I18n.lang() === "en" ? "en" : "pl");
const hasWords = n => `${fmtCount(n)} ${tp(n, "hasło", "hasła", "haseł")}`;

async function dictsLoad() {
  try {
    const r = await api("GET", "/api/admin/dicts");
    const done = Dicts.finished(S.dictJobs, r.jobs);
    S.dicts = r.dicts || [];
    S.dictJobs = r.jobs || {};
    const got = done.map(id => S.dicts.find(d => d.source === "katalog" && d.source_ref === id)).filter(Boolean);
    if (got.length) S.dictMsg = { ok: true, text: t("Pobrano: %1. Trafi na czytniki przy ich następnej synchronizacji.", got.map(d => d.title || d.name).join(", ")) };
  } catch (e) {
    if (S.tab === "slowniki") S.error = e.message; // an older server without dictionaries does not break other tabs
  }
  dictPollSync();
}

async function dictCatLoad() {
  if (S.dictCat) return;
  try { S.dictCat = (await api("GET", "/api/admin/dict-catalog")).dicts; } catch (e) { S.error = e.message; }
}

// Polling every 2 s while any download is running and we are on this tab. It does not re-render
// when someone is typing in a field (the search box) - progress will catch up after leaving the field.
let dictPollTimer = null;
function dictPollStop() { if (dictPollTimer) { clearInterval(dictPollTimer); dictPollTimer = null; } }
function dictPollSync() {
  const want = S.tab === "slowniki" && Dicts.running(S.dictJobs);
  if (!want) return dictPollStop();
  if (dictPollTimer) return;
  dictPollTimer = setInterval(async () => {
    if (S.tab !== "slowniki") return dictPollStop();
    await dictsLoad();
    const a = document.activeElement;
    if (!(a && a.tagName === "INPUT" && a.type !== "checkbox")) render();
  }, 2000);
}

// Starting several downloads at once (TASK-58): all the POSTs go immediately, and the server downloads two at a time (the rest wait in its pool).
async function startDictJobs(cs) {
  S.dictMsg = null;
  const bad = [];
  for (const c of cs) {
    try {
      const r = await api("POST", `/api/admin/dict-catalog/${c.id}`);
      S.dictJobs = { ...S.dictJobs, [c.id]: r.job };
      S.dictPick.delete(c.id);
    } catch (e) { bad.push(t("„%1”: %2", c.name, e.message)); }
  }
  if (bad.length) S.dictMsg = { ok: false, text: t("Nie udało się zacząć pobierania: %1", bad.join("; ")) };
  dictPollSync();
  render();
}

// Upload: one archive or a complete set of loose StarDict files in one request (as the server expects);
// several archives at once go as separate requests.
async function uploadDicts(files) {
  files = [...(files || [])];
  if (!files.length) { S.dictMsg = { ok: false, text: t("Wybierz archiwum słownika albo pliki .ifo, .idx i .dict.dz.") }; return render(); }
  const archives = files.filter(f => DICT_ARCHIVE.test(f.name));
  if (files.length > 1 && archives.length && archives.length < files.length) {
    S.dictMsg = { ok: false, text: t("Wybierz albo archiwa (po jednym na słownik), albo luźne pliki jednego słownika — nie oba naraz.") };
    return render();
  }
  // Loose files must form a complete set - otherwise the server would report only "unrecognised format".
  if (!archives.length) {
    const has = re => files.some(f => re.test(f.name));
    if (!has(/\.ifo$/i) || !has(/\.idx(\.gz)?$/i) || !has(/\.dict(\.dz)?$/i)) {
      S.dictMsg = { ok: false, text: t("Luźne pliki słownika muszą być razem: .ifo, .idx i .dict.dz (albo .dict). Wybierz je wszystkie naraz albo wgraj archiwum.") };
      return render();
    }
  }
  const name = (document.getElementById("f-dict-name")?.value || "").trim();
  const batches = archives.length ? files.map(f => [f]) : [files];
  S.dictBusy = true; S.dictMsg = null; render();
  const done = [], bad = [];
  for (const b of batches) {
    try {
      const fd = new FormData();
      for (const f of b) fd.append("file", f);
      if (name && batches.length === 1) fd.append("name", name);
      const r = await apiUpload("/api/admin/dicts", fd);
      done.push(r.dict.title || r.dict.name);
    } catch (e) { bad.push(`${b.length === 1 ? b[0].name : t("pliki słownika")}: ${e.message}`); }
  }
  S.dictBusy = false;
  S.dictMsg = bad.length
    ? { ok: false, text: (done.length ? t("Wgrano %1.", done.length) + " " : "") + t("Nie udało się: %1", bad.join("; ")) }
    : { ok: true, text: t("Wgrano: %1. Trafi na czytniki przy ich następnej synchronizacji.", done.join(", ")) };
  await refresh();
}

// Bulk deletion (TASK-60): one confirmation with a list of names, but a separate DELETE for each dictionary - the server has no
// bulk call, and a partial failure should leave the rest deleted and name the ones that remained.
async function deleteDicts(list) {
  if (!list.length) return;
  const names = list.map(d => d.title || d.name);
  const shown = names.slice(0, 8).map(n => `• ${n}`).join("\n") + (names.length > 8 ? "\n" + t("… i %1 %2", names.length - 8, tp(names.length - 8, "inny", "inne", "innych")) : "");
  const what = list.length === 1 ? tp(1, "słownik", "słowniki", "słowników") : `${list.length} ${tp(list.length, "słownik", "słowniki", "słowników")}`;
  if (!await askConfirm(t("Usunąć z panelu %1?\n\n%2\n\nCzytniki, które je mają, usuną ich pliki (tylko te od koligilo) przy najbliższej synchronizacji. Słowników dodanych ręcznie to nie dotyczy.", what, shown), t("Usuń"), true)) return;
  const bad = [];
  for (const d of list) {
    try { await api("DELETE", `/api/admin/dicts/${d.sha256}`); S.dictSel.delete(d.sha256); }
    catch (e) { bad.push(`${d.title || d.name} (${e.message})`); }
  }
  S.dictMsg = bad.length
    ? { ok: false, text: t("Nie udało się usunąć: %1.", bad.join("; ")) + (bad.length < list.length ? " " + t("Reszta usunięta (%1).", list.length - bad.length) : "") }
    : { ok: true, text: list.length === 1 ? t("Usunięto „%1”.", names[0]) : t("Usunięto %1 %2.", list.length, tp(list.length, "słownik", "słowniki", "słowników")) };
  return refresh();
}

// Permanent task bar (TASK-58): visible in every view (and in the "Dodaj słownik" sheet). It shows running
// downloads with progress, job errors and the last message (S.dictMsg - remembered only in this browser tab).
// No "Anuluj": the server cannot abort a download. The server queue (two at a time) does not distinguish waiting
// from active - all have the state "pobieranie" (downloading).
function dictJobBar(inSheet) {
  const jobs = Object.entries(S.dictJobs || {}), cat = S.dictCat || [];
  const nameOf = id => (cat.find(c => c.id === id) || {}).name || id;
  const run = jobs.filter(([, j]) => j.state !== "błąd"), bad = jobs.filter(([, j]) => j.state === "błąd");
  if (!run.length && !bad.length && !S.dictMsg) return null;
  return h("div", { class: "djobs", id: inSheet ? "dict-jobs-sheet" : "dict-jobs", role: "status" },
    run.length > 0 && h("div", {}, h("b", {}, t("⬇ Pobieranie")), ` — ${run.length} ${tp(run.length, "słownik", "słowniki", "słowników")}`),
    run.slice(0, 3).map(([id, j]) => h("div", { class: "small djob" },
      j.state === "pobieranie" && j.total > 0 && h("progress", { max: j.total, value: j.done, "aria-label": t("Pobieranie: %1", nameOf(id)) }),
      `${nameOf(id)} · ${Dicts.jobText(j, fmtSize)}`)),
    run.length > 3 && h("div", { class: "muted small" }, t("i %1 %2", run.length - 3, tp(run.length - 3, "inny", "inne", "innych"))),
    bad.map(([id, j]) => h("div", { class: "err small", role: "alert" }, t("Nie udało się: %1 — %2", nameOf(id), j.error))),
    S.dictMsg && h("div", { class: "row" },
      h("span", { class: S.dictMsg.ok ? "ok" : "err" }, (S.dictMsg.ok ? "✓ " : "") + S.dictMsg.text),
      h("button", { type: "button", class: "linkbtn", onclick: () => { S.dictMsg = null; render(); } }, t("Ukryj"))));
}

// One state sentence under the title, as in Fonts (TASK-69; formerly three tiles with a big number, TASK-58):
// how many dictionaries and how much space they take, how many readers lack consent. A running download has its own bar (dictJobBar).
function dictSentence(active) {
  const devs = S.state.devices || [];
  const zip = active.reduce((n, d) => n + d.size, 0);
  const p = [active.length ? `${active.length} ${tp(active.length, "słownik", "słowniki", "słowników")} · ${fmtSize(zip)}` : t("brak słowników w panelu")];
  const noc = devs.filter(d => !d.dicts_allowed).length;
  if (noc) p.push(t("brak zgody: %1", `${noc} ${tp(noc, "czytnik", "czytniki", "czytników")}`));
  return p.join(" · ");
}

// Uploading your own dictionary (TASK-58): the second tab of the "Dodaj słownik" sheet ("Z katalogu" (from catalog) · "Własny plik" (own file)).
// There is one entry on the page ("Dodaj słownik"); previously a separate tile at the end of the list duplicated the button.
function dictOwnTab() {
  const over = (ev, on) => { ev.preventDefault(); ev.currentTarget.classList.toggle("over", on); };
  return h("div", { id: "addpanel-wlasny" },
    // drop bar in one line (TASK-58): label and button; limits and description below
    h("div", { class: "fdrop", id: "f-dict-drop", role: "group", "aria-label": t("Własny plik"),
      ondragover: ev => over(ev, true), ondragleave: ev => over(ev, false),
      ondrop: ev => { over(ev, false); uploadDicts(ev.dataTransfer.files); } },
      h("b", {}, S.dictBusy ? t("Wgrywam…") : t("Upuść tu archiwum słownika albo jego pliki")),
      h("button", { type: "button", class: "primary", id: "b-dict-pick", disabled: S.dictBusy, onclick: () => document.getElementById("f-dict-files").click() }, t("Wybierz pliki…")),
      h("input", { type: "file", id: "f-dict-files", multiple: true, hidden: true, "aria-label": t("Pliki słownika"),
        accept: ".zip,.tar,.tgz,.gz,.bz2,.zst,.ifo,.idx,.dict,.dz,.syn,.css",
        onchange: ev => uploadDicts(ev.target.files) })),
    h("label", { class: "field", style: "margin:12px 0 0" },
      h("span", {}, t("Nazwa katalogu na czytniku (opcjonalnie)")),
      h("input", { type: "text", id: "f-dict-name", maxlength: 96, placeholder: t("domyślnie z nazwy pliku"), style: "max-width:26em" })),
    h("p", { class: "muted small" }, t("Archiwum zip, tar.gz, tar.bz2 albo tar.zst jednego słownika (do 300 MB) albo luźne pliki StarDict: .ifo, .idx, .dict.dz (i .syn). Pliki spoza słownika, w tym .lua, są pomijane."), " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => showHow("dicts") }, t("Jak to działa ›"))));
}

// Library as a table (TASK-60, choices wybor/slowniki3 and slowniki4): ☐ · Słownik · Język (two rows "z"/"na" - from/to) ·
// Hasła / rozmiar (two rows + bar) · Źr. (icon) · one column per reader. Deletion is bulk
// ("Usuń zaznaczone"), not a button in the row. The server stores the language only in the catalog, so a catalog dictionary
// takes it via source_ref, and an uploaded one shows "-".
const DICT_ICON = {
  katalog: ["M5 12.5h6a3 3 0 0 0 .4-5.97A4 4 0 0 0 3.7 7.2 2.7 2.7 0 0 0 5 12.5zM8 6.8v4.2M6.4 9.5 8 11l1.6-1.5", t("z katalogu")],
  upload: ["M4 1.8h5l3 3v9.4H4zM8 12V7.6M6.4 9.2 8 7.6l1.6 1.6", t("wgrany z panelu")],
};
function dictSrcIcon(src) {
  const [path, text] = DICT_ICON[src] || DICT_ICON.upload;
  const s = h("span", { class: "dsrc", title: text, role: "img", "aria-label": text });
  s.innerHTML = `<svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${path}"/></svg>`;
  return s;
}
let dictCatMapFor = null, dictCatMap = null;
function dictCatById() {
  if (!S.dictCat) return null;
  if (dictCatMapFor !== S.dictCat) { dictCatMapFor = S.dictCat; dictCatMap = new Map(S.dictCat.map(c => [c.id, c])); }
  return dictCatMap;
}
// "Drugi język" (second language, TASK-61): the dictionary's main language (the headword language, "z") is the group header, the second stays in the row.
// The arrow says the dictionary translates into this language; monolingual and uploaded (the server does not know its language) are described in words.
function dictOtherCell(d) {
  const l = Dicts.dictLangs(d, dictCatById());
  if (!l) return h("span", { class: "upl", title: d.source === "katalog" && !S.dictCat ? t("katalog się wczytuje") : t("język znamy tylko dla słowników z katalogu") }, t("brak danych"));
  if (l.a === l.b) return h("span", { class: "lo" }, t("jednojęzyczny"));
  return h("span", { class: "l1" }, "→ " + langName(l.b));
}
// "178 tys. haseł · 8,8 MB" in one line, without a bar (TASK-58); full numbers and unpacked size in the tooltip.
function dictWordsText(d) {
  return [d.words > 0 ? `${Dicts.shortCount(d.words)} ${d.words < 1000 ? tp(d.words, "hasło", "hasła", "haseł") : t("haseł")}` : t("— haseł"), fmtSize(d.size)].join(" · ");
}
function dictSizeCell(d) {
  const full = [d.words > 0 ? hasWords(d.words) : null, t("%1 (%2 po rozpakowaniu)", fmtSize(d.size), fmtSize(d.unpacked))].filter(Boolean).join(" · ");
  return h("span", { class: "dn1" + (d.words > 0 ? "" : " muted"), title: full }, dictWordsText(d));
}
// The same information as a line "-> polski · 178 tys. haseł · 8,8 MB" in a narrow-window card.
function dictLineText(d) {
  const l = Dicts.dictLangs(d, dictCatById());
  const lang = !l ? null : l.a === l.b ? t("jednojęzyczny") : "→ " + langName(l.b);
  return [lang, dictWordsText(d)].filter(Boolean).join(" · ");
}
// The folder name on the reader goes into the tooltip only when it truly differs from the title (not only in case or punctuation).
const dictNorm = x => String(x || "").toLowerCase().replace(/ł/g, "l").normalize("NFKD").replace(/[^\p{L}\p{N}]/gu, "");
const dictSameName = (a, b) => { const x = dictNorm(a), y = dictNorm(b); return !x || !y || x.includes(y) || y.includes(x); };

function dictLibrary(dicts, active) {
  const list = [...dicts].sort((a, b) => (a.title || a.name).localeCompare(b.title || b.name, "pl"));
  const allDevs = S.state.devices || [];
  // Only readers with consent have columns (name on one line); the rest are in the sentence above the table (TASK-58).
  const devs = allDevs.filter(d => d.dicts_allowed), noc = allDevs.filter(d => !d.dicts_allowed);
  const sel = list.filter(d => S.dictSel.has(d.sha256));
  const allOn = list.length > 0 && sel.length === list.length;
  const rerender = id => { render(); document.getElementById(id)?.focus(); };
  const allBox = h("input", { type: "checkbox", id: "dl-all", checked: allOn, "aria-label": t("Zaznacz wszystkie słowniki"),
    onchange: ev => { if (ev.target.checked) list.forEach(d => S.dictSel.add(d.sha256)); else S.dictSel.clear(); rerender("dl-all"); } });
  allBox.indeterminate = sel.length > 0 && !allOn; // property only, not an attribute
  const head = h("thead", {}, h("tr", {},
    h("th", { scope: "col", class: "ctr" }, allBox),
    h("th", { scope: "col", class: "dname" }, t("Słownik")),
    h("th", { scope: "col" }, t("Drugi język")),
    h("th", { scope: "col", class: "num" }, t("Hasła / rozmiar")),
    devs.map(dev => {
      const st = Dicts.deviceState(dev, active);
      const sub = st.kind === "waiting" ? t("czeka na synchronizację") : t("%1 z %2", st.have, st.total);
      return h("th", { scope: "col", class: "ctr dev", title: dev.name }, h("span", { class: "dhn" }, dev.name), h("div", { class: "muted small", style: "font-weight:400" }, sub));
    })));
  const row = d => {
    const id = "dl-" + d.sha256.slice(0, 12), isActive = d.active && d.approved;
    const title = d.title || d.name;
    const folder = !dictSameName(d.name, title) ? t("Folder: %1", d.name) : null;
    const warn = d.dropped > 0 && t("Pominięto %1 %2 spoza słownika (m.in. .lua — KOReader wykonuje je jako kod).", d.dropped, tp(d.dropped, "plik", "pliki", "plików"));
    return h("tr", { class: S.dictSel.has(d.sha256) ? "sel" : "", "data-sha": d.sha256 },
      h("td", { class: "ctr" }, h("input", { type: "checkbox", id, checked: S.dictSel.has(d.sha256), "aria-label": t("Zaznacz: %1", title),
        onchange: ev => { if (ev.target.checked) S.dictSel.add(d.sha256); else S.dictSel.delete(d.sha256); rerender(id); } })),
      h("td", { class: "dname", title: [d.added && t("Dodano %1", new Date(d.added).toLocaleDateString(I18n.lang() === "en" ? "en-GB" : "pl")), folder].filter(Boolean).join(" · ") },
        h("div", { class: "dnm" }, dictSrcIcon(d.source), h("b", {}, title),
          warn && h("span", { class: "dwi", role: "img", tabindex: "0", title: warn, "aria-label": warn }, "⚠")),
        h("div", { class: "dline muted small" }, dictLineText(d))),
      h("td", { class: "dlang" }, dictOtherCell(d)),
      h("td", { class: "num" }, dictSizeCell(d)),
      devs.map(dev => {
        if (!isActive) return h("td", { class: "cell ctr muted", "data-label": dev.name }, "—");
        const [sym, text] = DICT_CELL[Dicts.cellState(dev, d)];
        return h("td", { class: "cell ctr", title: text, "data-label": dev.name }, h("span", { "aria-hidden": "true" }, sym), h("span", { class: "sr" }, text));
      }));
  };
  // Group headers by headword language (TASK-61). While the catalog loads and the library holds catalog dictionaries,
  // we do not know the languages - the list goes flat, so the "Bez języka" (no language) group with all the content does not flash.
  const known = !!dictCatById() || !list.some(d => d.source === "katalog");
  const cols = 4 + devs.length;
  const body = known
    ? Dicts.groupByLang(list, dictCatById(), langName).flatMap(g => [
        h("tr", { class: "grp" }, h("th", { colspan: cols, scope: "colgroup" }, g.name || t("Bez języka"),
          h("span", {}, `${g.items.length} ${tp(g.items.length, "słownik", "słowniki", "słowników")}`))),
        ...g.items.map(row)])
    : list.map(row);
  return h("section", { class: "card" + (sel.length > 0 ? " has-bulk" : ""), id: "dict-library" },
    h("h2", { style: "margin-top:0" }, t("Słowniki w panelu")),
    list.length === 0
      ? h("p", { class: "muted" }, t("Nic tu jeszcze nie ma. „Dodaj słownik” pobierze go z katalogu albo wgra Twój plik."))
      : [noc.length > 0 && h("p", { class: "muted small dnoc" },
          t("Bez zgody na słowniki: %1. Zgodę daje się na czytniku: %2 → Zgody → Synchronizuj słowniki.", noc.map(d => d.name).join(", "), MENU_PATH)),
        h("div", { class: "matrix-wrap" },
          labelCells(h("table", { class: "matrix pmx dense dtable dictmx", "aria-label": t("Słowniki w panelu") }, head, h("tbody", {}, body)))),
        h("p", { class: "muted small dlegend" },
          h("span", {}, dictSrcIcon("katalog"), " " + t("z katalogu")), h("span", {}, dictSrcIcon("upload"), " " + t("wgrany z panelu")),
          devs.length > 0 && active.length > 0 && h("span", {}, t("● jest na czytniku · ○ czeka na synchronizację · ↻ starsza wersja · ⊘ brak zgody"))),
        allDevs.length === 0 && h("p", { class: "muted small" }, t("Nie połączono jeszcze żadnego czytnika — po połączeniu dostanie wszystkie słowniki z panelu (do 150 MB na jedną synchronizację).")),
        allDevs.length > 0 && h("p", { class: "muted small", style: "margin-bottom:0" }, t("Każdy czytnik ze zgodą dostaje wszystkie słowniki z panelu (do 150 MB na jedną synchronizację). Niczego tu nie zmieniasz — zgodę daje czytnik.")),
        // A dark bar at the bottom of the window (an overlay, nothing shifts) also says what will happen after deletion.
        sel.length > 0 && h("div", { class: "dbulk", id: "dict-bulk", role: "region", "aria-label": t("Zaznaczone słowniki") },
          h("span", { class: "dbulk-t" }, h("b", {}, t("Zaznaczono %1", sel.length)), " — " + t("czytniki usuną te pliki (tylko od koligilo) przy najbliższej synchronizacji")),
          h("button", { type: "button", class: "linkbtn", onclick: () => { S.dictSel.clear(); render(); } }, t("Wyczyść")),
          h("button", { type: "button", class: "danger", id: "b-dict-del", onclick: () => deleteDicts(sel) }, t("Usuń zaznaczone")))]);
}

// Catalog as a table (TASK-60, TASK-61, TASK-58): rows grouped by language pair (header "łaciński → angielski" as in "Słowniki w panelu"),
// in the row ☐ · Słownik · Hasła · Źr. (origin monogram: K = KOReader, W = WikDict, kd = koreader-dicts; legend under the table).
// The download state stays under the name, and "pobrany" (downloaded) is a badge (after the name).
const ORIGIN_MONO = { koreader: "K", wikdict: "W", "koreader-dicts": "kd" };
function dictCatalogRow(c, have, job, maxEntries) {
  const busy = job && job.state !== "błąd", failed = job && job.state === "błąd";
  const origin = (Dicts.ORIGINS.find(o => o[0] === c.origin) || [0, c.origin])[1];
  const id = "dp-" + c.id;
  return h("tr", { class: "dcat" + (S.dictPick.has(c.id) && !busy ? " sel" : ""), "data-dict": c.id },
    h("td", { class: "ctr" }, h("input", { type: "checkbox", id, checked: S.dictPick.has(c.id) && !busy, disabled: busy, "aria-label": t("Zaznacz: %1", c.name),
      onchange: ev => { if (ev.target.checked) S.dictPick.add(c.id); else S.dictPick.delete(c.id); render(); document.getElementById(id)?.focus(); } })),
    h("td", { class: "dname", title: c.license ? t("Licencja: %1", c.license) : null },
      h("b", {}, c.name), have && h("span", { class: "badge" }, " " + t("pobrany")),
      busy && h("div", { class: "small", role: "status" },
        job.state === "pobieranie" && job.total > 0 && h("progress", { max: job.total, value: job.done, "aria-label": t("Pobieranie: %1", c.name), style: "width:10em;margin-right:8px" }),
        Dicts.jobText(job, fmtSize)),
      failed && h("div", { class: "err small", role: "alert" }, t("Nie udało się: %1", job.error) + " ",
        h("button", { type: "button", class: "linkbtn", onclick: () => startDictJobs([c]) }, t("Spróbuj ponownie")))),
    h("td", { class: "num" }, c.entries > 0
      ? h("div", { class: "dnum", title: hasWords(c.entries) }, h("span", { class: "dn1" }, Dicts.shortCount(c.entries)), h("i", { class: "dbar", style: `width:${Dicts.logBar(c.entries, maxEntries)}%` }))
      : h("span", { class: "muted" }, "—")),
    h("td", { class: "ctr" }, h("span", { class: "mg", title: origin, role: "img", "aria-label": origin }, ORIGIN_MONO[c.origin] || "?")));
}

// Multi-language choice (TASK-58): a field with chips and suggestions. Within one field languages add up
// (Polish OR English), and "z" and "na" (from and to) combine as a product. Suggestions of one field show only languages
// that pair with those chosen in the other; chosen ones that stop having a pair are removed.
const dictLangSet = which => which === "in" ? S.dictIn : S.dictOut;
function dictLangOptions(cat, which) {
  const other = dictLangSet(which === "in" ? "out" : "in");
  const key = which === "in" ? "lang_in" : "lang_out";
  return Dicts.langCounts(other.length ? Dicts.filterCatalog(cat, which === "in" ? { outL: other } : { inL: other }) : cat, key);
}
function dictLangPrune(cat, which) {
  const have = new Set(dictLangOptions(cat, which).map(([code]) => code));
  const kept = dictLangSet(which).filter(code => have.has(code));
  if (which === "in") S.dictIn = kept; else S.dictOut = kept;
}
function dictLangSuggest(cat, which) {
  const q = Dicts.fold(S.dictLangQ[which]), mine = new Set(dictLangSet(which));
  return dictLangOptions(cat, which).filter(([code]) => !mine.has(code) && (!q || Dicts.fold(langName(code)).includes(q) || code.includes(q)))
    .slice(0, q ? 12 : 8);
}
function dictLangRefocus(which) { const el = document.getElementById("f-dict-" + which); if (el) { el.focus({ preventScroll: true }); el.setSelectionRange(el.value.length, el.value.length); } }
function dictLangApply(cat, which, codes) {
  if (which === "in") S.dictIn = codes; else S.dictOut = codes;
  dictLangPrune(cat, which === "in" ? "out" : "in");
  S.dictShown = DICT_PAGE;
}
function dictLangField(cat, which) {
  const label = which === "in" ? t("Z języka") : t("Na język"), id = "f-dict-" + which;
  const mine = dictLangSet(which), open = S.dictLangOpen === which;
  const sug = open ? dictLangSuggest(cat, which) : [];
  const hi = Math.min(S.dictLangHi, Math.max(0, sug.length - 1));
  const add = code => { dictLangApply(cat, which, [...dictLangSet(which), code]); S.dictLangQ[which] = ""; S.dictLangHi = 0; render(); dictLangRefocus(which); };
  const drop = code => { dictLangApply(cat, which, dictLangSet(which).filter(c => c !== code)); render(); dictLangRefocus(which); };
  return h("div", { class: "langfield", "data-lang": which },
    h("label", { class: "lab2", for: id }, label),
    h("div", { class: "tagbox" + (open ? " focus" : "") },
      mine.map(code => h("span", { class: "lchip" }, langName(code),
        h("button", { type: "button", "aria-label": t("Usuń język: %1", langName(code)), onclick: () => drop(code) }, "×"))),
      h("input", { type: "text", id, class: "langin", autocomplete: "off", role: "combobox", "aria-expanded": String(open && sug.length > 0),
        "aria-controls": "dict-sug-" + which, "aria-activedescendant": open && sug.length ? `dsug-${which}-${sug[hi][0]}` : null,
        placeholder: which === "in" || mine.length ? t("dodaj język…") : t("dowolny — wpisz, żeby zawęzić"), value: S.dictLangQ[which],
        onclick: () => { if (S.dictLangOpen !== which) { S.dictLangOpen = which; S.dictLangHi = 0; render(); dictLangRefocus(which); } },
        oninput: ev => { S.dictLangQ[which] = ev.target.value; S.dictLangOpen = which; S.dictLangHi = 0; render(); dictLangRefocus(which); },
        onkeydown: ev => {
          if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
            ev.preventDefault();
            S.dictLangOpen = which;
            S.dictLangHi = sug.length ? (hi + (ev.key === "ArrowDown" ? 1 : sug.length - 1)) % sug.length : 0;
            render(); dictLangRefocus(which);
          } else if (ev.key === "Enter") {
            ev.preventDefault();
            if (open && sug.length) add(sug[hi][0]);
          } else if (ev.key === "Backspace" && !ev.target.value && mine.length) {
            drop(mine[mine.length - 1]);
          } else if (ev.key === "Tab") { S.dictLangOpen = null; }
        } })),
    open && h("div", { class: "sugg", id: "dict-sug-" + which, role: "listbox", "aria-label": t("%1: podpowiedzi", label) },
      sug.length === 0 ? h("div", { class: "muted small" }, S.dictLangQ[which] ? t("Nic nie pasuje do wpisanego tekstu.") : t("Brak więcej języków do wyboru."))
        : sug.map(([code, n], i) => h("div", { class: "opt" + (i === hi ? " on" : ""), role: "option", id: `dsug-${which}-${code}`, "aria-selected": String(i === hi),
          onmousedown: ev => { ev.preventDefault(); add(code); } },
          h("span", {}, langName(code)), h("span", { class: "muted" }, String(n))))));
}

function dictFilterBar(cat) {
  return h("div", {},
    h("div", { class: "row langrow" }, dictLangField(cat, "in"), dictLangField(cat, "out")),
    h("div", { class: "row", style: "gap:8px;flex-wrap:wrap;margin:6px 0 10px" },
      h("input", { type: "search", id: "f-dictq", "aria-label": t("Szukaj słownika"), placeholder: t("Szukaj słownika, języka…"), value: S.dictQ, style: "flex:1 1 14em",
        oninput: ev => {
          const pos = ev.target.selectionStart;
          S.dictQ = ev.target.value; S.dictShown = DICT_PAGE; render();
          const el = document.getElementById("f-dictq");
          if (el) { el.focus(); el.setSelectionRange(pos, pos); }
        } }),
      h("select", { id: "f-dict-origin", "aria-label": t("Pochodzenie"), onchange: ev => { S.dictOrigin = ev.target.value; S.dictShown = DICT_PAGE; render(); document.getElementById("f-dict-origin")?.focus(); } },
        h("option", { value: "" }, t("Każde pochodzenie")),
        Dicts.ORIGINS.map(([id, label]) => h("option", { value: id, selected: id === S.dictOrigin }, label))),
      h("label", { class: "row", style: "font-weight:400;gap:4px" },
        h("input", { type: "checkbox", id: "f-dict-only", checked: S.dictOnly, onchange: ev => { S.dictOnly = ev.target.checked; S.dictShown = DICT_PAGE; render(); document.getElementById("f-dict-only")?.focus(); } }),
        t("tylko pobrane"))));
}

// Groups by language pair (TASK-58): group order = first occurrence in the list (already sorted), in a group the same order.
function dictPairGroups(list) {
  const by = new Map();
  for (const c of list) {
    const key = c.lang_in + "\u0000" + c.lang_out;
    if (!by.has(key)) by.set(key, { label: c.lang_in === c.lang_out ? langName(c.lang_in) + " · " + t("jednojęzyczny") : langName(c.lang_in) + " → " + langName(c.lang_out), items: [] });
    by.get(key).items.push(c);
  }
  return [...by.values()];
}
// Selected in the catalog, excluding those that are being downloaded right now.
const dictPicks = () => (S.dictCat || []).filter(c => S.dictPick.has(c.id) && !(S.dictJobs[c.id] && S.dictJobs[c.id].state !== "błąd"));

function dictCatalogPane(inSheet) {
  const cat = S.dictCat;
  if (!cat) return h("p", { class: "loading" }, t("Wczytuję katalog…"));
  const haveIds = new Set((S.dicts || []).filter(d => d.source === "katalog").map(d => d.source_ref));
  const filtered = !!(S.dictQ || S.dictIn.length || S.dictOut.length || S.dictOrigin || S.dictOnly);
  // Without a filter we do not draw 1.7 thousand entries in language-code order (the first would be Afar and Abkhazian):
  // first a language choice, then the list from the largest dictionary.
  const hits = filtered ? Dicts.sortCatalog(Dicts.filterCatalog(cat, { q: S.dictQ, inL: S.dictIn, outL: S.dictOut, origin: S.dictOrigin, only: S.dictOnly }, haveIds, langName), S.dictSort) : [];
  const maxEntries = Math.max(0, ...hits.map(c => c.entries || 0));
  const shown = hits.slice(0, S.dictShown);
  const langs = new Set(); for (const c of cat) { langs.add(c.lang_in); langs.add(c.lang_out); }
  return h(inSheet ? "div" : "section", { class: inSheet ? "" : "card" },
    !inSheet && h("h2", { style: "margin-top:0" }, t("Katalog słowników")),
    h("p", { class: "muted small", style: "margin-top:0" }, t("Lista pochodzi z KOReadera; pliki pobiera Twój serwer w chwili kliknięcia — wersje „latest” mogą się zmienić; serwer sprawdza format i nie instaluje plików .lua ani innych spoza słownika."), " ",
      h("button", { type: "button", class: "linkbtn", onclick: () => showHow("dicts") }, t("Jak to działa ›"))),
    dictFilterBar(cat),
    h("p", { class: "muted small", id: "dict-count", role: "status" },
      filtered ? t("Pasuje %1 z %2", fmtCount(hits.length), fmtCount(cat.length)) : t("%1 słowników w %2 językach", fmtCount(cat.length), fmtCount(langs.size)),
      filtered && h("button", { type: "button", class: "linkbtn", style: "margin-left:8px",
        onclick: () => { S.dictQ = ""; S.dictIn = []; S.dictOut = []; S.dictLangOpen = null; S.dictLangQ = { in: "", out: "" }; S.dictOrigin = ""; S.dictOnly = false; S.dictShown = DICT_PAGE; render(); } }, t("Wyczyść filtry"))),
    filtered && hits.length > 1 && h("div", { class: "dseg", role: "group", "aria-label": t("Kolejność") },
      [["size", t("Największe")], ["name", "A–Z"]].map(([k, label]) => h("button", { type: "button", id: "b-dsort-" + k, "aria-pressed": String(S.dictSort === k),
        onclick: () => { S.dictSort = k; S.dictShown = DICT_PAGE; render(); document.getElementById("b-dsort-" + k)?.focus(); } }, label))),
    !filtered ? h("p", { class: "muted", id: "dict-prompt" }, t("Wybierz języki „z” albo „na” (możesz kilka) albo wpisz nazwę — pokażę pasujące słowniki, największe pierwsze."))
      : hits.length === 0 ? h("p", { class: "muted" }, t("Nic nie pasuje do filtrów."))
      : [h("div", { class: "matrix-wrap" }, labelCells(h("table", { class: "matrix pmx dense dtable dcattable", "aria-label": t("Katalog słowników") },
          h("thead", {}, h("tr", {}, h("th", { scope: "col", class: "ctr" }, h("span", { class: "sr" }, t("Zaznacz"))), h("th", { scope: "col", class: "dname" }, t("Słownik")),
            h("th", { scope: "col", class: "num" }, t("Hasła")), h("th", { scope: "col", class: "ctr", title: t("Skąd pochodzi pozycja katalogu") }, t("Źr.")))),
          h("tbody", {}, dictPairGroups(shown).flatMap(g => [
            h("tr", { class: "grp" }, h("th", { colspan: 4, scope: "colgroup" }, g.label, h("span", {}, `${g.items.length} ${tp(g.items.length, "słownik", "słowniki", "słowników")}`))),
            ...g.items.map(c => dictCatalogRow(c, haveIds.has(c.id), S.dictJobs[c.id], maxEntries))]))))),
        h("p", { class: "muted small dlegend" }, Dicts.ORIGINS.map(([id, label]) => h("span", {}, h("span", { class: "mg" }, ORIGIN_MONO[id]), " " + label)))],
    hits.length > shown.length && h("p", {},
      h("button", { type: "button", id: "b-dict-more", onclick: () => { S.dictShown += DICT_PAGE; render(); } },
        t("Pokaż więcej (%1 %2)", fmtCount(hits.length - shown.length), tp(hits.length - shown.length, "została", "zostały", "zostało")))));
}

// Dictionary x reader matrix (TASK-58): ● present · ○ waiting for sync · ↻ different version · ⊘ reader without consent.
// You change nothing here - consent for dictionaries is given only by the reader (koligilo menu -> Zgody).
const DICT_CELL = {
  ok: ["●", t("jest na czytniku")], missing: ["○", t("czeka na synchronizację")],
  stale: ["↻", t("czytnik ma starszą wersję")], "no-consent": ["⊘", t("brak zgody na słowniki")],
};
// "Dodaj słownik" sheet (TASK-58): a catalog with filters and a multi-dictionary choice; the task bar is visible in it too,
// because the sheet covers the page and downloading starts from here. It stays open after "Pobierz zaznaczone".
function openDictSheet() { S.dictSheet = true; S.dictTab = "cat"; render(); document.getElementById("f-dictq")?.focus(); }
function closeDictSheet() { S.dictSheet = false; S.dictLangOpen = null; S.dictTab = "cat"; render(); document.getElementById("b-dict-add")?.focus(); }
// Source choice (TASK-58): two tiles as formerly in the "Dodaj wtyczkę" sheet.
const DICT_TABS = [["cat", t("Z katalogu"), "dtab-cat", t("Lista słowników z KOReadera.")], ["wlasny", t("Własny plik"), "dtab-wlasny", t("Masz archiwum albo pliki StarDict.")]];
function dictSrcTiles() {
  const go = id => { if (S.dictTab === id) return; S.dictTab = id; S.dictLangOpen = null; render(); document.getElementById(DICT_TABS.find(tb => tb[0] === id)[2])?.focus(); };
  return h("div", { class: "shtiles", role: "group", "aria-label": t("Skąd wziąć słownik") },
    DICT_TABS.map(([id, label, tid, hint]) => h("button", { type: "button", id: tid, class: "shtile" + (S.dictTab === id ? " on" : ""),
      "aria-pressed": String(S.dictTab === id), onclick: () => go(id) }, h("b", {}, label), h("span", { class: "muted small" }, hint))));
}
// Fixed sheet footer (TASK-58): "Zaznaczono N · Pobierz zaznaczone (N) · Zamknij" always at the bottom, the list scrolls by itself.
function dictSheetFoot() {
  const picks = dictPicks(), n = picks.length;
  return h("footer", { class: "sheet-foot dsheet-foot", id: "dict-multi" },
    h("div", { class: "row" },
      h("span", { class: "grow shsum", role: "status" }, h("b", {}, n > 0 ? t("Zaznaczono %1", n) : t("Nic nie zaznaczono")),
        h("span", { class: "muted small" }, " · " + (n > 0 ? t("rozmiar poznasz po pobraniu; serwer pobiera po dwa naraz") : t("Zaznacz słowniki na liście."))),
        n > 0 && [" ", h("button", { type: "button", class: "linkbtn", onclick: () => { S.dictPick.clear(); render(); } }, t("Wyczyść"))]),
      h("button", { type: "button", class: "primary", id: "b-dict-pick-go", disabled: n === 0, onclick: () => startDictJobs(picks) }, n > 0 ? t("Pobierz zaznaczone (%1)", n) : t("Pobierz zaznaczone")),
      h("button", { type: "button", onclick: closeDictSheet }, t("Zamknij"))));
}
function dictSheet() {
  const bar = dictJobBar(true);
  return h("div", { class: "sheet-back", onmousedown: ev => { if (ev.target === ev.currentTarget) closeDictSheet(); } },
    h("div", { class: "sheet addsheet tall", role: "dialog", "aria-modal": "true", "aria-labelledby": "dsheet-title" },
      h("header", { class: "sheet-head" },
        h("h2", { id: "dsheet-title" }, t("Dodaj słownik")),
        h("button", { type: "button", id: "dsh-close", "aria-label": t("Zamknij"), onclick: closeDictSheet }, "×")),
      bar && h("div", { class: "sheet-src" }, bar),
      dictSrcTiles(),
      h("div", { class: "sheet-body" }, S.dictTab === "wlasny" ? dictOwnTab() : dictCatalogPane(true)),
      S.dictTab !== "wlasny" && dictSheetFoot()));
}

function dictsTab() {
  const dicts = S.dicts || [];
  const active = dicts.filter(d => d.active && d.approved);
  return h("div", {},
    dictJobBar(false),
    dictLibrary(dicts, active),
    S.dictSheet && dictSheet());
}

const TABS = VIEWS.map(v => v[0]); // Alt+1…7 and navigation entries
const HASH_TABS = [...TABS.filter(v => v !== "zawartosc"), ...CONTENT_IDS];

function showTab(id) {
  if (id === "zawartosc") id = S.lastContent || "wtyczki";
  if (CONTENT_IDS.includes(id)) S.lastContent = id;
  const changed = S.tab !== id;
  S.tab = id;
  history.replaceState(null, "", "#" + id);
  if (changed) { app.scrollTop = 0; S.devEdit = null; S.devMenu = null; S.addReader = null; S.rvMsg = null; S.usbMsg = null; S.addSheet = null; S.dictSheet = false; S.dictTab = "cat"; S.srvMsg = null; }
  if (id === "konta" || id === "wtyczki" || id === "czcionki" || id === "slowniki") return refresh();
  render();
}

// The old #galeria hash (the former separate navigation entry) -> "Wtyczki" with the
// "Dodaj wtyczkę" sheet open on the gallery (TASK-19, TASK-33).
// "Przejdź do treści" (skip to content): focus on the content without changing the #view in the address (the address keeps the current tab)
document.querySelector(".skip")?.addEventListener("click", ev => { ev.preventDefault(); app.focus(); });
if (location.hash === "#galeria") { S.tab = "wtyczki"; S.addSheet = newSheet("galeria"); }
else if (HASH_TABS.includes(location.hash.slice(1)) || location.hash === "#ustawienia") S.tab = location.hash.slice(1);
else if (location.hash === "#zawartosc") S.tab = "wtyczki";

// A click outside the language field closes the suggestions (we do not use blur: render() replaces the DOM and would break focus).
document.addEventListener("click", ev => {
  if (S.dictLangOpen && !ev.target.closest(".langfield")) { S.dictLangOpen = null; render(); }
});

// Shortcuts: Alt+1…9 - views; "/" - gallery search (the "Dodaj wtyczkę" sheet); Esc - closes the sheet; Tab cycles within the sheet.
document.addEventListener("keydown", ev => {
  const inNav = document.getElementById("nav").contains(ev.target);
  const navReady = !document.getElementById("shell").classList.contains("bare");
  const digit = /^Digit([1-9])$/.exec(ev.code);
  if (navReady && ev.altKey && !ev.ctrlKey && !ev.metaKey && digit && TABS[digit[1] - 1]) {
    ev.preventDefault();
    showTab(TABS[digit[1] - 1]);
    return;
  }
  const dsheet = S.dictSheet && S.tab === "slowniki";
  const asheet = S.state && addSheetOpen();
  if (dsheet && S.dictLangOpen && ev.key === "Escape") {
    ev.preventDefault();
    const w = S.dictLangOpen; S.dictLangOpen = null; render(); document.getElementById("f-dict-" + w)?.focus();
    return;
  }
  if (!document.querySelector("dialog[open]") && (dsheet || asheet || (S.addSheet && S.tab === "wtyczki"))) {
    if (ev.key === "Escape" && (dsheet || asheet || !S.addSheet.busy)) { ev.preventDefault(); if (asheet) closeAddReader(); else if (dsheet) closeDictSheet(); else closeAddSheet(); return; }
    if (ev.key === "Tab") {
      const sheet = document.querySelector(".sheet");
      const f = sheet ? [...sheet.querySelectorAll('button:not([disabled]), input:not([disabled]), select:not([disabled]), a[href]')] : [];
      if (f.length) {
        const first = f[0], last = f[f.length - 1], at = document.activeElement;
        if (!sheet.contains(at) || (ev.shiftKey && at === first)) { ev.preventDefault(); (ev.shiftKey ? last : first).focus(); }
        else if (!ev.shiftKey && at === last) { ev.preventDefault(); first.focus(); }
      }
      return;
    }
  }
  const tg = ev.target, editing = tg.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(tg.tagName);
  if (navReady && ev.key === "?" && !editing && !ev.altKey && !ev.ctrlKey && !ev.metaKey) {
    ev.preventDefault();
    openKeys();
    return;
  }
  if (navReady && ev.key === "/" && !editing && !ev.altKey && !ev.ctrlKey && !ev.metaKey) {
    ev.preventDefault();
    // "Wtyczki" -> the "Dodaj wtyczkę" sheet on the gallery; refresh() returns
    // a promise - the search field is in the DOM only after it.
    const need = S.tab !== "wtyczki" || !S.addSheet || S.addSheet.src !== "galeria";
    S.tab = "wtyczki";
    history.replaceState(null, "", "#wtyczki");
    if (need) S.addSheet = newSheet("galeria");
    Promise.resolve(need ? refresh() : null)
      .then(() => document.getElementById("f-galq")?.focus());
    return;
  }
  if (inNav && ["ArrowDown", "ArrowUp", "ArrowRight", "ArrowLeft", "Home", "End"].includes(ev.key)) {
    const items = [...document.querySelectorAll("#nav .nav-item")];
    const i = items.indexOf(document.activeElement);
    const next = { ArrowDown: i + 1, ArrowRight: i + 1, ArrowUp: i - 1, ArrowLeft: i - 1, Home: 0, End: items.length - 1 }[ev.key];
    items[(next + items.length) % items.length]?.focus();
    ev.preventDefault();
  }
});

(async () => {
  await detectMode();
  await refresh();
  if (S.addSheet) document.getElementById("f-galq")?.focus();
  // app updates (TASK-76): a background check, does not block the panel; the server keeps the result for 6 hours
  if (S.mode === "desktop") { updLoad(); setInterval(() => { if (!S.upd || S.upd.enabled) updLoad(); }, 30 * 60 * 1000); }
  // pairing requests appear by themselves - we poll every 3 s, but do not
  // re-render when the user is typing in a form
  setInterval(() => {
    const typing = document.activeElement && document.activeElement.tagName === "INPUT"
      && document.activeElement.type !== "checkbox";
    // on the accounts tab and on the "Wtyczki" tabs (except "Ustawienia wtyczek") we do not refresh
    // in the background - forms and device/version choices change only after a save.
    // "Ustawienia wtyczek" (like "Ustawienia czytników") do refresh: the whole edit state
    // is in S (S.pad.drafts), and the value can change from another reader.
    // In "Ustawienia czytników" and "Ustawienia wtyczek" we do not take focus from the control (keyboard)
    const focusedCtl = S.tab === "wspolne" && document.activeElement !== app && app.contains(document.activeElement);
    if (!typing && !focusedCtl && !S.busy && !S.srvBusy && !S.pad.busy
      && S.tab !== "konta" && S.tab !== "wtyczki") refresh({ background: true });
    else pollPending();
  }, 3000);
})();

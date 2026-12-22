// StarDict dictionaries in the panel (TASK-55, PC-020). Pure logic of the "Słowniki" tab --
// no DOM, tested in node (tests/dicts_test.js), in the style of padmap.js.
//
// The catalog (GET /api/admin/dict-catalog) has about 1.7k entries from the KOReader list,
// so filtering and filter counters are computed here, and the view draws only one page.
"use strict";

// In node (tests) the page does not load i18n.js -- without a catalog t() returns the Polish key.
if (typeof t === "undefined" && typeof require !== "undefined") require("./i18n.js");

const Dicts = (() => {
  const ORIGINS = [["koreader", "KOReader"], ["wikdict", "WikDict"], ["koreader-dicts", "koreader-dicts"]];

  // Search ignoring case and diacritics ("zolc" finds "żółć").
  // "ł" and "ø" do not decompose in NFD, so they are handled separately.
  const fold = s => String(s || "").normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/ł/g, "l").replace(/ø/g, "o");

  // The text we search in: name, language codes and their names (if a names function is given).
  function haystack(c, langName) {
    return fold([c.name, c.folder, c.lang_in, c.lang_out, c.license, c.origin,
      langName ? langName(c.lang_in) : "", langName ? langName(c.lang_out) : ""].join(" "));
  }

  // Language in the filter: empty (""/[]) = any, string = that one, array = any of them (TASK-58).
  const langOk = (want, code) => !want || (Array.isArray(want) ? !want.length || want.includes(code) : want === code);

  // Catalog filter. f: {q, inL, outL, origin, only}; inL/outL are a code or a list of codes (union within one
  // filter, intersection between "from" and "to"); only = downloaded only (haveIds: Set of ids).
  // Catalog order is preserved (the server sorts by language pair and name).
  function filterCatalog(cat, f, haveIds, langName) {
    const words = fold(f.q).split(/\s+/).filter(Boolean);
    return cat.filter(c => {
      if (!langOk(f.inL, c.lang_in) || !langOk(f.outL, c.lang_out)) return false;
      if (f.origin && c.origin !== f.origin) return false;
      if (f.only && !(haveIds && haveIds.has(c.id))) return false;
      if (!words.length) return true;
      const hay = haystack(c, langName);
      return words.every(w => hay.includes(w));
    });
  }

  // Result from largest (headword count), then by name -- the catalog order is by language codes,
  // so the first screen without sorting is Afar and Abkhaz (TASK-58). Does not modify the input array.
  const bySize = list => [...list].sort((a, b) => (b.entries || 0) - (a.entries || 0) || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));

  // A-Z sorting by name (ignoring diacritics and case, TASK-60); the second mode next to bySize. Does not modify the input.
  const byName = list => [...list].sort((a, b) => { const x = fold(a.name), y = fold(b.name); return x < y ? -1 : x > y ? 1 : 0; });
  const sortCatalog = (list, mode) => mode === "name" ? byName(list) : bySize(list);

  // Language pair of a dictionary from the panel (TASK-60): the server does not store it, but a catalog dictionary points to the entry
  // via source_ref. An uploaded file has no language -- returns null.
  function dictLangs(d, catById) {
    if (!d || d.source !== "katalog" || !d.source_ref || !catById) return null;
    const c = catById.get(d.source_ref);
    return c ? { a: c.lang_in, b: c.lang_out } : null;
  }

  // Library groups by main language, i.e. the "from" headword language (TASK-61): groups A-Z by language name (nameOf: code -> name),
  // within a group dictionaries A-Z by title, and dictionaries with no known language (uploaded) in a separate group at the end (code: null).
  function groupByLang(list, catById, nameOf) {
    const title = d => d.title || d.name;
    const by = new Map();
    for (const d of list) {
      const l = dictLangs(d, catById), code = l ? l.a : null;
      if (!by.has(code)) by.set(code, []);
      by.get(code).push(d);
    }
    const cmp = (x, y) => String(x).localeCompare(String(y), "pl");
    return [...by].map(([code, items]) => ({ code, name: code === null ? null : nameOf(code), items: items.sort((x, y) => cmp(title(x), title(y))) }))
      .sort((g, h) => g.code === null ? 1 : h.code === null ? -1 : cmp(g.name, h.name));
  }

  // Headword count shortened to an order of magnitude: "1,6 tys.", "10,8 tys.", "354 tys.", "1,5 mln".
  function shortCount(n) {
    n = Number(n) || 0;
    if (n < 1000) return String(n);
    // The decimal separator is part of the translation: t(",") -> "," (pl) or "." (en).
    const dec = x => x.replace(".", t(","));
    if (n < 100000) return t("%1 tys.", dec((n / 1000).toFixed(1).replace(/\.0$/, "")));
    if (n < 1000000) return t("%1 tys.", Math.round(n / 1000));
    return t("%1 mln", dec((n / 1000000).toFixed(2).replace(/0$/, "").replace(/\.0$/, "")));
  }

  // Width of the headword-count bar in % (TASK-60): logarithmic scale, because the largest dictionary can be 100x bigger
  // than a typical one; the smallest gets at least 8%, so the bar is visible.
  function logBar(n, max) {
    if (!(n > 0) || !(max > 1)) return 8;
    return Math.max(8, Math.min(100, Math.round(100 * Math.log10(Math.max(n, 1)) / Math.log10(max))));
  }

  // Counters for language pickers: code -> number of entries, descending, then by code.
  function langCounts(cat, key) {
    const m = new Map();
    for (const c of cat) m.set(c[key], (m.get(c[key]) || 0) + 1);
    return [...m].sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : 1));
  }

  // Reader state relative to the target (active, accepted dictionaries from the panel).
  // dev: {dicts_allowed, dict_inventory:[{name,sha256}], dict_report_at}
  function deviceState(dev, active) {
    const reported = !!dev.dict_report_at && !String(dev.dict_report_at).startsWith("0001");
    const inv = new Map((dev.dict_inventory || []).map(x => [x.name, x.sha256]));
    const missing = [], stale = [];
    let have = 0;
    for (const d of active) {
      if (!inv.has(d.name)) missing.push(d.name);
      else if (inv.get(d.name) !== d.sha256) stale.push(d.name);
      else have++;
    }
    let kind;
    if (!dev.dicts_allowed) kind = "no-consent";
    else if (!active.length) kind = "empty";
    else if (!reported) kind = "waiting";
    else if (have === active.length) kind = "ok";
    else kind = "partial";
    return { kind, have, total: active.length, missing, stale, reported };
  }

  // Cell of the "dictionary x reader" matrix (TASK-58): ok | stale | missing | no-consent.
  // dev.dict_inventory is a list of {name, sha256} reported by the reader; d is a dictionary from the panel.
  function cellState(dev, d) {
    if (!dev.dicts_allowed) return "no-consent";
    const got = (dev.dict_inventory || []).find(x => x.name === d.name);
    if (!got) return "missing";
    return got.sha256 === d.sha256 ? "ok" : "stale";
  }

  // Download job from the server: progress text ("pobieranie 12,3 z 45,6 MB (27%)").
  function jobText(job, fmtSize) {
    if (!job) return "";
    if (job.state === "przetwarzanie") return t("przetwarzanie…");
    if (job.state === "błąd") return job.error || t("błąd");
    if (job.total > 0) return t("pobieranie %1 z %2 (%3%)", fmtSize(job.done), fmtSize(job.total), Math.min(100, Math.floor(100 * job.done / job.total)));
    return job.done > 0 ? t("pobieranie %1", fmtSize(job.done)) : t("pobieranie…");
  }

  // The job is still running (an error is a final state -- no need to poll it).
  const running = jobs => Object.values(jobs || {}).some(j => j.state !== "błąd");

  // Which of the just-finished jobs succeeded: they were in the previous state (running),
  // and now they are not. Returns the id (the view composes the message from the dictionary list).
  function finished(prev, next) {
    return Object.keys(prev || {}).filter(id => prev[id].state !== "błąd" && !(next || {})[id]);
  }

  return { ORIGINS, fold, filterCatalog, bySize, byName, sortCatalog, dictLangs, groupByLang, shortCount, logBar, langCounts, deviceState, cellState, jobText, running, finished };
})();

if (typeof module !== "undefined") module.exports = Dicts;

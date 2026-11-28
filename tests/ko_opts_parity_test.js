// TASK-67: web/koreader_opts_en.js (oryginalne angielskie napisy KOReadera) musi mieć
// DOKŁADNIE ten sam kształt co web/koreader_opts.js (pl): te same sekcje, opcje, klucze,
// wartości, domyślne, długości tablic help/labels/flags/tweaks — różnią się tylko napisy.
// Obie mapy generuje scripts/koreader-opts.sh z tego samego tagu.
"use strict";
const PL = require("../web/koreader_opts.js");
const EN = require("../web/koreader_opts_en.js");

let fails = 0;
const fail = msg => { fails++; console.error("BŁĄD: " + msg); };
const ok = (name, cond) => { if (!cond) fail(name); };

// Pola napisowe, które NIE zależą od języka (identyfikatory, jednostki, CSS) — muszą być równe.
const SAME_STR = new Set(["id", "key", "file", "kind", "section", "k", "unit", "css", "version", "l10n"]);
// Gałęzie w całości niezależne od języka (podgląd strony: arkusz crengine, czcionki, stopka).
const SAME_TREE = new Set(["preview"]);

const typeOf = v => (Array.isArray(v) ? "array" : v === null ? "null" : typeof v);

// Porównanie strukturalne. Napisy wolno różnić się tylko poza SAME_STR/SAME_TREE.
function cmp(a, b, path, strict) {
  const ta = typeOf(a), tb = typeOf(b);
  if (ta !== tb) return fail(`${path}: typ ${ta} ≠ ${tb}`);
  if (ta === "array") {
    if (a.length !== b.length) return fail(`${path}: długość ${a.length} ≠ ${b.length}`);
    a.forEach((x, i) => cmp(x, b[i], `${path}[${i}]`, strict));
  } else if (ta === "object") {
    const ka = Object.keys(a).sort(), kb = Object.keys(b).sort();
    if (ka.join(",") !== kb.join(",")) return fail(`${path}: klucze {${ka}} ≠ {${kb}}`);
    for (const k of ka) cmp(a[k], b[k], `${path}.${k}`, strict || SAME_TREE.has(k) || SAME_STR.has(k));
  } else if (ta === "string") {
    if (strict && a !== b) fail(`${path}: napis niezależny od języka różni się: ${JSON.stringify(a).slice(0, 60)} ≠ ${JSON.stringify(b).slice(0, 60)}`);
  } else if (a !== b) {
    fail(`${path}: ${JSON.stringify(a)} ≠ ${JSON.stringify(b)}`);
  }
}

const { generated: gPl, ...restPl } = PL;
const { generated: gEn, ...restEn } = EN;
ok("oba pliki mają pole generated", typeof gPl === "string" && typeof gEn === "string");
cmp(restPl, restEn, "KO", false);

// Te same identyfikatory w tej samej kolejności (czytelniejszy komunikat niż ścieżka z indeksem).
ok("sekcje: te same id", PL.sections.map(s => s.id).join() === EN.sections.map(s => s.id).join());
ok("opcje: te same klucze", PL.opts.map(o => o.file + "|" + o.key).join() === EN.opts.map(o => o.file + "|" + o.key).join());
ok("poprawki stylu: te same id", PL.tweaks.map(t => t.id).join() === EN.tweaks.map(t => t.id).join());

// Napisy EN bez polskich liter. Wyjątki (gdyby jakiś napis KOReadera naprawdę je miał)
// wpisuj tu jawnie: ścieżka → powód.
const PL_LETTERS = /[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ]/;
const ALLOW_PL = new Map([]);
function scan(v, path) {
  if (typeof v === "string") {
    if (PL_LETTERS.test(v) && !ALLOW_PL.has(path)) fail(`EN ${path}: polskie litery w ${JSON.stringify(v).slice(0, 80)}`);
  } else if (Array.isArray(v)) v.forEach((x, i) => scan(x, `${path}[${i}]`));
  else if (v && typeof v === "object") for (const k of Object.keys(v)) if (!SAME_TREE.has(k) && k !== "css") scan(v[k], `${path}.${k}`);
}
scan(EN, "KO_EN");

// Kotwice: oryginalne napisy KOReadera, a nie tłumaczenie z polskiego.
const sec = id => (EN.sections.find(s => s.id === id) || {}).label;
ok("EN: sekcja font = Font", sec("font") === "Font");
ok("EN: sekcja layout = Page layout (bez polskiego zastępnika)", sec("layout") === "Page layout");
ok("EN: sekcja tweaks = Style tweaks", sec("tweaks") === "Style tweaks");
const opt = key => EN.opts.find(o => o.key === key) || {};
// KOReader pisze nazwy w dolnym menu wielkimi literami („Font Size”, „Line Spacing”).
ok("EN: copt_font_size = Font Size", opt("copt_font_size").label === "Font Size");
ok("EN: copt_line_spacing = Line Spacing", opt("copt_line_spacing").label === "Line Spacing");
ok("EN: przełącznik ma etykiety off/on", (opt("copt_embedded_css").labels || []).join("/") === "off/on");
ok("EN: przełączniki rozpoznane jak w PL", PL.opts.filter(o => o.kind === "switch").length === EN.opts.filter(o => o.kind === "switch").length
  && EN.opts.some(o => o.kind === "switch"));
ok("PL ≠ EN: napisy faktycznie się różnią", PL.sections.some((s, i) => s.label !== EN.sections[i].label));

if (fails) { console.error(`ko_opts_parity: ${fails} błędów`); process.exit(1); }
console.log(`ko_opts_parity: OK (sekcji ${EN.sections.length}, opcji ${EN.opts.length}, poprawek stylu ${EN.tweaks.length})`);

// TASK-67.2: mechanizm i18n panelu (web/i18n.js) — t, podstawianie %1, tp (pl/en), wykrywanie języka,
// oraz spójność katalogu web/i18n_en.js (brak sierot, brak pustych wartości i wartości równych kluczowi).
// node tests/i18n_web_test.js (z katalogu repo, bez zależności).
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const WEB = path.join(__dirname, "..", "web");
let fail = 0;
const eq = (name, got, want) => {
  if (JSON.stringify(got) !== JSON.stringify(want)) { fail++; console.log(`FAIL ${name}:\n  got  ${JSON.stringify(got)}\n  want ${JSON.stringify(want)}`); }
};
const ok = (name, cond) => { if (!cond) { fail++; console.log("FAIL " + name); } };

// Piaskownica: atrapa window/localStorage/navigator/document; i18n.js ładowany od zera na każdy scenariusz.
function load({ stored, nav, catalog = true } = {}) {
  const store = stored === undefined ? {} : { "koligilo.lang": stored };
  const ctx = {
    navigator: nav === undefined ? undefined : { language: nav },
    localStorage: {
      getItem: k => (k in store ? store[k] : null),
      setItem: (k, v) => { store[k] = v; },
    },
    document: { documentElement: {}, readyState: "complete", querySelectorAll: () => [], addEventListener() {} },
    location: { reload() { ctx.__reloaded = true; } },
    setTimeout: () => 0,
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(fs.readFileSync(path.join(WEB, "i18n.js"), "utf8"), ctx, { filename: "i18n.js" });
  if (catalog) vm.runInContext(fs.readFileSync(path.join(WEB, "i18n_en.js"), "utf8"), ctx, { filename: "i18n_en.js" });
  return { ctx, store };
}

// --- wykrywanie języka ---
eq("zapisany en wygrywa z navigator pl", load({ stored: "en", nav: "pl-PL" }).ctx.I18n.lang(), "en");
eq("zapisany pl wygrywa z navigator en", load({ stored: "pl", nav: "en-US" }).ctx.I18n.lang(), "pl");
eq("navigator pl-PL → pl", load({ nav: "pl-PL" }).ctx.I18n.lang(), "pl");
eq("navigator pl → pl", load({ nav: "pl" }).ctx.I18n.lang(), "pl");
eq("navigator inny → en", load({ nav: "de-DE" }).ctx.I18n.lang(), "en");
eq("navigator en-GB → en", load({ nav: "en-GB" }).ctx.I18n.lang(), "en");
eq("brak navigator → pl", load({}).ctx.I18n.lang(), "pl");
eq("śmieć w localStorage jest ignorowany", load({ stored: "xx", nav: "fr" }).ctx.I18n.lang(), "en");
eq("document.documentElement.lang ustawiony", load({ nav: "en" }).ctx.document.documentElement.lang, "en");
{
  const { ctx, store } = load({ nav: "pl" });
  ctx.I18n.setLang("en");
  eq("setLang zapisuje w localStorage", store["koligilo.lang"], "en");
  ok("setLang przeładowuje stronę", ctx.__reloaded === true);
}
{ // localStorage rzuca wyjątek → nie wywala, dalej działa
  const { ctx } = load({ nav: "en" });
  ctx.localStorage.getItem = () => { throw new Error("zablokowany"); };
  ctx.localStorage.setItem = () => { throw new Error("zablokowany"); };
  let threw = false; try { ctx.I18n.setLang("pl"); } catch { threw = true; }
  ok("setLang odporny na błąd localStorage", !threw);
}

// --- t ---
const pl = load({ nav: "pl" }).ctx, en = load({ nav: "en" }).ctx;
eq("t pl: klucz bez zmian", pl.t("Mój serwer"), "Mój serwer");
eq("t en: brak wpisu → klucz", en.t("Nie ma takiego klucza w katalogu"), "Nie ma takiego klucza w katalogu");
eq("t en: tłumaczenie z I18N_EN", en.t("Ładowanie…"), "Loading…");
eq("t pl: katalog nie jest używany", pl.t("Ładowanie…"), "Ładowanie…");
eq("t pl: podstawianie %1 %2", pl.t("%1 z %2", 3, "x"), "3 z x");
eq("t en: brak katalogu → klucz z podstawieniem", load({ nav: "en", catalog: false }).ctx.t("a %1", 7), "a 7");
eq("t: brak argumentu zostawia placeholder", pl.t("a %1 %2", "x"), "a x %2");
eq("t: %1 bez argumentów nietknięte", pl.t("100%1"), "100%1");
eq("t: 0 jest argumentem", pl.t("n=%1", 0), "n=0");
{ // podstawienie w tłumaczeniu (własny katalog)
  const c = load({ nav: "en" }).ctx;
  c.I18N_EN["Zapisano %1 z %2"] = "Saved %1 of %2";
  eq("t en: podstawianie w tłumaczeniu", c.t("Zapisano %1 z %2", 2, 5), "Saved 2 of 5");
  eq("t en: tłumaczenie z %2 przed %1", (c.I18N_EN["x %1 %2"] = "%2 / %1", c.t("x %1 %2", "a", "b")), "b / a");
}

// --- tp ---
for (const [n, want] of [[0, "many"], [1, "one"], [2, "few"], [4, "few"], [5, "many"], [11, "many"], [12, "many"], [14, "many"],
  [21, "many"], [22, "few"], [24, "few"], [25, "many"], [112, "many"], [122, "few"]]) {
  eq(`tp pl ${n}`, pl.tp(n, "one", "few", "many"), want);
}
{
  const c = load({ nav: "en" }).ctx;
  eq("tp en: brak wpisu → polska forma (1)", c.tp(1, "jabłko", "jabłka", "jabłek"), "jabłko");
  eq("tp en: brak wpisu → polska forma (2)", c.tp(2, "jabłko", "jabłka", "jabłek"), "jabłka");
  eq("tp en: brak wpisu → polska forma (5)", c.tp(5, "jabłko", "jabłka", "jabłek"), "jabłek");
  c.I18N_EN_PL["jabłko"] = ["apple", "apples"];
  eq("tp en: 1 → singular", c.tp(1, "jabłko", "jabłka", "jabłek"), "apple");
  eq("tp en: 2 → plural", c.tp(2, "jabłko", "jabłka", "jabłek"), "apples");
  eq("tp en: 5 → plural", c.tp(5, "jabłko", "jabłka", "jabłek"), "apples");
  eq("tp en: 0 → plural", c.tp(0, "jabłko", "jabłka", "jabłek"), "apples");
  eq("tp en: 22 → plural (nie polska reguła)", c.tp(22, "jabłko", "jabłka", "jabłek"), "apples");
  c.I18N_EN_PL["kot"] = "cat"; // zły kształt (nie tablica) → polska forma
  eq("tp en: wpis nie-tablica → polska forma", c.tp(2, "kot", "koty", "kotów"), "koty");
  // rozdzielone przestrzenie: tablica w I18N_EN nie wpływa na tp, a wpis I18N_EN_PL nie wpływa na t
  c.I18N_EN["pies"] = ["dog", "dogs"];
  eq("tp en: tablica w I18N_EN jest ignorowana", c.tp(2, "pies", "psy", "psów"), "psy");
  eq("t en: tablica w I18N_EN nie jest zwracana", c.t("pies"), "pies");
  eq("t en: wpis tylko w I18N_EN_PL nie tłumaczy t()", c.t("jabłko"), "jabłko");
  c.I18N_EN["czytnik"] = "reader (t)";
  c.I18N_EN_PL["czytnik"] = ["reader (tp)", "readers (tp)"];
  eq("kolizja t/tp: t bierze I18N_EN", c.t("czytnik"), "reader (t)");
  eq("kolizja t/tp: tp bierze I18N_EN_PL", c.tp(3, "czytnik", "czytniki", "czytników"), "readers (tp)");
  eq("tp pl: katalog nie jest używany", pl.tp(2, "jabłko", "jabłka", "jabłek"), "jabłka");
  eq("tp en: brak I18N_EN_PL → polska forma", load({ nav: "en", catalog: false }).ctx.tp(2, "jabłko", "jabłka", "jabłek"), "jabłka");
}

// --- narzędzie kluczy (scripts/i18n-web-keys.js) na małej próbce ---
const K = require(path.join(__dirname, "..", "scripts", "i18n-web-keys.js"));
{
  const js = [
    'const a = t("Zapisano %1 z %2");',
    "const b = t('Cytat \\\"x\\\" i \\n nowa linia \\u0105');",
    "const c = t(`Szablon bez wstawek`);",
    'const d = tp(n + 1, "czytnik", "czytniki", "czytników");',
    'const e = t("czytnik");',
    'const f = x.t("metoda nie jest kluczem");',
    'const g = t(zmienna);',
    'const h = t(`ze ${wstawką}`);',
    'const i = `${t("w szablonie")} ${tp(f(1, 2), "plik", "pliki", "plików")}`;',
    '// t("komentarz")',
    'const r = /t\\("regex"\\)/.test(s) && t("po regexie") + t("Zapisano %1 z %2");',
    'function plPl(n, one, few, many) { return tp(n, one, few, many); }',
  ].join("\n");
  const html = '<p data-i18n="Ładowanie…">x</p>\n<b title="A &amp; B" data-i18n-title="A &amp; B" data-i18n-placeholder="Szukaj">y</b>';
  const { entries, dynamic } = K.extract([{ name: "x.js", text: js }, { name: "i.html", text: html }]);
  const by = (kind, key) => entries.find(e => e.kind === kind && e.key === key);
  eq("keys: liczba wpisów", entries.length, 11);
  ok("keys: escape \\\" \\n \\u0105 w literale '…'", !!by("t", 'Cytat "x" i \n nowa linia ą'));
  ok("keys: szablon bez ${}", !!by("t", "Szablon bez wstawek"));
  eq("keys: tp ma formy", (by("tp", "czytnik") || {}).forms, ["czytnik", "czytniki", "czytników"]);
  ok("keys: t(\"czytnik\") i tp(…czytnik…) to dwa osobne wpisy", !!by("t", "czytnik") && !!by("tp", "czytnik"));
  ok("keys: t w szablonie ${}", !!by("t", "w szablonie"));
  ok("keys: tp z wywołaniem w pierwszym argumencie", !!by("tp", "plik"));
  ok("keys: .t( jest pomijane", !by("t", "metoda nie jest kluczem"));
  ok("keys: komentarz i regex pomijane", !by("t", "komentarz") && !by("t", "regex"));
  ok("keys: klucz po regexie", !!by("t", "po regexie"));
  eq("keys: duplikat to jeden wpis z dwiema refs", (by("t", "Zapisano %1 z %2") || {}).refs, ["x.js:1", "x.js:11"]);
  eq("keys: placeholders = maks. %N", (by("t", "Zapisano %1 z %2") || {}).placeholders, 2);
  eq("keys: nieliteralne t() trafiają do dynamic (zmienna, szablon ze wstawką)", dynamic.map(d => d.ref), ["x.js:7", "x.js:8"]);
  eq("keys: alias plPl (definicja) nie daje ostrzeżenia ani klucza", dynamic.length, 2);
  ok("keys: data-i18n (tekst)", !!by("html", "Ładowanie…") && by("html", "Ładowanie…").refs[0] === "i.html:1");
  ok("keys: data-i18n-title z encją &amp;", !!by("html", "A & B"));
  ok("keys: data-i18n-placeholder", !!by("html", "Szukaj"));
  ok("keys: kontekst niepusty i ≤ 150 znaków", entries.every(e => e.context && e.context.length <= 150));
  // sprawdzanie katalogu
  const cat = { en: { "Zapisano %1 z %2": "Saved %1", "Szukaj": "Search", "Sierota": "Orphan", "Ładowanie…": "" }, pl: { "czytnik": ["reader", "readers"], "pies": ["dog", "dogs"], "plik": "file" } };
  const r = K.checkCatalog(entries, cat, new Set(["w szablonie"]));
  const types = r.problems.map(p => p.type + ":" + p.key).sort();
  ok("check: brakujący klucz wykryty", types.includes("missing:po regexie"));
  ok("check: t(\"czytnik\") brakuje w I18N_EN mimo wpisu w I18N_EN_PL (osobne przestrzenie)",
    r.missing.some(e => e.kind === "t" && e.key === "czytnik") && !r.missing.some(e => e.kind === "tp"));
  ok("check: klucz z listy wyjątków nie jest brakujący", !types.includes("missing:w szablonie"));
  ok("check: niezgodne %N", types.includes("placeholders:Zapisano %1 z %2"));
  ok("check: pusta wartość", types.includes("empty:Ładowanie…"));
  ok("check: sierota w I18N_EN", types.includes("orphan:Sierota"));
  ok("check: sierota w I18N_EN_PL", types.includes("orphan:pies"));
  ok("check: zły kształt mnogiej (tekst zamiast tablicy)", types.includes("shape:plik"));
  ok("check: wartość równa kluczowi", K.checkCatalog(entries, { en: { "Szukaj": "Szukaj" }, pl: {} }).problems.some(p => p.type === "same"));
  ok("check: wartość równa kluczowi, ale na liście wyjątków", !K.checkCatalog(entries, { en: { "Szukaj": "Szukaj" }, pl: {} }, new Set(["Szukaj"])).problems.some(p => p.type === "same"));
  ok("check: missing zawiera wpisy", r.missing.every(e => e.key && e.kind));
}

// --- narzędzie scalające (scripts/i18n-web-merge.js) ---
{
  const M = require(path.join(__dirname, "..", "scripts", "i18n-web-merge.js"));
  const { entries } = K.extract([{ name: "x.js", text: 't("Jeden"); t("Dwa"); tp(n, "kot", "koty", "kotów"); t("kot");' }]);
  const empty = { en: {}, pl: {} };
  let r = M.merge(entries, empty, [{ name: "a.json", data: { Jeden: "One", kot: ["cat", "cats"] } }, { name: "b.json", data: { Dwa: "Two", kot: "cat" } }]);
  eq("merge: klucz t+tp rozstrzyga typ wartości", [r.errors.length, r.cat.en.kot, r.cat.pl.kot], [0, "cat", ["cat", "cats"]]);
  r = M.merge(entries, empty, [{ name: "a.json", data: { Jeden: "One" } }, { name: "b.json", data: { Jeden: "1" } }]);
  ok("merge: konflikt dwóch plików", r.errors.length === 1 && /konflikt/.test(r.errors[0]));
  r = M.merge(entries, empty, [{ name: "a.json", data: { Nieznany: "x", Jeden: ["a", "b"] } }]);
  ok("merge: nieznany klucz i t z tablicą to błędy", r.errors.length === 2);
  r = M.merge([{ key: "kot", kind: "tp", forms: ["kot", "koty", "kotów"], refs: ["x.js:1"] }], empty, [{ name: "a.json", data: { kot: "cat" } }]);
  ok("merge: tp z wartością tekstową to błąd", r.errors.length === 1 && /mnogi/.test(r.errors[0]));
  r = M.merge(entries, { en: { Jeden: "One" }, pl: {} }, [{ name: "a.json", data: { Jeden: "Uno" } }]);
  ok("merge: różnica względem istniejącego wymaga --overwrite", r.errors.length === 1);
  r = M.merge(entries, { en: { Jeden: "One" }, pl: {} }, [{ name: "a.json", data: { Jeden: "Uno" } }], { overwrite: true });
  eq("merge: --overwrite", [r.errors.length, r.cat.en.Jeden], [0, "Uno"]);
  r = M.merge(entries, { en: { Stare: "Old" }, pl: {} }, []);
  ok("merge: sierota w katalogu to błąd", r.errors.length === 1);
  // render: deterministyczny, w kolejności kodu, ładowalny
  r = M.merge(entries, empty, [{ name: "a.json", data: { kot: ["cat", "cats"], Dwa: 'Tw"o \\ \n', Jeden: "One" } }]);
  const txt = M.render(entries, r.cat);
  const sb = {}; sb.window = sb; vm.createContext(sb); vm.runInContext(txt, sb);
  eq("render: round-trip I18N_EN", sb.I18N_EN, { Jeden: "One", Dwa: 'Tw"o \\ \n' });
  eq("render: round-trip I18N_EN_PL", sb.I18N_EN_PL, { kot: ["cat", "cats"] });
  eq("render: kolejność wg kodu", Object.keys(sb.I18N_EN), ["Jeden", "Dwa"]);
  eq("render: deterministyczny", M.render(entries, r.cat), txt);
}

// --- katalog en: puste wartości, wartości = klucz, sieroty ---
const cat = K.loadCatalog();
const same = K.loadSame();
const keys = Object.keys(cat.en), keysPl = Object.keys(cat.pl);
ok("katalog niepusty", keys.length > 0);
for (const k of keys) {
  const v = cat.en[k];
  ok(`katalog: wartość tekstowa, niepusta [${k}]`, typeof v === "string" && v !== "");
  ok(`katalog: wartość różna od klucza [${k}]`, v !== k || same.has(k));
}
for (const k of keysPl) {
  const v = cat.pl[k];
  ok(`katalog mnoga: tablica 2 niepustych tekstów [${k}]`, Array.isArray(v) && v.length === 2 && v.every(x => typeof x === "string" && x !== ""));
}
// Sieroty: klucz I18N_EN musi występować w kodzie jako t("…") / data-i18n*="…", klucz I18N_EN_PL
// jako pierwsza forma (po liczbie) w tp(n, …).
{
  const { entries } = K.extract(K.readSources());
  const used = { en: new Set(entries.filter(e => e.kind !== "tp").map(e => e.key)), pl: new Set(entries.filter(e => e.kind === "tp").map(e => e.key)) };
  for (const k of keys) ok(`katalog: klucz użyty w kodzie jako t(…)/data-i18n [${k}]`, used.en.has(k));
  for (const k of keysPl) ok(`katalog mnoga: klucz użyty w kodzie jako tp(n, …) [${k}]`, used.pl.has(k));
}

console.log(fail ? `${fail} niepowodzeń` : "i18n_web_test: OK");
process.exit(fail ? 1 : 0);

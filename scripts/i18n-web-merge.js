#!/usr/bin/env node
// TASK-67.2: scala tłumaczenia (pliki JSON od tłumaczy) z katalogiem web/i18n_en.js i zapisuje
// ten plik od nowa, deterministycznie.
//
// Użycie: node scripts/i18n-web-merge.js [opcje] plik1.json plik2.json …
//   każdy plik: { "klucz polski": "tłumaczenie", "forma pojedyncza": ["singular", "plural"], … }
//   --out plik        zapisz tam zamiast web/i18n_en.js (np. do prób)
//   --dry-run         tylko policz i zgłoś błędy, nic nie zapisuj
//   --overwrite       wartość z wejścia zastępuje inną, już obecną w katalogu (domyślnie: błąd)
//   --drop-orphans    usuń z katalogu klucze, których nie ma już w kodzie (domyślnie: błąd)
//
// Do którego katalogu trafia klucz, wynika z listy kluczy z scripts/i18n-web-keys.js (t i data-i18n*
// → I18N_EN, tp → I18N_EN_PL), a typ wartości musi się z tym zgadzać (tp = tablica, t = tekst);
// gdy polski napis jest jednocześnie kluczem t i formą pojedynczą tp, rozstrzyga typ wartości.
// Kolejność wpisów = pierwsze wystąpienie klucza w kodzie. Konflikt dwóch plików wejściowych
// (ten sam klucz, różne wartości) = błąd z listą. Wpisy bez tłumaczenia nie trafiają do pliku.
"use strict";
const fs = require("fs");
const path = require("path");
const K = require("./i18n-web-keys.js");

const lit = s => JSON.stringify(s).replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");
const fileOf = e => e.refs[0].replace(/:\d+$/, "");

const HEADER = `// Katalog angielski panelu (TASK-67.2): polski napis → angielski, wg docs/glosariusz-en.md.
// Brak wpisu = polski oryginał. PLIK GENEROWANY: scripts/i18n-web-merge.js scala w niego
// tłumaczenia (JSON od tłumaczy); lista kluczy pochodzi z scripts/i18n-web-keys.js
// (--check = braki, sieroty, zgodność %N; --missing = co jeszcze przetłumaczyć).
// Kolejność wpisów = pierwsze wystąpienie klucza w kodzie, więc ręczne zmiany kolejności
// przepadną przy następnym scaleniu (wartości można poprawiać ręcznie).
//
// I18N_EN: zwykłe napisy t("…") i data-i18n*="…" (placeholdery %1, %2… zostają w tłumaczeniu).
// I18N_EN_PL: liczba mnoga tp(n, one, few, many); klucz = polska forma pojedyncza,
// wartość ["singular", "plural"]. To osobny obiekt, bo t("czytnik") i tp(n, "czytnik", …)
// to różne rzeczy.
// Każdy klucz musi występować w kodzie (pilnuje tests/i18n_web_test.js).
`;

// entries: z K.extract; cat: {en, pl}. Zwraca tekst pliku.
function render(entries, cat) {
  const sec = ns => {
    const lines = [];
    let curFile = null;
    for (const e of entries) {
      if ((e.kind === "tp") !== (ns === "pl")) continue;
      if (!Object.prototype.hasOwnProperty.call(cat[ns], e.key)) continue;
      const f = fileOf(e);
      if (f !== curFile) { lines.push(`  // --- ${f} ---`); curFile = f; }
      const v = cat[ns][e.key];
      lines.push(`  ${lit(e.key)}: ${Array.isArray(v) ? "[" + v.map(lit).join(", ") + "]" : lit(v)},`);
    }
    return lines.join("\n");
  };
  return `${HEADER}window.I18N_EN = {\n${sec("en")}\n};\nwindow.I18N_EN_PL = {\n${sec("pl")}\n};\n`;
}

// inputs: [{name, data}]; zwraca { cat, errors, added }. Nic nie zapisuje.
function merge(entries, existing, inputs, { overwrite = false, dropOrphans = false } = {}) {
  const errors = [];
  const kinds = { en: new Set(), pl: new Set() };
  for (const e of entries) kinds[e.kind === "tp" ? "pl" : "en"].add(e.key);
  const cat = { en: {}, pl: {} };
  // istniejący katalog: sieroty
  for (const ns of ["en", "pl"]) {
    for (const [k, v] of Object.entries(existing[ns])) {
      if (kinds[ns].has(k)) cat[ns][k] = v;
      else if (!dropOrphans) errors.push(`sierota w katalogu (${ns === "en" ? "I18N_EN" : "I18N_EN_PL"}): ${lit(k)} (użyj --drop-orphans)`);
    }
  }
  const fromInput = { en: {}, pl: {} }; // ns → klucz → {value, file}
  let added = 0;
  const valid = (v, arr) => arr
    ? Array.isArray(v) && v.length === 2 && v.every(x => typeof x === "string" && x.trim() !== "")
    : typeof v === "string" && v.trim() !== "";
  for (const { name, data } of inputs) {
    if (!data || typeof data !== "object" || Array.isArray(data)) { errors.push(`${name}: oczekiwano obiektu {klucz: tłumaczenie}`); continue; }
    for (const [k, v] of Object.entries(data)) {
      const isArr = Array.isArray(v);
      const inEn = kinds.en.has(k), inPl = kinds.pl.has(k);
      if (!inEn && !inPl) { errors.push(`${name}: klucz ${lit(k)} nie występuje w kodzie`); continue; }
      // typ wartości rozstrzyga, gdy klucz jest w obu katalogach; inaczej typ musi pasować do katalogu
      let ns;
      if (inEn && inPl) ns = isArr ? "pl" : "en";
      else ns = inPl ? "pl" : "en";
      if (ns === "pl" && !isArr) { errors.push(`${name}: klucz mnogi ${lit(k)} (tp) ma wartość tekstową, oczekiwano ["singular", "plural"]`); continue; }
      if (ns === "en" && isArr) { errors.push(`${name}: klucz ${lit(k)} (t) ma tablicę, oczekiwano tekstu`); continue; }
      if (!valid(v, ns === "pl")) { errors.push(`${name}: ${lit(k)}: pusta lub źle zbudowana wartość ${JSON.stringify(v)}`); continue; }
      const prev = fromInput[ns][k];
      if (prev && JSON.stringify(prev.value) !== JSON.stringify(v)) {
        errors.push(`konflikt ${lit(k)}: ${prev.file} → ${JSON.stringify(prev.value)} / ${name} → ${JSON.stringify(v)}`);
        continue;
      }
      fromInput[ns][k] = { value: v, file: name };
    }
  }
  for (const ns of ["en", "pl"]) {
    for (const [k, { value, file }] of Object.entries(fromInput[ns])) {
      if (Object.prototype.hasOwnProperty.call(cat[ns], k)) {
        if (JSON.stringify(cat[ns][k]) !== JSON.stringify(value)) {
          if (!overwrite) { errors.push(`${file}: ${lit(k)} różni się od wartości w katalogu ${JSON.stringify(cat[ns][k])} (użyj --overwrite)`); continue; }
        } else continue;
      } else added++;
      cat[ns][k] = value;
    }
  }
  return { cat, errors, added };
}

module.exports = { render, merge };

if (require.main === module) {
  const args = process.argv.slice(2);
  const flag = f => args.includes(f);
  const oi = args.indexOf("--out");
  const out = oi >= 0 ? args[oi + 1] : K.CATALOG_FILE;
  const files = args.filter((a, i) => !a.startsWith("--") && !(oi >= 0 && i === oi + 1));
  if (!files.length) { console.error("użycie: node scripts/i18n-web-merge.js [--out plik] [--dry-run] [--overwrite] [--drop-orphans] plik1.json …"); process.exit(2); }
  const inputs = [];
  for (const f of files) {
    try { inputs.push({ name: path.basename(f), data: JSON.parse(fs.readFileSync(f, "utf8")) }); }
    catch (e) { console.error(`${f}: ${e.message}`); process.exit(2); }
  }
  const { entries } = K.extract(K.readSources());
  const existing = K.loadCatalog();
  const { cat, errors, added } = merge(entries, existing, inputs, { overwrite: flag("--overwrite"), dropOrphans: flag("--drop-orphans") });
  if (errors.length) {
    console.error(`i18n-web-merge: ${errors.length} problemów, nic nie zapisano:`);
    for (const e of errors) console.error("  " + e);
    process.exit(1);
  }
  const nEn = Object.keys(cat.en).length, nPl = Object.keys(cat.pl).length;
  if (!flag("--dry-run")) fs.writeFileSync(out, render(entries, cat));
  console.log(`i18n-web-merge: +${added} wpisów; katalog: I18N_EN ${nEn}, I18N_EN_PL ${nPl}${flag("--dry-run") ? " (dry-run)" : " → " + path.relative(process.cwd(), out)}`);
}

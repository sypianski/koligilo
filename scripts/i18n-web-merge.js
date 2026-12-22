#!/usr/bin/env node
// TASK-67.2: merges translations (JSON files from translators) into the web/i18n_en.js catalog and rewrites
// that file from scratch, deterministically.
//
// Usage: node scripts/i18n-web-merge.js [options] file1.json file2.json ...
//   each file: { "Polish key": "translation", "singular form": ["singular", "plural"], ... }
//   --out file        write there instead of web/i18n_en.js (e.g. for trials)
//   --dry-run         only count and report errors, write nothing
//   --overwrite       a value from the input replaces a different one already in the catalog (default: error)
//   --drop-orphans    remove from the catalog keys that no longer exist in the code (default: error)
//
// Which catalog a key goes to follows from the key list of scripts/i18n-web-keys.js (t and data-i18n*
// -> I18N_EN, tp -> I18N_EN_PL), and the value type must agree with it (tp = array, t = text);
// when a Polish string is both a t key and a tp singular form, the value type decides.
// Entry order = first occurrence of the key in the code. A conflict between two input files
// (same key, different values) = an error with a list. Entries without a translation do not go into the file.
"use strict";
const fs = require("fs");
const path = require("path");
const K = require("./i18n-web-keys.js");

const lit = s => JSON.stringify(s).replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");
const fileOf = e => e.refs[0].replace(/:\d+$/, "");

const HEADER = `// English catalog of the panel (TASK-67.2): Polish string -> English, per docs/glosariusz-en.md.
// No entry = Polish original. GENERATED FILE: scripts/i18n-web-merge.js merges the
// translations (JSON from translators) into it; the key list comes from scripts/i18n-web-keys.js
// (--check = gaps, orphans, %N consistency; --missing = what is still to translate).
// Entry order = first occurrence of the key in the code, so manual reordering
// is lost on the next merge (values may be corrected by hand).
//
// I18N_EN: plain strings t("...") and data-i18n*="..." (placeholders %1, %2... stay in the translation).
// I18N_EN_PL: plural tp(n, one, few, many); key = Polish singular form,
// value ["singular", "plural"]. A separate object, because t("czytnik") and tp(n, "czytnik", ...)
// are different things.
// Every key must appear in the code (enforced by tests/i18n_web_test.js).
`;

// entries: from K.extract; cat: {en, pl}. Returns the file text.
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

// inputs: [{name, data}]; returns { cat, errors, added }. Writes nothing.
function merge(entries, existing, inputs, { overwrite = false, dropOrphans = false } = {}) {
  const errors = [];
  const kinds = { en: new Set(), pl: new Set() };
  for (const e of entries) kinds[e.kind === "tp" ? "pl" : "en"].add(e.key);
  const cat = { en: {}, pl: {} };
  // existing catalog: orphans
  for (const ns of ["en", "pl"]) {
    for (const [k, v] of Object.entries(existing[ns])) {
      if (kinds[ns].has(k)) cat[ns][k] = v;
      else if (!dropOrphans) errors.push(`sierota w katalogu (${ns === "en" ? "I18N_EN" : "I18N_EN_PL"}): ${lit(k)} (użyj --drop-orphans)`);
    }
  }
  const fromInput = { en: {}, pl: {} }; // ns -> key -> {value, file}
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
      // the value type decides when the key is in both catalogs; otherwise the type must match the catalog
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

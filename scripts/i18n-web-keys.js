#!/usr/bin/env node
// TASK-67.2: extracts from the panel (web/app.js, padmap.js, preview.js, dicts.js and the data-i18n*
// attributes in index.html) the COMPLETE set of keys to translate and checks the English catalog against them.
//
// Usage (from the repo directory, no dependencies):
//   node scripts/i18n-web-keys.js [--out file]   JSON with the keys (default: stdout)
//   node scripts/i18n-web-keys.js --missing      JSON of only the keys without a translation (for translators)
//   node scripts/i18n-web-keys.js --check        report: gaps, orphans, %N, empty, values = key
//                                                (exit code 1 when there are problems)
//
// Entry: {key, kind: "t"|"tp"|"html", forms: [one, few, many] (tp only), placeholders: N
//        (largest %N in the key), refs: ["file:line", ...], context: a line fragment from the first
//        occurrence}. The key is the literal after interpreting JS escapes. Two separate catalogs:
//        t/html -> window.I18N_EN (Polish string -> text), tp -> window.I18N_EN_PL (Polish singular
//        form -> ["singular", "plural"]); the same string in both is two different entries.
// Exceptions to "value differs from key" and to "missing translation": scripts/i18n-same-in-en.txt
// (one key per line as a JSON literal, e.g. "OK"; # = comment).
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const ROOT = path.join(__dirname, "..");
const WEB = path.join(ROOT, "web");
const SOURCES = ["index.html", "app.js", "padmap.js", "preview.js", "dicts.js"];
const CATALOG_FILE = path.join(WEB, "i18n_en.js");
const SAME_FILE = path.join(__dirname, "i18n-same-in-en.txt");
const FUNCS = new Set(["t", "tp", "plPl"]); // plPl is an alias of tp in app.js
const REGEX_AFTER_WORD = new Set(["return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do"]);

// ---------- JS tokenizer (only as much as needed for t/tp calls) ----------

// JS escape in a literal: src[i] === "\\"; returns [text, new i, number of new lines].
function readEscape(src, i) {
  const c = src[i + 1];
  switch (c) {
    case "n": return ["\n", i + 2, 0];
    case "t": return ["\t", i + 2, 0];
    case "r": return ["\r", i + 2, 0];
    case "b": return ["\b", i + 2, 0];
    case "f": return ["\f", i + 2, 0];
    case "v": return ["\v", i + 2, 0];
    case "0": if (!/[0-9]/.test(src[i + 2] || "")) return ["\0", i + 2, 0]; break;
    case "x": { const h = src.slice(i + 2, i + 4); if (/^[0-9a-fA-F]{2}$/.test(h)) return [String.fromCharCode(parseInt(h, 16)), i + 4, 0]; break; }
    case "u": {
      if (src[i + 2] === "{") {
        const e = src.indexOf("}", i + 3);
        if (e > 0) return [String.fromCodePoint(parseInt(src.slice(i + 3, e), 16)), e + 1, 0];
      }
      const h = src.slice(i + 2, i + 6);
      if (/^[0-9a-fA-F]{4}$/.test(h)) return [String.fromCharCode(parseInt(h, 16)), i + 6, 0];
      break;
    }
    case "\n": return ["", i + 2, 1]; // line continuation
    case "\r": return ["", src[i + 2] === "\n" ? i + 3 : i + 2, 1];
  }
  return [c === undefined ? "" : c, i + 2, 0];
}

// Returns an array of tokens {type: str|tpl|word|num|re|punct, v, line, pos, expr?}.
function tokenize(src) {
  const toks = [];
  const n = src.length;
  let i = 0, line = 1;

  function code(inTpl) {
    let depth = 0;
    while (i < n) {
      const c = src[i];
      if (c === "\n") { line++; i++; continue; }
      if (/\s/.test(c)) { i++; continue; }
      if (c === "/" && src[i + 1] === "/") { while (i < n && src[i] !== "\n") i++; continue; }
      if (c === "/" && src[i + 1] === "*") {
        i += 2;
        while (i < n && !(src[i] === "*" && src[i + 1] === "/")) { if (src[i] === "\n") line++; i++; }
        i += 2; continue;
      }
      if (c === '"' || c === "'") {
        const tok = { type: "str", v: "", line, pos: i }; i++;
        while (i < n && src[i] !== c && src[i] !== "\n") {
          if (src[i] === "\\") { const [s, ni, nl] = readEscape(src, i); tok.v += s; i = ni; line += nl; continue; }
          tok.v += src[i++];
        }
        i++;
        toks.push(tok); continue;
      }
      if (c === "`") {
        const tok = { type: "tpl", v: "", line, pos: i, expr: false };
        toks.push(tok); i++;
        while (i < n && src[i] !== "`") {
          if (src[i] === "\\") { const [s, ni, nl] = readEscape(src, i); tok.v += s; i = ni; line += nl; continue; }
          if (src[i] === "$" && src[i + 1] === "{") {
            tok.expr = true; i += 2;
            toks.push({ type: "punct", v: "${", line, pos: i });
            code(true);
            continue;
          }
          if (src[i] === "\n") line++;
          tok.v += src[i++];
        }
        i++;
        continue;
      }
      if (c === "/") {
        const prev = toks[toks.length - 1];
        const isRe = !prev || (prev.type === "punct" && !")]}".includes(prev.v))
          || (prev.type === "word" && REGEX_AFTER_WORD.has(prev.v));
        if (isRe) {
          const tok = { type: "re", v: "", line, pos: i }; i++;
          let cls = false;
          while (i < n && (cls || src[i] !== "/") && src[i] !== "\n") {
            if (src[i] === "\\") { i += 2; continue; }
            if (src[i] === "[") cls = true; else if (src[i] === "]") cls = false;
            i++;
          }
          i++;
          while (i < n && /[a-z]/.test(src[i])) i++;
          toks.push(tok); continue;
        }
      }
      if (/[A-Za-z_$]/.test(c)) {
        let j = i; while (j < n && /[\w$]/.test(src[j])) j++;
        toks.push({ type: "word", v: src.slice(i, j), line, pos: i }); i = j; continue;
      }
      if (/[0-9]/.test(c)) {
        let j = i; while (j < n && /[\w.]/.test(src[j])) j++;
        toks.push({ type: "num", v: src.slice(i, j), line, pos: i }); i = j; continue;
      }
      if (c === "{") depth++;
      if (c === "}") {
        if (inTpl && depth === 0) { toks.push({ type: "punct", v: "}", line, pos: i }); i++; return; }
        depth--;
      }
      toks.push({ type: "punct", v: c, line, pos: i });
      i++;
    }
  }
  code(false);
  return toks;
}

// Context: the code line with the call, trimmed to ~140 characters around the key.
function contextOf(src, pos) {
  const s = src.lastIndexOf("\n", pos - 1) + 1;
  let e = src.indexOf("\n", pos); if (e < 0) e = src.length;
  const ln = src.slice(s, e);
  const col = pos - s;
  const MAX = 140;
  if (ln.trim().length <= MAX) return ln.trim();
  const from = Math.max(0, Math.min(col - 50, ln.length - MAX));
  return (from > 0 ? "…" : "") + ln.slice(from, from + MAX).trim() + (from + MAX < ln.length ? "…" : "");
}

const isLit = t => t && (t.type === "str" || (t.type === "tpl" && !t.expr));
const isP = (t, v) => t && t.type === "punct" && t.v === v;

// Calls of t( / tp( / plPl( in JS code. Returns { found: [...], dynamic: [...] }.
function extractJs(src, file) {
  const toks = tokenize(src);
  const found = [], dynamic = [];
  const ref = tok => `${file}:${tok.line}`;
  for (let k = 0; k < toks.length; k++) {
    const w = toks[k];
    if (w.type !== "word" || !FUNCS.has(w.v) || !isP(toks[k + 1], "(")) continue;
    const prev = toks[k - 1];
    if (prev && ((prev.type === "punct" && prev.v === ".") || (prev.type === "word" && prev.v === "function"))) continue;
    const ctx = contextOf(src, w.pos);
    // the plPl alias definition passes its arguments on -- it is not a use with a key
    if (/^function plPl\(/.test(ctx)) continue;
    if (w.v === "t") {
      const a = toks[k + 2], after = toks[k + 3];
      if (isLit(a) && (isP(after, ",") || isP(after, ")"))) found.push({ kind: "t", key: a.v, ref: ref(a), context: ctx });
      else dynamic.push({ fn: "t", ref: ref(w), context: ctx });
      continue;
    }
    // tp(n, one, few, many): the first argument is any expression -- up to the comma at depth 0
    let j = k + 2, depth = 0, ok = false;
    for (; j < toks.length; j++) {
      const x = toks[j];
      if (x.type === "punct") {
        if ("([{".includes(x.v) || x.v === "${") depth++;
        else if (")]}".includes(x.v)) { if (depth === 0) break; depth--; }
        else if (x.v === "," && depth === 0) { ok = true; break; }
      }
    }
    const forms = [];
    if (ok) {
      let p = j + 1;
      for (let f = 0; f < 3; f++, p += 2) {
        const lit = toks[p], sep = toks[p + 1];
        if (!isLit(lit) || !(isP(sep, ",") || isP(sep, ")"))) break;
        forms.push(lit.v);
      }
    }
    if (forms.length === 3) found.push({ kind: "tp", key: forms[0], forms, ref: ref(toks[j + 1]), context: ctx });
    else dynamic.push({ fn: w.v, ref: ref(w), context: ctx });
  }
  return { found, dynamic };
}

// ---------- HTML ----------
function decodeEntities(s) {
  return s.replace(/&(#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos|nbsp);/g, (m, e) => {
    if (e[0] === "#") return String.fromCodePoint(e[1] === "x" ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10));
    return { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " " }[e];
  });
}
function extractHtml(src, file) {
  const found = [];
  const lines = src.split("\n");
  const re = /\bdata-i18n(?:-(?:title|aria-label|placeholder))?=(?:"([^"]*)"|'([^']*)')/g;
  lines.forEach((ln, idx) => {
    let m;
    re.lastIndex = 0;
    while ((m = re.exec(ln))) {
      const raw = m[1] !== undefined ? m[1] : m[2];
      const ctx = ln.trim().length <= 140 ? ln.trim() : ln.slice(Math.max(0, m.index - 50), m.index + 90).trim();
      found.push({ kind: "html", key: decodeEntities(raw), ref: `${file}:${idx + 1}`, context: ctx });
    }
  });
  return { found, dynamic: [] };
}

const maxPlaceholder = s => { let m = 0; for (const x of String(s).matchAll(/%(\d+)/g)) m = Math.max(m, +x[1]); return m; };
const placeholderSet = s => new Set([...String(s).matchAll(/%(\d+)/g)].map(x => +x[1]));

// sources: [{name, text}] (the name with its extension decides: .html -> attributes, the rest -> JS).
// Returns { entries, dynamic }; entries in order of first occurrence (file order, line order).
function extract(sources) {
  const entries = [], byId = new Map(), dynamic = [];
  for (const { name, text } of sources) {
    const r = /\.html?$/.test(name) ? extractHtml(text, name) : extractJs(text, name);
    dynamic.push(...r.dynamic);
    for (const f of r.found) {
      const id = (f.kind === "tp" ? "pl" : "en") + "\0" + f.key; // t and html share a catalog, tp has its own
      let e = byId.get(id);
      if (!e) {
        e = { key: f.key, kind: f.kind };
        if (f.kind === "tp") e.forms = f.forms;
        e.placeholders = f.kind === "tp" ? Math.max(...f.forms.map(maxPlaceholder)) : maxPlaceholder(f.key);
        e.refs = [];
        e.context = f.context;
        byId.set(id, e); entries.push(e);
      } else if (f.kind === "tp" && f.forms.some(x => !e.forms.includes(x))) {
        // the same singular form with a different declension -- the catalog is one anyway (by `one`); remember it
        for (const x of f.forms) if (!e.forms.includes(x)) e.forms.push(x);
      }
      if (!e.refs.includes(f.ref)) e.refs.push(f.ref);
    }
  }
  return { entries, dynamic };
}

function readSources(dir = WEB) {
  return SOURCES.filter(f => fs.existsSync(path.join(dir, f))).map(f => ({ name: f, text: fs.readFileSync(path.join(dir, f), "utf8") }));
}

// ---------- catalog ----------
function loadCatalog(file = CATALOG_FILE) {
  const ctx = {};
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(fs.readFileSync(file, "utf8"), ctx, { filename: path.basename(file), timeout: 5000 });
  return { en: ctx.I18N_EN || {}, pl: ctx.I18N_EN_PL || {} };
}

function loadSame(file = SAME_FILE) {
  if (!fs.existsSync(file)) return new Set();
  const out = new Set();
  for (const raw of fs.readFileSync(file, "utf8").split("\n")) {
    const l = raw.trim();
    if (!l || l.startsWith("#")) continue;
    try { out.add(JSON.parse(l)); } catch { throw new Error(`${path.basename(file)}: linia nie jest literałem JSON: ${l}`); }
  }
  return out;
}

const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
const nsOf = (e, cat) => (e.kind === "tp" ? cat.pl : cat.en);

// Zwraca { missing: [entry], problems: [{type, key, msg}] }.
function checkCatalog(entries, cat, same = new Set()) {
  const missing = [], problems = [];
  const add = (type, key, msg) => problems.push({ type, key, msg });
  const wanted = { en: new Set(), pl: new Set() };
  for (const e of entries) {
    const tp = e.kind === "tp";
    wanted[tp ? "pl" : "en"].add(e.key);
    const ns = nsOf(e, cat);
    if (!has(ns, e.key)) { if (!same.has(e.key)) { missing.push(e); add("missing", e.key, tp ? "brak w I18N_EN_PL" : "brak w I18N_EN"); } continue; }
    const v = ns[e.key];
    const want = placeholderSet(tp ? e.forms.join(" ") : e.key);
    const vals = tp ? (Array.isArray(v) ? v : null) : (typeof v === "string" ? [v] : null);
    if (!vals) { add("shape", e.key, tp ? "wartość I18N_EN_PL nie jest tablicą" : "wartość I18N_EN nie jest tekstem"); continue; }
    if (tp && vals.length !== 2) add("shape", e.key, "tablica mnoga musi mieć 2 elementy [singular, plural]");
    for (const s of vals) {
      if (typeof s !== "string" || s === "") { add("empty", e.key, "pusta lub nietekstowa wartość"); continue; }
      const got = placeholderSet(s);
      if (got.size !== want.size || [...want].some(x => !got.has(x))) {
        add("placeholders", e.key, `%N: klucz ma {${[...want].join(",")}}, tłumaczenie {${[...got].join(",")}} (${JSON.stringify(s)})`);
      }
    }
    if (!tp && typeof v === "string" && v === e.key && !same.has(e.key)) add("same", e.key, "tłumaczenie równe kluczowi (dopisz do i18n-same-in-en.txt, jeśli to zamierzone)");
  }
  for (const k of Object.keys(cat.en)) if (!wanted.en.has(k)) add("orphan", k, "klucz z I18N_EN nie występuje w kodzie jako t(\"…\") ani data-i18n*");
  for (const k of Object.keys(cat.pl)) if (!wanted.pl.has(k)) add("orphan", k, "klucz z I18N_EN_PL nie jest pierwszą formą w tp(n, …)");
  return { missing, problems };
}

module.exports = { tokenize, extract, extractJs, extractHtml, readSources, loadCatalog, loadSame, checkCatalog, maxPlaceholder, SOURCES, CATALOG_FILE, SAME_FILE };

// ---------- CLI ----------
if (require.main === module) {
  process.stdout.on("error", e => { if (e.code === "EPIPE") process.exit(0); throw e; }); // `| head`
  const args = process.argv.slice(2);
  const outIdx = args.indexOf("--out");
  const outFile = outIdx >= 0 ? args[outIdx + 1] : null;
  if (outIdx >= 0 && !outFile) { console.error("--out wymaga ścieżki"); process.exit(2); }
  const { entries, dynamic } = extract(readSources());
  const write = o => {
    const s = JSON.stringify(o, null, 2) + "\n";
    if (outFile) fs.writeFileSync(outFile, s); else process.stdout.write(s);
  };
  for (const d of dynamic) console.error(`uwaga: ${d.fn}(…) z nieliteralnym kluczem — ${d.ref}: ${d.context}`);
  if (args.includes("--check")) {
    const cat = loadCatalog();
    const { problems } = checkCatalog(entries, cat, loadSame());
    const by = {};
    for (const p of problems) (by[p.type] = by[p.type] || []).push(p);
    const kinds = k => entries.filter(e => e.kind === k).length;
    console.log(`klucze: ${entries.length} (t ${kinds("t")}, tp ${kinds("tp")}, html ${kinds("html")}); katalog: I18N_EN ${Object.keys(cat.en).length}, I18N_EN_PL ${Object.keys(cat.pl).length}`);
    for (const type of ["missing", "orphan", "placeholders", "empty", "shape", "same"]) {
      const l = by[type] || [];
      console.log(`${type}: ${l.length}`);
      if (type !== "missing" || args.includes("--verbose")) for (const p of l) console.log(`  ${JSON.stringify(p.key)} — ${p.msg}`);
    }
    if (dynamic.length) console.log(`nieliteralne wywołania (nie do wyciągnięcia): ${dynamic.length}`);
    process.exit(problems.length ? 1 : 0);
  } else if (args.includes("--missing")) {
    write(checkCatalog(entries, loadCatalog(), loadSame()).missing);
  } else {
    write(entries);
  }
}

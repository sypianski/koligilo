#!/usr/bin/env node
// TASK-67.2: i18n lint of the panel. Finds in web/{app,padmap,preview,dicts}.js string literals
// (", ', `...${}...`) with Polish characters or words from scripts/i18n-pl-words.txt that are NOT directly
// an argument of t( / tp( / plPl( / I18n.x(. Comments and regexes are skipped.
// Usage: node scripts/i18n-lint-web.js [--list] [--no-allow]   (exit code 1 when there are findings;
// without --list only a per-file summary; --no-allow ignores the exceptions list, e.g. to review
// what it covers today). Exceptions: scripts/i18n-lint-allow.txt, a line `file:fragment`
// (substring of the literal), `file:=full literal` (the whole literal, character for character) or `file:^beginning`
// (the literal starts with this, after trimming left whitespace; for long text samples).
// Prefer `=`: a substring also covers real UI strings that contain it.
"use strict";
const fs = require("fs");
const path = require("path");

const ROOT = path.join(__dirname, "..");
const extra = process.argv.slice(2).filter(a => !a.startsWith("--")); // optional: own files (e.g. for trials)
const FILES = extra.length ? extra : ["app.js", "padmap.js", "preview.js", "dicts.js"].map(f => path.join("web", f));
const list = process.argv.includes("--list");
const noAllow = process.argv.includes("--no-allow");

const readLines = f => fs.existsSync(f)
  ? fs.readFileSync(f, "utf8").split("\n").map(l => l.trim()).filter(l => l && !l.startsWith("#")) : [];
const words = readLines(path.join(__dirname, "i18n-pl-words.txt"));
const wordRe = words.length ? new RegExp("(?<![\\p{L}\\p{N}_])(?:" + words.map(w =>
  w.endsWith("*") ? w.slice(0, -1).replace(/[.+?^${}()|[\]\\]/g, "\\$&") + "[\\p{L}]*" : w.replace(/[.+?^${}()|[\\\]\\]/g, "\\$&")
).join("|") + ")(?![\\p{L}\\p{N}_])", "u") : null;
const allow = noAllow ? [] : readLines(path.join(__dirname, "i18n-lint-allow.txt")).map(l => {
  const i = l.indexOf(":");
  const rest = l.slice(i + 1);
  if (rest.startsWith("=")) return { file: l.slice(0, i), exact: rest.slice(1) };
  if (rest.startsWith("^")) return { file: l.slice(0, i), prefix: rest.slice(1) };
  return { file: l.slice(0, i), frag: rest };
});
const allowed = (base, text) => allow.some(a => a.file === base && (a.exact !== undefined ? text === a.exact
  : a.prefix !== undefined ? text.trimStart().startsWith(a.prefix) : text.includes(a.frag)));
const DIACR = /[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ„”]/;
const I18N_FN = new Set(["t", "tp", "plPl"]);
const REGEX_AFTER_WORD = new Set(["return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do"]);

// JS code scanner. Returns [{ line, text }] -- the content of every literal except the "t() argument" exception.
function scan(src) {
  const out = [];
  let i = 0, line = 1;
  const n = src.length;

  // code up to an unpaired `}` (when inTpl) or to the end; stack of frames ( [ {
  function code(inTpl) {
    const stack = [];
    let prev = "", prevWord = ""; // last significant character / last word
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
        const start = line, q = c; let s = ""; i++;
        while (i < n && src[i] !== q && src[i] !== "\n") {
          if (src[i] === "\\") { s += src[i + 1]; i += 2; continue; }
          s += src[i++];
        }
        i++;
        const top = stack[stack.length - 1];
        if (!(top && top.kind === "(" && top.i18n)) out.push({ line: start, text: s });
        prev = q; prevWord = ""; continue;
      }
      if (c === "`") {
        const top = stack[stack.length - 1], exempt = !!(top && top.kind === "(" && top.i18n);
        const start = line; let s = ""; i++;
        while (i < n && src[i] !== "`") {
          if (src[i] === "\\") { s += src[i + 1]; if (src[i + 1] === "\n") line++; i += 2; continue; }
          if (src[i] === "$" && src[i + 1] === "{") { i += 2; s += "${…}"; code(true); continue; }
          if (src[i] === "\n") line++;
          s += src[i++];
        }
        i++;
        if (!exempt) out.push({ line: start, text: s });
        prev = "`"; prevWord = ""; continue;
      }
      if (c === "/") {
        const isRe = prev === "" || (!/[\w$)\]}"'`]/.test(prev)) || REGEX_AFTER_WORD.has(prevWord);
        if (isRe) {
          i++; let cls = false;
          while (i < n && (cls || src[i] !== "/") && src[i] !== "\n") {
            if (src[i] === "\\") { i += 2; continue; }
            if (src[i] === "[") cls = true; else if (src[i] === "]") cls = false;
            i++;
          }
          i++;
          while (i < n && /[a-z]/.test(src[i])) i++;
          prev = "/re"; prevWord = ""; continue;
        }
        i++; prev = "/"; prevWord = ""; continue;
      }
      if (/[A-Za-z_$]/.test(c)) {
        let j = i; while (j < n && /[\w$]/.test(src[j])) j++;
        const w = src.slice(i, j);
        // i18n function call: t( tp( plPl( -- not as .t( (method) nor I18n.x(
        let k = j; while (k < n && /[ \t]/.test(src[k])) k++;
        const before = src[i - 1];
        const dot = before === ".";
        const objI18n = dot && /I18n\.$/.test(src.slice(Math.max(0, i - 5), i));
        stack.pendingI18n = src[k] === "(" && ((I18N_FN.has(w) && !dot) || objI18n);
        i = j; prev = w[w.length - 1]; prevWord = w; continue;
      }
      if (/[0-9]/.test(c)) { while (i < n && /[\w.]/.test(src[i])) i++; prev = "0"; prevWord = ""; continue; }
      if (c === "(" || c === "[" || c === "{") {
        stack.push({ kind: c, i18n: c === "(" && stack.pendingI18n === true });
        stack.pendingI18n = false;
      } else if (c === ")" || c === "]" || c === "}") {
        if (c === "}" && inTpl && stack.length === 0) { i++; return; }
        stack.pop();
      }
      if (c !== " ") stack.pendingI18n = false;
      prev = c; prevWord = ""; i++;
    }
  }
  code(false);
  return out;
}

let total = 0;
const perFile = [];
for (const rel of FILES) {
  const abs = path.resolve(ROOT, rel);
  if (!fs.existsSync(abs)) continue;
  const base = path.basename(rel);
  const found = scan(fs.readFileSync(abs, "utf8")).filter(l =>
    (DIACR.test(l.text) || (wordRe && wordRe.test(l.text)))
    && !allowed(base, l.text));
  perFile.push([rel, found.length]);
  total += found.length;
  if (list) for (const f of found) {
    const frag = noAllow ? JSON.stringify(f.text) : f.text.replace(/\s+/g, " ").slice(0, 80);
    console.log(`${rel}:${f.line}: ${frag}`);
  }
}
if (!list) for (const [f, c] of perFile) console.log(`${f}: ${c}`);
console.log(`i18n-lint-web: ${total} nieopakowanych polskich literałów`);
process.exit(total ? 1 : 0);

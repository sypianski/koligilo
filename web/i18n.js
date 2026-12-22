// Panel i18n (TASK-67.2, PC-026). A plain script (not an ES module), loaded BEFORE the rest.
//
// The Polish text is the translation KEY: t("Mój serwer"). The English catalog
// (window.I18N_EN, web/i18n_en.js) maps a Polish string to English; no entry =
// Polish original. Placeholders %1, %2... are part of the key and stay in the translation.
// The language is chosen once per panel load (changing it = page reload), so
// constants computed when the file loads are correct too.
(function (root) {
  "use strict";
  const KEY = "koligilo.lang";

  function detect() {
    try {
      const s = root.localStorage && root.localStorage.getItem(KEY);
      if (s === "pl" || s === "en") return s;
    } catch { /* localStorage unavailable */ }
    try {
      const n = String((root.navigator && root.navigator.language) || "");
      if (n) return /^pl/i.test(n) ? "pl" : "en";
    } catch { /* unchanged */ }
    return "pl";
  }
  const lang = detect();
  if (root.document && root.document.documentElement) root.document.documentElement.lang = lang;

  const catalog = () => (lang === "en" && root.I18N_EN) || null;

  // %1, %2... -> arguments (no argument = the placeholder stays).
  function subst(s, args) {
    if (!args.length) return s;
    return s.replace(/%(\d+)/g, (m, i) => (args[i - 1] === undefined ? m : String(args[i - 1])));
  }

  function t(pl, ...args) {
    const c = catalog();
    const v = c && Object.prototype.hasOwnProperty.call(c, pl) ? c[pl] : null;
    return subst(typeof v === "string" && v !== "" ? v : pl, args);
  }

  // Plural. Polish: one (1) | few (2-4, except 12-14 and their hundreds) | many.
  // English: a separate catalog window.I18N_EN_PL (not I18N_EN, so that t("czytnik") and tp(n, "czytnik", ...)
  // do not collide); under the `one` key (the Polish singular form) it holds ["singular", "plural"];
  // no entry = the Polish form.
  const pluralCatalog = () => (lang === "en" && root.I18N_EN_PL) || null;
  function tp(n, one, few, many) {
    const c = pluralCatalog();
    const v = c && Object.prototype.hasOwnProperty.call(c, one) ? c[one] : null;
    if (Array.isArray(v) && v.length >= 2) return n === 1 ? v[0] : v[1];
    return n === 1 ? one : (n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14)) ? few : many;
  }

  function setLang(l) {
    try { root.localStorage.setItem(KEY, l === "en" ? "en" : "pl"); } catch { /* not saved */ }
    try { root.location.reload(); } catch { /* outside the browser */ }
  }

  // Static HTML: data-i18n="key" (text), data-i18n-title / -aria-label / -placeholder
  // (attributes). For "pl" it changes nothing -- the Polish text stays in the HTML as the default.
  // Language switch: [data-lang] buttons (aria-pressed on the current one).
  const ATTRS = ["title", "aria-label", "placeholder"];
  function apply() {
    const d = root.document;
    if (!d) return;
    if (lang !== "pl") {
      d.querySelectorAll("[data-i18n]").forEach(el => { el.textContent = t(el.getAttribute("data-i18n")); });
      for (const a of ATTRS) {
        d.querySelectorAll("[data-i18n-" + a + "]").forEach(el => el.setAttribute(a, t(el.getAttribute("data-i18n-" + a))));
      }
    }
    d.querySelectorAll("[data-lang]").forEach(b => {
      const l = b.getAttribute("data-lang");
      b.setAttribute("aria-pressed", String(l === lang));
      if (!b.__i18nBound) {
        b.__i18nBound = true;
        b.addEventListener("click", () => { if (l !== lang) setLang(l); });
      }
    });
  }
  if (root.document) {
    if (root.document.readyState === "loading") root.document.addEventListener("DOMContentLoaded", apply);
    else setTimeout(apply, 0);
  }

  root.t = t;
  root.tp = tp;
  root.I18n = { lang: () => lang, setLang, apply };
})(typeof window !== "undefined" ? window : globalThis);

// i18n panelu (TASK-67.2, PC-026). Zwykły skrypt (nie moduł ES), ładowany PRZED resztą.
//
// Polski tekst jest KLUCZEM tłumaczenia: t("Mój serwer"). Katalog angielski
// (window.I18N_EN, web/i18n_en.js) mapuje polski napis na angielski; brak wpisu =
// polski oryginał. Placeholdery %1, %2… są częścią klucza i zostają w tłumaczeniu.
// Język wybiera się raz na wczytanie panelu (zmiana = przeładowanie strony), więc
// stałe liczone przy wczytaniu pliku też są poprawne.
(function (root) {
  "use strict";
  const KEY = "koligilo.lang";

  function detect() {
    try {
      const s = root.localStorage && root.localStorage.getItem(KEY);
      if (s === "pl" || s === "en") return s;
    } catch { /* localStorage niedostępny */ }
    try {
      const n = String((root.navigator && root.navigator.language) || "");
      if (n) return /^pl/i.test(n) ? "pl" : "en";
    } catch { /* bez zmian */ }
    return "pl";
  }
  const lang = detect();
  if (root.document && root.document.documentElement) root.document.documentElement.lang = lang;

  const catalog = () => (lang === "en" && root.I18N_EN) || null;

  // %1, %2… → argumenty (brak argumentu = placeholder zostaje).
  function subst(s, args) {
    if (!args.length) return s;
    return s.replace(/%(\d+)/g, (m, i) => (args[i - 1] === undefined ? m : String(args[i - 1])));
  }

  function t(pl, ...args) {
    const c = catalog();
    const v = c && Object.prototype.hasOwnProperty.call(c, pl) ? c[pl] : null;
    return subst(typeof v === "string" && v !== "" ? v : pl, args);
  }

  // Liczba mnoga. Polski: one (1) | few (2–4, poza 12–14 i ich setkami) | many.
  // Angielski: osobny katalog window.I18N_EN_PL (nie I18N_EN, żeby t("czytnik") i tp(n, "czytnik", …)
  // się nie zderzały); pod kluczem `one` (polska forma pojedyncza) trzyma ["singular", "plural"];
  // brak wpisu = polska forma.
  const pluralCatalog = () => (lang === "en" && root.I18N_EN_PL) || null;
  function tp(n, one, few, many) {
    const c = pluralCatalog();
    const v = c && Object.prototype.hasOwnProperty.call(c, one) ? c[one] : null;
    if (Array.isArray(v) && v.length >= 2) return n === 1 ? v[0] : v[1];
    return n === 1 ? one : (n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14)) ? few : many;
  }

  function setLang(l) {
    try { root.localStorage.setItem(KEY, l === "en" ? "en" : "pl"); } catch { /* bez zapisu */ }
    try { root.location.reload(); } catch { /* poza przeglądarką */ }
  }

  // Statyczny HTML: data-i18n="klucz" (tekst), data-i18n-title / -aria-label / -placeholder
  // (atrybuty). Dla „pl” nic nie zmienia — polski tekst zostaje w HTML jako domyślny.
  // Przełącznik języka: przyciski [data-lang] (aria-pressed na bieżącym).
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

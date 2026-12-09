// Podgląd strony (TASK-23): przybliżenie w CSS tego, co crengine zrobi na czytniku.
// Decyzja i znane rozbieżności: ~/utensili/libraro/decyzje/PC-005-*.md. Wierny
// render prawdziwym crengine to osobny TASK-24 (przycisk poniżej jest nieaktywny).
// Czyste funkcje (skala, CSS, dokument) są testowane w node: tests/preview_test.js.
"use strict";

// W node (testy) i18n.js nie jest ładowany przez stronę — bez katalogu t() zwraca polski klucz.
if (typeof t === "undefined" && typeof require !== "undefined") require("./i18n.js");

const Preview = (() => {
  // Ta sama mapa co w app.js (KOMAP): po angielsku KO_EN (oryginalne napisy KOReadera), inaczej KO.
  const KOD = (typeof I18n !== "undefined" && I18n.lang() === "en" && typeof KO_EN !== "undefined") ? KO_EN
    : typeof KO !== "undefined" ? KO : (typeof require !== "undefined" ? require("./koreader_opts.js") : null);
  const LUA = typeof luaList !== "undefined" ? { luaList, luaSerialize } : require("./lua.js");

  // Rozdzielczość = okno KOReadera w pionie (piksele ekranu). ppi tylko do opisu.
  const PROFILES = [
    { id: "bigme-hibreak", label: t("BigMe HiBreak 6,13″"), w: 824, h: 1648, ppi: 300, gray: true, re: /hibreak|bigme/i },
    { id: "onyx-noteair3c", label: t("Onyx Note Air3 C 10,3″"), w: 1860, h: 2480, ppi: 300, gray: false, re: /note ?air|onyx|boox/i },
    { id: "steamdeck", label: t("Steam Deck 7″ (poziomo)"), w: 1280, h: 800, ppi: 216, gray: false, re: /steam ?deck/i },
    { id: "kindle-pw", label: t("Kindle Paperwhite 6,8″"), w: 1236, h: 1648, ppi: 300, gray: true, re: /kindle|paperwhite/i },
    { id: "kobo-libra", label: "Kobo Libra 2 7″", w: 1264, h: 1680, ppi: 300, gray: true, re: /libra/i },
    { id: "kobo-clara", label: "Kobo Clara 6″", w: 1072, h: 1448, ppi: 300, gray: true, re: /clara/i },
    { id: "phone", label: t("Telefon (Pixel 7) 6,3″"), w: 1080, h: 2400, ppi: 416, gray: false, re: /pixel|phone|android/i },
  ];

  // Screen:scaleBySize z koreader-base (ffi/framebuffer.lua), bez nadpisanego DPI:
  // ceil(v · krótszy_bok / 600). Tak KOReader przelicza rozmiar czcionki („pt” w menu
  // to w praktyce px ekranu 600 px szerokości) i marginesy.
  const scaleBySize = (v, p) => Math.ceil(v * Math.min(p.w, p.h) / 600);

  // Czytnik pasuje do profilu po modelu ORAZ nazwie: Steam Deck zgłasza model „Flatpak”,
  // a rozpoznać go można dopiero po nazwie nadanej przy parowaniu.
  const devText = d => `${d.model || ""} ${d.name || ""}`;

  // Profil z ekranu zgłoszonego przez plugin (device.screen) — działa dla każdego
  // modelu. Okno KOReadera na czytniku rysujemy w pionie nawet wtedy, gdy czytnik
  // leżał obrócony przy ostatniej synchronizacji; komputer (Steam Deck, Linux, Mac)
  // zostaje w orientacji, w jakiej zgłosił ekran.
  const inches = p => Math.hypot(p.w, p.h) / p.ppi;
  // Znak dziesiętny to część tłumaczenia: t(",") → "," (pl) albo "." (en).
  const DEC = t(",");
  const fmtIn = p => inches(p).toFixed(1).replace(".", DEC) + "″";
  function deviceProfile(d) {
    const sc = d && d.screen;
    if (!sc || !(sc.w >= 200 && sc.h >= 200 && sc.dpi >= 50)) return null;
    const portrait = d.platform !== "Desktop";
    const w = portrait ? Math.min(sc.w, sc.h) : sc.w, h = portrait ? Math.max(sc.w, sc.h) : sc.h;
    const p = { id: "dev-" + d.id, w, h, ppi: sc.dpi, gray: !sc.color, dev: d.name || d.model || t("czytnik") };
    p.label = `${p.dev} ${fmtIn(p)}`;
    return p;
  }

  const CUSTOM_DEFAULT = { w: 1072, h: 1448, ppi: 300, color: false };

  // Własny ekran wpisany w panelu (zapamiętany w przeglądarce). Zwraca profil albo null.
  function customProfile(c) {
    if (!c) return null;
    const w = Math.round(Number(c.w)), h = Math.round(Number(c.h)), ppi = Math.round(Number(c.ppi));
    if (!(w >= 200 && w <= 10000 && h >= 200 && h <= 10000 && ppi >= 50 && ppi <= 1000)) return null;
    const p = { id: "custom", w, h, ppi, gray: !c.color };
    p.label = t("Inny ekran %1", fmtIn(p));
    return p;
  }

  const get = (t, k) => t instanceof Map ? t.get(k) : (t && typeof t === "object" ? t[k] : undefined);
  const OPT = new Map((KOD ? KOD.opts : []).map(o => [o.key, o]));
  const def = k => OPT.get(k)?.default;
  const val = (s, k) => (s[k] !== undefined && s[k] !== null ? s[k] : def(k));
  const num = (s, k) => { const v = val(s, k); return typeof v === "number" ? v : Number(def(k)); };
  const pair = (s, k) => { const l = LUA.luaList(val(s, k)) || LUA.luaList(def(k)) || [0, 0]; return [Number(l[0]), Number(l[1])]; };
  const on = (t, k) => get(t, k) === true;

  // gamma: wartość to indeks crengine, etykieta z menu to faktyczna gamma
  function gammaOf(idx) {
    const o = OPT.get("copt_font_gamma");
    const i = o ? o.values.indexOf(idx) : -1;
    return i >= 0 ? Number(o.labels[i]) : 1;
  }

  // Poprawki włączone we wspólnej wartości, w kolejności KOReadera (priorytet pomijamy).
  function activeTweaks(s) {
    const t = val(s, "style_tweaks");
    return (KOD ? KOD.tweaks : []).filter(tw => tw.css && on(t, tw.id));
  }

  function footerSettings(s) {
    const d = KOD?.preview?.footer || {};
    const f = val(s, "footer");
    const out = { ...d };
    if (f instanceof Map) for (const [k, v] of f) out[k] = v;
    else if (f && typeof f === "object") Object.assign(out, f);
    return out;
  }

  // Wszystkie liczby, z których składa się strona (px ekranu urządzenia).
  function metrics(s, p) {
    const fs = scaleBySize(num(s, "copt_font_size"), p);
    const [ml, mr] = pair(s, "copt_h_page_margins");
    const ft = footerSettings(s);
    const footerOn = !ft.disabled;
    const footerH = footerOn ? scaleBySize(ft.container_height ?? 14, p) + scaleBySize(ft.container_bottom_padding ?? 1, p) : 0;
    const headerOn = num(s, "copt_status_line") === 0;
    const headerFs = scaleBySize(KOD?.preview?.cre_header_size || 20, p);
    const dpi = num(s, "copt_render_dpi");
    return {
      fs, lineSpacing: num(s, "copt_line_spacing"),
      left: scaleBySize(ml, p), right: scaleBySize(mr, p),
      top: scaleBySize(num(s, "copt_t_page_margin"), p),
      // readertypeset.lua: dolny margines + wysokość paska stanu, chyba że „nakładaj się”
      bottom: scaleBySize(num(s, "copt_b_page_margin"), p) + (ft.reclaim_height ? 0 : footerH),
      footerOn, footerH, footerFs: scaleBySize(ft.text_font_size ?? 14, p), footer: ft,
      headerOn, headerH: headerOn ? Math.ceil(headerFs * 1.5) : 0, headerFs,
      u: dpi > 0 ? dpi / 96 : 1, dpi,
      weight: num(s, "copt_font_base_weight"), gamma: gammaOf(num(s, "copt_font_gamma")),
      wordSpacing: pair(s, "copt_word_spacing"), wordExpansion: num(s, "copt_word_expansion"),
      kerning: num(s, "copt_font_kerning"), blockMode: num(s, "copt_block_rendering_mode"),
      viewMode: num(s, "copt_view_mode"), embeddedCss: num(s, "copt_embedded_css") !== 0,
    };
  }

  // ---------------------------------------------------------------- CSS crengine → przeglądarka

  // Nazwa kroju trafia do CSS w srcdoc: bez cudzysłowów, ukośników i nawiasów kątowych.
  const fontName = x => typeof x === "string" ? x.replace(/["\\<>{};\n\r]/g, "").trim() : "";

  function stripCrMedia(css) {
    let out = "", i = 0;
    for (;;) {
      const at = css.slice(i).search(/@media[^{]*-cr-/);
      if (at < 0) return out + css.slice(i);
      out += css.slice(i, i + at);
      let j = css.indexOf("{", i + at), depth = 0;
      for (; j < css.length; j++) {
        if (css[j] === "{") depth++;
        else if (css[j] === "}" && --depth === 0) break;
      }
      i = j + 1;
    }
  }

  // -cr-only-if: warunki dokumentu liczymy tu (EPUB, tryb renderowania), warunki
  // przypisu na stronie zamieniamy na selektor .fnarea; nieznane — reguła odpada.
  function crCondition(tokens, ctx) {
    let scope = null;
    for (const tok of tokens) {
      const neg = tok.startsWith("-"), name = neg ? tok.slice(1) : tok;
      let v;
      switch (name) {
        case "epub-document": v = true; break;
        case "fb2-document": case "txt-document": case "html-document": v = false; break;
        case "legacy": v = ctx.blockMode === 0; break;
        case "enhanced": v = ctx.blockMode !== 0; break;
        case "float-floatboxes": v = ctx.blockMode >= 2; break;
        case "line-height-normal": case "inline": v = true; break;
        case "inside-inpage-footnote": if (!neg) scope = scope || "inside"; v = true; break;
        case "inpage-footnote": if (!neg) scope = "self"; else if (scope === "inside") scope = "desc"; v = true; break;
        default: return { ok: false };
      }
      if (neg ? v && !name.includes("footnote") && name !== "inline" : !v) return { ok: false };
    }
    return { ok: true, scope };
  }

  const ABS = /(-?\d*\.?\d+)(px|pt)\b/g;
  const scaleAbs = (decl, ctx) => ctx.u === 1 ? decl : decl.replace(ABS, (m, n, unit) => `${+(n * ctx.u).toFixed(3)}${unit}`);

  function translateCss(css, ctx) {
    const inpage = [];
    let out = "";
    const src = stripCrMedia(css.replace(/\/\*[\s\S]*?\*\//g, "")).replace(/@import[^;]*;/g, "");
    for (const m of src.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      const sel = m[1].trim();
      const decls = m[2].split(";").map(d => d.trim()).filter(Boolean);
      const cond = decls.find(d => /^-cr-only-if\s*:/.test(d));
      let scope = null;
      if (cond) {
        const r = crCondition(cond.split(":")[1].trim().split(/\s+/), ctx);
        if (!r.ok) continue;
        scope = r.scope;
      }
      const hint = decls.find(d => /^-cr-hint\s*:.*\bfootnote-inpage\b/.test(d));
      if (hint) inpage.push(sel);
      const keep = decls.filter(d => !/^-cr-/.test(d)).map(d => scaleAbs(d, ctx));
      if (!keep.length) continue;
      const parts = sel.split(",").map(x => x.trim()).filter(x => x && x !== "autoBoxing");
      const scoped = parts.map(x => scope === "self" ? `.fnarea > ${x}` : scope === "desc" ? `.fnarea > * ${x}` : scope === "inside" ? `.fnarea ${x}` : x);
      if (scoped.length) out += `${scoped.join(", ")} { ${keep.join("; ")}; }\n`;
    }
    return { css: out, inpage };
  }

  // ---------------------------------------------------------------- strona przykładowa

  const IMG = "data:image/svg+xml," + encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="140" viewBox="0 0 240 140">` +
    `<rect width="240" height="140" fill="#eee"/><path d="M0 110 L60 60 L100 90 L150 40 L240 105 L240 140 L0 140Z" fill="#777"/>` +
    `<circle cx="190" cy="32" r="14" fill="#bbb"/><path d="M0 122 Q60 112 120 124 T240 118" stroke="#333" stroke-width="3" fill="none"/></svg>`);

  const BOOKS = {
    pl: { title: "Brzegi i przeprawy", author: "Anna Przykładowa", chapter: "III. Nad rzeką", page: 57, total: 312 },
    en: { title: "Banks and Crossings", author: "Anna Example", chapter: "III. By the River", page: 57, total: 312 },
  };
  // Strona przykładowa ma język panelu (angielski panel nie pokazuje polskiego tekstu).
  const sampleLang = () => (typeof I18n !== "undefined" && I18n.lang() === "en") ? "en" : "pl";
  const bookNow = () => BOOKS[sampleLang()];

  // Arkusz „wydawcy” — wyłączany przez „Style osadzone” (copt_embedded_css).
  const PUBLISHER_CSS = `
h1.ch { text-align: center; margin-top: 1.4em; }
h2.sub { text-align: center; font-style: italic; font-weight: normal; }
p.first { text-indent: 0; }
span.dropcap { float: left; font-size: 3.1em; line-height: 0.85; margin: 0.05em 0.08em 0 0; font-weight: bold; }
.sc { font-variant: small-caps; }
div.poem { margin: 0.6em 0 0.6em 2em; }
div.poem p { text-indent: 0; text-align: left; }
div.poem p.in { margin-left: 1.5em; }
figure { margin: 0.8em 0; text-align: center; text-indent: 0; }
figcaption { font-size: 85%; font-style: italic; }
p.note-ref-end { text-indent: 0; }`;

  // Tekst z miękkimi łącznikami (&shy;) wg wzorców pl (left 2, right 2 — jak w KOReaderze):
  // przeglądarki bez słownika polskiego (np. Chromium na Linuksie) też podzielą wyrazy.
  const SAMPLE = `
<h1 class="ch">Rozdział trzeci</h1>
<h2 class="sub">Nad rzeką, o świcie</h2>
<h3>1. Przeprawa</h3>
<p class="first"><span class="dropcap">R</span>zeka o tej porze była szara i nie&shy;ru&shy;cho&shy;ma, jakby ktoś roz&shy;lał po łą&shy;kach roz&shy;to&shy;pio&shy;ną cynę. Prze&shy;woź&shy;nik stał już przy pro&shy;mie i palił fajkę, przy&shy;glą&shy;da&shy;jąc się nad&shy;cho&shy;dzą&shy;cym z&nbsp;nie&shy;prze&shy;nik&shy;nio&shy;ną cier&shy;pli&shy;wo&shy;ścią czło&shy;wie&shy;ka, który wi&shy;dział setki po&shy;dob&shy;nych po&shy;ran&shy;ków<a href="#fn1" id="ref1" role="doc-noteref" type="noteref"><sup>1</sup></a>.</p>
<p>Naj&shy;praw&shy;do&shy;po&shy;dob&shy;niej nikt z&nbsp;po&shy;dróż&shy;nych nie zda&shy;wał sobie spra&shy;wy, że współ&shy;od&shy;po&shy;wie&shy;dzial&shy;ność za bez&shy;pie&shy;czeń&shy;stwo prze&shy;pra&shy;wy spo&shy;czy&shy;wa także na nich. Trze&shy;ba było za&shy;cho&shy;wać <em>spo&shy;kój</em>, trzy&shy;mać się <strong>po&shy;rę&shy;czy</strong> i nie wy&shy;chy&shy;lać się za burtę, zwłasz&shy;cza przy <span class="sc">Sta&shy;rym Mły&shy;nie</span>, gdzie nurt przy&shy;spie&shy;szał nie&shy;spo&shy;dzie&shy;wa&shy;nie.</p>
<p>Prze&shy;woź&shy;nik mruk&shy;nął coś pod nosem i od&shy;wią&shy;zał linę. Prom za&shy;ko&shy;ły&shy;sał się, za&shy;trzesz&shy;czał i po&shy;wo&shy;li, nie&shy;praw&shy;do&shy;po&shy;dob&shy;nie po&shy;wo&shy;li, za&shy;czął sunąć ku prze&shy;ciw&shy;le&shy;głe&shy;mu brze&shy;go&shy;wi.</p>
<blockquote><p>„Rzeka ni&shy;cze&shy;go nie od&shy;da&shy;je za darmo — ma&shy;wiał jego oj&shy;ciec — ale też ni&shy;cze&shy;go nie za&shy;bie&shy;ra bez po&shy;wo&shy;du”.</p></blockquote>
<p>Na środ&shy;ku nurtu mgła gęst&shy;nia&shy;ła. Ktoś za&shy;czął cicho nucić starą pio&shy;sen&shy;kę fli&shy;sa&shy;ków:</p>
<div class="poem">
<p>Pły&shy;nie woda, pły&shy;nie czas,</p>
<p class="in">nikt nie wróci drugi raz;</p>
<p>kto zo&shy;sta&shy;wił serce tu,</p>
<p class="in">ten je znaj&shy;dzie w szu&shy;mie snu.</p>
</div>
<p>W sa&shy;kwie na&shy;uczy&shy;cie&shy;la, który je&shy;chał do mia&shy;stecz&shy;ka po książ&shy;ki, le&shy;ża&shy;ła kart&shy;ka z&nbsp;listą spra&shy;wun&shy;ków:</p>
<ul><li>atra&shy;ment i dwa tu&shy;zi&shy;ny sta&shy;ló&shy;wek,</li><li>słow&shy;nik grec&shy;ki (<span lang="grc">λεξικόν</span>),</li><li>świe&shy;ce ło&shy;jo&shy;we.</li></ul>
<ol><li>Naj&shy;pierw pocz&shy;ta,</li><li>potem księ&shy;gar&shy;nia,</li><li>na końcu targ.</li></ol>
<figure><img class="fig" src="${IMG}" alt="Szkic: rzeka i wzgórza o świcie" width="240" height="140"><figcaption>Ryc. 1. Prze&shy;pra&shy;wa pod Sta&shy;rym Mły&shy;nem (szkic z&nbsp;no&shy;tat&shy;ni&shy;ka).</figcaption></figure>
<p>Na&shy;uczy&shy;ciel otwo&shy;rzył no&shy;tat&shy;nik i od&shy;czy&shy;tał za&shy;no&shy;to&shy;wa&shy;ny wie&shy;czo&shy;rem cytat: <span lang="grc">ἐν ἀρχῇ ἦν ὁ λόγος</span>, a pod nim arab&shy;skie przy&shy;sło&shy;wie <span lang="ar" dir="rtl">العلم نور</span> — „wie&shy;dza jest świa&shy;tłem”. Prze&shy;woź&shy;nik po&shy;ki&shy;wał głową, choć nie zro&shy;zu&shy;miał ani słowa.</p>
<table><caption>Roz&shy;kład prze&shy;praw</caption><tr><th>Pora</th><th>Kurs</th><th>Opła&shy;ta</th></tr><tr><td>świt</td><td>na lewy brzeg</td><td>2 gro&shy;sze</td></tr><tr><td>po&shy;łu&shy;dnie</td><td>na prawy brzeg</td><td>3 gro&shy;sze</td></tr></table>
<p>Kiedy do&shy;bi&shy;li do brze&shy;gu, słoń&shy;ce prze&shy;bi&shy;ło się wresz&shy;cie przez mgłę. Po&shy;dróż&shy;ni ro&shy;ze&shy;szli się każdy w&nbsp;swoją stro&shy;nę, a&nbsp;prze&shy;woź&shy;nik, jak co dzień, usiadł na pniu i pa&shy;trzył, jak rzeka zmie&shy;nia kolor z&nbsp;sza&shy;re&shy;go na złoty. Ten aka&shy;pit jest dłuż&shy;szy, żeby przejść przez gra&shy;ni&shy;cę stro&shy;ny i po&shy;ka&shy;zać, czy na dole zo&shy;sta&shy;je sa&shy;mot&shy;ny wiersz (szewc), czy na górze na&shy;stęp&shy;nej stro&shy;ny lą&shy;du&shy;je ostat&shy;ni wiersz aka&shy;pi&shy;tu (bę&shy;kart). Takie de&shy;cy&shy;zje po&shy;dej&shy;mu&shy;je sil&shy;nik przy ła&shy;ma&shy;niu stron, za&shy;leż&shy;nie od usta&shy;wień po&shy;pra&shy;wek stylu.</p>
<p>Rzeka pły&shy;nę&shy;ła dalej, obo&shy;jęt&shy;na na ludz&shy;kie spra&shy;wy, jak pły&shy;nę&shy;ła przed stu laty i jak bę&shy;dzie pły&shy;nąć jutro.</p>
<aside id="fn1" role="doc-footnote" type="footnote"><p class="note-ref-end"><a href="#ref1">1</a> Prze&shy;woź&shy;nik pra&shy;co&shy;wał przy tej prze&shy;pra&shy;wie od czter&shy;dzie&shy;stu lat; prze&shy;jął ją po ojcu.</p></aside>`;

  // Angielski odpowiednik strony przykładowej (te same elementy, miękkie łączniki wg wzorców en).
  const SAMPLE_EN = `
<h1 class="ch">Chapter Three</h1>
<h2 class="sub">By the River, at Dawn</h2>
<h3>1. The Crossing</h3>
<p class="first"><span class="dropcap">T</span>he river at that hour was grey and mo&shy;tion&shy;less, as if someone had poured melted tin across the mead&shy;ows. The fer&shy;ry&shy;man was already stand&shy;ing by the raft, smok&shy;ing his pipe and watch&shy;ing the new&shy;com&shy;er with the un&shy;shak&shy;able pa&shy;tience of a man who had seen hun&shy;dreds of such morn&shy;ings<a href="#fn1" id="ref1" role="doc-noteref" type="noteref"><sup>1</sup></a>.</p>
<p>Most likely none of the pas&shy;sen&shy;gers real&shy;ised that re&shy;spon&shy;si&shy;bil&shy;ity for the safe&shy;ty of the cross&shy;ing rest&shy;ed on them as well. One had to keep <em>calm</em>, hold on to the <strong>rail</strong> and not lean over the side, es&shy;pe&shy;cial&shy;ly near the <span class="sc">Old Mill</span>, where the cur&shy;rent quick&shy;ened with&shy;out warn&shy;ing.</p>
<p>The fer&shy;ry&shy;man mut&shy;tered some&shy;thing and un&shy;tied the rope. The raft rocked, creaked and slow&shy;ly, im&shy;prob&shy;a&shy;bly slow&shy;ly, be&shy;gan to glide to&shy;ward the op&shy;po&shy;site bank.</p>
<blockquote><p>&ldquo;The river gives noth&shy;ing for free,&rdquo; his fa&shy;ther used to say, &ldquo;but it takes noth&shy;ing with&shy;out a rea&shy;son.&rdquo;</p></blockquote>
<p>In mid&shy;stream the fog thick&shy;ened. Some&shy;one began to hum an old song of the raft&shy;men:</p>
<div class="poem">
<p>Wa&shy;ter flows and time flows too,</p>
<p class="in">none comes back the way they knew;</p>
<p>who leaves a heart be&shy;hind them here</p>
<p class="in">finds it in the dream&shy;ing weir.</p>
</div>
<p>In the bag of the teach&shy;er, who was head&shy;ing to the town for books, lay a slip of pa&shy;per with a shop&shy;ping list:</p>
<ul><li>ink and two boxes of pen&shy;cils,</li><li>a Greek dic&shy;tion&shy;ary (<span lang="grc">λεξικόν</span>),</li><li>tal&shy;low can&shy;dles.</li></ul>
<ol><li>First the post of&shy;fice,</li><li>then the book&shy;shop,</li><li>last of all the mar&shy;ket.</li></ol>
<figure><img class="fig" src="${IMG}" alt="Sketch: a river and hills at dawn" width="240" height="140"><figcaption>Fig. 1. The cross&shy;ing at the Old Mill (a sketch from the note&shy;book).</figcaption></figure>
<p>The teach&shy;er opened the note&shy;book and read out a quo&shy;ta&shy;tion he had writ&shy;ten down the eve&shy;ning be&shy;fore: <span lang="grc">ἐν ἀρχῇ ἦν ὁ λόγος</span>, and be&shy;low it an Ara&shy;bic prov&shy;erb, <span lang="ar" dir="rtl">العلم نور</span>, &ldquo;knowl&shy;edge is light&rdquo;. The fer&shy;ry&shy;man nod&shy;ded, though he did not un&shy;der&shy;stand a word.</p>
<table><caption>Cross&shy;ing time&shy;table</caption><tr><th>Time</th><th>Route</th><th>Fare</th></tr><tr><td>dawn</td><td>to the left bank</td><td>2 pence</td></tr><tr><td>noon</td><td>to the right bank</td><td>3 pence</td></tr></table>
<p>When they reached the shore, the sun at last broke through the fog. The pas&shy;sen&shy;gers went their sep&shy;a&shy;rate ways, and the fer&shy;ry&shy;man, as ev&shy;ery day, sat down on a stump and watched the river change its col&shy;our from grey to gold. This para&shy;graph is long&shy;er on pur&shy;pose, so that it crosses the page bound&shy;ary and shows wheth&shy;er a lone line is left at the bot&shy;tom (a widow) or the last line of the para&shy;graph lands at the top of the next page (an or&shy;phan). The en&shy;gine makes such de&shy;ci&shy;sions when it breaks pages, de&shy;pend&shy;ing on the style tweaks.</p>
<p>The river flowed on, in&shy;dif&shy;fer&shy;ent to hu&shy;man af&shy;fairs, as it had flowed a hun&shy;dred years ago and would flow to&shy;mor&shy;row.</p>
<aside id="fn1" role="doc-footnote" type="footnote"><p class="note-ref-end"><a href="#ref1">1</a> The fer&shy;ry&shy;man had worked at this cross&shy;ing for for&shy;ty years; he had tak&shy;en it over from his fa&shy;ther.</p></aside>`;

  // ---------------------------------------------------------------- dokument ramki

  // Główny krój, a gdy go brak w przeglądarce — ogólny szeryfowy (nie pierwszy z listy
  // zapasowych, bo tam jest FreeSans). Zapasowe KOReadera dalej łatają brakujące znaki.
  function fontStack(s, alias) {
    const q = n => `"${n}"`;
    const main = alias || fontName(val(s, "cre_font")) || KOD?.preview?.default_font || "Noto Serif";
    const rest = [fontName(val(s, "fallback_font")), ...(KOD?.preview?.fallback_fonts || [])].filter(n => n && n !== main && n !== alias);
    return [q(main), "serif", ...[...new Set(rest)].map(q)].join(", ");
  }

  // normalLH: zmierzony stosunek line-height:normal do rozmiaru czcionki (crengine
  // liczy interlinię 100 % od metryki kroju, nie od stałej 1,2).
  function buildDoc(s, p, opt = {}) {
    const m = metrics(s, p);
    const ctx = { blockMode: m.blockMode, u: m.u };
    const base = translateCss(KOD?.preview?.epub_css || "", ctx);
    const tw = activeTweaks(s).map(t => translateCss(t.css, ctx));
    const lhTweak = activeTweaks(s).map(t => /^normal_line-height_([\d.]+)$/.exec(t.id)).filter(Boolean).pop();
    const normal = lhTweak ? Number(lhTweak[1]) / 100 : (opt.normalLH || 1.2);
    const lh = +(normal * m.lineSpacing / 100).toFixed(4);
    const [scale] = m.wordSpacing;
    const gammaShadow = m.gamma > 1 ? `-webkit-text-stroke: ${+(Math.min(0.06, 0.012 * Math.log2(m.gamma))).toFixed(4)}em currentColor;` : "";
    const gammaColor = m.gamma < 1 ? "#3a3a3a" : "#000";
    const contentH = p.h - m.top - m.bottom - m.headerH;
    const faceCss = (opt.faces || []).map(f =>
      `@font-face { font-family: "${fontName(f.family)}"; src: url("${String(f.url).replace(/["\\<>\s]/g, "")}"); font-weight: ${f.weight}; font-style: ${f.style}; }`).join("\n");
    const css = `${faceCss}
html { font-size: ${m.fs}px; }
html, body { margin: 0; padding: 0; background: #fff; }
body { width: ${p.w}px; height: ${p.h}px; overflow: hidden; position: relative; color: ${gammaColor};
  font-family: ${fontStack(s)}; font-size: ${m.fs}px; line-height: ${lh};
  font-weight: ${Math.round(400 + m.weight * 100)}; ${gammaShadow}
  word-spacing: ${+((scale / 100 - 1) * 0.25).toFixed(4)}em;
  font-kerning: ${m.kerning === 0 ? "none" : "normal"}; font-variant-ligatures: ${m.kerning >= 3 ? "common-ligatures" : "none"};
  ${p.gray ? "filter: grayscale(1);" : ""} }
.book { orphans: 1; widows: 1; hyphens: auto; -webkit-hyphens: auto; }
b, strong, th, dt, h1, h2, h3, h4, h5, h6, span.dropcap { font-weight: ${Math.min(1000, Math.round(700 + m.weight * 100))}; }
h2.sub { font-weight: ${Math.round(400 + m.weight * 100)}; }
img.fig { width: ${+(240 * m.u).toFixed(1)}px; height: auto; max-width: 100%; }
.pages { position: absolute; left: ${m.left}px; top: ${m.top + m.headerH}px; width: ${p.w - m.left - m.right}px;
  height: ${contentH}px; overflow: hidden; }
.paged .book { height: 100%; column-width: ${p.w - m.left - m.right}px; column-gap: 0; column-fill: auto; }
.fnarea { position: absolute; left: ${m.left}px; width: ${p.w - m.left - m.right}px; bottom: ${m.bottom}px; font-size: 0.8rem; }
.fnarea::before { content: ""; display: block; width: 30%; border-top: 1px solid #000; margin-bottom: 0.3em; }
.fnarea aside { display: block; }
.ftr { position: absolute; left: ${m.left}px; right: ${m.right}px; bottom: 0; height: ${m.footerH}px; display: flex; align-items: center; gap: ${Math.round(m.footerFs * 0.6)}px;
  font: ${m.footerFs}px/1 "${fontName(KOD?.preview?.header_font) || "Noto Sans"}", sans-serif; color: #000; -webkit-text-stroke: 0; white-space: nowrap; }
.ftr .bar { flex: 1; min-width: 20%; height: ${scaleBySize(m.footer.progress_style_thin ? 3 : 7, p)}px; border: 1px solid #000; position: relative; }
.ftr .bar i { position: absolute; inset: 0 auto 0 0; background: #000; }
.ftr .bar b { position: absolute; top: -3px; bottom: -3px; width: 2px; background: #000; }
.ftr .sep { opacity: .6; }
.hdr { position: absolute; left: ${m.left}px; right: ${m.right}px; top: ${m.top}px; height: ${m.headerH}px; display: flex; justify-content: space-between; align-items: center;
  font: ${m.headerFs}px/1 "${fontName(KOD?.preview?.header_font) || "Noto Sans"}", sans-serif; border-bottom: 1px solid #000; -webkit-text-stroke: 0; }
${m.blockMode < 2 ? "span.dropcap, img { float: none !important; }" : ""}`;
    return {
      m, inpage: [...base.inpage, ...tw.flatMap(t => t.inpage)],
      html: `<!doctype html><html lang="${sampleLang()}"><head><meta charset="utf-8"><style>${base.css}</style>` +
        (m.embeddedCss ? `<style>${PUBLISHER_CSS}</style>` : "") +
        `<style>${tw.map(t => t.css).join("\n")}</style><style>${css}</style></head>` +
        `<body><div class="pages${m.viewMode === 0 ? " paged" : ""}"><div class="book" lang="${sampleLang()}">${sampleLang() === "en" ? SAMPLE_EN : SAMPLE}</div></div>` +
        (m.headerOn ? `<div class="hdr"><span>${bookNow().title}</span><span>57 / 312</span></div>` : "") +
        `<div class="fnarea" hidden></div>${m.footerOn ? `<div class="ftr" aria-hidden="true"></div>` : ""}</body></html>`,
    };
  }

  // Pasek stanu KOReadera: jeden element albo wszystkie naraz, z paskiem postępu obok.
  const FOOTER_ITEMS = {
    page_progress: (pg) => `${pg} / ${bookNow().total}`,
    pages_left_book: (pg) => `↣ ${bookNow().total - pg}`,
    time: () => "⌚ 07:42",
    pages_left: () => "⇒ 6",
    battery: () => "▮ 83%",
    percentage: (pg) => `⤠ ${Math.round(pg / bookNow().total * 100)}%`,
    book_time_to_read: () => "⏳ 7 h 12 min",
    chapter_time_to_read: () => "⤻ 9 min",
    frontlight: () => "☼ 12",
    mem_usage: () => "▤ 84 MiB",
    wifi_status: () => "Wi-Fi",
    book_title: () => bookNow().title,
    book_author: () => bookNow().author,
    book_chapter: () => bookNow().chapter,
    bookmark_count: () => "☆ 3",
    chapter_progress: (pg) => `${pg - 50} / 14`,
  };
  const footerOrder = () => (KOD?.opts.find(o => o.key === "footer")?.flags || []).map(f => f.k).filter(k => FOOTER_ITEMS[k]);
  const footerItemKeys = ft => footerOrder().filter(k => ft[k] === true);
  function footerHTML(ft, pg) {
    let items = footerItemKeys(ft).map(k => FOOTER_ITEMS[k](pg));
    if (!ft.all_at_once) items = items.slice(0, 1);
    const esc = x => String(x).replace(/[&<>]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[c]);
    const text = items.map(esc).join(ft.items_separator === "bar" ? ' <span class="sep">|</span> ' : "  ");
    const pct = (pg / bookNow().total * 100).toFixed(1);
    const bar = ft.disable_progress_bar ? "" :
      `<span class="bar"><i style="width:${pct}%"></i>${ft.toc_markers ? '<b style="left:18%"></b><b style="left:47%"></b><b style="left:71%"></b>' : ""}</span>`;
    return ft.progress_bar_position === "below" ? text : bar + (text ? `<span>${text}</span>` : "");
  }

  // ---------------------------------------------------------------- panel (DOM)

  const st = { open: false, id: null, key: null, label: "", base: null, cur: null, cand: undefined, hasCand: false,
    mode: "po", page: 0, pages: 1, prof: null, devices: [], docs: {}, lh: {}, custom: null,
    lib: [], libSig: "", loader: null };
  const PROF_KEY = "koligilo.preview.profile";
  const MODE_KEY = "koligilo.preview.mode";
  const CUSTOM_KEY = "koligilo.preview.custom";
  try {
    st.prof = localStorage.getItem(PROF_KEY); st.mode = localStorage.getItem(MODE_KEY) || "po";
    st.custom = JSON.parse(localStorage.getItem(CUSTOM_KEY) || "null");
  } catch { /* bez pamięci */ }

  const $ = id => document.getElementById(id);
  // Lista do wyboru: ekrany zgłoszone przez czytniki, potem wbudowane (bez tych, które
  // dubluje któryś zgłoszony czytnik), na końcu własny. Wbudowane po modelu to zapas
  // dla czytników ze starym pluginem, który ekranu jeszcze nie zgłasza.
  function allProfiles() {
    const fromDev = st.devices.map(deviceProfile).filter(Boolean);
    const covered = x => st.devices.some(d => deviceProfile(d) && x.re.test(devText(d)));
    return [...fromDev, ...PROFILES.filter(x => !covered(x)), customProfile(st.custom) || customProfile(CUSTOM_DEFAULT)];
  }
  const profile = () => { const all = allProfiles(); return all.find(p => p.id === st.prof) || all[0]; };

  // stosunek line-height:normal do rozmiaru dla danego stosu czcionek (w oknie panelu)
  function normalLH(stack) {
    if (st.lh[stack]) return st.lh[stack];
    const el = document.createElement("span");
    el.style.cssText = `position:absolute;visibility:hidden;font:100px/normal ${stack};white-space:nowrap`;
    el.textContent = "Ąg";
    document.body.append(el);
    const r = el.getBoundingClientRect().height / 100;
    el.remove();
    return (st.lh[stack] = r > 0.8 && r < 2 ? r : 1.2);
  }

  // czy krój jest w tej przeglądarce (porównanie szerokości z krojem zastępczym)
  function hasFont(name) {
    const c = document.createElement("canvas").getContext("2d");
    const probe = "Zażółć gęślą jaźń 0123";
    return ["monospace", "serif"].some(g => {
      c.font = `40px ${g}`; const a = c.measureText(probe).width;
      c.font = `40px "${name}", ${g}`; return c.measureText(probe).width !== a;
    });
  }

  // Kroje z biblioteki czcionek koligilo (TASK-89): komputer z panelem zwykle nie ma krojów z czytnika,
  // więc bez nich zmiana czcionki nie byłaby w podglądzie widoczna. Plik dostajemy od panelu przez
  // loader (sha → Promise<{name, url}|null>); do ramki idzie jako @font-face z adresu blob:, a rodzina
  // „name” jest zarejestrowana w oknie panelu (do pomiaru interlinii).
  const FACES_MAX = 8;
  const normFam = n => String(n || "").toLowerCase().replace(/[^a-z0-9]/g, "");
  function faceTraits(file) {
    const n = String(file).toLowerCase();
    const weight = /thin|hairline/.test(n) ? 100 : /extra-?light|ultra-?light/.test(n) ? 200 : /light/.test(n) ? 300
      : /semi-?bold|demi-?bold/.test(n) ? 600 : /extra-?bold|ultra-?bold/.test(n) ? 800 : /black|heavy/.test(n) ? 900
      : /medium/.test(n) ? 500 : /bold/.test(n) ? 700 : 400;
    return { weight, style: /italic|oblique/.test(n) ? "italic" : "normal" };
  }
  const faceCache = new Map(); // sha → { name, url } | null (nie wyszło) | "busy"
  // Rodziny z biblioteki pasujące do wybranych krojów (główny i zapasowy); zwraca gotowe @font-face
  // i alias głównego kroju do pomiaru. Brakujące pliki zaczynają się ładować w tle (po załadowaniu rysujemy ponownie).
  function libFaces(s) {
    const out = { faces: [], alias: null, main: false };
    if (!st.loader || !st.lib.length) return out;
    const names = [...new Set([fontName(val(s, "cre_font")), fontName(val(s, "fallback_font"))].filter(Boolean))];
    names.forEach((name, ni) => {
      const files = st.lib.filter(f => normFam(f.family) === normFam(name)).slice(0, FACES_MAX);
      for (const f of files) {
        const c = faceCache.get(f.sha256);
        if (c === undefined) {
          faceCache.set(f.sha256, "busy");
          Promise.resolve(st.loader(f)).catch(() => null).then(r => { faceCache.set(f.sha256, r || null); if (st.open) draw(); });
        } else if (c && c !== "busy") {
          const tr = faceTraits(f.file);
          out.faces.push({ family: name, ...tr, url: c.url });
          if (ni === 0) { out.main = true; if (tr.weight === 400 && tr.style === "normal") out.alias = c.name; else if (!out.alias) out.alias = c.name; }
        }
      }
    });
    return out;
  }

  function settingsFor(which) {
    if (which === "przed") return st.base || st.cur || {};
    const cur = st.cur || {};
    return st.hasCand ? { ...cur, [st.key]: st.cand } : cur;
  }

  function mount() {
    if ($("pv")) return;
    const shell = $("shell");
    const aside = h("aside", { id: "pv", class: "pv", role: "complementary", "aria-labelledby": "pv-title", hidden: true, tabindex: "-1" },
      // TASK-32: na szerokim oknie panel stoi na stałe po prawej, bez zamykania; na węższym (TASK-73)
      // otwiera go „Podgląd strony” w nagłówku widoku, a zamyka „×” albo Esc (pvNarrowSet w app.js)
      h("div", { class: "pv-head" },
        h("div", {},
          h("h2", { id: "pv-title" }, t("Podgląd strony")),
          h("p", { id: "pv-sub", class: "pv-sub" })),
        h("button", { type: "button", class: "pv-x", "aria-label": t("Zamknij podgląd"), onclick: () => { if (typeof pvNarrowSet === "function") pvNarrowSet(false); } }, "×")),
      h("div", { class: "pv-bar" },
        h("label", { class: "pv-prof" }, h("span", {}, t("Ekran")),
          h("select", { id: "pv-prof", onchange: ev => { st.prof = ev.target.value; try { localStorage.setItem(PROF_KEY, st.prof); } catch {} st.page = 0; draw(); } })),
        h("div", { id: "pv-mode", class: "seg", role: "radiogroup", "aria-label": t("Porównanie") },
          [["przed", t("Przed")], ["po", t("Po")], ["obok", t("Obok siebie")]].map(([v, l]) => h("button", {
            type: "button", role: "radio", "data-v": v,
            onclick: () => { st.mode = v; try { localStorage.setItem(MODE_KEY, v); } catch {} draw(); } }, l)))),
      h("div", { id: "pv-custom", class: "pv-custom", hidden: true },
        [["w", t("Szerokość (px)")], ["h", t("Wysokość (px)")], ["ppi", "ppi"]].map(([k, l]) => h("label", {}, h("span", {}, l),
          h("input", { type: "number", inputmode: "numeric", "data-k": k, min: 50, step: 1, oninput: customInput }))),
        h("label", { class: "pv-custom-color" }, h("input", { type: "checkbox", "data-k": "color", onchange: customInput }), h("span", {}, t("kolorowy"))),
        h("p", { id: "pv-custom-err", class: "pv-custom-err", role: "alert" })),
      h("p", { id: "pv-err", class: "pv-err", role: "alert", hidden: true }),
      h("div", { id: "pv-stage", class: "pv-stage" }),
      h("div", { class: "pv-nav" },
        h("button", { type: "button", id: "pv-prev", "aria-label": t("Poprzednia strona"), onclick: () => flip(-1) }, "‹"),
        h("span", { id: "pv-pg", "aria-live": "polite" }),
        h("button", { type: "button", id: "pv-next", "aria-label": t("Następna strona"), onclick: () => flip(1) }, "›")),
      h("p", { id: "pv-metrics", class: "pv-metrics" }),
      // zamiast wyłączonego przycisku „Wierny podgląd” zdanie, które da się przeczytać (TASK-69)
      h("p", { class: "pv-note" },
        t("To przybliżenie w przeglądarce, nie obraz z KOReadera: łamanie wierszy i stron może się różnić o kilka wierszy. Wierny podgląd w silniku KOReadera jest w przygotowaniu.")));
    shell.append(aside);
    new ResizeObserver(() => st.open && fit()).observe(aside);
  }

  // Formularz „Inny ekran”: poprawne liczby zapisują się w przeglądarce i rysują podgląd
  // (z krótkim opóźnieniem, żeby pisanie nie przebudowywało ramki przy każdej cyfrze).
  let customTimer = 0;
  function customInput() {
    const v = {};
    for (const i of document.querySelectorAll("#pv-custom input")) v[i.dataset.k] = i.type === "checkbox" ? i.checked : i.value;
    const good = customProfile(v);
    $("pv-custom-err").textContent = good ? "" : t("Podaj szerokość i wysokość 200–10000 px oraz ppi 50–1000.");
    for (const i of document.querySelectorAll("#pv-custom input[type=number]")) i.setAttribute("aria-invalid", String(!good));
    if (!good) return;
    st.custom = { w: good.w, h: good.h, ppi: good.ppi, color: !good.gray };
    try { localStorage.setItem(CUSTOM_KEY, JSON.stringify(st.custom)); } catch { /* bez pamięci */ }
    clearTimeout(customTimer);
    customTimer = setTimeout(() => { st.page = 0; draw(); }, 250);
  }

  function drawCustom(p) {
    const box = $("pv-custom");
    box.hidden = p.id !== "custom";
    if (box.hidden) return;
    for (const i of box.querySelectorAll("input")) {
      if (i === document.activeElement) continue;
      if (i.type === "checkbox") i.checked = !p.gray; else i.value = p[i.dataset.k];
    }
  }

  function frameBox(which) {
    const box = h("figure", { class: "pv-frame", "data-w": which },
      h("figcaption", {}),
      h("div", { class: "pv-screen" }, h("iframe", { title: which === "przed" ? t("Podgląd strony: przed zmianą") : t("Podgląd strony: po zmianie"),
        sandbox: "allow-same-origin", tabindex: "-1", onload: ev => layoutFrame(ev.target, which) })));
    return box;
  }

  function caption(which) {
    const o = OPT.get(st.key);
    const v = settingsFor(which)[st.key];
    // dopiski w jednym nawiasie (TASK-73): „Po: 22 (domyślne, bez zmian)” zamiast dwóch nawiasów z rzędu
    let txt = "";
    const notes = [];
    if (o && typeof fmtValue === "function" && o.values) {
      txt = fmtValue(o, v === undefined ? o.default : v);
      if (v === undefined) notes.push(t("domyślne"));
    } else if (o?.kind === "font") {
      txt = v ? String(v) : KOD.preview.default_font;
      if (!v) notes.push(t("domyślna"));
    }
    // brak wartości po obu stronach = „bez zmian”; luaSerialize(null) rzuca, więc nie podajemy mu nil (TASK-69)
    const ser = v => { if (v == null) return ""; try { return LUA.luaSerialize(v); } catch { return null; } };
    const a = ser(settingsFor("po")[st.key]), b = ser(settingsFor("przed")[st.key]);
    const same = which === "po" && a !== null && a === b;
    if (same) notes.push(t("bez zmian"));
    const extra = notes.length ? (txt ? " " : ": ") + "(" + notes.join(", ") + ")" : "";
    return (which === "przed" ? t("Przed") : t("Po")) + (txt ? ": " + txt : "") + extra;
  }

  // Błąd rysowania nie może zostawić pustej kartki bez słowa (TASK-69): komunikat zamiast podglądu.
  function draw() {
    const err = $("pv-err");
    try {
      drawPage();
      if (err) err.hidden = true;
    } catch (e) {
      console.warn("koligilo preview:", e);
      if (!err) return;
      err.textContent = t("Nie udało się narysować podglądu tej wartości. Zapisane ustawienia są bezpieczne, a reszta panelu działa.");
      err.hidden = false;
    }
  }

  function drawPage() {
    if (!st.open) return;
    const p = profile();
    const sel = $("pv-prof");
    sel.replaceChildren(...allProfiles().map(x => {
      const dev = x.dev || x.id === "custom" ? "" : st.devices.filter(d => x.re.test(devText(d))).map(d => d.name).join(", ");
      return h("option", { value: x.id, selected: x.id === p.id || null }, x.label + ` · ${x.w}×${x.h}` + (dev ? " · " + t("jak %1", dev) : ""));
    }));
    drawCustom(p);
    for (const b of $("pv-mode").children) b.setAttribute("aria-checked", String(b.dataset.v === st.mode));
    $("pv-sub").textContent = st.label;
    const want = st.mode === "obok" ? ["przed", "po"] : [st.mode];
    const stage = $("pv-stage");
    stage.classList.toggle("two", want.length === 2);
    for (const f of [...stage.children]) if (!want.includes(f.dataset.w)) f.remove();
    for (const w of want) {
      let f = stage.querySelector(`[data-w="${w}"]`);
      if (!f) { f = frameBox(w); stage.append(f); }
      if (w === "przed" && stage.firstChild !== f) stage.prepend(f);
      const cap = f.querySelector("figcaption");
      cap.textContent = caption(w);
      cap.title = w === "po" ? t("Najedź na inną wartość albo wpisz własną, żeby zobaczyć ją przed zapisaniem") : "";
      const s = settingsFor(w);
      const lf = libFaces(s);
      const doc = buildDoc(s, p, { normalLH: normalLH(fontStack(s, lf.alias)), faces: lf.faces });
      const fr = f.querySelector("iframe");
      fr._pv = doc;
      fr.style.width = p.w + "px"; fr.style.height = p.h + "px";
      if (fr.srcdoc !== doc.html) fr.srcdoc = doc.html; else layoutFrame(fr, w);
    }
    const s = settingsFor(want[want.length - 1]);
    const m = metrics(s, p);
    const font = fontName(val(s, "cre_font")) || KOD.preview.default_font;
    $("pv-metrics").textContent =
      t("%1, %2×%3 px, %4 ppi. Czcionka %5 → %6 px ekranu (KOReader: rozmiar × krótszy bok / 600).", p.label, p.w, p.h, p.ppi, String(num(s, "copt_font_size")).replace(".", DEC), m.fs) +
      " " + t("Marginesy: L %1, P %2, G %3, D %4 px", m.left, m.right, m.top, m.bottom) +
      (m.footerOn && !m.footer.reclaim_height ? " " + t("(w tym pasek stanu %1 px)", m.footerH) : "") + "." +
      " " + t("Interlinia %1 %.", m.lineSpacing) +
      (m.footerOn && !m.footer.all_at_once && footerItemKeys(m.footer).length > 1
        ? " " + t("Pasek stanu pokazuje tu jeden element naraz (KOReader przełącza je dotknięciem), więc włączenie kolejnych nie zmienia kartki.") : "") +
      (hasFont(font) || libFaces(s).main ? "" : " " + t("Kroju „%1” nie ma w tej przeglądarce — podgląd użył zastępczego.", font)) +
      (num(s, "copt_visible_pages") === 2 ? " " + (p.w > p.h ? t("Dwie kolumny KOReader pokazuje w poziomie, ale podgląd rysuje jedną.") : t("Dwie kolumny KOReader pokazuje tylko w poziomie — podgląd jest pionowy.")) : "");
    fit();
  }

  // po załadowaniu ramki: przypisy na stronie, liczba stron, pasek stanu
  function layoutFrame(fr, which) {
    const d = fr.contentDocument, doc = fr._pv;
    if (!d || !doc || !d.body) return;
    const pages = d.querySelector(".pages"), fn = d.querySelector(".fnarea");
    if (!pages) return;
    const W = pages.clientWidth;
    let fnEls = [];
    for (const sel of doc.inpage) { try { fnEls.push(...d.querySelectorAll(sel)); } catch { /* selektor spoza przeglądarki */ } }
    fnEls = [...new Set(fnEls)].filter(e => d.querySelector(".book").contains(e));
    if (fnEls.length && fn) {
      fn.append(...fnEls); fn.hidden = false;
      pages.style.height = (pages.clientHeight - fn.offsetHeight - Math.round(doc.m.fs * 0.5)) + "px";
    }
    const book = d.querySelector(".book");
    const n = doc.m.viewMode === 0 ? Math.max(1, Math.round(book.scrollWidth / W)) : 1;
    if (which === (st.mode === "obok" ? "po" : st.mode)) st.pages = n;
    const pg = Math.min(st.page, n - 1);
    pages.scrollLeft = pg * W;
    if (fn && fnEls.length) {
      const ref = d.getElementById("ref1");
      const refPage = ref ? Math.floor((ref.getBoundingClientRect().left - pages.getBoundingClientRect().left + pages.scrollLeft) / W) : 0;
      fn.hidden = refPage !== pg;
    }
    const ftr = d.querySelector(".ftr");
    if (ftr) ftr.innerHTML = footerHTML(doc.m.footer, bookNow().page + pg);
    const hdr = d.querySelector(".hdr span:last-child");
    if (hdr) hdr.textContent = `${bookNow().page + pg} / ${bookNow().total}`;
    $("pv-pg").textContent = t("strona %1 z %2", Math.min(st.page, st.pages - 1) + 1, st.pages);
    $("pv-prev").disabled = st.page <= 0;
    $("pv-next").disabled = st.page >= st.pages - 1;
  }

  function flip(d) {
    st.page = Math.max(0, Math.min(st.pages - 1, st.page + d));
    for (const fr of document.querySelectorAll("#pv-stage iframe")) layoutFrame(fr, fr.closest("figure").dataset.w);
  }

  // skala ramek do szerokości panelu (i wysokości okna), z zachowaniem proporcji ekranu
  function fit() {
    const stage = $("pv-stage"), p = profile();
    if (!stage) return;
    const frames = [...stage.querySelectorAll(".pv-frame")];
    const gap = 12, availW = (stage.clientWidth - gap * (frames.length - 1)) / frames.length;
    // Cała kartka (z dolnym marginesem i paskiem stanu) ma się mieścić w panelu bez przewijania (TASK-89):
    // wysokość = to, co zostaje pod nagłówkiem i paskiem wyboru, minus podpis ramki i nawigacja stron.
    // Opis wymiarów i zdanie o przybliżeniu przewijają się pod spodem. Poniżej 300 px nie zmniejszamy.
    let availH = Math.max(240, window.innerHeight - 250);
    const aside = $("pv");
    if (aside && aside.clientHeight > 0 && frames.length) {
      const top = stage.getBoundingClientRect().top - aside.getBoundingClientRect().top + aside.scrollTop;
      const cap = (frames[0].querySelector("figcaption")?.offsetHeight || 0) + 4;
      const nav = aside.querySelector(".pv-nav");
      availH = Math.max(300, aside.clientHeight - top - cap - (nav ? nav.offsetHeight : 0) - 28);
    }
    const k = Math.max(0.05, Math.min(1, availW / p.w, availH / p.h)); // nigdy powyżej 1:1
    for (const f of frames) {
      const scr = f.querySelector(".pv-screen"), fr = f.querySelector("iframe");
      scr.style.width = Math.floor(p.w * k) + "px"; scr.style.height = Math.floor(p.h * k) + "px";
      fr.style.transform = `scale(${k})`;
    }
  }

  function open(o) {
    mount();
    const changed = st.id !== o.id;
    Object.assign(st, { id: o.id, key: o.key, label: o.label, cur: o.settings });
    if (changed || !st.open) { st.base = o.settings; st.cand = undefined; st.hasCand = false; st.page = 0; }
    st.devices = o.devices || [];
    setLib(o.fonts);
    if (!st.prof && o.devices) {
      const hit = allProfiles().find(p => p.dev || (p.re && o.devices.some(d => p.re.test(devText(d)))));
      if (hit) st.prof = hit.id;
    }
    st.open = true;
    $("pv").hidden = false;
    $("shell").classList.add("pv-open");
    draw();
  }

  function close() {
    if (!st.open) return;
    st.open = false;
    $("pv").hidden = true;
    $("shell").classList.remove("pv-open");
    st.id = null;
  }

  // odświeżenie wspólnych wartości (co 3 s): przerysuj tylko, gdy coś się zmieniło
  function update(settings, devices, fonts) {
    if (!st.open) return;
    const sig = x => { try { return LUA.luaSerialize(Object.fromEntries(Object.entries(x || {}).filter(([, v]) => v !== undefined))); } catch { return Math.random(); } };
    st.devices = devices || st.devices;
    const libChanged = setLib(fonts);
    if (sig(settings) === sig(st.cur)) { if (libChanged) draw(); return; }
    st.cur = settings;
    // zapisana zmiana przy trybie „Przed” wyglądałaby jak brak reakcji: pokaż „Po” (bez zapamiętywania wyboru)
    if (st.mode === "przed") st.mode = "po";
    draw();
  }

  // lista plików z biblioteki (tylko zaakceptowane); true, gdy się zmieniła
  function setLib(fonts) {
    if (!Array.isArray(fonts)) return false;
    const lib = fonts.filter(f => f && f.sha256 && f.approved !== false);
    const sig = lib.map(f => f.sha256).sort().join();
    if (sig === st.libSig) return false;
    st.lib = lib; st.libSig = sig;
    return true;
  }

  // wartość „po” zanim klikniesz (najechanie na preset, wpisywanie); undefined = brak
  function candidate(id, value) {
    if (!st.open || id !== st.id) return;
    const has = value !== undefined;
    if (has === st.hasCand && (!has || LUA.luaSerialize(value) === LUA.luaSerialize(st.cand))) return;
    st.cand = value; st.hasCand = has;
    if (has && st.mode === "przed") st.mode = "po";
    draw();
  }

  return { PROFILES, deviceProfile, customProfile, scaleBySize, metrics, translateCss, buildDoc, footerHTML, SAMPLE, SAMPLE_EN,
    open, close, update, candidate, setFontLoader: fn => { st.loader = fn; }, faceTraits,
    isOpen: () => st.open, current: () => st.id };
})();

if (typeof module !== "undefined") module.exports = Preview;

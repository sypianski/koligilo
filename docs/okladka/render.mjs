// Renders okladka.html to JPG via headless Chromium (CDP, no dependencies; Node >= 22).
// Usage: node render.mjs <output-directory>   (CHROME=... points to another browser)
// Produces okladka-<lang>.jpg (1200x630, og:image) and okladka-<lang>@2x.jpg (2400x1260, for pasting).
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const out = path.resolve(process.argv[2] || "okladka-out");
const page = pathToFileURL(path.join(path.dirname(fileURLToPath(import.meta.url)), "okladka.html")).href;
const profile = path.join(out, "profile");
const port = 9347;
fs.mkdirSync(out, { recursive: true });

const chrome = spawn(process.env.CHROME || "chromium", [
  "--headless=new", `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
  "--hide-scrollbars", "--no-first-run", "--disable-gpu", "about:blank"], { stdio: "ignore" });
const sleep = ms => new Promise(r => setTimeout(r, ms));

try {
  let tab;
  for (let i = 0; i < 100 && !tab; i++) {
    try { tab = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find(t => t.type === "page"); } catch {}
    if (!tab) await sleep(200);
  }
  if (!tab) throw new Error("przeglądarka nie wystartowała");
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise(r => ws.addEventListener("open", r));
  let id = 0;
  const pending = new Map();
  ws.addEventListener("message", e => { const m = JSON.parse(e.data); pending.get(m.id)?.(m); });
  const cdp = (method, params = {}) => new Promise(r => { pending.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
  const ev = async expression => (await cdp("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true })).result?.result?.value;

  await cdp("Page.enable");
  for (const lang of ["en", "pl", "eo"]) {
    for (const [scale, suffix, quality] of [[1, "", 90], [2, "@2x", 88]]) {
      await cdp("Emulation.setDeviceMetricsOverride", { width: 1200, height: 630, deviceScaleFactor: scale, mobile: false });
      await cdp("Page.navigate", { url: `${page}?lang=${lang}` });
      await sleep(1200);
      // without web fonts the image would come out in a fallback typeface -- so we abort
      const fonts = await ev(`document.fonts.ready.then(() => Promise.all(['134px "Jacquard 12"', '55px "Alegreya"', '29px "Alegreya Sans"'].map(f => document.fonts.load(f).then(l => l.length > 0))))`);
      if (!fonts?.every(Boolean)) throw new Error(`fonty się nie wczytały (${lang})`);
      await sleep(300);
      // whether the text of the left page fits in it
      const overflow = await ev(`(() => { const l = document.querySelector('.l'); return Math.max(l.scrollHeight - l.clientHeight, l.scrollWidth - l.clientWidth); })()`);
      if (overflow > 0) throw new Error(`tekst nie mieści się (${lang}, o ${overflow} px)`);
      const shot = await cdp("Page.captureScreenshot", { format: "jpeg", quality });
      const file = path.join(out, `okladka-${lang}${suffix}.jpg`);
      fs.writeFileSync(file, Buffer.from(shot.result.data, "base64"));
      console.log(path.basename(file), Math.round(fs.statSync(file).size / 1024) + " KB");
    }
  }
  ws.close();
} finally {
  chrome.kill();
  await sleep(500);
  fs.rmSync(profile, { recursive: true, force: true });
}

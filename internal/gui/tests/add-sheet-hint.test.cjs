// Run with Node's test runner and Playwright on the module path; see README.md.
// The Add sheet shows the complete Find a provider placeholder in every
// language. Measure it in the input's font at regular and narrow widths,
// in the sheet's row and floated in the title bar.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");

const plugins = Array.from({ length: 72 }, (_, i) => ({ id: `fixture-${i}`, name: `Fixture ${i}`, icon: "generic", spec: "fixture-provider" }));
const providers = [{ id: "openai", name: "OpenAI", icon: "openai", preset: "", models: [], agents: [], key: { set: true, masked: "sk-…ab12" } }];

function server(lang) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json({ providers, presets: [], plugins, excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

// the hint, its width drawn in the box's font, and the room the box gives it
const hint = (page) => page.evaluate(() => {
  const q = document.querySelector("#addSheet .find"), cs = getComputedStyle(q);
  const s = document.createElement("span");
  s.textContent = q.placeholder;
  s.style.cssText = `position:absolute;visibility:hidden;white-space:pre;font:${cs.font};letter-spacing:${cs.letterSpacing}`;
  document.body.append(s);
  const need = s.getBoundingClientRect().width;
  s.remove();
  const bar = document.querySelector(".top").getBoundingClientRect(), f = q.getBoundingClientRect();
  // Chromium can report an input's content width for clientWidth. The
  // border box and its computed edges describe the same area in both engines.
  const room = f.width - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight) -
    parseFloat(cs.borderLeftWidth) - parseFloat(cs.borderRightWidth);
  return { text: q.placeholder, need, room, afloat: f.top >= bar.top - 1 && f.bottom <= bar.bottom + 1 };
});

async function wheel(page, dy) {
  const v = await page.locator("#view-providers").boundingBox();
  await page.mouse.move(v.x + v.width / 2, v.y + v.height / 2);
  await page.mouse.wheel(0, dy);
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the add sheet's search shows its hint whole", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
      for (const width of [1300, 1024, 900, 420, 360]) {
        await t.test(`${lang} ${width}px`, async () => {
          const context = await browser.newContext({ viewport: { width, height: 700 } });
          const page = await context.newPage();
          page.setDefaultTimeout(8000);
          page.setDefaultNavigationTimeout(60000);
          const errors = [];
          page.on("pageerror", (e) => errors.push(e.message));
          await page.route("**/*", server(lang));
          await page.goto("http://magpie.test/?view=providers");
          await page.locator("#addProvider").click();
          const sheet = page.locator("#addSheet");
          await sheet.locator(".tile").first().waitFor();
          await sheet.evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)));
          const placeholder = await page.evaluate(() => t("Find a provider"));
          if (lang !== "en") assert.notEqual(placeholder, "Find a provider", lang);
          const fits = async () => {
            const h = await hint(page);
            assert.equal(h.text, placeholder);
            assert(h.need <= h.room + 0.5, `the hint fits: ${h.need} > ${h.room} (${h.text})`);
            return h;
          };
          await page.waitForFunction(() => document.querySelector("#addSheet .find").style.getPropertyValue("--hint-w"));
          assert.equal((await fits()).afloat, false);

          // floated in the title bar: whichever hint it gives, whole
          for (let i = 0; i < 40; i++) {
            const top = await page.evaluate(() => document.querySelector("#addSheet").getBoundingClientRect().top + 60 - document.getElementById("view-providers").getBoundingClientRect().top);
            if (top < 0) break;
            await wheel(page, 120);
            await page.waitForTimeout(30);
          }
          await page.waitForTimeout(250);
          await fits();

          await page.setViewportSize({ width: Math.max(320, width - 300), height: 700 });
          await page.waitForTimeout(250);
          await fits();
          await page.setViewportSize({ width, height: 700 });
          await page.waitForTimeout(250);
          await fits();
          assert.deepEqual(errors, []);
          await context.close();
        });
      }
    }
  });
}

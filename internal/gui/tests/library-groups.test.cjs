// Library's sidebar groups shared tabs, Pi's tabs and magpie's own tools
// and definitions. Only sections with visible tabs get a heading, and a
// list with just one section has none.
// Chromium and WebKit, every language; no backend, the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/aimer";
const PI_DIR = `${HOME}/.pi/agent`;
const lib = {
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [{ id: "pi", name: "Pi", icon: "pi", skills: `${PI_DIR}/skills`, mcp: `${PI_DIR}/mcp.json` }],
  instructions: { agents: [], sets: [] }, foundServers: [], projects: [], foundSkills: [],
  skills: Array.from({ length: 30 }, (_, i) => ({ name: `skill-${i + 1}`, description: "Grill a plan", kind: "folder", agents: ["pi"], source: `${HOME}/skills/skill-${i + 1}` })),
  servers: Array.from({ length: 30 }, (_, i) => ({ name: `server-${i + 1}`, transport: "stdio", command: "npx", args: ["fs-mcp"], agents: ["pi"] })),
};

function server(lang) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:${JSON.stringify(lang)},theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/library") return json(lib);
    if (url.pathname === "/api/library/pi") return json({ pis: [{ id: "pi", name: "Pi", dir: PI_DIR, extensions: [], packages: [] }] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { url: "http://127.0.0.1:3425", running: true, window: true } });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}


const sharedNames = {
  en: "Every agent",
  zh: "所有智能体",
  "zh-TW": "所有智慧體",
  ja: "すべてのエージェント",
  de: "Jeder Agent",
};
const side = (page) => page.locator('#side .nav-sub[data-view="library"]:not(.leaving)');
const strip = (page) => page.locator("#view-library .lib-tabs");
const heads = (page) => side(page).locator(".nav-sl").allTextContents();
// Match the rows to the page's tabs by label, independently of the counts.
const order = (page) => side(page).evaluate((box) => {
  const tabs = new Map([...document.querySelectorAll("#view-library .lib-tabs button")]
    .map((b) => [b.textContent.trim().split(" · ")[0], b.dataset.seg]));
  return [...box.children].filter((c) => c.matches(".nav-sl, .nav-s"))
    .map((c) => c.matches(".nav-sl") ? "#" + c.textContent : tabs.get(c.querySelector(":scope > span").textContent));
});

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: Library's sidebar list is in sections`, async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const open = async (lang, width) => {
      const context = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" });
      await context.addInitScript(() => { try { localStorage.setItem("magpie.libTab", "mcp"); localStorage.setItem("magpie.navLayout", "side"); } catch {} });
      const page = await context.newPage();
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", server(lang));
      await page.goto("http://magpie.test/");
      await page.waitForSelector("#nav button.on");
      await page.locator('#nav button[data-view="library"]').click();
      await side(page).locator('.nav-s .ic[data-icon="pi"]').waitFor();
      return { page, context, errors };
    };

    for (const [lang, shared] of Object.entries(sharedNames)) await t.test(lang, async (t) => {
      const { page, context, errors } = await open(lang, 1100);
      t.after(() => context.close());
      assert.deepEqual(await order(page), [
        "#" + shared, "instructions", "memory", "mcp", "skills",
        "#Pi", "env", "commands", "pi",
        "#magpie", "hooks", "subagents", "rules", "plugins", "rtk",
      ]);
      assert.equal(await strip(page).locator(".nav-sl").count(), 0);
      // the name is quiet: the muted ink, no left border, no ground
      const css = await side(page).locator(".nav-sl").first().evaluate((e) => { const s = getComputedStyle(e); return [s.borderLeftWidth, s.backgroundImage, s.backgroundColor]; });
      assert.deepEqual(css, ["0px", "none", "rgba(0, 0, 0, 0)"]);
      const tabs = side(page).getByRole("tab");
      await tabs.nth(3).click();
      await strip(page).locator('[data-seg="skills"].on').waitFor({ state: "attached" });
      await tabs.nth(3).focus();
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("Enter");
      await strip(page).locator('[data-seg="env"].on').waitFor({ state: "attached" });
      await tabs.nth(6).click();
      await page.locator('.lib-pi-head[data-pi="pi"]').waitFor();
      assert.deepEqual(errors, []);
    });

    await t.test("a section with nothing showing has no name", async (t) => {
      const { page, context } = await open("en", 1100);
      t.after(() => context.close());
      const hide = (ids) => strip(page).evaluate((bar, ids) => {
        for (const b of bar.querySelectorAll("button")) if (ids.includes(b.dataset.seg)) b.hidden = true;
        navSubs();
      }, ids);
      await hide(["env", "commands", "pi"]);
      assert.deepEqual(await heads(page), ["Every agent", "magpie"]);
      await hide(["hooks", "subagents", "rules", "plugins", "rtk"]);
      assert.deepEqual(await order(page), ["instructions", "memory", "mcp", "skills"]);
    });

    await t.test("narrow and dark", async (t) => {
      const { page, context } = await open("zh", 420);
      t.after(() => context.close());
      await page.evaluate(() => document.documentElement.setAttribute("data-theme", "dark"));
      const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      assert.ok(over <= 0, "no sideways scroll: " + over);
    });
  });
}

// Run with Node's test runner and Playwright on the module path; see README.md.
// A Library plugin can be given to Pi in a project and taken out again.
// An agent with no project resources has no chip.
// In English and Chinese. No backend: the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { reach } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/emo";
const DIR = HOME + "/code/app";
const plugin = (name, more) => ({ name, version: "1.0.0", description: "", agents: [], skills: [], mcp: [], hooks: [], subagents: [], ...more });
const lib = (given) => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [
    { id: "pi", name: "Pi", icon: "pi", skills: `${HOME}/.pi/agent/skills`, mcp: `${HOME}/.pi/agent/mcp.json`,
      projectSkills: ".agents/skills", projectMCP: ".pi/mcp.json", projectNoSSE: true },
    { id: "goose", name: "Goose", skills: `${HOME}/.agents/skills`, mcp: `${HOME}/.config/goose/config.yaml` },
  ],
  instructions: { agents: [] }, servers: [], subagents: [], skills: [], foundServers: [], foundSkills: [],
  plugins: [plugin("acme-kit", { skills: ["tdd"], mcp: ["acme-db"], hooks: ["acme-kit:Stop"], subagents: ["reviewer"] }), plugin("tidy", { skills: ["tidy"] }), plugin("pi-guard", { extensions: ["extension.ts"] }), plugin("legacy-hooks", { hooks: ["legacy:Stop"], projectBlocked: true })],
  projects: [{ dir: DIR, name: "app", copy: false, skills: {}, placed: [], servers: {}, plugins: given, wrote: {} }],
});

function server(lang, posts) {
  let given = {};
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib(given) });
    if (url.pathname === "/api/library/projects/plugin") {
      const b = req.postDataJSON();
      posts.push(b);
      given = { ...given, [b.name]: b.agents };
      if (!b.agents.length) delete given[b.name];
      return route.fulfill({ json: { ...lib(given), result: { changed: [], problems: [] } } });
    }
    if (url.pathname === "/api/plugins") return route.fulfill({ json: { plugins: [] } });
    if (url.pathname === "/api/usage/quotas") return route.fulfill({ json: [] });
    if (url.pathname === "/api/groups") return route.fulfill({ json: { groups: [] } });
    if (url.pathname === "/api/providers") return route.fulfill({ json: { providers: [], gateway: { running: true } } });
    if (url.pathname.startsWith("/api/")) return route.fulfill({ json: {} });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const scrolled = (page) => page.evaluate(() => [window.scrollX, window.scrollY, ...[...document.querySelectorAll("*")].filter((e) => e.scrollTop || e.scrollLeft).map((e) => `${e.className}:${e.scrollTop},${e.scrollLeft}`)].join(" "));
const words = {
  en: { head: "Project plugins", none: "No library plugins yet", on: "acme-kit is in app for Pi", out: "acme-kit is out of app" },
  zh: { head: "项目插件", none: "还没有资料库插件", on: "acme-kit 已在 app 中对 Pi 开启", out: "acme-kit 已从 app 中移除" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": a project's plugins can be given to Pi and taken out", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async (t) => {
        const w = words[lang], posts = [];
        const ctx = await browser.newContext({ viewport: { width: 860, height: 700 } });
        t.after(() => ctx.close());
        await ctx.addInitScript(() => { try { localStorage.setItem("magpie.libTab", "plugins"); } catch {} });
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, posts));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const card = page.locator("#view-library .lib-project");
        await card.waitFor();
        assert.equal((await card.locator(".lib-tags").textContent()).trim(), w.none);
        assert.ok((await page.locator("#view-library .row-head .label").allTextContents()).includes(w.head));

        const head = card.locator(".lib-projhead");
        await reach(page, head);
        const beforeOpen = await scrolled(page);
        await head.click();
        const rows = card.locator(".lib-projplugin");
        await rows.first().waitFor();
        assert.equal(await scrolled(page), beforeOpen, "opening the project scrolls nothing");
        assert.equal(await rows.count(), 3);
        // #7267: a Pi package with only an extension says so on its row
        assert.match((await card.locator(".lib-projplugin").filter({ hasText: "pi-guard" }).locator(".lib-plparts").textContent()).trim(), /^\S.* 1$/);
        const bundle = rows.filter({ hasText: "acme-kit" });
        const pi = bundle.locator('.lib-ag[data-agent="pi"]');
        assert.deepEqual(await bundle.locator(".lib-ag").evaluateAll((cs) => cs.map((c) => c.dataset.agent)), ["pi"]);
        await reach(page, pi);
        const before = await scrolled(page);
        await pi.click();
        await page.waitForFunction((s) => document.querySelector("#status").textContent.trim() === s, w.on);
        assert.equal(await pi.getAttribute("aria-pressed"), "true");
        await pi.click();
        await page.waitForFunction((s) => document.querySelector("#status").textContent.trim() === s, w.out);
        assert.equal(await pi.getAttribute("aria-pressed"), "false");
        assert.deepEqual(posts, [
          { dir: DIR, name: "acme-kit", agents: ["pi"] }, { dir: DIR, name: "acme-kit", agents: [] },
        ]);
        assert.equal(await scrolled(page), before, "the clicks scroll nothing");
        assert.deepEqual(errors, []);
      });
    }
  });
}

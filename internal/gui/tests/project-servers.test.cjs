// Run with Node's test runner and Playwright on the module path; see README.md.
// The MCP tab gives a project its own servers through .pi/mcp.json.
// Pi's project file rejects SSE. Clicks are queued in order while a write
// is pending and leave the viewport in place. Returning to the tab shows
// the saved selection. In English and Chinese.
// No backend: the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { reach } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/emo";
const DIR = HOME + "/code/app";
const lib = (servers) => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [
    { id: "pi", name: "Pi", icon: "pi", skills: `${HOME}/.pi/agent/skills`, mcp: `${HOME}/.pi/agent/mcp-adapter.json`,
      mcpVia: "pi-mcp-adapter", projectSkills: ".agents/skills", projectMCP: ".pi/mcp.json", projectNoSSE: true },
    { id: "goose", name: "Goose", skills: `${HOME}/.agents/skills`, mcp: `${HOME}/.config/goose/config.yaml` },
  ],
  instructions: { agents: [] }, servers: [
    { name: "fs", transport: "stdio", command: "fs", agents: [] },
    { name: "web", transport: "sse", url: "http://localhost:9/web", agents: [] },
  ], skills: [], foundServers: [], foundSkills: [],
  projects: [{ dir: DIR, name: "app", copy: false, skills: {}, placed: [], servers, wrote: {} }],
});

function server(lang, writes) {
  let servers = {};
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib(servers) });
    if (url.pathname === "/api/library/projects/server") {
      const b = req.postDataJSON();
      writes.posts.push(b);
      if (writes.hold) await writes.hold;
      servers = { ...servers, [b.name]: b.agents };
      if (!b.agents.length) delete servers[b.name];
      return route.fulfill({ json: { ...lib(servers), result: { changed: [], problems: [] } } });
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
  en: { head: "Project servers", none: "No servers yet", on: "fs is in app for Pi", off: "fs is out of app", foot: "Written into .pi/mcp.json of the project" },
  zh: { head: "项目服务器", none: "还没有服务器", on: "fs 已写入 app，供 Pi 使用", off: "fs 已从 app 移除", foot: "写入项目的 .pi/mcp.json" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": Pi project MCP server selection queues writes", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async (t) => {
        const w = words[lang], writes = { posts: [], hold: null };
        const ctx = await browser.newContext({ viewport: { width: 860, height: 700 } });
        t.after(() => ctx.close());
        await ctx.addInitScript(() => { try { localStorage.setItem("magpie.libTab", "mcp"); } catch {} });
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, writes));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const card = page.locator("#view-library .lib-project");
        await card.waitFor();
        assert.equal((await card.locator(".lib-tags").textContent()).trim(), w.none);
        // the section says what it holds, never "In projects" (the owner, 11-12)
        assert.ok((await page.locator("#view-library .row-head .label").allTextContents()).includes(w.head));

        const head = card.locator(".lib-projhead");
        await reach(page, head);
        const beforeOpen = await scrolled(page);
        await head.click();
        const rows = card.locator(".lib-projserver");
        await rows.first().waitFor();
        assert.equal(await scrolled(page), beforeOpen, "opening the project scrolls nothing");
        assert.equal(await rows.count(), 2);
        const fsRow = rows.filter({ hasText: "fs" }).first(), webRow = rows.filter({ hasText: "web" }).first();
        const pi = fsRow.locator('.lib-ag[data-agent="pi"]');
        assert.deepEqual(await fsRow.locator(".lib-ag").evaluateAll((cs) => cs.map((c) => c.dataset.agent)), ["pi"]);
        assert.equal(await webRow.locator('.lib-ag[data-agent="pi"]').getAttribute("aria-disabled"), "true");
        assert.ok((await card.textContent()).includes(w.foot));

        await reach(page, pi);
        const before = await scrolled(page);
        let answer;
        writes.hold = new Promise((resolve) => { answer = resolve; });
        try {
          const write = page.waitForRequest((req) => req.url().endsWith("/api/library/projects/server"));
          await pi.click();
          await write;
          assert.equal(await pi.getAttribute("aria-pressed"), "true");
          await pi.click();
          assert.equal(await pi.getAttribute("aria-pressed"), "false");
          assert.equal(writes.posts.length, 1, "only the first write has reached the API");
        } finally {
          writes.hold = null;
          answer();
        }
        await page.waitForFunction((s) => document.querySelector("#status").textContent.trim() === s, w.off);
        assert.deepEqual(writes.posts, [
          { dir: DIR, name: "fs", agents: ["pi"] },
          { dir: DIR, name: "fs", agents: [] },
        ]);
        await pi.click();
        await page.waitForFunction((s) => document.querySelector("#status").textContent.trim() === s, w.on);
        assert.equal(await pi.getAttribute("aria-pressed"), "true");
        assert.equal(await scrolled(page), before, "the clicks scroll nothing");
        assert.deepEqual(writes.posts.at(-1), { dir: DIR, name: "fs", agents: ["pi"] });

        const tabs = page.locator("#view-library .lib-tabs");
        await tabs.locator('[data-seg="skills"]').click();
        await rows.first().waitFor({ state: "detached" });
        await tabs.locator('[data-seg="mcp"]').click();
        await pi.waitFor();
        assert.equal(await pi.getAttribute("aria-pressed"), "true");
        assert.equal(writes.posts.length, 3, "navigation sends no new project writes");
        assert.deepEqual(errors, []);
      });
    }
  });
}

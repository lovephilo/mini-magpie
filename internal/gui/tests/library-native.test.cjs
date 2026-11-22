// Run with Node's test runner and Playwright on the module path; see README.md.
// The Library shows installed Pi package skills and their scope.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/me";
const lib = () => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [{ id: "pi", name: "Pi", icon: "pi", skills: `${HOME}/.pi/agent/skills` }],
  instructions: { agents: [], sets: [] }, foundServers: [], projects: [], foundSkills: [], skills: [], servers: [], hooks: [],
});
const native = [
  {
    agent: "pi", agentName: "Pi", name: "toolkit", version: "1.0.0", source: "npm:toolkit", scope: "user", dir: `${HOME}/.pi/agent/npm/node_modules/toolkit`, loaded: "unknown",
    parts: [{ kind: "skill", name: "refine", detail: "Refine code" }],
  },
  {
    agent: "pi", agentName: "Pi", name: "proj-kit", version: "2.0.0", source: "npm:proj-kit", scope: "project", project: `${HOME}/work/app`, dir: `${HOME}/work/app/.pi/npm/node_modules/proj-kit`, loaded: "unknown",
    parts: [{ kind: "skill", name: "review", detail: "Review code" }],
  },
];

function server(lang, tab, calls) {
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};try{localStorage.setItem("magpie.libTab","${tab}")}catch{}` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/plugins") return route.fulfill({ json: { plugins: [] } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib() });
    if (url.pathname === "/api/library/native") { calls.push(req.method()); return route.fulfill({ json: native }); }
    if (url.pathname === "/api/usage/quotas") return route.fulfill({ json: [] });
    if (url.pathname === "/api/groups") return route.fulfill({ json: { groups: [] } });
    if (url.pathname === "/api/providers") return route.fulfill({ json: { providers: [], gateway: { running: true } } });
    if (url.pathname.startsWith("/api/")) return route.fulfill({ json: {} });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const words = {
  en: { head: "Installed in the agents themselves", project: "project scope", user: "user scope" },
  zh: { head: "Agent 自己安装的内容", project: "项目范围", user: "用户范围" },
  "zh-TW": { head: "Agent 自己安裝的內容", project: "專案範圍", user: "使用者範圍" },
  ja: { head: "エージェント自身がインストールしたもの", project: "プロジェクトの範囲", user: "ユーザーの範囲" },
  de: { head: "Von den Agents selbst installiert", project: "Projektbereich", user: "Benutzerbereich" },
};
for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": installed Pi package skills are listed once", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    for (const lang of Object.keys(words)) for (const width of [980, 380]) {
      await t.test(`${lang} at ${width}px`, async () => {
        const w = words[lang], calls = [];
        const ctx = await browser.newContext({ viewport: { width, height: 900 } });
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, "skills", calls));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const v = page.locator("#view-library");
        const rows = v.locator(".lib-nativebox .lib-native");
        await rows.first().waitFor();
        assert.deepEqual(await rows.locator(".name").allTextContents(), ["refine", "review"]);
        assert.equal(await v.locator(".lib-nativebox .label").textContent(), w.head);
        const user = await rows.first().textContent();
        assert(user.includes("Pi · toolkit 1.0.0 · " + w.user), user);
        const project = await rows.nth(1).textContent();
        assert(project.includes("Pi · proj-kit 2.0.0 · " + w.project), project);
        // read only: nothing to switch, copy or remove
        assert.equal(await rows.getByRole("switch").count(), 0);
        assert.equal(await rows.locator("button.danger, .lib-icon").count(), 0);
        assert.deepEqual(calls, ["GET"]);
        const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        assert(over <= 0, `the page scrolls sideways by ${over}px`);
        await ctx.close();
      });
    }
    assert.deepEqual(errors, []);
  });
}

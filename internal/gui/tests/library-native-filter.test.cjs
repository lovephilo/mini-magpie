// Run with Node's test runner and Playwright on the module path; see README.md.
// A Pi package name filters installed skills to that package.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { strings } = require("./strings.cjs");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/me";
const lib = () => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [{ id: "pi", name: "Pi", icon: "pi", skills: `${HOME}/.pi/agent/skills` }],
  instructions: { agents: [], sets: [] }, foundServers: [], projects: [], foundSkills: [], problems: [],
  skills: [{ name: "own-skill", description: "Mine", kind: "", agents: ["pi"] }], servers: [], hooks: [],
});
const native = [
  {
    agent: "pi", agentName: "Pi", name: "toolkit", version: "1.0.0", source: "npm:toolkit", scope: "user", loaded: "unknown",
    parts: [{ kind: "skill", name: "refine", detail: "Refine code" }],
  },
  {
    agent: "pi", agentName: "Pi", name: "proj-kit", version: "2.0.0", source: "npm:proj-kit", scope: "project", project: `${HOME}/work/app`, loaded: "unknown",
    parts: [{ kind: "skill", name: "review", detail: "Review code" }, { kind: "skill", name: "review-deep", detail: "Review harder" }],
  },
];

let I18N;
function tr(lang, key, vars = {}) {
  let s = key;
  if (lang !== "en") {
    assert.equal(typeof I18N[lang][key], "string", `${lang} has no ${JSON.stringify(key)}`);
    s = I18N[lang][key];
  }
  return s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m));
}

function server(lang, tab, writes) {
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() !== "GET" && url.pathname.startsWith("/api/library")) writes.push(url.pathname);
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};try{localStorage.setItem("magpie.libTab","${tab}")}catch{}` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/library") return json(lib());
    if (url.pathname === "/api/library/native") return json(native);
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], gateway: { running: true } });
    if (url.pathname.startsWith("/api/")) return json({});
    if (url.host !== "magpie.test") return route.fulfill({ status: 404, body: "" });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": a Pi package filters the native skills list", async (t) => {
    I18N = strings().I18N;
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: process.env.PLAYWRIGHT_CHANNEL || "chromium" }));
    t.after(() => browser.close());
    const all = ["refine", "review", "review-deep"], left = ["review", "review-deep"];
    const at = "review", pkg = "proj-kit";
    for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) for (const width of [1100, 380]) {
      await t.test(`${lang} ${width}`, async (subtest) => {
        const ctx = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" });
        subtest.after(() => ctx.close());
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], writes = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, "skills", writes));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const v = page.locator("#view-library");
        const box = v.locator(".lib-nativebox");
        const rows = box.locator(".lib-native");
        const bar = box.locator(".lib-nativeonly");
        await rows.first().waitFor();
        assert.deepEqual(await rows.locator(".name").allTextContents(), all);
        assert.equal(await bar.count(), 0);
        const own = await v.locator(".lib-skill").count();

        const row = rows.filter({ has: page.locator(".name", { hasText: new RegExp("^" + at + "$") }) });
        const pick = row.locator(".lib-srcpick");
        assert.equal(await pick.count(), 1);
        assert((await pick.textContent()).startsWith(pkg + " "), await pick.textContent());
        assert.equal(await pick.getAttribute("title"), tr(lang, "Show only what {plugin} brings", { plugin: pkg }));
        // the origin still reads as it did: agent · plugin version · scope
        assert.match(await row.locator(".lib-src").textContent(), new RegExp(" · " + pkg.replace(/[.@]/g, "\\$&") + " [0-9.]+ · "));
        await pick.click();
        await bar.waitFor();
        assert.equal((await bar.locator(".label").textContent()).trim(), tr(lang, "Only what {plugin} brings", { plugin: pkg }));
        assert.deepEqual(await rows.locator(".name").allTextContents(), left);
        // the library's own items are left as they are
        assert.equal(await v.locator(".lib-skill").count(), own);
        // the name picks; it opens nothing
        assert.equal(await page.locator(".modal, .sheet, dialog[open]").filter({ visible: true }).count(), 0);
        const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        assert(over <= 0, `the page scrolls sideways by ${over}px`);

        await bar.locator(".lib-bundleall").click();
        await bar.waitFor({ state: "detached" });
        assert.deepEqual(await rows.locator(".name").allTextContents(), all);
        assert.deepEqual(writes, [], "a pick wrote to the library");
        assert.deepEqual(errors, []);
      });
    }
  });
}

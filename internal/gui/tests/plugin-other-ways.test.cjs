// Run with Node's test runner and Playwright on the module path; see README.md.
// An installed plugin with several sign-in methods can return from the
// waiting step to its method picker. A plugin with only browser and API
// key methods offers the key directly. The API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");

const plugins = [
  { id: "example-auth", pid: "example-auth", name: "Example Auth", icon: "generic", spec: "example-auth", signedIn: false, models: 3,
    methods: [{ type: "oauth", label: "Browser" }, { type: "oauth", label: "Existing session" }, { type: "api", label: "API key" }] },
  { id: "factory", pid: "factory", name: "Factory", icon: "generic", spec: "@magpie-community/opencode-factory-auth", signedIn: false, models: 3,
    methods: [{ type: "oauth", label: "Sign in with Factory (device code)" }, { type: "api", label: "Factory API key (fk-…)", placeholder: "fk-…" }] },
];

function server(lang, asked) {
  const payload = () => ({ providers: [{ id: "deepseek", name: "DeepSeek", icon: "deepseek", chat: "https://api.deepseek.com/v1", models: [], agents: [], key: {} }], presets: [], excluded: [], gateway: { running: true, window: true }, plugins, onPlugins: ["example-auth", "factory"] });
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    const body = () => route.request().postDataJSON();
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json(payload());
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname === "/api/plugin-signin/prompt") { asked.push(["prompt", body()]); return json({ prompt: null, inputs: {} }); }
    if (url.pathname === "/api/plugin-signin") {
      const b = body();
      asked.push(["signin", b]);
      return json({ id: "s" + asked.length, agent: b.provider, state: "waiting", url: "https://fake.test/device", code: b.provider === "factory" ? "ABCD-EFGH" : "" });
    }
    if (/^\/api\/signin\/s\d+\/cancel$/.test(url.pathname)) { asked.push(["cancel", url.pathname.split("/")[3]]); return json({}); }
    if (/^\/api\/signin\/s\d+$/.test(url.pathname)) return new Promise(() => {}); // stays waiting
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: { other: "Other ways to sign in…", how: "How do you sign in to", apiKey: "Use an API key instead" },
  zh: { other: "其他登录方式…", how: "用哪种方式登录", apiKey: "改用 API" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": a plugin's other ways to sign in", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async () => {
        const w = L[lang];
        const page = await (await browser.newContext({ viewport: { width: 900, height: 800 } })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], asked = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, asked));
        await page.goto("http://magpie.test/?view=providers");
        await page.locator("#addProvider").click();
        const sheet = page.locator("#addSheet");
        const box = sheet.locator(".signing");
        const signins = () => asked.filter(([k]) => k === "signin").map(([, b]) => b);

        await sheet.locator('.tile[data-pick="Example Auth"]').click();
        await box.locator('button[data-method="1"]').click();
        await box.locator("button.other-ways").waitFor();
        assert.deepEqual(signins(), [{ provider: "example-auth", method: 1, inputs: {} }]);
        if (process.env.ARTIFACT_DIR) await box.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `plugin-other-ways-waiting-${engine}-${lang}.png`) });

        // "Other ways to sign in…" cancels it and shows every way
        await box.locator("button.other-ways", { hasText: w.other }).click();
        await box.locator("span.n", { hasText: w.how }).waitFor();
        assert.deepEqual(asked.filter(([k]) => k === "cancel").map(([, id]) => id), ["s2"]);
        assert.equal(await box.locator(".choices button[data-method]").count(), 3);
        await box.locator("button.text:not(.primary)").first().click(); // Cancel

        // The two-method plugin offers its key directly from the waiting step.
        asked.length = 0;
        await sheet.locator('.tile[data-pick="Factory"]').click();
        await box.locator('button[data-method="0"]').click();
        await box.locator(".devcode code", { hasText: "ABCD-EFGH" }).waitFor();
        assert.deepEqual(signins(), [{ provider: "factory", method: 0, inputs: {} }]);
        assert.equal(await box.locator("button.other-ways").count(), 0);
        if (process.env.ARTIFACT_DIR) await box.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `plugin-other-ways-factory-${engine}-${lang}.png`) });

        const keys = box.locator(".acts button.link", { hasText: w.apiKey });
        assert.equal(await keys.count(), 1, "two API key links");
        await keys.click();
        await box.locator(".callback-form input").waitFor();
        assert.deepEqual(errors, []);
      });
    }
  });
}

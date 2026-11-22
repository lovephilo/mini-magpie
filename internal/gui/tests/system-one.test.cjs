// Run with Node's test runner and Playwright on the module path; see README.md.
// A custom System One API can be probed and saved with its explicit URL.
// English and Chinese with a faked backend.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const providers = [{ id: "relay", name: "Relay", icon: "generic", chat: "https://relay.example.com/v1", models: [], agents: [], key: { set: true, masked: "sk-…ab12" } }];

function server(lang, posted) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    const all = { providers, presets: [], excluded: [], gateway: { running: true, window: true } };
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json(all);
    if (url.pathname.startsWith("/api/provider/")) {
      const body = route.request().postDataJSON();
      const action = url.pathname.slice("/api/provider/".length);
      posted.push({ action, body });
      if (action === "detect") return json({ results: [{ protocol: "decide", ok: true, status: 200, ms: 40, model: body.model, base: body.decide.replace(/\/systemone$/, "") }] });
      return json(all);
    }
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: { add: "Add", detect: "Detect APIs" },
  zh: { add: "添加", detect: "检测协议" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": a custom System One endpoint is probed and saved", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async () => {
        const w = L[lang];
        const posted = [];
        const saves = () => posted.filter((x) => x.action === "save").map((x) => x.body);
        const page = await (await browser.newContext({ viewport: { width: 900, height: 760 } })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, posted));
        await page.goto("http://magpie.test/?view=providers");
        const ed = page.locator(".editor.new");
        await page.locator("#addProvider").click();
        await page.locator("#addSheet .row-head .custom").click();
        await ed.waitFor();
        await ed.locator("input").first().fill("My Decider");
        await ed.locator(".segs .opt", { hasText: "System One" }).click();
        await ed.locator("input[type=url]").first().fill("https://decide.example.com/v1/systemone");
        await ed.locator("input[type=password]").first().fill("sk-1");
        await ed.locator("input.detect-model").fill("my-decider");
        await ed.locator(".detect button", { hasText: new RegExp("^" + w.detect + "$") }).click();
        await ed.locator(".detect-out .ep[data-api=decide] .res.ok").waitFor();
        const d = posted.find((x) => x.action === "detect").body;
        assert.equal(d.decide, "https://decide.example.com/v1/systemone");
        assert.equal(d.model, "my-decider");
        await ed.locator(".detect-acts button").first().click();
        assert.equal(await ed.locator("input[type=url]").first().inputValue(), "https://decide.example.com/v1");
        await ed.locator(".bar button.primary", { hasText: w.add }).click();
        await page.waitForFunction(() => !document.querySelector(".editor.new"));
        const [c] = saves();
        assert.equal(c.name, "My Decider");
        assert.equal(c.decide, "https://decide.example.com/v1");
        assert.equal(c.chat, "");
        assert.deepEqual(errors, []);
        await page.context().close();
      });
    }
  });
}

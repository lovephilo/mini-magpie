// Run with Node's test runner and Playwright on the module path; see README.md.
// The Providers Add sheet lists ChatGPT and the available plugins and remote
// endpoint. A previously saved preset can still be edited or duplicated from
// its provider row. Exercise the dialog's position, focus and first-use Escape.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const remote = { id: "remote-magpie", name: "Remote magpie", icon: "magpie", kind: "remote", endpoint: "http://192.168.1.20:3425" };
const savedPreset = { id: "moonshot-cn", name: "Kimi (China)", icon: "moonshot", kind: "vendor", chat: "https://api.moonshot.cn/v1", added: true };
const savedProvider = {
  id: "kimi-home", name: "Kimi Home", preset: savedPreset.id, icon: "moonshot", chat: savedPreset.chat,
  models: [{ id: "kimi-k3", on: true }], agents: [], key: { set: true, masked: "sk-…ab12" }, headers: { "X-Test": "kept" },
};
const chatgpt = {
  id: "codex", name: "ChatGPT", icon: "openai", account: { agent: "codex", logins: [{ user: "a" }, { user: "b" }] }, models: [], agents: [], key: {},
};
const plugins = ["Relay One", "Relay Two", "Relay Three"].map((name, i) => ({ id: `fixture-${i}`, name, icon: "generic", spec: "fixture-provider" }));

function server(lang, saves = [], firstUse = false) {
  const providerState = { providers: firstUse ? [] : [savedProvider, chatgpt], presets: [remote], plugins, excluded: [], gateway: { running: true, window: true } };
  if (!firstUse) providerState.savedPresets = [savedPreset];
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:${JSON.stringify(lang)},theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json(providerState);
    if (url.pathname === "/api/provider/save") { saves.push(req.postDataJSON()); return json(providerState); }
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the add sheet and previously saved presets", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async (t) => {
        const page = await browser.newPage({ viewport: { width: 900, height: 800 } });
        t.after(() => page.context().close());
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], saves = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, saves));
        await page.goto("http://magpie.test/?view=providers");
        const word = (key) => page.evaluate((key) => t(key), key);
        const sheet = page.locator("#addSheet"), modal = page.locator("#modal");
        const row = (id) => page.locator(`#providers .row[data-id="${id}"]`);
        const editor = modal.locator(".editor");
        const duplicate = async () => {
          await row(savedProvider.id).click();
          await editor.locator(".ehead b", { hasText: savedProvider.name }).waitFor();
          await editor.getByRole("button", { name: await word("Duplicate"), exact: true }).click();
          await editor.and(modal.locator(".new")).waitFor();
          assert.equal(await sheet.isHidden(), true);
        };
        await duplicate();
        await page.keyboard.press("Escape");
        await modal.waitFor({ state: "hidden" });
        assert.equal(await sheet.isHidden(), true);
        assert.deepEqual(saves, []);
        await duplicate();
        await Promise.all([
          page.waitForResponse("**/api/provider/save"),
          editor.getByRole("button", { name: await word("Add"), exact: true }).click(),
        ]);
        await modal.waitFor({ state: "hidden" });
        assert.equal(saves.length, 1);
        const { copyOf, preset, chat, headers, models, key } = saves[0];
        assert.deepEqual({ copyOf, preset, chat, headers, models, key }, {
          copyOf: savedProvider.id, preset: savedPreset.id, chat: savedProvider.chat, headers: savedProvider.headers, models: ["kimi-k3"], key: "",
        });

        await page.locator("#addProvider").click();
        const tiles = sheet.locator(".tile");
        const chatTile = tiles.filter({ has: page.getByText("ChatGPT", { exact: true }) });
        await chatTile.waitFor();
        assert.equal(await chatTile.locator(".cnt").textContent(), "2");
        const subscriptions = sheet.locator(".kind").filter({ has: page.getByText(await word("Subscriptions"), { exact: true }) });
        assert.deepEqual(await subscriptions.locator("+ .grid .tile").evaluateAll((rows) => rows.map((row) => row.dataset.pick)), ["ChatGPT"]);
        const fromPlugins = sheet.locator(".kind").filter({ has: page.getByText(await word("From plugins"), { exact: true }) });
        assert.deepEqual(await fromPlugins.locator("+ .grid .tile").evaluateAll((rows) => rows.map((row) => row.dataset.pick)), ["Relay One", "Relay Two", "Relay Three", "plugins"]);
        assert.equal(await tiles.filter({ hasText: savedPreset.name }).count(), 0);
        const layout = await tiles.evaluateAll((rows) => rows.map((row) => ({
          top: row.getBoundingClientRect().top, h: row.getBoundingClientRect().height,
          border: getComputedStyle(row).borderTopWidth, cut: row.scrollWidth > row.clientWidth + 1,
        })));
        for (const { border, cut, h } of layout) {
          assert.equal(border, "0px");
          assert.equal(cut, false);
          assert(h <= 40, `row is ${h}px tall`);
        }
        assert.equal(layout.slice(1, 4).filter((r) => r.top === layout[1].top).length, 3);

        const find = sheet.locator(".find"), custom = sheet.locator(".custom");
        assert.equal(await custom.textContent(), await word("Custom provider"));
        await find.fill("relay two");
        assert.deepEqual(await tiles.locator(".n").allTextContents(), ["Relay Two"]);
        assert.equal(await custom.isVisible(), true);
        await find.fill("remote");
        const remoteTile = tiles.filter({ hasText: remote.name });
        await remoteTile.click();
        await editor.locator(".endpoint").waitFor();
        await page.keyboard.press("Escape");
        await modal.waitFor({ state: "hidden" });
        assert(await remoteTile.evaluate((tile) => tile === document.activeElement));
        await page.keyboard.press("Enter");
        await editor.locator(".endpoint").waitFor();
        await modal.click({ position: { x: 2, y: 2 } });
        await modal.waitFor({ state: "hidden" });
        assert(await remoteTile.evaluate((tile) => tile === document.activeElement));
        assert.deepEqual(errors, []);

        const firstUse = await browser.newPage({ viewport: { width: 560, height: 720 } });
        t.after(() => firstUse.context().close());
        const hides = [];
        firstUse.on("request", (r) => { if (new URL(r.url()).pathname === "/api/window/hide") hides.push(r.url()); });
        await firstUse.route("**/*", server(lang, [], true));
        await firstUse.goto("http://magpie.test/?mode=panel");
        await firstUse.evaluate(() => show("providers"));
        const search = firstUse.locator("#addSheet .find");
        await search.fill("remote");
        await firstUse.keyboard.press("Escape");
        assert.equal(await search.inputValue(), "");
        assert(await search.isVisible());
        await firstUse.keyboard.press("Escape");
        assert.deepEqual(hides, []);
        assert(await search.evaluate((input) => input === document.activeElement));
      });
    }
  });
}

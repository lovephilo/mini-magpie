// Run with Node's test runner and Playwright on the module path; see README.md.
// The Library lists Pi's extensions and packages, with a switch for each.
// A package that loads selected resources is changed through pi config.
// Both engines and all five languages, at desktop and phone widths.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/home/leo";
const lib = () => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  agents: [
    { id: "pi", name: "Pi", icon: "", skills: `${HOME}/.pi/agent/skills` },
  ],
  instructions: { agents: [], sets: [] }, foundServers: [], projects: [], foundSkills: [], skills: [], servers: [],
});
const piView = (on) => ({
  pis: [
    {
      id: "pi", name: "Pi", icon: "", dir: `${HOME}/.pi/agent`,
      extensions: [{ id: "extensions/todo", name: "todo", path: `${HOME}/.pi/agent/extensions/todo`, on, folder: true }],
      packages: [
        { source: "npm:pi-skills@1.2.0", name: "pi-skills", kind: "npm", pin: "1.2.0", on: true, installed: true, version: "1.2.0" },
        { source: "git:github.com/leo/pi-tools", name: "pi-tools", kind: "git", on: true, filtered: true, installed: false },
      ],
    },
  ],
});

function server(lang, calls) {
  let on = false;
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/plugins") return route.fulfill({ json: { plugins: [] } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib() });
    if (url.pathname === "/api/library/pi") {
      if (req.method() === "POST") {
        const b = req.postDataJSON();
        calls.push(["set", b]);
        on = b.on;
      }
      return route.fulfill({ json: piView(on) });
    }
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
  en: { tab: "Pi packages", notInstalled: "Not installed", on: "todo is on for Pi: Pi loads it when it next starts, or at /reload" },
  zh: { tab: "Pi 包", notInstalled: "未安装", on: "todo 已为 Pi 打开：Pi 下次启动或 /reload 时加载它" },
  "zh-TW": { tab: "Pi 套件", notInstalled: "未安裝", on: "todo 已為 Pi 開啟：Pi 下次啟動或 /reload 時載入它" },
  ja: { tab: "Pi パッケージ", notInstalled: "未インストール", on: "Pi で todo をオンにしました。Pi は次回起動時か /reload で読み込みます" },
  de: { tab: "Pi-Pakete", notInstalled: "Nicht installiert", on: "todo ist für Pi an: Pi lädt es beim nächsten Start oder bei /reload" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": Pi extensions can be listed and switched", async (t) => {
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
        await page.route("**/*", server(lang, calls));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const v = page.locator("#view-library");
        await v.locator(".lib-tabs").getByText(w.tab, { exact: true }).click();
        const lists = v.locator(".lib-list.lib-pi");
        await lists.first().waitFor();
        assert.equal(await lists.count(), 1);
        assert.deepEqual(await v.locator(".lib-pi-head .label").allTextContents(), ["Pi"]);
        const row = (id) => lists.locator(`.lib-pi-row[data-id="${id}"]`);
        const ext = row("extensions/todo").getByRole("switch");
        assert.equal(await ext.getAttribute("aria-checked"), "false");
        assert.deepEqual(await row("npm:pi-skills@1.2.0").locator(".lib-tag").allTextContents(), ["npm", "v1.2.0"]);
        assert.deepEqual(await row("git:github.com/leo/pi-tools").locator(".lib-tag").allTextContents(), ["git", w.notInstalled]);
        assert.equal(await row("git:github.com/leo/pi-tools").getByRole("switch").isDisabled(), true);
        assert.equal(await row("npm:pi-skills@1.2.0").getByRole("switch").isDisabled(), false);

        await ext.click();
        await page.waitForFunction((want) => document.querySelector("#status").textContent === want, w.on);
        assert.equal(await ext.getAttribute("aria-checked"), "true");
        assert.deepEqual(calls, [["set", { pi: "pi", ext: "extensions/todo", on: true }]]);
        // nothing runs off the side at a phone's width
        const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        assert(over <= 0, `the page scrolls sideways by ${over}px`);
        await ctx.close();
      });
    }
    assert.deepEqual(errors, []);
  });
}

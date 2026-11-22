// Run with Node's test runner and Playwright on the module path; see README.md.
// #1902, magicLaLa: "workbuddy 每日签到能否根据每个账号设置是否开启自动签到".
// A plugin provider's editor has, under Daily check-in, an Off/On row
// for each account it reaches (settings.checkinAccounts), set with
// POST /api/settings/checkin-account {key, on}; an account left out says so
// on its Usage card, where Check in now leaves it alone. Chromium and
// WebKit, the window at 1100 and 420, in English, Chinese, Traditional
// Chinese, Japanese and German; the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { watchSettingsReads, settingsDrawn, provPrefsProviders, openProvPrefs, inEditor } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const today = new Date(Date.now() + 8 * 3600e3).toISOString().slice(0, 10);

function serve(lang, asked) {
  const settings = { theme: "light", lang, quotaLeft: false, currency: "usd", web: true,
    pluginCheckins: { fakeco: true, otherco: true }, checkinOff: ["fakeco|fakeco#bob"],
    checkinPlugins: [
      { id: "fakeco", name: "FakeCo", on: true, checkins: [
        { user: "Ann", by: "plugin:fakeco", vendor: "FakeCo", day: today, outcome: "claimed", credit: 50, streak: 3 },
      ] },
      { id: "otherco", name: "OtherCo", on: true, checkins: [] },
    ],
    checkinAccounts: [
      { key: "fakeco|fakeco", by: "plugin:fakeco", user: "Ann", on: true },
      { key: "fakeco|fakeco#bob", by: "plugin:fakeco", user: "Bob", on: false },
      { key: "otherco|otherco", by: "plugin:otherco", user: "Cat", on: true },
    ] };
  const quotas = () => [
    { provider: "plugin:fakeco", name: "FakeCo", plan: "Pro", user: "Ann", windows: [{ name: "Credits", used: 12 }], checkins: true,
      checkinBy: "plugin:fakeco", checkinKey: "fakeco|fakeco", checkinOff: !settings.checkinAccounts[0].on,
      checkin: { user: "Ann", by: "plugin:fakeco", vendor: "FakeCo", day: today, outcome: "claimed", credit: 50, streak: 3 } },
    { provider: "plugin:fakeco", name: "FakeCo", plan: "Free", user: "Bob", windows: [{ name: "Credits", used: 2 }], checkins: true,
      checkinBy: "plugin:fakeco", checkinKey: "fakeco|fakeco#bob", checkinOff: !settings.checkinAccounts[1].on },
  ];
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") {
      // The account and plugin lists are derived for /api/settings only.
      const { checkinAccounts, checkinPlugins, ...saved } = settings;
      return json({ agents: [], profiles: [], settings: saved });
    }
    if (url.pathname === "/api/settings/checkin-account") {
      const b = route.request().postDataJSON();
      asked.push(b);
      settings.checkinOff = settings.checkinOff.filter((key) => key !== b.key);
      if (!b.on) settings.checkinOff.push(b.key);
      settings.checkinAccounts = settings.checkinAccounts.map((a) => (a.key === b.key ? { ...a, on: b.on } : a));
      return json(settings);
    }
    if (url.pathname === "/api/settings") return json(settings);
    if (url.pathname === "/api/providers") return json(provPrefsProviders(["fakeco", "otherco"], { fakeco: "FakeCo", otherco: "OtherCo" }));
    if (url.pathname === "/api/usage/quotas") return json(quotas());
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const words = {
  en: { on: "Checked in once a day while Daily check-in is on", off: "Left out of the daily check-in", card: "Auto check-in is off for this account", pending: "Not checked in yet today" },
  zh: { on: "每日自动签到开启时，每天为它签到一次", off: "不参与每日自动签到", card: "此账号的自动签到已关闭", pending: "今日尚未签到" },
  "zh-TW": { on: "每日自動簽到開啟時，每天為它簽到一次", off: "不參與每日自動簽到", card: "此帳號的自動簽到已關閉", pending: "今日尚未簽到" },
  ja: { on: "毎日のチェックインがオンの間、1 日 1 回チェックインします", off: "毎日のチェックインの対象外", card: "このアカウントの自動チェックインはオフです", pending: "今日はまだチェックインしていません" },
  de: { on: "Einmal täglich eingecheckt, solange der tägliche Check-in an ist", off: "Vom täglichen Check-in ausgenommen", card: "Automatischer Check-in ist für dieses Konto aus", pending: "Heute noch nicht eingecheckt" },
};


for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const width of [1100, 420]) {
    for (const lang of Object.keys(words)) {
      const w = words[lang];
      test(`${engine} ${width} ${lang}: each plugin account's check-in on its own in its provider's editor`, async (t) => {
        const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
        t.after(() => browser.close());
        const page = await (await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], asked = [];
        page.on("pageerror", (e) => { if (engine === "webkit" && /due to access control checks/.test(e.message)) return; errors.push(e.message); }); // a goto in WebKit can cut off a fetch (#1350)
        await page.route("**/*", serve(lang, asked));
        await watchSettingsReads(page);
        await openProvPrefs(page, "fakeco");
        await settingsDrawn(page);
        const group = page.locator('.editor .prov-prefs .ci-plugin[data-provider="fakeco"]');
        const rows = group.locator(".ci-acct");
        await rows.first().waitFor();
        assert.equal(await rows.count(), 2, "one row per FakeCo account");
        assert.equal(await page.locator('.editor .ci-plugin[data-provider="otherco"]').count(), 0, "the other provider is not in this editor");
        assert.deepEqual(await rows.locator(".name").allInnerTexts(), ["Ann", "Bob"]);
        assert.equal((await rows.nth(0).locator(".sub").innerText()).trim(), w.on);
        assert.equal((await rows.nth(1).locator(".sub").innerText()).trim(), w.off);
        assert.equal(await rows.nth(0).locator(".segs .opt").nth(1).getAttribute("aria-pressed"), "true");
        assert.equal(await rows.nth(1).locator(".segs .opt").nth(0).getAttribute("aria-pressed"), "true");
        for (let i = 0; i < 2; i++) {
          const box = await rows.nth(i).boundingBox();
          assert(box.width > 0 && box.x + box.width <= width, "the row fits");
        }
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "no sideways scroll");
        if (process.env.ARTIFACT_DIR) await group.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `checkin-account-${engine}-${width}-${lang}.png`) });

        for (const [index, choice, text] of [[1, 1, w.on], [0, 0, w.off]]) {
          const button = rows.nth(index).locator(".segs .opt").nth(choice);
          await inEditor(page, button);
          // The redrawn switch stays under the pointer in the editor.
          const top = () => button.evaluate((e) => e.getBoundingClientRect().top);
          const y = await top();
          const saved = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/settings/checkin-account");
          await button.click();
          await saved;
          await page.waitForFunction(({ index, text }) => document.querySelectorAll('.editor .ci-plugin[data-provider="fakeco"] .ci-acct .sub')[index]?.textContent.trim() === text, { index, text });
          assert.equal(await button.getAttribute("aria-pressed"), "true");
          await page.evaluate(() => new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(ok))));
          const now = await top();
          assert(Math.abs(now - y) <= 1, `the switch moved from ${y} to ${now}`);
        }
        assert.deepEqual(asked, [{ key: "fakeco|fakeco#bob", on: true }, { key: "fakeco|fakeco", on: false }]);
        assert.equal((await rows.nth(0).locator(".sub").innerText()).trim(), w.off);
        assert.equal((await rows.nth(1).locator(".sub").innerText()).trim(), w.on);
        assert.equal(await page.evaluate(() => scrollY), 0, "the page itself never scrolls");
        assert.equal(await page.locator("select").count(), 0);

        await openProvPrefs(page, "otherco");
        await settingsDrawn(page);
        const other = page.locator('.editor .prov-prefs .ci-plugin[data-provider="otherco"]');
        await other.waitFor();
        assert.equal(await other.locator(".ci-acct").count(), 0, "a provider with one account needs no per-account row");
        assert.equal(await page.locator('.editor .ci-plugin[data-provider="fakeco"]').count(), 0, "FakeCo's accounts stay in its own editor");
        assert.deepEqual(errors, []);
      });

      test(`${engine} ${width} ${lang}: an account left out says so on its Usage card`, async (t) => {
        const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
        t.after(() => browser.close());
        const page = await (await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], asked = [];
        page.on("pageerror", (e) => { if (engine === "webkit" && /due to access control checks/.test(e.message)) return; errors.push(e.message); }); // a goto in WebKit can cut off a fetch (#1350)
        await page.route("**/*", serve(lang, asked));
        await watchSettingsReads(page);
        await page.goto("http://magpie.test/?view=usage");
        await settingsDrawn(page);
        const rows = page.locator(".subscription-card", { hasText: "FakeCo" }).locator(".wb-checkin");
        await rows.first().waitFor();
        assert.equal(await rows.count(), 2, "one line an account");
        const bob = rows.nth(1);
        assert.equal((await bob.locator(".ci-say").innerText()).trim(), w.card);
        assert.equal(await bob.getAttribute("data-state"), "none", "not waiting to be checked in");
        // Ann is in today and Bob is left out: nothing to press now
        assert.equal(await page.locator(".ci-now").count(), 0, "no Check in now for an account left out");
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "no sideways scroll");

        await openProvPrefs(page, "fakeco");
        await settingsDrawn(page);
        const on = page.locator('.editor .ci-plugin[data-provider="fakeco"] .ci-acct').nth(1).locator(".segs .opt").nth(1);
        await inEditor(page, on);
        const saved = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/settings/checkin-account");
        await on.click();
        await saved;
        await page.waitForFunction((want) => document.querySelectorAll('.editor .ci-plugin[data-provider="fakeco"] .ci-acct .sub')[1]?.textContent.trim() === want, w.on);
        assert.deepEqual(asked, [{ key: "fakeco|fakeco#bob", on: true }]);

        await page.goto("http://magpie.test/?view=usage");
        await settingsDrawn(page);
        await rows.first().waitFor();
        assert.equal((await bob.locator(".ci-say").innerText()).trim(), w.pending);
        assert.equal(await bob.getAttribute("data-state"), "wait");
        assert.equal(await rows.first().locator(".ci-now").count(), 1, "the enabled account can be checked in now");
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "no sideways scroll after enabling");
        assert.deepEqual(errors, []);
      });
    }
  }
}

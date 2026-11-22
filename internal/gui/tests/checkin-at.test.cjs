// Run with Node's test runner and Playwright on the module path; see README.md.
// times_ang on X: "magpie 可以调整自动签到的时间吗". Each plugin with
// daily check-in on has the same shared time: Day start or Set time at
// 09:00, then a typed time, saved as settings.checkinAt through POST
// /api/settings. Another plugin sees the same time and can restore Day start;
// a plugin with check-in off has no time row. Usage cards for accounts not
// checked in yet show the time only while their plugin's check-in is on.
// Chromium and WebKit, at 1100 and 420, in English, Chinese, Traditional
// Chinese, Japanese and German; the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { watchSettingsReads, settingsDrawn, provPrefsProviders, openProvPrefs, inEditor } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const yesterday = new Date(Date.now() + 8 * 3600e3 - 86400e3).toISOString().slice(0, 10);

const vendors = [
  { id: "fakeco", name: "FakeCo", user: "Ann", on: true },
  { id: "otherco", name: "OtherCo", user: "Bob", on: true },
  { id: "offco", name: "OffCo", user: "Cara", on: false },
];

function serve(lang, saved, at, quotaVendors = vendors) {
  const result = (v) => ({ user: v.user, by: `plugin:${v.id}`, vendor: v.name, day: yesterday, outcome: "claimed", credit: 50 });
  const settings = { theme: "light", lang, quotaLeft: false, currency: "usd", web: true, checkinAt: at,
    pluginCheckins: Object.fromEntries(vendors.map((v) => [v.id, v.on])),
    checkinPlugins: vendors.map((v) => ({ id: v.id, name: v.name, on: v.on, checkins: [result(v)] })),
    checkinAccounts: vendors.map((v) => ({ key: `${v.id}|${v.id}`, by: `plugin:${v.id}`, user: v.user, on: true })) };
  const quotas = () => quotaVendors.map((v) => ({
    provider: v.id, name: v.name, plan: "Pro", user: v.user, windows: [{ name: "Credits", used: 12 }],
    checkins: true, checkinBy: `plugin:${v.id}`, checkinKey: `${v.id}|${v.id}`, checkin: result(v),
  }));
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") {
      // The derived lists are only included in /api/settings.
      const { checkinPlugins, checkinAccounts, ...savedSettings } = settings;
      return json({ agents: [], profiles: [], settings: savedSettings });
    }
    if (url.pathname === "/api/settings") {
      if (route.request().method() === "POST") {
        const b = route.request().postDataJSON();
        saved.push(b.checkinAt);
        settings.checkinAt = b.checkinAt;
      }
      return json(settings);
    }
    if (url.pathname === "/api/providers") return json(provPrefsProviders(vendors.map((v) => v.id), Object.fromEntries(vendors.map((v) => [v.id, v.name]))));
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
  en: { name: "Check-in time for every vendor", segs: ["Day start", "Set time"], off: "As soon as each vendor's day starts", on: "From 21:30 each day, for every vendor's check-in", card: "Not checked in yet today · checks in from 21:30" },
  zh: { name: "所有服务商的签到时间", segs: ["新一天开始", "指定时间"], off: "每个服务商的新一天一开始就签到", on: "每天 21:30 起签到，所有服务商的签到都按这个时间", card: "今日尚未签到 · 21:30 起签到" },
  "zh-TW": { name: "所有服務商的簽到時間", segs: ["新一天開始", "指定時間"], off: "每個服務商的新一天一開始就簽到", on: "每天 21:30 起簽到，所有服務商的簽到都按這個時間", card: "今日尚未簽到 · 21:30 起簽到" },
  ja: { name: "すべてのサービスのチェックイン時刻", segs: ["日付が変わったら", "時刻を指定"], off: "各サービスの日付が変わったらすぐにチェックイン", on: "毎日 21:30 からチェックイン（すべてのサービスのチェックインに共通）", card: "今日はまだチェックインしていません · 21:30 からチェックイン" },
  de: { name: "Check-in-Zeit für alle Anbieter", segs: ["Tagesbeginn", "Feste Zeit"], off: "Sobald der Tag des jeweiligen Anbieters beginnt", on: "Täglich ab 21:30, für den Check-in jedes Anbieters", card: "Heute noch nicht eingecheckt · Check-in ab 21:30" },
};

function launch(engine) {
  return engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" });
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const width of [1100, 420]) {
    for (const lang of Object.keys(words)) {
      const w = words[lang];
      test(`${engine} ${width} ${lang}: the check-in's time of day is set under Daily check-in`, async (t) => {
        const browser = await launch(engine);
        t.after(() => browser.close());
        const page = await (await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], saved = [];
        page.on("pageerror", (e) => { if (engine === "webkit" && /due to access control checks/.test(e.message)) return; errors.push(e.message); });
        await page.route("**/*", serve(lang, saved, ""));
        await watchSettingsReads(page);
        await openProvPrefs(page, "fakeco");
        await settingsDrawn(page);
        const group = page.locator('.editor .prov-prefs .ci-plugin[data-provider="fakeco"]');
        const row = group.locator(".ci-at-row");
        await row.waitFor();
        await group.locator('.ci-now-row[data-by="plugin:fakeco"]').waitFor();
        assert.equal(await page.locator('.editor .ci-plugin[data-provider="otherco"]').count(), 0, "only this provider's check-in is in its editor");
        assert.equal((await row.locator(".name").innerText()).trim(), w.name);
        assert.equal((await row.locator(".sub").innerText()).trim(), w.off);
        assert.equal(await row.locator("input.at").count(), 0, "no time at Day start");
        assert.deepEqual((await row.locator(".segs .opt").allInnerTexts()).map((x) => x.trim()), w.segs);

        const on = row.locator(".segs .opt").nth(1);
        await inEditor(page, on);
        await on.click();
        await page.waitForFunction(() => document.querySelector('.editor .ci-plugin[data-provider="fakeco"] .ci-at-row input.at')?.value === "09:00");
        assert.deepEqual(saved, ["09:00"]);
        const time = row.locator("input.at");
        await inEditor(page, time);
        await time.fill("21:30");
        await time.press("Enter");
        await page.waitForFunction((want) => document.querySelector('.editor .ci-plugin[data-provider="fakeco"] .ci-at-row .sub')?.textContent.trim() === want, w.on);
        assert.deepEqual(saved, ["09:00", "21:30"]);
        for (const box of [await row.boundingBox(), await time.boundingBox()]) {
          assert(box.width > 0 && box.x + box.width <= width, "the row fits");
        }
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "no sideways scroll");
        if (process.env.ARTIFACT_DIR) await group.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `checkin-at-${engine}-${width}-${lang}.png`) });

        await openProvPrefs(page, "otherco");
        await settingsDrawn(page);
        const other = page.locator('.editor .prov-prefs .ci-plugin[data-provider="otherco"]');
        const otherRow = other.locator(".ci-at-row");
        await otherRow.waitFor();
        assert.equal(await page.locator('.editor .ci-plugin[data-provider="fakeco"]').count(), 0, "each provider has its own editor");
        assert.equal((await otherRow.locator(".sub").innerText()).trim(), w.on, "the other plugin sees the shared time");
        assert.equal(await otherRow.locator("input.at").inputValue(), "21:30");
        const dayStart = otherRow.locator(".segs .opt").nth(0);
        await inEditor(page, dayStart);
        await dayStart.click();
        await page.waitForFunction((want) => document.querySelector('.editor .ci-plugin[data-provider="otherco"] .ci-at-row .sub')?.textContent.trim() === want, w.off);
        assert.deepEqual(saved, ["09:00", "21:30", ""]);
        assert.equal(await otherRow.locator("input.at").count(), 0);

        await openProvPrefs(page, "fakeco");
        await settingsDrawn(page);
        await row.waitFor();
        assert.equal((await row.locator(".sub").innerText()).trim(), w.off, "the reset is shared too");
        assert.equal(await row.locator("input.at").count(), 0);

        await openProvPrefs(page, "offco");
        await settingsDrawn(page);
        const off = page.locator('.editor .prov-prefs .ci-plugin[data-provider="offco"]');
        await off.waitFor();
        await off.locator('.ci-now-row[data-by="plugin:offco"]').waitFor();
        assert.equal(await off.locator(".ci-at-row").count(), 0, "a plugin with check-in off has no time row");
        assert.equal(await page.locator("select").count(), 0);
        assert.deepEqual(errors, []);
      });

      test(`${engine} ${width} ${lang}: a card not checked in yet says the time`, async (t) => {
        const browser = await launch(engine);
        t.after(() => browser.close());
        const page = await (await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [];
        page.on("pageerror", (e) => { if (engine === "webkit" && /due to access control checks/.test(e.message)) return; errors.push(e.message); });
        const quotaVendors = vendors;
        await page.route("**/*", serve(lang, [], "21:30", quotaVendors));
        await watchSettingsReads(page);
        await page.goto("http://magpie.test/?view=usage");
        await settingsDrawn(page);
        for (const v of quotaVendors.filter((v) => v.on)) {
          const card = page.locator(`.subscription-card[data-provider="${v.id}"]`);
          const say = card.locator(".wb-checkin .ci-say");
          await say.waitFor();
          assert.equal(await card.locator(".ci-auto").getAttribute("aria-pressed"), "true");
          assert.equal((await say.innerText()).trim().split(" · ").slice(0, 2).join(" · "), w.card, `${v.name} shows the shared time`);
          const text = say.locator("span");
          const box = await text.boundingBox();
          assert.ok(box && box.width > 0 && box.height > 0, `${v.name}'s check-in text is visible`);
          assert.ok(await text.evaluate((e) => e.scrollWidth <= e.clientWidth + 1), `${v.name}'s check-in text is not clipped`);
          const cardBox = await card.boundingBox();
          assert.ok(cardBox, `${v.name}'s card is visible`);
          for (const button of await card.locator(".wb-checkin .text").all()) {
            const buttonBox = await button.boundingBox();
            assert.ok(buttonBox && buttonBox.width > 0 && buttonBox.x >= cardBox.x - 1 && buttonBox.x + buttonBox.width <= cardBox.x + cardBox.width + 1,
              `${v.name}'s check-in button fits in its card`);
          }
        }
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "no sideways scroll");
        if (process.env.ARTIFACT_DIR) await page.locator("#subscriptionUsage").screenshot({ path: path.join(process.env.ARTIFACT_DIR, `checkin-at-cards-${engine}-${width}-${lang}.png`) });

        // The third provider is signed in while its check-in is off.
        await page.reload();
        await settingsDrawn(page);
        const off = page.locator('.subscription-card[data-provider="offco"]');
        const say = off.locator(".wb-checkin .ci-say");
        await say.waitFor();
        assert.equal(await off.locator(".ci-auto").getAttribute("aria-pressed"), "false");
        assert.equal((await say.innerText()).includes("21:30"), false, "a plugin with check-in off shows no scheduled time");
        const offText = say.locator("span");
        const offBox = await offText.boundingBox();
        assert.ok(offBox && offBox.width > 0 && offBox.height > 0 && await offText.evaluate((e) => e.scrollWidth <= e.clientWidth + 1),
          "the disabled check-in message is visible and not clipped");
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "no sideways scroll");
        assert.deepEqual(errors, []);
      });
    }
  }
}

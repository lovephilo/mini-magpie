// Run with Node's test runner and Playwright on the module path; see README.md.
// ADabbler (#896): the Library gives skills as links to its folder, and
// some want each agent to have a copy of its own. The Skills tab says how
// they're given, Links or Copies, and switching posts the library's way;
// By agent lists the agents that take skills, each with Library's way /
// Links / Copies (Crush on Windows only takes copies, says why, and
// has no switch; one reading the folder of an agent given copies says
// so), and a pick posts that agent's way; a skill whose copy in an
// agent differs from the library's says so, and a click syncs. No select,
// no scroll, no left border, in English and Chinese. No backend: the API
// is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
// the router row is over the list, so a row may be under the fold: the
// reader wheels to it (the app puts Playwright's own scroll back)
const { reach } = require("./reader.cjs");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/Users/ada";
const PI_SKILLS = `${HOME}/.pi/agent/skills`;
const targets = [
  { id: "pi", name: "Pi", skills: PI_SKILLS },
  { id: "goose", name: "Goose", skills: `${HOME}/.agents/skills` },
  { id: "crush", name: "Crush", skills: `${HOME}/.config/crush/skills`, mustCopy: true, copyWhy: "junction" },
  { id: "workspace-agent", name: "Workspace Agent", skills: PI_SKILLS },
];

function server(lang, posts, own = {}) {
  const st = { copy: false, own: { ...own }, behind: true };
  const how = (id) => st.own[id] || (st.copy ? "copy" : "link");
  const agent = (a) => {
    const mode = how(a.id), howOwn = !!st.own[a.id];
    if (a.mustCopy) return { ...a, how: "copy", howOwn };
    const copyWith = targets.filter((b) => b !== a && b.skills === a.skills && how(b.id) === "copy").map((b) => b.name);
    if (mode === "link" && copyWith.length) return { ...a, how: "copy", howOwn, copyWhy: "shared", copyWith };
    return { ...a, how: mode, howOwn };
  };
  const lib = () => ({
    dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME, copySkills: st.copy,
    agents: targets.map(agent),
    instructions: { agents: [] }, servers: [], foundServers: [], projects: [], foundSkills: [],
    skills: [
      { name: "pdf", description: "Read PDFs", kind: "", agents: ["pi"], behind: st.behind && how("pi") === "copy" ? ["pi"] : undefined },
      { name: "tdd", description: "Tests first", kind: "", agents: ["goose"] },
    ],
  });
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return route.fulfill({ json: { agents: [], profiles: [], settings: { lang, theme: "light" } } });
    if (url.pathname === "/api/library") return route.fulfill({ json: lib() });
    if (url.pathname === "/api/library/skills/how") {
      const b = req.postDataJSON();
      posts.push({ path: "how", ...b });
      if (!b.agent) st.copy = b.how === "copy";
      else if (b.how) st.own[b.agent] = b.how;
      else delete st.own[b.agent];
      return route.fulfill({ json: { ...lib(), result: { changed: b.agent ? [b.agent] : ["pi", "goose", "workspace-agent"], problems: [] } } });
    }
    if (url.pathname === "/api/library/all/sync") {
      posts.push({ path: "sync" });
      st.behind = false;
      return route.fulfill({ json: { ...lib(), result: { changed: ["pi"], problems: [] } } });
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

const waitStatus = (page, text) => page.waitForFunction((s) => document.querySelector("#status").textContent.trim() === s, text);
const scrolled = (page) => page.evaluate(() => [window.scrollX, window.scrollY, ...[...document.querySelectorAll("*")].filter((e) => e.scrollTop || e.scrollLeft).map((e) => `${e.className}:${e.scrollTop},${e.scrollLeft}`)].join(" "));
// A click at the middle of loc, as a mouse gives it. The dialog grows in from
// a third of its size: a box read while it does is where the button was, not
// where it is when the click lands (Library's way, left of Links), so the
// dialog is let settle first.
const press = async (page, loc) => {
  await page.waitForFunction(() => !document.querySelector("#modal").getAnimations({ subtree: true }).length);
  await reach(page, loc);
  const b = await loc.boundingBox();
  await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
};
// no coloured stripe down the left of anything it drew
const leftBorders = (page, sel) => page.evaluate((sel) => [...document.querySelectorAll(sel)].flatMap((e) => [e, ...e.querySelectorAll("*")])
  .filter((e) => parseFloat(getComputedStyle(e).borderLeftWidth) > 0 && getComputedStyle(e).borderLeftColor !== getComputedStyle(e).borderTopColor)
  .map((e) => e.className), sel);

const words = {
  en: {
    label: "Give skills as", links: "Links", copies: "Copies", byAgent: "By agent", byAgentOne: "By agent (1)",
    linkNote: "Links follow the library's skill: an update reaches the agents at once.",
    copyNote: "Each agent gets a folder of its own, made again when the library's skill changes. An edit made in a copy goes into the library and to the other agents.",
    copied: "The agents get copies of their skills now", behind: "Copy out of date", behindTip: "The copy in Pi differs from the library's skill. Click to copy it again.",
    synced: "Copies updated", sheet: "How each agent gets its skills", libWay: "Library's way", getsCopies: "Gets copies", getsLinks: "Gets links",
    gooseLinks: "Goose gets links to its skills now",
    junctionOnly: "Only ever takes copies: on Windows it skips a linked skill",
    sharedPi: "Gets copies: it reads the same folder as Pi, which gets copies",
  },
  zh: {
    label: "Skills 启用方式", links: "符号链接", copies: "副本", byAgent: "按 Agent", byAgentOne: "按 Agent（1）",
    linkNote: "符号链接跟着资源库里的 Skill 走：一更新，各 Agent 立刻就用上。",
    copyNote: "每个 Agent 拿到一份独立的文件夹，资源库里的 Skill 变了就重新复制。在副本里做的修改会收进资源库，再给其他 Agent。",
    copied: "现在各 Agent 拿到的是 Skills 的副本", behind: "副本已落后", behindTip: "Pi 里的副本和资源库里的 Skill 不一样了。点一下重新复制。",
    synced: "副本已更新", sheet: "各 Agent 的 Skills 启用方式", libWay: "跟随资源库", getsCopies: "用副本", getsLinks: "用符号链接",
    gooseLinks: "Goose 现在用的是符号链接",
    junctionOnly: "只能用副本：在 Windows 上它会跳过链接进来的 Skill",
    sharedPi: "用副本：它和使用副本的 Pi 读取同一个文件夹",
  },
  "zh-TW": {
    junctionOnly: "只能用副本：在 Windows 上它會跳過連結進來的 Skill",
    sharedPi: "用副本：它和使用副本的 Pi 讀取同一個資料夾",
  },
  ja: {
    junctionOnly: "コピーのみ：Windows ではリンクされたスキルを読み飛ばします",
    sharedPi: "コピー：コピーを使う Pi と同じフォルダーを読み込むため",
  },
  de: {
    junctionOnly: "Nimmt nur Kopien: Unter Windows überspringt es einen verlinkten Skill",
    sharedPi: "Bekommt Kopien: Es liest denselben Ordner wie Pi, das Kopien bekommt",
  },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": skills given as links or copies (#896)", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    const open = async (lang, posts) => {
      const ctx = await browser.newContext({ viewport: { width: 900, height: 700 } });
      await ctx.addInitScript(() => { try { localStorage.setItem("magpie.libTab", "skills"); } catch {} });
      const page = await ctx.newPage();
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      page.on("pageerror", (e) => errors.push(e.message));
      page.on("dialog", (d) => { errors.push("a browser dialog: " + d.message()); d.dismiss(); });
      await page.route("**/*", server(lang, posts));
      await page.goto("http://magpie.test/");
      await page.locator('button[data-view="library"]').click();
      await page.locator("#view-library .lib-body:not(.lib-skel) .lib-row").first().waitFor();
      return page;
    };

    for (const lang of ["en", "zh"]) {
      await t.test(lang, async (t) => {
        const w = words[lang], posts = [];
        const page = await open(lang, posts);
        t.after(() => page.context().close());
        const bar = page.locator("#lib-skillhow");
        assert.equal((await bar.locator(".label").textContent()).trim(), w.label);
        const segs = bar.locator(".segs .opt");
        assert.deepEqual(await segs.allTextContents(), [w.links, w.copies]);
        assert.equal((await bar.locator(".segs .opt.on").textContent()).trim(), w.links);
        assert.equal((await bar.locator(".note").textContent()).trim(), w.linkNote);
        assert.equal((await bar.locator(".lib-howagent").textContent()).trim(), w.byAgent);
        const before = await scrolled(page);

        // the library's way: copies
        await press(page, segs.nth(1));
        await waitStatus(page, w.copied);
        assert.deepEqual(posts, [{ path: "how", agent: "", how: "copy" }]);
        assert.equal((await bar.locator(".segs .opt.on").textContent()).trim(), w.copies);
        assert.equal((await bar.locator(".note").textContent()).trim(), w.copyNote);
        assert.equal(await scrolled(page), before, "the switch scrolls nothing");

        // a copy behind the library's says so, and a click syncs
        const pdf = page.locator("#view-library .lib-skill", { hasText: "pdf" });
        const behind = pdf.locator(".lib-behind");
        assert.equal((await behind.textContent()).trim(), w.behind);
        assert.equal(await behind.getAttribute("title"), w.behindTip);
        assert.equal(await page.locator("#view-library .lib-skill", { hasText: "tdd" }).locator(".lib-behind").count(), 0);
        assert.equal(await behind.getAttribute("role"), "button");
        await behind.focus();
        await behind.press(lang === "en" ? "Enter" : "Space");
        await waitStatus(page, w.synced);
        assert.deepEqual(posts[1], { path: "sync" });
        assert.equal(await page.locator("#view-library .lib-behind").count(), 0, "no copy is behind after the sync");
        assert.equal(await page.locator("#modal .lib-editor").count(), 0, "the tag's click doesn't open the skill");
        assert.equal(await scrolled(page), before, "the sync scrolls nothing");

        // one agent its own way
        await press(page, bar.locator(".lib-howagent"));
        const sheet = page.locator("#modal .lib-howsheet");
        await sheet.waitFor();
        assert.equal((await sheet.locator(".ehead b").textContent()).trim(), w.sheet);
        const rows = sheet.locator(".lib-how-row");
        assert.deepEqual(await rows.evaluateAll((r) => r.map((x) => x.dataset.agent)), ["pi", "goose", "crush", "workspace-agent"]);
        const row = (id) => sheet.locator(`.lib-how-row[data-agent="${id}"]`);
        const pi = row("pi"), goose = row("goose"), crush = row("crush");
        assert.equal((await goose.locator(".sub").textContent()).trim(), w.getsCopies);
        assert.deepEqual(await goose.locator(".segs .opt").allTextContents(), [w.libWay, w.links, w.copies]);
        assert.equal((await goose.locator(".segs .opt.on").textContent()).trim(), w.libWay);
        assert.equal((await pi.locator(".sub").textContent()).trim(), w.getsCopies, "Pi takes the library's way");
        assert.equal(await pi.locator(".segs").count(), 1, "Pi has a switch");
        assert.equal((await crush.locator(".sub").textContent()).trim(), w.junctionOnly, "Crush says why");
        assert.equal(await crush.locator(".segs").count(), 0, "Crush has no switch");
        assert.equal((await row("workspace-agent").locator(".sub").textContent()).trim(), w.getsCopies);
        await press(page, goose.locator(".segs .opt").nth(1));
        await waitStatus(page, w.gooseLinks);
        assert.deepEqual(posts[2], { path: "how", agent: "goose", how: "link" });
        assert.equal((await goose.locator(".sub").textContent()).trim(), w.getsLinks);
        assert.equal((await goose.locator(".segs .opt.on").textContent()).trim(), w.links);
        assert.equal((await pi.locator(".sub").textContent()).trim(), w.getsCopies, "Pi keeps the library's way");
        assert.deepEqual(await leftBorders(page, "#modal .lib-howsheet"), []);
        // back to the library's way
        await press(page, goose.locator(".segs .opt").nth(0));
        // the answer draws the rows again, every option replaced: the next press waits for it
        await goose.locator(".sub", { hasText: w.getsCopies }).waitFor();
        assert.deepEqual(posts[3], { path: "how", agent: "goose", how: "" });
        assert.equal((await goose.locator(".segs .opt.on").textContent()).trim(), w.libWay);
        await press(page, goose.locator(".segs .opt").nth(1));
        await waitStatus(page, w.gooseLinks);
        await sheet.locator(".bar button.primary").click();
        await sheet.waitFor({ state: "detached" });
        assert.equal(await page.getByRole("alertdialog").count(), 0, "saved skill choices close without a discard question");
        assert.equal((await bar.locator(".lib-howagent").textContent()).trim(), w.byAgentOne, "the button counts the agents with a way of their own");
        assert.equal(await scrolled(page), before, "the sheet scrolls nothing");

        await press(page, bar.locator(".lib-howagent"));
        await sheet.waitFor();
        await press(page, goose.locator(".segs .opt").nth(2));
        await goose.locator(".sub", { hasText: w.getsCopies }).waitFor();
        if (lang === "en") await page.keyboard.press("Escape");
        else await page.evaluate(() => { show("agents"); });
        await sheet.waitFor({ state: "detached" });
        assert.equal(await page.getByRole("alertdialog").count(), 0, "Escape and page changes keep already saved choices");

        assert.equal(await page.locator("select").count(), 0, "no native select");
        assert.deepEqual(await leftBorders(page, "#lib-skillhow, #view-library .lib-skill"), []);
      });
    }

    assert.deepEqual(errors, []);
  });
}

// Crush explains the Windows copy requirement. A plugin that shares Pi's
// skills folder names Pi when that folder receives copies.
for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the sheet says why an agent gets copies", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    const errors = [];
    t.after(async () => {
      if (errors.length) console.log(errors);
      await browser.close();
    });
    for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
      await t.test(lang, async (t) => {
        const w = words[lang];
        const ctx = await browser.newContext({ viewport: { width: 420, height: 760 } });
        t.after(() => ctx.close());
        await ctx.addInitScript(() => { try { localStorage.setItem("magpie.libTab", "skills"); } catch {} });
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, [], { pi: "copy" }));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        await page.locator("#view-library .lib-body:not(.lib-skel) .lib-row").first().waitFor();
        await press(page, page.locator("#lib-skillhow .lib-howagent"));
        const sheet = page.locator("#modal .lib-howsheet");
        await sheet.waitFor();
        const row = (id) => sheet.locator(`.lib-how-row[data-agent="${id}"]`);
        const sub = async (id) => (await row(id).locator(".sub").textContent()).trim();
        assert.equal(await row("pi").locator(".segs").count(), 1, "Pi has its switch");
        assert.equal(await sub("crush"), w.junctionOnly);
        assert.equal(await row("crush").locator(".segs").count(), 0);
        assert.equal(await sub("workspace-agent"), w.sharedPi);
        assert.equal(await row("workspace-agent").locator(".segs").count(), 1);
        // the longer line wraps inside the sheet at a phone's width
        const over = await sheet.evaluate((s) => [...s.querySelectorAll(".lib-how-row .sub")].filter((e) => e.getBoundingClientRect().right > s.getBoundingClientRect().right + 1).length);
        assert.equal(over, 0, "a reason runs out of the sheet");
      });
    }
    assert.deepEqual(errors, []);
  });
}

// Run with Node's test runner and Playwright on the module path.
// The Sessions page loads a Pi transcript on demand and reuses it when reopened.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const at = (min) => new Date(Date.now() - min * 60e3).toISOString();
const sess = (agent, id, title, min, extra) => ({
  agent, id, cwd: "/work/pi", title, start: at(min + 5), last: at(min), models: [],
  resume: `cd '/work/pi' && ${agent} --session ${id}`, path: `~/.pi/agent/sessions/--work-pi--/${id}.jsonl`, size: 4096, messages: 6, files: 1, deletable: true, ...extra,
});

const PARTS = [
  { role: "user", kind: "text", text: "Rename foo to bar" },
  { role: "assistant", kind: "thinking", text: "grep for it first" },
  { role: "assistant", kind: "tool_use", name: "bash", text: '{\n  "command": "grep -rn foo"\n}' },
  { role: "tool", kind: "tool_result", name: "bash", text: "a.go:3: foo()" },
  { role: "assistant", kind: "text", text: "Renamed foo to bar in a.go." },
];

function serve(lang, calls) {
  const store = {
    pi: [
      sess("pi", "p-1", "Rename foo", 5, { transcript: true }),
      sess("pi", "p-2", "an older one", 50, { transcript: true }),
    ],
    opencode: [{ ...sess("opencode", "o-1", "an opencode chat", 8), deletable: false, resume: "opencode -s o-1" }],
  };
  const state = { agents: [], profiles: [], settings: { lang, theme: "light" } };
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/sessions/manage") {
      const agent = url.searchParams.get("agent") === "opencode" ? "opencode" : "pi";
      return json({
        agents: [
          { agent: "pi", count: store.pi.length, deletable: true, name: "Pi", icon: "pi" },
          { agent: "opencode", count: store.opencode.length, deletable: false, name: "OpenCode", icon: "opencode" },
        ],
        agent, sessions: store[agent], terminal: true, trash: [], trashDir: "~/trash",
      });
    }
    if (url.pathname === "/api/sessions/transcript") {
      calls.push({ path: "transcript", agent: url.searchParams.get("agent"), id: url.searchParams.get("id") });
      return json({ parts: PARTS });
    }
    if (url.pathname === "/api/sessions/terminal") {
      calls.push({ path: "terminal", body: route.request().postDataJSON() });
      return route.fulfill({ status: 204 });
    }
    if (url.pathname === "/api/copy") {
      calls.push({ path: "copy", body: route.request().postDataJSON() });
      return json({});
    }
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const words = {
  en: { nav: "Sessions", show: "Show conversation", talk: "Conversation", you: "You", asst: "Assistant", call: "Tool call", result: "Tool result", thinking: "Thinking" },
  zh: { nav: "会话", show: "查看会话", talk: "会话内容" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh"]) {
    const w = words[lang];
    test(`${engine} ${lang}: a session's conversation opens on demand`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      const page = await (await browser.newContext({ viewport: { width: 900, height: 600 }, reducedMotion: "reduce" })).newPage();
      t.after(async () => {
        if (process.env.ARTIFACT_DIR) {
          await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
          await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `${engine}-${lang}-sessions-talk.png`) });
        }
        await browser.close();
      });
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      page.on("dialog", (d) => { errors.push("a browser dialog: " + d.message()); d.dismiss(); });
      const calls = [];
      await page.route("**/*", serve(lang, calls));
      await page.goto("http://magpie.test/?view=providers");
      await page.locator("#nav").getByRole("button", { name: w.nav, exact: true }).click();
      const view = page.locator("#view-sessions");
      const row = (id) => view.locator(`.row.sm-sess[data-id="${id}"]`);
      await row("p-1").waitFor();
      const top = (l) => l.evaluate((e) => e.getBoundingClientRect().top);
      const still = async (l, what, click) => {
        const before = await top(l);
        await click();
        await page.waitForTimeout(250);
        assert.equal(await top(l), before, `${what} moved the page`);
      };

      await still(row("p-1"), "opening the row", () => row("p-1").locator(".who").click());
      const detail = view.locator(".sess-detail");
      await detail.waitFor();
      const keys = await detail.locator(".sess-line .k").allInnerTexts();
      assert(keys.includes(w.talk));
      const show = detail.locator(".sess-talk-btn");
      assert.equal((await show.textContent()).trim(), w.show);
      assert.equal(await page.locator(".sess-sheet").count(), 0, "the conversation waits to be asked for");
      await still(row("p-1"), "showing the conversation", () => show.click());
      const talk = page.locator(".sess-sheet .sess-talk");
      await talk.locator(".cx-part").first().waitFor();
      assert.deepEqual(calls.filter((c) => c.path === "transcript"), [{ path: "transcript", agent: "pi", id: "p-1" }]);
      assert.equal(await talk.locator(".cx-part").count(), PARTS.length);
      if (lang === "en") {
        assert.deepEqual(await talk.locator(".cx-part .cx-role").allTextContents(), [w.you, w.thinking, w.call, w.result, w.asst]);
      }
      assert.deepEqual(await talk.locator(".cx-name").allTextContents(), ["bash", "bash"]);
      assert.equal(await talk.locator("details.cx-part").getAttribute("open"), null, "thinking is folded");
      assert((await talk.locator(".cx-t").first().textContent()).includes("Rename foo to bar"));
      // closed, and shown again from what was read
      await page.locator(".sess-sheet .bar .primary").click();
      await page.locator(".sess-sheet").waitFor({ state: "detached" });
      await show.click();
      await talk.locator(".cx-part").first().waitFor();
      assert.equal(calls.filter((c) => c.path === "transcript").length, 1, "read once");
      await page.locator(".sess-sheet .bar .primary").click();
      await page.locator(".sess-sheet").waitFor({ state: "detached" });

      const border = await page.evaluate(() => [...document.querySelectorAll("#view-sessions, #view-sessions *")]
        .filter((e) => parseFloat(getComputedStyle(e).borderLeftWidth) > 1 && getComputedStyle(e).borderLeftColor !== getComputedStyle(e).borderRightColor).map((e) => e.className));
      assert.deepEqual(border, [], "no left-border accent");
      if (process.env.SCREENSHOT_DIR) {
        await fs.mkdir(process.env.SCREENSHOT_DIR, { recursive: true });
        await page.screenshot({ path: path.join(process.env.SCREENSHOT_DIR, `${engine}-${lang}-sessions-talk.png`), fullPage: true });
      }

      // A session with no transcript has no conversation action.
      await view.locator(".sm-agents .opt", { hasText: "OpenCode" }).click();
      const o = view.locator('.row.sm-sess[data-id="o-1"]');
      await o.waitFor();
      await o.locator(".who").click();
      await view.locator(".sess-detail").waitFor();
      assert.equal(await view.locator(".sess-talk-btn").count(), 0);

      if (lang === "zh") {
        const missing = await page.evaluate(() => ["Conversation", "Show conversation", "Top", "Bottom", "Previous turn", "Next turn", "Reading…"].filter((k) => !I18N.zh[k] || !I18N.ja[k] || !I18N.de[k]));
        assert.deepEqual(missing, [], "every string has its Chinese, Japanese and German");
      }
      assert.deepEqual(errors, []);
    });
  }
}

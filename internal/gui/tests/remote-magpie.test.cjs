// Run with Node's test runner and Playwright on the module path; see README.md.
// The add sheet offers ChatGPT, providers from plugins, a custom provider,
// and Remote magpie. Searching for remote, magpie or 远程 finds the remote
// provider at a narrow width without sideways scrolling. It is added
// with its address and key alone: the Remote magpie editor asks for the address above the key,
// with a hint on where the other magpie shows it and that each request
// goes on in the API the agent spoke. Adding without one says so in its
// own words and sends nothing; with one, the address goes as the preset's
// endpoint, however it was typed (the backend puts every API on it).
// Below the key, a Name and an ID, left blank the preset's, the ID
// following the name until one is typed; and a switch, off, for its MCP
// servers to be added to the Library (treeman_26897 on Discord), which a
// saved one's editor has too, as the backend reads it.
// Nothing moves the page. English and Chinese; no backend, the API is
// faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");

const presets = [
  { id: "openai", name: "OpenAI", icon: "openai", kind: "vendor", chat: "https://api.openai.com/v1", added: false },
  { id: "openrouter", name: "OpenRouter", icon: "openai", kind: "relay", chat: "https://openrouter.ai/api/v1", added: true },
  { id: "ollama", name: "Ollama", icon: "ollama", kind: "local", chat: "http://localhost:11434/v1", noKey: true, added: false },
  { id: "remote-magpie", name: "Remote magpie", icon: "magpie", kind: "remote", added: false,
    note: "another computer's magpie, shared on its network", endpoint: "http://192.168.1.20:3425",
    endpointHint: "The address and API key the other computer's magpie shows in Settings › Network and sharing, under Share on local network. Its models and routing groups are listed here; each request goes on in the API the agent spoke.",
    endpointNeeded: "The other magpie's address is needed" },
];
const providers = [{ id: "openrouter", name: "OpenRouter", icon: "openai", preset: "openrouter", models: [], agents: [], key: { set: true, masked: "sk-…ab12" } },
  { id: "office", name: "Office", icon: "magpie", preset: "remote-magpie", chat: "http://office/v1", responses: "http://office/v1", anthropic: "http://office", decide: "http://office/v1",
    libraryMCP: true, deciders: ["judge/custom-a", "judge/custom-b"], models: [{ id: "lib/m1", name: "Chat", on: true }, { id: "judge/custom-a", name: "custom-a · judge", on: false }, { id: "judge/custom-b", name: "custom-b · judge", on: false }], agents: [], key: { set: true, masked: "sk-…ab12" } },
];

function server(lang, saves) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json({ providers, presets, excluded: [], gateway: { running: true, window: true },
      plugins: [{ id: "fixture-provider", name: "Fixture Plugin", icon: "generic", spec: "fixture-provider", methods: [] }],
    });
    if (url.pathname === "/api/provider/save") {
      saves.push(route.request().postDataJSON());
      return json({ providers, presets, excluded: [], gateway: { running: true, window: true } });
    }
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: { field: "Endpoint", hint: /Settings › Network and sharing, under Share on local network.*the API the agent spoke/, needed: "The other magpie's address is needed", note: "another computer's magpie, shared on its network", add: "Add", name: "Name", mcp: "Add its MCP servers to the Library",
    decide: ["Jev endpoint", "System One endpoint"] },
  zh: { field: "接口地址", hint: /设置 › 网络与共享 › 局域网共享.*原样转发/, needed: "需要填写另一台 magpie 的地址", note: "远程：另一台电脑上的 magpie，局域网共享", add: "添加", name: "名称", mcp: "把它的 MCP 服务器加到资源库",
    decide: ["Jev 端点", "System One 端点"] },
};

// the add sheet's headings, each with the names of the rows under it
const sections = (page) => page.evaluate(() => [...document.querySelectorAll("#addSheet .kind")].map((k) => [
  k.querySelector("b").textContent, k.querySelector("span")?.textContent || "",
  [...k.nextElementSibling.querySelectorAll(".tile .n")].map((n) => n.textContent),
]));
const H = {
  en: { remote: ["Another computer's magpie", "shared on its network"], plugins: "From plugins", browse: "More in Plugins", finds: ["remote", "Magpie"] },
  zh: { remote: ["另一台电脑上的 magpie", "在它的局域网上共享"], plugins: "来自插件", browse: "插件中还有更多", finds: ["remote", "magpie", "远程"] },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the add sheet offers ChatGPT, custom, plugins and Remote magpie", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async () => {
        const h = H[lang];
        const page = await (await browser.newContext({ viewport: { width: 420, height: 800 } })).newPage();
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, []));
        await page.goto("http://magpie.test/?view=providers");
        await page.locator("#addProvider").click();
        const sheet = page.locator("#addSheet");
        await sheet.locator('[data-pick="ChatGPT"]').waitFor();
        assert.equal(await sheet.locator('[data-pick="custom"]').count(), 1);
        const all = await sections(page);
        assert.equal(all.length, 3, JSON.stringify(all));
        assert.deepEqual(all[0][2], ["ChatGPT"]);
        assert.equal(all[1][0], h.plugins);
        assert.deepEqual(all[1][2], ["Fixture Plugin", h.browse]);
        assert.deepEqual(all[2], [...h.remote, ["Remote magpie"]]);
        assert.equal(await page.evaluate(() => document.scrollingElement.scrollWidth <= innerWidth), true, "no sideways scroll");

        const q = sheet.locator("input").first();
        for (const word of h.finds) {
          await q.fill(word);
          await page.waitForFunction(() => document.querySelectorAll("#addSheet .tile").length === 1);
          assert.deepEqual(await sections(page), [[...h.remote, ["Remote magpie"]]], word);
        }
        assert.deepEqual(errors, []);
        await page.context().close();
      });
    }
  });
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": Remote magpie asks for the other magpie's address", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) {
      await t.test(lang, async () => {
        const w = L[lang];
        const saves = [];
        const page = await (await browser.newContext({ viewport: { width: 900, height: process.env.ARTIFACT_DIR ? 1500 : 700 } })).newPage();
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, saves));
        await page.goto("http://magpie.test/?view=providers");
        // A remote's explicit list is authoritative, including an empty
        // list after refresh: Jev Router still belongs to chat.
        const classifications = await page.evaluate(() => {
          const remote = {
            preset: "remote-magpie", chat: "http://office/v1", decide: "http://office/v1",
            deciders: ["judge/custom", "judge/@cf/cloudflare/clef"],
          };
          return [
            decidesModel(remote, "judge/custom"),
            decidesModel(remote, "judge/@cf/cloudflare/clef"),
            decidesModel(remote, "relay/typesafe/jev-router"),
            decidesModel({ ...remote, deciders: [] }, "relay/typesafe/jev-router"),
          ];
        });
        assert.deepEqual(classifications, [true, true, false, false]);

        // A remote's decision URL is derived from its one address. Both
        // a current peer and one without decisions omit the separate field.
        const saved = page.locator(".editor");
        for (const decisions of [true, false]) {
          if (!decisions) await page.evaluate(() => {
            const remote = providers.providers.find((p) => p.id === "office");
            remote.models = remote.models.filter((m) => !remote.deciders.includes(m.id));
            remote.deciders = [];
          });
          await page.locator('#providers .row[data-id="office"]').click();
          await saved.locator(".ehead b", { hasText: "Office" }).waitFor();
          // the decision model's own address field, by its label as i18n.js has it
          for (const label of w.decide) assert.equal(await saved.locator("label", { hasText: label }).count(), 0, label);
          assert.equal(await saved.locator('input[type="url"]').count(), 1, "only the remote's address is editable");
          assert.equal(await saved.locator(".library-mcp", { hasText: w.mcp }).locator("input").isChecked(), true, "the switch as the backend reads it");
          if (decisions) await saved.locator(".mchips-rest").click();
          assert.deepEqual(await saved.locator(".mchip > span:first-child").allTextContents(),
            decisions ? ["Chat", "custom-a · judge", "custom-b · judge"] : ["Chat"]);
          if (process.env.ARTIFACT_DIR && engine === "chromium" && lang === "en") {
            await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
            await saved.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `remote-editor-${decisions ? "decisions" : "chat-only"}.png`) });
          }
          await page.keyboard.press("Escape");
          await saved.waitFor({ state: "detached" });
        }
        await page.locator("#addProvider").click();
        const sheet = page.locator("#addSheet");
        const tile = sheet.locator(".tile", { has: page.locator(".n", { hasText: /^Remote magpie$/ }) });
        assert.equal(await tile.getAttribute("title"), w.note);
        // the sheet's last row, under the fold at this height: the reader's
        // wheel brings it up (a scroll from code, Playwright's own included,
        // is put back by the page's scroll guard)
        await sheet.hover();
        for (let i = 0; i < 20; i++) {
          const fold = await page.evaluate(() => document.querySelector("footer.foot").getBoundingClientRect().top);
          if ((await tile.boundingBox()).y + 40 < fold) break;
          await page.mouse.wheel(0, 200);
          await page.waitForTimeout(100);
        }
        await tile.click();
        const ed = page.locator(".editor.new");
        await ed.locator(".ehead b", { hasText: "Remote magpie" }).waitFor();

        // the address field is focused first
        const label = ed.locator("label", { hasText: new RegExp("^" + w.field + "$") });
        assert.equal(await label.count(), 1);
        const endpoint = ed.locator("input.endpoint");
        assert.equal(await endpoint.getAttribute("placeholder"), "http://192.168.1.20:3425");
        assert.equal(await endpoint.getAttribute("type"), "url");
        assert.match(await endpoint.locator("xpath=following-sibling::div[contains(@class,'hint')]").textContent(), w.hint);
        await page.waitForFunction(() => document.activeElement?.classList.contains("endpoint"));
        const key = ed.locator("input[type=password]").first();
        // The opening animation can change the editor's position between reads.
        const [ey, ky, ny] = await ed.evaluate((editor) => [
          editor.querySelector("input.endpoint"), editor.querySelector('input[type="password"]'), editor.querySelector("input.provider-name"),
        ].map((input) => input.getBoundingClientRect().top));
        assert(ey < ky, "the endpoint above the key");
        assert(ky < ny, "the name under the key");
        // a Name and an ID under the key, blank; the switch off
        const name = ed.locator("input.provider-name"), id = ed.locator("input.provider-id");
        assert.equal(await ed.locator("label", { hasText: new RegExp("^" + w.name + "$") }).count(), 1);
        assert.equal(await name.getAttribute("placeholder"), "Remote magpie");
        assert.equal(await id.getAttribute("placeholder"), "remote-magpie");
        const mcp = ed.locator(".library-mcp", { hasText: w.mcp }).locator("input");
        assert.equal(await mcp.isChecked(), false, "off when added");

        // no endpoint: said, nothing sent, the page where it was
        await key.fill("sk-magpie-x");
        const y = await page.evaluate(() => document.scrollingElement.scrollTop);
        await ed.locator(".bar button.primary", { hasText: w.add }).click();
        assert.equal(await ed.locator(".editor-error").textContent(), w.needed);
        assert.equal(saves.length, 0);
        assert.equal(await page.evaluate(() => document.activeElement?.classList.contains("endpoint")), true);
        assert.equal(await page.evaluate(() => document.scrollingElement.scrollTop), y);

        // with one: sent as the preset's, with the key
        await endpoint.fill("192.168.1.20:3425");
        await ed.locator(".bar button.primary", { hasText: w.add }).click();
        await page.waitForFunction(() => !document.querySelector(".editor.new"));
        assert.equal(saves.length, 1);
        const s = saves[0];
        assert.equal(s.preset, "remote-magpie");
        assert.equal(s.key, "sk-magpie-x");
        assert.equal(s.chat, "192.168.1.20:3425");
        assert.equal(s.name, "Remote magpie");
        assert.equal(s.id, "remote-magpie");
        assert.equal(s.libraryMCP, false);
        assert.equal(s.libraryShared, false, "skills and prompts off when added");

        // named, its id following; then an id of its own; switched on
        await page.locator("#addProvider").click();
        await tile.click();
        await ed.locator(".ehead b", { hasText: "Remote magpie" }).waitFor();
        await ed.locator("input.endpoint").fill("192.168.1.21:3425");
        await ed.locator("input[type=password]").first().fill("sk-magpie-y");
        await ed.locator("input.provider-name").fill("Home Lab");
        await page.evaluate(() => renderProviders());
        assert.equal(await ed.locator("input.provider-name").inputValue(), "Home Lab");
        assert.equal(await ed.locator("input.provider-id").getAttribute("placeholder"), "home-lab");
        await ed.locator(".library-mcp input").check();
        await ed.locator(".library-shared input").check();
        await ed.locator(".bar button.primary", { hasText: w.add }).click();
        await page.waitForFunction(() => !document.querySelector(".editor.new"));
        assert.deepEqual([saves[1].name, saves[1].id, saves[1].libraryMCP, saves[1].libraryShared], ["Home Lab", "home-lab", true, true]);
        await page.locator("#addProvider").click();
        await tile.click();
        await ed.locator(".ehead b", { hasText: "Remote magpie" }).waitFor();
        await ed.locator("input.endpoint").fill("192.168.1.22:3425");
        await ed.locator("input[type=password]").first().fill("sk-magpie-z");
        await ed.locator("input.provider-name").fill("Home Lab");
        await ed.locator("input.provider-id").fill("Lab 2");
        await page.evaluate(() => renderProviders());
        assert.equal(await ed.locator("input.provider-id").inputValue(), "Lab 2");
        await ed.locator(".bar button.primary", { hasText: w.add }).click();
        await page.waitForFunction(() => !document.querySelector(".editor.new"));
        assert.deepEqual([saves[2].name, saves[2].id, saves[2].libraryMCP], ["Home Lab", "lab-2", false]);

        // The custom editor has protocol URLs and no remote Library switches.
        let releaseRates;
        const loadRates = new Promise((resolve) => { releaseRates = resolve; });
        await page.route("**/keyrates.js", async (route) => {
          await loadRates;
          await route.fallback();
        });
        const askRates = page.waitForRequest("**/keyrates.js");
        await page.locator("#addProvider").click();
        await sheet.locator('[data-pick="custom"]').click();
        await ed.locator(".ehead b", { hasText: lang === "zh" ? "自定义供应商" : "Custom provider" }).waitFor();
        await askRates;
        assert.equal(await ed.locator("input.endpoint").count(), 0);
        assert.equal(await ed.locator(".library-mcp").count(), 0);
        assert.equal(await ed.locator(".library-shared").count(), 0);
        const loadedRates = page.waitForResponse("**/keyrates.js");
        await page.keyboard.press("Escape");
        await page.locator("#modal.out").waitFor();
        releaseRates();
        await (await loadedRates).finished();
        await ed.waitFor({ state: "detached" });

        // a saved one's switch turned off: sent so
        await page.locator('#providers .row[data-id="office"]').click();
        await saved.locator(".ehead b", { hasText: "Office" }).waitFor();
        await saved.locator(".library-mcp input").uncheck();
        await Promise.all([page.waitForResponse((r) => r.url().endsWith("/api/provider/save")), saved.locator(".bar button.primary").first().click()]);
        assert.equal(saves.length, 4);
        assert.deepEqual([saves[3].from, saves[3].libraryMCP], ["office", false]);
        assert.deepEqual(errors, []);
        await page.context().close();
      });
    }
  });
}

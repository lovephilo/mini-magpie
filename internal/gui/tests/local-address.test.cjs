// Run with Node's test runner and Playwright on the module path; see README.md.
// A saved local provider keeps the Server address field above the key.
// Moving it updates each API's URL in the preview, Test and Save, while
// a separately edited decision endpoint keeps its own address. Restoring
// the original address preserves independently configured URLs. Invalid
// addresses are focused and explained without a write. The editor fits
// narrow windows in all five languages. The API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");

const savedPresets = [
  { id: "openai", name: "OpenAI", icon: "openai", kind: "vendor", chat: "https://api.openai.com/v1" },
  { id: "ollama", name: "Ollama", icon: "ollama", kind: "local", chat: "http://localhost:11434/v1", anthropic: "http://localhost:11434", note: "your local models" },
  { id: "lmstudio", name: "LM Studio", icon: "lmstudio", kind: "local", chat: "http://localhost:1234/v1", note: "local server, port 1234 by default" },
  { id: "omlx", name: "oMLX", icon: "omlx", kind: "local", chat: "http://localhost:8000/v1", responses: "http://localhost:8000/v1", anthropic: "http://localhost:8000", decide: "http://localhost:8000/v1", note: "local server, port 8000 by default" },
].map((p) => ({ ...p, added: true }));
const base = {
  icon: "generic", chat: "", responses: "", anthropic: "", catalog: "",
  models: [{ id: "qwen3", name: "Qwen3", on: true }], agents: [], fallback: [], headers: {},
  key: { set: false, masked: "", optional: true }, keyList: [], balanceToken: { takes: false, set: false }, proxy: "", searches: false, unredacted: false,
};
// an oMLX on another computer, and one whose URLs were set apart (another
// app's import): its Anthropic URL on another host than its chat one
const studio = { ...base, id: "omlx", name: "oMLX", icon: "omlx", preset: "omlx", host: "192.168.1.5:8000", chat: "http://192.168.1.5:8000/v1", responses: "http://192.168.1.5:8000/v1", anthropic: "http://192.168.1.5:8000", decide: "http://192.168.1.5:8000/v1" };
// an LM Studio where the preset puts it
const home = { ...base, id: "lmstudio", name: "LM Studio", icon: "lmstudio", preset: "lmstudio", host: "localhost:1234", chat: "http://localhost:1234/v1" };
const apart = { ...base, id: "omlx-2", name: "oMLX Apart", icon: "omlx", preset: "omlx", host: "10.0.0.2:8000", chat: "http://10.0.0.2:8000/v1", anthropic: "http://10.0.0.3:9000" };
const ollama = { ...base, id: "ollama", name: "Ollama", icon: "ollama", preset: "ollama", host: "localhost:11434", chat: "http://localhost:11434/v1", anthropic: "http://localhost:11434" };
const vendor = { ...base, id: "openai", name: "OpenAI", icon: "openai", preset: "openai", chat: "https://api.openai.com/v1", key: { set: true, masked: "sk-…ab12" } };

function server(lang, saves, asks) {
  const list = { providers: [studio, apart, home, ollama, vendor], presets: [], savedPresets, excluded: [], gateway: { running: true, window: true } };
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json(list);
    if (url.pathname === "/api/provider/save") {
      saves.push(route.request().postDataJSON());
      return json(list);
    }
    // a Test asks with the URLs as typed, before a Save
    if (url.pathname === "/api/provider/test") {
      asks.push(route.request().postDataJSON());
      return json({ results: [] });
    }
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname === "/api/gateway/trace") return json({ routes: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: { more: "Server address", field: "Address", hint: "Where the server listens; change the port, or give another computer's address", bad: "Address: ftp://box isn't an address like http://localhost:11434", test: "Test", save: "Save" },
  zh: { more: "服务器地址", field: "地址", hint: "服务监听的地址；可改端口，或填另一台电脑的地址", bad: "地址：ftp://box 不是形如 http://localhost:11434 的地址", test: "测试", save: "保存" },
  "zh-TW": { more: "伺服器位址", field: "位址", hint: "伺服器監聽的位址；可改連接埠，或填另一臺電腦的位址", bad: "位址：ftp://box 不是 http://localhost:11434 這樣的位址", test: "測試", save: "儲存" },
  ja: { more: "サーバーアドレス", field: "アドレス", hint: "サーバーが待ち受けるアドレスです。ポートを変えるか、別のコンピューターのアドレスを入力します", bad: "アドレス：ftp://box は http://localhost:11434 のようなアドレスではありません", test: "テスト", save: "保存" },
  de: { more: "Serveradresse", field: "Adresse", hint: "Wo der Server lauscht; ändern Sie den Port oder geben Sie die Adresse eines anderen Computers an", bad: "Adresse: ftp://box ist keine Adresse wie http://localhost:11434", test: "Testen", save: "Speichern" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": a local server's address", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of Object.keys(L)) {
      for (const width of [900, 440]) {
        await t.test(`${lang} ${width}`, async (t) => {
          const w = L[lang];
          const saves = [], asks = [];
          const context = await browser.newContext({ viewport: { width, height: 760 }, reducedMotion: "reduce" });
          t.after(() => context.close());
          const page = await context.newPage();
          page.setDefaultTimeout(5000);
          page.setDefaultNavigationTimeout(60000);
          const errors = [];
          page.on("pageerror", (e) => errors.push(e.message));
          await page.route("**/*", server(lang, saves, asks));
          await page.goto("http://magpie.test/?view=providers");
          const shot = async (name) => {
            if (!process.env.ARTIFACT_DIR) return;
            await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
            // the editor faded in after a Save's list, not caught halfway
            await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {}))));
            await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `local-address-${engine}-${lang}-${width}-${name}.png`), fullPage: true });
          };
          const ed = page.locator(".editor");
          const address = ed.locator("input.address");
          const shown = () => address.isVisible();
          const eps = async () => (await ed.locator(".eps code").allTextContents()).join(" ");
          const row = (id) => page.locator(`#providers .row[data-id="${id}"]`);
          const saveButton = ed.locator(".bar").getByRole("button", { name: w.save, exact: true });
          const save = async () => {
            const [response] = await Promise.all([page.waitForResponse("**/api/provider/save"), saveButton.click()]);
            await ed.waitFor({ state: "detached" });
            return response.request().postDataJSON();
          };
          const tested = async () => {
            const [response] = await Promise.all([
              page.waitForResponse("**/api/provider/test"),
              ed.locator(".eps").getByRole("button", { name: w.test, exact: true }).click(),
            ]);
            return response.request().postDataJSON();
          };

          // a saved local provider's address is shown above the key
          await row("ollama").click();
          await ed.locator(".ehead b", { hasText: "Ollama" }).waitFor();
          assert.equal(await shown(), true);
          assert.equal(await ed.locator("details.more", { has: page.locator("input.address") }).count(), 0);
          assert.equal(await ed.locator("label", { hasText: new RegExp("^" + w.more + "$") }).count(), 1);
          const key = ed.locator("input[type=password]").first();
          assert((await address.boundingBox()).y < (await key.boundingBox()).y, "the address above the key");
          assert.equal(await address.inputValue(), "http://localhost:11434");
          assert.equal(await address.getAttribute("placeholder"), "http://localhost:11434");
          assert.equal(await address.locator("xpath=following-sibling::div[contains(@class,'hint')]").textContent(), w.hint);
          const box = await address.boundingBox();
          assert(box.width >= 200 && box.x + box.width <= width, `the field keeps its width: ${JSON.stringify(box)}`);
          assert.equal(await eps(), "http://localhost:11434/v1 http://localhost:11434");

          // no address: said, focused, nothing sent, the page where it was
          await address.fill("ftp://box");
          const y = await page.evaluate(() => document.scrollingElement.scrollTop);
          await saveButton.click();
          assert.equal(await ed.locator(".editor-error").textContent(), w.bad);
          assert.deepEqual(saves, []);
          assert.equal(await page.evaluate(() => document.activeElement?.classList.contains("address")), true);
          assert.equal(await page.evaluate(() => document.scrollingElement.scrollTop), y);

          // each endpoint keeps its path when the local server moves
          await address.fill("127.0.0.1:11435/v1");
          assert.equal(await eps(), "http://127.0.0.1:11435/v1 http://127.0.0.1:11435");
          await shot("ollama");
          const moved = await save();
          assert.equal(moved.id, "ollama");
          assert.equal("address" in moved, false);
          assert.equal(moved.chat, "http://127.0.0.1:11435/v1");
          assert.equal(moved.anthropic, "http://127.0.0.1:11435");
          assert(!moved.responses, JSON.stringify(moved));

          // saving an untouched address preserves the original endpoints
          await row("omlx").click();
          await ed.locator(".ehead b", { hasText: /^oMLX$/ }).waitFor();
          assert.equal(await shown(), true);
          assert.equal(await address.inputValue(), "http://192.168.1.5:8000");
          let s = await save();
          assert.equal("address" in s, false);
          assert.equal(s.chat, "http://192.168.1.5:8000/v1");
          assert.equal(s.anthropic, "http://192.168.1.5:8000");
          assert.equal(s.decide, "http://192.168.1.5:8000/v1");

          // moved: its URLs there
          await row("omlx").click();
          await address.fill("https://studio.local:8001");
          // its decision API (#1641) is the same server's: it moves too
          assert.equal(await ed.locator("input.decide-url").inputValue(), "https://studio.local:8001/v1");
          assert.equal(await eps(), "https://studio.local:8001/v1 https://studio.local:8001/v1 https://studio.local:8001 https://studio.local:8001/v1");
          let asked = await tested();
          assert.equal(asked.chat, "https://studio.local:8001/v1");
          assert.equal(asked.responses, "https://studio.local:8001/v1");
          assert.equal(asked.anthropic, "https://studio.local:8001");
          await shot("edit");
          s = await save();
          assert.equal("address" in s, false);
          assert.equal(s.chat, "https://studio.local:8001/v1");
          assert.equal(s.responses, "https://studio.local:8001/v1");
          assert.equal(s.anthropic, "https://studio.local:8001");
          assert.equal(s.decide, "https://studio.local:8001/v1");

          // a decision endpoint typed in its own field is kept as typed
          await row("omlx").click();
          await ed.locator("input.decide-url").fill("https://jev.example/v1");
          await address.fill("https://studio.local:8002");
          assert.equal(await ed.locator("input.decide-url").inputValue(), "https://jev.example/v1");
          s = await save();
          assert.equal(s.chat, "https://studio.local:8002/v1");
          assert.equal(s.decide, "https://jev.example/v1");

          // URLs set apart, saved with the address untouched, stay apart
          await page.locator(".row.provider", { hasText: "oMLX Apart" }).click();
          await ed.locator(".ehead b", { hasText: "oMLX Apart" }).waitFor();
          assert.equal(await shown(), true);
          assert.equal(await address.inputValue(), "http://10.0.0.2:8000");
          const apartEps = "http://10.0.0.2:8000/v1 http://10.0.0.3:9000";
          assert.equal(await eps(), apartEps);
          s = await save();
          assert.equal("address" in s, false);
          assert.equal(s.chat, "http://10.0.0.2:8000/v1");
          assert.equal(s.anthropic, "http://10.0.0.3:9000");

          // edited, then put back as it was: still apart, in the Endpoints,
          // a Test and the Save
          await page.locator(".row.provider", { hasText: "oMLX Apart" }).click();
          await ed.locator(".ehead b", { hasText: "oMLX Apart" }).waitFor();
          // on macOS End doesn't move the caret, and focusing a field puts
          // it at the start: focus first, then the caret, then the keys
          await address.focus();
          await address.evaluate((el) => el.setSelectionRange(el.value.length, el.value.length));
          await page.keyboard.press("Backspace");
          assert.equal(await eps(), "http://10.0.0.2:800/v1 http://10.0.0.2:800");
          await page.keyboard.press("0");
          assert.equal(await address.inputValue(), "http://10.0.0.2:8000");
          assert.equal(await eps(), apartEps);
          asked = await tested();
          assert.equal(asked.chat, "http://10.0.0.2:8000/v1");
          assert.equal(asked.anthropic, "http://10.0.0.3:9000");
          s = await save();
          assert.equal(s.chat, "http://10.0.0.2:8000/v1");
          assert.equal(s.anthropic, "http://10.0.0.3:9000");

          // no address, then put back: the same
          await page.locator(".row.provider", { hasText: "oMLX Apart" }).click();
          await ed.locator(".ehead b", { hasText: "oMLX Apart" }).waitFor();
          await address.fill("ftp://box");
          assert.equal(await eps(), apartEps);
          const savedCount = saves.length;
          await saveButton.click();
          assert.equal(await ed.locator(".editor-error").textContent(), w.bad);
          assert.equal(saves.length, savedCount);
          await address.fill("http://10.0.0.2:8000");
          assert.equal(await eps(), apartEps);
          s = await save();
          assert.equal(s.chat, "http://10.0.0.2:8000/v1");
          assert.equal(s.anthropic, "http://10.0.0.3:9000");

          // one where the preset puts it: shown too, there to change, and
          // saved as it is
          await page.locator(".row.provider", { hasText: "LM Studio" }).click();
          await ed.locator(".ehead b", { hasText: "LM Studio" }).waitFor();
          assert.equal(await shown(), true, "shown at the preset's address");
          assert.equal(await address.inputValue(), "http://localhost:1234");
          s = await save();
          assert.equal("address" in s, false);
          assert.equal(s.chat, "http://localhost:1234/v1");

          // a saved vendor preset has no local address field
          await row("openai").click();
          await ed.locator(".ehead b", { hasText: "OpenAI" }).waitFor();
          assert.equal(await address.count(), 0);
          assert.equal(asks.length, 2);
          assert.deepEqual(errors, []);
        });
      }
    }
  });
}

// Settings page: appearance, fonts, theme/locale/zoom, proxies, warm-ups/check-ins, privacy/masking settings, and save queue.


const THEMES = [["system", "System"], ["light", "Light"], ["dark", "Dark"]];
const LOCALES = [["system", "System"], ["en", "English"], ["zh", "简体中文"], ["zh-TW", "繁體中文"], ["ja", "日本語"], ["de", "Deutsch"]];
const TRAYS = [["panel", "Open the quick panel"], ["window", "Open the main window"]];
const CURRENCIES = [["usd", "$ USD"], ["cny", "¥ CNY"]];
// The text size is the windows' own zoom, as a browser's Ctrl/Cmd +: the
// page is laid out again in larger CSS pixels, so everything it measures is
// as at 100%, and magpie sizes the windows around it (textsize.go). None is
// under 100%: WebView2 and WebKitGTK zoom no smaller through Wails. 115 and
// 120 sit between 110 and 125, where 110 read small and 125 crowded on a 4K
// screen at 200% (WeltAn_X on X).
const TEXT_SIZES = [100, 110, 115, 120, 125, 150];
const textSizeKeys = () => /^Mac/.test(navigator.platform) ? "⌘+ ⌘− ⌘0" : "Ctrl+ Ctrl− Ctrl+0";
// --zoom is the text size for what is placed against the window's own
// drawing, which does not grow with the page: the Mac's traffic lights.
function applyZoom(n) {
  document.documentElement.style.setProperty("--zoom", web ? 1 : (n || 100) / 100);
}
let textSize = window.bootPrefs?.textSize || 100;
// A new text size lays every page out anew: what was clicked (the size's
// own button) isn't held where it was, nor any room kept for it, or the
// page zoomed out at its foot was given a blank as tall as it shrank
// (#911). Nothing is scrolled; the browser fits the page as it is.
function newTextSize() {
  held = null;
  for (const v of document.querySelectorAll(".view")) setRoom(v, 0);
}
async function setTextSize(n) {
  if (web || n === textSize) return;
  textSize = n;
  newTextSize();
  applyZoom(n);
  try {
    prefs = await writingPrefs(api("settings/text-size", { size: n }));
    state.settings = prefs;
    if (view === "settings") renderSettings();
  } catch (e) {
    statusErr(e);
  }
}
// The quick panel's own shortcut from any app (ben hanks): while its field
// listens, a letter, digit, Space or F key with Ctrl, Alt or Cmd/Win (an F
// key alone too) is sent as Wails names it (panelkey.go), ahead of the
// keys below; Esc or leaving the field stops it. Wayland's desktop binds
// it itself, to the command the row shows.
let keyRec = false;
const MAC = /^Mac/.test(navigator.platform);
const keyName = (a) => MAC ? a.replace("Ctrl+", "⌃").replace("Option+", "⌥").replace("Shift+", "⇧").replace("Cmd+", "⌘")
  : a.replace("Super", /^Win/.test(navigator.platform) ? "Win" : "Super");
function renderPanelKey(s) {
  const k = s.panelKeys || {}, box = $("#panelKey"), sub = $("#panelKeyRow .sub"), cur = s.panelShortcut || "";
  $("#panelKeyRow").hidden = web;
  sub.hidden = k.can && !(cur && k.taken === cur);
  sub.textContent = k.can ? t("Another app already uses this shortcut") : t("Set it in your desktop's keyboard settings, to run {command}", { command: k.command });
  const b = el("button", "key-rec" + (keyRec ? " on" : ""), keyRec ? t("Type shortcut") : cur ? keyName(cur) : t("Record shortcut"));
  b.type = "button";
  b.disabled = !k.can;
  b.onclick = () => { keyRec = !keyRec; renderSettings(); };
  b.onblur = () => setTimeout(() => { if (keyRec && !box.contains(document.activeElement)) { keyRec = false; renderSettings(); } });
  const x = el("button", "key-clear", svg(CROSS, 10, 2));
  x.type = "button";
  x.setAttribute("aria-label", x.title = t("Clear"));
  x.hidden = !cur;
  x.onclick = () => { keyRec = false; prefWrite(api("settings/panel-shortcut", { shortcut: "" })); };
  box.replaceChildren(b, x);
  if (keyRec) b.focus(NO_SCROLL);
}
if (!web) addEventListener("keydown", (e) => {
  if (!keyRec) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  if (e.key === "Escape") return void ((keyRec = false), renderSettings());
  const c = e.code, f = /^F([1-9]|1\d|20)$/.test(c), k = /^(?:Key|Digit)(.)$/.exec(c)?.[1] || (f || c === "Space" ? c : "");
  if (!k || !(f || e.ctrlKey || e.altKey || e.metaKey)) return;
  keyRec = false;
  prefWrite(api("settings/panel-shortcut", { shortcut: [e.ctrlKey && "Ctrl", e.altKey && (MAC ? "Option" : "Alt"), e.shiftKey && "Shift", e.metaKey && (MAC ? "Cmd" : "Super"), k].filter(Boolean).join("+") }));
}, true);
// Ctrl/Cmd + = and − step through the sizes, 0 goes back to 100%, in the
// window and the panel alike; in a browser tab they are the browser's.
if (!web) addEventListener("keydown", (e) => {
  const mod = /^Mac/.test(navigator.platform) ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
  if (!mod || e.altKey) return;
  const k = e.code === "NumpadAdd" || e.key === "=" || e.key === "+" ? 1
    : e.code === "NumpadSubtract" || e.key === "-" || e.key === "_" ? -1
    : e.code === "Digit0" || e.code === "Numpad0" || e.key === "0" ? 0 : null;
  if (k === null) return;
  e.preventDefault();
  const i = TEXT_SIZES.indexOf(textSize);
  const n = k === 0 ? 100 : TEXT_SIZES[Math.max(0, Math.min(TEXT_SIZES.length - 1, (i < 0 ? 0 : i) + k))];
  if (n === textSize) return;
  setTextSize(n);
  status(t("Text size {n}%", { n }));
}, true);
// Cmd+, (Ctrl+, off the Mac) opens Settings, as it does in a Mac app
// (#670), from the window or the panel alike and from a text box too; in a
// browser tab it is the browser's. Cmd+K (Ctrl+K) is Settings' search,
// which finds a setting on any page (findAnywhere), in a tab too.
addEventListener("keydown", (e) => {
  const mod = /^Mac/.test(navigator.platform) ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
  if (!mod || e.altKey || e.shiftKey || e.repeat) return;
  const k = e.code === "KeyK" || e.key === "k" ? findAnywhere : !web && (e.key === "," || e.code === "Comma") ? openSettings : null;
  if (!k) return;
  e.preventDefault();
  k();
}, true);

// Font discovery is lazy and separate from polling the app's state. Drafts
// keep the family/style controls usable while the shared save queue drains.
let fontList = null, fontListError = false, fontFlight = null, fontRevision = 0;
const fontDrafts = {};
function fontChoices(s) {
  if (web) return { ...s, ...magpieCore.desktopFonts.own() };
  return { ...s, ...Object.fromEntries(Object.entries(fontDrafts).map(([k, d]) => [k, d.value])) };
}
// The native host notifies both existing webviews after a successful save.
// The sender finishes its own queued writes; the other page updates now.
window.receiveFonts = (s) => {
  if (web || prefsBusy) return;
  const fonts = { uiFont: s.uiFont || null, codeFont: s.codeFont || null };
  if (prefs) Object.assign(prefs, fonts);
  if (state?.settings) Object.assign(state.settings, fonts);
  magpieCore.desktopFonts.apply(fonts);
  if (prefs && view === "settings") renderFonts(prefs);
};
async function loadFonts(refresh = false) {
  if (fontFlight || (fontList !== null && !refresh)) return fontFlight;
  fontListError = false;
  fontFlight = api("fonts" + (refresh ? "?refresh=1" : ""))
    .then(async (list) => {
      if (!Array.isArray(list)) throw new Error("invalid font collection");
      // a browser tab's own fonts: only a tab loads webfonts.js
      magpieCore.desktopFonts.catalogue(fontList = web ? await loadAsset("webfonts.js").then(() => magpieCore.webFonts.list(list)) : list);
      magpieCore.desktopFonts.apply(fontChoices(prefs || window.bootPrefs));
    })
    .catch(() => { fontListError = true; })
    .finally(() => { fontFlight = null; if (prefs) renderFonts(prefs); });
  if (prefs) renderFonts(prefs);
  return fontFlight;
}
function chooseFont(key, value) {
  if (web) return magpieCore.desktopFonts.keep(key, value), renderFonts(prefs);
  const revision = ++fontRevision;
  fontDrafts[key] = { value, revision };
  magpieCore.desktopFonts.apply(fontChoices(prefs));
  renderFonts(prefs);
  return savePrefs({ ...prefsKeep(prefs), [key]: value }).finally(() => {
    if (fontDrafts[key]?.revision === revision) delete fontDrafts[key];
    magpieCore.desktopFonts.apply(fontChoices(prefs));
    renderFonts(prefs);
  });
}
function closestFont(styles, old) {
  const exact = styles.find((f) => old && f.name === old.name && f.weight === old.weight && f.style === old.style && f.stretch === old.stretch);
  if (exact) return exact;
  const matching = styles.find((f) => old && f.weight === old.weight && f.style === old.style && f.stretch === old.stretch);
  if (matching) return matching;
  // A new family without that style starts at its nearest regular face.
  return [...styles].sort((a, b) =>
    Number(a.style !== "normal") - Number(b.style !== "normal") || Math.abs(a.weight - 400) - Math.abs(b.weight - 400) || Math.abs(a.stretch - 100) - Math.abs(b.stretch - 100))[0];
}
function renderFonts(s) {
  const current = fontChoices(s);
  for (const [key, id, label] of [["uiFont", "uiFontRow", "Interface font"], ["codeFont", "codeFontRow", "Code font"]]) {
    const row = $("#" + id);
    row.hidden = false;
    const chosen = current[key], family = fontList?.find((f) => f.name === chosen?.family);
    const missing = chosen && !magpieCore.desktopFonts.available(chosen);
    const note = row.querySelector(".font-note");
    note.textContent = fontListError ? t("Couldn't read installed fonts") : fontFlight ? t("Loading…")
      : missing ? t("Font unavailable; using system default") : fontList?.length === 0 ? t("No installed fonts found") : "";
    // a line only when something is wrong or still coming (1ooogle on X)
    note.hidden = !note.textContent;
    note.classList.toggle("err", fontListError || !!missing);
    const pill = row.querySelector(".font-family"), style = row.querySelector(".font-style");
    const paint = (button, text, name) => {
      button.replaceChildren(el("span", "", text), svg(CHEV, 11, 1.6));
      button.title = text;
      button.setAttribute("aria-label", t(label) + ": " + t(name));
    };
    paint(pill, chosen?.family || t("System default"), "Font family");
    paint(style, chosen?.name || t("System default"), "Font style");
    style.disabled = !family?.styles.length;
    row.querySelector(".font-preview").textContent = t("Aa 0123 · 中文");
    pill.onclick = async (e) => {
      e.stopPropagation();
      if (pill.classList.contains("open")) return closeProtoMenu();
      if (web) await magpieCore.webFonts?.ask();
      const options = [{ v: "", name: t("System default"), note: "", literalName: true },
        ...(fontList || []).map((f) => ({ v: "family:" + f.name, name: f.name, note: "", literalName: true })),
        { v: "refresh", name: t("Refresh fonts"), note: fontListError ? t("Couldn't read installed fonts") : "", literalName: true, always: true }];
      openProtoMenu(pill, options, chosen ? "family:" + chosen.family : "", (v) => {
        if (v === "refresh") { loadFonts(true); return; }
        if (!v) { chooseFont(key, null); return; }
        const next = fontList.find((f) => "family:" + f.name === v);
        if (next?.styles.length) chooseFont(key, closestFont(next.styles, chosen));
      }, label, "sess-menu font-menu", "right", false, "Search fonts…");
      if (web) magpieCore.webFonts?.typing(key);
    };
    style.onclick = (e) => {
      e.stopPropagation();
      if (style.classList.contains("open")) return closeProtoMenu();
      const styles = family?.styles || [];
      openProtoMenu(style, styles.map((f, i) => ({ v: String(i), name: f.name, note: "", literalName: true })),
        String(styles.findIndex((f) => magpieCore.desktopFonts.same(f, chosen))), (i) => chooseFont(key, styles[Number(i)]),
        "Font style", "sess-menu font-menu", "right");
    };
  }
}

// applyPrefs paints and speaks as the saved settings say, costs at the
// exchange rate given (rate, /api/state's fx) or the settings' own. A
// ?theme= or ?locale= in the URL wins, so a forced look stays forced.
function applyPrefs(s, rate) {
  s = s || {};
  if (!prefsBusy) magpieCore.desktopFonts?.apply(s);
  const root = document.documentElement;
  if (!params.get("theme")) {
    const want = !s.theme || s.theme === "system" ? undefined : s.theme;
    if (root.dataset.theme !== want) {
      if (applyPrefs.ready) { // not on the first paint
        root.classList.add("theming");
        clearTimeout(applyPrefs.t);
        applyPrefs.t = setTimeout(() => root.classList.remove("theming"), 450);
      }
      if (want) root.dataset.theme = want; else delete root.dataset.theme;
      if (applyPrefs.ready) { tintPanel(450); tintTitleBar(460); }
    }
  }
  if (!!s.reduceMotion !== (root.dataset.motion === "reduce")) magpieCore.holdStill(!!s.reduceMotion);
  if (!!s.noBird !== birdOff()) {
    if (s.noBird) root.dataset.bird = "off"; else delete root.dataset.bird;
    skelWatch();
  }
  if (!!s.colorblind !== !!root.dataset.colorblind) {
    if (s.colorblind) root.dataset.colorblind = "1";
    else delete root.dataset.colorblind;
    // a curve drawn already keeps its lines (CSS dashes them), but its
    // tooltip says which mode it was drawn in
    for (const b of document.querySelectorAll(".quota-curve:not(.balance-curve)")) b.title = quotaCurveTitle();
  }
  // an accent or picture of the user's own (appearance.go), when not the one drawn
  const look = (s.accent || "") + "," + (s.wallpaper || "");
  if (look !== (applyPrefs.look ??= window.bootPrefs?.look ?? ",")) applyPrefs.look = look, loadAsset("appearance.js").then(() => magpieCore.lookPaint(), () => {});
  applyPrefs.ready = true;
  // a browser tab's title names this magpie (Settings' Name, else
  // MAGPIE_NAME; starballl on X), as boot.js did for the first paint; the
  // app's windows keep theirs
  const named = s.name || s.nameEnv;
  if (web) document.title = named ? named + " · magpie" : "magpie";
  // accounts hidden while personal data is masked, until chosen otherwise
  window.hideAccounts?.follow(!!s.redactPersonal);
  // this browser's choice from before it was a setting, carried over once
  let kept = null;
  try { kept = localStorage.getItem("magpie.quotaLeft"); localStorage.removeItem("magpie.quotaLeft"); } catch {}
  if (kept === "1" && !s.quotaLeft) { s.quotaLeft = true; setQuotaLeft(true); }
  if (quotaLeft !== !!s.quotaLeft) {
    quotaLeft = !!s.quotaLeft;
    if (applyPrefs.painted) renderQuotas();
  }
  // the rate comes in /api/settings' answer (s.fx) or, from /api/state,
  // beside the settings rather than in them (rate): a cost drawn at start,
  // before Settings is ever opened, needs it from there (#212: cny still
  // picked after a restart, yet every cost back in $, the rate being 0).
  // A rate of 0 is state's for usd, which never looks one up: kept out.
  const got = rate?.rate > 0 ? rate : s.fx?.rate > 0 ? s.fx : null;
  const moved = !!got && got.rate !== fx.rate;
  if (got) fx = got;
  const nextCurrency = s.currency || "usd";
  let costs = currency !== nextCurrency || (moved && nextCurrency === "cny");
  currency = nextCurrency;
  if (chineseUnits !== !!s.chineseUnits) {
    chineseUnits = !!s.chineseUnits;
    costs = true;
  }
  // the panel's Usage tab too, whenever drawn: its read can beat the state (dLdgKyRd)
  if (costs) {
    if (applyPrefs.painted) magpie.call("usage", "costs");
    if (mode === "panel" && panelTab === "stats" && panelUse) renderPanelUse();
  }
  applyPrefs.painted = true;
  if (!prefsBusy && (s.textSize || 100) !== textSize) { textSize = s.textSize || 100; newTextSize(); applyZoom(textSize); }
  const was = locale;
  setLocale(s.lang);
  if (was !== locale && mode === "window") queueMicrotask(() => { if (!sideNav()) slide($("#nav"), "nav"); navSubs(); renderSideGw(); renderSideToggle(); });
  return was !== locale;
}

// Omarchy's bar: magpie's icon there as a widget of its own (Settings → Bar
// icon), offered only in the app on Omarchy
let barIcon = null;
function renderBarIcon() {
  $("#barIconRow").hidden = !barIcon?.available || gatewayMode; // the desktop's, not a gateway's
  if ($("#barIconRow").hidden) return;
  $("#barIconSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], barIcon.on ? "on" : "off", (v) =>
    api("omarchy/widget", { on: v === "on" }).then((b) => { barIcon = b; renderBarIcon(); })
      .catch((e) => { statusTErr(e); renderBarIcon(); })));
}

// renderLoginAllow: Open at login switched off in System Settings, its
// launch agent still there (#2120, Anoninz). On stays picked, as the record
// is, and writing it again doesn't undo the user's switch, so the row says
// it won't open and opens Login Items, where it is allowed again. Coming
// back to the window reads the settings again (load), so the line goes once
// it is allowed there.
const loginItemsURL = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension";
function renderLoginAllow(s) {
  const who = $("#loginRow .who");
  let sub = who.querySelector(".login-allow");
  if (!s.loginAllow) { sub?.remove(); return; }
  if (!sub) {
    sub = document.createElement("div");
    sub.className = "sub wraps login-allow";
    who.append(sub);
  }
  // the row is hidden on a page served to another computer (web), which
  // has no System Settings to open
  const open = document.createElement("button");
  open.type = "button";
  open.className = "login-allow-open";
  open.textContent = t("Open Login Items");
  open.onclick = () => api("open", { url: loginItemsURL }).catch(statusTErr);
  sub.replaceChildren(t("Switched off in System Settings’ Login Items, so magpie won’t open at login"), " ", open);
}

// setGatewayPaused pauses the gateway or resumes it, from Settings or the
// Gateway page, and says which agent stood in the way; the pages are read
// again either way, the agents' rows with them
async function setGatewayPaused(on) {
  let out;
  try { out = await api("gateway/pause", { on }); } catch (e) { out = { error: e.message }; }
  if (out?.fix) status(gatewayFixSays(out.fix), "err");
  else if (out?.error) status(on && out.agent ? t("{agent} couldn't be disconnected: {error}", { agent: out.agent, error: out.error }) : out.error, "err");
  await Promise.allSettled([loadSettings(), loadProviders(), load(true)]);
}
async function loadSettings() {
  const since = prefsWrites;
  if (fontList === null && !fontListError) loadFonts();
  if (window.bootPrefs?.omarchy && !barIcon) api("omarchy/widget").then((b) => { barIcon = b; renderBarIcon(); }).catch(() => {});
  const s = await api("settings");
  if (!prefsSettled(since) && prefs) return; // the save draws the page when it's in
  // the state's copy too, which the other pages draw from (#1433)
  prefs = state.settings = s;
  applyFeatures(s.builtins);
  // the WebDAV setup can have been changed from outside the window (magpie
  // webdav at the terminal): the page's copy of it is dropped, so the page
  // is drawn from a fresh read. Coming back to the window is safe with a
  // form open: load() keeps off this path while one is, so it is never
  // rebuilt under whoever is typing in it
  syncView = null;
  // gateway mode turned in another tab, or the agents here come and gone
  if (web && !!s.gatewayOn !== gatewayMode) setGatewayMode(!!s.gatewayOn);
  $("#setUnread")?.remove(); // settingsunread.js's line, once read
  renderSettings();
}
// Settings never read (a magpie just restarted still starting, or the read
// failed) left every page of them blank, with only the footer saying why
// (WaiooT on X): settingsunread.js says so in the page and reads them again
function settingsUnread(e) { statusErr(e); if (!prefs && view === "settings") loadAsset("settingsunread.js").then((m) => m.unread(e)); }

// Writes of the settings, counted as they start and end: a read of them
// (the state, the settings) that one overlapped is from before it, and is
// not to undo it (a theme picked while the window's state was being read
// went back to the old one when the read came in, the picker showing the
// new).
let prefsWrites = 0, prefsBusy = 0;
// prefWrite: a Settings write of its own, the page drawn again either way
function prefWrite(p) { return writingPrefs(p).then((ns) => { prefs = ns; renderSettings(); }).catch(settingsErr); }
async function writingPrefs(p) {
  prefsWrites++;
  prefsBusy++;
  try { return await p; } finally { prefsBusy--; prefsWrites++; }
}
const prefsSettled = (since) => !prefsBusy && since === prefsWrites;

const GITHUB_SVG = '<svg viewBox="0 0 24 24" width="13" height="13" fill="currentColor" aria-hidden="true"><path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12"/></svg>';

// PROV_PREFS: a subscription's warm-up, check-in and resets, lists kept
// in #provPrefRows, shown in its provider's editor (the owner, 11-07)
const PROV_PREFS = {
  codex: ["codexResetList", "codexWarmList"],
};
// each list's label in the editor's Advanced, the plugins' check-ins
// under Check in
const PROV_PREF_LABEL = { codexResetList: "Resets", codexWarmList: "Warm up" };
let provPrefListEls = null, provPrefMount = null;
// homeProvPrefRows: an editor's lists back in the page
function homeProvPrefRows() {
  const box = $("#provPrefRows"), plugins = $("#pluginCheckinList");
  provPrefListEls ||= [...box.children];
  for (const l of provPrefListEls) if (l.parentElement !== box) box.append(l);
  for (const g of provPrefMount?.own || []) if (g.classList.contains("ci-plugin") && g.parentElement !== plugins) plugins.append(g);
}
function provPrefsOf(agent) {
  const lists = (PROV_PREFS[agent] || []).map((id) => $("#" + id));
  const g = [...$("#pluginCheckinList").children].find((x) => x.dataset.provider === agent);
  return g ? [...lists, g] : lists;
}
const provPrefKey = (x) => x.classList.contains("ci-plugin") ? "ci-plugin" : x.id;
// mountProvPrefs: the agent's lists into an editor's fields, each beside
// its label, again after a draw; a field with nothing shown goes
function mountProvPrefs(slots, agent) {
  homeProvPrefRows();
  const own = provPrefsOf(agent);
  provPrefMount = { slots, agent, own };
  for (const slot of slots) {
    const mine = own.filter((x) => provPrefKey(x) === slot.dataset.list);
    slot.replaceChildren(...mine);
    const off = !mine.some((x) => !x.hidden);
    slot.hidden = off;
    for (const n of slot.fieldRow) n.hidden = off;
  }
  // a label shown widens the labels' column, which the folds' sizes don't say
  document.querySelectorAll(".editor details.more").forEach(edAlignAt);
}
function remountProvPrefs() {
  const m = provPrefMount;
  if (m?.slots[0].isConnected) return mountProvPrefs(m.slots, m.agent);
  homeProvPrefRows();
  provPrefMount = null;
}
// provPrefsOn: the agent's warm-up or daily check-in is on
const provPrefsOn = (a, s = prefs) => !!(a == "codex" ? s.codexWarmup || warmTimes(s.codexWarmAts, s.codexWarmAt).length
  : s.checkinPlugins?.find((p) => p.id == a)?.on);
// provPrefsField: a subscription's warm-up, check-in and resets as the
// editor's own fields, under Advanced (the owner, 11-09: a block of cards
// under Routing took most of the editor)
function provPrefsField(agent, opened) {
  // a gateway keeps them: they run on its own accounts (#1065)
  if (!PROV_PREFS[agent] && !(prefs?.checkinPlugins || []).some((x) => x.id === agent) && prefs) return [];
  const keys = [...(PROV_PREFS[agent] || []), "ci-plugin"];
  const slots = keys.map((k) => {
    const slot = el("div", "prov-prefs");
    slot.dataset.list = k;
    slot.fieldRow = field(t(PROV_PREF_LABEL[k] || "Check in"), slot);
    for (const n of slot.fieldRow) n.hidden = true;
    slot.hidden = true;
    return slot;
  });
  if (prefs) mountProvPrefs(slots, agent), opened?.();
  else loadSettings().then(() => slots[0].isConnected && (mountProvPrefs(slots, agent), opened?.()), () => {});
  return slots.flatMap((x) => x.fieldRow);
}
// a provider's settings found by Settings' search, drawn by provlinks.js
// once a search wants them
let provLinksDrawn = false;
function renderProvPrefLinks() {
  provLinksDrawn = false;
  if (setQuery) provLinksDraw();
}
function provLinksDraw() {
  provLinksDrawn = true;
  loadAsset("provlinks.js").then(() => { magpieCore.provPrefLinksDraw(); if (setQuery) findSettings(); }, () => { provLinksDrawn = false; });
}

// A tab list's keys: the arrows, Home and End move along its shown tabs,
// and the tab reached is clicked, so the page is held as for a click
function tabKeys(tabs, sel) {
  tabs.onkeydown = (e) => {
    const shown = [...tabs.querySelectorAll(sel + ":not([hidden])")];
    const i = shown.indexOf(document.activeElement);
    if (i < 0) return;
    const j = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: shown.length - 1 }[e.key];
    if (j === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    const b = shown[(j + shown.length) % shown.length];
    b.focus(NO_SCROLL);
    b.click();
  };
}

// Settings: a tab per part (#471), kept in the address (?tab=privacy) and
// remembered; a part with no row here has none. A click leaves the page
// where it is; picked in the sidebar, a part opens at its top (navSubs).
const SET_TABS = ["general", "usage", "network", "models", "privacy", "otel", "sync", "plugins", "about"];
let setTab = "general";
try { const k = localStorage.getItem("magpie.settingsTab"); if (SET_TABS.includes(k)) setTab = k; } catch {}
let setShown = setTab; // the part shown: the one picked, or the first there
let setQuery = ""; // the words in Settings' search, lower case: none, the tabs
// A part has a tab while a row of it shows: one not hidden itself nor within
// it. A part not drawn yet, with no rows at all, keeps its tab.
const partShows = (page) => {
  const rows = [...page.querySelectorAll(".row")];
  return !rows.length || rows.some((r) => {
    for (let n = r; n && n !== page; n = n.parentElement) if (n.hidden) return false;
    return !featureHides(r);
  });
};
function setSetTab(tab, remember) {
  if (remember) {
    setTab = tab;
    try { localStorage.setItem("magpie.settingsTab", tab); } catch {}
  }
  // Plugins is there while a plugin's panel is (magpie.panels' settings)
  for (const id of SET_TABS) $("#setTab-" + id).hidden = featureHides($("#setTab-" + id)) || !partShows($("#setPage-" + id))
    || (id === "plugins" && !$("#setPage-plugins .plugin-panel"));
  if (!SET_TABS.includes(tab) || $("#setTab-" + tab).hidden) tab = SET_TABS.find((id) => !$("#setTab-" + id).hidden) || "general";
  for (const id of SET_TABS) {
    const b = $("#setTab-" + id), on = id === tab;
    b.classList.toggle("on", on);
    b.setAttribute("aria-selected", String(on));
    b.tabIndex = on ? 0 : -1;
    $("#setPage-" + id).hidden = !on;
  }
  setShown = tab;
  // each agent's row is read only where it is shown
  if (view === "settings" && tab === "privacy" && !setQuery) loadSessionReads();
  $("#setTabs").setAttribute("aria-label", t("Settings"));
  $("#setQ").setAttribute("aria-label", t("Find a setting"));
  if (view === "settings") syncURL();
  if (setQuery) findSettings();
}
{
  const tabs = $("#setTabs");
  tabs.onclick = (e) => {
    const b = e.target.closest("button[data-set]");
    if (b) setSetTab(b.dataset.set, true);
  };
  tabKeys(tabs, "button[data-set]");
  // held tabs (#2396): a hairline once scrolled under
  const sv = $("#view-settings"), head = sv.querySelector(":scope > .set-head");
  sv.addEventListener("scroll", () => head.classList.toggle("stuck", sv.scrollTop > 0), { passive: true });
  loadAsset("settingshints.js").catch(() => {});
  // opened on a part (a reload, a link): that part, and remembered
  if (mode === "window" && params.get("view") === "settings" && SET_TABS.includes(params.get("tab"))) {
    setTab = params.get("tab");
    try { localStorage.setItem("magpie.settingsTab", setTab); } catch {}
  }
  setSetTab(setTab);
}

// Settings' search, and what it finds on the other pages: finder.js,
// loaded the first time a search runs or the box is focused
function findSettings() {
  if (magpieCore.setFind) magpieCore.setFind();
  else loadAsset("finder.js").then(() => setQuery && magpieCore.setFind(), () => {});
}
function searchSettings(q) {
  setQuery = q.trim().toLowerCase();
  if (setQuery) return findSettings();
  const v = $("#view-settings");
  v.classList.remove("set-searching");
  for (const n of v.querySelectorAll(".set-miss")) n.classList.remove("set-miss");
  magpieCore.setFolds?.(v, 1);
  $("#setNone").hidden = true;
  magpieCore.setFeatsFind?.([]);
  magpieCore.findElse?.([]);
  setSetTab(setTab);
}
{
  const q = $("#setQ");
  q.oninput = () => searchSettings(q.value);
  q.onfocus = () => loadAsset("finder.js").catch(() => {});
  q.onkeydown = (e) => {
    if (e.key === "Escape" && q.value) {
      e.preventDefault();
      e.stopPropagation();
      q.value = "";
      searchSettings("");
    }
  };
  let again = 0;
  new MutationObserver(() => {
    if (!setQuery || again) return;
    again = requestAnimationFrame(() => { again = 0; if (setQuery) findSettings(); });
  }).observe($("#view-settings"), { childList: true, subtree: true });
}

// Settings' Command line (PAMI on Discord): whether `magpie` in a terminal
// opened now runs this app, in each shell, and a button that puts it there
// — a link in a folder already on PATH, on Windows the app's folder first
let cliView = null, cliAt = 0, cliAsk = null;
const exeName = (p) => String(p || "").split(/[\\/]/).pop();
function renderCLI(r) {
  r.classList.add("cli-row");
  const sub = r.querySelector(".sub");
  const shells = el("div", "cli-shells");
  const note = el("div", "cli-note");
  r.querySelector(".who").append(shells, note);
  const add = el("button", "text cli-add", t("Add to PATH"));
  add.hidden = true;
  r.querySelector(".val").append(add);
  const go = async (body, btn) => {
    btn.disabled = true;
    try {
      cliView = await api("cli", body);
      cliAt = Date.now();
      paint(cliView);
      status(cliView.windows && cliView.shim ? t("Added: magpie.cmd beside {name} runs it as magpie; open a new PowerShell or Command Prompt window to run magpie", { name: exeName(cliView.exe) })
        : cliView.windows ? t("Added: open a new PowerShell or Command Prompt window to run magpie") : t("Added: open a new terminal window to run magpie"), "ok");
    } catch (e) { statusTErr(e); } finally { btn.disabled = false; }
  };
  const paint = (v) => {
    sub.textContent = v.stuck === "translocated" ? t("macOS runs magpie from a temporary copy until it is moved to Applications: move it there first")
      : v.stuck === "read-only" ? t("magpie runs from its disk image: copy it to Applications first")
      : v.ours ? t("In a new terminal, magpie runs this app: {path}", { path: v.command }) + (/\.(cmd|com)$/i.test(v.command || "") ? " (" + t("which runs {name}", { name: exeName(v.exe) }) + ")" : "")
      : v.command ? t("In a new terminal, magpie runs another copy: {path}", { path: v.command }) + (v.version ? " (" + v.version + ")" : "")
      : t("A new terminal can't find the magpie command");
    add.hidden = v.ours || !v.dir || !!v.stuck;
    add.textContent = v.command ? t("Use this app") : t("Add to PATH");
    // an app not named magpie.exe (the site's magpie-windows-amd64.exe,
    // #942) is given a magpie.cmd beside it that runs it
    add.title = v.windows && v.shim ? t("Puts {dir} first in your user PATH and writes magpie.cmd there, which runs {name}", { dir: v.dir || "", name: exeName(v.exe) })
      : v.windows ? t("Puts {dir} first in your user PATH", { dir: v.dir || "" }) : t("Links magpie in {dir}", { dir: v.dir || "" });
    shells.replaceChildren(...(v.shells || []).map((s) => {
      const line = el("div", "cli-shell" + (s.ours ? " on" : ""));
      line.dataset.shell = s.name;
      line.append(el("span", "cli-dot"), el("span", "cli-sh", s.name + (s.default ? " · " + t("default") : "")),
        el("span", "cli-state", !s.known ? t("its PATH couldn't be read") : s.ours ? t("runs this app")
          : s.command ? t("runs {path}", { path: s.command }) : t("not found")));
      // Add to PATH reaches a shell whose PATH has its folder; one that
      // hasn't gets its own profile's button
      if (!s.ours && s.profile && !v.stuck && !(s.hasDir && !add.hidden)) {
        const b = el("button", "text", t("Add to {file}", { file: s.profile }));
        b.title = t("Adds ~/.local/bin to {file}'s PATH and links magpie there", { file: s.profile });
        b.onclick = () => go({ shell: s.name }, b);
        line.append(b);
      }
      return line;
    }));
    note.textContent = v.windows ? t("PowerShell and cmd take up a change in new windows; restart Windows Terminal if it is open")
      : t("A change reaches terminals opened after it");
  };
  add.onclick = () => go({}, add);
  if (cliView) paint(cliView);
  if (!cliAsk && (!cliView || Date.now() - cliAt > 30000)) {
    cliAsk = api("cli").then((v) => { cliView = v; cliAt = Date.now(); return v; }).finally(() => { cliAsk = null; });
  }
  cliAsk?.then((v) => { if (r.isConnected) paint(v); }, () => { if (!cliView) sub.textContent = t("Couldn't tell"); });
}

// Settings' Download source (#893): a GitHub mirror before github.com, as
// `magpie update mirror` writes; the feed and SHA-256 stay usemagpie.ai's
let mirrorEditing = false, mirrorDraft = "", mirrorErr = "";
function renderSettings() {
  const s = prefs;
  const keep = prefsKeep(s);
  prefsBase = keep;
  renderFonts(s);
  $("#themeSegs").replaceChildren(segs(THEMES.map(([id, name]) => [id, t(name)]), s.theme, (theme) => savePrefs({ ...keep, theme })));
  magpieCore.drawLook ? magpieCore.drawLook(s, keep) : loadAsset("appearance.js").then(() => magpieCore.drawLook(s, keep), () => {});
  renderLangPick(s, keep);
  renderGatewayMode(s);
  // Network and sharing's Advanced: what this magpie is called
  magpieCore.instanceName ? magpieCore.instanceName(s, keep) : loadAsset("instancename.js").then(() => magpieCore.instanceName(s, keep), () => {});
  magpieCore.renderNavPages ? magpieCore.renderNavPages() : loadAsset("navpages.js").then(() => magpieCore.renderNavPages(), () => {});
  // a browser tab has its own zoom, and magpie leaves it to it
  $("#textSizeRow").hidden = web;
  // the keys that do it too, in the choices' tooltip
  $("#textSizeSegs").title = t("Everything in magpie's windows, larger; {keys} too", { keys: textSizeKeys() });
  $("#textSizeSegs").replaceChildren(segs(TEXT_SIZES.map((n) => [n, n + "%"]), s.textSize || 100, (n) => setTextSize(n)));
  $("#traySegs").replaceChildren(segs(TRAYS.map(([id, name]) => [id, t(name)]), s.tray || "panel", (tray) => savePrefs({ ...keep, tray })));
  renderPanelKey(s);
  // the Dock is the Mac's; the tray and the login item the app's
  $("#dockRow").hidden = !document.body.classList.contains("mac");
  $("#traySegs").parentElement.hidden = $("#loginSegs").parentElement.hidden = web;
  $("#dockSegs").replaceChildren(segs([["off", t("Hide")], ["window", t("With window")], ["on", t("Show")]],
    dockChoice(s), (v) => savePrefs({ ...keep, dock: v === "on", dockWindow: v === "window", dockNever: v === "off" })));
  // a closed window's webview let go (#580): the app's windows alone
  $("#lightweightRow").hidden = web;
  $("#lightweightSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.lightweight === true ? "on" : "off",
    (v) => savePrefs({ ...keep, lightweight: v === "on" })));
  // the display kept on too (#975)
  $("#keepAwakeSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")], ["display", t("Screen on too")]],
    !s.keepAwake ? "off" : s.keepAwakeDisplay ? "display" : "on",
    (v) => savePrefs({ ...keep, keepAwake: v !== "off", keepAwakeDisplay: v === "display" })));
  // its line says what it does; data-en keeps it on a language change
  const awakeSub = $("#keepAwakeRow .sub");
  awakeSub.dataset.en = s.keepAwake && s.keepAwakeDisplay
    ? "Keeps this computer and its screen awake while magpie runs tasks"
    : "Keeps this computer awake while magpie runs tasks";
  awakeSub.textContent = t(awakeSub.dataset.en);
  // the gateway paused (me2seeks on X): agents disconnected and nothing
  // listening, without quitting magpie (gatewaypause.go)
  $("#gatewayPauseSegs").replaceChildren(segs([["on", t("On")], ["paused", t("Paused")]], s.gatewayPaused ? "paused" : "on",
    (v) => setGatewayPaused(v === "paused")));
  // quitask.js's question
  $("#quitAskSegs").replaceChildren(segsOO(!s.quitNoAsk, (v) => savePrefs({ ...keep, quitNoAsk: !v })));
  // agents put back as they were at a quit, connected again at the start
  $("#restoreQuitSegs").replaceChildren(segsOO(s.restoreOnQuit, (v) => savePrefs({ ...keep, restoreOnQuit: v })));
  renderSessionTerminal(s, keep);
  renderBarIcon();
  // what it does in its tooltip (#2120), and where the Mac lists it
  $("#loginRow .who").title = t(document.body.classList.contains("mac")
    ? "Opens in the menu bar with no window. System Settings › General › Login Items lists it under App Background Activity, not Open at Login"
    : "Opens in the tray with no window");
  // the system's record, set on its own, not with the other choices
  $("#loginSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.login ? "on" : "off", (v) =>
    prefWrite(api("settings/login", { on: v === "on" }))));
  renderLoginAllow(s);
  homeProvPrefRows();
  // A ChatGPT account's next window started as soon as the last resets
  $("#warmSegs").replaceChildren(segs([["off", t("Off")], ["week", t("Weekly")], ["all", t("Weekly and 5-hour")]],
    s.codexWarmup || "off", (v) => savePrefs({ ...keep, codexWarmup: v === "off" ? "" : v })));
  $("#warmSub").textContent = t("One tiny request starts the next window at once")
    + (s.codexWarmed ? " · " + t("last started {when}", { when: syncWhen(s.codexWarmed) }) : "");
  // and the 5-hour windows started at times of day, so they line up with it
  renderWarmAt($("#warmAtSegs"), $("#warmAtSub"), warmTimes(s.codexWarmAts, s.codexWarmAt), s.codexWarmup, "",
    (v) => savePrefs({ ...keep, codexWarmAts: v, codexWarmAt: v[0] || "" }));
  renderAutoResetOwn(s); // and each account's own warm-up time
  renderWarmNow("codex", s.codexUsers, "#warmNowRow");
  // plugins that check in themselves, a group each
  renderPluginCheckins(s);
  renderTrayUsage(s, keep);
  renderProxy(s, keep);
  magpieCore.renderSavedProxies ? magpieCore.renderSavedProxies(s) : loadAsset("proxies.js").then(() => magpieCore.renderSavedProxies(s), () => {});
  renderGitHubToken(s);
  renderImages(s, keep);
  renderSearch(s, keep);
  magpieCore.pipeCheckFill ? magpieCore.pipeCheckFill() : loadAsset("pipecheck.js").then(() => magpieCore.pipeCheckFill(), () => {});
  renderReplies(s, keep);
  renderDisabledModels(s);
  renderRedact(s, keep);
  renderDiscovery(s, keep);
  renderSessionReads(s);
  renderOTel(s, keep);
  renderPort(s);
  renderBareIds(s);
  renderLAN(s);
  renderAllow(s);
  renderMTLS(s);
  renderHTTPS(s);
  renderCORS(s);
  renderSync();

  const about = $("#about");
  about.replaceChildren();
  const row = (name, sub, value, ...tools) => {
    const r = el("div", "row pref");
    const who = el("div", "who");
    who.append(el("div", "name", name));
    if (sub) who.append(el("div", "sub", sub));
    const val = el("div", "val");
    if (value) val.append(el("code", "", value));
    val.append(...tools);
    r.append(who, val);
    about.append(r);
    return r;
  };
  renderUpdate(row(t("Version"), "", s.version));
  // what changed in this version, and in one waiting; a build from source
  // has no notes
  if (/^v?\d+\.\d+\.\d+$/.test(s.version || "")) {
    const notes = el("button", "text", t("Open"));
    notes.onclick = () => openWhatsNew(notes);
    row(t("What's new"), t("The release notes since the last update"), "", notes).classList.add("whatsnew-row");
  }
  // the header's Update pill, kept away for good or for one version; the
  // version row above still says what is out and offers it
  const pill = row(t("Update button"), t("Shows in the header when a newer magpie is out"),
    "", segs([["off", t("Off")], ["on", t("On")]], s.noUpdatePill ? "off" : "on", (v) => savePrefs({ ...keep, noUpdatePill: v === "off" }).then(renderUpdateBadge)));
  pill.classList.add("update-pill-row");
  // hidden by its × for 3 days, across the releases out meanwhile (u.quiet)
  if (!s.noUpdatePill) {
    api(updatePath("update")).then((u) => {
      if (!pill.isConnected || !u?.quiet) return;
      pill.querySelector(".sub").textContent = t("Hidden for 3 days");
      const back = el("button", "text", t("Show again"));
      back.onclick = () => skipUpdate("");
      pill.querySelector(".val").prepend(back);
    }, () => {});
  }
  // whether magpie asks for a newer version by itself, and how often;
  // off, only the version row's Check asks (#472)
  row(t("Automatic updates"), t("Checks for a newer magpie by itself"),
    "", segsOO(!s.noAutoUpdate, (v) => savePrefs({ ...keep, noAutoUpdate: !v }))).classList.add("update-auto-row");
  // kept in place while off, dimmed, its height the same (a row or a line
  // taken away would shorten the page under the click), for when they are
  // turned on again
  row(t("Update check interval"), s.noAutoUpdate ? t("While automatic updates are on") : t("How often magpie looks for a newer version"), "",
    segs(UPDATE_EVERY.map((m) => [m, m < 60 ? t("{n} min", { n: m }) : t("{n} h", { n: m / 60 })]), s.updateEvery || 360,
      (updateEvery) => savePrefs({ ...keep, updateEvery }))).classList.add("update-every-row", ...(s.noAutoUpdate ? ["off"] : []));
  // which versions an update offers (ssharpcc on X): every one as it comes
  // out; Daily, one a day that passed its tests (fishmagic80 on X); or
  // Stable, one a week; urgent ones at once on both, chosen by the update
  // feed. It holds for the version row's Check too, so it stays lit with
  // automatic updates off.
  const uc = ["stable", "daily"].includes(s.updateChannel) ? s.updateChannel : "every";
  row(t("Update channel"), t(uc === "stable" ? "One version a week, out for three days first, and urgent fixes at once. What's new lists every change since yours"
    : uc === "daily" ? "One version a day, the newest that passed its tests, and urgent fixes at once. What's new lists every change since yours" : "Every version as soon as it is out"), "",
    segs([["every", t("Every version")], ["daily", t("Daily")], ["stable", t("Stable")]], uc,
      (v) => savePrefs({ ...keep, updateChannel: v === "every" ? "" : v }))).classList.add("update-channel-row");
  // whether a newer version found is downloaded at once, or only said to
  // be out and downloaded on a click (#2296): a metered network or a
  // proxy billed by traffic. It holds for the version row's Check too.
  row(t("Download updates automatically"), s.noAutoDownload
    ? t("Off: a newer version is only shown, with its size; it downloads when you click Download update. For metered networks and proxies billed by traffic")
    : t("Downloads a newer version as soon as it is found. Turn off on a metered network or a proxy billed by traffic"), "",
    segsOO(!s.noAutoDownload, (v) => savePrefs({ ...keep, noAutoDownload: !v }))).classList.add("update-download-row");
  row(t("Restart automatically"), s.noAutoUpdate ? t("While automatic updates are on") : t("Once an update is downloaded, restarts into it without cutting off an agent's request"), "",
    segsOO(s.autoRestart, (v) => savePrefs({ ...keep, autoRestart: v }))).classList.add("update-restart-row", ...(s.noAutoUpdate ? ["off"] : []));
  const mr = row(t("Download source"), "", "");
  // beside Download source, both where an update comes from (WeltAn_X on X)
  const src = el("button", "sess-pick pref-pick");
  Object.assign(src, { type: "button", id: "updateSourcePick" });
  menuOpener(src);
  row(t("Update source"), "", "", src).id = "updateSourceRow";
  loadAsset("updatesource.js").then(() => src.isConnected && (magpieCore.renderUpdateMirror(mr, s), magpieCore.updateSourcePick(s, keep)), statusErr);
  const open = el("button", "text", t("Open"));
  open.onclick = () => api("settings/reveal", {}).catch(statusErr);
  // portable (a data folder beside magpie, #508): everything is in there
  row(t("Config folder"), s.portable ? t("Portable: everything magpie keeps, in the data folder beside it") : t("providers, profiles and these settings"), s.dir, copyBtn(s.dir, t("Path")), open);
  // app.log (applog); magpie web writes none
  if (s.log) {
    const o = el("button", "text", t("Open"));
    o.onclick = () => api("settings/log/reveal", {}).catch(statusErr);
    row(t("Log"), t("What magpie has logged, to send with a bug report"), s.log, copyBtn(s.log, t("Path")), o).id = "logRow";
  }
  renderCLI(row(t("Command line"), t("Checking your shells…"), ""));
  // served to other machines (magpie web), the one they reach (noahhrreion)
  const gw = web && s.publicURL || s.gateway;
  row(t("Gateway URL"), t("the address every agent is pointed at"), gw, copyBtn(gw, t("Gateway URL")));
  // Claude Code elsewhere (Docker): the host runs this curl
  if (web) {
    const cmd = "curl -fsS -m 1 -H 'Authorization: Bearer <gateway key>' --data-binary @- " + gw + "/v1/magpie/statusline || true";
    row(t("Status line on another computer"), t("statusLine's command in Claude Code's settings.json there; a read-only gateway key is enough"), cmd, copyBtn(cmd, t("Command"))).id = "statuslineRemoteRow";
  }
  // MAGPIE_PUBLIC_URL (#1551), named as the Gateway page names it
  if (s.publicURL && gw !== s.publicURL) {
    const who = self.pubWho?.(s) || t("Public address");
    row(who, t("MAGPIE_PUBLIC_URL: where other computers reach the gateway, with a gateway key"), s.publicURL, copyBtn(s.publicURL, who)).id = "publicURLRow";
  }
  const site = el("button", "text", t("Open"));
  site.onclick = () => api("open", { url: "https://github.com/lovephilo/mini-magpie" }).catch(() => {});
  row(t("Website"), t("downloads, docs and what's new"), "github.com/lovephilo/mini-magpie", site);
  const lic = el("button", "text", t("View"));
  lic.onclick = showNotices;
  row(t("Open-source licenses"), t("the notices of the code and data magpie is built with"), "", lic);
  // issues and the code are on GitHub
  const repo = el("button", "github");
  repo.innerHTML = GITHUB_SVG;
  repo.append(el("span", "", "GitHub"));
  repo.title = "github.com/lovephilo/mini-magpie";
  repo.onclick = () => api("open", { url: "https://github.com/lovephilo/mini-magpie" }).catch(() => {});
  row(t("Community"), t("questions, ideas and feedback, on Discord or GitHub"), "", repo);
  // the facts that help a fix, copied (never put in the link), then the
  // feedback post on X, to reply to there (River_WLan on X)
  const report = el("button", "text", t("Open"));
  report.onclick = async () => {
    const f = await fetch("/api/feedback?surface=" + (web ? "browser" : "app")).then((r) => r.ok ? r.json() : null).catch(() => null);
    if (!f) return status(t("Couldn't read the details to copy"), "err");
    await copy(f.text, "", report, t("Details copied. Paste them in your reply"));
    api("open", { url: f.url }).catch(statusErr);
  };
  row(t("Report a problem"), "", "", report);
  // magpie uninstall, from the app (Jevik_AI on X deleted magpie's folders
  // by hand and Codex kept pointing at a gateway that was gone). Never in a
  // browser: magpie web would be taken off the computer serving the page.
  if (!web) {
    const go = el("button", "text danger", t("Uninstall…"));
    go.onclick = () => uninstallMagpie(go);
    row(t("Uninstall magpie"), t("Disconnects every agent, putting back what each had, then removes magpie's service and files"), "", go).id = "uninstallRow";
    if (mode === "window" && params.has("uninstall")) params.delete("uninstall"), uninstallMagpie(go);
  }
  // gateway mode leaves out what is written into this computer's agents'
  // files, and the alerts its desktop would show
  for (const r of [$("#plainNamesSegs").parentElement, $("#alertHead"), $("#alertList")]) r.hidden = gatewayMode;
  // the parts' tabs, one gone whose rows are all hidden here
  setSetTab(setTab);
}

function renderGatewayMode(s) {
  $("#gatewayModeRow").hidden = !web;
  if (!web) return;
  $("#gatewayModeSegs").replaceChildren(segs([["auto", t("Automatic")], ["on", t("On")], ["off", t("Off")]], s.gatewayMode || "auto", (v) =>
    writingPrefs(api("settings/gateway-mode", { mode: v === "auto" ? "" : v })).then((ns) => {
      prefs = ns;
      setGatewayMode(!!ns.gatewayOn);
      renderSettings();
    }).catch(settingsErr)));
  const now = s.gatewayMode ? "" : {
    flag: t("Now on: magpie web was started with --gateway"),
    "no-agents": t("Now on: no agents on this computer"),
  }[s.gatewayWhy] || t("Now off: agents found on this computer");
  $("#gatewayModeSub").textContent = [t("Only what a gateway for other computers needs: no Agents page, nor this computer's agents' settings or sessions"), now].filter(Boolean).join(" · ");
}

// renderLangPick: Settings' language, one menu button showing the language
// picked (1ooogle on X), the app's own menu rather than six segments.
function renderLangPick(s, keep) {
  const b = $("#langPick");
  const chosen = LOCALES.some(([id]) => id === s.lang) ? s.lang : "system";
  const name = (id) => { const n = LOCALES.find((l) => l[0] === id)[1]; return id === "system" ? t(n) : n; };
  b.dataset.value = chosen;
  b.setAttribute("aria-label", t("Language"));
  b.replaceChildren(el("span", "", name(chosen)), svg(CHEV, 11, 1.6));
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, LOCALES.map(([id]) => ({ v: id, name: name(id), note: "", literalName: true })), chosen, (v) => {
      if (v === chosen) return;
      savePrefs({ ...keep, lang: v });
    }, "Language", "sess-menu", "right");
  };
}

// renderSync: the Settings page's sync and backup — a remote keeping the
// setup the same on every computer, and a sealed file to carry by hand.
// One of the three opens a form below its row at a time.
let syncOpen = ""; // "dav" | "export" | "import"
const syncNames = { webdav: "WebDAV", s3: "S3", github: "GitHub" };
function syncServers(v) {
  const servers = { ...v.servers };
  if (v.other) servers[v.other.kind] ||= v.other;
  return servers;
}
let syncView = null;
async function renderSync(v) {
  const box = $("#syncList");
  if (v) syncView = v;
  else if (!syncView) {
    syncView = await api("davsync").catch(() => ({}));
  }
  v = syncView;
  box.replaceChildren();
  const row = (name, sub, ...tools) => {
    const r = el("div", "row pref");
    const who = el("div", "who");
    who.append(el("div", "name", name));
    const s = el("div", "sub", sub);
    who.append(s);
    const val = el("div", "val");
    val.append(...tools);
    r.append(who, val);
    box.append(r);
    return s;
  };
  const btn = (label, fn, cls = "text") => { const b = el("button", cls, label); b.onclick = fn; return b; };
  const toggle = (id) => () => { syncOpen = syncOpen === id ? "" : id; renderSync(); };
  const parts = magpieCore.syncParts = (ps) => ps.map((p) => t({ providers: "providers", settings: "settings", profiles: "profiles", agents: "agents' models", library: "library", memory: "memory", usage: "usage", signins: "sign-ins" }[p])).join(t(", "));

  // off: what it would keep the same, from the view's toggles (none: all on)
  const goes = ["settings", "profiles", "agents", "library", "memory"].filter((p) => v[p] !== false);
  if (v.usage) goes.push("usage");
  if (v.signIns) goes.push("signins");
  const provs = v.providers === false ? [] : [t(v.keys === false ? "providers without their API keys" : "providers with their API keys")];
  let line = t("Keeps {parts} the same on every computer", { parts: [...provs, parts(goes)].filter(Boolean).join(t(", ")) });
  const s3 = v.on && v.kind === "s3";
  const github = v.on && v.kind === "github";
  if (v.on) {
    const hostOf = (u) => { try { return new URL(u).host; } catch { return u; } };
    // a bucket is named by its address, and the server it is on unless AWS
    const host = github ? [v.url, v.branch].filter(Boolean).join(" · ")
      : s3 ? [v.url, v.endpoint && hostOf(v.endpoint.includes("://") ? v.endpoint : "https://" + v.endpoint)].filter(Boolean).join(" · ") : hostOf(v.url);
    line = v.error ? t("Couldn't sync: {error}", { error: v.serverFile ? serverFileSaid(v.serverFile) : t(v.error) })
      : v.last ? t("Synced {when} · {host}", { when: syncWhen(v.last), host }) : t("Not synced yet · {host}", { host });
    // the other kind's server, kept from before sync moved here
    for (const kind of Object.keys(syncServers(v))) line += " · " + t("{kind} settings kept", { kind: syncNames[kind] });
    if (v.auto === 0) line += " · " + t("only when asked");
  }
  const sub = row(t(github ? "GitHub sync" : s3 ? "S3 sync" : v.on ? "WebDAV sync" : "WebDAV, S3 or GitHub sync"), line, ...(v.on
    ? [btn(t("Sync now"), async (e) => { e.target.classList.add("busy"); renderSync(await api("davsync/now", {}).catch((x) => ({ ...v, error: x.message }))); }),
       btn(t(syncOpen === "dav" ? "Close" : "Edit"), toggle("dav"))]
    : [btn(t(syncOpen === "dav" ? "Close" : "Set up"), toggle("dav"))]));
  if (v.error) sub.classList.add("bad", "wraps");
  if (v.on) sub.classList.add("say");
  // usage not shared: its own red line (#1259)
  if (v.on && !v.error && v.usageError) sub.after(el("div", "sub bad wraps sync-usage-err", t("Couldn't share usage: {error}", { error: v.usageError })));
  // subscriptions synced with no account here (悠悠哥 on Discord)
  // with sign-ins synced, it is one no other computer shared
  if (v.on && v.signIn?.length) sub.after(el("div", "sub wraps sync-sign-in", v.signIns
    ? t("Your synced settings use {names}, which isn't signed in on this computer, and no other computer synced its sign-in. To use it here, sign in in Providers › Add a provider; if you don't, nothing needs doing.", { names: subNames(v.signIn) })
    : t("Your synced settings use {names}, which isn't signed in on this computer. Sync carries settings, not sign-ins: to use it here, sign in in Providers › Add a provider; if you don't, nothing needs doing.", { names: subNames(v.signIn) })));
  if (v.on && v.error && v.serverFile?.replace) {
    row(t("Upload this computer's setup"), t("It replaces the file on the server. That file is kept in the sync folder first."),
      btn(t("Upload…"), () => syncFile("askUpload", v.serverFile)));
  }
  // agent fields set back here after a sync changed them (hayden4608)
  if (v.on && v.agents !== false && v.own?.length) {
    const fields = v.own.map((f) => t("{agent} {field}", { agent: f.agent, field: t(f.field) })).join(t(", "));
    row(t("Kept on this computer"), t("{fields}: set back here after a sync changed them, so they stay as picked here.", { fields }),
      btn(t("Follow the others"), async (e) => {
        e.target.classList.add("busy");
        renderSync(await api("davsync/follow", {}).catch((x) => ({ ...v, error: x.message })));
        refreshAfterSync();
      })).classList.add("wraps", "sync-own");
  }
  if (v.notice) {
    const n = v.notice, r = el("div", "row pref sync-note");
    const lines = [];
    if (n.restored) lines.push(t("Restored from the server: {parts}", { parts: parts(n.here || []) }));
    else if (n.here?.length && n.followed) lines.push(t("Replaced by the server's, as this computer follows it: {parts}", { parts: parts(n.here) }));
    else if (n.here?.length) lines.push(t("Replaced here by newer ones from another computer: {parts}", { parts: parts(n.here) }));
    if (n.there?.length) lines.push(t("Replaced on the server by this computer's newer ones: {parts}", { parts: parts(n.there) }));
    const who = el("div", "who");
    for (const l of lines) who.append(el("div", "sub say", l));
    who.append(el("div", "sub say", t(n.restored ? "This computer's setup from before is kept in the sync folder." : "The copies replaced are kept in the sync folder.")));
    const val = el("div", "val");
    if (n.restored && v.undo) val.append(btn(t("Undo"), async (e) => {
      e.target.classList.add("busy");
      try { renderSync(await api("davsync/undo", {})); refreshAfterSync(); } catch (x) { e.target.classList.remove("busy"); sub.textContent = x.message; sub.classList.add("bad"); }
    }));
    val.append(btn(t("Show"), () => api("davsync/reveal", {}).catch(statusErr)), btn(t("OK"), async () => renderSync(await api("davsync/dismiss", {}))));
    r.append(who, val);
    box.append(r);
  }
  if (syncOpen === "dav") box.append(syncFile("davForm", v));
  if (v.on) {
    // the parts left out of sync, Preview a sync and Undo the last sync
    // (#6428), in syncfiles.js
    syncFile("askPreviewRows", box.appendChild(el("div")), v, sub);
    // how often it syncs by itself, or never: a free 坚果云 account is
    // allowed only so many requests (#847)
    const every = v.auto ?? 3;
    row(t("Sync by itself"), every ? t("Every {n} minutes while magpie runs", { n: every }) : t("Off: only Sync now syncs"),
      segs([[0, t("Off")], [3, t("3 min")], [15, t("15 min")], [30, t("30 min")], [60, t("1 hour")]], every, async (m) => {
        renderSync(await api("davsync/auto", { minutes: m || -1 }).catch((x) => ({ ...v, error: x.message })));
      }));
    // following the server (Ramon317317 on X)
    const follows = !!v.followServer;
    row(t("This computer"), follows
      ? t("Takes the server's setup and sends none. A change made here is replaced and kept in the sync folder.")
      : t("Changes go to the other computers, and theirs come here"),
      segs([["both", t("Both ways")], ["follow", t("Follows the server")]], follows ? "follow" : "both", async (m) => {
        if ((m === "follow") === follows) return;
        renderSync(await api("davsync/follow-server", { on: m === "follow" }).catch((x) => ({ ...v, error: x.message })));
        refreshAfterSync();
      })).classList.add("wraps", "sync-follows");
    row(t("Restore from the server"), t("This computer's setup becomes the one on the server. What is here now is kept first, to undo."),
      btn(t("Restore…"), () => syncFile("askRestore", v, parts)));
  }

  // export and import
  row(t("Export"), t("Everything above in one file, sealed with a passphrase, to carry to another computer"), btn(t(syncOpen === "export" ? "Close" : "Export…"), toggle("export")));
  if (syncOpen === "export") box.append(syncFile("exportForm"));
  row(t("Import"), t("Bring in a file exported from magpie"), btn(t(syncOpen === "import" ? "Close" : "Import…"), toggle("import")));
  if (syncOpen === "import") box.append(syncFile("importForm"));
  // Back up by itself (jwaitq), in autobackup.js
  const ab = box.appendChild(el("div"));
  if (magpieCore.autoBackupFill) magpieCore.autoBackupFill(ab); else loadAsset("autobackup.js").then(() => magpieCore.autoBackupFill(ab), () => {});
}

// syncFile draws the server's, Export's or Import's form, or asks before a
// Restore or Upload, from syncfiles.js once loaded
function syncFile(f, v, ...more) {
  if (magpieCore[f]) return magpieCore[f](v, ...more);
  if (f.startsWith("ask")) return loadAsset("syncfiles.js").then(() => magpieCore[f](v, ...more), statusErr);
  const at = el("div");
  loadAsset("syncfiles.js").then(() => at.replaceWith(magpieCore[f](v)), () => {});
  return at;
}

// serverFileSaid: what the server holds where the backup should be, in the
// reader's language, from what davsync told of it (never its contents).
function serverFileSaid(f) {
  const size = fmtBytes(f.size || 0);
  switch (f.what) {
    case "empty": return t("the file on the server is empty (0 bytes)");
    case "cut": return t("the file on the server is a magpie backup cut short ({size}): a write to it was interrupted", { size });
    case "page": {
      let s = f.title ? t("the server answered with a web page (“{title}”) instead of the file", { title: f.title }) : t("the server answered with a web page instead of the file");
      if (f.moved) s += t(", after a redirect to {where}", { where: f.moved });
      return s + t(": check the address is the server's WebDAV address, not its website");
    }
    case "xml": return t("the server answered with an XML document instead of the file: check the address is the server's WebDAV address");
    case "format": return t("the file on the server is another app's (“{format}”), not a magpie backup", { format: f.format });
    case "json": return t("the file on the server is a JSON file that isn't a magpie backup ({size})", { size });
  }
  return t("the file on the server isn't a magpie backup: it is {type} ({size})", { type: f.type || "?", size });
}

// refreshAfterSync: what a sync or an import brought in reaches the other
// pages, leaving this one (and what it says was done) as it is.
function refreshAfterSync() {
  providers = null;
  api("state").then((s) => { state = s; renderAgents(); }).catch(() => {});
}

// hhmm: a time's hours and minutes, in the user's language
const hhmm = (d) => new Date(d).toLocaleTimeString(intlLang(), { hour: "2-digit", minute: "2-digit" });
const restBack = (d) => ((d = new Date(d)).toDateString() === new Date().toDateString() ? "" : d.toLocaleDateString(intlLang(), { month: "short", day: "numeric" }) + " ") + hhmm(d);

function syncWhen(iso) {
  const d = new Date(iso);
  const time = hhmm(d);
  return new Date().toDateString() === d.toDateString() ? t("at {time}", { time }) : d.toLocaleDateString(intlLang()) + " " + time;
}

// awayHost: the first host of urls not local
function awayHost(urls) {
  for (const h of urls.map(urlHost)) if (h && (localIP(h) ?? lanNames.get(h)) === false) return h;
  return "";
}

function urlHost(u) {
  try { return new URL((u || "").trim()).hostname.toLowerCase().replace(/^\[|\]$|\.$/g, ""); } catch { return null; }
}

// localIP: null for a name
function localIP(h) {
  if (h === "localhost" || h.endsWith(".local") || h === "::1") return true;
  const v4 = h.match(/^(\d+)\.(\d+)\.\d+\.\d+$/);
  if (v4) {
    const a = +v4[1], b = +v4[2];
    return a === 127 || a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254);
  }
  return h.includes(":") ? /^(f[cd]|fe[89ab])[0-9a-f]{2}:/.test(h) : null;
}

// lanNames: whether a name of the user's DNS resolves only locally (null: asking)
const lanNames = new Map();
let lanAskTimer = 0;

function askLANNames(urls, then) {
  clearTimeout(lanAskTimer);
  const hosts = [...new Set(urls.map(urlHost))].filter((h) => h && localIP(h) === null && !lanNames.has(h));
  if (!hosts.length) return;
  lanAskTimer = setTimeout(async () => {
    hosts.forEach((h) => lanNames.set(h, null));
    try {
      const r = await api("local-hosts", { hosts });
      hosts.forEach((h) => lanNames.set(h, r?.local?.[h] === true));
      then();
    } catch { hosts.forEach((h) => lanNames.delete(h)); }
  }, 300);
}

function selfNote(p) {
  return t(p.keepSelf ? "This is this magpie itself, used anyway: its models are listed twice, and a request through it passes here twice."
    : "This is this magpie itself, brought by sync from a computer that uses it. It is left out, so its models aren't listed twice; a request for one is served here.");
}

function tick(label, on) {
  const l = el("label", "tick");
  const c = el("input");
  c.type = "checkbox";
  c.checked = on;
  l.append(c, el("span", "", label));
  return [l, c];
}

function syncBar(ed, err, ...tools) {
  const bar = el("div", "bar");
  bar.append(...tools);
  const error = el("div", "editor-error", "");
  error.setAttribute("role", "alert");
  ed.append(error, bar);
  return (msg) => { ed.querySelector(".editor-error").textContent = msg || ""; };
}

// trayCardID names a Usage page card as settings.TrayUsage does: its
// provider, and the account when there is one.
const trayCardID = (q) => q.user ? q.provider + "|" + q.user : q.provider;
// IN_USE ends the id of a card that follows the subscription's account in
// use, the one the gateway goes to first, rather than naming one
const IN_USE = "|*";

// renderTrayUsage: the subscriptions and plans whose windows show beside
// the tray icon, side by side. The cards are the Usage page's, asked for
// when the menu opens; any number are ticked in it.
// suffixSegs: a model named with its provider's after it, but the user's
// own (#92), or none (#335); from the state's settings (#1433)
function suffixMode(s = state.settings || {}) { return s.plainNames ? "off" : s.plainOwnNames ? "own" : "on"; }
function suffixSegs(drawn) {
  const mode = suffixMode();
  const seg = segs([["off", t("Off")], ["own", t("Not on names I set")], ["on", t("On")]], mode, (v) =>
    // every place that says it follows (Model settings behind Settings)
    writingPrefs(api("settings/plain-names", { mode: v })).then((ns) => { prefs = state.settings = ns; seg.dataset.mode = v; renderSettings(); drawn?.(v); redrawSuffix(); })
      .catch((e) => { statusTErr(e); renderSettings(); drawn?.(suffixMode()); }));
  seg.classList.add("suffix-segs");
  seg.dataset.mode = mode;
  seg.drawnAgain = drawn;
  return seg;
}
// noNamesSaid: what Provider in model names can't change, said under it:
// the connected agents whose own lists don't name magpie's models as it
// says (agent.NoNames: handed ids alone, or the gateway's names alone).
// love1sbug on X found the setting seemed to do nothing; "" when none is.
function noNamesSaid() {
  const names = (state.agents || []).filter((a) => a.wired && a.noNames).map((a) => a.name);
  return names.length ? t("Changes nothing in {agents}: magpie’s names don’t reach their model lists", { agents: names.join(", ") }) : "";
}
// noNamesLine is that line, hidden while it says nothing: a page drawn
// before the agents are read (Routing, a provider's editor) is said again
// once they are (redrawNoNames)
function noNamesLine(tag, cls) {
  const e = el(tag, cls + " no-names");
  e.dataset.noNames = "";
  e.textContent = noNamesSaid();
  e.hidden = !e.textContent;
  return e;
}
function redrawNoNames() {
  for (const e of document.querySelectorAll("[data-no-names]")) {
    e.textContent = noNamesSaid();
    e.hidden = !e.textContent;
  }
  if ($("#plainNamesSegs")) sayNoNamesInSettings();
}
// the Settings row's name says enough on its own (1ooogle on X): a line
// under it only for an agent it changes nothing in
function sayNoNamesInSettings() {
  const who = $("#plainNamesSegs").parentElement.querySelector(".who"), said = noNamesSaid();
  who.querySelector(".no-names")?.remove();
  if (said) who.append(el("div", "sub no-names", said));
}
// redrawSuffix draws each suffix choice in the page again when the
// settings that came in say another mode than it was drawn with: a page
// drawn before the state's first read (Routing's groups can come back
// first) showed the default, On (#1433). A line that only says what the
// lists show (.suffix-said, a provider's Model settings) is said again.
function redrawSuffix() {
  const mode = suffixMode();
  for (const seg of document.querySelectorAll(".suffix-segs, .suffix-said")) {
    if (seg.dataset.mode === mode) continue;
    const drawn = seg.drawnAgain;
    if (seg.matches(".suffix-said")) seg.dataset.mode = mode;
    else seg.replaceWith(suffixSegs(drawn));
    drawn?.(mode);
  }
}
// suffixed: what an agent's list calls a model named name, by its
// provider's or group's name by, under mode; own when the user gave it
// (Labels in internal/provider)
function suffixed(name, by, own, mode = suffixMode()) {
  if (mode === "off" || mode === "own" && own) return name;
  if (own && name.toLowerCase().includes(by.toLowerCase())) return name;
  return name + " · " + by;
}

// the menu bar's menu waiting on the allowances: the pill drawn last opens
// it, with what that drawing keeps. Opened at the pill a redraw took away
// (another setting saved meanwhile), it came up in the window's corner and
// saved the other setting back as it was.
let trayUsageLoading = null;
function renderTrayUsage(s, keep) {
  $("#quotaLeftSegs").replaceChildren(segs([[false, t("Used")], [true, t("Left")]], !!s.quotaLeft,
    (on) => { if (on !== quotaLeft) setQuotaLeft(on); }));
  // allowances read by magpie itself, or only when the user asks: at login
  // before a proxy app, a read by itself goes out direct (#1518)
  $("#quotaReadsSegs").replaceChildren(segs([["", t("Automatic")], ["asked", t("When I ask")]], s.quotaReads || "", (v) =>
    writingPrefs(api("settings/quota-reads", { reads: v })).then((ns) => { prefs = state.settings = ns; renderSettings(); })
      .catch(settingsErr)));
  // the currency rows, in currencyprefs.js
  loadAsset("currencyprefs.js").then(() => magpieCore.currencyPrefs(s, keep), () => {});
  // 万 and 亿 are Chinese's alone: in English a count is always K, M and B
  $("#unitsRow").hidden = locale !== "zh" && locale !== "zh-TW";
  $("#unitsSegs").replaceChildren(segs([[false, t("K / M / B")], [true, t("万 / 亿")]], !!s.chineseUnits,
    (v) => savePrefs({ ...keep, chineseUnits: v })));
  $("#dayStartSegs").replaceChildren(segs([...Array(7).keys()].map((h) => [h, h + ":00"]), s.dayStart || 0, (v) => savePrefs({ ...keep, dayStart: v })));
  renderAlerts(s, keep);
  $("#plainNamesSegs").replaceChildren(suffixSegs());
  sayNoNamesInSettings();
  renderAgentPrefs();
  renderAgentPrefLinks();
  renderProvPrefLinks();
  $("#trayUsageRow").hidden = web;
  if (web) return;
  const mac = document.body.classList.contains("mac");
  $("#trayUsageSub").textContent = mac ? t("Show your subscriptions' allowances, or the tokens and cost of today or the last 7 days, beside magpie's icon in the menu bar, side by side, refreshed every few minutes")
    : t("Show your subscriptions' allowances, or the tokens and cost of today or the last 7 days, when pointing at magpie's tray icon, refreshed every few minutes");
  const ids = s.trayUsages || (s.trayUsage ? [s.trayUsage] : []);
  const pill = el("button", "proto pick" + (ids.length ? " set" : ""));
  pill.type = "button";
  const paint = () => {
    const card = (quotas || []).find((q) => trayCardID(q) === ids[0] || q.provider + IN_USE === ids[0]);
    const total = TRAY_TOTALS.find(([v]) => v === ids[0]);
    pill.replaceChildren(el("span", "", !ids.length ? t("Off")
      : ids.length > 1 ? ids.some((id) => TRAY_TOTALS.some(([v]) => v === id)) ? t("{n} shown", { n: ids.length }) : t("{n} subscriptions", { n: ids.length })
      : total ? t(total[1]) : card ? card.name : ids[0].split("|")[0]), svg(CHEV, 11, 1.6));
  };
  paint();
  if (ids.length === 1 && !quotas) loadQuotas().then(paint);
  const open = () => {
    pill.classList.remove("busy");
    paint();
    if (!pill.isConnected) return;
    // the Usage page's cards (keyCards, #1658), one row an id; not one
    // whose windows are all text, with no figure to draw (LuckymanJC)
    const cards = keyCards((quotas || []).filter((q) => !q.error && (q.windows?.some((w) => !w.text) || q.balance)))
      .filter((q, i, all) => all.findIndex((c) => trayCardID(c) === trayCardID(q)) === i);
    const opts = [{ v: "", name: "Off", note: "" }];
    for (const q of cards) {
      // a subscription with several accounts: the one in use, whichever
      // it is now, before each by name
      if (q.user && !opts.some((o) => o.v === q.provider + IN_USE) && cards.filter((c) => c.provider === q.provider).length > 1)
        opts.push({ v: q.provider + IN_USE, name: q.name, note: "Account in use" });
      opts.push({ v: trayCardID(q), name: q.name, note: [planName(q.plan), q.alias, q.user].filter(Boolean).join(" · ") });
    }
    // magpie's own count of every agent's requests, as the Usage page's
    // Overview has it: tokens over cost (#1984)
    for (const [v, name] of TRAY_TOTALS) opts.push({ v, name, note: "Gateway and session-log calls, as Usage › Requests counts them" });
    // one ticked that isn't there now stays to be unticked
    for (const id of ids) if (!opts.some((o) => o.v === id)) {
      const q = (quotas || []).find((q) => trayCardID(q) === id || q.provider + IN_USE === id);
      opts.push({ v: id, name: q?.name || id.split("|")[0], note: id.endsWith(IN_USE) ? "Account in use" : id.split("|")[1] || "" });
    }
    if (!cards.length) opts.push({ v: "\x00", name: "No subscriptions yet", note: "Sign in to one, or add a plan's key, and it shows on the Usage page" });
    openProtoMenu(pill, opts, ids, (trayUsages) => savePrefs({ ...keep, trayUsages }), "Shown beside the icon");
  };
  pill.onclick = async (e) => {
    e.stopPropagation();
    if (pill.classList.contains("open")) return closeProtoMenu();
    if (quotas) return open();
    const loading = trayUsageLoading = { open };
    pill.classList.add("busy");
    await loadQuotas();
    if (trayUsageLoading !== loading) return;
    trayUsageLoading = null;
    loading.open();
  };
  if (trayUsageLoading) { trayUsageLoading.open = open; pill.classList.add("busy"); }
  $("#trayUsagePick").replaceChildren(pill);
  // how often it is asked for again, and whether it reads as used or left —
  // the Usage page's choice too (#122); none when allowances are read only
  // when asked and no total is shown: the cards then keep the last reading
  $("#trayEveryRow").hidden = !ids.length || s.quotaReads === "asked" && !ids.some((id) => id.startsWith("usage:"));
  $("#trayEverySegs").replaceChildren(segs(TRAY_EVERY.map((m) => [m, t("{n} min", { n: m })]), s.trayUsageEvery || 3,
    (trayUsageEvery) => savePrefs({ ...keep, trayUsageEvery })));
  // only the Mac's menu bar draws the cards, with their logos or without
  $("#trayLogosRow").hidden = !ids.length || !mac;
  $("#trayLogosSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.trayNoLogos ? "off" : "on",
    (v) => savePrefs({ ...keep, trayNoLogos: v === "off" })));
  // and beside magpie's icon or alone
  $("#trayBirdRow").hidden = !ids.length || !mac;
  $("#trayBirdSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.trayNoBird ? "off" : "on",
    (v) => savePrefs({ ...keep, trayNoBird: v === "off" })));
  // and each window's Pace number beside its figure (fflake33), off unless
  // asked for, as it widens every card; not where the tray shows no text
  $("#trayPaceRow").hidden = !ids.length || document.documentElement.classList.contains("win");
  $("#trayPaceSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.trayPace ? "on" : "off",
    (v) => savePrefs({ ...keep, trayPace: v === "on" })));
  // a card's windows, Windows' figure and Claude's logo, each gone with no card (traywindows.js)
  loadAsset("traywindows.js").then(() => magpieCore.trayWindowsRow(s, keep, ids, mac), () => {});
  // and the cost beside magpie's own totals, in their cards and the
  // tooltip, which every OS shows with or without cards (BussanQ)
  $("#trayCostSegs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.trayNoCost ? "off" : "on",
    (v) => savePrefs({ ...keep, trayNoCost: v === "off" })));
}
const TRAY_EVERY = [1, 3, 5, 10, 30];
// the totals the menu bar can show beside the allowances (gui.trayTotal)
const TRAY_TOTALS = [["usage:today", "Tokens and cost today"], ["usage:7d", "Tokens and cost, last 7 days"]];
// how often magpie checks for updates by itself, in minutes (settings.UpdateEveries)
const UPDATE_EVERY = [30, 60, 360, 1440];

// renderProxy: the proxy for vendors with none of their own, and update checks (#1832); its
// login in fields of its own, split as url.Parse does (last @, then first :).
function proxyFields(value) {
  const [, scheme = "", auth, rest] = /^([a-z][\w+.-]*:\/\/)?([^/?#]*)(.*)$/is.exec((value || "").trim());
  const at = auth.lastIndexOf("@"), info = at < 0 ? "" : auth.slice(0, at), c = info.indexOf(":");
  const eu = c < 0 ? info : info.slice(0, c), ep = c < 0 ? "" : info.slice(c + 1);
  const dec = (v) => { try { return decodeURIComponent(v); } catch { return v; } };
  return { address: scheme + auth.slice(at + 1) + rest, username: dec(eu), password: dec(ep), eu, ep };
}
function proxyAddress(a, f, user, pass) {
  a = (a || "").trim();
  if (!a || !(user || pass)) return a;
  const enc = (t, l, e) => t === l && e !== undefined ? e : encodeURIComponent(t);
  const [, scheme = "", rest] = /^([a-z][\w+.-]*:\/\/)?(.*)$/is.exec(a);
  return scheme + enc(user, f.username, f.eu) + (pass ? ":" + enc(pass, f.password, f.ep) : "") + "@" + rest;
}
// proxyLoginRow: Settings' login fields for other proxy rows (#3382)
function proxyLoginRow(addr, setURL, changed) {
  const fields = {};
  const auth = el("div", "proxy-auth proxy-login");
  const username = input("", t("Username (optional)"));
  const password = input("", t("Password (optional)"), "password");
  for (const f of [username, password]) {
    f.className = "proxy-credential";
    f.setAttribute("aria-label", f.placeholder);
  }
  auth.append(username, password);
  const join = () => {
    let v = addr.value;
    try {
      v = proxyAddress(addr.value.trim(), fields, username.value, password.value);
    } catch {} // a half-typed address is kept as it was typed
    setURL(v);
  };
  const split = (quiet) => {
    const parsed = proxyFields(addr.value.trim());
    if (parsed.username || parsed.password) {
      Object.assign(fields, { username: parsed.username, password: parsed.password, eu: parsed.eu, ep: parsed.ep });
      username.value = parsed.username;
      password.value = parsed.password;
      addr.value = parsed.address;
    }
    if (!quiet) { join(); if (changed) changed(); }
  };
  username.oninput = password.oninput = join;
  addr.oninput = () => split();
  split(true);
  return auth;
}
function proxyDisplay(value) {
  return (value || "").replace(/^(\w+:\/\/)?[^/?#]*@/, "$1");
}
function renderProxy(s, keep) {
  const cur = !s.proxy ? "auto" : s.proxy === "direct" ? "off" : s.proxy.startsWith("@") ? "saved" : "custom";
  const sub = $("#proxySub");
  sub.textContent = {
    settings: t("Requests to vendors without a proxy of their own, and update checks, go through {proxy}", { proxy: proxyDisplay(s.proxyNow) }),
    system: t("Following the system proxy, {proxy}", { proxy: proxyDisplay(s.proxyNow) }),
    environment: t("Following HTTPS_PROXY, {proxy}", { proxy: proxyDisplay(s.proxyNow) }),
    off: t("Off: requests to vendors without a proxy of their own, and update checks, go direct"),
    down: t("Nothing answers at the proxy found, {proxy}; requests go direct until it runs again", { proxy: proxyDisplay(s.proxyNow) }),
    none: t("No system proxy found; requests to vendors without a proxy of their own, and update checks, go direct"),
  }[s.proxySource] || "";
  const row = proxyRow(s, keep, {
    key: "proxy", box: $("#proxySegs"), cur, state: proxyState,
    modes: withSavedMode([["auto", t("Auto")], ["off", t("Off")], ["custom", t("Custom")]], cur === "saved"),
    again: () => renderProxy(s, keep),
  });
  renderProxyCheck(s, row);
  renderPluginProxy(s, keep);
}
const proxyState = { custom: false };
// plugin downloads' proxy (JonahFu on X); plugins' vendor requests follow the one above
const pluginProxyState = { custom: false }, updateProxyState = { custom: false };
function renderPluginProxy(s, keep) {
  for (const [key, state, sub] of [
    ["pluginProxy", pluginProxyState, (p) => [t("Plugins, npm and GitHub go through the proxy above"), t("Plugins, npm and GitHub go direct"), t("Plugins, npm and GitHub go through {proxy}", p)]],
    ["updateProxy", updateProxyState, (p) => [t("Updates go through the proxy above"), t("Updates go direct"), t("Updates go through {proxy}", p)]], // moonlityu on X
  ]) {
    const v = (s[key] || "").trim();
    const cur = !v ? "auto" : v === "direct" ? "off" : v.startsWith("@") ? "saved" : "custom";
    $("#" + key + "Sub").textContent = sub({ proxy: v.startsWith("@") ? savedProxyName(v) : proxyDisplay(v) })[cur === "auto" ? 0 : cur === "off" ? 1 : 2];
    proxyRow(s, keep, {
      key, box: $("#" + key + "Segs"), cur, state,
      modes: withSavedMode([["auto", t("Same as above")], ["off", t("Direct")], ["custom", t("Custom")]], cur === "saved"),
      again: () => renderPluginProxy(s, keep),
    });
  }
}
// proxyRow: o.key's modes, and Custom's address and login; o.state.custom is Custom not saved yet.
function proxyRow(s, keep, o) {
  const mode = o.state.custom ? "custom" : o.cur;
  const box = o.box;
  box.replaceChildren();
  const row = el("div", "proxy-controls");
  box.append(row);
  let picking = false;
  let saveOnLeave = null;
  const pick = (id) => {
    o.state.custom = id === "custom";
    if (id === "auto") savePrefs({ ...keep, [o.key]: "" });
    else if (id === "off") savePrefs({ ...keep, [o.key]: "direct" });
    else if (id === "saved") savePrefs({ ...keep, [o.key]: firstSavedRef() });
    else o.again();
  };
  if (mode === "custom") {
    // Custom again: the last saved, s[o.key + "Custom"] (Zane on Discord)
    let fields = proxyFields(o.cur === "custom" ? s[o.key] : s[o.key + "Custom"] || "");
    const i = input(fields.address, "http://127.0.0.1:7890");
    i.className = "proxy";
    i.setAttribute("aria-label", t("Proxy address"));
    const auth = el("div", "proxy-auth");
    const username = input(fields.username, t("Username (optional)"));
    const password = input(fields.password, t("Password (optional)"), "password");
    for (const field of [username, password]) {
      field.className = "proxy-credential";
      field.setAttribute("aria-label", field.placeholder);
    }
    i.oninput = () => {
      const parsed = proxyFields(i.value);
      if (parsed.username || parsed.password) {
        fields = parsed;
        i.value = parsed.address;
        username.value = parsed.username; password.value = parsed.password;
      }
    };
    let saving = false;
    const save = () => {
      if (!i.value.trim() || saving) return;
      let v;
      try { v = proxyAddress(i.value, fields, username.value, password.value); } catch { return; }
      if (v === s[o.key]) return;
      saving = true;
      o.state.custom = false;
      savePrefs({ ...keep, [o.key]: v });
    };
    // no save between fields, nor of the draft on a mode click
    saveOnLeave = (e) => {
      if (box.contains(e.relatedTarget)) return;
      queueMicrotask(() => { if (i.isConnected && !picking) save(); });
    };
    for (const field of [i, username, password]) {
      field.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") save(); else if (e.key === "Escape") { o.state.custom = false; o.again(); } };
      field.onfocus = () => { picking = false; };
      field.onblur = saveOnLeave;
    }
    const apply = el("button", "text", t("Save"));
    apply.onclick = save;
    apply.onblur = saveOnLeave;
    auth.append(username, password, apply);
    row.append(i);
    box.append(auth);
    if (o.state.custom) queueMicrotask(() => i.focus());
  }
  if (mode === "saved") row.append(savedProxyButton(s[o.key], (v) => savePrefs({ ...keep, [o.key]: v })));
  const modes = segs(o.modes, mode, pick);
  // WebKit doesn't focus clicked buttons
  modes.onpointerdown = () => { picking = true; };
  for (const button of modes.querySelectorAll("button")) button.onblur = saveOnLeave;
  row.append(modes);
  return row;
}

let proxyCheck = null; // { key, busy, out, err }
function renderProxyCheck(s, row) {
  const key = (s.proxySource || "") + "|" + (s.proxyNow || "");
  if (proxyCheck && proxyCheck.key !== key && !proxyCheck.busy) proxyCheck = null;
  const test = el("button", "text proxy-test", proxyCheck?.busy ? t("Testing…") : t("Test"));
  test.title = t("Ask Cloudflare through the proxy and direct, and compare the addresses the two leave from");
  test.disabled = !!proxyCheck?.busy;
  test.onclick = () => {
    proxyCheck = { key, busy: true };
    renderProxyCheck(s, row);
    api("proxy/check", {})
      .then((out) => { proxyCheck = { key, out }; })
      .catch((e) => { proxyCheck = { key, err: t(e.message) }; })
      .finally(() => {
        // Settings may have been drawn again meanwhile: draw on the row there now
        const now = row.isConnected ? row : document.querySelector("#proxySegs .proxy-controls");
        if (now) renderProxyCheck(now === row ? s : prefs, now);
      });
  };
  row.querySelector(".proxy-test")?.remove();
  row.prepend(test);
  let line = document.getElementById("proxyCheck");
  if (!line) {
    line = el("div", "sub proxy-check");
    line.id = "proxyCheck";
    line.setAttribute("role", "status");
    $("#proxySub").after(line);
  }
  const [text, bad] = proxyCheckText(proxyCheck);
  line.hidden = !text;
  line.textContent = line.title = text;
  line.classList.toggle("err", bad);
}

// proxyCheckText: what the test found, and whether it is a failure.
function proxyCheckText(c) {
  if (!c || c.busy) return ["", false];
  if (c.err) return [t("The test couldn't run: {error}", { error: c.err }), true];
  const where = (leg) => leg.loc ? `${leg.ip} (${leg.loc})` : leg.ip;
  const d = c.out?.direct || {};
  const direct = d.ip ? where(d) : t("nowhere, they fail ({error})", { error: d.error || "" });
  const via = c.out?.through;
  if (!via) {
    return d.ip
      ? [t("No proxy in force: requests leave from {where}, {ms} ms", { where: where(d), ms: d.ms || 0 }), false]
      : [t("No proxy in force, and a direct request failed: {error}", { error: d.error || "" }), true];
  }
  if (!via.ip) return [t("The proxy failed: {error}. Direct requests leave from {direct}", { error: via.error || "", direct }), true];
  // One address both ways: the connection tells whether the proxy took the
  // request. A TUN or system VPN sends the direct one out its exit too (#2369).
  if (d.ip && via.ip === d.ip) {
    return via.proxied
      ? [t("The proxy took the requests, but they leave from {where} as direct ones do: a TUN or system VPN may send every request out one exit, so the address can't tell the two paths apart", { where: where(via) }), false]
      : [t("The request through the proxy didn't connect to it and leaves from {where}, the same address as direct ones: the proxy is passed by", { where: where(via) }), true];
  }
  return [t("Works: through the proxy requests leave from {where}, {ms} ms; direct ones from {direct}", { where: where(via), ms: via.ms || 0, direct }), false];
}

// renderGitHubToken: the token requests to GitHub's API carry, masked,
// and whether it is set here, GITHUB_TOKEN's / GH_TOKEN's, or refused.
let githubTokenErr = "", githubTokenDraft = "";
function renderGitHubToken(s) {
  const box = $("#githubList");
  box.replaceChildren();
  const r = el("div", "row pref github-token");
  const who = el("div", "who");
  const sub = el("div", "sub");
  who.append(el("div", "name", t("GitHub token")), sub);
  const val = el("div", "val");
  r.append(who, val);
  box.append(r);
  const set = (token) => writingPrefs(api("settings/github-token", { token }))
    .then((ns) => { prefs = ns; githubTokenErr = githubTokenDraft = ""; renderSettings(); status(t("Saved"), "ok", 1500); })
    .catch((e) => { githubTokenErr = t(e.message); statusTErr(e); renderSettings(); });
  const why = t("The library checks skills for updates with it: GitHub allows 5,000 requests an hour with a token, 60 without. It also installs skills from private repositories it can read; for public ones it needs no scopes.");
  if (s.githubTokenFrom === "settings") {
    sub.textContent = sub.title = s.githubTokenRefused ? t("GitHub refused this token: it may have expired or been revoked. Requests go without one (60 an hour) until it is replaced.") : why;
    sub.classList.toggle("err", !!s.githubTokenRefused);
    const x = el("button", "text", t("Remove"));
    x.onclick = () => set("");
    val.append(el("code", "", s.githubTokenMask || ""), x);
    return;
  }
  sub.textContent = githubTokenErr || (s.githubTokenFrom
    ? t("Using {env} from the environment ({mask}); a token set here comes first.", { env: s.githubTokenFrom, mask: s.githubTokenMask || "" }) + " " + why
    : why);
  if (githubTokenErr) sub.classList.add("err");
  sub.title = sub.textContent;
  const i = input(githubTokenDraft, "ghp_… / github_pat_…", "password");
  i.className = "words github-token-input";
  i.setAttribute("aria-label", t("GitHub token"));
  const save = el("button", "text", t("Save"));
  save.onclick = () => { const v = i.value.trim(); if (!v) return i.focus(); set(v); };
  i.oninput = () => { githubTokenDraft = i.value; };
  i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") save.onclick(); };
  const get = el("button", "link", t("Create one ↗"));
  get.onclick = () => api("open", { url: "https://github.com/settings/tokens/new?description=magpie" }).catch(() => {});
  val.append(i, get, save);
}

// warmTimes is a daily warm-up's times of day as settings keep them: the
// list, else the one time a settings file from before it has.
function warmTimes(ats, at) {
  return Array.isArray(ats) ? ats : at ? [at] : [];
}

// nextWarmTime: the time a daily warm-up's + adds, 5 hours after the last
function nextWarmTime(ats) {
  const [h, m] = (ats[ats.length - 1] || "06:00").split(":").map(Number);
  const pad = (n) => String(n).padStart(2, "0");
  let at = pad((h + 5) % 24) + ":" + pad(m);
  for (let i = 0; ats.includes(at) && i < 24; i++) at = pad(i) + ":00";
  return at;
}

// renderWarmAt: Off, or its times of day (#1260), On at 06:00, + a time a
// window after the last, × one away; save gets the list
function renderWarmAt(box, sub, ats, onReset, via, save) {
  // the purpose on the line; the fine print, too long for it, in the
  // title: what is left be, and how it goes with the warm-up on reset
  const what = ats.length > 1 ? t("Starts each account's 5-hour window at each of these times every day")
    : t("Starts each account's 5-hour window at this time every day");
  sub.textContent = what;
  sub.title = [what, t("06:00 gives three by 21:00."), via, t("One tiny request, sent only to an account whose 5-hour window isn't running then."),
    t("A computer asleep then sends it on waking, up to an hour late; later than that, the day is left be."),
    onReset === "all" ? t("With Weekly and 5-hour on, a window that would still be running then isn't started on its reset: the windows follow one another from this time.") : ""].filter(Boolean).join("\n");
  box.replaceChildren();
  box.classList.toggle("times", ats.length > 0);
  // the times wrap in a group of their own, + and Off/On kept beside its
  // first line: a time added or taken away never moves the button pressed
  const list = el("span", "warm-times");
  ats.forEach((at, n) => {
    const one = el("span", "warm-time");
    const i = input(at, "06:00", "time");
    i.className = "at";
    i.setAttribute("aria-label", t("Time of day"));
    blurOnEnter(i);
    i.onchange = () => { if (i.value && i.value !== at) save(ats.map((a, k) => (k === n ? i.value : a))); };
    one.append(i);
    if (ats.length > 1) {
      const rm = el("button", "text quiet warm-rm", "×");
      rm.title = t("Remove {at}", { at });
      rm.setAttribute("aria-label", rm.title);
      rm.onclick = () => save(ats.filter((_, k) => k !== n));
      one.append(rm);
    }
    list.append(one);
  });
  if (ats.length) {
    const add = el("button", "text warm-add", "+");
    add.title = t("Add a time");
    add.setAttribute("aria-label", add.title);
    add.onclick = () => save([...ats, nextWarmTime(ats)]);
    box.append(list, add);
  }
  box.append(segs([["off", t("Off")], ["on", t("On")]], ats.length ? "on" : "off", (v) => save(v === "on" ? (ats.length ? ats : ["06:00"]) : [])));
}

// Codex's auto-use rows and each account's own warm-up time, drawn by autoresetown.js
function renderAutoResetOwn(s) {
  if (magpieCore.autoResetOwnPaint) return magpieCore.autoResetOwnPaint(s);
  loadAsset("autoresetown.js").then(() => magpieCore.autoResetOwnPaint(s), statusErr);
}

// renderWarmNow is Warm up now: the scheduled warm-up's request to one account at once
const warmNowSaid = {};
function renderWarmNow(agent, users, rowId) {
  const row = $(rowId), sub = row.querySelector(".sub"), box = row.lastElementChild;
  users = users || [];
  row.hidden = !users.length;
  const said = warmNowSaid[agent];
  sub.textContent = said ? said.text : t("Sends the warm-up's one tiny request to an account now");
  sub.classList.toggle("err", !!said?.bad);
  const b = el("button", "text warm-now-go", t(users.length > 1 ? "Warm up…" : "Warm up"));
  b.type = "button";
  b.disabled = !!said?.busy;
  b.classList.toggle("busy", !!said?.busy);
  if (users.length > 1) b.setAttribute("aria-haspopup", "menu");
  const send = async (user) => {
    const say = (o) => { warmNowSaid[agent] = o; if ($(rowId).isConnected) renderWarmNow(agent, users, rowId); };
    // "" is All accounts (CoderMaurice on X): each in use and not in a
    // window already, what each came to on the one line
    const who = user || t("All accounts");
    say({ busy: true, text: t("Warming up {who}…", { who }) });
    let rs;
    try { rs = user ? (await api("warm-now", { agent, user }), [{ user }]) : (await api("warm-all", { agent })).results; } catch (e) { rs = [{ user: who, error: e.message }]; }
    const by = (f) => rs.filter(f).map((r) => r.user).join(", "), ok = by((r) => !r.skip && !r.error), on = by((r) => r.skip == "running"), bad = rs.filter((r) => r.error);
    const text = [ok && t("Warmed up {who} {when}", { who: ok, when: syncWhen(new Date().toISOString()) }), on && t("Already in a window: {who}", { who: on }),
      ...bad.map((r) => t("Couldn't warm up {who}: {why}", { who: r.user, why: r.error }))].filter(Boolean).join(" · ") || t("No account in use to warm up");
    say({ bad: !!bad.length, text });
    status(text, bad.length ? "err" : "ok");
    if (ok) loadQuotas(); // the windows it started
  };
  b.onclick = (e) => {
    e.stopPropagation();
    if (users.length === 1) return send(users[0]);
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, [{ v: "", name: "All accounts", note: "" }, ...users.map((u) => ({ v: u, name: u, note: "", literalName: true }))], null, send, "Warm up which account", "sess-menu", "right");
  };
  box.replaceChildren(b);
}

// renderAlerts draws the usage alerts (#368): a notification when a window
// that routing counts reaches the share set, or a balance falls to the
// amount set, each once; Off, or the number in a field beside On.
// notifyWarn: why a notification set here wouldn't be seen, said beside
// each alert, the Masking alert's in Privacy too
function notifyWarn(s) {
  return s.notifyProblem === "denied" ? t("Notifications are turned off for magpie in the system's settings")
    : s.notifyProblem === "unavailable" ? t("Notifications can't be shown on this system") : "";
}
function renderAlerts(s, keep) {
  const problem = notifyWarn(s);
  const sub = (id, what) => {
    const box = $(id);
    box.textContent = what;
    box.title = what;
    // the problem said whole, the line let wrap for it
    box.classList.toggle("wraps", !!problem);
    if (problem) box.append(" · ", el("span", "warn", problem));
  };
  sub("#usageAlertSub", t("A notification when a 5-hour, weekly or monthly window reaches this share used, once each time it runs"));
  sub("#balanceAlertSub", t("A notification when a balance falls to this amount, in its own currency or credits, once until it is topped up"));
  sub("#resetReminderSub", t("A notification this long before a weekly or monthly window renews with under 85% of it used, or before unused resets expire"));
  const field = (box, value, label, unit, ok, save) => {
    box.replaceChildren();
    if (value) {
      const i = input(String(value), "", "number");
      i.className = "at num";
      i.inputMode = "decimal";
      i.setAttribute("aria-label", label);
      blurOnEnter(i);
      i.onchange = () => {
        const n = Number(i.value);
        if (!ok(n)) { i.value = String(value); return; }
        if (n !== value) save(n);
      };
      box.append(i);
      if (unit) box.append(el("span", "unit", unit));
    }
    return box;
  };
  field($("#usageAlertSegs"), s.usageAlert || 0, t("Share used"), "%", (n) => Number.isInteger(n) && n >= 1 && n <= 100,
    (n) => savePrefs({ ...keep, usageAlert: n }))
    .append(segs([["off", t("Off")], ["on", t("On")]], s.usageAlert ? "on" : "off", (v) => savePrefs({ ...keep, usageAlert: v === "on" ? s.usageAlert || 80 : 0 })));
  field($("#balanceAlertSegs"), s.balanceAlert || 0, t("Amount"), "", (n) => Number.isFinite(n) && n > 0,
    (n) => savePrefs({ ...keep, balanceAlert: n }))
    .append(segs([["off", t("Off")], ["on", t("On")]], s.balanceAlert ? "on" : "off", (v) => savePrefs({ ...keep, balanceAlert: v === "on" ? s.balanceAlert || 5 : 0 })));
  // the reset reminder (#720): Off, or how many hours before
  const hours = [12, 24, 48];
  const r = s.resetReminder || 0;
  const opts = [["0", t("Off")], ...hours.map((h) => [String(h), t("{n} h before", { n: h })])];
  if (r && !hours.includes(r)) opts.push([String(r), t("{n} h before", { n: r })]);
  $("#resetReminderSegs").replaceChildren(segs(opts, String(r), (v) => savePrefs({ ...keep, resetReminder: Number(v) })));
  // a long task done (itieniu on X): Off, or how long a turn ran, in seconds
  sub("#turnDoneSub", t("A notification when Claude Code, Codex, OpenCode or another agent going through magpie finishes a task that ran at least this long"));
  const mins = [1, 3, 10];
  const d = s.turnDoneAlert || 0;
  const turnOpts = [["0", t("Off")], ...mins.map((m) => [String(m * 60), t("{n} min", { n: m })])];
  if (d && !mins.some((m) => m * 60 === d)) turnOpts.push([String(d), d % 60 ? t("{n} s", { n: d }) : t("{n} min", { n: d / 60 })]);
  $("#turnDoneSegs").replaceChildren(segs(turnOpts, String(d), (v) => savePrefs({ ...keep, turnDoneAlert: Number(v) })));
  magpieCore.barkPaint ? magpieCore.barkPaint(s) : loadAsset("bark.js").then(() => magpieCore.barkPaint(prefs || s), statusErr);
}

// AGENT_PREFS: an agent's own settings rows, by its id (openAgentPrefs)
const AGENT_PREFS = {
  codex: ["codexAgentsV1Row", "codexOpenRow", "codexSubagentModelRow", "codexServiceTierRow", "codexClientRow", "fullContextRow", "codexAsyncRow", "codexTitlesRow", "codexDescriptionsRow", "codexPredictionsRow", "codexSuggestionsRow", "codexAutoReviewRow"],
  claude: ["fullContextRow"],
  grok: ["fullContextRow"],
};
const agentPrefsOf = (a) => gatewayMode ? null : AGENT_PREFS[a.id] || (a.telemetry || a.fields.length ? [] : null);

// telemetryRow: the agent's own telemetry off in its config (OipsAnthony on X)
function telemetryRow(a) {
  const st = a.telemetry;
  const row = el("div", "row pref ag-telemetry");
  const who = el("div", "who");
  who.append(el("div", "name", t("Telemetry")));
  who.title = t("Written in {file}: {keys}", { file: st.file, keys: (st.keys || []).join(", ") });
  if (st.error) who.append(el("div", "sub", t("{file} couldn't be read", { file: st.file })));
  else if (st.all) who.append(el("div", "sub", st.allError || t("Off for all agents in Settings › Privacy")));
  else if (st.off && st.own?.length) who.append(el("div", "sub", t("Turned off in your own config too: {keys}", { keys: st.own.join(", ") })));
  const again = () => {
    const now = state.agents.find((x) => x.id === a.id);
    if (now?.telemetry && row.isConnected) row.replaceWith(telemetryRow(now));
    if (view === "agents") renderAgents();
  };
  const box = segs([["off", t("Off")], ["on", t("On")]], st.off ? "off" : "on", (v) => {
    if ((v === "off") === !!st.off) return;
    api("agents/telemetry/" + a.id, { off: v === "off" }).then((ns) => {
      state = ns;
      status(t("Takes effect when {agent} next starts", { agent: a.name }), "ok");
      again();
    }, (e) => { status(t(e.message), "err"); again(); });
  });
  if (st.error || st.all) for (const b of box.querySelectorAll("button")) b.disabled = true;
  row.append(who, box);
  return row;
}
const PREFS_GLYPH = "M2.75 4.75h10.5M2.75 11.25h10.5M5.75 3.25v3M10.25 9.75v3";
let agentPrefRowEls = null;
// an agent's own Long conversations, under every agent's (agentcompact.js)
const agentCompactIn = (list, ids, a) => magpieCore.agentCompactFill ? magpieCore.agentCompactFill(list, a, ids) : loadAsset("agentcompact.js").then(() => magpieCore.agentCompactFill(list, a, ids), () => {});
// homeAgentPrefRows: the rows a sheet took back in the page
function homeAgentPrefRows() {
  const box = $("#agentPrefRows");
  agentPrefRowEls ||= [...box.children];
  for (const r of agentPrefRowEls) if (!r.isConnected) box.append(r);
}

// openAgentPrefs: the agent's own settings in a sheet, as the Manage
// agents one opens; the settings read first, so it opens on what is set
async function openAgentPrefs(a) {
  const ids = agentPrefsOf(a);
  if (!ids) return;
  try { await loadSettings(); } catch (e) { return statusErr(e); }
  homeAgentPrefRows();
  const ed = el("div", "editor agent-prefs");
  const head = el("div", "ehead");
  head.append(el("b", "", t("{agent} settings", { agent: a.name })));
  const list = el("div", "list prefs");
  for (const id of ids) list.append($("#" + id));
  agentCompactIn(list, ids, a);
  if (a.telemetry) list.append(telemetryRow(a));
  const bar = el("div", "bar");
  const done = el("button", "primary", t("Done"));
  done.type = "button";
  done.onclick = () => closeConfirmAsk();
  bar.append(el("span", "grow"), done);
  ed.append(head, list, bar);
  confirmAsk = ed;
  openModal(ed);
  // an opened row it took them from has them back once the sheet is shut
  const m = $("#modal"), back = new MutationObserver(() => {
    if (!m.hidden && m.firstElementChild.contains(ed)) return;
    back.disconnect();
    homeAgentPrefRows();
    if (agentExpanded) renderAgents();
  });
  back.observe(m, { attributes: true, attributeFilter: ["hidden"], childList: true, subtree: true });
}

// renderAgentPrefs draws those rows, wherever they are: the sheet's
// controls are the ones Settings had, written the same way
function renderAgentPrefs() {
  const s = prefs;
  if (!s) return;
  homeAgentPrefRows();
  // what each row does, in its tooltip (#2120)
  for (const [row, en] of [
    ["#codexClientRow", "Which Codex requests to your ChatGPT accounts say they come from: the CLI or the desktop app"],
    ["#codexServiceTierRow", "Every request Codex sends goes at this tier, whatever /fast is set to in Codex; Ultrafast goes as Fast where the plan has none"],
    ["#codexTitlesRow", "Names each thread in a hidden request of its own; same as the session, it goes on the session’s model, as Codex sends it when that is one of Codex’s own"],
    ["#codexDescriptionsRow", "Writes each thread’s short description in a hidden request of its own; same as the session, it goes on the session’s model, as Codex sends it when that is one of Codex’s own"],
    ["#codexPredictionsRow", "Guesses your next message for the composer, reading the whole conversation again each time; same as the session, it goes on the session’s model"],
    ["#codexSuggestionsRow", "Finds prompts for Codex’s home page in the background, reading the project and connected apps, then checks them for safety; Codex’s own pick falls back to the provider’s default model, often auto. Turn them off in Codex: Settings › Configuration › Homepage suggestions"],
    ["#codexAutoReviewRow", "Decides an approval in your place when Codex’s approvals are on auto-review; Codex’s own pick is codex-auto-review, else the conversation’s model at low effort; on a ChatGPT Free plan, where codex-auto-review isn’t free, unset follows the session"],
  ]) $(row + " .who").title = t(en);
  // multi-agent V1 (#141); Codex's own multi_agent_v2 wins, said in the row
  const v1Warn = $("#codexAgentsV1Warn");
  v1Warn.hidden = !s.notice;
  v1Warn.textContent = s.notice ? tNotice(s.notice) : "";
  $("#codexAgentsV1Segs").replaceChildren(segs([["off", t("Off")], ["on", t("On")]], s.codexAgentsV1 ? "on" : "off", (v) =>
    writingPrefs(api("settings/codex-agents-v1", { on: v === "on" })).then((ns) => { prefs = ns; renderSettings(); if (ns.notice) status(tNotice(ns.notice), "warn", 9000); }).catch(settingsErr)));
  // Long conversations (X: Chen; #876)
  const setCompact = (body) => prefWrite(api("settings/full-context", body));
  const at = contextsText({ "*": s.compactAt || 272000 });
  const compactSegs = segs([["off", t("Compact at {n}", { n: at.toUpperCase() })], ["on", t("Full window")]], s.fullContext ? "on" : "off", (v) => setCompact({ on: v === "on" }));
  const compactNum = input(s.compactAt ? at : "", "272k");
  compactNum.className = "words compact-num";
  compactNum.hidden = !!s.fullContext;
  compactNum.title = t("Compact at");
  compactNum.setAttribute("aria-label", t("Compact at"));
  compactNum.onchange = () => {
    const r = parseContexts(compactNum.value);
    const n = r.map?.["*"] || 0;
    if (r.error || Object.keys(r.map).some((k) => k !== "*")) return status(t("Compact at: {v} is not a number of tokens like 272k", { v: compactNum.value.trim() }), "err");
    setCompact({ on: false, at: n });
  };
  const compactRow = el("div", "compact-at");
  compactRow.append(compactSegs, compactNum);
  const hb = el("div", "", compactRow), cw = s.codexWindow, hd = (n) => hb.appendChild(el("div", "compact-held", n));
  if (s.codexCompactKeys) hd(el("span", "", t("Codex's config.toml sets {keys}, read before Long conversations", { keys: s.codexCompactKeys }))).appendChild(el("button", "text", t("Take it out"))).onclick = () => prefWrite(api("settings/codex-compact-held/drop", {}));
  if (cw) hd(t("Codex compacts {model} at 90% of its {n} window, before Long conversations; set a larger one in its provider's Context window", cw));
  $("#fullContextSegs").replaceChildren(hb);
  // Codex's background compaction (#2490): [features.async_compaction] and
  // its threshold, written where magpie routes Codex (codex_async.go)
  const setAsync = (body) => prefWrite(api("settings/codex-async-compact", body));
  const asyncSegs = segs([["off", t("Off")], ["on", t("On")]], s.codexAsyncCompact ? "on" : "off", (v) => setAsync({ on: v === "on" }));
  const asyncNum = input(s.codexAsyncCompactPercent ? s.codexAsyncCompactPercent + "%" : "", "65%");
  asyncNum.className = "words compact-num";
  asyncNum.hidden = !s.codexAsyncCompact;
  asyncNum.title = t("Background compaction at");
  asyncNum.setAttribute("aria-label", t("Background compaction at"));
  asyncNum.onchange = () => {
    const v = asyncNum.value.trim().replace(/\s*%$/, "");
    const n = v === "" ? 0 : Number(v);
    if (!Number.isInteger(n) || n < 0 || n > 100) return status(t("Background compaction at: {v} is not a percent from 1 to 100", { v: asyncNum.value.trim() }), "err");
    setAsync({ on: true, percent: n });
  };
  const asyncRow = el("div", "compact-at");
  asyncRow.append(asyncSegs, asyncNum);
  // a Codex here before 0.163, or of no known version (codexAsyncHeld)
  const held = s.codexAsyncCompact && s.codexAsyncHeld || [], box = el("div");
  box.append(asyncRow);
  if (held.length) box.append(el("div", "hint codex-async-held", magpieCore.codexHeld(held)));
  $("#codexAsyncSegs").replaceChildren(box);
  renderCodexServiceTier(s);
  renderCodexClient(s);
  renderCodexOpen(s);
  renderCodexTitles(s);
  renderCodexDescriptions(s);
  renderCodexPredictions(s);
  renderCodexSuggestions(s);
  renderCodexAutoReview(s);
  renderCodexSubagentModel();
}

// renderAgentPrefLinks: Settings' search finding the settings an agent's sheet holds
function renderAgentPrefLinks() {
  const box = $("#agentPrefLinks");
  box.replaceChildren();
  homeAgentPrefRows();
  // Long conversations stays in Settings with no agent here to hold it (Linka)
  const loose = $("#fullContextRow");
  if (!state.agents.some((a) => agentPrefsOf(a)?.includes(loose.id))) box.before(loose);
  else if (loose.parentElement === box.parentElement) $("#agentPrefRows").append(loose);
  for (const r of agentPrefRowEls) {
    const agents = state.agents.filter((a) => agentPrefsOf(a)?.includes(r.id));
    if (!agents.length || (r.id === "codexSubagentModelRow" && r.hidden)) continue;
    const row = el("div", "row pref agent-pref-link");
    const who = el("div", "who");
    const name = r.querySelector(".name");
    const n = el("div", "name", name.textContent);
    n.dataset.en = name.dataset.en || name.textContent;
    who.append(n);
    who.append(el("div", "sub", t("In {agent}'s settings, on the Agents page", { agent: agents.map((a) => a.name).join(", ") })));
    // the row's own line, unshown, is searched as well
    const sub = r.querySelector(".sub:not(.err)");
    if (sub) {
      const says = el("span", "", sub.textContent);
      says.hidden = true;
      says.dataset.en = sub.dataset.en || sub.textContent;
      who.append(says);
    }
    const go = el("button", "text", t("Open"));
    go.type = "button";
    go.onclick = async () => { if (await show("agents") !== false) openAgentPrefs(agents[0]); };
    row.append(who, go);
    box.append(row);
  }
}

// modelOpt is a Settings model picker's row: a routing group (no provider
// of its own) goes with the others, as in an agent's picker.
function modelOpt(x) {
  return { value: x.id, label: x.name || x.id, note: x.providerName, icon: x.icon, group: x.provider ? x.providerName : ROUTING_GROUPS, ref: x.id };
}

// a model id as "Name · Provider", else as is
const namedIn = (models) => (id) => {
  const m = models.find((x) => x.id === id);
  return m ? `${m.name || m.id} · ${m.providerName}` : id;
};
// the button a preference's row picks its value with, named for readers
function condButton(aria) {
  const b = el("button", "rt-cond on");
  b.type = "button";
  b.setAttribute("aria-label", t(aria));
  return b;
}

// codexPick is the picker for the model one of Codex's side requests goes
// on: the first options (as Codex sends it, off, the session's) or a model
// of magpie's, posted to settings/<path>
function codexPick(s, key, aria, path, first) {
  const models = s.titleModels || [];
  const v = s[key] || "";
  const o = first.find((x) => x.value === v);
  const b = condButton(aria);
  if (o) b.append(...(o.icon ? [icon(o.icon)] : []), el("span", "", o.label));
  else b.append(icon(models.find((x) => x.id === v)?.icon || "generic"), el("span", "", namedIn(models)(v)));
  b.onclick = (ev) => openPicker({ id: "", name: "", fields: [] }, { key, label: "model", value: v, options: [...first, ...models.map(modelOpt)],
  onPick: (id) => {
    if (id === v) return;
    prefWrite(api("settings/" + path, { model: id }));
  } }, b, ev);
  $("#" + key + "Pick").replaceChildren(b);
}

// descriptions, predictions and titles: as Codex sends it, off, or a model
const codexSidePick = (s, key, aria, none, path) => codexPick(s, key, aria, path, [
  { value: "", label: t(SAME_SESSION), note: t("as Codex sends them when the session is on Codex’s own model"), icon: "generic", reset: true },
  { value: "off", label: t("Off"), note: t(none), reset: true }]);

// suggestions and auto-review: Codex's own pick unless one is set here
const codexOwnPick = (s, key, aria, path, more = []) => codexPick(s, key, aria, path, [
  { value: "", label: t("Codex’s own pick"), note: t("as Codex picks it"), icon: "openai", reset: true }, ...more]);

// Codex's service tiers, its own names (JackyFill on X)
const CODEX_TIERS = [
  { v: "", name: "As Codex asks", note: "/fast in Codex" },
  { v: "default", name: "Standard", note: "" },
  { v: "priority", name: "Fast", note: "priority" },
  { v: "ultrafast", name: "Ultrafast", note: "ultrafast" },
];
function renderCodexServiceTier(s) { codexMenuPick(CODEX_TIERS, s.codexServiceTier, "Codex service tier", "codexServiceTier", "tier"); }

// a Codex row's button: the choice made, and the app's menu to change it,
// posted on its own to settings/<path> as {<field>: value}
function codexMenuPick(opts, v, label, key, field) { $("#" + key + "Pick").replaceChildren(codexMenuBtn(opts, v, label, key, field)); }
function codexMenuBtn(opts, v, label, key, field, done) {
  const cur = opts.find((o) => o.v === (v || "")) || opts[0];
  const b = condButton(label);
  b.append(t(cur.name));
  b.setAttribute("aria-haspopup", "menu");
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, opts, cur.v, (x) => x !== cur.v && prefWrite(api("settings/" + key.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase()), { [field]: x })).then(done), label, "sess-menu");
  };
  return b;
}

// the Codex magpie presents to ChatGPT (ouhthuo on X)
const CODEX_CLIENTS = [{ v: "", name: "Codex CLI" }, { v: "desktop", name: "Codex Desktop" }];
function renderCodexClient(s) { codexMenuPick(CODEX_CLIENTS, s.codexClient, "Codex client", "codexClient", "client"); }

// what Codex's Open button opens (Yink88564391 on X)
const CODEX_OPENS = [{ v: "", name: "Automatic" }, { v: "app", name: "Codex app" }, { v: "terminal", name: "Terminal" }];
function renderCodexOpen(s) { codexMenuPick(CODEX_OPENS, s.codexOpen, "Open Codex with", "codexOpen", "open"); }

// Codex's descriptions: as sent, off, or a model
function renderCodexDescriptions(s) { codexSidePick(s, "codexDescriptions", "Codex thread descriptions", "no description, nothing sent", "codex-descriptions"); }

// Codex's next-message guesses (#1970)
function renderCodexPredictions(s) { codexSidePick(s, "codexPredictions", "Codex composer predictions", "no prediction, nothing sent", "codex-predictions"); }

// Codex's thread titles (#705)
function renderCodexTitles(s) { codexSidePick(s, "codexTitles", "Codex thread titles", "no title, nothing sent", "codex-titles"); }

// the model the Codex app's prompt suggestions go on (@0xcb198609 on X);
// Codex's own setting turns them off, said in the row's tooltip
function renderCodexSuggestions(s) { codexOwnPick(s, "codexSuggestions", "Codex prompt suggestions", "codex-suggestions"); }

// Codex's auto-review model (#938)
function renderCodexAutoReview(s) {
  codexOwnPick(s, "codexAutoReview", "Codex auto-review model", "codex-auto-review", [{ value: "session", label: t(SAME_SESSION), icon: "generic" }]);
}

// Codex's subagent model: the card's field, as a row
function renderCodexSubagentModel() {
  homeAgentPrefRows();
  const row = $("#codexSubagentModelRow");
  if (!row) return;
  const a = state.agents.find((x) => x.id === "codex");
  const f = a?.fields?.find((x) => x.label === SUB_MODEL);
  row.hidden = gatewayMode || !f || (!f.options.length && !f.value);
  if (row.hidden) return;
  const said = codexSubSaid(a, f);
  const main = a.fields.find((x) => x.key === "model");
  const b = condButton("Codex subagent model");
  const own = f.value && f.value !== CODEX_SUB_LEAD;
  b.append(icon((own ? optionFor(f, f.value)?.icon : main && optionFor(main, main.value)?.icon) || "generic"), el("span", "", own ? optNamed(optionFor(f, f.value), f.value) : said.name));
  b.onclick = (ev) => openPicker(a, f, b, ev);
  $("#codexSubagentModelPick").replaceChildren(b);
  b.title = said.line;
  row.querySelector(".who").title = row.querySelector(".sub").textContent = said.line;
}

// renderImages: the model that describes images to a model that can't see
// them — the one magpie picks, one named, or none, and then such an image
// is turned away.
function renderImages(s, keep) {
  const box = $("#imagesList");
  box.replaceChildren();
  const models = s.visionModels || [];
  const named = namedIn(models);
  const r = el("div", "row pref");
  const who = el("div", "who");
  const v = s.vision || "";
  who.append(el("div", "name", t("Image recognition")), el("div", "sub",
    v === "off" ? t("A model that can't see images is sent none: a request with one in its latest message is turned away")
    : t("When the model in use can't see images, this one describes them to it, once for each image")));
  const b = el("button", "rt-cond on");
  const icOf = (id) => models.find((x) => x.id === id)?.icon;
  // the model picked here that magpie can't find any more is said, with
  // what describes in its place, not shown as if it were in use
  const gone = v && v === s.visionMissing;
  if (v === "off") b.append(el("span", "", t("Off")));
  else if (gone) b.append(icon("generic"), el("span", "", v + " · " + t("missing")));
  else if (v) b.append(icon(icOf(v) || "generic"), el("span", "", named(v)));
  else {
    if (s.visionAuto) b.append(icon(icOf(s.visionAuto) || "generic"));
    b.append(el("span", "", s.visionAuto ? t("Automatic") + " · " + named(s.visionAuto) : t("Automatic") + " · " + t("no model that sees")));
  }
  if (gone) who.append(el("div", "sub err vision-missing", s.visionAuto
    ? t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. {auto}, the automatic choice, describes images in its place. Pick another model here.", { model: v, auto: named(s.visionAuto) })
    : t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. No other model sees, so images are turned away. Pick another model here.", { model: v })));
  // a custom provider's model nothing says takes images isn't offered: say
  // where it is marked, by the editor's own words (nexnull on Discord)
  const notMarked = s.visionNotMarked || [];
  if (v !== "off") who.append(...libWay("magpie-vision", t("Give agents Magpie Image Recognition…"), "vision-mcp-lib"));
  if (notMarked.length && v !== "off") who.append(el("div", "sub vision-not-marked", t("Models of {providers} aren’t listed until marked in their provider’s {names} › {images}",
    { providers: notMarked.join(", "), names: t("Model settings"), images: t("Accepts images") })));
  b.onclick = (ev) => openPicker({ id: "", name: "", fields: [] }, { key: "vision", label: "model", value: v, options: [
    { value: "", label: t("Automatic"), note: s.visionAuto ? named(s.visionAuto) : t("no model that sees"), reset: true },
    { value: "off", label: t("Off"), note: t("images turned away"), reset: true },
    ...models.map(modelOpt)],
  onPick: (id) => { if (id !== v) savePrefs({ ...keep, vision: id }); } }, b, ev);
  const val = el("div", "val");
  val.append(b);
  if (v !== "off") sideEffortChip(val, s.visionEfforts, s.visionEffort || "", s.visionEffortNow, "vision-effort",
    "the least it has", (e) => savePrefs({ ...keep, visionEffort: e }));
  r.append(who, val);
  box.append(r);
  renderImageGen(s, keep, box);
  mcpRows(s, box);
}

// libWay: a row's way to give agents magpie's own server name in the
// Library, or to turn it on; none in gateway mode (#2091, matrix0487)
function libWay(name, label, cls) {
  if (gatewayMode) return [];
  const libOff = featuresOff.has("library");
  const go = el("button", "link " + cls, libOff ? t("Turn on the Library") : label);
  go.type = "button";
  go.onclick = async () => {
    if (!libOff) {
      if (await show("library") !== false) magpie.call("library", "server", name);
      return;
    }
    go.disabled = true;
    try {
      const next = await api("plugins/builtin", { id: "library", on: true });
      if (state.settings) state.settings.builtins = next;
      applyFeatures(next);
      status(t("The Library is on"), "ok", 1500);
      renderSettings();
    } catch (err) {
      go.disabled = false;
      status(t(err.message), "err");
    }
  };
  const line = el("div", "sub lib-way");
  line.append(go);
  return [line];
}

// renderImageGen: the model magpie's generate_image tool draws with — the
// one magpie picks, one named, or none — and where agents are given the tool.
function renderImageGen(s, keep, box) {
  const models = s.imageGenModels || [];
  const named = namedIn(models);
  const icOf = (id) => models.find((x) => x.id === id)?.icon;
  const v = s.imageGen || "";
  // a pick that stands for a listed model shows as it, and is kept as saved
  // until another is picked: a ChatGPT account's gpt-image-2.5 is its one
  // GPT Image, as the backend draws the same for any name (#1865)
  const shown = s.imageGenShown || v;
  // a picked model magpie can't find any more is said, as Image recognition's
  const gone = v && v === s.imageGenMissing;
  const r = el("div", "row pref");
  r.id = "imageGenRow";
  const who = el("div", "who");
  // the Library gives agents the tool, and can be off (#2091, nailuoGG)
  const libOff = featuresOff.has("library");
  const sub = el("div", "sub wraps",
    v === "off" ? t("Agents given Magpie Image can't generate images or videos: the tool says it is off")
    : gatewayMode ? t("The model the Image generation MCP server below draws with, for the agents that add it; images come back in their answer")
    : libOff ? t("The model Magpie Image draws with. Agents get the Magpie Image tool from the Library, which is turned off in Plugins › Built-in; images are saved in their project")
    : t("The model Magpie Image draws with. Agents get the Magpie Image tool from the Library; images are saved in their project"));
  who.append(el("div", "name", t("Image generation")), sub);
  if (v !== "off") who.append(...libWay("magpie-image", t("Give agents Magpie Image…"), "image-gen-tool"));
  // ChatGPT's images backend picks the model itself, so its one entry says
  // so where it draws, picked or automatic (#1865)
  const draws = v === "off" || gone ? "" : v ? shown : s.imageGenAuto;
  if (models.find((x) => x.id === draws)?.vendorPicks) who.append(el("div", "sub image-gen-vendor", t("ChatGPT's image backend picks the GPT Image version itself and doesn't say which; to choose one, use an OpenAI API key")));
  // a pick unticked in its provider's editor since still draws, and says so
  if (s.imageGenHidden && !gone && v !== "off") who.append(el("div", "sub image-gen-hidden", t("{model}, picked here, is unticked in its provider's Image models: it still draws, but leaves this list once another is picked. Tick it there to keep it listed.", { model: named(shown) })));
  if (gone) who.append(el("div", "sub err image-gen-missing", s.imageGenAuto
    ? t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. {auto}, the automatic choice, draws in its place. Pick another model here.", { model: v, auto: named(s.imageGenAuto) })
    : t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. No other model draws, so a request that names no model is turned away. Pick another model here.", { model: v })));
  const b = el("button", "rt-cond on");
  if (v === "off") b.append(el("span", "", t("Off")));
  else if (gone) b.append(icon("generic"), el("span", "", v + " · " + t("missing")));
  else if (v) b.append(icon(icOf(shown) || "generic"), el("span", "", named(shown)));
  else {
    if (s.imageGenAuto) b.append(icon(icOf(s.imageGenAuto) || "generic"));
    b.append(el("span", "", s.imageGenAuto ? t("Automatic") + " · " + named(s.imageGenAuto) : t("Automatic") + " · " + t("no model that draws")));
  }
  // a routing group (no provider of its own) goes with the others, as in
  // an agent's picker, not in a group of its own with its own rail button
  const opt = (x) => ({ value: x.id, label: x.name || x.id, note: x.vendorPicks ? x.providerName + " · " + t("ChatGPT picks the model") : x.providerName, icon: x.icon, group: x.provider ? x.providerName : ROUTING_GROUPS, ref: x.id });
  b.onclick = (ev) => openPicker({ id: "", name: "", fields: [] }, { key: "imageGen", label: "model", value: shown, options: [
    { value: "", label: t("Automatic"), note: s.imageGenAuto ? named(s.imageGenAuto) : t("no model that draws"), reset: true },
    { value: "off", label: t("Off"), note: t("no images generated"), reset: true },
    ...models.map(opt)],
  onPick: (id) => { if (id !== shown) savePrefs({ ...keep, imageGen: id }); } }, b, ev);
  const val = el("div", "val");
  val.append(b);
  r.append(who, val);
  box.append(r);
  // Video generation's row (#1399), drawn by videogen.js, and Image
  // resolution's after it (skingstyle48487 on X)
  if (v !== "off") {
    const vr = el("div", "row pref");
    box.append(vr);
    if (magpieCore.videoGenFill) magpieCore.videoGenFill(vr, s, keep);
    else { vr.hidden = true; loadAsset("videogen.js").then(() => magpieCore.videoGenFill(vr, s, keep), () => {}); }
  }
  // how long a vendor is given to draw an image and send it: 5 minutes
  // unless set, as a slow image endpoint needs more (neighbads on X)
  box.append(waitRow("imageTimeoutRow", t("Image generation timeout"), t("How long a provider is given to draw an image and send it, before the request is given up. A slow image endpoint may need longer"),
    [5, 10, 15, 30, 60], s.imageTimeout > 0 ? s.imageTimeout : 5, "{n} min", (n) => savePrefs({ ...keep, imageTimeout: n })));
}

// segRow: a Settings row, its name and sub, and segs of items at cur
function segRow(id, name, sub, items, cur, pick, cls = "sub wraps") {
  const r = el("div", "row pref"), who = el("div", "who"), val = el("div", "val");
  r.id = id;
  who.append(el("div", "name", name), el("div", cls, sub));
  val.append(segs(items, cur, pick));
  r.append(who, val);
  return r;
}
// waitRow: a segRow of how long something is given, ns (in unit) offered,
// and cur too when set by hand in settings.json
function waitRow(id, name, sub, ns, cur, unit, pick) {
  return segRow(id, name, sub, [...new Set([...ns, cur])].map((n) => [String(n), t(unit, { n })]), String(cur), (v) => pick(Number(v)));
}

// mcpAddress: where one of the gateway's own MCP servers is, at path. A
// page other machines open (magpie web) shows MAGPIE_PUBLIC_URL's (#1551).
function mcpAddress(s, path) {
  return (self.mcpBase?.(s) || (web && s.publicURL) || s.gateway || providers?.gateway?.url || `http://127.0.0.1:${s.port || 3425}`).replace(/\/+$/, "") + path;
}

// sideEffortChip: beside a model magpie asks on its own (Image
// recognition's, the searcher's), how hard it thinks (MOMO on Discord,
// "外置模型能不能提供思考深度选项"): only the levels that model has, and
// Default, which leaves it as magpie asks it (dflt says how). Nothing is
// shown for a model whose levels aren't known.
function sideEffortChip(val, levels, saved, now, cls, dflt, save) {
  if (!levels?.length) return;
  const b = el("button", "rt-cond on side-effort " + cls);
  b.type = "button";
  menuOpener(b);
  const shown = saved ? now || saved : "";
  b.setAttribute("aria-label", t("Thinking") + ": " + (shown ? t(shown) : t("Default")));
  b.title = t("How hard this model thinks");
  b.append(effortIcon({ options: levels.map((l) => ({ value: l })), value: shown }), el("span", "", shown ? t(shown) : t("Default")));
  b.onclick = (e) => {
    e.stopPropagation();
    if (protoMenu?.anchor === b) { closeProtoMenu(); return; }
    openProtoMenu(b, [{ v: "", name: "Default", note: dflt }, ...levels.map((l) => ({ v: l, name: l, note: "" }))], shown,
      (e) => { if (e !== saved) save(e); }, "Thinking", "side-effort-menu", "right");
  };
  val.classList.add("with-effort");
  val.append(b);
}

// a reply's model (replyModel): asked for, the member (#822), or the vendor's (ZoeCats)
const REPLY_MODELS = [
  ["", "The model asked for", "The group, alias or provider/model the agent asked for. A reply the vendor named as asked keeps the vendor's name"],
  ["member", "The member that answered", "magpie's provider/model that answered (workbuddy/glm-5.3-flash), for every agent, groups included"],
  ["vendor", "The vendor's own name", "As the vendor wrote it (glm-5.3-flash-202606), for every agent, groups included"],
];
function replyModelRow(s, keep) {
  const r = el("div", "row pref"), who = el("div", "who"), val = el("div", "val"), n = t("Model name in replies");
  r.id = "replyModelRow";
  who.append(el("div", "name", n), el("div", "sub", t("What a reply's model says when the request went out under another name than the agent asked for. The X-Magpie-Model header names the member to every agent, and a request's X-Magpie-Response-Model (asked, member or vendor) picks for itself")));
  const cur = REPLY_MODELS.find(([v]) => v === (s.replyModel || "")) || REPLY_MODELS[0], b = el("button", "sess-pick reply-model");
  b.type = "button";
  b.title = n;
  menuOpener(b);
  b.append(el("span", "", t(cur[1])), svg(CHEV, 11, 1.6));
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, REPLY_MODELS.map(([v, name, note]) => ({ v, name, note })), cur[0], (v) => v !== cur[0] && savePrefs({ ...keep, replyModel: v }), "Model name in replies", "sess-menu", "right");
  };
  val.append(b);
  r.append(who, val);
  return r;
}
// renderReplies: a reply's model name, and how replies are kept going
function renderReplies(s, keep) {
  const box = $("#replyList");
  box.replaceChildren();
  const onOff = [["off", t("Off")], ["on", t("On")]];
  const r = replyModelRow(s, keep);
  // #1359
  const l = segRow("loopGuardRow", t("Stop looping replies"),
    t("A reply whose reasoning or text goes round the same few lines is ended with an error the agent can retry, not left to run to its output limit"),
    onOff, s.noLoopGuard ? "off" : "on", (v) => savePrefs({ ...keep, noLoopGuard: v === "off" }));
  // #248
  const counts = [["0", t("Never ask again")], ["1", "1"], ["2", "2"], ["3", "3"]];
  const n = s.refusalRetries == null || s.refusalRetries < 0 ? "" : String(s.refusalRetries);
  if (n && !counts.some(([id]) => id === n)) counts.push([n, n]); // set by hand in settings.json
  const f = segRow("refusalRetriesRow", t("Ask again after a refusal"),
    t("When a vendor's safety filter refuses a request before anything is said, how many more accounts or routing group members are asked. Never ask again hands the refusal straight back: Claude Code then switches to its own fallback model, as it does on Anthropic's API"),
    [...counts, ["", t("All")]], n, (v) => savePrefs({ ...keep, refusalRetries: v === "" ? null : Number(v) }));
  // #5371
  const ra = s.retryAfterCap > 0 ? String(s.retryAfterCap) : "", waits = [60, 300, 900].map((n) => [String(n), t("{n} min", { n: n / 60 })]);
  if (ra && !waits.some(([id]) => id === ra)) waits.push([ra, t("{n} s", { n: ra })]);
  const a = segRow("retryAfterCapRow", t("Longest wait an agent is told"),
    t("When a limit has every account resting, an agent is told when to ask again, which can be hours away. A shorter wait lets an agent with its own fallback models move on sooner. The accounts rest as long either way"),
    [...waits, ["", t("No limit")]], ra, (v) => savePrefs({ ...keep, retryAfterCap: v === "" ? null : Number(v) }));
  // #2934
  const k = waitRow("classifyTimeoutRow", t("Intent classifier timeout"), t("How long a routing group's classifier is given to say which intent a turn is. The turn waits for it before it goes anywhere, and past it goes on without its answer. A slow classifier may need longer"),
    [8, 15, 30, 60], s.classifyTimeout > 0 ? s.classifyTimeout : 15, "{n} s", (n) => savePrefs({ ...keep, classifyTimeout: n }));
  box.append(r, l);
  $("#routeList").replaceChildren(f, a, k, $("#busyLoadRow"), $("#contextCapRow"));
}

// renderDisabledModels: models turned off for every request (#1867), a row per
// pattern; its writes go one after another (disabledSaves)
let disabledSaves = Promise.resolve();
function renderDisabledModels(s) {
  const box = $("#disabledModelsList");
  if (!box) return;
  const list = s.disabledModels || [];
  const save = (next) => (disabledSaves = disabledSaves.then(() => writingPrefs(api("settings/disabled-models", { models: next }))
    .then((ns) => { prefs = ns; renderSettings(); })
    .catch(settingsErr)));
  const add = el("div", "row pref");
  add.id = "disabledAddRow";
  const who = el("div", "who");
  who.append(el("div", "name", t("Disable a model")),
    el("div", "sub wraps", t("A disabled model is refused on every route through magpie (a request, a session, a routing group, a fallback, a sub-agent, a decision model) and left out of magpie's lists and agents' pickers. Only requests through magpie are covered. Type a pattern such as *fable* to disable every model it matches")));
  const val = el("div", "val");
  const b = pick?.anchor?.id === "disabledAdd" ? pick.anchor : el("button", "text action", t("Disable…"));
  b.type = "button";
  b.id = "disabledAdd";
  const models = (s.titleModels || []).filter((x) => x.provider);
  // several at once, ticked or not (char1es_lu on X)
  b.onclick = (ev) => {
    let have = [...list];
    const at = (id) => have.findIndex((p) => p.toLowerCase() === String(id).toLowerCase());
    const own = (id) => ({ value: id, label: id, group: "" });
    const options = models.map(modelOpt);
    for (const p of [...have].reverse()) if (!options.some((o) => o.value.toLowerCase() === p.toLowerCase())) options.unshift(own(p));
    openPicker({ id: "", name: "", fields: [] }, { key: "disabledModels", label: "model", value: "", multi: true,
      options, picked: (id) => at(id) >= 0,
      onPick: (id) => {
        id = String(id || "").trim();
        if (!id) return;
        const i = at(id);
        have = i >= 0 ? have.filter((_, j) => j !== i) : [...have, id];
        if (i < 0 && pick && !pick.options.some((o) => o.value === id)) pick.options.unshift(own(id));
        save(have);
      } }, b, ev);
  };
  val.append(b);
  if (list.length > 1) {
    const all = el("button", "text", t("Enable all"));
    all.type = "button";
    all.id = "disabledEnableAll";
    all.onclick = () => save([]);
    val.append(all);
  }
  add.append(who, val);
  const rows = list.map((pat) => {
    const r = el("div", "row pref disabled-model");
    r.dataset.pattern = pat;
    const w = el("div", "who");
    const hits = (s.disabledHits || {})[pat] || [];
    const sub = hits.length
      ? t("Matches {n}: {list}", { n: hits.length, list: hits.slice(0, 4).join(", ") + (hits.length > 4 ? ", …" : "") })
      : t("Matches no model now; it is refused if one appears");
    w.append(el("div", "name", pat), el("div", "sub wraps", sub));
    const v = el("div", "val");
    const on = el("button", "text", t("Enable"));
    on.type = "button";
    on.setAttribute("aria-label", t("Enable {model}", { model: pat }));
    on.onclick = () => save(list.filter((p) => p !== pat));
    v.append(on);
    r.append(w, v);
    return r;
  });
  box.replaceChildren(add, ...rows);
}

// REDACT_KINDS are redact.Categories as Settings lists them: id, name,
// what it finds, and whether it is masked until the user chooses (a Go test
// holds the ids and the defaults to redact's). The ones in nearly every
// coding request (the agent's folder, logs, configs) are off.
const REDACT_KINDS = [
  ["ssn", "Social Security numbers", "US SSNs, in the ranges that are given out", true],
  ["passport", "Passport numbers", "After the word passport, 护照 or パスポート", true],
  ["iban", "IBANs", "Bank account numbers whose checksum adds up", true],
  ["birthday", "Birthdays", "A date after birthday, DOB, born or 生日; a date alone stays", true],
  ["mac", "MAC addresses", "A network card's hardware address", true],
  ["serial", "Serial numbers", "After S/N, Serial or 序列号", true],
  ["home", "User name in home folders", "The name in /Users/name, /home/name and C:\\Users\\name. Off by default: agents send their folder with every request", false],
  ["userhost", "User and computer names", "user@host in a shell prompt or an ssh command, and hostname or user lines", false],
  ["ip", "Public IP addresses", "Private, local and documentation addresses stay. Off by default: logs and configs are full of them", false],
  ["bucket", "Cloud storage buckets", "The bucket in s3://, gs://, oss://, cos:// and storage URLs; the path in it stays", false],
];

// renderDiscovery: whether magpie serves the agents' own sign-ins (#1535), set on its own
function renderDiscovery(s, keep) {
  const box = $("#discoveryList");
  const r = el("div", "row pref");
  const who = el("div", "who");
  who.append(el("div", "name", t("Subscription accounts")),
    el("div", "sub", s.noAccountsEnv
      ? t("Off for this run: MAGPIE_NO_ACCOUNTS is set")
      : t("Use signed-in ChatGPT and plugin accounts.")));
  const val = el("div", "val");
  const on = !s.noAccountDiscovery && !s.noAccountsEnv;
  val.append(segs([["off", t("Off")], ["on", t("On")]], on ? "on" : "off", async (v) => {
    if ((v === "on") === on) return;
    // Off takes every subscription out of magpie at once, and a click that
    // didn't mean that left a user with none working and no word why
    // (#1761): it asks first, naming the subscriptions that stop
    if (v === "off" && !(await confirmAction(t("Turn off subscription accounts?"), await discoveryOffWarning(), t("Turn them off")))) {
      renderSettings();
      return;
    }
    writingPrefs(api("settings/account-discovery", { off: v === "off" }))
      .then((ns) => { prefs = state.settings = ns; renderSettings(); refreshAfterSync(); })
      .catch(settingsErr);
  }));
  r.append(who, val);
  // sign-in pages left to a browser the user picks (max2020 on Discord)
  const o = el("div", "row pref");
  o.id = "signInOpenRow";
  const ow = el("div", "who");
  ow.append(el("div", "name", t("Open sign-in pages in the browser")),
    el("div", "sub", t("Adding an account opens its sign-in page in your default browser. Off, magpie only shows the link, to copy into the browser you sign in with")));
  const ov = el("div", "val");
  ov.append(segsOO(!s.signInLinkOnly, (v) => savePrefs({ ...keep, signInLinkOnly: !v })));
  o.append(ow, ov);
  box.replaceChildren(r);
  $("#signInOpenList").replaceChildren(o);
}
// what turning discovery off stops: the subscriptions signed in now, by
// name, the Providers list read for it when no page has yet
async function discoveryOffWarning() {
  const list = providers || await api("providers").catch(() => null);
  const subs = (list?.providers || []).filter((p) => p.account && !p.off).map((p) => p.name);
  return subs.length
    ? t("{names} stop working in magpie until this is on again: magpie reads none of the sign-ins they come from. API-key providers work as before.", { names: subs.join(", ") })
    : t("Every subscription stops working in magpie until this is on again: magpie reads none of the sign-ins they come from. API-key providers work as before.");
}

// renderRedact: what the gateway masks before a request goes to a vendor —
// secrets, personal data, the user's own words — and puts back in what the
// vendor answers. The page says it in three parts under what masking did
// (Insights › Masking): how it is found (the local model first, then the
// rules), what to mask, what is shared.
function renderRedact(s, keep) {
  const box = $("#redactList"), find = $("#findList"), share = $("#shareList");
  box.replaceChildren();
  find.replaceChildren();
  share.replaceChildren();
  featOff(box, s, "redact", t("Nothing is masked until it is on. Choosing anything to mask below turns it on"));
  const rowIn = (into, name, sub, ...tools) => {
    const r = el("div", "row pref");
    const who = el("div", "who");
    who.append(el("div", "name", name), el("div", "sub", sub));
    const val = el("div", "val");
    val.append(...tools);
    r.append(who, val);
    into.append(r);
    return r;
  };
  const row = (...a) => rowIn(box, ...a);
  const onOff = (on, fn) => segs([["off", t("Off")], ["on", t("On")]], on ? "on" : "off", (v) => fn(v === "on"));
  row(t("Mask secrets"), t("API keys, private keys, tokens and passwords go to vendors as placeholders, and come back as they were"),
    onOff(s.redact, (redact) => savePrefs({ ...keep, redact })));
  if (s.redact) row(t("Keep a key's form"), t("A key goes as a made-up one of the same form (sk_… stays sk_…), not a placeholder, and comes back as it was"),
    onOff(s.redactShape, (redactShape) => savePrefs({ ...keep, redactShape }))).id = "redactShapeRow";
  row(t("Mask personal data"), t("Emails, phone numbers, ID and bank card numbers too. Turning it on turns on Hide accounts as well"),
    onOff(s.redactPersonal, (redactPersonal) => {
      if (redactPersonal) window.hideAccounts?.set(true, true);
      savePrefs({ ...keep, redactPersonal });
    }));
  if (s.redactPersonal) for (const [id, name, sub, on] of REDACT_KINDS) {
    const kinds = s.redactKinds || {};
    const r = el("div", "row pref redact-kind");
    r.dataset.redact = id;
    const who = el("div", "who");
    who.append(el("div", "name", t(name)), el("div", "sub", t(sub)));
    const val = el("div", "val");
    val.append(onOff(kinds[id] ?? on, (v) => savePrefs({ ...keep, redactKinds: { ...kinds, [id]: v } })));
    r.append(who, val);
    box.append(r);
  }
  row(t("Masked words in any case"), t("A word also matches in other capitals: Nightjar masks NIGHTJAR and nightjar too"),
    onOff(s.redactWordsAnyCase, (redactWordsAnyCase) => savePrefs({ ...keep, redactWordsAnyCase }))).id = "redactWordsAnyCaseRow";
  row(t("Whole words only"), t("A word is not masked inside a longer one: ABC masks ABC and 'ABC' but not XABCD, and 123456 not 0.123456"),
    onOff(s.redactWordsWhole, (redactWordsWhole) => savePrefs({ ...keep, redactWordsWhole }))).id = "redactWordsWholeRow";
  renderRedactRules(s, row);
  renderMaskActions(s);
  renderMaskTry(s);
  const masking = s.redact || s.redactPersonal;
  const why = t("Turn on Mask secrets or Mask personal data first");
  privacyModelRow(find, masking ? "" : why);
  const always = el("span", "static-pill" + (masking ? " on" : ""), masking ? t("Always on") : t("Off"));
  rowIn(find, t("Rules"), masking ? t("Keys, tokens, emails and numbers whose checksum adds up: patterns that are certain, checked on every request") : why, always).id = "maskRulesRow";
  if (window.hideAccounts) rowIn(share, t("Hide accounts"), t("Email addresses and account names on every page are blurred, for a screenshot to share"),
    onOff(window.hideAccounts.on(), (on) => { window.hideAccounts.set(on); renderSettings(); }));
  rowIn(share, t("Turn off telemetry for all agents"), t("Over each agent's own Telemetry switch, an agent found later too"),
    onOff(s.agentTelemetryOff, (off) => writingPrefs(api("settings/agent-telemetry", { off })).then((ns) => {
      prefs = state.settings = ns;
      // as an agent's own switch says (telemetryRow): read when it starts
      status(ns.refused || t("Takes effect when each agent next starts"), ns.refused ? "err" : "ok");
      renderSettings();
      refreshAfterSync();
    }, settingsErr))).id = "agentTelemetryAllRow";
  if (!featureHides($('#nav button[data-view="masking"]'))) {
    const open = el("button", "", t("Open"));
    open.type = "button";
    open.onclick = () => openMaskRecord(0);
    box.prepend(rowIn(box, t("What was masked"), t("Each request masking changed, what the vendor saw, and how, on Insights › Masking"), open));
  }
}

// privacyModelRow: the local masking model (internal/pii); its state read
// on drawing, each second while it downloads or starts; then pmScore.
let pmState = null, pmTimer = 0;
function privacyModelRow(box, why) {
  const r = el("div", "row pref" + (why ? " pm-wait" : ""));
  r.id = "privacyModelRow";
  box.append(r);
  const sr = el("div", "row pref");
  sr.id = "pmScoreRow";
  const name = () => { const n = el("div", "name", t("Find with a local model")); n.append(el("span", "badge new", t("New"))); return n; };
  if (why) {
    clearTimeout(pmTimer);
    const who = el("div", "who");
    who.append(name(), el("div", "sub say", why));
    r.append(who);
    return;
  }
  let tries = 0;
  const draw = (m) => {
    if (!r.isConnected) return;
    const who = el("div", "who"), val = el("div", "val");
    who.append(name(), el("div", m && (m.on || m.installed || !m.supported || pmBusy(m) || m.error || m.models?.some((x) => x.error)) ? "sub say" : "sub", pmSub(m)));
    if (m?.supported || m?.installed) {
      if (m.models?.length > 1) val.append(pmPick(m, (id) => act("pick", id)));
      if (pmBusy(m)) {
        const c = el("button", "text", t("Cancel"));
        c.onclick = () => act("cancel");
        val.append(c);
      } else if (m.installed && !m.on) {
        const x = el("button", "text", t("Delete model"));
        x.onclick = async () => {
          if (await confirmAction(t("Delete the model?"), t("Turning it on again downloads {size} again.", { size: fmtBytes(m.size) }), t("Delete"))) act("remove");
        };
        val.append(x);
      }
      val.append(segs([["off", t("Off")], ["on", t("On")]], m.on || m.downloading ? "on" : "off", (v) => act(v)));
    }
    r.replaceChildren(who, val);
    if (m && (m.supported || m.installed) && m.defaultScore) {
      const sw = el("div", "who");
      sw.append(el("div", "name", t("Confidence threshold")), el("div", "sub", t("What the model is less sure of goes as written. Higher masks less, with fewer false alarms")));
      const sv = el("div", "val");
      sv.append(pmScore(m, (score) => act("score", m.model, score)));
      sr.replaceChildren(sw, sv);
      if (!sr.isConnected) r.after(sr);
    } else sr.remove();
    loadAsset("pmfolder.js").then(() => magpieCore.pmFolder(r, sr, m, act), () => {});
    clearTimeout(pmTimer);
    // a download's progress, and where pf-serve runs once it has started
    const starting = m?.on && m.installed && !m.running && !m.failed && tries++ < 30;
    if (pmBusy(m) || starting || m?.moving) pmTimer = setTimeout(load, 1000);
  };
  const load = () => api("privacy-model").then((m) => { pmState = m; draw(m); }).catch(() => {});
  const act = (doing, model, score, dir) => { tries = 0; api("privacy-model", { do: doing, model, score, dir }).then((m) => { pmState = m; draw(m); }).catch((e) => { statusTErr(e); load(); }); };
  draw(pmState);
  load();
}
// the local models to pick from (pii.Models), by the app's menu: what
// each is, its size and whether it is downloaded
const PM_MODELS = { "astrlink-guard": ["AstrLink Guard", "Chinese and English, few false alarms in code"], "privacy-filter": ["Privacy Filter", "OpenAI's, masks more ordinary values in code"] };
// pmBusy is the model downloading (the one picked while another masks, too)
const pmBusy = (m) => (m?.models || []).find((x) => x.downloading) || (m?.downloading ? m : null);
function pmPick(m, pick) {
  const b = el("button", "sess-pick pm-model");
  b.type = "button";
  menuOpener(b);
  b.title = t("The local model");
  b.append(el("span", "", (PM_MODELS[m.model] || [m.model])[0]), svg(CHEV, 11, 1.6));
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    const opts = (m.models || []).map((x) => ({ v: x.model, name: (PM_MODELS[x.model] || [x.model])[0], literalName: true,
      note: !x.supported && !x.installed ? t("Not available on this system yet") : t(PM_MODELS[x.model]?.[1] || "") + " · " + fmtBytes(x.size) + (x.installed ? " · " + t("downloaded") : "") }));
    openProtoMenu(b, opts, m.model, (v) => v !== m.model && pick(v), "The local model", "sess-menu", "right");
  };
  return b;
}
// pmScore picks the model's threshold (privacy-model's score) by the
// app's menu: its default, or one of PM_SCORES
const PM_SCORES = [0.5, 0.6, 0.7, 0.8, 0.85, 0.9, 0.95];
function pmScore(m, pick) {
  const cur = m.minScore === m.defaultScore ? "0" : String(m.minScore);
  const b = el("button", "sess-pick pm-score");
  b.type = "button";
  menuOpener(b);
  b.title = t("Confidence threshold");
  b.append(el("span", "", String(m.minScore)), svg(CHEV, 11, 1.6));
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    const note = (s) => s === PM_SCORES[0] ? "Masks the most" : s === PM_SCORES.at(-1) ? "Masks the least" : "";
    const opts = [{ v: "0", name: t("Default ({score})", { score: m.defaultScore }), literalName: true, note: note(m.defaultScore) },
      ...PM_SCORES.filter((s) => s !== m.defaultScore).map((s) => ({ v: String(s), name: String(s), literalName: true, note: note(s) }))];
    openProtoMenu(b, opts, cur, (v) => v !== cur && pick(Number(v)), "Confidence threshold", "sess-menu", "right");
  };
  return b;
}
function pmSub(m) {
  const about = t("Names, addresses and passwords no rule can find, found by a model that runs on this computer");
  if (!m) return about;
  if (!m.supported && !m.installed) return t("Not available on this system yet");
  const d = pmBusy(m);
  if (d) return t("Downloading the model: {done} of {total}", { done: fmtBytes(d.done), total: fmtBytes(d.total) });
  const bad = (m.models || []).find((x) => x.error) || (m.error ? m : null);
  if (bad) return t("The download stopped: {error}", { error: bad.error });
  if (m.on && m.failed) return m.chosen ? t("The model didn't answer, so requests are held back: {error}", { error: m.failed }) : t("The model didn't answer, so the rules mask requests alone: {error}", { error: m.failed });
  if (m.on && m.running) {
    if (m.gpu) return t("On, on the GPU ({device})", { device: m.device });
    // AstrLink Guard on a Mac: CoreML, on the device its plan picked
    if (m.via) return { "Neural Engine": t("On, with CoreML on the Neural Engine"), GPU: t("On, with CoreML on the GPU"), CPU: t("On, with CoreML on the CPU") }[m.device] || t("On, with CoreML");
    // the Intel build on Apple silicon: Go, translated, several times slower
    if (m.rosetta) return t("On, slowly under Rosetta: the next update installs magpie for Apple silicon");
    // the x64 build on Windows on Arm, emulated
    if (m.emulated) return t("On, slowly under x64 emulation: the next update installs magpie for Arm");
    if (m.gpuError && m.model === "astrlink-guard") return t("On, on the CPU: CoreML failed ({error})", { error: m.gpuError });
    // Privacy Filter lost the GPU: to its driver resetting it (device
    // lost), or to a fault; the GPU is tried again at gpuAgain
    const time = m.gpuAgain ? hhmm(m.gpuAgain) : "";
    if (m.gpuReset) return time ? t("On, on the CPU until {time}: the graphics driver reset the GPU (device lost)", { time }) : t("On, on the CPU: the graphics driver reset the GPU (device lost)");
    if (m.gpuError && time) return t("On, on the CPU until {time}: the GPU failed ({error})", { time, error: m.gpuError });
    return m.gpuError ? t("On, on the CPU: the GPU failed ({error})", { error: m.gpuError }) : t("On, on the CPU");
  }
  if (m.on) return t("On: the model starts with the next request");
  if (m.installed) return t("Off. The model is downloaded ({size})", { size: fmtBytes(m.size) });
  return t("Names, addresses and passwords no rule can find, found by a model that runs on this computer. Turning it on downloads {size} once", { size: fmtBytes(m.size) });
}

// ---------- what masking swapped (maskrec) ----------
// a placeholder's value is asked only while pointed at (/api/masking/value), in memory alone
const MASK_KINDS = {
  API_KEY: "API keys", PRIVATE_KEY: "Private keys", TOKEN: "Tokens", PASSWORD: "Passwords", SECRET: "Secrets",
  EMAIL: "Emails", PHONE: "Phone numbers", ID_CARD: "ID numbers", BANK_CARD: "Bank cards",
  PERSON: "Names", ADDRESS: "Addresses", ACCOUNT: "Account numbers",
  SSN: "SSNs", PASSPORT: "Passports", IBAN: "IBANs", BIRTHDAY: "Birthdays", MAC: "MAC addresses", SERIAL: "Serial numbers",
  USERNAME: "User names", HOSTNAME: "Computer names", IP: "IP addresses", BUCKET: "Buckets", TERM: "Your words",
};
// who found a value (redact.By*)
const MASK_BY = { rule: "Rules", yours: "Your rules", word: "Your words", model: "Local model", known: "Seen before" };
const SHIELD = "M8 1.8 13 3.6v4.1c0 3-2.1 5.4-5 6.5-2.9-1.1-5-3.5-5-6.5V3.6Z";
let maskSum = null;          // the summary Insights › Masking read last: its kinds' colours
const maskValues = new Map(); // placeholder → what it stood for, as this magpie told it
const maskKindName = (k) => MASK_KINDS[k] ? t(MASK_KINDS[k]) : k;
const maskByName = (b) => MASK_BY[b] ? t(MASK_BY[b]) : b;
// a kind's colour is its place in the summary's ranking, so the bar, the
// legend, the chips and the records say a kind in one colour
function maskColor(k) {
  let i = (maskSum?.kinds || []).findIndex((x) => x.name === k);
  if (i < 0) { i = 0; for (const c of k || "") i = (i * 31 + c.charCodeAt(0)) >>> 0; }
  return `var(--c${(i % 7) + 1})`;
}
// what a value looks like masked: what it starts with, the rest dots
function maskShape(head, len) {
  head = head || "";
  const rest = Math.max(1, Math.min((len || 0) - [...head].length, 8));
  return head + "•".repeat(rest);
}
function maskDot(k) {
  const d = el("span", "mo-dotc");
  d.style.background = maskColor(k);
  return d;
}

// maskValue: what placeholder p stood for, or null where this magpie no
// longer knows. A value it doesn't know isn't kept as such: the same value
// masked again after a restart is known again.
function maskValue(p) {
  if (maskValues.has(p)) return Promise.resolve(maskValues.get(p));
  return api("masking/value?p=" + encodeURIComponent(p)).then((r) => {
    if (typeof r?.value !== "string") return null;
    maskValues.set(p, r.value);
    return r.value;
  }).catch(() => null);
}
// maskTip shows what a masked value was beside it, while it is pointed at
// or focused: its kind, who found it, and the value itself, asked for then
let maskTipEl = null;
function maskTip(anchor, v) {
  maskTipOff();
  const tip = maskTipEl = el("div", "mask-tip");
  tip.setAttribute("role", "tooltip");
  const k = el("div", "k");
  k.append(maskDot(v.kind), el("span", "", maskKindName(v.kind) + " · " + maskByName(v.by)));
  const val = el("div", "v", "…");
  tip.append(k, val);
  if (v.meta) tip.append(el("div", "m", v.meta));
  document.body.append(tip);
  const place = () => {
    const a = anchor.getBoundingClientRect(), b = tip.getBoundingClientRect();
    const left = Math.max(8, Math.min(a.left + a.width / 2 - b.width / 2, innerWidth - b.width - 8));
    const above = a.top - b.height - 8;
    tip.style.left = left + "px";
    tip.style.top = (above > 8 ? above : a.bottom + 8) + "px";
  };
  place();
  maskValue(v.p).then((s) => {
    if (maskTipEl !== tip) return;
    if (s === null) {
      val.className = "v gone";
      val.textContent = t("Not in memory: magpie has restarted since. The value itself is never written to disk");
    } else val.textContent = s;
    place();
  });
}
function maskTipOff() {
  maskTipEl?.remove();
  maskTipEl = null;
}
function maskTipOn(anchor, v) {
  anchor.onmouseenter = anchor.onfocus = () => maskTip(anchor, v);
  anchor.onmouseleave = anchor.onblur = maskTipOff;
}

// maskSnipTexts: a record's lines around its values, each piece of text
// once where values side by side share it
function maskSnipTexts(r) {
  const core = (x) => x.replace(/^…|…$/g, "");
  const all = [...new Set(Object.values(r.snips || {}))];
  return all.filter((x, i) => !all.some((y, j) => j != i && (y.length > x.length || y.length == x.length && j < i) && y.includes(core(x))));
}
// maskPlace: a placeholder as the text carried it, in its kind's colour,
// what it stood for shown while pointed at
function maskPlace(cls, p, x) {
  const kind = x?.k || p.slice(2, -2).replace(/_[^_]*$/, "");
  const mark = el("mark", cls, p);
  mark.style.setProperty("--k", maskColor(kind));
  mark.tabIndex = 0;
  maskTipOn(mark, { p, kind, by: x?.b || "known" });
  return mark;
}
// maskedBadge: what masking swapped in one request (gateway's Masked), for
// Recent calls and the Routing page; it opens that request's record
function maskedBadge(m) {
  // a request whose values only went as written, which the user set a kind
  // to do, is told in amber with how many
  const warned = !m.n && m.warned > 0;
  const b = el("button", "mask-badge" + (warned ? " warn" : ""));
  b.type = "button";
  b.append(svg(SHIELD, 11, 1.7), el("span", "", fmtN(warned ? m.warned : m.n)));
  const kinds = Object.entries(m.kinds || {}).sort((x, y) => y[1] - x[1]).map(([k, n]) => `${maskKindName(k)} ${n}`).join(", ");
  b.title = warned ? t(m.warned === 1 ? "1 value went to the vendor as written, as you set" : "{n} values went to the vendor as written, as you set", { n: fmtN(m.warned) })
    : t(m.n === 1 ? "1 value masked before it went to the vendor: {kinds}" : "{n} values masked before it went to the vendor: {kinds}", { n: fmtN(m.n), kinds });
  b.setAttribute("aria-label", b.title);
  b.onclick = (e) => { e.stopPropagation(); openMaskRecord(m.key); };
  b.onkeydown = (e) => e.stopPropagation(); // Enter on it isn't the row's
  return b;
}
// openMaskRecord: Insights › Masking, on request key when there is one; the
// tray panel opens the window on it
function openMaskRecord(key) {
  if (mode !== "window") return void api("window/main?view=masking" + (key ? "&key=" + key : ""), {}).catch(() => {});
  show("masking").then((went) => { if (went !== false && key && view === "masking") magpie.call("masking", "focus", key); });
}

// renderRedactRules: the user's own secret rules (#195), all set on their own each time
let ruleDraft = { kind: "", by: "prefix", match: "", err: "" };
function renderRedactRules(s, row) {
  const rules = s.redactRules || [];
  const set = (next, done) => writingPrefs(api("settings/redact-rules", { rules: next }))
    .then((ns) => { prefs = ns; ruleDraft.err = ""; done?.(); renderSettings(); status(t("Saved"), "ok", 1500); })
    .catch((e) => { ruleDraft.err = e.message; statusErr(e); renderSettings(); });
  const d = ruleDraft;
  const kind = input(d.kind, "API_KEY");
  const match = input(d.match, d.by === "prefix" ? "oc_sk_" : "oc_sk_[A-Za-z0-9]{20,}");
  kind.className = "words rule-kind";
  match.className = "words rule-match";
  const by = segs([["prefix", t("Prefix")], ["regex", t("Regex")]], d.by, (v) => { d.by = v; match.placeholder = v === "prefix" ? "oc_sk_" : "oc_sk_[A-Za-z0-9]{20,}"; });
  const add = el("button", "text", t("Add"));
  add.onclick = () => {
    d.kind = kind.value; d.match = match.value.trim();
    if (!d.match) return match.focus();
    const r = { kind: d.kind.trim(), [d.by === "prefix" ? "prefix" : "regex"]: d.match };
    d.err = "";
    set([...rules, r], () => { ruleDraft = { kind: "", by: d.by, match: "", err: "" }; });
  };
  for (const i of [kind, match]) {
    i.oninput = () => { d.kind = kind.value; d.match = match.value; };
    i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") add.onclick(); };
  }
  row(t("Masking rules"), d.err || t("Secrets magpie doesn't know, such as a gateway's own keys: what they start with, or a regular expression. Masked while Mask secrets is on"),
    kind, by, match, add);
  // its words above in full, the fields on a line of their own under them
  const head = $("#redactList").lastElementChild;
  head.classList.add("rule-row");
  head.querySelector(".val").classList.add("rule-add");
  if (d.err) head.querySelector(".sub").classList.add("err");
  // and the rules under it, each by the name its placeholders have, with
  // Edit and Remove
  const same = (a, b) => (a.kind || "") === (b.kind || "") && (a.prefix || "") === (b.prefix || "") && (a.regex || "") === (b.regex || "");
  if (ruleEdit && !(rules[ruleEdit.at] && same(rules[ruleEdit.at], ruleEdit.was))) ruleEdit = null;
  rules.forEach((r, n) => {
    if (ruleEdit?.at === n) return magpieCore.editRedactRule(r, n, row);
    const ed = el("button", "text rule-edit", t("Edit"));
    ed.onclick = async () => {
      try { await loadAsset("ruleedit.js"); } catch (err) { return statusErr(err); }
      ruleEdit = { at: n, was: r, kind: r.kind || "", by: r.regex ? "regex" : "prefix", match: r.regex || r.prefix || "", err: "" };
      renderSettings();
      $("#redactList input.rule-match.editing")?.focus(NO_SCROLL);
    };
    const x = el("button", "text", t("Remove"));
    x.onclick = () => set(rules.filter((_, i) => i !== n));
    row(r.kind, r.prefix ? t("Starts with {p}", { p: r.prefix }) : t("Matches {re}", { re: r.regex }), ed, x);
  });
}

// ---------- what is done with a value found, and trying it (#1977) ----------
// Each kind masking finds is masked unless the user chose otherwise: Warn
// sends it as written and records it, Block holds the whole request back.
// The secrets, the user's own rules' kinds and any kind already set are
// shown; the rest wait behind "Show all kinds".
const MASK_SECRET_KINDS = ["API_KEY", "PRIVATE_KEY", "TOKEN", "PASSWORD", "SECRET"];
const MASK_PERSONAL_KINDS = ["EMAIL", "PHONE", "ID_CARD", "BANK_CARD", "PERSON", "ADDRESS", "ACCOUNT", "SSN", "PASSPORT", "IBAN", "BIRTHDAY", "MAC", "SERIAL", "USERNAME", "HOSTNAME", "IP", "BUCKET"];
const MASK_ACT_SUB = {
  mask: "Goes to the vendor as a placeholder, and comes back as it was",
  warn: "Goes to the vendor as written, and is recorded below",
  block: "The request is held back: nothing is sent, and the agent is told why",
};
let maskActAll = false;
// a rule's kind as its placeholders have it (redact.RuleKind)
function maskRuleKind(k) {
  const x = String(k || "").trim().toUpperCase().replace(/[ .-]/g, "_").replace(/[^A-Z0-9_]/g, "").replace(/^_+|_+$/g, "");
  return x || "CUSTOM";
}
function maskActKinds(s) {
  const acts = s.redactActions || {}, first = [], rest = [];
  const add = (k, front) => {
    if (first.includes(k) || rest.includes(k)) return;
    (front || acts[k] ? first : rest).push(k);
  };
  if (s.redact) {
    for (const k of MASK_SECRET_KINDS) add(k, true);
    for (const r of s.redactRules || []) add(maskRuleKind(r.kind), true);
  }
  if (s.redactWords?.length) add("TERM", true);
  if (s.redactPersonal) for (const k of MASK_PERSONAL_KINDS) add(k, false);
  // a choice kept for a kind not masked now stays in view, to be undone
  for (const k of Object.keys(acts)) add(k, true);
  return { first, rest };
}
function renderMaskActions(s) {
  const box = $("#maskActList");
  if (!box) return;
  box.replaceChildren();
  const acts = s.redactActions || {};
  const set = (next) => writingPrefs(api("settings/redact-actions", { actions: next }))
    .then((ns) => { prefs = ns; renderSettings(); status(t("Saved"), "ok", 1500); })
    .catch(settingsErr);
  const row = (name, sub, ...tools) => {
    const r = el("div", "row pref");
    const who = el("div", "who"), val = el("div", "val");
    who.append(el("div", "name", name), el("div", "sub", sub));
    val.append(...tools);
    r.append(who, val);
    box.append(r);
    return r;
  };
  const { first, rest } = maskActKinds(s);
  if (!first.length && !rest.length) {
    row(t("Mask everything found"), t("Turn on Mask secrets or Mask personal data first"));
  }
  for (const k of maskActAll ? [...first, ...rest] : first) {
    const now = acts[k] || "mask";
    const r = row(maskKindName(k), t(MASK_ACT_SUB[now]),
      segs([["mask", t("Mask")], ["warn", t("Warn")], ["block", t("Block")]], now, (v) => {
        const next = { ...acts };
        if (v === "mask") delete next[k]; else next[k] = v;
        set(next);
      }));
    r.classList.add("mask-act");
    r.dataset.kind = k;
    r.querySelector(".name").prepend(maskDot(k));
    if (now !== "mask") r.querySelector(".sub").classList.add(now === "block" ? "act-block" : "act-warn");
  }
  if (rest.length) {
    const more = el("button", "text", maskActAll ? t("Show fewer") : t("Show all kinds ({n} more)", { n: rest.length }));
    more.onclick = () => { maskActAll = !maskActAll; renderSettings(); };
    row(t("Personal data"), t("Emails, phone numbers, names and the rest, masked unless set here"), more).classList.add("mask-act-more");
  }
  // Never mask's list goes under these, the redact plugin's (wordList)
}

// renderMaskTry: text typed here is masked as a request would be now, and
// shown as the vendor would get it, with what was found and what would be
// done. It is sent to this magpie only, kept nowhere, and nothing of it
// is remembered (/api/masking/preview).
let maskTry = { text: "", res: null, seq: 0, timer: 0 };
function renderMaskTry(s) {
  const box = $("#maskTryList");
  if (!box) return;
  box.replaceChildren();
  const r = el("div", "row pref mask-try");
  const who = el("div", "who");
  // the section head names it; the row says only what it does
  who.append(el("div", "sub", t("Paste text an agent might send: it is masked here as a request would be, and kept nowhere")));
  const area = el("textarea", "mask-try-in");
  area.value = maskTry.text;
  area.rows = 3;
  area.spellcheck = false;
  area.placeholder = t("Deploy with key sk-proj-… and mail ops@company.com");
  area.setAttribute("aria-label", t("Try it"));
  const out = el("div", "mask-try-out");
  out.setAttribute("aria-live", "polite");
  area.onkeydown = (e) => e.stopPropagation();
  area.oninput = () => {
    maskTry.text = area.value;
    clearTimeout(maskTry.timer);
    maskTry.timer = setTimeout(() => maskTryRun(out), 250);
  };
  r.append(who, area, out);
  box.append(r);
  maskTryDraw(out);
}
function maskTryRun(out) {
  const seq = ++maskTry.seq, text = maskTry.text;
  if (!text.trim()) { maskTry.res = null; maskTryDraw(out); return; }
  api("masking/preview", { text }).then((res) => {
    if (seq !== maskTry.seq) return;
    maskTry.res = res;
    maskTryDraw(out);
  }).catch((e) => { if (seq === maskTry.seq) statusTErr(e); });
}
function maskTryDraw(out) {
  out.replaceChildren();
  const res = maskTry.res;
  if (!res || !maskTry.text.trim()) { out.hidden = true; return; }
  out.hidden = false;
  const hits = res.hits || [];
  const info = new Map(hits.map((h) => [h.placeholder, h]));
  const head = el("div", "mo-lh");
  head.append(el("span", "label", t("What the vendor would get")));
  out.append(head);
  if (hits.some((h) => h.action === "block")) {
    out.append(el("div", "mask-try-note block", t("This request would be held back: nothing is sent")));
  }
  const text = el("div", "mask-try-text");
  let at = 0;
  for (const m of maskMatches(res.text, info)) {
    text.append(document.createTextNode(res.text.slice(at, m.index)));
    const h = info.get(m[0]);
    const kind = h?.kind || m[0].slice(2, -2).replace(/_[^_]*$/, "");
    const mark = el("mark", "mo-ph", m[0]);
    mark.style.setProperty("--k", maskColor(kind));
    mark.title = maskKindName(kind);
    text.append(mark);
    at = m.index + m[0].length;
  }
  text.append(document.createTextNode(res.text.slice(at)));
  out.append(text);
  if (!hits.length) out.append(el("div", "mask-try-note", t("Nothing here would be masked")));
  // each value once, by its placeholder, with what is done with it
  const seen = new Set(), list = el("div", "mask-try-hits");
  for (const h of hits) {
    if (seen.has(h.placeholder)) continue;
    seen.add(h.placeholder);
    const line = el("div", "mr-val");
    const act = h.action === "block" ? t("Held back") : h.action === "warn" ? t("Sent as written") : t("Masked");
    line.append(maskDot(h.kind), el("span", "mr-k", maskKindName(h.kind)), el("span", "mr-shape", maskShape(h.head, h.len)),
      el("span", "mr-by" + (h.by === "model" ? " model" : ""), maskByName(h.by)), el("span", "mr-act " + (h.action || "mask"), act));
    list.append(line);
  }
  if (seen.size) out.append(list);
  if (res.off) out.append(el("div", "mask-try-note", t("Masking is off: this is what Mask secrets and Mask personal data would do")));
}

// a rule open to change in its place; its row is in ruleedit.js, loaded
// on its Edit (editRedactRule)
let ruleEdit = null; // { at, was, kind, by, match, err }

// renderUpdate fills in the version row: whether a newer magpie is out.
// A check asked for dims its button, ignores a second click, and isn't
// drawn over by an older read. A row drawn again draws a state read in the
// last 30s at once (#3469); an older one may be stale, so it waits (#4057).
let updateBusy = false, updateLast = null;
const updateSeq = new WeakMap(), seqOf = (r) => updateSeq.get(r) || 0;

async function renderUpdate(r, u) {
  const seq = seqOf(r);
  if (u == null) {
    const bare = !r.querySelector(".sub"), early = bare && !updateBusy && Date.now() - updateLast?.at < 3e4;
    if (early) renderUpdate(r, updateLast);
    else if (bare) r.querySelector(".who").append(el("div", "sub say", "\u00a0"));
    u = await api(updatePath("update?fresh=1")).catch(() => null);
    if (servedAnew(u)) return;
    if (!u || !r.isConnected || seqOf(r) !== seq) return;
    if (early) updateSeq.set(r, seq + 1); // stops timers
  } else if (!r.isConnected) return;
  updateLast = u, u.at ??= Date.now();
  const who = r.querySelector(".who"), val = r.querySelector(".val");
  const sub = who.querySelector(".sub") || who.appendChild(el("div", "sub"));
  sub.classList.add("say");
  sub.title = "";
  sub.classList.remove("wraps");
  // the release page's button outlives a redraw (every 700ms downloading)
  const kept = val.querySelector("button.update-page");
  for (const b of val.querySelectorAll("button")) if (b !== kept) b.remove();
  let pageShown = false;
  const open = () => (web ? window.open(u.url, "_blank", "noopener") : api("open", { url: u.url }).catch(() => {}));
  const dim = () => { for (const b of val.querySelectorAll("button")) { b.disabled = true; b.classList.add("busy"); } };
  // GitHub slow to magpie: the browser's page (PapainTea on X)
  const page = () => {
    if (!u.url) return;
    const b = kept || el("button", "text update-page");
    b.textContent = t("Open the release page");
    b.disabled = false; // a Check dims every button until its answer
    b.classList.remove("busy");
    b.onclick = open;
    if (val.lastElementChild !== b) val.append(b);
    pageShown = true;
  };
  const btn = (label, fn, dim) => {
    const b = el("button", "text" + (dim ? " busy" : ""), label);
    if (dim) b.disabled = true;
    b.onclick = fn;
    val.append(b);
    return b;
  };
  // one check at a time; a click dims the button till the answer
  const check = async () => {
    if (updateBusy) return;
    updateBusy = true;
    const mine = seqOf(r) + 1;
    updateSeq.set(r, mine);
    sub.textContent = t("Checking for updates…");
    dim();
    let next;
    try { next = await api(updatePath("update/check"), {}); }
    catch (e) { next = { state: "error", error: e.message }; }
    updateBusy = false;
    if (!r.isConnected || seqOf(r) !== mine) return;
    updateSeq.set(r, mine + 1); // the answer stands; a read still out is older
    renderUpdate(r, next);
  };
  // the app restarted into the update: this one has gone
  const gone = () => {
    sub.textContent = t("Restarting…");
    for (const b of val.querySelectorAll("button")) b.remove();
    backAsNew(u.current);
  };
  // a restart waiting (on the gateway, or a click's on the feed and the
  // download, canlee886 on X) ends in one: a read that finds no one is that
  const again = (ms) => {
    const seen = seqOf(r), on = () => r.isConnected && seqOf(r) === seen;
    setTimeout(async () => {
      if (!on()) return;
      if (!u.waiting) return renderUpdate(r);
      const n = await api(updatePath("update")).catch(() => null);
      if (on()) n ? renderUpdate(r, n) : gone();
    }, ms);
  };
  switch (u.state) {
    case "ready": {
      sub.textContent = t("{v} is downloaded", { v: u.latest }) + (u.error ? " · " + u.error : "");
      // a failed install says why, and offers the release page
      sub.title = u.error || "";
      if (u.error) sub.classList.add("wraps");
      // back with an answer only when it didn't restart: a busy gateway
      // has the restart wait for it to be idle (#577)
      const install = async (when) => {
        const a = await api("update/install", { ...installFrom(), ...(when ? { when } : {}) }).catch(() => ({ state: "error" }));
        if (a) return renderUpdate(r, a.current ? a : undefined);
        sub.textContent = t("Restarting…");
        backAsNew(u.current);
      };
      const busyNow = updateBusyText(u.busy, u.using);
      if (u.waiting) {
        sub.textContent += " · " + (u.handover ? t("restarts once the Claude subscription's replies have finished") : t("restarts once the gateway is idle")) + (busyNow ? " · " + busyNow : "");
        btn(t("Restart now"), () => install("now"));
        btn(t("Cancel"), () => install("cancel"));
        again(1000);
        break;
      }
      if (u.gaveUp) sub.textContent += " · " + t("the gateway stayed busy for an hour, so magpie didn't restart; it updates when you restart or quit it");
      else if (busyNow) sub.textContent += " · " + busyNow;
      if (u.gaveUp) sub.classList.add("wraps");
      btn(t("Restart to update"), (e) => (u.error ? install() : confirmUpdate(u, () => install(), e.currentTarget)));
      if (u.error && u.url) btn(t("Download"), open);
      break;
    }
    case "found": {
      // downloads wait for a click (#2296): what is out, and its size
      sub.textContent = t("{v} is out", { v: u.latest }) + (u.size ? " · " + t("{done} MB", { done: (u.size / 1e6).toFixed(1) }) : "");
      const get = btn(t("Download update"), async () => {
        if (updateBusy) return;
        get.disabled = true;
        get.classList.add("busy");
        const a = await api(updatePath("update/install"), {}).catch((e) => ({ state: "error", error: e.message, current: u.current }));
        if (r.isConnected) renderUpdate(r, a);
      });
      btn(t("Check"), check);
      page();
      break;
    }
    case "available":
      sub.textContent = t("{v} is out", { v: u.latest });
      if (u.stuck) sub.textContent += " · " + updateStuck(u);
      if (u.packaged) { sub.classList.add("wraps"); btn(t("Check"), check); break; }
      btn(t("Download"), () => (web && u.url ? window.open(u.url, "_blank", "noopener") : api("update/install", {})));
      if (!web) page();
      break;
    case "downloading":
      if (UPDATE_STEPS[u.step] && u.step !== "retry") {
        sub.textContent = t("{v} is downloaded", { v: u.latest }) + " · " + t(UPDATE_STEPS[u.step]);
        again(700);
        break;
      }
      sub.textContent = t("Downloading {v}…", { v: u.latest });
      if (u.total) sub.textContent += " " + Math.floor(((u.done || 0) / u.total) * 100) + "% · " + t("{done} of {total} MB", { done: ((u.done || 0) / 1e6).toFixed(1), total: (u.total / 1e6).toFixed(1) });
      else if (u.done) sub.textContent += " " + t("{done} MB", { done: (u.done / 1e6).toFixed(1) });
      if (u.step === "retry") sub.textContent += " · " + t("Reconnecting…");
      else if (u.speed) sub.textContent += " · " + speedText(u.speed);
      page();
      again(700);
      break;
    case "checking":
      sub.textContent = t("Checking for updates…");
      btn(t("Check"), check, true);
      again(1000);
      break;
    case "latest":
      // Stable's and Daily's say the newest out (ylspcm on X); newer than
      // the channel's, that nothing comes until it passes (realfxw on X)
      sub.textContent = t(u.ahead ? "Newer than {c}'s {d}; it updates once {c} passes it" : u.channel == "daily" ? "Up to date on Daily" : u.channel ? "Up to date on Stable" : "Up to date", { c: t(u.channel == "daily" ? "Daily" : "Stable"), d: u.latest }) + (u.newest ? " · " + t("{v} is out on Every version", { v: u.newest }) : "");
      if (u.ahead) sub.classList.add("wraps");
      if (u.newest) btn(t("Switch to Every version"), () => savePrefs({ ...prefsKeep(prefs), updateChannel: "" }));
      btn(t("Check"), check);
      break;
    case "error":
      // the reason in sight: "timed out" says try a proxy, a 404 says wait
      sub.textContent = t(u.latest ? "Couldn't download {v}" : "Couldn't check for updates", { v: u.latest }) + (u.error ? " · " + u.error.replace(/^Get "[^"]*": /, "") : "");
      // the network broke it off (AIMetaPhD on X): said in the app's words
      if (u.network && u.latest) sub.textContent = t("{v}'s download broke off, a network problem. Click Check to try again, or download it from the release page", { v: u.latest });
      sub.title = u.error || "";
      if (u.error) sub.classList.add("wraps");
      // through a mirror (#893): the mirror's failing; GitHub is offered
      if (u.mirror) {
        sub.textContent = t("Couldn't download {v} through the mirror {mirror}; it may be down or sent a file that doesn't match the release, which isn't installed", { v: u.latest, mirror: u.mirror })
          + (u.error ? " · " + u.error.replace("through the mirror " + u.mirror + ": ", "").replace(/^Get "[^"]*": /, "") : "");
        btn(t("Download from GitHub"), () => loadAsset("versionrow.js").then(() => magpieCore.fromGitHub(r)));
      }
      btn(t("Check"), check);
      if (u.latest) page();
      break;
    case "blocked": {
      // the new version didn't start here (#894): why, and what to do
      const b = u.blocked || {};
      sub.textContent = b.policy
        ? t("{v} didn't start on this computer: Windows' Smart App Control (or another app control policy) blocked the new version, which isn't signed. magpie stays on {cur}. Download it and run it yourself, or turn Smart App Control off and check again", { v: u.latest || b.version, cur: u.current })
        : t("{v} didn't start on this computer, so magpie stays on {cur}", { v: u.latest || b.version, cur: u.current }) + (b.error ? " · " + b.error : "");
      sub.title = b.error || u.error || "";
      sub.classList.add("wraps");
      if (u.url) btn(t("Download"), open);
      btn(t("Check"), check);
      break;
    }
    case "": // not asked yet: with automatic updates off, only this asks
      sub.textContent = prefs && prefs.noAutoUpdate ? t("Automatic updates are off") : "";
      btn(t("Check"), check);
      break;
    default: // built from source
      sub.textContent = "";
  }
  // magpie started again as it is (yansheng1003 on X), in versionrow.js;
  // not beside an update on offer, whose own path restarts, nor past a
  // narrow row's room. Named for what it does: a bare Restart beside
  // Check read as installing an update (realfxw on X restarted again and
  // again on a version newer than Daily's)
  if (!/^(ready|downloading|found|available|blocked)$/.test(u.state) && !u.newest && !(u.state === "error" && u.latest)) btn(t("Restart only"), () => loadAsset("versionrow.js").then(() => magpieCore.restartSelf(r, u)), u.state === "checking");
  if (kept && !pageShown) kept.remove();
}

// a Daily check-in row per plugin that checks in itself (auth.checkin)
function renderPluginCheckins(s) {
  const ps = s.checkinPlugins || [];
  homeProvPrefRows();
  $("#pluginCheckinList").replaceChildren(...ps.map((p) => {
    const row = el("div", "row pref");
    const who = el("div", "who");
    const sub = el("div", "sub", [t("Has the {name} plugin check each signed-in account in once a day", { name: p.name || p.id }),
      ...ciLines(p.checkins)].filter(Boolean).join(" · "));
    who.append(el("div", "name", (p.name || p.id) + " · " + t("Daily check-in")), sub);
    const segBox = el("div");
    segBox.append(segs([["off", t("Off")], ["on", t("On")]], p.on ? "on" : "off", async (v) => {
      try {
        prefs = await writingPrefs(api("settings/plugin-checkin", { provider: p.id, on: v === "on" }));
        state.settings = prefs;
        renderPluginCheckins(prefs);
      } catch (err) {
        statusErr(err);
      }
    }));
    row.append(who, segBox);
    // a group each, shown in its provider's editor (PROV_PREFS)
    const g = el("div", "list prefs ci-plugin");
    g.dataset.provider = p.id;
    g.dataset.feature = "warmups";
    g.append(row, ...checkinAtRow(s, p.on), ...checkinAccountRows(s, "plugin:" + p.id), ...checkinNowRow(s, "plugin:" + p.id));
    return g;
  }));
  // the replaced groups stay gone
  if (provPrefMount) provPrefMount.own = provPrefMount.own.filter((g) => !g.classList.contains("ci-plugin"));
  remountProvPrefs();
}

// the time of day every daily check-in asks from (times_ang on X), drawn by checkinnow.js
function checkinAtRow(s, on) {
  if (!on) return [];
  const row = el("div", "row pref ci-at-row");
  if (magpieCore.ciAtFill) magpieCore.ciAtFill(row, s);
  else { row.hidden = true; loadAsset("checkinnow.js").then(() => magpieCore.ciAtFill(row, s), () => {}); }
  return [row];
}

// one account's Check in now (xiaowu_95660), drawn by checkinnow.js
function checkinNowRow(s, by) {
  if (!(s.checkinAccounts || []).some((a) => (a.by || "") === by)) return [];
  const row = el("div", "row pref warm-now ci-now-row");
  if (magpieCore.ciNowFill) magpieCore.ciNowFill(row, s, by);
  else { row.hidden = true; loadAsset("checkinnow.js").then(() => magpieCore.ciNowFill(row, s, by), () => {}); }
  return [row];
}

// checkinAccountRows: an Off/On row per account under vendor by's Daily
// check-in when it has two or more (#1902, magicLaLa)
function checkinAccountRows(s, by) {
  const accts = (s.checkinAccounts || []).filter((a) => (a.by || "") === by);
  if (accts.length < 2) return [];
  return accts.map((a) => {
    const row = el("div", "row pref ci-acct");
    row.dataset.key = a.key;
    const who = el("div", "who");
    who.append(el("div", "name", a.user || a.key), el("div", "sub", t(a.on ? "Checked in once a day while Daily check-in is on" : "Left out of the daily check-in")));
    const segBox = el("div");
    segBox.append(segs([["off", t("Off")], ["on", t("On")]], a.on ? "on" : "off", async (v) => {
      try {
        prefs = await writingPrefs(api("settings/checkin-account", { key: a.key, on: v === "on" }));
        state.settings = prefs;
      } catch (err) {
        status(t(err.message), "err");
      }
      renderSettings();
    }));
    row.append(who, segBox);
    return row;
  });
}

// ciLines: checkinLine's, the accounts of one line said once (leeoswald368)
function ciLines(rs) {
  const by = new Map();
  for (const r of rs || []) { const k = checkinLine({ ...r, user: "\0" }); if (k) by.set(k, [...by.get(k) || [], r.user]); }
  return [...by].map(([k, us]) => k.replace("\0", us.join(t(", "))));
}

// checkinLine is how an account's last plugin check-in went: today's
// (a Beijing day) with the credits and the streak, an earlier one by its day.
function checkinLine(r) {
  const today = checkinToday();
  if (r.day !== today) {
    return r.outcome === "claimed" || r.outcome === "done" ? t("{user} checked in {day}", { user: r.user, day: r.day }) : "";
  }
  switch (r.outcome) {
    case "claimed":
    case "done":
      // maybe the vendor's day before (#3326)
      if (r.again) return t("{user}: {name} says already checked in; magpie asks again later", { user: r.user, name: checkinVendorName(r) });
      return t("{user} checked in today", { user: r.user }) + (r.credit ? " +" + r.credit : "")
        + (r.streak ? ", " + t("{n}-day streak", { n: r.streak }) : "");
    case "ineligible":
    case "inactive":
      return t(r.outcome === "inactive" ? "{user}: no check-in event now" : "{user} is not eligible", { user: r.user }) + (r.msg ? " · " + r.msg : "");
    case "captcha":
      return t("{user} is asked for a captcha; check in in the app", { user: r.user });
    case "own-app":
      return t("{user}: {name} only gives check-in credits to its own app; check in in the {name} app", { user: r.user, name: checkinVendorName(r) });
    default:
      return t("{user} couldn't check in, tried again later", { user: r.user });
  }
}

// dockChoice is Show in Dock's choice in s: With window unless Show or Hide
// was chosen (inDock in app.go), so the window is in Command-Tab by default.
function dockChoice(s) {
  return s.dock ? "on" : s.dockNever ? "off" : "window";
}

// prefsKeep is what the settings page sends of s, all of it each time.
function prefsKeep(s) {
  return { theme: s.theme, accent: s.accent || "", colorblind: !!s.colorblind, reduceMotion: !!s.reduceMotion, noBird: !!s.noBird, lang: s.lang, tray: s.tray, dock: !!s.dock, dockWindow: !!s.dockWindow, dockNever: !!s.dockNever, lightweight: s.lightweight, keepAwake: !!s.keepAwake, keepAwakeDisplay: !!s.keepAwakeDisplay, quitNoAsk: !!s.quitNoAsk, restoreOnQuit: !!s.restoreOnQuit, proxy: s.proxy || "", pluginProxy: s.pluginProxy || "", updateProxy: s.updateProxy || "", updateSource: s.updateSource || "",
    sessionTerminal: s.sessionTerminal || "",
    uiFont: s.uiFont || null, codeFont: s.codeFont || null,
    otel: s.otel || {},
    trayUsages: s.trayUsages || [],
    redact: !!s.redact, redactPersonal: !!s.redactPersonal, redactKinds: s.redactKinds || {}, redactWords: s.redactWords || [], redactWordsAnyCase: !!s.redactWordsAnyCase, redactWordsWhole: !!s.redactWordsWhole, redactShape: !!s.redactShape, codexWarmup: s.codexWarmup || "",
    codexWarmAt: s.codexWarmAt || "",
    codexWarmAts: warmTimes(s.codexWarmAts, s.codexWarmAt), checkinAt: s.checkinAt || "", signInLinkOnly: !!s.signInLinkOnly,
    replyModel: s.replyModel || "", noLoopGuard: !!s.noLoopGuard, refusalRetries: s.refusalRetries ?? null, retryAfterCap: s.retryAfterCap ?? null,
    noUpdatePill: !!s.noUpdatePill, noAutoUpdate: !!s.noAutoUpdate, updateEvery: s.updateEvery || 360, autoRestart: !!s.autoRestart, noAutoDownload: !!s.noAutoDownload, updateChannel: s.updateChannel || "",
    trayUsage: s.trayUsage || "", trayUsageEvery: s.trayUsageEvery || 3, trayNoLogos: !!s.trayNoLogos, trayNoBird: !!s.trayNoBird, trayNoNumber: !!s.trayNoNumber, trayPace: !!s.trayPace, trayNoCost: !!s.trayNoCost, trayWindows: s.trayWindows || {}, vision: s.vision || "", visionEffort: s.visionEffort || "", searcherEffort: s.searcherEffort || "", imageGen: s.imageGen || "", videoGen: s.videoGen || "", imageTimeout: s.imageTimeout || 0, classifyTimeout: s.classifyTimeout || 0, searcher: s.searcher || "", searchFirst: s.searchFirst || "", currency: s.currency || "usd", trayCurrency: s.trayCurrency || "",
    chineseUnits: !!s.chineseUnits, dayStart: s.dayStart || 0, usageAlert: s.usageAlert || 0, balanceAlert: s.balanceAlert || 0, resetReminder: s.resetReminder || 0,
    turnDoneAlert: s.turnDoneAlert || 0, maskAlert: !!s.maskAlert };
}

// savePrefs sends what the page was drawn with (prefsBase) and the choice
// made on it. Saves go one after another, each with the choices before it:
// two quick ones (a theme, then a language) undid each other. The page is
// drawn again once the last is in.
let prefsBase = {}, prefsQueue = Promise.resolve(), prefsQueued = 0;
function savePrefs(body) {
  const change = Object.fromEntries(Object.entries(body).filter(([k, v]) => JSON.stringify(v) !== JSON.stringify(prefsBase[k])));
  prefsQueued++;
  // a save waiting its turn counts as under way
  prefsQueue = writingPrefs(prefsQueue.catch(() => {}).then(async () => {
    let failed = false;
    try {
      prefs = await api("settings", { ...prefsKeep(prefs), ...change });
      if (state) state.settings = prefs;
    } catch (e) {
      failed = true;
      statusErr(e);
    }
    if (--prefsQueued) return;
    // what is saved, a choice that failed put back
    const spoke = applyPrefs(prefs);
    renderSettings();
    if (spoke) { renderAgents(); providers = null; usage = null; }
    if (!failed) status(t("Saved"), "ok", 1500);
  }));
  return prefsQueue;
}


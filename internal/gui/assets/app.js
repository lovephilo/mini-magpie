// magpie — one state object per view, rendered into a list. No framework.
const $ = (s) => document.querySelector(s);
const $$ = (s) => document.querySelectorAll(s);
const params = new URLSearchParams(location.search);
const mode = params.get("mode") || "window";
// focus without a scroll, as every focus call here asks
const NO_SCROLL = { preventScroll: true };
// loadAsset imports a lazy script from the assets root regardless of caller path.
const loadAsset = (file) => import(new URL(file, document.baseURI).href);
// a Mac window hidden by orderOut leaves its page drawing: the app says so (#4293)
let outOfSight = false, asleep;
for (const [k, off] of [["hidden", true], ["visibilityState", "hidden"]]) {
  const own = Object.getOwnPropertyDescriptor(Document.prototype, k)?.get;
  try { own && Object.defineProperty(Document.prototype, k, { configurable: true, get() { return outOfSight ? off : own.call(this); } }); } catch {}
}
window.magpieWindowVisibility = (v) => {
  if (outOfSight !== v) return;
  outOfSight = !v;
  const c = document.documentElement.classList;
  c.toggle("magpie-out-of-sight", outOfSight);
  // out of sight 30s: let go of layers, laid out now since a hidden page
  // never draws (#5530)
  clearTimeout(asleep); c.remove("magpie-asleep");
  if (outOfSight && mode == "window") asleep = setTimeout(() => { c.add("magpie-asleep"); document.body.offsetWidth; }, 3e4);
  document.dispatchEvent(new Event("visibilitychange"));
};
addEventListener("focus", () => magpieWindowVisibility(true)); // focused is on screen
// kept: magpie.<k> in localStorage as JSON; d when none, not d's kind or
// unreadable. keep writes one, for this time only if it can't be kept
function kept(k, d) { try { const v = JSON.parse(localStorage.getItem("magpie." + k)); return v && typeof v == typeof d && Array.isArray(v) == Array.isArray(d) ? v : d; } catch { return d; } }
function keep(k, v) { try { localStorage.setItem("magpie." + k, JSON.stringify(v)); } catch {} }
// The panel stays attached to the tray; on Linux it is dragged by its
// header, as KWin places a Wayland window with no title bar (#1283, #1430).
if (mode === "panel" && !document.body.classList.contains("linux")) $("header.top").style.setProperty("--wails-draggable", "no-drag");
// `magpie web`: the page in a browser tab, with no window of the app's
// around it — it opens links itself, and what is the desktop's is left out
const web = !!window.bootPrefs?.web;
// the version that served this page, for servedAnew
const pageVersion = window.bootPrefs?.version || "";
// magpie web seen from another computer: localhost is the viewer's (curtinp118)
const remotePage = web && !/^(localhost|127(\.\d+){3}|\[::1\]|::1)$/i.test(location.hostname);
// layout.js applies the mode and platform before the header can paint.
// Gateway mode (gatewaymode.go): magpie web serving only other computers'
// agents leaves out this one's agents' pages (Agents, the Library but MCP)
// and settings, until Settings › General turns it off.
let gatewayMode = web && !!window.bootPrefs?.gateway;
const GATEWAY_HIDES = ["agents"];
// Plugins › Built-in (builtins.go, Lxxyx): the window's parts switched off,
// by id. data-feature="<id>" leaves by a style while off; its tab leaves the
// nav (navHides), a link opens Agents (show), Settings skips its rows.
// boot.js says which before paint, applyFeatures after. data-feature-off is
// there only while off: where a page says what went (bigbenniu).
let featuresOff = new Set(window.bootPrefs?.featuresOff || []);
const featureSel = () => [...featuresOff].map((id) => `[data-feature~="${id}"]`).join(",");
const featureHides = (n) => { const sel = featureSel(); return !!sel && !!n?.closest(sel); };
function featureStyle() {
  let st = document.getElementById("featureStyle");
  if (!st) {
    st = document.createElement("style");
    st.id = "featureStyle";
    document.head.append(st);
  }
  const sel = featureSel(), off = [...featuresOff].map((id) => `[data-feature-off~="${id}"]`).join(",");
  st.textContent = (sel ? sel + "{display:none!important}" : "") +
    (off ? `[data-feature-off]:not(${off})` : "[data-feature-off]") + "{display:none!important}";
}
featureStyle();
// a page a plugin adds (kernel.js) that draws from /api/providers, as the
// Gateway page does: read with Providers and Routing, and drawn through its
// hooks
const providersPage = (v) => magpie.page(v)?.loads === "providers";
// The window is dragged by its header, and only where the header says so
// (--wails-draggable), so the tabs and buttons in it stay plain clicks.
// Outside the app — a browser on the gateway's page, or on `magpie web` —
// there is no runtime, and it isn't asked for (a 404 in the browser's
// console, Jorben on Discord).
// The panel also needs runtime readiness to drain Go's queued ExecJS calls.
const winRuntime = !web ? import("/wails/runtime.js").catch(() => null) : Promise.resolve(null);
// theme.js already applied the theme and text size before the first paint.
if (window.bootPrefs) setLocale(window.bootPrefs.lang);

let state = { agents: [], profiles: [], catalog: "", settings: {} };
let prefs = null; // the settings page: theme, lang, version, dir, gateway
let providers = null; // { providers, presets, gateway }
let view = "agents";
let backTo = null, jumpNext = false; // Back (jumpFrom)
let showAllAgents = false; // the agents no one has set anything on, folded away
// under them, the ones hidden by hand: a fold of their own, shut until asked
let showHiddenAgents = false;
let period = "today"; // usage window
let usage = null;   // last usage summary
let quotas = null;  // latest subscription/account allowances
let quotasAt = 0;   // when they came in
let quotasKept = false; // panel's last cached read, shown while fresh read lands (#3160)
let pick = null; // { agent, field, options, items, cursor, anchor }
// provider id being edited; { preset } or { custom: true } for a new one
let editing = null;
let draft = null; // the editor's working copy
let naming = null; // the provider whose models' names and levels are open in its editor
let advanced = null; // { of, open }: the editor's Advanced as it was opened or closed by hand, kept by
// what the editor edits (editing), not its draft: a move to the plugin or a
// refresh made under it starts a new draft, and the fold stays as left
let adding = false; // the preset sheet is open
// a magpie://import link waiting for a yes: { provider, error, replaces }
let importing = null;
const modelFavorites = new Set(kept("modelFavorites", []));
// A model through magpie is starred as its catalog id, which is the same in
// every agent; the agent's own models by their value. Stars kept by value
// before still count.
const favoriteKey = (o) => o.ref || o.value;
const isFavorite = (o) => modelFavorites.has(favoriteKey(o)) || modelFavorites.has(o.value);

// The reads the page asks for again and again and mostly finds the same
// (writeJSONSame in api.go): the tag of the answer last read goes with the
// next ask, and an answer that is the same comes back with no body and is
// the object read before. The Sessions tab's ~8 MB list was read, parsed and
// compared every 15 s over a long history.
const sameReads = new Map();
const readsSame = (path) => /^sessions(\?|$)|^sessions\/stats\?/.test(path);
// each such answer's tag: two answers with tags are the same only when they
// are one object, so the Sessions tab needn't compare ~8 MB to know
const readTags = new WeakMap();

// heads, when given, is shown the answer's headers (loadQuotas' X-Magpie-Reading);
// signal, when given, cancels the request (a read the reader moved on from)
async function api(path, body, heads, signal) {
  // a web link is the browser's to open; an app's import link (cindy://)
  // is the host's, where that app and its database are
  if (web && path === "open" && /^https?:/i.test(body.url)) { window.open(body.url, "_blank", "noopener"); return null; }
  // a segment may be an agent id, and omp's named profiles are omp#<name>:
  // left raw, the browser reads #work as the fragment and the request
  // reaches the default omp row (#1187). Only # is encoded: ? = & stay a
  // query string, which encodeURIComponent would turn into a 404.
  path = path.replace(/#/g, "%23");
  const same = body === undefined && readsSame(path);
  const had = same ? sameReads.get(path) : undefined;
  const res = await fetch("/api/" + path, {
    method: body === undefined ? "GET" : "POST",
    headers: had ? { "Content-Type": "application/json", "X-Magpie-Had": had.tag } : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  });
  if (body === undefined) await skelHold();
  heads?.(res.headers);
  if (had && res.ok && res.headers.get("X-Magpie-Same")) return had.data;
  if (res.status === 204) return null;
  // a body that isn't JSON (a proxy's or a plain http.Error) is the error
  // itself, not WebKit's "did not match the expected pattern"
  const text = await res.text();
  let data;
  try { data = text ? JSON.parse(text) : null; } catch {
    throw new Error(notJSON(res, text));
  }
  // a state sends each fields' option list once, as indexes into its
  // options, "*" for a fastFor of the agent's own (shareOptions,
  // statewrite.go)
  if (data?.optionLists) for (const a of data.agents) for (const f of a.fields) if (f.list) f.options = data.optionLists[f.list - 1].map((o) => (o = data.options[o]).fastFor == "*" ? { ...o, fastFor: a.id } : o);
  if (!res.ok) {
    const err = new Error(data?.error || `${res.status} ${res.statusText}`);
    if (data?.code === "runtime_unavailable") {
      err.code = data.code;
      if (data.offline === "stage" || data.offline === "disconnect") err.offline = data.offline;
    }
    // a proxy's failure magpie can explain (netproxy.Why): proxies.js says
    // it in the reader's language
    if (data?.code === "proxy_why") err.proxy = data;
    // magpie has no models to connect an agent to yet: said in the
    // reader's language
    if (data?.code === "no_models") err.message = t("Add a provider or subscription in magpie first, then connect {agent}", { agent: data.agent });
    // magpie has models, and none is left in the agent's model list (#1989)
    if (data?.code === "all_hidden") {
      err.code = data.code;
      err.message = t("None of magpie's models is left in {agent}'s model list: pick one under Model list › Pick, then connect {agent}", { agent: data.agent });
    }
    if (data?.code === "config_blocked") { // a folder magpie can't write: Repair offered
      err.code = data.code;
      err.message = t("magpie can't save into {path}: it belongs to another user", { path: data.blocked });
      setTimeout(() => configBlockedAsk(data.blocked), 0);
    }
    if (data?.why) err.why = data.why; // a failed move's reason, said in the reader's language
    if (data?.changed) err.changed = data.changed; // an undo's parts changed since (davsync/undo-sync)
    if (data?.said) err.message = t(data.said, data); // an i18n.js key (api.go)
    // an account the agent is signed in to, refused removal while it has
    // another: said in the reader's language
    if (data?.code === "signed_in" || data?.code === "signed_in_only") {
      err.code = data.code;
      const v = { agent: { codex: "Codex", claude: "Claude Code" }[data.agent] || data.agent, user: data.user };
      err.message = data.code === "signed_in_only"
        ? t("{agent} is signed in to {user}, the only account in magpie it can be signed in to, and magpie doesn't sign it out: add another account first, or sign out in {agent} itself, then remove this one", v)
        : t("{agent} is signed in to {user} now: sign it in to another of its accounts first (Use on that account), then remove this one", v);
    }
    // a text Import can't add as a routing group (laincatx on X)
    if (data?.code === "share") {
      err.code = data.code;
      err.message = {
        newer: t("This group was shared from a newer magpie (format {n}): update magpie to import it", { n: data.format }),
        no_format: t("This shared group says no format it is in: copy it again with Copy to share"),
        unreadable: t("This shared group can't be read: copy it again with Copy to share"),
        none_here: t("None of the group's models is in your magpie: {models}", { models: data.models }),
      }[data.share] || t("This is not a routing group shared from magpie: copy one with Copy to share in a group's menu");
    }
    // an agent's npm update whose global folder (Program Files) needs an
    // administrator, or RTK's winget for every user, the prompt declined or
    // not to be had (新v学员 on Discord): what to do, in the reader's language
    if (data?.code === "needs_admin") {
      err.code = data.code;
      const v = { agent: data.agent, prefix: data.prefix, cmd: data.command, why: data.reason || "" };
      const where = data.prefix
        ? (data.canceled
          ? t("{agent} is installed in {prefix}, which only an administrator can change, and the administrator prompt was declined.", v)
          : t("{agent} is installed in {prefix}, which only an administrator can change, and magpie couldn't ask Windows for one ({why}).", v))
        : (data.canceled
          ? t("{agent} needs an administrator here, and the administrator prompt was declined.", v)
          : t("{agent} needs an administrator here, and magpie couldn't ask Windows for one ({why}).", v));
      err.message = where + " " + (data.via === "winget"
        ? t("Try again and allow it, or run {cmd} in a terminal opened as administrator.", v)
        : t("Update again and allow it, run {cmd} in a terminal opened as administrator, or move npm's global folder to one of your own (npm config set prefix \"%APPDATA%\\npm\") and install {agent} again.", v));
    }
    throw err;
  }
  // the accounts it names, for Hide accounts to know them (#568); a
  // session's or a library's words aren't looked through
  if (data && typeof data === "object" && !/^(sessions|library|skills|plugins|market)/.test(path)) noteAccounts(data);
  // a list changed since the one the page has (writeJSONRows in api.go):
  // only its new rows are sent, and [from, count] for each run of the old
  const delta = had && res.headers.get("X-Magpie-Delta");
  const was = delta && had.data?.[delta];
  if (Array.isArray(was) && Array.isArray(data?.[delta])) data[delta] = data[delta].flatMap((r) => Array.isArray(r) ? was.slice(r[0], r[0] + r[1]) : [r]);
  const tag = same && res.headers.get("X-Magpie-Tag");
  if (tag) {
    sameReads.set(path, { tag, data });
    if (data && typeof data === "object") readTags.set(data, tag);
  }
  return data;
}

// notJSON is what an answer that isn't magpie's JSON says. A web page is
// a proxy's or a tunnel's own, not magpie's: magpie web behind Cloudflare
// got its 524 page when an install outlasted Cloudflare's 100 seconds,
// shown as "<!DOCTYPE html> <!--[if lt IE 7]>…" (precisionz, #2032). It is
// said by its title, and a timeout says magpie may still be finishing.
function notJSON(res, text) {
  const body = text.trim();
  const html = /text\/html/i.test(res.headers.get("content-type") || "") || /^<(!doctype|html|head|body)\b/i.test(body);
  if (!html) return body.slice(0, 200) || `${res.status} ${res.statusText}`;
  let title = "";
  try { title = new DOMParser().parseFromString(body, "text/html").title.replace(/\s+/g, " ").trim(); } catch {}
  const what = title || `${res.status} ${res.statusText}`.trim();
  // 504 and Cloudflare's 524: it stopped waiting, magpie didn't stop
  if (res.status === 504 || res.status === 524) return t("A proxy in front of magpie stopped waiting; magpie may still be finishing, check again in a minute ({what})", { what });
  return t("A proxy in front of magpie answered, not magpie ({what})", { what });
}

// blurOnEnter has Enter in a field commit it (by blur), its keys kept from the page
const blurOnEnter = (i) => { i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") i.blur(); }; };

// el makes a tag with a class and its content: text, or a node put inside
// it as it is, never written out as "[object HTMLButtonElement]" (#2181).
function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text instanceof Node) e.append(text);
  else if (text !== undefined) e.textContent = text;
  return e;
}
// replaceKeeping is parent.replaceChildren(...nodes) that leaves a node
// already in parent where it is, rather than taking it out and putting it
// back. A filter redrawn from its own input event is one: taken out of the
// page while an IME commits, it gets the text twice (#1055: 1, 2 → 1122).
function replaceKeeping(parent, nodes) {
  const keep = new Set(nodes);
  for (const n of [...parent.childNodes]) if (!keep.has(n)) n.remove();
  let at = parent.firstChild;
  for (const n of nodes) {
    if (n === at) at = at.nextSibling;
    else parent.insertBefore(n, at);
  }
}
function svg(d, size = 12, stroke = 1.6) {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 16 16");
  s.setAttribute("width", size);
  s.setAttribute("height", size);
  s.innerHTML = `<path d="${d}" fill="none" stroke="currentColor" stroke-width="${stroke}" stroke-linecap="round" stroke-linejoin="round"/>`;
  return s;
}
const CHEV = "m5.5 6.5 2.5 2.5 2.5-2.5";
// three dots, a row's actions (drawn with a thick round stroke)
const DOTS = "M3.5 8h.01M8 8h.01M12.5 8h.01";
const CHEV_R = "m6.5 4.5 3 3.5-3 3.5";
const CHECK = "m3.5 8.5 3 3 6-7";
const CROSS = "M4.5 4.5l7 7M11.5 4.5l-7 7";
const PLUS = "M8 3.5v9M3.5 8h9";
const OUT = "M6.5 3.5h-3v9h9v-3M9 3.5h3.5V7M12.5 3.5 7.5 8.5";
const PLAY_ICON = "M5.5 3.75v8.5L12.25 8z";
const COPY_ICON = "M5.5 5.5V3.5h7v7h-2M3.5 5.5h7v7h-7z";
const PENCIL = "M3.5 12.5l.5-2.5 6.8-6.8a1.2 1.2 0 0 1 1.7 0l.3.3a1.2 1.2 0 0 1 0 1.7L6 12z M9.8 4.2l2 2";
const PUZZLE = "M6.2 2.8h2.3a1.3 1.3 0 1 1 2.5 0h2.2V5a1.3 1.3 0 1 0 0 2.6v5.6H3V7.6a1.3 1.3 0 1 1 0-2.6V2.8z";

// A brand icon: colour logos are images, mono logos take the text colour.
let keptIcons = null;
function keepIcons(...roots) {
  keptIcons = new Map();
  for (const r of roots) for (const e of r.querySelectorAll(".ic[data-icon]")) {
    if (!keptIcons.has(e.dataset.icon)) keptIcons.set(e.dataset.icon, []);
    keptIcons.get(e.dataset.icon).push(e);
  }
}
// A mono logo is a CSS mask, which a redrawn row can paint empty until it
// loads again (#1847): each loaded picture is kept by a span on a hidden
// shelf, and tried once, not once per logo.
const maskLoads = new Map();
let maskShelf = null;
function maskSpan(src, failed) {
  // a url() in a variable is read against the stylesheet that uses it,
  // and a plugin's sits in its own folder: the picture named in full
  const pic = `url("${new URL(src, document.baseURI).href}")`;
  const m = el("span", "mask");
  m.style.setProperty("--i", pic);
  let load = maskLoads.get(src);
  if (!load) {
    load = new Promise((done) => {
      const probe = new Image();
      probe.onload = () => done(true);
      probe.onerror = () => done(false);
      probe.src = src;
    });
    load.then((ok) => {
      if (!ok) return;
      if (!maskShelf) {
        maskShelf = el("div", "mask-shelf");
        maskShelf.setAttribute("aria-hidden", "true");
        document.body.append(maskShelf);
      }
      const k = el("span", "mask");
      k.style.setProperty("--i", pic);
      maskShelf.append(k);
    });
    maskLoads.set(src, load);
  }
  if (failed) load.then((ok) => ok || failed());
  return m;
}
// A picture in one near-black or near-white tone (Open Design's #26251E,
// chen2652) can't be seen on the ground of that tone: once it is in, it is
// drawn as a mono logo is, a mask in the text colour. Judged once a picture.
const oneTone = new Map();
function toneCheck(img) {
  const swap = () => oneTone.get(img.src) && img.parentNode && img.replaceWith(maskSpan(img.src));
  if (oneTone.has(img.src)) return swap();
  img.addEventListener("load", () => {
    if (!oneTone.has(img.src)) {
      let one = false;
      try {
        const x = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
        x.canvas.width = x.canvas.height = 24;
        x.drawImage(img, 0, 0, 24, 24);
        const d = x.getImageData(0, 0, 24, 24).data, lo = [255, 255, 255], hi = [0, 0, 0];
        let n = 0;
        for (let i = 0; i < d.length; i += 4) if (d[i + 3] >= 200 && ++n) for (let k = 0; k < 3; k++) lo[k] = Math.min(lo[k], d[i + k]), hi[k] = Math.max(hi[k], d[i + k]);
        one = n > 0 && hi.every((v, k) => v - lo[k] <= 24) && (Math.max(...hi) <= 72 || Math.min(...lo) >= 224);
      } catch {}
      oneTone.set(img.src, one);
    }
    swap();
  }, { once: true });
}
const pngIcons = new Set(["aigocode", "crush", "zcode", "alma", "hanako", "cindy", "lody", "typesafe", "atomcode", "snow", "mlx-serve", "gpustack", "mothx", "zoo-code", "kimi-code-desktop", "openbot", "avibe", "kun", "nowledge-mem"]);

// lazy: a picture in a long list (Plugins' rows) is asked for near the
// screen: each SVG an <img> draws is a ~0.6 MB webview document, kept (#909)
function icon(name, lazy) {
  const kept = keptIcons?.get(name || "")?.shift();
  if (kept) { kept.removeAttribute("title"); return kept; }
  const e = el("span", "ic");
  e.dataset.icon = name || "";
  if (name === "generic") {
    e.classList.add("generic");
    e.append(svg("M8 2.2 13.2 5.1v5.8L8 13.8 2.8 10.9V5.1Z M8 8v5.8 M2.8 5.1 8 8l5.2-2.9", 16, 1.4));
    return e;
  }
  if (name?.startsWith("file:")) {
    // a picture the user gave their own provider
    const img = el("img");
    if (lazy) img.loading = "lazy";
    img.src = "/api/icons/" + encodeURIComponent(name.slice(5));
    img.alt = "";
    img.draggable = false;
    img.onerror = () => e.replaceWith(icon("generic"));
    e.append(img);
    toneCheck(img);
    return e;
  }
  // a URL: the server keeps pictures (file:…), never the page
  if (/[:/]/.test(name)) return icon("generic");
  if (name) {
    if (name.endsWith("-color") || pngIcons.has(name)) {
      const img = el("img");
      if (lazy) img.loading = "lazy";
      img.src = `icons/${name}.${pngIcons.has(name) ? "png" : "svg"}`;
      img.alt = "";
      img.draggable = false;
      e.append(img);
      toneCheck(img);
    } else {
      // a mask that fails to load draws nothing, and says nothing
      e.append(maskSpan(`icons/${name}.svg`, () => {
        e.classList.add("generic");
        e.replaceChildren(...icon("generic").childNodes);
      }));
    }
    return e;
  }
  e.classList.add("blank");
  return e;
}

// a change done: its line, with the agent's notice (a warning) when there is one
const saidOk = (msg, ms) => state.notice ? status(withNotice(msg, state.notice), "warn", 9000) : status(msg, "ok", ms);
// statusErr: a failed call's message, as the status line's error
function statusErr(e) { status(e.message, "err"); }
function statusTErr(e) { status(t(e.message), "err"); }
function settingsErr(e) { statusTErr(e); renderSettings(); }
function status(msg, kind = "", ms = kind === "err" ? 8000 : 3500) {
  const s = $("#status");
  s.textContent = msg;
  s.title = msg;
  s.className = "status " + kind;
  s.setAttribute("role", kind === "err" ? "alert" : "status");
  // with a dialog open the footer is under its scrim, and a line longer than
  // the footer is cut there (littleHong): the pill floats over both, wrapped
  const m = $("#modal");
  s.classList.toggle("lift", !!msg && (!m.hidden && !m.classList.contains("out") || s.scrollWidth > s.clientWidth));
  clearTimeout(status.t);
  if (!msg) return;
  // as long as a long one takes to read, 15s at most (water5433), and while the pointer is on it
  const end = (w) => status.t = setTimeout(() => { s.textContent = ""; s.className = "status"; }, w);
  s.onmouseenter = () => clearTimeout(status.t);
  s.onmouseleave = () => end(2000);
  end(Math.max(ms, Math.min(msg.length * 80, 15000)));
}


// ---------- gateway view ----------
//
// The gateway is one local endpoint speaking five APIs; this tab is the
// page that gets anything else connected to it: base URL, key, model ids,
// and a snippet in whichever language the reader is holding.

// copy asks magpie for the clipboard (the window refuses the page's API),
// then the page's API, then the old copy command (plain-http `magpie web`).
// magpie refuses a copy it can't read back (#1881); none copying, the page
// shows the text to copy by hand.
async function copy(text, what, btn, message) {
  const done = () => { status(message || t("{what} copied", { what }), "ok"); flashCopied(btn); };
  const res = await fetch("/api/copy", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ text }) }).catch(() => null);
  if (res && res.ok) return done();
  try { await navigator.clipboard.writeText(text); return done(); } catch {}
  if (copyByCommand(text)) return done();
  status(t("Couldn't copy. Select it here and copy it yourself: {text}", { text }), "err");
}

// copyByCommand copies text with the page's copy command, through a
// textarea out of sight that is never scrolled to, the focus going back
// where it was.
function copyByCommand(text) {
  const was = document.activeElement;
  const box = document.createElement("textarea");
  box.value = text;
  box.setAttribute("readonly", "");
  box.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none";
  document.body.append(box);
  let ok = false;
  try {
    box.focus(NO_SCROLL);
    box.select();
    ok = document.execCommand("copy");
  } catch { ok = false; }
  box.remove();
  if (was && was.focus) was.focus(NO_SCROLL);
  return ok;
}

// flashCopied answers on the button itself: the icon becomes a tick and
// the button takes a green breath, then it reverts on its own. The footer
// toast says what was copied; this says it landed. Clicking again restarts
// the pop and re-arms the timer.
function flashCopied(b) {
  if (!b) return;
  b.classList.remove("done");
  void b.offsetWidth; // restart the animation when clicked again
  b.classList.add("done");
  b.title = t("Copied");
  b.replaceChildren(svg(CHECK, 12, 1.7));
  clearTimeout(b.copiedT);
  b.copiedT = setTimeout(() => {
    b.classList.remove("done");
    b.title = t("Copy");
    b.replaceChildren(svg(COPY_ICON, 12, 1.5));
  }, 1200);
}

function copyBtn(text, what, message) {
  const b = el("button", "copy");
  b.title = t("Copy");
  b.append(svg(COPY_ICON, 12, 1.5));
  b.onclick = (ev) => { ev.stopPropagation(); copy(text, what, b, message); };
  return b;
}

// a decision model on the list: one only System One asks, never an agent
const decideEntry = (m) => !m.group && !!m.provider?.id && decidesModel(m.provider, m.id.slice(m.provider.id.length + 1));

let segsMade = 0;
const segsOO = (on, fn) => segs([["off", t("Off")], ["on", t("On")]], on ? "on" : "off", (v) => fn(v === "on"));
function segs(items, current, onPick) {
  const box = el("div", "segs");
  const kind = items.map(([id]) => id).join("|");
  box.dataset.kind = kind;
  // its thumb is kept by its place (segsPlace), not its options
  let key = kind + "#" + ++segsMade;
  for (const [id, name] of items) {
    const b = el("button", "opt" + (id === current ? " on" : ""), name);
    b.type = "button";
    b.dataset.seg = id;
    b.setAttribute("aria-pressed", String(id === current));
    b.onclick = () => {
      for (const x of box.querySelectorAll(".opt")) {
        x.classList.toggle("on", x === b);
        x.setAttribute("aria-pressed", String(x === b));
      }
      slide(box, key);
      onPick(id);
    };
    box.append(b);
  }
  if (!segsDue.length) queueMicrotask(segsFlush);
  segsDue.push([box, (place) => (key = place || key)]);
  return box;
}
// controls placed and slid together once in the page (#5310)
const segsDue = [];
function segsFlush() {
  const due = segsDue.splice(0), homes = new Map();
  slides(due.map(([box, place]) => [box, place(segsPlace(box, homes))]));
}
// where a control is: the nearest id, and which of its kind there; "" if not in the page
function segsPlace(box, homes = new Map()) {
  const home = box.isConnected && box.parentElement.closest("[id]");
  if (!home) return "";
  let at = homes.get(home);
  if (!at) {
    const n = {};
    homes.set(home, (at = new Map()));
    for (const x of home.querySelectorAll(".segs")) at.set(x, (n[x.dataset.kind] ??= -1, ++n[x.dataset.kind]));
  }
  return box.dataset.kind + "@" + home.id + ":" + at.get(box);
}
// A tap with a mouseup and no click (refeccd, Tap to click) clicks its control.
// WebKit before bug 329642 may, a text field focused, release a tap before its
// press: such a press (tapBack) clicks its control, and its paired click is dropped.
let tapBack = false;
{
  let d, clicked, held = false, loose = null, eat = false, wait = 0;
  const mouse = (e) => e.isTrusted && e.isPrimary && !e.button && e.pointerType === "mouse";
  const sel = 'button, a[href], summary, label, .opt, [role="button"], [role="tab"], [role="switch"], [role="checkbox"], [role="radio"], [role="menuitem"], [role="option"]';
  const drag = (el) => getComputedStyle(el).getPropertyValue("--wails-draggable").trim() === "drag";
  const fire = (el) => { if (el && !clicked && el.isConnected && !el.disabled && !el.closest('[inert], [aria-disabled="true"]') && !drag(el)) el.click(); };
  const press = (el) => { clicked = false; setTimeout(() => fire(el), 30); };
  addEventListener("pointerup", (e) => {
    if (!mouse(e)) return;
    // let go soon after: a press in order after all
    if (wait) clearTimeout(wait), wait = 0, tapBack = false, held = true;
    eat = tapBack;
    loose = held ? null : { t: performance.now(), x: e.clientX, y: e.clientY };
    held = tapBack = false;
  }, true);
  addEventListener("pointerdown", (e) => {
    if (!mouse(e)) return;
    const u = loose;
    loose = null;
    eat = false;
    tapBack = !!u && performance.now() - u.t < 300 && Math.hypot(e.clientX - u.x, e.clientY - u.y) < 12;
    held = !tapBack;
    const el = tapBack && e.target.closest?.(sel);
    if (tapBack) clicked = false, wait = setTimeout(() => { wait = 0; fire(el); }, 100);
  }, true);
  addEventListener("mousedown", (e) => {
    const el = !tapBack && e.isTrusted && !e.button && e.target.closest?.(sel);
    d = el && { el, t: performance.now(), x: e.clientX, y: e.clientY };
  }, true);
  addEventListener("click", (e) => {
    if (eat && e.isTrusted && e.detail) {
      eat = false;
      e.stopImmediatePropagation();
      e.preventDefault();
      return;
    }
    clicked = true;
  }, true);
  addEventListener("mouseup", (e) => {
    const p = d;
    d = null;
    if (p && e.isTrusted && !e.button && p.el.contains(e.target) && performance.now() - p.t < 300 && Math.hypot(e.clientX - p.x, e.clientY - p.y) < 12) press(p.el);
  }, true);
}

// A press still picks its option when the control is redrawn before it is let
// go (no click came), or a mouse tap slid off it within tapLike's bounds.
let segsPress = null;
const optAt = (b) => [...b.parentElement.querySelectorAll(":scope > .opt")].indexOf(b);
// the same control: same place, as many of its kind, rows the same by data-*
function segsWho(box) {
  const place = segsPlace(box);
  if (!place) return "";
  const home = box.parentElement.closest("[id]"), rows = [];
  for (let n = box.parentElement; n !== home; n = n.parentElement) rows.push(Object.entries(n.dataset).join());
  return [place, [...home.querySelectorAll(".segs")].filter((x) => x.dataset.kind === box.dataset.kind).length, ...rows].join(" ");
}
addEventListener("pointerdown", (e) => {
  const b = !tapBack && e.isPrimary && e.button === 0 && e.pointerType !== "touch" && e.target.closest?.(".segs > .opt");
  segsPress = b ? { b, who: segsWho(b.parentElement), i: optAt(b), t: performance.now(), x: e.clientX, y: e.clientY } : null;
}, true);
addEventListener("pointercancel", () => { segsPress = null; }, true);
addEventListener("pointerup", (e) => {
  const p = segsPress;
  segsPress = null;
  if (!p?.who || !e.isPrimary) return;
  let b;
  if (p.b.isConnected) {
    // a tap that slid off its option: the browser clicks neither
    if (p.b.contains(e.target) || !tapLike(p.t, p.x, p.y, e)) return;
    b = p.b;
  } else {
    b = document.elementFromPoint(e.clientX, e.clientY)?.closest(".segs > .opt");
    if (!b || segsWho(b.parentElement) !== p.who || optAt(b) !== p.i) return;
  }
  let clicked = false;
  const seen = (c) => { if (b.contains(c.target)) clicked = true; };
  addEventListener("click", seen, true);
  setTimeout(() => {
    removeEventListener("click", seen, true);
    // its newest self (#3922)
    if (!clicked) [...document.querySelectorAll(".segs")].find((x) => segsWho(x) === p.who)?.querySelectorAll(":scope > .opt")[p.i]?.click();
  });
}, true);

// An installed list's order, remembered for each list (#481): sortOf(list) is
// the pick (the first if none is stored), sortBy(list, …) the control.
const NAME_SORTS = [["az", "A→Z"], ["za", "Z→A"]];
function sortOf(list, items = NAME_SORTS) {
  let v = "";
  try { v = localStorage.getItem("magpie.sort." + list) || ""; } catch {}
  return items.some(([id]) => id === v) ? v : items[0][0];
}
function sortBy(list, items, onPick) {
  const box = segs(items, sortOf(list, items), (id) => {
    try { localStorage.setItem("magpie.sort." + list, id); } catch {}
    onPick(id);
  });
  box.classList.add("sortby");
  box.dataset.sort = list;
  const tips = { az: t("Names from A to Z"), za: t("Names from Z to A") };
  for (const [i, b] of [...box.querySelectorAll(".opt")].entries()) if (tips[items[i][0]]) b.title = tips[items[i][0]];
  return box;
}
// a comparer of names for a pick: A→Z, or Z→A
const byName = (pick, nameOf = (x) => x.name) => (a, b) => (pick === "za" ? -1 : 1) * nameOf(a).localeCompare(nameOf(b));

// A small highlighter for the four snippet dialects: strings, comments,
// keywords, numbers, calls, and the env vars and flags shells care about.
const KEYWORDS = {
  python: /^(from|import|def|return|await|async|for|in|if|else|None|True|False)$/,
  node: /^(import|from|const|let|await|async|new|return|function|export|default)$/,
  shell: /^(export|curl)$/,
  curl: /^(curl|curl\.exe)$/,
};
function highlight(code, lang) {
  const re = lang === "node"
    ? /("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|`(?:[^`\\]|\\.)*`)|(\/\/.*)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_$][\w$]*)(?=\s*\()|([A-Za-z_$][\w$]*)|(\s+|.)/g
    : /("(?:[^"\\]|\\.)*"|'[^']*')|(#.*)|(\b\d+(?:\.\d+)?\b(?=[,\s\]}]))|(-{1,2}[A-Za-z][\w-]*)|([A-Z][A-Z0-9_]+)(?==)|([A-Za-z_][\w.]*)(?=\s*\()|([A-Za-z_][\w.]*)|(\\\n|`\n)|(\s+|.)/g;
  const out = document.createDocumentFragment();
  const kw = KEYWORDS[lang] || KEYWORDS.shell;
  let m;
  while ((m = re.exec(code))) {
    // an unquoted value after "=" is a string too; found here, as a
    // lookbehind in the pattern is a syntax error before Safari 16.4 (#220)
    if (lang !== "node" && !m[1] && code[m.index - 1] === "=") {
      const v = /\S+/y;
      v.lastIndex = m.index;
      const s = v.exec(code);
      if (s) {
        out.append(el("span", "tk-s", s[0]));
        re.lastIndex = m.index + s[0].length;
        continue;
      }
    }
    let cls = "";
    if (lang === "node") {
      if (m[1]) cls = "s"; else if (m[2]) cls = "c"; else if (m[3]) cls = "n";
      else if (m[4]) cls = kw.test(m[4]) ? "k" : "f"; else if (m[5] && kw.test(m[5])) cls = "k";
    } else {
      if (m[1]) cls = "s"; else if (m[2]) cls = "c"; else if (m[3]) cls = "n"; else if (m[4]) cls = "o";
      else if (m[5]) cls = "v"; else if (m[6]) cls = kw.test(m[6]) ? "k" : "f"; else if (m[7] && kw.test(m[7])) cls = "k";
      else if (m[9]) cls = "o";
    }
    if (cls) out.append(el("span", "tk-" + cls, m[0]));
    else out.append(m[0]);
  }
  return out;
}

// What agents are told of a model on the Gateway list (ARNO on Discord:
// 支持显示模型或者模型组更多的信息): its reasoning levels, whether it takes
// images and the context it holds, as small chips at the row's end, and in
// full in their tooltip; a group's are what its members all have, and the
// tooltip names its models.
const IMAGE_GLYPH = "M2.5 3.5h11v9h-11zM2.5 10.5l3.25-3.25 3 3 2-2 2.75 2.75M10.25 6.75a.75.75 0 1 0 0-.01";
function effortSpan(levels) {
  const say = levels.map((l) => t(l));
  return say.length > 2 ? `${say[0]}–${say[say.length - 1]}` : say.join(" / ");
}
function modelInfo(m) {
  const box = el("span", "minfo");
  const lines = [];
  const levels = m.efforts || [];
  // a decision model answers a routing group's questions, it doesn't reason
  if (decideEntry(m)) lines.push(t("Decision model: routing groups ask it, agents never see it"));
  else if (levels.length) {
    box.append(el("span", "badge mi-effort", effortSpan(levels)));
    // a group's levels are not its own: they are the ones every model in it
    // has, as its images are whichever member's and its window the largest's
    lines.push(m.group
      ? t("Reasoning: {levels} (the levels every model in it has)", { levels: levels.map((l) => t(l)).join(", ") })
      : t("Reasoning: {levels}", { levels: levels.map((l) => t(l)).join(", ") }));
  } else lines.push(t("Reasoning levels: none known"));
  // nothing read of its images either way: magpie counts it text-only for a
  // describer (gateway.blindTo), which is not the same as its list saying so,
  // so it is not called text-only here either. Only a model that carries the
  // flag is unknown; one magpie has an answer for carries no such key at all.
  const imgUnknown = m.imagesUnknown === true;
  if (m.images) {
    const c = el("span", "badge mi-img");
    c.append(svg(IMAGE_GLYPH, 11, 1.4));
    box.append(c);
  }
  lines.push(t(imgUnknown ? "Images: not known" : m.images ? (m.group ? "Accepts images (one of its models does)" : "Accepts images") : "Text only"));
  if (m.context) {
    box.append(el("span", "badge mi-ctx", ctxShort(m.context)));
    lines.push(t(m.group ? "Context: {n} tokens (the largest of its models')" : "Context: {n} tokens", { n: m.context.toLocaleString(intlLang()) }));
  }
  if (m.output) lines.push(t("Output: up to {n} tokens", { n: m.output.toLocaleString(intlLang()) }));
  if (m.group && m.members?.length) lines.push(t("Models: {models}", { models: m.members.join(", ") }));
  box.title = lines.join("\n");
  return box;
}

// backdropClick(el, on) says whether a click on el is one on its backdrop:
// pressed and let go both where on(e) says the backdrop is: a selection
// dragged out of a field (#1373) clicks the backdrop too. Every dialog that
// closes from its backdrop asks this.
function backdropClick(el, on = (e) => e.target === el) {
  let down = false, up = false;
  el.addEventListener("pointerdown", (e) => { down = on(e); up = false; }, true);
  el.addEventListener("pointerup", (e) => { up = down && on(e); }, true);
  return (e) => up && on(e);
}

// ---------- modal ----------
// The provider editor opens as a dialog over the page; Escape, the backdrop
// or Cancel close it. As on iOS it grows out of what was pressed, on a
// spring, and closing folds it back into that (still there, re-rendered or
// not); with nothing pressed it rises from a little below.
const SPRING = CSS.supports?.("animation-timing-function", "linear(0, 1)")
  ? "linear(0, 0.0203, 0.0723, 0.1448, 0.2292, 0.3188, 0.4086, 0.4951, 0.576, 0.6498, 0.7157, 0.7735, 0.8232, 0.8654, 0.9005, 0.9293, 0.9525, 0.9708, 0.9849, 0.9956, 1.0033, 1.0087, 1.0122, 1.0142, 1.015, 1.0151, 1.0146, 1.0136, 1.0124, 1.0111, 1.0097, 1.0084, 1.0071, 1.0059, 1.0049, 1.0039, 1.0031, 1.0024, 1.0018, 1.0013, 1)"
  : "cubic-bezier(.2, .9, .25, 1.02)";
const IOS_EASE = "cubic-bezier(.32, .72, 0, 1)";
// a declaration, so code above it can ask too
// the system's Reduce Motion, or Settings' (#3813)
function calm() { return document.documentElement.dataset.motion === "reduce" || matchMedia("(prefers-reduced-motion: reduce)").matches; }
// Settings' Loading bird turned off: no bird on a skeleton or a README
function birdOff() { return document.documentElement.dataset.bird === "off"; }
// magpie's bird in parts, its wing and tail free to move (the header's logo
// holds the shapes)
const BIRD = `<svg viewBox="0 0 44 44"><use href="#bird" clip-path="url(#bird-body)"/><g class="tail"><use href="#bird" clip-path="url(#bird-tail)"/></g><g class="wing"><use href="#bird" clip-path="url(#bird-wing)"/></g></svg>`;
// what is loading, with magpie's bird on it (the owner, after the plugin
// page's README): skeletons still up after a moment, as on a slow page, get
// the bird. It drops onto one, hops from bar to bar, each bar giving under
const SKEL = ".skeleton, .pm-card.ghost .sk";
// the skeletons a reader sees now: on screen, big enough to stand on, and
// not under a dialog or out of their scroller
function skelSeen() {
  const out = [];
  for (const s of document.querySelectorAll(SKEL)) {
    const r = s.getBoundingClientRect();
    if (r.width < 16 || r.height < 4 || r.top < 24 || r.bottom > innerHeight || r.left < 0 || r.right > innerWidth) continue;
    const hit = document.elementFromPoint(r.left + r.width / 2, r.top + Math.min(r.height / 2, 3));
    // a bar that lets clicks through hits what holds it
    if (hit && (s.contains(hit) || hit.contains(s))) out.push(s);
  }
  return out;
}
// It looks every 250ms only while a skeleton is in the page: an observer
// starts the look when one is added, the look stops itself once none is
// left, and with the bird turned off neither runs (a 1-core server:
// Yayoi_no_yume on X).
let skelSince = 0, skelFlying = false, skelTick = 0;
// Once come, the bird lands three times (~1.6s) before a read goes in (the
// owner, 10-30). At most 3s: a hidden window draws no frames.
let skelGate = null, skelWaiting = 0;
async function skelHold() {
  if (!skelGate) return;
  skelWaiting++;
  try { await skelGate; } finally { skelWaiting--; }
}
const skelAdded = new MutationObserver((recs) => {
  for (const r of recs) for (const n of r.addedNodes) if (n.nodeType === 1 && (n.matches(SKEL) || n.querySelector(SKEL))) return skelWatch();
});
function skelWatch() {
  if (birdOff()) {
    clearInterval(skelTick);
    skelTick = skelSince = 0;
    return skelAdded.disconnect();
  }
  if (skelTick) return;
  if (!document.querySelector(SKEL)) return skelAdded.observe(document.body, { childList: true, subtree: true });
  skelAdded.disconnect();
  skelTick = setInterval(() => {
    if (!skelFlying && !document.querySelector(SKEL)) return (skelSince = 0, clearInterval(skelTick), skelTick = 0, skelWatch());
    if (skelFlying || document.hidden || calm()) return (skelSince = 0);
    if (!skelSince) return (skelSince = Date.now());
    if (Date.now() - skelSince >= 450 && skelSeen().length) skelBird();
  }, 250);
}
skelWatch();
// A form row whose control starts with a text field is set at its top,
// its name on the field's first line (app.css, .at-top). Marked here: a
// :has(+ …) rule held WebKit ~9s a layout on Codex's editor.
const ROW_GRIDS = ".editor, .modal .editor.framed > .ebody, .editor .more .inner, .connect";
const TEXTY = "input:not([type=checkbox], [type=radio], [type=hidden], [type=range], [type=color], [type=file]), textarea";
function textFirst(n) {
  for (let i = 0; i < 4 && n; i++, n = n.firstElementChild) if (n.matches(TEXTY)) return true;
  return false;
}
function settleRows(recs) {
  const grids = new Set();
  for (const r of recs) {
    const g = r.target.closest?.(ROW_GRIDS);
    if (g) grids.add(g);
    for (const n of r.addedNodes) if (n.nodeType === 1) for (const x of n.matches(ROW_GRIDS) ? [n] : n.querySelectorAll(ROW_GRIDS)) grids.add(x);
  }
  for (const g of grids) for (const c of g.children) {
    if (c.tagName !== "LABEL") { c.classList.toggle("at-top", textFirst(c)); continue; }
    const nx = c.nextElementSibling;
    c.classList.toggle("at-top", !!nx && textFirst(nx));
    c.classList.toggle("by-json", !!nx && (nx.matches(".extra-body") || !!nx.querySelector(":scope > .extra-body")));
  }
}
new MutationObserver(settleRows).observe(document.body, { childList: true, subtree: true });
async function skelBird() {
  skelFlying = true;
  let release;
  const gate = skelGate = new Promise((ok) => { release = () => { if (skelGate === gate) skelGate = null; ok(); }; });
  setTimeout(release, 3000);
  const b = el("div", "sk-bird roam");
  b.innerHTML = BIRD;
  document.body.append(b);
  let x = 0, y = 0, f = 1, r = 0, sx = 1, sy = 1;
  const put = (o) => { ({ x = x, y = y, f = f, r = r, sx = sx, sy = sy } = o); b.style.transform = `translate(${x}px,${y}px) rotate(${r * f}deg) scale(${f * sx},${sy})`; };
  const tween = (ms, fn, ease = (t) => t) => new Promise((ok) => {
    const t0 = performance.now();
    const step = (now) => { const t = Math.min(1, (now - t0) / ms); fn(ease(t), t); t < 1 ? requestAnimationFrame(step) : ok(); };
    requestAnimationFrame(step);
  });
  const easeIn = (t) => t * t * t, easeOut = (t) => 1 - (1 - t) ** 3;
  // where on a bar it lands: somewhere along it, clear of its ends
  const spot = (s) => { const q = s.getBoundingClientRect(); return { x: q.left + Math.min(14, q.width / 3) + Math.random() * Math.max(0, q.width - 2 * Math.min(14, q.width / 3)), y: q.top }; };
  // the next bar: the nearest one after this one, and back to the first
  const next = (s) => {
    const seen = skelSeen().filter((t) => t !== s);
    if (!seen.length || !s?.isConnected) return seen[0];
    const after = seen.filter((t) => s.compareDocumentPosition(t) & Node.DOCUMENT_POSITION_FOLLOWING);
    return after[0] || seen[0];
  };
  let s = next(null), quiet = false;
  if (!s) return void (b.remove(), release(), (skelFlying = false));
  try {
    let at = spot(s);
    put({ x: at.x - 24, y: at.y - 40, f: 1 });
    b.animate([{ opacity: 0 }, { opacity: 1 }], 120);
    await tween(300, (e, t) => put({ x: at.x - 24 + 24 * t, y: at.y - 40 + 40 * e, sx: 1 - .05 * t, sy: 1 + .08 * t }), easeIn);
    // its bar gone mid-drop: it fades, never flying over the content
    if (!s.isConnected) return void (quiet = true);
    for (let hops = 0; hops < 400; hops++) {
      // it lands: the bar dips under it and springs back
      s.animate([{ transform: "none" }, { transform: "translateY(3px)", offset: .3 }, { transform: "translateY(-1.2px)", offset: .6 }, { transform: "translateY(.4px)", offset: .8 }, { transform: "none" }], { duration: 560, easing: "ease-out" });
      await tween(130, (e) => put({ y: at.y + 3 * e, sx: 1 + .14 * e, sy: 1 - .18 * e }), easeOut);
      await tween(90, (e) => put({ y: at.y + 3 * (1 - e), sx: 1.14 - .14 * e, sy: .82 + .18 * e }), easeIn);
      // third landing: held reads go in; it stands while the page fills,
      // and leaves only when no bar is left
      if (hops === 2) {
        const held = skelWaiting;
        release();
        if (held) await new Promise((ok) => setTimeout(ok, 160));
      }
      const to = birdOff() ? null : next(s);
      if (!to) break;
      const from = { x, y }, go = spot(to), h = 16 + Math.min(40, Math.hypot(go.x - from.x, go.y - from.y) * .15);
      put({ f: go.x >= from.x ? 1 : -1 });
      await tween(340, (e, t) => {
        put({ x: from.x + (go.x - from.x) * t, y: from.y + (go.y - from.y) * t - h * 4 * t * (1 - t), sx: 1 - .06 * Math.sin(Math.PI * t), sy: 1 + .12 * Math.sin(Math.PI * t), r: (t - .5) * 20 });
      });
      put({ r: 0, sx: 1, sy: 1 });
      if (!to.isConnected) break;
      s = to; at = { x, y };
    }
  } finally {
    release();
    // nothing left to stand on: it flies off, up and away
    if (quiet) await b.animate([{ opacity: 1 }, { opacity: 0, transform: b.style.transform + " scale(.6)" }], { duration: 150, easing: "cubic-bezier(.23, 1, .32, 1)", fill: "forwards" }).finished;
    b.dataset.flap = "";
    const from = { x, y };
    if (!quiet) await tween(480, (e) => put({ x: from.x + (innerWidth + 60 - from.x) * e, y: from.y - (from.y + 80) * e, f: 1, r: -14, sx: 1, sy: 1 }), easeIn);
    b.remove();
    skelFlying = false;
    skelSince = 0;
  }
}
// what was last pressed, and a way to find it again once re-rendered
let pressed = null;
document.addEventListener("pointerdown", (e) => {
  // a provider's logo is its row's handle: pressed, the row opens, and
  // the editor grows from the row drawn again
  const at = e.target.closest?.(".pv-handle")?.closest(".row.provider[data-id]") || e.target.closest?.("[data-pick], .row.provider[data-id], button");
  if (!at || at.closest("#modal")) return;
  const find = at.dataset.pick ? `[data-pick="${CSS.escape(at.dataset.pick)}"]` : at.matches(".row.provider") ? `.row.provider[data-id="${CSS.escape(at.dataset.id)}"]` : null;
  pressed = { el: at, find, time: performance.now(), x: e.clientX };
}, true);
// Text cut short says its whole self on hover (#721), measured then; a
// title the app wrote itself is never touched (data-full-tip).
document.addEventListener("mouseover", (e) => {
  let el = e.target instanceof Element ? e.target : null;
  for (let i = 0; el && i < 4 && getComputedStyle(el).textOverflow !== "ellipsis"; i++) el = el.parentElement;
  if (!el || getComputedStyle(el).textOverflow !== "ellipsis") return;
  const ours = el.hasAttribute("title") && el.getAttribute("title") === el.dataset.fullTip;
  if (el.hasAttribute("title") && !ours) return;
  const full = el.textContent.replace(/\s+/g, " ").trim();
  if (el.scrollWidth > el.clientWidth && full) {
    el.title = full;
    el.dataset.fullTip = full;
  } else if (ours) {
    el.removeAttribute("title");
    el.removeAttribute("data-full-tip");
  }
}, { passive: true });
let modalOrigin = null, modalDone = null;
// originRect: where the dialog came from, as it is now, or null when it's gone
function originRect(o) {
  const at = o && (o.el.isConnected ? o.el : o.find ? document.querySelector(o.find) : null);
  if (!at || at.closest("[hidden]")) return null;
  const r = at.matches(".row.provider") ? rowOwnRect(at, o.x) : at.getBoundingClientRect();
  return r.width && r.height && r.bottom > 0 && r.top < innerHeight ? r : null;
}
// rowOwnRect: a provider row's icon and name, or that much of it round the
// press, for the dialog to grow out of as the add sheet's tiles do (the owner).
function rowOwnRect(row, x) {
  const r = row.getBoundingClientRect(), who = row.querySelector(".who");
  if (!who) return r;
  // where its words end: a range over the block itself spans its width
  let end = who.getBoundingClientRect().left;
  const text = document.createRange(), walk = document.createTreeWalker(who, NodeFilter.SHOW_TEXT);
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    text.selectNodeContents(n);
    end = Math.max(end, text.getBoundingClientRect().right);
  }
  const w = Math.min(r.right, end + 12) - r.left;
  const left = x > r.left + w ? Math.max(r.left, Math.min(r.right - w, x - w / 2)) : r.left;
  return new DOMRect(left, r.top, w, r.height);
}
// fromRect: the transform putting the dialog (at `to`) over the rect `from`
function fromRect(from, to) {
  const s = Math.max(.3, Math.min(1, from.width / to.width));
  const dx = from.left + from.width / 2 - (to.left + to.width / 2), dy = from.top + from.height / 2 - (to.top + to.height / 2);
  return `translate(${dx}px, ${dy}px) scale(${s})`;
}
// morphFrom: the dialog drawn as the rect it grows out of — moved over it,
// scaled, and clipped to its shape, so it opens as that rect growing into
// the dialog and closes back into it.
// At rest the clip stands clear of the dialog so its shadow shows all the
// way (inset can go negative in both engines).
const MORPH_REST = "inset(-100px round 14px)";
function morphFrom(from, to) {
  const s = Math.max(.3, Math.min(1, from.width / to.width));
  const w = Math.min(to.width, from.width / s), h = Math.min(to.height, from.height / s);
  const r = Math.min(10, from.height / 2) / s;
  return { transform: fromRect(from, to), clipPath: `inset(${(to.height - h) / 2}px ${(to.width - w) / 2}px round ${r}px)` };
}
// VEIL_OFF: the backdrop gone. It is the modal's own background and blur, so
// fading the modal's opacity faded the dialog in it too, and a dialog
// folding back into its row was all but gone halfway there; the backdrop
// fades by itself instead.
const VEIL_OFF = { backgroundColor: "rgba(0, 0, 0, 0)", backdropFilter: "blur(0px) saturate(1)", webkitBackdropFilter: "blur(0px) saturate(1)" };
const unveil = (m) => { for (const p of ["opacity", "background-color", "backdrop-filter", "-webkit-backdrop-filter"]) m.style.removeProperty(p); };
let modalReturnFocus = null, modalFormBase = "";
function formValues(box) {
  return JSON.stringify([
    [...box.querySelectorAll("input:not([type=search]), textarea, select")].map((input) =>
      [input.type, input.type === "checkbox" || input.type === "radio" ? input.checked : input.value]),
    [...box.querySelectorAll(".segs button")].map((button) => button.getAttribute("aria-pressed")),
  ]);
}
function modalFormValues() { return formValues($("#modal")); }
function modalFormDirty() {
  return !$("#modal").hidden && !!modalFormBase && modalFormValues() !== modalFormBase;
}
function markModalSaved() { modalFormBase = modalFormValues(); }
let modalBackgroundElements = [];
function modalBackground(inert) {
  if (inert) {
    // A fresh editor may interrupt its closing animation; keep the original background.
    if (modalBackgroundElements.length) return;
    // the picker (#pop) is the dialog's too: a chip in the editor opens it
    // over the dialog, and made inert it let every click through to the
    // fields beneath (#2188)
    const modal = $("#modal"), pop = $("#pop");
    modalBackgroundElements = [...document.body.children].filter((element) =>
      element !== modal && element !== pop && element.tagName !== "SCRIPT" && !element.inert);
    for (const element of modalBackgroundElements) element.inert = true;
  } else {
    for (const element of modalBackgroundElements) element.inert = false;
    modalBackgroundElements = [];
  }
}
$("#modal").addEventListener("keydown", (e) => {
  if (e.key !== "Tab") return;
  const modal = e.currentTarget;
  const controls = [...modal.querySelectorAll('button, input, select, textarea, a[href], [tabindex="0"]')]
    .filter((element) => !element.disabled && element.getClientRects().length && !element.closest("[inert]"));
  if (!controls.length) { e.preventDefault(); modal.querySelector(".dialog").focus(); return; }
  const first = controls[0], last = controls.at(-1);
  const boundary = e.shiftKey ? first : last;
  if (document.activeElement !== boundary && modal.contains(document.activeElement)) return;
  e.preventDefault();
  (e.shiftKey ? last : first).focus();
});
// A dialog stays centred while it fills in, until the reader's first press
// or key (the owner 10-24); then it holds what was last pressed in place.
const modalHold = { off: 0, at: null, y: 0, cap: null, capSet: "", touched: false, copy: null };
// openModal giving a redraw's focus back: not a new place to hold
let modalRefocus = false;
// how far down the dialog an element sits, its animation left out: one
// that scales by its own top (the owner, 10-23), one that turns by its holder.
function modalDepth(a, d) {
  if (!a?.isConnected || !d.contains(a) || a === d || !a.offsetParent) return null;
  if (getComputedStyle(d).transform === "none") {
    const moves = [];
    for (let x = a; x && x !== d; x = x.parentElement) {
      const c = getComputedStyle(x), t = c.transform;
      if (t === "none") continue;
      const m = new DOMMatrixReadOnly(t);
      if (m.m11 === 1 && m.m22 === 1 && !m.m12 && !m.m21) moves.push(m.m42);
      else if (!m.m12 && !m.m21) { a = x; moves.length = 0; moves.push(m.m42 + parseFloat(c.transformOrigin.split(" ")[1]) * (1 - m.m22)); }
      else { a = x.parentElement; moves.length = 0; }
    }
    if (a === d) return null;
    return moves.reduce((y, m) => y - m, a.getBoundingClientRect().top - d.getBoundingClientRect().top - d.clientTop);
  }
  // the dialog itself coming in: whole pixels, by offsets
  let y = 0;
  for (let x = a; x && x !== d; x = x.offsetParent) { if (!d.contains(x)) return null; y += x.offsetTop; }
  for (let x = a.parentElement; x && x !== d; x = x.parentElement) y -= x.scrollTop;
  return y;
}
function modalMark(a) {
  const d = $("#modal").firstElementChild, y = modalDepth(a, d);
  if (y == null) return;
  // a new place to hold lets go of the last one's cap, at the next change
  if (a !== modalHold.at) modalHold.cap = null;
  modalHold.at = a; modalHold.y = y;
  // its place, its parts' scroll left out
  modalHold.screen = modalHold.off + y + modalScrolled(a);
  // its way down from its id'd part and from the dialog, for a redraw
  const way = (top) => { const p = []; for (let n = a; n !== top; n = n.parentElement) p.unshift([...n.parentElement.children].indexOf(n)); return p; };
  const own = a.parentElement?.closest("[id]");
  modalHold.ways = [...(own && own !== d && d.contains(own) ? [[own.id, way(own)]] : []), ["", way(d)]];
}
// the copy a redraw put for the pressed element: where it was, alike and
// saying the same (standIn)
function modalStandIn(d) {
  const a = modalHold.at, said = a?.textContent.trim();
  for (const [id, p] of modalHold.ways || []) {
    const top = id ? d.querySelector("#" + CSS.escape(id)) : d;
    const s = top && p.reduce((n, i) => n?.children[i], top);
    if (s && a && s.tagName === a.tagName && s.classList[0] === a.classList[0] && s.textContent.trim() === said) return s;
  }
  // or moved among its own (a time's field gone before Off)
  const [id] = modalHold.ways?.[0] || [], top = id && d.querySelector("#" + CSS.escape(id));
  if (!top || !a || !said) return null; // a field, an icon: nothing to tell it by
  const same = [...top.getElementsByTagName(a.tagName)].filter((s) => s.classList[0] === a.classList[0] && s.textContent.trim() === said);
  return same.length === 1 ? same[0] : null;
}
// how far an element's parts are scrolled
function modalScrolled(a) {
  let s = 0;
  for (let x = a?.parentElement; x && x.id !== "modal"; x = x.parentElement) s += x.scrollTop;
  return s;
}
const modalCap = () => modalHold.cap == null ? `calc(100% - ${modalHold.off}px)` : `min(calc(100% - ${modalHold.off}px), ${modalHold.cap}px)`;
function holdModal(later) {
  const m = $("#modal"), d = m.firstElementChild;
  if (m.hidden || !m.classList.contains("held")) return;
  // what was pressed, or failing that what has the focus (a redraw swaps
  // the pressed element for its copy, and gives that copy the focus)
  let y = modalDepth(modalHold.at, d), stood = false;
  // a redraw's copy openModal found (the pressed one of several alike, a
  // refresh button it put back), held as one standIn finds
  const copy = modalHold.copy;
  modalHold.copy = null;
  if (copy?.isConnected && d.contains(copy)) { const c = modalDepth(copy, d); if (c != null) { modalHold.at = copy; y = c; stood = true; } }
  if (y == null && !modalHold.at?.isConnected) {
    const s = modalStandIn(d);
    if (s) { modalHold.at = s; y = modalDepth(s, d); stood = y != null; }
  }
  if (y == null && d.contains(document.activeElement)) { modalHold.at = document.activeElement; y = modalDepth(modalHold.at, d); }
  const want = modalHold.off + (y == null ? 0 : modalHold.y - y);
  const c = getComputedStyle(m), h = d.getBoundingClientRect().height;
  const space = m.clientHeight - parseFloat(c.paddingTop) - parseFloat(c.paddingBottom);
  if (!modalHold.touched) {
    // untouched: centred, as it opened, over what it holds now; measured
    // by its layout, as content that comes while it opens is measured
    // under the open's scale
    modalHold.off = Math.max(0, (space - Math.min(d.offsetHeight, space)) / 2);
    modalHold.cap = null;
    // no cap from its place: capped by it, a dialog growing from short would
    // take a frame a step to reach the middle
    d.style.top = modalHold.off + "px";
    d.style.maxHeight = "100%";
    modalHold.capSet = "";
    if (y != null) modalHold.y = modalDepth(modalHold.at, d) ?? y;
    modalHold.screen = modalHold.off + modalHold.y + modalScrolled(modalHold.at);
    return;
  }
  // grown to the window's foot it stays, capped there, its fields scrolling;
  // it moves up only for a window grown too short to show half of it
  modalHold.off = Math.max(0, Math.min(want, Math.max(space - h, modalHold.off), space / 2));
  if (y != null && want < -0.5) {
    // no room above: the fields over a button below them give way
    const body = d.querySelector(".ebody");
    if (body && !body.contains(modalHold.at)) modalHold.cap = Math.max(0, h + want);
  }
  d.style.top = modalHold.off + "px";
  const cap = () => {
    if (m.classList.contains("held") && modalCap() !== modalHold.capSet) d.style.maxHeight = modalHold.capSet = modalCap();
    // at the window's edge, a redrawn copy of the pressed element is held
    // by scrolling its part; the element itself pushed down (a fold's
    // button) stays. In content terms, so a scroll put back is no move
    const at = modalHold.at;
    if (y == null || !at?.isConnected) return;
    const now = modalDepth(at, d);
    if (now == null) return;
    const at0 = modalHold.off + now + modalScrolled(at);
    if (!stood || modalHold.screen == null) { modalHold.screen = at0; return; }
    const by = at0 - modalHold.screen;
    if (Math.abs(by) < 0.5) return;
    for (let x = at.parentElement; x && x !== m; x = x.parentElement) {
      if (x.scrollHeight <= x.clientHeight || !/auto|scroll/.test(getComputedStyle(x).overflowY)) continue;
      x.scrollTop += by;
      modalHold.y = modalDepth(at, d) ?? modalHold.y;
      modalHold.screen = modalHold.off + modalHold.y + modalScrolled(at);
      return;
    }
  };
  if (later) requestAnimationFrame(cap);
  else cap();
  // measured once the cap is set, which can move it
  if (y != null) modalHold.y = modalDepth(modalHold.at, d) ?? y;
}
{
  const m = $("#modal"), d = m.firstElementChild, later = () => holdModal(true);
  new ResizeObserver(later).observe(d);
  new ResizeObserver(later).observe(m);
  new MutationObserver(() => holdModal()).observe(d, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["class", "hidden", "open"] });
  // the reader's own press or key: from here the dialog holds its place
  m.addEventListener("pointerdown", (e) => { modalHold.touched = true; modalMark(e.target); }, true);
  m.addEventListener("keydown", () => { modalHold.touched = true; }, true);
  m.addEventListener("focusin", (e) => { if (!modalRefocus) modalMark(e.target); }, true);
  // a scroll moves the marked element, not the dialog; one held low with
  // its fields cut short takes the room above as they scroll
  m.addEventListener("scroll", (e) => { modalClimb(e.target); modalMark(modalHold.at); }, true);
}
// A dialog held low rises as its fields scroll, its foot staying, to the room it needs.
function modalClimb(body) {
  const m = $("#modal"), d = m.firstElementChild;
  if (!body?.classList?.contains("ebody") || body.parentElement?.parentElement !== d) return;
  if (m.hidden || !m.classList.contains("held") || !modalHold.touched || modalHold.cap != null || modalHold.off <= 0) return;
  const space = m.clientHeight - parseFloat(getComputedStyle(m).paddingTop) - parseFloat(getComputedStyle(m).paddingBottom);
  const need = d.offsetHeight + body.scrollHeight - body.clientHeight;
  const by = Math.min(modalHold.off - Math.max(0, (space - Math.min(need, space)) / 2), body.scrollTop);
  if (by < 1) return;
  modalHold.off -= by;
  d.style.top = modalHold.off + "px";
  d.style.maxHeight = modalHold.capSet = modalCap();
  body.scrollTop -= by;
}
function openModal(content, quiet) {
  const m = $("#modal"), d = m.firstElementChild;
  const fresh = m.hidden || m.classList.contains("out");
  const top = m.hidden ? 0 : d.querySelector(".ebody")?.scrollTop || 0;
  // Model settings scrolls inside the body: keep its place.
  const names = !fresh && d.querySelector(".mnames:not([hidden])");
  const namesAt = names && { provider: names.dataset.provider, top: names.scrollTop };
  m.classList.remove("out");
  d.classList.remove("swap");
  if (!fresh && !quiet) { void d.offsetWidth; d.classList.add("swap"); } // content changed: a soft refresh, not a re-entrance
  frame(content);
  // a prompt's editor is wider, a provider's grows with the window
  for (const c of ["wide", "roomy"]) d.classList.toggle(c, content.classList.contains(c));
  // Keep focus through a redraw of an open editor.
  const active = d.contains(document.activeElement) ? document.activeElement : null;
  const focusID = active?.id;
  const focusLabel = active?.getAttribute("aria-label");
  const focusIndex = active ? [...d.querySelectorAll("input, textarea, select, button")].indexOf(active) : -1;
  // several alike (each account's Refresh this card): the same one of them
  const labelled = (n) => [...n.querySelectorAll("[aria-label]")].filter((element) => element.getAttribute("aria-label") === focusLabel);
  const focusNth = focusLabel ? labelled(d).indexOf(active) : -1;
  const held = !fresh && d.contains(modalHold.at) ? modalHold.at : null;
  if (fresh) modalReturnFocus = document.activeElement;
  d.replaceChildren(content);
  d.setAttribute("role", "dialog");
  d.setAttribute("aria-modal", "true");
  d.tabIndex = -1;
  const title = content.querySelector(".ehead b, .mk-name, h2, h3");
  if (title) { title.id = "modalTitle"; d.setAttribute("aria-labelledby", title.id); d.removeAttribute("aria-label"); }
  else { d.removeAttribute("aria-labelledby"); d.setAttribute("aria-label", t("Settings")); }
  m.hidden = false;
  if (fresh) modalBackground(true);
  if (fresh) markModalSaved();
  const focus = focusID && content.querySelector("#" + CSS.escape(focusID))
    || focusLabel && labelled(content)[Math.max(0, focusNth)]
    || focusIndex >= 0 && content.querySelectorAll("input, textarea, select, button")[focusIndex];
  // the focus given back is not a press: what was pressed stays held, by
  // the element a redraw put back or by the focused copy of it
  const copy = held && (content.contains(held) ? held : held === active && focus) || null;
  modalRefocus = !!copy;
  try { (focus || content.querySelector("input:not([disabled]), textarea, select, button:not([disabled])") || d).focus(NO_SCROLL); }
  finally { modalRefocus = false; }
  modalHold.copy = copy;
  const body = content.querySelector(":scope > .ebody");
  if (body) body.scrollTop = top; // a re-render keeps the place
  const nextNames = content.querySelector(".mnames:not([hidden])");
  if (namesAt && nextNames?.dataset.provider === namesAt.provider) nextNames.scrollTop = namesAt.top;
  if (fresh) {
    m.classList.remove("held");
    d.style.top = d.style.maxHeight = "";
    modalHold.off = d.offsetTop - parseFloat(getComputedStyle(m).paddingTop);
    modalHold.at = modalHold.cap = modalHold.screen = null;
    modalHold.touched = false;
    m.classList.add("held");
    d.style.top = modalHold.off + "px";
    d.style.maxHeight = modalHold.capSet = modalCap();
  }
  holdModal();
  if (!fresh) return;
  for (const a of [...m.getAnimations(), ...d.getAnimations()]) a.cancel();
  d.style.opacity = d.style.transform = d.style.clipPath = "";
  unveil(m);
  modalDone = null;
  modalOrigin = pressed && performance.now() - pressed.time < 1000 ? pressed : null;
  pressed = null;
  m.animate([{ ...VEIL_OFF, offset: 0 }], { duration: 280, easing: "ease-out" });
  if (calm()) { d.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 160 }); return; }
  const to = d.getBoundingClientRect(), from = originRect(modalOrigin);
  const grow = d.animate(from ? [morphFrom(from, to), { transform: "none", clipPath: MORPH_REST }] : [{ transform: "translateY(24px) scale(.94)" }, { transform: "none" }], { duration: 440, easing: SPRING });
  d.animate([{ opacity: 0 }, { opacity: 1 }], { duration: from ? 140 : 240, easing: "ease-out" });
  if (!from) return;
  // an editor can settle its size after it was measured (a provider's grew
  // 30px shorter as it filled in), which left the strip off the row; while
  // it grows, the start follows the size it has now
  const x0 = d.offsetLeft, y0 = d.offsetTop;
  const follow = new ResizeObserver(() => {
    const now = { left: to.left + d.offsetLeft - x0, top: to.top + d.offsetTop - y0, width: d.offsetWidth, height: d.offsetHeight };
    grow.effect.setKeyframes([morphFrom(from, now), { transform: "none", clipPath: MORPH_REST }]);
  });
  follow.observe(d);
  const stop = () => follow.disconnect();
  grow.finished.then(stop, stop);
}
// edAligned: a row across an editor starts where its fields do (--ed-at)
const edAlign = new ResizeObserver((es) => es.forEach((e) => edAlignAt(e.target)));
function edAlignAt(n) {
  if (!n.isConnected) return edAlign.unobserve(n);
  const cs = getComputedStyle(n.parentElement), cols = cs.gridTemplateColumns.split(" ");
  const lab = cols.length > 1 ? parseFloat(cols[0]) || 0 : 0;
  // only when changed; an open fold's later change a frame later, or its
  // own height change is reported as an observer loop (a page error)
  const at = (lab && lab + parseFloat(cs.columnGap)) + "px";
  if (n.style.getPropertyValue("--ed-lab") === lab + "px" && n.style.getPropertyValue("--ed-at") === at) return;
  const set = () => { n.style.setProperty("--ed-lab", lab + "px"); n.style.setProperty("--ed-at", at); };
  if (n.open && n.style.getPropertyValue("--ed-at")) requestAnimationFrame(set); else set();
}
const edAligned = (n) => (edAlign.observe(n), n);
// frame holds an editor's head and its buttons still while the fields
// between them scroll.
function frame(ed) {
  if (!ed.matches(".editor") || ed.querySelector(":scope > .ebody")) return;
  const body = el("div", "ebody");
  body.append(...[...ed.children].filter((c) => !c.matches(".ehead, .bar")));
  ed.querySelector(":scope > .bar") ? ed.querySelector(":scope > .bar").before(body) : ed.append(body);
  ed.classList.add("framed");
}
function closeModal() {
  const m = $("#modal"), d = m.firstElementChild;
  if (m.hidden) return Promise.resolve();
  if (m.classList.contains("out")) return modalDone || Promise.resolve();
  m.classList.add("out");
  modalBackground(false);
  modalFormBase = "";
  for (const a of [...m.getAnimations(), ...d.getAnimations()]) a.commitStyles?.(), a.cancel();
  // where it would sit at rest, whatever an opening cut short left it at
  const was = d.style.transform;
  d.style.transform = "none";
  const to = d.getBoundingClientRect(), from = calm() ? null : originRect(modalOrigin);
  d.style.transform = was;
  const clip = d.style.clipPath || MORPH_REST;
  const shape = { duration: from ? 300 : 200, easing: IOS_EASE, fill: "forwards" };
  const moves = [
    m.animate([VEIL_OFF], { ...shape, easing: "ease-out" }),
    calm() ? d.animate([{ opacity: 0 }], { duration: 140, fill: "forwards" })
      : d.animate(from ? [{ transform: was || "none", clipPath: clip }, morphFrom(from, to)] : [{ transform: "translateY(14px) scale(.95)" }], shape),
  ];
  // it fades as it lands, linear: on IOS_EASE it was all but gone halfway
  if (!calm()) moves.push(d.animate([{ offset: from ? .6 : .2, opacity: getComputedStyle(d).opacity, easing: "ease-in" }, { opacity: 0 }], { ...shape, easing: "linear" }));
  const done = modalDone = Promise.all(moves.map((a) => a.finished)).then(() => {
    if (modalDone !== done) return;
    modalDone = null;
    m.hidden = true;
    m.classList.remove("held");
    d.style.top = d.style.maxHeight = "";
    m.classList.remove("out");
    d.replaceChildren();
    modalFormBase = "";
    if (modalReturnFocus?.isConnected && !modalReturnFocus.closest("[hidden]")) modalReturnFocus.focus(NO_SCROLL);
    else if (!$("#view-" + view).hidden) $("#view-" + view).focus(NO_SCROLL);
    modalReturnFocus = null;
    for (const a of [...m.getAnimations(), ...d.getAnimations()]) a.cancel();
    d.style.opacity = d.style.transform = d.style.clipPath = "";
    unveil(m);
    // an editor opened from the add sheet gives the focus back to its option
    const sheet = $("#addSheet");
    if (adding && !sheet.hidden && !$("#view-providers").hidden) {
      const option = addReturnPick && sheet.querySelector(`[data-pick="${CSS.escape(addReturnPick)}"]`);
      (option || sheet.querySelector(".find"))?.focus(NO_SCROLL);
    }
  }, () => {});
  return done;
}
// the providers page's dialog; the library and a confirmation that borrow it
// ask the same of its backdrop
// the title bar strip (.modal-grip) is part of the backdrop: a click there closes too
const modalBackdrop = backdropClick($("#modal"), (e) => e.target === e.currentTarget || e.target.classList.contains("modal-grip"));
$("#modal").onclick = (e) => { if (modalBackdrop(e)) cancelEdit(); };

// ---------- sliding thumb ----------
// A control's thumb glides to the pick from where it is; one redrawn takes the old one's
const thumbs = new Map(); // control position → { th, pick, to }
const THUMB_MS = 280, THUMB_EASE = "cubic-bezier(.2, .8, .2, 1)"; // --ease
const thumbKeys = new WeakMap(); // box → its key, for thumbFit
function thumbKey(box, choices) {
  const path = [];
  for (let node = box; node?.parentElement; node = node.parentElement) {
    if (node.id) return node.id + "/" + path.reverse().join("/") + ":" + choices;
    path.push(Array.prototype.indexOf.call(node.parentElement.children, node));
  }
  return null;
}
// where the thumb goes under the option picked; null if not laid out
// Rects, unscaled: WebKit's offsetLeft/Top and scrollLeft walk the siblings before (#5310)
function thumbTo(box, on) {
  const w = on.offsetWidth;
  if (!w) return null;
  const b = box.getBoundingClientRect(), r = on.getBoundingClientRect(), s = box.offsetWidth ? b.width / box.offsetWidth : 1;
  const to = { x: Math.round((r.left - b.left) / s - box.clientLeft + (box.scrollWidth > box.clientWidth ? box.scrollLeft : 0)), w };
  // a strip that wraps: the picked one's row (top: 2px is the first's) and height
  if (box.clientHeight > on.offsetHeight + 8) Object.assign(to, { y: Math.round((r.top - b.top) / s - box.clientTop + (box.scrollHeight > box.clientHeight ? box.scrollTop : 0)) - 2, h: on.offsetHeight });
  return to;
}
const thumbAt = (p) => ({ transform: p.y ? `translate(${p.x}px, ${p.y}px)` : `translateX(${p.x}px)`, width: p.w + "px" });
const thumbGlide = (th) => th.getAnimations().find((a) => a.id === "thumb" && a.playState === "running");
// thumbs put at once, glides stopped
function thumbPut(th, p) { thumbsPut([[th, p]]); }
function thumbsPut(list) {
  for (const [th, p] of list) {
    for (const a of th.getAnimations()) if (a.id === "thumb") a.cancel();
    th.classList.add("still");
    Object.assign(th.style, thumbAt(p), { height: p.h ? p.h + "px" : "" });
    thumbPlaced.set(th, p);
  }
  if (list.length) void list[0][0].offsetWidth;
  for (const [th] of list) th.classList.remove("still");
}
// where a thumb in the page is drawn now, partway through a glide included
const thumbPlaced = new WeakMap();
function thumbNow(th) {
  if (!th.style.width || !th.isConnected) return null;
  const p = thumbPlaced.get(th);
  if (p && !thumbGlide(th)) return p;
  const cs = getComputedStyle(th), m = new DOMMatrixReadOnly(cs.transform === "none" ? undefined : cs.transform);
  return { x: m.m41, y: m.m42, w: parseFloat(cs.width), h: th.style.height ? parseFloat(cs.height) : 0 };
}
const thumbPick = (box, on) => [...box.children].filter((c) => !c.classList.contains("thumb")).indexOf(on);
const thumbSame = (a, b) => Math.abs(a.x - b.x) < 0.5 && Math.abs((a.y || 0) - (b.y || 0)) < 0.5 && Math.abs(a.w - b.w) < 0.5;
// a control shown or sized again: its thumb put under its option
function thumbRefit(box) {
  const th = box.querySelector(":scope > .thumb"), on = box.querySelector(":scope > .on"), to = th && on && thumbTo(box, on);
  if (!to) return;
  const control = thumbKey(box, thumbKeys.get(box)), last = control && thumbs.get(control), pick = thumbPick(box, on);
  if (last?.th === th && last.pick === pick && thumbSame(last.to, to) && th.style.width) return;
  thumbPut(th, to);
  if (control) thumbs.set(control, { th, pick, to });
}
const thumbFit = new ResizeObserver((es) => {
  for (const { target: box } of es) box.isConnected ? thumbRefit(box) : thumbFit.unobserve(box);
});
addEventListener("resize", () => document.querySelectorAll(".segs").forEach(thumbRefit));
function slide(box, key) { slides([[box, key]]); }
// every read, then every write
function slides(list) {
  const due = [];
  for (const [box, key] of list) {
    const control = thumbKey(box, key);
    const last = control && thumbs.get(control);
    let th = box.querySelector(":scope > .thumb");
    if (!th) {
      // drawn again: the thumb of the control it replaces, glide and all
      th = last?.th && !last.th.isConnected ? last.th : el("span", "thumb");
      box.prepend(th);
    }
    thumbKeys.set(box, key);
    thumbFit.observe(box);
    const on = box.querySelector(":scope > .on");
    if (!on) { th.style.opacity = "0"; continue; }
    th.style.opacity = "";
    due.push({ box, control, last, th, on });
  }
  for (const d of due) d.to = thumbTo(d.box, d.on);
  const moves = [];
  for (const d of due) {
    const { box, control, last, th, on, to } = d;
    if (!to) continue; // hidden: thumbFit puts it once it is shown
    d.set = control && [control, { th, pick: thumbPick(box, on), to }];
    // already there, or on its way there
    if (last?.th === th && thumbSame(last.to, to) && (thumbGlide(th) || (th.style.width && thumbSame(thumbNow(th), to)))) continue;
    moves.push({ th, from: thumbNow(th), to });
  }
  for (const d of due) if (d.set) thumbs.set(...d.set);
  thumbsPut(moves.map(({ th, to }) => [th, to]));
  for (const { th, from, to } of moves) {
    if (!from || thumbSame(from, to)) continue;
    // the height is the strip's unless it wraps: only a wrapped one's glides
    const f = thumbAt(from), t = thumbAt(to);
    if (from.h && to.h) { f.height = from.h + "px"; t.height = to.h + "px"; }
    th.animate([f, t], { duration: THUMB_MS, easing: THUMB_EASE, id: "thumb" });
  }
}

// hoverFocus: an item the pointer moves onto takes the focus. A list
// redrawn under a still pointer (a search narrowing it) gets a mouseenter
// too, which took the focus out of the search mid-word (#2439); one where
// the last mousemove was is a redraw's (mouseenter comes before its move).
let pointerAt = "";
addEventListener("mousemove", (e) => { pointerAt = e.screenX + "," + e.screenY; }, true);
function hoverFocus(b) {
  b.onmouseenter = (e) => { if (e.screenX + "," + e.screenY !== pointerAt) b.focus(NO_SCROLL); };
}
let protoMenu = null;
// stepFocus: ArrowDown or ArrowUp moves focus round list from i (-1: none)
function stepFocus(e, list, i) {
  e.preventDefault(); e.stopPropagation();
  const n = list.length, down = e.key === "ArrowDown";
  if (n) list[((i < 0 ? (down ? n - 1 : 0) : i) + (down ? 1 : n - 1)) % n].focus();
}
// holdMenu makes box the app menu: Escape, a click outside it, a resize
// or the scroll it is given closes it, and done runs once it is closed
function holdMenu(box, anchor, own, scroll, done) {
  const keys = (e) => { if (e.key !== "Escape") return own(e); e.preventDefault(); e.stopPropagation(); closeProtoMenu(); anchor.focus(); };
  const outside = (e) => { if (!box.contains(e.target) && !anchor.contains(e.target)) closeProtoMenu(); };
  document.addEventListener("mousedown", outside, true);
  document.addEventListener("keydown", keys, true);
  document.addEventListener("scroll", scroll, true);
  addEventListener("resize", closeProtoMenu);
  protoMenu = { box, anchor, outside, keys, scroll, done };
}
function closeProtoMenu() {
  if (!protoMenu) return;
  protoMenu.anchor.classList.remove("open");
  if (protoMenu.anchor.hasAttribute("aria-expanded")) protoMenu.anchor.setAttribute("aria-expanded", "false");
  protoMenu.box.remove();
  document.removeEventListener("mousedown", protoMenu.outside, true);
  document.removeEventListener("keydown", protoMenu.keys, true);
  document.removeEventListener("scroll", protoMenu.scroll, true);
  removeEventListener("resize", closeProtoMenu);
  const done = protoMenu.done;
  protoMenu = null;
  done?.();
}
// scrollCloses: only the reader's scroll outside box closes the menu; any
// other is put back by the click guard (guardUntil)
function scrollCloses(box, e) {
  if (box.contains(e.target)) return false;
  // a box scrolling its own text (a long one goes back to its start as it
  // loses focus to the click that opened the menu) moves nothing
  if (e.target.matches?.("input, textarea")) return false;
  return !e.target.classList?.contains("view") || performance.now() < purposeUntil && purposeUntil !== guardUntil;
}
// openProtoMenu picks one of opts, or several when value is a list (ticked
// in turn, menu kept open; live: choose after each tick).
// placeMenu puts an app menu under its anchor, or over it, or where there
// is more room, scrolling inside itself (#1437)
function placeMenu(box, anchor, align = "left", dx = 0, at) {
  // at: a right-click's pointer, the menu opens there (mmmg_btc on X)
  const r = at ? { left: at.x, right: at.x, top: at.y, bottom: at.y - 3 } : anchor.getBoundingClientRect(), h = box.offsetHeight, pad = 8, top = popTop(pad);
  let y = r.bottom + 5;
  const below = innerHeight - pad - y, above = r.top - 5 - top;
  if (h > below && above >= h) { y = r.top - 5 - h; box.classList.add("up"); }
  else if (h > below && above > below) {
    box.style.maxHeight = above + "px";
    y = top;
    box.classList.add("up");
  } else if (h > below) box.style.maxHeight = Math.max(below, 0) + "px";
  const w = box.offsetWidth;
  const left = (align === "right" ? r.right - w : r.left) + dx;
  box.style.left = Math.max(pad, Math.min(left, innerWidth - w - pad)) + "px";
  box.style.top = Math.max(top, y) + "px";
}
// no tick column with nothing to tick (#4020)
const bareTicks = (box, items) => box.classList.toggle("pm-bare", !items.some((b) => b.matches(".on, [role=menuitemcheckbox]")));
// menuOpener: a button that opens the app menu says so, and says it is
// shut; openProtoMenu and closeProtoMenu keep aria-expanded true and false
// from there (they change it only where it is set).
function menuOpener(b) {
  b.setAttribute("aria-haspopup", "menu");
  b.setAttribute("aria-expanded", "false");
}
function openProtoMenu(anchor, opts, value, choose, head = "Protocol this key speaks", cls = "", align = "left", live = false, search = "") {
  closeProtoMenu();
  const multi = Array.isArray(value);
  let picked = multi ? [...value] : null;
  // an item with its own ticked (true or false) is a setting beside the pick
  // a group heading (o.group, its values) is ticked when all of them are
  const isOn = (v, o) => o?.group ? o.group.every((g) => picked.includes(g)) : typeof o?.ticked === "boolean" ? o.ticked : !multi ? v === value : v === "" ? !picked.length : picked.includes(v);
  const box = el("div", "pop proto-menu" + (cls ? " " + cls : ""));
  box.setAttribute("role", "menu");
  box.append(el("div", "pm-head", t(head)));
  let filter = null;
  if (search) {
    const top = el("div", "sc-top");
    filter = el("input", "sc-q");
    filter.placeholder = t(search);
    filter.setAttribute("aria-label", t(search));
    top.append(filter);
    box.append(top);
  }
  const tick = (b, o) => {
    b.classList.toggle("on", isOn(o.v, o));
    if (o.group) b.classList.toggle("mixed", !isOn(o.v, o) && o.group.some((g) => picked.includes(g)));
    b.setAttribute("aria-checked", isOn(o.v, o));
    b.firstChild.replaceChildren(...(isOn(o.v, o) ? [svg(CHECK, 12, 1.9)] : []));
  };
  const items = opts.map((o) => {
    const b = el("button", "pm-item" + (o.group ? " pm-group" : ""));
    b.type = "button";
    if (o.title) b.title = o.title;
    b.setAttribute("role", o.group || multi && o.v && o.v !== "\x00" || typeof o.ticked === "boolean" ? "menuitemcheckbox" : "menuitemradio");
    const words = el("span", "pm-words");
    words.append(el("span", "pm-name", o.literalName ? o.name : t(o.name)), el("span", "pm-note", t(o.note)));
    b.append(el("span", "pm-tick"), words);
    tick(b, o);
    b.onclick = (e) => {
      e.stopPropagation();
      if (!multi) { closeProtoMenu(); choose(o.v, e); return; }
      if (o.group) {
        picked = isOn(o.v, o) ? picked.filter((v) => !o.group.includes(v)) : [...new Set([...picked, ...o.group])];
        items.forEach((it, i) => tick(it, opts[i]));
        if (live) choose(opts.map((o) => o.v).filter((v) => picked.includes(v)));
        return;
      }
      if (o.v === "\x00") return;
      if (!o.v) { picked = []; closeProtoMenu(); if (live) choose([]); return; }
      picked = picked.includes(o.v) ? picked.filter((v) => v !== o.v) : [...picked, o.v];
      items.forEach((it, i) => tick(it, opts[i]));
      if (live) {
        choose(opts.map((o) => o.v).filter((v) => picked.includes(v)));
        b.focus(NO_SCROLL);
      }
    };
    hoverFocus(b);
    box.append(b);
    return b;
  });
  bareTicks(box, items);
  if (filter) filter.oninput = () => {
    const q = filter.value.trim().toLocaleLowerCase();
    items.forEach((b, i) => { if (!opts[i].group) b.hidden = !opts[i].always && !(opts[i].name + " " + (opts[i].find || "")).toLocaleLowerCase().includes(q); });
    items.forEach((b, i) => { if (opts[i].group) b.hidden = !opts[i].group.some((v) => items.some((m, j) => opts[j].v === v && !m.hidden)); });
  };
  document.body.append(box);
  placeMenu(box, anchor, align);
  anchor.classList.add("open");
  if (anchor.hasAttribute("aria-expanded")) anchor.setAttribute("aria-expanded", "true");
  // A live pick can shrink the list or wrap its heading and clamp the scroll.
  // Only the reader's scroll dismisses it; the click guard holds its anchor.
  const scroll = (e) => {
    if (box.contains(e.target) || live && performance.now() >= purposeUntil) return;
    if (scrollCloses(box, e)) closeProtoMenu();
  };
  const keys = (e) => {
    const shown = filter ? items.filter((b) => !b.hidden) : items;
    const i = shown.indexOf(document.activeElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      stepFocus(e, shown, i);
    } else if (filter && e.key === "Enter" && document.activeElement === filter) {
      const first = shown.find((b) => !opts[items.indexOf(b)].always && !opts[items.indexOf(b)].group);
      if (first) { e.preventDefault(); first.click(); }
    } else if (filter && (e.key === "Home" || e.key === "End") && i >= 0) {
      e.preventDefault();
      shown[e.key === "Home" ? 0 : shown.length - 1]?.focus();
    }
  };
  holdMenu(box, anchor, keys, scroll, multi && !live ? () => {
    if (picked.length === value.length && picked.every((v) => value.includes(v))) return;
    choose(opts.map((o) => o.v).filter((v) => picked.includes(v)));
  } : null);
  (filter || items.find((b) => b.classList.contains("on")) || items[0]).focus(NO_SCROLL);
}


// askReset: a Codex reset's confirmation, in resetask.js, loaded when asked
let confirmAsk = null;
async function askReset(q) {
  try { await import("./resetask.js"); } catch (err) { return statusErr(err); }
  magpieCore.askResetSheet(q);
}
// a Quit's question (quitask.js); unloaded, it quits
window.askQuit = () => import("./quitask.js").then(() => magpieCore.askQuitSheet(), () => api("window/quit?now=1", {}));
// closes a confirmation, nothing more (its Cancel, or an OK that only dismisses)
function cancelAsk(e) { e.stopPropagation(); closeConfirmAsk(); }
// About's licenses (notices.js, loaded when opened)
const showNotices = () => import("./notices.js").then(() => magpieCore.noticesSheet(), statusErr);
function closeConfirmAsk() {
  if (!confirmAsk) return;
  // Escape and the backdrop must not expose row actions while a bulk write
  // still holds an older full arrangement. Done is disabled for the same reason.
  if (agentsVisibilitySaving && confirmAsk.classList.contains("ag-manager")) return;
  // one asked from an editor goes back to it rather than close it too
  const back = confirmAsk.back;
  confirmAsk = null;
  if (back) { $("#modal").classList.remove("lib"); back(); return; }
  closeModal().then(() => { if (!confirmAsk) $("#modal").classList.remove("lib"); });
}
// the dialog is the providers page's: while this asks, its backdrop and
// Escape closes only the confirmation (in the panel it would hide the window)
$("#modal").addEventListener("click", (e) => {
  if (confirmAsk && modalBackdrop(e)) { e.stopImmediatePropagation(); closeConfirmAsk(); }
}, true);
document.addEventListener("keydown", (e) => {
  // an open menu in it (the reset to use) closes first, on its own
  if (!confirmationPending && confirmAsk && !protoMenu && e.key === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); closeConfirmAsk(); }
}, true);


// openSessCombo is a filter's menu with a search field over it: thousands of
// folders open at once, as only the first matches are drawn, and a few
// letters of a name or path find the one wanted.
const SESS_COMBO_MAX = 150;
function openSessCombo(anchor, all, opts, value, choose, head) {
  closeProtoMenu();
  const box = el("div", "pop proto-menu sess-menu");
  box.setAttribute("role", "menu");
  const top = el("div", "sc-top");
  const q = el("input", "sc-q");
  q.type = "search";
  q.placeholder = t("Search {n}…", { n: fmtN(opts.length) });
  q.setAttribute("aria-label", t(head));
  q.autocomplete = "off";
  q.spellcheck = false;
  top.append(el("div", "pm-head", t(head)), q);
  const list = el("div", "sc-list");
  box.append(top, list);
  let items = [];
  const iconed = opts.some((o) => o.icon);
  const item = (o) => {
    const b = el("button", "pm-item" + (o.v === value ? " on" : ""));
    b.type = "button";
    b.setAttribute("role", "menuitemradio");
    b.setAttribute("aria-checked", o.v === value);
    const tick = el("span", "pm-tick");
    if (o.v === value) tick.append(svg(CHECK, 12, 1.9));
    const words = el("span", "pm-words");
    words.append(el("span", "pm-name", o.name), el("span", "pm-note", o.note));
    b.title = o.v;
    // a menu of agents shows each one's icon; "All" keeps the room blank
    b.append(tick, ...(iconed ? [o.icon ? icon(o.icon) : el("span", "ic")] : []), words);
    b.onclick = (e) => { e.stopPropagation(); closeProtoMenu(); choose(o.v); };
    hoverFocus(b);
    return b;
  };
  const draw = () => {
    const words = q.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const hit = !words.length ? opts : opts.filter((o) => { const h = (o.name + " " + o.v).toLowerCase(); return words.every((w) => h.includes(w)); });
    const shown = hit.slice(0, SESS_COMBO_MAX);
    // the one picked stays in reach when it is past the first ones
    const cur = !words.length && value && !shown.some((o) => o.v === value) && opts.find((o) => o.v === value);
    items = [...(words.length ? [] : [{ v: "", name: t(all), note: "" }]), ...(cur ? [cur] : []), ...shown].map(item);
    list.replaceChildren(...items);
    bareTicks(box, items);
    if (!hit.length) list.append(el("div", "sc-none", t("No match")));
    else if (hit.length > shown.length) list.append(el("div", "sc-more", t("{n} more — type to narrow", { n: fmtN(hit.length - shown.length) })));
  };
  draw();
  q.oninput = () => { draw(); box.scrollTop = 0; };
  document.body.append(box);
  placeMenu(box, anchor);
  anchor.classList.add("open");
  const scroll = (e) => { if (scrollCloses(box, e)) closeProtoMenu(); };
  const keys = (e) => {
    const i = items.indexOf(document.activeElement);
    if ((e.key === "ArrowDown" || e.key === "ArrowUp") && items.length) {
      stepFocus(e, items, i);
    } else if (e.key === "Enter" && document.activeElement === q) {
      e.preventDefault();
      const o = items[0];
      if (o) o.click();
    } else if (i >= 0 && e.key.length === 1 && !e.metaKey && !e.ctrlKey && !e.altKey) {
      // typing on a row goes on in the search
      q.focus(NO_SCROLL);
    }
  };
  holdMenu(box, anchor, keys, scroll);
  q.focus(NO_SCROLL);
}

// The tab, and the provider open in it, are kept in the address so a
// reload comes back to them.
function syncURL() {
  if (mode !== "window") return;
  const q = new URLSearchParams(location.search);
  if (view === "agents") q.delete("view"); else q.set("view", view);
  if (view === "providers" && typeof editing === "string") q.set("edit", editing); else q.delete("edit");
  if (view === "settings") q.set("tab", setShown); else q.delete("tab");
  q.delete("q"); // Plugins' q is looked for once (start.js)
  const s = q.size ? "?" + q : location.pathname;
  if (s !== location.search) history.replaceState(null, "", s);
}

// The header's refresh reads again what the page shown draws (#844)
function refreshKind() {
  if (mode === "panel") return { agents: "agents", usage: "allowances", stats: "requests" }[panelTab] || "models";
  return { agents: "agents", usage: "usage" }[view] || "models";
}
// syncTitle: the refresh's tooltip says what it reads on the page shown.
// Called from setPanelTab as the page loads, before this part of it has run.
function syncTitle() {
  const b = $("#sync");
  if (!b) return;
  b.dataset.enTitle = {
    agents: "Look for agents on this computer again: one just installed or removed, or its settings changed",
    usage: "Read the usage again now",
    allowances: "Read the allowances again now",
    requests: "Read the requests again now",
    models: "Refresh model lists (models.dev and every vendor)",
  }[refreshKind()];
  b.title = t(b.dataset.enTitle);
  b.setAttribute("aria-label", b.title);
}

// the app says which edge of the placed panel is nearest the tray
// (panelside.go); that edge alone opens the main window
window.magpiePanelOpenAt = (side) => {
  if (mode === "panel" && (side === "head" || side === "foot")) document.body.dataset.openAt = side;
};

// ---------- hiding accounts, for a screenshot to share ----------
// While on, each account on the page (an address, or a name: a nickname,
// a phone, a plugin's id, #568) in a row, sentence or tooltip is swapped for
// blurred stand-in letters, the account kept aside to put back. accountNames:
// the accounts the API's answers named (noteAccounts).
const accountNames = new Set();
// words no account is named, lest each is hidden: "api key", "signed in"
// (and "(2)") name a plugin's nameless account (pluginLabels, outloudvi)
const NOT_ACCOUNTS = new Set(["default", "own", "desktop", "account", "main", "local", "unknown", "none", "free", "pro", "api key", "signed in"]);
// one letter is a name past ASCII only: 他 (Shinji_Zl), never "a"
const nameLike = (s) => [...s].length > 1 || /^(?!\p{ASCII})\p{L}$/u.test(s);
function noteAccount(s) {
  if (typeof s !== "string") return;
  s = s.trim();
  if (nameLike(s) && s.length <= 80 && !/[\n\r]/.test(s)) accountNames.add(s);
}
// noteAccounts: an answer's user, account, or route account (kind account)
function noteAccounts(x, depth = 0) {
  if (!x || typeof x !== "object" || depth > 8) return;
  if (Array.isArray(x)) { for (const v of x) noteAccounts(v, depth + 1); return; }
  // for…in, not Object.entries: ~8 MB of garbage a minute on Routing (#1481)
  for (const k in x) {
    if (!Object.hasOwn(x, k)) continue;
    const v = x[k];
    if (typeof v === "string") {
      // an alias, not the user's own (named, #3656)
      if (k === "user" || k === "account" || (k === "alias" && !x.named) || (k === "who" && x.kind === "account")) noteAccount(v);
    } else if (k === "who" && x.kind === "account" && Array.isArray(v)) for (const w of v) noteAccount(w);
    else if (v && typeof v === "object") noteAccounts(v, depth + 1);
  }
}
magpieCore.noteAccounts = noteAccounts;
(() => {
  const EYE = "M2 12s3.5-8 10-8 10 8 10 8-3.5 8-10 8-10-8-10-8zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z";
  const EYE_OFF = "M9.9 4.2A10.4 10.4 0 0 1 12 4c6.5 0 10 8 10 8a17.6 17.6 0 0 1-2.2 3.2M6.6 6.6C3.9 8.4 2 12 2 12s3.5 8 10 8a9.7 9.7 0 0 0 5.4-1.6M9.9 9.9a3 3 0 0 0 4.2 4.2M2 2l20 20";
  // an address a vendor has half masked itself (Zhipu's abc***gh@…) is one
  // address still, the letters before its stars hidden too
  const EMAIL = /[\w.+*•-]+@[\w*•-]+(?:\.[\w*•-]+)+/g, IS_EMAIL = new RegExp("^" + EMAIL.source + "$");
  // stand-in letters of its shape, the same each time: blurred, a name
  const dots = (s) => { let h = 7; return s.replace(/[^@.]/g, (c) => (h = (h * 31 + c.charCodeAt(0)) >>> 0, "aeiounrstlcmdh"[h % 14])); };
  const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  // names: the accounts not addresses, longest first; a provider's, an
  // agent's or a card's own name ("WorkBuddy") is not one to hide
  function names() {
    const all = new Set(accountNames), not = new Set(NOT_ACCOUNTS);
    for (const p of providers?.providers || []) {
      for (const n of [p.id, p.name, p.account?.agentName, p.account?.agent]) if (n) not.add(String(n).toLowerCase());
      if (p.account) { all.add((p.account.user || "").trim()); for (const l of p.account.logins || []) all.add((l.user || "").trim()); }
      // a plugin's name for one (#4416), not the user's (#3656)
      for (const n of Object.values(p.accountUsers || {})) all.add(String(n).trim());
    }
    // a plugin's provider, signed in or not, is a provider too: its name
    // on the Plugins page and the add sheet is no account (lileo0668)
    for (const p of providers?.plugins || []) for (const n of [p.id, p.pid, p.name]) if (n) not.add(String(n).toLowerCase());
    for (const q of quotas || []) {
      for (const n of [q.provider, q.name, q.plan]) if (n) not.add(String(n).toLowerCase());
      all.add((q.user || "").trim());
      if (q.alias && !q.named && q.alias !== q.seat) all.add(q.alias.trim());
    }
    for (const a of state?.agents || []) for (const n of [a.id, a.name]) if (n) not.add(String(n).toLowerCase());
    return [...all].filter((n) => nameLike(n) && !IS_EMAIL.test(n) && !not.has(n.toLowerCase().replace(/ \(\d+\)$/, ""))).sort((a, b) => b.length - a.length);
  }
  let findKey = null, find = EMAIL;
  // finder is the pattern of everything to hide now: an address, or a name
  function finder() {
    const ns = names(), key = ns.join("\n");
    if (key !== findKey) {
      findKey = key;
      // whole, not its address: Kiro's "a@b.c (GitHub)" (outloudvi)
      const at = (n) => n.includes("@");
      find = ns.length ? new RegExp([...ns.filter(at).map(esc), EMAIL.source, ...ns.filter((n) => !at(n)).map(esc)].join("|"), "g") : EMAIL;
    }
    return find;
  }
  // a name found inside a longer word ("dev" in "developer") isn't the
  // account, nor one in a word joined by a hyphen or a dot: the project
  // lingting-react-ui on Usage's Sessions is no account lingting (#1973);
  // an address always is
  const WORD = /[A-Za-z0-9_]/, JOIN = /[-.]/;
  const joined = (s, i, step) => WORD.test(s[i] || "") || (JOIN.test(s[i] || "") && WORD.test(s[i + step] || ""));
  // a one-letter name stands apart: 他, not the 他 of 其他
  const inWord = (s, i, end) => /[\p{L}\p{N}]$/u.test(s.slice(0, i)) || /^[\p{L}\p{N}]/u.test(s.slice(end));
  // accounts shown while the rest hide (yogurt36), this page's only,
  // kept by provider (outloudvi: one address on two services)
  const shown = new Set(), low = (x) => String(x).trim().toLowerCase(), sk = (p, k) => p + "\n" + low(k);
  // by an eye, its provider's only; elsewhere, shown under any
  const isShown = (k, e) => {
    if (!shown.size) return false;
    for (; e && e !== document.body; e = e.parentElement) { const b = e.querySelector?.(":scope>.acct-eye,:scope>*>.acct-eye"); if (b?._p) return shown.has(sk(b._p, k)); }
    return [...shown].some((s) => s.endsWith("\n" + low(k)));
  };
  function* hits(s, re, at) {
    re.lastIndex = 0; // matchAll starts where the pattern's last test ended
    for (const m of s.matchAll(re)) {
      if (isShown(m[0], at)) continue;
      const name = !m[0].includes("@"), end = m.index + m[0].length;
      if (name && ((WORD.test(m[0][0]) && joined(s, m.index - 1, -1)) || (WORD.test(m[0].at(-1)) && joined(s, end, 1)))) continue;
      if (name && [...m[0]].length < 2 && inWord(s, m.index, end)) continue;
      yield m;
    }
  }
  // what a page redraws is masked before it's painted; masking isn't
  // itself watched, so it can't set itself off again
  const OBS = { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ["title"] };
  const SKIP = new Set(["SCRIPT", "STYLE", "OPTION", "TEXTAREA"]);
  // a demo's made-up text (data-no-pii) is never hidden (outloudvi)
  const KEEP = "[data-no-pii]";
  // Sessions and Context come from the agents' logs, which name no account:
  // only an address is hidden there (#1973, a project lingting-react-ui)
  const NAMELESS = "#sessionsPane, #contextPane";
  // labels (the user's own name, a plan, a model, a card's title) hide an
  // address only, not "Google" of "Google AI Pro" (#3656); TIPS, tooltips
  const LABELS = ".own-name, .plan, .acct-plan, .model-value, .subscription-head > b", TIPS = ".plan, .acct-plan, .model-value";
  // A switch's chosen is the choice made here; till then accounts hide
  // while Privacy masks personal data (inaction). One switch for the whole
  // window and the tray panel: Routing's, Usage's and Providers' buttons
  // are the same switch, turned on any page and shown on all (paultian,
  // #feedback: Providers' was its own, masked while Routing's was not).
  const sw = [["magpie.maskEmails", ["#rtMask", "#usageMask", "#pvMask"]]].map(([k, bs]) => {
    let c = null, p = null;
    try { c = localStorage.getItem(k); p = localStorage.getItem("magpie.maskProviders"); } catch {}
    // Providers' own switch, from the versions that had one: hidden on
    // either page then is hidden on every page now
    if (p !== null) {
      c = c === "1" || p === "1" ? "1" : "0";
      try { localStorage.setItem(k, c); localStorage.removeItem("magpie.maskProviders"); } catch {}
    }
    return { k, c, on: c === "1", btns: mode === "panel" ? [] : bs.map((b) => $(b)).filter(Boolean) };
  });
  const cur = () => sw[0];
  let masked = false;
  const page = (() => {
    const view = document.body;
    function mask(root = view) {
      const all = finder(), reOf = (e) => e?.closest(NAMELESS) || e?.closest?.(LABELS) ? EMAIL : all;
      const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT), found = [];
      for (let n; (n = walk.nextNode());) {
        if (!n.data || SKIP.has(n.parentElement?.tagName) || n.parentElement?.closest(".pii, " + KEEP)) continue;
        const re = reOf(n.parentElement);
        re.lastIndex = 0;
        if (re.test(n.data)) found.push(n);
      }
      for (const n of found) {
        const bits = [];
        let last = 0;
        for (const m of hits(n.data, reOf(n.parentElement), n.parentElement)) {
          if (m.index > last) bits.push(n.data.slice(last, m.index));
          const s = el("span", "pii", dots(m[0]));
          s.dataset.raw = m[0];
          bits.push(s);
          last = m.index + m[0].length;
        }
        if (!last) continue;
        if (last < n.data.length) bits.push(n.data.slice(last));
        // one piece still, where the text was: in a flex row each would
        // otherwise stand as an item of its own
        if (bits.length > 1) { const run = el("span", "pii-run"); run.append(...bits); n.replaceWith(run); }
        else n.replaceWith(...bits);
      }
      for (const e of [root, ...root.querySelectorAll("[title]")]) {
        // one masked already reads as an account too, its stars and all
        if (!e.dataset || "piiTitle" in e.dataset || !e.title || e.closest(KEEP)) continue;
        let out = "", last = 0;
        for (const m of hits(e.title, e.matches?.(TIPS) || e.closest?.(NAMELESS) ? EMAIL : all, e)) {
          out += e.title.slice(last, m.index) + m[0].replace(m[0].includes("@") ? /[^@.]/g : /./gu, "•"); // a tooltip can't blur
          last = m.index + m[0].length;
        }
        if (!last) continue;
        e.dataset.piiTitle = e.title;
        e.title = out + e.title.slice(last);
      }
    }
    function unmask() {
      for (const s of view.querySelectorAll(".pii")) s.replaceWith(s.dataset.raw);
      for (const r of view.querySelectorAll(".pii-run")) r.replaceWith(r.textContent);
      view.normalize();
      for (const e of view.querySelectorAll("[data-pii-title]")) { e.title = e.dataset.piiTitle; delete e.dataset.piiTitle; }
    }
    // only what changed is looked through again, not the whole window on
    // each tick of Routing's live view
    const watch = new MutationObserver((recs) => {
      if (!masked) return;
      watch.disconnect();
      const roots = new Set();
      for (const r of recs) {
        const e = r.target.nodeType === Node.TEXT_NODE ? r.target.parentElement : r.target;
        if (e?.isConnected) roots.add(e);
      }
      for (const e of roots) if (![...roots].some((o) => o !== e && o.contains(e))) mask(e);
      watch.observe(view, OBS);
    });
    return (on) => {
      masked = on;
      view.classList.toggle("masked", on);
      // a name learnt since it was masked: hidden afresh
      if (on) { watch.disconnect(); unmask(); mask(); watch.observe(view, OBS); }
      else { watch.disconnect(); unmask(); }
    };
  })();
  function setMasked(s, on, keep) {
    s.on = on;
    if (!keep) { s.c = on ? "1" : "0"; try { localStorage.setItem(s.k, s.c); } catch {} }
    for (const btn of s.btns) {
      btn.setAttribute("aria-pressed", String(on));
      // what it is now, in its icon and its words: an open eye while the
      // accounts show, struck through once they're hidden
      btn.querySelector("path").setAttribute("d", on ? EYE_OFF : EYE);
      const label = btn.querySelector("[data-t]");
      label.dataset.en = on ? "Accounts hidden" : "Hide accounts";
      label.textContent = t(label.dataset.en);
      // and how to have them back, for one who never turned it on (#653)
      btn.dataset.enTitle = on ? "Accounts are masked for a screenshot — click to show them"
        : "Mask the accounts on every page — email addresses and account names — for a screenshot to share";
      btn.title = t(btn.dataset.enTitle);
    }
    page(cur().on);
  }
  for (const s of sw) for (const btn of s.btns) btn.onclick = () => {
    setMasked(s, !s.on);
    // pixelated in when asked for, not again each time the page redraws
    document.body.classList.add("masking");
    clearTimeout(btn._t);
    btn._t = setTimeout(() => document.body.classList.remove("masking"), 450);
  };
  const kin = (u, pid) => {
    const k = [u];
    for (const p of providers?.providers || []) if (p.id === pid) for (const m of [p.accountNames, p.accountUsers]) for (const [a, n] of Object.entries(m || {})) if (a === low(u) || n === u) k.push(a, n);
    for (const q of quotas || []) if (q.provider === pid && (q.user === u || q.alias === u)) k.push(q.user, q.alias);
    return k.filter(Boolean).map((x) => sk(pid, x));
  };
  const paintEye = (b) => {
    const on = shown.has(sk(b._p, b._u));
    b.setAttribute("aria-pressed", on);
    b.title = t(on ? "Hide this account" : "Show this account");
    b.querySelector("path").setAttribute("d", on ? EYE : EYE_OFF);
  };
  const redraw = () => {
    document.querySelectorAll(".acct-eye").forEach(paintEye);
    if (masked) page(true);
  };
  // Settings' Privacy has the first switch, and the settings follow
  window.hideAccounts = {
    eye: (u, p) => {
      const b = el("button", "acct-eye");
      b._u = u;
      b._p = p;
      b.setAttribute("aria-label", t("Show this account"));
      b.append(svg("", 13, 2));
      b.firstChild.setAttribute("viewBox", "0 0 24 24");
      paintEye(b);
      b.onclick = (e) => {
        e.stopPropagation();
        const on = !shown.has(sk(p, u));
        for (const k of kin(u, p)) on ? shown.add(k) : shown.delete(k);
        redraw();
      };
      return b;
    },
    // the window closed (hideMain) or the panel put away: every account
    // hidden again
    closed: () => { if (shown.size) { shown.clear(); redraw(); } },
    on: () => sw[0].on,
    // all: personal data masked from now, so every page's switch too
    set: (on) => { for (const s of sw) setMasked(s, on); },
    follow: (personal) => { for (const s of sw) if (s.c === null && personal !== s.on) setMasked(s, personal, true); },
    // another page in sight: masked as the one switch says
    page: () => { if (cur().on !== masked) page(cur().on); },
  };
  // turned in the window: the tray panel (or another window) follows
  window.addEventListener("storage", (e) => {
    const s = sw.find((x) => x.k === e.key);
    if (!s) return;
    s.c = e.newValue;
    if ((e.newValue === "1") !== s.on) setMasked(s, e.newValue === "1", true);
  });
  for (const s of sw) setMasked(s, s.on, true);
})();

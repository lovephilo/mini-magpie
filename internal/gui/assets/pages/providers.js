// Providers page: provider list, Add sheet, account discovery, saved proxies/concurrency helpers, and provider actions.

// ---------- providers view ----------
//
// A provider is a vendor plus the key the user pasted. Presets need only the
// key; a custom one needs a name and a base URL too. Every exposed model of
// every provider becomes "provider/model" in the agents' pickers, served by
// the local gateway in whichever API the agent speaks.

// The list read in the background once the app has started (#1519), for
// the page's first opening: { read, got } — the read, and the list once in.
let providersEarly = null;
function prefetchProviders() {
  if (providers || providersEarly) return;
  const e = providersEarly = { read: api("providers") };
  e.read.then((s) => {
    e.got = s;
  }, () => { if (providersEarly === e) providersEarly = null; });
}

// The page's first reading, while it is on its way, is the one every ask
// gets (a start on the page asks from load and from show both), not
// another read: the kept list drawn, a click on a row waits for it.
function loadProviders() {
  if ((!providers || providers.last) && loadProviders.first) return loadProviders.first;
  const first = !providers, p = loadProvidersNow();
  if (first) {
    loadProviders.first = p;
    p.finally(() => { if (loadProviders.first === p) loadProviders.first = null; }).catch(() => {});
  }
  return p;
}

const rtView = (v) => v === "routing" || v === "groups";
async function loadProvidersNow() {
  // The page's first opening (#1519, fatkun): a list is drawn at once, as
  // the Agents page draws the last state, and the fresh one replaces it
  // when it is in — the one read in the background after the start, else
  // the one kept from the last read (this run's or the run before's). The
  // read in the background still on its way is waited for, not asked again.
  let fresh = null, kept = null;
  if (!providers) {
    const early = providersEarly;
    providersEarly = null;
    if (early?.got) kept = early.got;
    else {
      fresh = early ? early.read : api("providers");
      if (view === "providers") {
        kept = await Promise.race([fresh.then(() => null, () => null), api("providers?last=1").catch(() => null)]);
        if (!kept?.providers?.length || providers) kept = null;
        // a kept list, whatever it says of itself: a row clicked on it
        // waits for the fresh one, never opened to be drawn again under
        // the reader's hands when that comes in
        else kept.last = true;
      }
    }
  }
  fresh ||= api("providers");
  if (kept) {
    providers = kept;
    renderSideGw(providers.gateway);
    if (typeof editing === "string" && !providers.providers.some((p) => p.id === editing)) editing = null;
    if (providersPage(view)) magpie.call(view, "render", null);
    else renderProviders();
  }
  // the skeletons only while there is nothing yet: a reload keeps what is
  // drawn, and where the reader is in it, until the new one is in
  else if (!providers) { if (providersPage(view)) magpie.call(view, "loading"); else renderProvidersLoading(); }
  // a plugin's page opened from another that had the list: drawn from it
  // at once (#123)
  else if (providersPage(view)) magpie.call(view, "draft");
  const was = providers;
  const next = await fresh;
  // a change saved meanwhile drew the list it was answered with, newer
  // than this read
  if (kept && providers !== kept) return;
  providers = next;
  renderSideGw(providers.gateway);
  // a reload's provider may be gone since
  if (typeof editing === "string" && !providers.providers.some((p) => p.id === editing)) editing = null;
  // a providers.json that can't be read is not a first use: no Add sheet
  if (!providers.providers.length && editing === null && !providers.fileError) adding = true;
  if (providersPage(view)) {
    magpie.call(view, "render", was);
    backAfterLoad($("#view-" + view));
  // under Routing: drawn when opened (#4652)
  } else if (rtView(view)) { providersBehind = true; }
  else renderProviders();
  renderArchive();
  providersWhileFetching();
  if (view === "providers") loadUpstream();
}

// Accounts' lists still on their way from their vendors (#541: the page no
// longer waits for them): asked again every few seconds until they are in,
// and drawn again only when something changed — never under an open editor.
// A read that failed, or a reload that did, is asked again rather than ending
// the asking: this timer is what brings the lists in.
function providersWhileFetching() {
  clearTimeout(providersWhileFetching.timer);
  if (!providers?.fetching) return;
  providersWhileFetching.timer = setTimeout(async () => {
    if (!(view === "providers" || rtView(view) || providersPage(view)) || editing !== null || adding || document.hidden) return;
    let next;
    try { next = await api("providers"); } catch { providersWhileFetching(); return; }
    const json = (p) => JSON.stringify({ ...p, fetching: false, gateway: { ...p.gateway, calls: 0 } });
    if (json(next) !== json(providers)) {
      // a reload that failed says nothing about the lists being in: it is
      // asked again too, as loadProviders would have
      try { await loadProviders(); } catch { providersWhileFetching(); }
    }
    else { providers.fetching = next.fetching; providersWhileFetching(); }
  }, 2500);
}

// vendors' status pages (#971): an API down is marked on its rows; unread marks nothing
let upstream = null, upstreamAsking = null;
function loadUpstream() {
  if (upstreamAsking) return upstreamAsking;
  clearTimeout(loadUpstream.timer);
  upstreamAsking = api("upstream").then((u) => {
    if (Array.isArray(u?.vendors)) { upstream = u; markUpstream(); }
  }, () => {}).finally(() => {
    upstreamAsking = null;
    loadUpstream.timer = setTimeout(() => { if (!document.hidden && (view === "providers" || view === "usage")) loadUpstream(); }, 5 * 60e3);
  });
  return upstreamAsking;
}

const UPSTREAM_LEVEL = { degraded: "API degraded", partial: "API outage", major: "API outage", maintenance: "API maintenance" };
const UPSTREAM_PART = { degraded_performance: "degraded performance", partial_outage: "partial outage", major_outage: "major outage", under_maintenance: "under maintenance" };

// the vendor's reading for a provider, when its page says the API is affected
function upstreamOf(id) {
  const v = upstream?.providers?.[id];
  const s = v && upstream.vendors.find((x) => x.vendor === v);
  return s && UPSTREAM_LEVEL[s.level] ? s : null;
}

function upstreamBadge(s) {
  const b = el("button", "badge upstream " + s.level, t(UPSTREAM_LEVEL[s.level]));
  b.type = "button";
  const lines = [t("{vendor}'s status page says its API is affected", { vendor: s.name })];
  for (const p of s.parts || []) lines.push("· " + p.name + ": " + t(UPSTREAM_PART[p.status] || p.status));
  for (const i of s.incidents || []) lines.push("· " + i.name);
  lines.push(t("Click to open the status page"));
  b.title = lines.join("\n");
  // the incident's own page when it has one, else the vendor's
  b.onclick = (e) => { e.stopPropagation(); api("open", { url: s.incidents?.find((i) => i.url)?.url || s.page }).catch(() => {}); };
  return b;
}

// marks (or unmarks) what is drawn; the lists call it after each redraw
function markUpstream() {
  const put = (box, s, after) => {
    if (!box) return;
    box.querySelector(":scope > .badge.upstream")?.remove();
    box.classList.remove("with-upstream");
    if (!s) return;
    // a row's name as a box of its own, to be the part cut short
    if (!after && box.firstChild?.nodeType === Node.TEXT_NODE) {
      const nm = el("span", "nm");
      nm.append(box.firstChild);
      box.prepend(nm);
    }
    const b = upstreamBadge(s);
    if (after) after.after(b); else box.append(b);
    // a class, not :has(), which Safari 15.0 doesn't parse (#220)
    box.classList.add("with-upstream");
  };
  for (const row of document.querySelectorAll("#providers .row.provider[data-id], #offProviders .row.provider[data-id]")) {
    put(row.querySelector(".name"), upstreamOf(row.dataset.id));
  }
  for (const card of document.querySelectorAll("#subscriptionUsage > .subscription-card[data-provider]")) {
    const head = card.querySelector(":scope > .subscription-head");
    put(head, upstreamOf(card.dataset.provider), head?.querySelector(":scope > b"));
  }
}

// Rows in the shape of the list while it is first asked for; a reload keeps
// the list it has until the new one is in.
function renderProvidersLoading() {
  const page = $("#view-providers");
  page.classList.add("loading");
  page.setAttribute("aria-busy", "true");
  const list = $("#providers");
  list.hidden = false;
  list.replaceChildren();
  for (let i = 0; i < 5; i++) {
    const row = el("div", "row provider pv-sk-row");
    const who = el("div", "who pv-sk-who");
    who.append(el("span", "skeleton pv-sk-name"), el("span", "skeleton pv-sk-sub"));
    row.append(el("span", "skeleton pv-sk-icon"), who, el("span", "skeleton pv-sk-key"));
    list.append(row);
  }
  $("#offHead").hidden = $("#offProviders").hidden = true;
  $("#excluded").replaceChildren();
}

// Providers switched off fold below the ones on (01huadalang on Discord).
let offFolded = true;
try { offFolded = localStorage.getItem("magpie.offProvidersOpen") !== "1"; } catch {}
$("#foldOff").prepend(svg(CHEV_R, 11, 1.6));
$("#foldOff").onclick = () => {
  offFolded = !offFolded;
  try { localStorage.setItem("magpie.offProvidersOpen", offFolded ? "0" : "1"); } catch {}
  renderProviders();
};

// One row per provider: logo, name, the agents pointed at it, key status.
// Everything else lives in the editor, a dialog over the page.
let providersBehind = false;
// the readers of a pasted curl command or environment lines (pasteread.js)
const pasteLoad = () => loadAsset("pasteread.js").catch(() => {});
// a vendor's setup pasted into a search box opens a custom provider
// (pastedProvider); a paste with no text in its event, or before the reader
// loaded, is read from what the box took
const setupPaste = (q) => {
  q.addEventListener("paste", (e) => magpieCore.pastedProvider?.(e.clipboardData?.getData("text") || "") && e.preventDefault());
  q.addEventListener("input", (e) => /^insertFrom(Paste|Drop)/.test(e.inputType) && pasteLoad().then(() => magpieCore.pastedProvider?.(q.value) && (q.value = "", q.dispatchEvent(new Event("input")))));
};
function renderProviders(quiet) {
  pasteLoad();
  // an editor waits for advgroups.js, so its rows never move after it draws (#7051)
  advMod();
  if (!advMod.done && editing) return void advMod.p.then(() => renderProviders(quiet));
  if (accountArranging || providerArranging) { accountRenderPending = true; return; }
  providersBehind = false;
  // a rebuild clamps the scroll to the top: put it back
  const view = $("#view-providers"), top = view.scrollTop;
  keepIcons($("#providers"), $("#offProviders"), $("#addSheet"), $("#excluded"));
  view.classList.remove("loading");
  view.removeAttribute("aria-busy");
  closeProtoMenu();
  syncURL();
  const onList = $("#providers"), offList = $("#offProviders");
  onList.replaceChildren();
  offList.replaceChildren();
  homeProvPrefRows(); // an editor's warm-ups and check-in, back in the page
  provPrefMount = null;
  $("#foldOff").title = t(offFolded ? "Show the providers turned off" : "Fold the providers turned off away");
  let dialog = null; // the editor, if one is open
  for (const p of providers.providers) {
    const list = p.off ? offList : onList;
    const open = editing === p.id;
    const row = el("div", "row provider" + (open ? " selected" : "") + (p.off ? " off" : ""));
    row.dataset.id = p.id;
    const who = el("div", "who");
    const name = el("div", "name", p.name);
    if (p.sponsored) name.append(el("span", "badge", t("sponsored")));
    if (p.off) name.append(el("span", "badge off", t("Switched off")));
    if (p.self) name.append(Object.assign(el("span", "badge" + (p.keepSelf ? "" : " off"), t("This magpie")), { title: selfNote(p) }));
    if (p.proxyGone) name.append(Object.assign(el("span", "badge off", t("Proxy missing: {name}", { name: p.proxyGone })), { title: t("This provider's proxy isn't on this computer, so its requests fail until another is picked") }));
    const n = p.models.filter((m) => m.on).length;
    // rate windows: what it bills at now (#2463)
    if (p.rateNow > 0) {
      const rate = "×" + (p.rateNow < 0.01 ? "<0.01" : +p.rateNow.toFixed(2));
      name.append(Object.assign(el("span", "badge rate-now", rate), { title: t("Bills at {rate} now: the price rate times this hour's window", { rate }) }));
    }
    // on a plan or pay as you go, quietly (EV_John_Liu on X)
    const bill = billingWord(p.billingKind);
    if (bill) name.append(el("span", "badge bill", bill));
    // a provider that only draws images (Settings → Image generation) says so
    const models = n ? t(n === 1 ? "{n} model" : "{n} models", { n })
      : p.draws ? t(p.draws === 1 ? "{n} image model" : "{n} image models", { n: p.draws }) : t(p.noModels ? "usage only" : "no models exposed");
    // every account in use refused by its vendor: signed out, as the
    // accounts list says of each, not a green "signed in"
    const inUse = (p.account?.logins || []).filter((l) => l.on || l.active);
    const lapsed = inUse.length > 0 && inUse.every((l) => l.lapsed);
    const sub = el("div", "sub", (p.account ? t(lapsed ? "{user} is signed out" : "signed in as {user}", { user: p.account.user }) : p.host) + " · " + models), ru = p.remoteUpdate;
    if (ru) sub.append(" · ", Object.assign(el("span", "rup", t(ru.say, ru)), { title: t(ru.tip, ru) }));
    who.append(name, sub);
    const using = p.agents.filter((a) => a.current);
    const uses = el("div", "uses");
    for (const a of using) {
      const b = el("button", "use");
      b.title = a.group ? t("{name} · {model}, through the routing group {group} — click to change", { name: a.name, model: a.model, group: a.group })
        : t("{name} · {model} — click to change", { name: a.name, model: a.model });
      b.append(icon(a.icon));
      b.onclick = (ev) => pickForAgent(a, p, b, ev);
      uses.append(b);
    }
    let key;
    if (p.account && lapsed) {
      key = el("span", "key acct none", t("Signed out"));
      key.title = t("Signed out — choose Sign in again on this account under Providers");
    } else if (p.account) {
      // the row names the vendor: a plan too long for the pill goes without it
      const plan = accountPlan(p.account), bare = plan.startsWith(p.name + " ") ? plan.slice(p.name.length + 1) : "";
      key = el("span", "key acct acct-plan", bare && plan.length > 15 ? bare : plan);
      key.title = t("{agent} is signed in; its models are here for every other agent", { agent: p.account.agentName });
    } else {
      key = el("span", "key " + (p.key.set ? (keyPill(p) === p.key.masked ? "on" : "on acct") : p.ready ? "free" : "none"), p.key.set ? keyPill(p) : p.ready ? t("no key") : t("needs a key"));
      key.title = p.key.set ? t("API key {masked}", { masked: p.key.masked }) : p.ready ? t("Local servers need no key") : t("Open the row and paste an API key");
    }
    const label = key.textContent;
    key.textContent = "";
    key.append(el("span", "", label));
    if (!key.title.includes(label)) key.title = (p.account && !lapsed ? accountPlan(p.account) : label) + " · " + key.title;
    const chev = el("span", "chev");
    chev.append(svg(CHEV_R, 11, 1.7));
    // a provider on is listed, and tried, in the order the user puts it in
    // (#499): its logo is the handle, as an agent row's is
    row.append(p.off ? icon(p.icon || "generic") : providerHandle(p, row), who, uses, key, providerSwitch(p), chev);
    // right-click: Move to Top, Move Up, Move Down, Move to Bottom (#1614)
    if (!p.off) row.oncontextmenu = (ev) => { ev.preventDefault(); openProviderMenu(row.querySelector(".pv-handle"), p, { x: ev.clientX, y: ev.clientY }); };
    row.onclick = async () => {
      if (!await leaveDraft()) return;
      // a list drawn before the fresh one is in (#1519) leaves out what the
      // editor shows (headers, proxies): the row opens on the fresh one
      if (providers.last) {
        try { await loadProviders(); } catch (e) { statusErr(e); return; }
        if (!providers.providers.some((x) => x.id === p.id)) return;
      }
      reEdit(open ? null : p.id);
    }; // the preset sheet stays as it is under the dialog
    list.append(row);
    if (open) dialog = renderEditor(p);
  }
  findProviders();
  // while picking (pvpick.js), its rows and bar take the place of these
  $("#pvSelect").hidden = !!pvSel || providers.providers.length < 2;
  if (pvSel) magpieCore.pvSelBar();
  renderExcluded();
  renderFileError();
  renderAccountDiscovery();
  dialog = renderAdd() || dialog;
  if (importing) dialog = renderImport(importing);
  keptIcons = null;
  markUpstream();
  globalThis.markBalances?.(); // plugins/usage/page.js
  view.scrollTop = top; // first: a closing dialog folds into its row where it is
  if (dialog) openModal(dialog, quiet); else closeModal();
}

// providerHandle is an on row's logo and its handle (#499): drag, or
// Alt+↑/↓, sets the order providers are tried in; a click opens the row.
let providerArranging = false;
function providerHandle(p, row) {
  const b = el("button", "ag-handle pv-handle");
  b.type = "button";
  b.setAttribute("aria-label", t("Arrange {agent}", { agent: p.name }));
  b.title = t("Drag to reorder — a model several providers serve goes to the higher one first · Alt+↑/↓ to move") + " · " + t("right-click to move it to the top or the bottom");
  b.append(icon(p.icon || "generic"));
  b.onkeydown = (e) => {
    if (!e.altKey || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
    e.preventDefault();
    e.stopPropagation();
    const up = e.key === "ArrowUp";
    // Alt+Shift+↑/↓: all the way to the top or the bottom
    if (e.shiftKey) arrangeProvider(p.id, up ? 0 : onProviderIds().length - 1, true);
    else stepProvider(p.id, up ? -1 : 1, true);
  };
  b.addEventListener("click", (e) => { if (b.dataset.dragged) { e.stopPropagation(); e.preventDefault(); } });
  b.onpointerdown = (e) => {
    if (providerArranging) return;
    const list = $("#providers");
    const rows = [...list.children].filter((r) => r.classList.contains("provider") && !r.hidden);
    providerArranging = dragRows(e, b, row, list, rows,
      (to) => arrangeProvider(p.id, shownToOn(rows[to]?.dataset.id)), () => { closeProtoMenu(); closeAgentMenu(); }, () => {
        providerArranging = false;
        if (accountRenderPending && !accountArranging) { accountRenderPending = false; renderProviders(); }
      });
  };
  return b;
}

// While searching, a row moves among those shown.
const onProviderIds = () => providers.providers.filter((x) => !x.off).map((x) => x.id);
const shownProviderIds = () => [...$("#providers").children].filter((r) => r.classList.contains("provider") && !r.hidden).map((r) => r.dataset.id);
const shownToOn = (id) => (id ? onProviderIds().indexOf(id) : -1);
function stepProvider(id, by, keyboard) {
  const shown = shownProviderIds(), i = shown.indexOf(id);
  if (i < 0 || i + by < 0 || i + by >= shown.length) return;
  arrangeProvider(id, shownToOn(shown[i + by]), keyboard);
}

// openProviderMenu: a row's right-click (#1614), Use first, Never a fallback
function openProviderMenu(anchor, p, at) {
  if (!anchor) return;
  const again = agentMenu?.anchor === anchor;
  closeAgentMenu();
  if (again) return;
  const on = onProviderIds(), shown = shownProviderIds();
  const i = on.indexOf(p.id), k = shown.indexOf(p.id);
  if (i < 0) return;
  openRowMenu(anchor, [
    { name: "Move to top", icon: MOVE_TOP, key: ALT + SHIFT + "↑", off: i === 0, run: () => arrangeProvider(p.id, 0) },
    { name: "Move up", icon: MOVE_UP, key: ALT + "↑", off: k <= 0, run: () => stepProvider(p.id, -1) },
    { name: "Move down", icon: MOVE_DOWN, key: ALT + "↓", off: k < 0 || k >= shown.length - 1, run: () => stepProvider(p.id, 1) },
    { name: "Move to bottom", icon: MOVE_BOTTOM, key: ALT + SHIFT + "↓", off: i === on.length - 1, run: () => arrangeProvider(p.id, on.length - 1) },
    { name: "Use first", icon: p.useFirst ? CHECK : "", sep: !0, run: () => accountAction("provider/usefirst", { id: p.id, useFirst: !p.useFirst }, t(p.useFirst ? "{name} takes its turn with the others" : "{name} is used first", { name: p.name })) },
    { name: "Never a fallback", icon: p.noStandIn ? CHECK : "", run: () => accountAction("provider/standin", { id: p.id, noStandIn: !p.noStandIn }, t(p.noStandIn ? "{name} can be a fallback again" : "{name} is never a fallback for another model", { name: p.name })) },
    { name: "Only on this device", icon: p.thisDevice ? CHECK : "", sep: !0, run: () => accountAction("provider/thisdevice", { id: p.id, thisDevice: !p.thisDevice }) },
    ...magpie.actions?.("provider", { provider: { id: p.id, name: p.name } }) || [],
  ], at);
}

// Select (eiyuuzaki2333 on X: many providers added, removed one at a
// time), by the search box: the rows, the bar and the removal are in
// pvpick.js, imported when Select is first clicked, so they weigh nothing
// on the core. pvSel is the ids picked while picking, null otherwise.
let pvSel = null, pvSelLast = null;
$("#pvSelect").onclick = async () => await leaveDraft() && loadAsset("pvpick.js").then(() => magpieCore.startPicking(), statusErr);

// Providers' search (#1614): the rows saying every word, on and off, by their
// text, ids, addresses, users and keys; a word they don't say is a model's
// they serve, named under the row (frankdeng, Neo).
let pvQuery = "";
function providerText(p, row) {
  const a = p.account;
  return [row.textContent, p.id, p.name, p.preset, p.host, p.chat, p.responses, p.anthropic, p.gemini,
    a?.user, a?.agentName, a?.plan, ...(a?.logins || []).flatMap((l) => [l.user, l.plan]),
    ...Object.values(p.accountNames || {}), ...Object.values(p.accountUsers || {}), ...(p.keyList || []).map((k) => k.name),
  ].filter(Boolean).join(" ").toLowerCase();
}
const pvSq = (s) => (s || "").toLowerCase().replace(/[\s._-]+/g, "");
function findProviders() {
  const view = $("#view-providers"), q = $("#pvQ"), none = $("#pvNone");
  q.setAttribute("aria-label", t("Find a provider"));
  $("#pvHead").hidden = !providers.providers.length;
  view.classList.toggle("pv-searching", !!pvQuery);
  const words = pvQuery.split(/\s+/).filter(Boolean), byId = new Map(providers.providers.map((p) => [p.id, p]));
  let on = 0, off = 0;
  for (const row of view.querySelectorAll("#providers > .row.provider, #offProviders > .row.provider")) {
    const p = byId.get(row.dataset.id);
    row.querySelector(".pv-hits")?.remove();
    const own = p ? providerText(p, row) : "", rest = words.filter((w) => !own.includes(w));
    const hits = rest.length ? (p?.models || []).filter((m) => m.on && rest.every((w) => (pvSq(m.id) + "|" + pvSq(m.name)).includes(pvSq(w)))).map((m) => m.id) : [];
    const hit = !p || !rest.length || hits.length;
    if (hits.length) row.querySelector(".who").append(el("div", "sub pv-hits", t("Serves {models}", { models: hits.join(", ") })));
    row.hidden = !hit;
    if (hit) p?.off ? off++ : on++;
  }
  // while searching, the ones off that match show, whatever the fold says
  const fold = $("#foldOff"), offs = pvQuery ? off : providers.providers.filter((p) => p.off).length;
  fold.disabled = !!pvQuery;
  fold.setAttribute("aria-expanded", String(!!pvQuery || !offFolded));
  $("#providers").hidden = pvQuery ? !on : offs === providers.providers.length;
  $("#offHead").hidden = !offs;
  $("#offProviders").hidden = !offs || !pvQuery && offFolded;
  $("#offCount").textContent = offs || "";
  none.hidden = !pvQuery || on + off > 0;
  none.textContent = none.hidden ? "" : t("No provider matches “{q}”", { q: q.value.trim() });
}
{
  const q = $("#pvQ");
  if (q) {
    q.oninput = () => { pvQuery = q.value.trim().toLowerCase(); findProviders(); };
    setupPaste(q);
    q.onkeydown = (e) => {
      if (e.key !== "Escape" || !q.value) return;
      e.preventDefault();
      e.stopPropagation();
      q.value = "";
      pvQuery = "";
      findProviders();
    };
  }
}

// arrangeProvider puts the provider at index `to` among the ones on; the
// ones switched off keep their places among the rest. The list is drawn in
// its new order at once and put back if the save fails.
async function arrangeProvider(id, to, keyboard) {
  const prev = providers;
  const on = prev.providers.filter((p) => !p.off).map((p) => p.id);
  const from = on.indexOf(id);
  if (from < 0 || to < 0 || to >= on.length || to === from) return;
  on.splice(to, 0, ...on.splice(from, 1));
  let k = 0;
  const order = prev.providers.map((p) => (p.off ? p.id : on[k++]));
  const byId = new Map(prev.providers.map((p) => [p.id, p]));
  const handle = () => $(`#providers .row.provider[data-id="${CSS.escape(id)}"] .pv-handle`);
  providers = { ...prev, providers: order.map((x) => byId.get(x)) };
  renderProviders();
  if (keyboard) handle()?.focus(NO_SCROLL);
  const seq = ++providerArrangeSeq;
  let next;
  try {
    next = await api("providers/arrange", { order });
    status(t("Provider order saved"), "ok");
  } catch (e) {
    next = prev;
    statusErr(e);
  }
  // a later move, made while this one was saved, has the last word
  if (seq !== providerArrangeSeq) return;
  // the handle the keyboard is on keeps it as the list is drawn again: this
  // one's, or another's taken up while this one was saved
  const a = document.activeElement, held = a?.matches?.("#providers .pv-handle") ? a.closest(".row.provider").dataset.id : null;
  providers = next;
  renderProviders();
  if (held) $(`#providers .row.provider[data-id="${CSS.escape(held)}"] .pv-handle`)?.focus(NO_SCROLL);
}
let providerArrangeSeq = 0;

// providerSwitch turns a provider off and on (#163): off, it stays with its
// keys and settings, but agents are given none of its models and no request
// goes to it (a key out of quota, say), without removing it.
function providerSwitch(p) {
  const on = !p.off;
  const s = libSwitch("pswitch", on, t("Use {name}", { name: p.name }));
  s.title = on ? t("On · switch it off and agents no longer get its models; its keys and settings are kept") : t("Off · switch it on and agents get its models again");
  s.onclick = (e) => { e.stopPropagation(); switchProvider(p, !on, s); };
  return s;
}

// switchProvider saves it on or off at once, leaving an editor open as it
// was; the agents' own model lists follow.
async function switchProvider(p, on, s) {
  s?.classList.toggle("on", on);
  try {
    providers = await api("provider/" + (on ? "on" : "off"), { id: p.id });
    renderProviders();
    state = await api("state");
    renderAgents();
    saidMoved(t(on ? "{name} is on" : "{name} is off: agents no longer get its models", { name: p.name }));
  } catch (e) {
    s?.classList.toggle("on", !on);
    statusErr(e);
  }
}

// renderFileError: over the list, that providers.json is there but can't
// be read, so the list is the signed-in accounts alone: magpie left the
// file as it is, and nothing is saved over it until it is fixed or moved.
function renderFileError() {
  const box = $("#fileError");
  if (!box) return;
  box.replaceChildren();
  box.hidden = !providers.fileError;
  if (box.hidden) return;
  const r = el("div", "signing file-error");
  r.setAttribute("role", "alert");
  r.append(el("span", "mark", "!"));
  const tt = el("span", "tt");
  tt.append(el("span", "n", t("Your providers file can't be read")),
    el("span", "s", t("magpie left it unchanged and lists no providers from it. Fix the file or move it aside, then reopen this page; until then, changes to providers are refused.")),
    el("span", "s", providers.fileError));
  r.append(tt);
  box.append(r);
}

function renderAccountDiscovery() {
  const box = $("#accountDiscovery");
  const off = !!(state?.settings?.noAccountDiscovery || prefs?.noAccountsEnv);
  box.hidden = !off;
  box.replaceChildren(...(off ? [discoveryOffLine()] : []));
}

// discoveryOffLine: subscription accounts are off in Settings › Privacy,
// so none of them works; said here, with the way to the switch
function discoveryOffLine() {
  const go = el("button", "text action", t("Settings › Privacy"));
  go.onclick = (e) => openSettingsAt(e, "privacy", "#discoveryList .row");
  return depLine("discovery-off", t("Subscription accounts are off"), prefs?.noAccountsEnv ? t("Off for this run: MAGPIE_NO_ACCOUNTS is set") : t("magpie reads none of your agents' sign-ins, so no subscription works. API-key providers work as before."), go);
}

// depLine: one quiet line over the Providers list: an amber dot, what
// happened and why, and its buttons on the right
function depLine(kind, head, why, ...acts) {
  const card = el("div", "deprecation " + kind), body = el("div", "dep-body"), a = el("div", "dep-acts");
  card.setAttribute("role", "note");
  body.append(el("div", "dep-head", head), el("p", "dep-why", why));
  a.append(...acts);
  card.append(el("span", "dep-dot"), body, a);
  return card;
}

// Sign-ins magpie found but leaves alone, so nobody wonders why an agent that
// is clearly logged in is not in the list: the ones the user removed.
function renderExcluded() {
  const box = $("#excluded");
  box.replaceChildren();
  for (const x of providers.excluded) {
    if (x.quiet) continue; // dismissed: the Add sheet offers it back (#116)
    const r = el("div", "excluded");
    r.append(icon(x.agentIcon), el("span", "", ""));
    r.lastChild.append(el("b", "", t(x.signedOut ? "{agent}'s saved accounts aren't offered. " : "{agent} is signed in, but stays out of this list. ", { agent: x.agentName })), x.signedOut ? x.why : t(x.why));
    if (x.provider) {
      const back = el("button", "link", t("Add it back"));
      back.onclick = () => providerAction("show", { id: x.provider }, t("{name} added back", { name: x.agentName }));
      const quiet = el("button", "link", t("Don't remind me"));
      quiet.title = t("Hide this line; Add a provider still offers it back");
      quiet.onclick = () => providerAction("quiet", { id: x.provider });
      const out = el("button", "link", t("Sign out"));
      out.title = t("magpie signs out the accounts it keeps for {name}; adding it again signs in afresh", { name: x.agentName });
      out.onclick = () => askForgetAccount(x);
      r.lastChild.append(" ", back, " · ", quiet, " · ", out);
    }
    // an agent signed out here (a banned account logged out, say) lists
    // its saved accounts nowhere else, so this is where they are removed
    // the keychain didn't give Codex's sign-in (#2367): read it once more,
    // the refusal magpie kept dropped, rather than wait it out or restart
    if (x.retry) {
      const again = el("button", "link", t("Try again"));
      again.title = t("Ask the macOS keychain for {agent}'s sign-in again", { agent: x.agentName });
      again.onclick = () => providerAction("keychain-retry", {}, t("{agent}'s sign-in was read from the keychain", { agent: x.agentName }));
      r.lastChild.append(" ", again);
    }
    if (x.signedOut && x.users?.length) {
      const rm = el("button", "link", t("Remove"));
      rm.title = t("magpie forgets the accounts it saved; {agent}'s own files are left as they are", { agent: x.agentName });
      rm.onclick = () => askForgetSaved(x);
      r.lastChild.append(x.retry ? " · " : " ", rm);
    }
    box.append(r);
  }
}

// askForgetSaved asks before magpie drops the accounts it saved of an agent
// signed out here, as a reset asks; it forgets only magpie's copies, never
// the agent's own files or keychain. It is the reset's dialog, so the
// backdrop and Escape close it the same way.
function askForgetSaved(x) {
  const ed = el("div", "editor forget-ask");
  const head = el("div", "ehead");
  head.append(icon(x.agentIcon), el("b", "", t(x.users.length === 1 ? "Remove {agent}'s saved account?" : "Remove {agent}'s {n} saved accounts?", { agent: x.agentName, n: x.users.length })));
  ed.append(head);
  ed.append(el("p", "lib-confirm", t("magpie forgets its copy of {users}. {agent}'s own files and sign-in, and the account itself, are left as they are.", { users: x.users.join(", "), agent: x.agentName })));
  const bar = el("div", "bar");
  const go = el("button", "text primary danger-fill", t("Remove"));
  go.onclick = async (e) => {
    e.stopPropagation();
    go.disabled = true;
    go.classList.add("busy");
    for (const [i, user] of x.users.entries()) {
      const last = i === x.users.length - 1;
      if (!await accountAction("login/forget", { agent: x.agent, user }, last ? t("{user} removed", { user: x.users.join(", ") }) : "", true)) {
        go.disabled = false;
        go.classList.remove("busy");
        return;
      }
    }
    closeConfirmAsk();
  };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cancel.focus();
}

// askForgetAccount asks before magpie signs a removed account out for
// good: what magpie keeps of its sign-ins goes, so adding it again signs in
// afresh rather than bringing the old account back (#694). The vendor's
// account itself is left as it is.
function askForgetAccount(x) {
  const ed = el("div", "editor forget-ask");
  const head = el("div", "ehead");
  head.append(icon(x.agentIcon), el("b", "", t("Sign {name} out of magpie?", { name: x.agentName })));
  ed.append(head);
  ed.append(el("p", "lib-confirm", t("magpie signs out the accounts it keeps for {name} and forgets them; adding {name} again signs in afresh. The account itself is left as it is.", { name: x.agentName })));
  // the one Codex is signed in to goes last, and Codex with it (ForgetLogin)
  if (x.agent === "codex") ed.append(el("p", "lib-confirm", t("Codex itself is signed out too, as codex logout does.")));
  const bar = el("div", "bar");
  const go = el("button", "text primary danger-fill", t("Sign out"));
  go.onclick = async (e) => {
    e.stopPropagation();
    go.disabled = true;
    go.classList.add("busy");
    // failed, the ask stays with the error in it rather than close over it
    // (#874: the error showed for a blink as the ask closed)
    if (await providerAction("forget", { id: x.provider }, t("{name} signed out", { name: x.agentName }))) closeConfirmAsk();
    else go.disabled = false;
  };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cancel.focus(NO_SCROLL);
}

// askSignOutLogin asks before Codex is signed out of its only account, as
// codex logout does: its sign-in file goes and magpie forgets the account.
// It is the reset's dialog, so the backdrop and Escape close it the same way,
// back to the provider's editor it was asked from.
function askSignOutLogin(a, l) {
  const ed = el("div", "editor forget-ask");
  const head = el("div", "ehead");
  head.append(icon(a.agentIcon), el("b", "", t("Sign {agent} out of {user}?", { agent: a.agentName, user: l.user })));
  ed.append(head);
  ed.append(el("p", "lib-confirm", t("{agent} is signed out, as codex logout does, and magpie forgets the account. Sign in again to use it; an open {agent} may need quitting and opening again. The account itself is left as it is.", { agent: a.agentName })));
  const bar = el("div", "bar");
  const go = el("button", "text primary danger-fill", t("Sign out"));
  go.onclick = async (e) => {
    e.stopPropagation();
    go.disabled = true;
    go.classList.add("busy");
    if (await accountAction("login/forget", { agent: a.agent, user: l.user }, t("{agent} signed out of {user}", { agent: a.agentName, user: l.user }), true)) closeConfirmAsk();
    else go.disabled = false;
  };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  ed.back = renderProviders; // the provider's editor it was asked from
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cancel.focus(NO_SCROLL);
}

// accountPlan is the account's chip: its vendor and plan, the plan alone
// when it already names the vendor (a plugin's own "Zed Pro").
function accountPlan(a) {
  if ((a.agent === "codex" || a.agent === "chatgpt-api") && !a.plugin) {
    const plan = planName(a.plan || "");
    return plan ? "ChatGPT " + plan[0].toUpperCase() + plan.slice(1) : "ChatGPT";
  }
  return a.plan || t("signed in");
}



// The request archive: each call, secrets out, kept in sync's S3 bucket or
// else a folder here (gateway/archive*.go), read back by its Usage row. Its
// switch is over that list (Jorben); where it keeps is its tooltip, a failed
// save is beside it. It is changed in place, never swapped out mid-press.
let archiveSaving = false;
function renderArchive() {
  const box = $("#ledArchive");
  if (!box) return;
  // not said Off before the gateway's state is in
  box.hidden = !providers?.gateway;
  if (box.hidden) return;
  const a = providers.gateway.archive || {};
  let b = box.querySelector(".led-arch-sw");
  if (!b) {
    b = el("button", "led-arch-sw");
    b.type = "button";
    b.setAttribute("role", "switch");
    const sw = el("span", "lib-switch");
    sw.append(el("i"));
    b.append(el("span", "led-arch-name"), sw);
    b.onclick = () => {
      if (archiveSaving) return;
      archiveSaving = true;
      renderArchive();
      api("settings/archive", { on: !providers.gateway.archive?.on })
        .then((na) => { providers.gateway.archive = na; })
        .catch(statusTErr)
        .finally(() => { archiveSaving = false; renderArchive(); });
    };
    box.append(b);
  }
  b.classList.toggle("on", !!a.on);
  b.querySelector(".lib-switch").classList.toggle("on", !!a.on);
  b.setAttribute("aria-checked", !!a.on);
  b.disabled = archiveSaving;
  b.querySelector(".led-arch-name").textContent = t("Request archive");
  const o = { where: a.bucket || a.folder, size: fmtBytes(a.cap) };
  b.title = a.bucket ? t("Keeps each call’s headers and bodies, secrets taken out, in {where}, up to {size}", o)
    : t("Keeps each call’s headers and bodies, secrets taken out, on this computer in {where}, the oldest removed past {size}", o);
  let err = box.querySelector(".led-arch-err");
  if (a.on && a.error) {
    if (!err) { err = el("span", "led-arch-err"); box.prepend(err); }
    err.textContent = t(a.bucket ? "Upload failed" : "Not saved");
    err.title = t(a.bucket ? "Last upload failed: {e}" : "Last save failed: {e}", { e: a.error });
  } else err?.remove();
}

// An agent's model field, and whether any of its options come from provider p.
function modelField(a) {
  const agent = state.agents.find((x) => x.id === a.id);
  return agent?.fields.find((f) => f.key === "model") || null;
}
function ofProvider(p) { return new RegExp(`^(magpie/)?${p.id.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/`); }

// Pick one of this provider's models for an agent, straight from the row.
function pickForAgent(a, p, btn, ev) {
  const agent = state.agents.find((x) => x.id === a.id);
  const field = modelField(a);
  if (!field) return;
  // on a routing group: the whole picker, the group first, not only this
  // provider's models — picking one would take the agent off the group
  if (a.group) return openPicker(agent, field, btn, ev);
  const pre = ofProvider(p);
  if (!field.options.some((o) => pre.test(o.value))) {
    ev.stopPropagation();
    status(t("{p} exposes no models yet — pick some below", { p: p.name }), "warn");
    reEdit(p.id);
    return;
  }
  openPicker(agent, field, btn, ev, (o) => pre.test(o.value));
}

// The add sheet offers ChatGPT, plugin providers, and the endpoint forms.
let presetQuery = "", addReturnPick = null;
function renderAdd() {
  const sheet = $("#addSheet");
  // a redraw (providers reloaded) gives the focus back where it was in it
  const active = document.activeElement, hadFocus = sheet.contains(active);
  const focusPick = hadFocus && active.closest("[data-pick]")?.dataset.pick;
  const selection = hadFocus && active.matches(".find") ? [active.selectionStart, active.selectionEnd] : null;
  sheet.replaceChildren();
  // A sheet put away by a redraw rather than rolled up (a sign-in done
  // opens its account's editor, an import or an action closes it) takes
  // what it held with it, as closeAddSheet does: a click in it still held
  // the page where the sheet had been, and the room made for that was left
  // under a list now ending far above it — the page blank (#509).
  if (!adding && !sheet.hidden) {
    const view = $("#view-providers");
    if (held?.v === view) held = null;
    setRoom(view, 0);
  }
  sheet.hidden = !adding;
  // Duplicate and Add another open a new provider's editor with no sheet
  if (!adding) return editing && typeof editing === "object" ? renderEditor(null, editing.preset) : null;
  const head = el("div", "row-head");
  head.append(el("span", "label", t(providers.providers.length ? "Add a provider" : "Add your first provider")), el("span", "grow"));
  const q = input(presetQuery, t("Find a provider"));
  q.className = "find";
  // Escape empties the search, then closes the sheet; it never hides the tray
  q.onkeydown = (e) => {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    if (q.value) { q.value = presetQuery = ""; drawTiles(); } else if (providers.providers.length) closeAddSheet();
  };
  q.oninput = () => { presetQuery = q.value; drawTiles(); };
  setupPaste(q);
  // its hint never cut off (addfloat.js wholeHint)
  loadAsset("addfloat.js").then(() => magpieCore.wholeHint(q), () => {});
  const c = el("button", "text custom" + (editing?.custom ? " on" : ""));
  c.append(svg(PLUS, 11, 1.8), t("Custom provider"));
  c.dataset.pick = "custom";
  c.title = t("any OpenAI or Anthropic compatible URL");
  c.onclick = () => reEdit({ custom: true });
  // the sheet's tools, one group: scrolled out of sight beside the sidebar
  // they show in the title bar (addToolsFloat), the same nodes, so the
  // search keeps its words and the focus
  const tools = el("span", "add-tools");
  tools.append(q, c);
  head.append(tools);
  if (providers.providers.length) {
    const x = el("button", "text", t("Close"));
    x.onclick = closeAddSheet;
    head.append(x);
  }
  sheet.append(head);
  const tiles = el("div", "tiles");
  sheet.append(tiles);
  const drawTiles = () => {
    tiles.replaceChildren();
    const f = presetQuery.trim().toLowerCase();
    // the note is found in the words it is shown in, too (远程 for Remote magpie)
    const hit = (pr) => !f || pr.name.toLowerCase().includes(f) || pr.id.includes(f) || hostOf(pr.chat || pr.responses || pr.anthropic).includes(f) || (pr.note || "").toLowerCase().includes(f) || (pr.note ? t(pr.note).toLowerCase().includes(f) : false);
    // a section: its name, what it is in a word, and its rows, three to a line
    const section = (title, hint) => {
      const k = el("div", "kind");
      k.append(el("b", "", t(title)));
      if (hint) k.append(el("span", "", t(hint)));
      const grid = el("div", "grid");
      tiles.append(k, grid);
      return grid;
    };
    let any = false;
    const matches = (sub) => signing?.agent === sub.agent || !f || sub.name.toLowerCase().includes(f) || sub.agent.includes(f);
    if (matches(CHATGPT_SUBSCRIPTION) || "subscription".includes(f)) {
      any = true;
      const grid = section("Subscriptions", "sign in, no key");
      grid.append(subTile(CHATGPT_SUBSCRIPTION));
      if (signing?.agent === CHATGPT_SUBSCRIPTION.agent) tiles.append(renderSigning(CHATGPT_SUBSCRIPTION));
    }
    const browse = !f || "plugins".includes(f) || t("From plugins").toLowerCase().includes(f);
    const plugged = pluginSubs().filter((sub) => browse || matches(sub));
    if (plugged.length || browse) {
      any = true;
      const grid = section("From plugins", "signed in by an OpenCode plugin or a pi package");
      for (const sub of plugged) grid.append(subTile(sub));
      if (browse) grid.append(morePluginsTile(f));
      const current = plugged.find((sub) => signing?.agent === sub.agent);
      if (current) tiles.append(renderSigning(current));
    }
    // the removed ones the user asked not to be reminded of, each with its
    // two ways out side by side: added back as it was, or signed out for
    // good (#694, mintonight: no menu to open first, and no "Don't show
    // here": hiding one left its sign-in where it was). One hidden before
    // (#116) is listed with the rest.
    const gone = (providers.excluded || []).filter((x) => x.quiet && x.provider && (!f || x.agentName.toLowerCase().includes(f) || x.agent.includes(f)));
    if (gone.length) {
      any = true;
      const grid = section("Removed from magpie", "still signed in");
      for (const x of gone) {
        const r = el("div", "tile removed");
        r.dataset.pick = "removed:" + x.provider; // not the subscription's own row, named alike
        const nm = el("span", "nm");
        nm.append(el("span", "n", x.agentName));
        const back = el("button", "text action", t("Add it back"));
        back.title = t("its accounts and model picks as they were");
        back.onclick = (e) => { e.stopPropagation(); providerAction("show", { id: x.provider }, t("{name} added back", { name: x.agentName })); };
        const out = el("button", "text action danger", t("Sign out…"));
        out.title = t("magpie forgets its accounts; adding it again signs in afresh");
        out.onclick = (e) => { e.stopPropagation(); askForgetAccount(x); };
        const acts = el("span", "acts");
        acts.append(back, out);
        r.append(icon(x.agentIcon), nm, acts);
        grid.append(r);
      }
    }
    const remote = providers.presets.find((preset) => preset.kind === "remote");
    if (remote && hit(remote)) {
      any = true;
      section("Another computer's magpie", "shared on its network").append(tile(remote));
    }
    if (!any) {
      const none = el("div", "none");
      none.append(t("Nothing called “{q}”. ", { q: presetQuery.trim() }));
      const b = el("button", "link", t("Add it as a custom provider"));
      b.onclick = c.onclick;
      const pl = el("button", "link", t("look for a plugin"));
      pl.onclick = () => openPlugins(presetQuery.trim());
      none.append(b, t(", or "), pl);
      tiles.append(none);
    }
  };
  drawTiles();
  // its tools shown in the title bar once out of sight (addfloat.js)
  if (magpieCore.addToolsFloat) magpieCore.addToolsFloat(true); else loadAsset("addfloat.js").then(() => magpieCore.addToolsFloat(true), () => {});
  if (hadFocus && $("#modal").hidden) {
    (focusPick && sheet.querySelector(`[data-pick="${CSS.escape(focusPick)}"]`) || q).focus(NO_SCROLL);
    if (selection) q.setSelectionRange(...selection);
  }
  return editing && typeof editing === "object" ? renderEditor(null, editing.preset) : null;
}

// pickRow is one row of the add sheet: an icon and a name, nothing framing
// them; what more there is to say goes in its title.
function pickRow(ic, name, cls = "") {
  const b = el("button", "tile" + cls);
  b.dataset.pick = name; // the dialog it opens folds back into it, re-rendered
  const nm = el("span", "nm");
  nm.append(el("span", "n", name));
  b.append(icon(ic), nm);
  return b;
}

// morePluginsTile: the add sheet's way to the Plugins tab, where more
// subscriptions are, each signed in to by a plugin
function morePluginsTile(q) {
  const b = el("button", "tile more-plugins");
  b.dataset.pick = "plugins";
  const nm = el("span", "nm");
  nm.append(el("span", "n", t("More in Plugins")));
  const ic = el("span", "puzzle");
  ic.append(svg(PUZZLE, 15, 1.4));
  b.append(ic, nm, svg(CHEV_R, 11, 1.6));
  b.title = t("Subscriptions magpie doesn't sign in to itself: install a plugin for one in the Plugins tab");
  b.onclick = () => openPlugins(q);
  return b;
}

// openPlugins: the Plugins tab, looking for q when there is one
async function openPlugins(q) {
  if (mode !== "window") { api("window/main?view=plugins&q=" + encodeURIComponent(q || ""), {}).catch(() => {}); return; }
  if (!await show("plugins")) return;
  magpieCore.pluginQuery?.(q || "");
}

// pluginSignIn: a plugin's provider signed in to as every subscription is,
// in the Providers add sheet. Its sign-in is drawn at the sheet's foot,
// under every tile: the click that asked for it, on the Plugins page, takes
// the reader there, with room around it for what the sign-in asks next.
async function pluginSignIn(id, e) {
  const go = scrollOnPurpose(e, 3000);
  if (!await show("providers")) return;
  closeModal();
  adding = true; editing = null; draft = null; presetQuery = "";
  renderProviders();
  startSignIn(id);
  if (!go) return;
  $("#addSheet .signing")?.scrollIntoView({ block: "center" });
  arrived($("#view-providers"));
}

// openProvider: a provider opened in the Providers tab
async function openProvider(id) {
  if (view === "providers" && !await leaveDraft()) return;
  if (!await show("providers")) return;
  closeModal();
  adding = false; editing = id; draft = null; presetQuery = "";
  // the list not in yet (the tab not opened before), show's load draws it
  // with this one open
  if (providers) renderProviders();
  syncURL();
}

// a row already added: a green dot after its name, and how many accounts
// when a subscription has more than one
function markAdded(b, n = 1) {
  b.classList.add("added");
  const nm = b.querySelector(".nm");
  nm.append(el("span", "have"));
  if (n > 1) nm.append(el("span", "cnt", String(n)));
}

// the add sheet names a row without what its title tells: a subscription's
// plan in brackets, a preset's long name
const shortName = (name) => name.replace(/\s*[(（][^()（）]*[)）]\s*$/, "") || name;

// regionAt is the region of a preset a draft's endpoints are at, by its
// chat URL (a new one's are the preset's own: its first region)
const regionAt = (pr, d) => pr?.regions?.find((r) => r.chat && r.chat === (d?.chat || pr.chat));

// the first provider made from a preset, which may not have the preset's id
const presetProvider = (pr) => providers.providers.find((p) => p.preset === pr.id) || providers.providers.find((p) => p.id === pr.id);

// subTile adds a subscription: one more account when the agent has some.
function subTile(x) {
  const have = providers.providers.find((p) => p.account?.agent === x.agent);
  const n = have ? (have.account.logins?.length || 1) : 0;
  const b = pickRow(x.icon, shortName(x.name), signing?.agent === x.agent ? " on" : "");
  b.title = t("{name} subscription", { name: x.name }) + " · " + x.plans;
  if (x.hint) b.title += "\n" + t(x.hint);
  if (n) {
    markAdded(b, x.single ? 1 : n);
    b.title += "\n" + (x.single ? t("Signed in") : t(n === 1 ? "1 account" : "{n} accounts", { n })) + " · " + t(x.single ? "signed in · click to switch account" : "click to add another account");
  }
  b.onclick = () => startSignIn(x.agent);
  return b;
}

function tile(pr) {
  const b = pickRow(pr.icon || "generic", pr.short || pr.name, editing?.preset === pr.id ? " on" : "");
  if (pr.sponsored) b.querySelector(".nm").append(el("span", "badge", t("sponsored")));
  b.title = (pr.short ? pr.name + " · " : "") + (pr.note ? t(pr.note) : hostOf(pr.chat || pr.responses || pr.anthropic));
  if (pr.added) {
    markAdded(b);
    b.title = t("{name} is already added — open it", { name: pr.name });
    const have = presetProvider(pr);
    b.onclick = () => reEdit(have?.id ?? pr.id);
  } else {
    b.onclick = () => reEdit({ preset: pr.id });
  }
  return b;
}

let fieldIDs = 0;
// A hint explains the field: where a pointer can rest (a mouse), app.css
// keeps it out of sight and settingshints.js shows it in a card on
// resting over the field, or on a key reaching it, as Settings does
// (yujezhang on X, 11-10: "界面只保留完成操作必需的信息"). lead is the
// one short line that stays in sight there: what turning it on costs.
function field(label, control, hint, lead) {
  const l = el("label", "", label);
  const wrap = el("div", hint ? "fld" : "");
  wrap.append(control);
  if (hint) {
    const lines = [lead && el("div", "hint lead", lead), el("div", "hint expl", hint)].filter(Boolean);
    for (const help of lines) {
      help.id = "field-help-" + ++fieldIDs;
      wrap.append(help);
    }
  }
  fieldInputs(l, control);
  return [l, wrap];
}
// a field's inputs named by its label, and described by its hint: a screen
// reader reads the hint, not the lead it repeats
function fieldInputs(l, control) {
  const sel = "input, select, textarea", inputs = control.matches(sel) ? [control] : [...control.querySelectorAll(sel)];
  const label = l.textContent, help = control.parentElement.querySelector(":scope > .hint:last-child");
  for (const input of inputs) {
    if (label && !input.id) input.id = "field-" + ++fieldIDs;
    if (label && !input.closest("label") && !input.hasAttribute("aria-label") && !input.hasAttribute("aria-labelledby")) input.setAttribute("aria-label", label);
    if (help) input.setAttribute("aria-describedby", [input.getAttribute("aria-describedby"), help.id].filter(Boolean).join(" "));
  }
  if (label && inputs.length) l.htmlFor = inputs[0].id;
}
// decimalOf is a number as typed in a price box, a comma taken for the
// decimal point as some keyboards give it (0,25); NaN for anything else.
// The boxes are text ones: a number box drops what its locale doesn't
// take, and "0,25" became 25.
function decimalOf(s) {
  s = String(s ?? "").trim();
  if (/^\d*,\d+$/.test(s)) s = s.replace(",", ".");
  return /^(\d+\.?\d*|\.\d+)$/.test(s) ? Number(s) : NaN;
}
// tokensTyped is a number of tokens as typed, 272K, 1M or 200000; NaN for
// anything else
function tokensTyped(s) {
  const x = /^(\d+(?:[.,]\d+)?)\s*([km]?)$/i.exec(String(s ?? "").trim());
  if (!x) return NaN;
  const n = Math.round(Number(x[1].replace(",", ".")) * ({ k: 1e3, m: 1e6 }[x[2].toLowerCase()] || 1));
  return n > 0 ? n : NaN;
}
function tokenSize(n) {
  return n >= 1e6 && n % 1e6 === 0 ? n / 1e6 + "M" : n >= 1e3 && n % 1e3 === 0 ? n / 1e3 + "K" : String(n);
}
// samePrice: two prices alike in every part, their 1-hour cache writes and
// long-context prices included
function samePrice(a, b) {
  const norm = (p) => JSON.stringify([p.input, p.output, p.cache_read || 0, p.cache_write || 0, p.cache_write_1h || 0,
    (p.tiers || []).map((x) => [x.above, x.input, x.output, x.cache_read || 0, x.cache_write || 0, x.cache_write_1h || 0])]);
  return norm(a) === norm(b);
}
function input(value, placeholder, type = "text") {
  const i = el("input");
  i.type = type;
  i.value = value || "";
  i.placeholder = placeholder || "";
  i.spellcheck = false;
  i.autocomplete = "off";
  i.onkeydown = (e) => {
    e.stopPropagation();
    if (e.key === "Escape") {
      if (editing !== null || importing) cancelEdit();
    }
  };
  return i;
}
// keep: leaving the page, a sign-in under way in the editor goes on; the
// editor put away (Cancel, Escape, a click outside) takes it with it (#526)
let providerDraftRef = null, providerDraftBase = "";
function providerDraftValue() {
  return JSON.stringify({ ...draft, headers: headersOf(draft?.headers), modelHeaderRows: undefined, onLimits: undefined, modelPrefs: modelPrefsOfDraft() });
}
function providerDirty() {
  // Price boxes parse on change; a page closed while typing hasn't blurred one yet.
  const active = document.activeElement;
  if (accountModelsDraft(providers?.providers?.find((p) => p.id === editing)) !== null) return true;
  return !!draft && draft === providerDraftRef && (providerDraftValue() !== providerDraftBase ||
    (active?.matches(".editor .mprice input") && active.value !== active.defaultValue));
}

let confirmationPending = null;
function confirmAction(title, message, action) {
  if (confirmationPending) return Promise.resolve(false);
  const dialog = el("dialog", "action-confirm");
  dialog.setAttribute("role", "alertdialog");
  dialog.setAttribute("aria-labelledby", "actionConfirmTitle");
  dialog.setAttribute("aria-describedby", "actionConfirmMessage");
  const heading = el("h2", "", title); heading.id = "actionConfirmTitle";
  const description = el("p", "", message); description.id = "actionConfirmMessage";
  const bar = el("div", "bar");
  const cancel = el("button", "text", t("Cancel"));
  const accept = el("button", "text primary danger-fill", action);
  cancel.type = accept.type = "button";
  bar.append(el("span", "grow"), cancel, accept);
  dialog.append(heading, description, bar);
  const previousFocus = document.activeElement;
  document.body.append(dialog);
  return new Promise((resolve) => {
    confirmationPending = dialog;
    const finish = (accepted) => {
      dialog.close(); dialog.remove(); confirmationPending = null;
      if (previousFocus?.isConnected) previousFocus.focus(NO_SCROLL);
      resolve(accepted);
    };
    cancel.onclick = () => finish(false);
    accept.onclick = () => finish(true);
    dialog.addEventListener("cancel", (event) => { event.preventDefault(); finish(false); });
    // the dialog's ::backdrop is the dialog itself, outside its box
    const onBackdrop = backdropClick(dialog, (event) => {
      const rect = dialog.getBoundingClientRect();
      return event.target === dialog && (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom);
    });
    dialog.addEventListener("click", (event) => { if (onBackdrop(event)) finish(false); });
    // Keep the underlying editor's Escape handlers from seeing this dialog.
    dialog.addEventListener("keydown", (event) => {
      event.stopPropagation();
      if (event.key !== "Tab") return;
      const boundary = event.shiftKey ? cancel : accept;
      if (document.activeElement !== boundary) return;
      event.preventDefault();
      (event.shiftKey ? accept : cancel).focus();
    });
    // Open after the triggering Escape has finished, so it cannot cancel this dialog.
    requestAnimationFrame(() => {
      dialog.showModal();
      cancel.focus(NO_SCROLL);
    });
  });
}
// Settings › Uninstall magpie: the agents and the service first, each
// failure said and nothing more removed; then magpie quits and its files go
// once it has (uninstall.go).
async function uninstallMagpie(btn) {
  if (!(await confirmAction(t("Uninstall magpie?"), t("Every agent is disconnected and gets back what it had before magpie; what you changed by hand since stays. magpie's background service, opening at login and shortcuts are removed, and once it quits, its providers, keys, settings and usage are deleted. The app itself stays where it is: delete it to finish."), t("Uninstall")))) return;
  btn.disabled = true;
  try {
    const r = await api("uninstall", {});
    if (r.failed) {
      const left = r.says.filter((l) => l.startsWith("!")).map((l) => l.slice(2)).join("; ");
      if (await confirmAction(t("Some of magpie couldn't be taken off"), t("Nothing else was removed, and magpie keeps running. What is left: {left}", { left }), t("Try again"))) return uninstallMagpie(btn);
      return;
    }
    await api("uninstall/finish", {});
  } catch (e) {
    statusTErr(e);
  } finally {
    if (btn.isConnected) btn.disabled = false;
  }
}
function confirmRemoval(name, consequence = "This removes the selected item. Continue?") {
  return confirmAction(t("Remove {name}?", { name }), t(consequence), t("Remove"));
}
function confirmDiscard() {
  return confirmAction(t("Discard"), t("Discard unsaved changes? Your changes will be lost."), t("Discard"));
}
// opens x's editor (a provider id, { preset } or { custom }) with a new draft
function reEdit(x) { editing = x; draft = null; renderProviders(); }
// true when the open provider draft has nothing to lose, or the reader lets it go
const leaveDraft = async () => !providerDirty() || await confirmDiscard();
async function cancelEdit(keep) {
  if ((providerDirty() || (importing && modalFormDirty())) && !(await confirmDiscard())) return false;
  if (keep !== true) dropSigningIn(editing);
  editing = null; draft = null; acctModels = null; importing = null; renderProviders();
  return true;
}
window.addEventListener("beforeunload", (e) => {
  if (providerDirty() || magpie.call("routing", "dirty") || ((view === "library" || importing) && modalFormDirty())) {
    e.preventDefault();
    e.returnValue = "";
  }
});

// priceTypedError: a model with no list price given half a price in Names &
// levels holds the Save, its empty box focused, rather than drop the half.
function priceTypedError(ed) {
  const id = Object.keys(draft?.priceTyped || {}).find((x) => !draft.chosen?.length || draft.chosen.includes(x));
  if (id === undefined) return false;
  const row = [...ed.querySelectorAll(".mname")].find((r) => r.querySelector("code")?.textContent === id);
  [...(row?.querySelectorAll(".mprice input") || [])].find((i) => i.value.trim() === "" && !i.placeholder)?.focus(NO_SCROLL);
  editorError(t("{id} has no list price: give its input and output prices", { id }), "warn");
  return true;
}

// modelPrefsOfDraft: the names, levels and images staged in the editor's
// Model settings, for its Save, or nothing when none changed.
function modelPrefsOfDraft() {
  const x = draft?.modelPrefs;
  return x && Object.keys(x).length ? x : undefined;
}

// proxyPicker: one provider's proxy (#237): Settings', none or its own,
// as proxyMode ("" global, "direct", "custom") and proxyURL
const PROXY_HINT = {
  "": "Follows the proxy in Settings",
  direct: "Requests to it go direct, whatever the proxy in Settings",
  custom: "Requests to it go through this proxy: http://, https:// or socks5://",
  saved: "Requests to it go through this saved proxy, kept in Settings",
};
// the named proxies of Settings › Network, chosen as "@id" wherever a proxy can be
function savedProxyList() { return prefs?.proxies || []; }
function savedProxyName(ref) {
  const p = savedProxyList().find((x) => x.id === String(ref || "").slice(1));
  return p ? p.name : t("A proxy that is gone");
}
// a Saved mode beside the others, once a proxy is saved (or one is chosen)
function withSavedMode(modes, saved) {
  return savedProxyList().length || saved ? [...modes, ["saved", t("Saved")]] : modes;
}
function firstSavedRef() {
  const p = savedProxyList()[0];
  return p ? "@" + p.id : "";
}
// savedProxyButton: the saved proxy chosen, a menu of the others
function savedProxyButton(ref, onPick) {
  const b = el("button", "text proxy-saved", ref ? savedProxyName(ref) : t("Choose a proxy"));
  b.type = "button";
  b.setAttribute("aria-haspopup", "menu");
  b.title = b.textContent;
  b.onclick = (e) => {
    e.stopPropagation();
    const opts = savedProxyList().map((x) => ({ v: "@" + x.id, name: x.name, literalName: true }));
    openProtoMenu(b, opts, ref || "", (v) => {
      ref = v;
      b.textContent = b.title = savedProxyName(v);
      onPick(v);
    }, "Choose a proxy");
  };
  return b;
}
function proxyPicker() {
  const box = el("div", "stack proxy-pick");
  const hint = el("div", "hint", t(PROXY_HINT[draft.proxyMode || ""]));
  const addr = input(draft.proxyURL || "", "http://127.0.0.1:7890");
  addr.className = "proxy-url";
  addr.classList.toggle("off", draft.proxyMode !== "custom");
  const login = proxyLoginRow(addr, (v) => { draft.proxyURL = v; });
  const saved = savedProxyButton(draft.proxyRef, (v) => { draft.proxyRef = v; });
  const place = (v) => {
    addr.classList.toggle("off", v !== "custom");
    addr.classList.toggle("gone", v === "saved");
    login.classList.toggle("off", v !== "custom");
    login.classList.toggle("gone", v === "saved");
    saved.hidden = v !== "saved";
  };
  const seg = segs(withSavedMode([["", t("Global proxy")], ["direct", t("Direct")], ["custom", t("Custom")]], draft.proxyMode === "saved"), draft.proxyMode || "", (v) => {
    draft.proxyMode = v;
    if (v === "saved" && !draft.proxyRef) {
      draft.proxyRef = firstSavedRef();
      saved.textContent = saved.title = savedProxyName(draft.proxyRef);
    }
    place(v);
    hint.textContent = t(PROXY_HINT[v]);
  });
  seg.classList.add("proxy-mode");
  place(draft.proxyMode || "");
  const row = el("div", "proxy-row");
  row.append(seg, addr, saved);
  box.append(row, login, hint);
  // its Test is in proxies.js (IcyLiqu1d on X)
  (!prefs || savedProxyList().length) && loadAsset("proxies.js").then(() => magpieCore.proxyPickTest(box, saved, hint), () => {});
  return box;
}

// concurrencyField: requests each key or account has out at once (Lemon:
// Codex risk control past five); "" takes the plugin's, as its placeholder
function concurrencyField(p) {
  const plugin = p?.pluginConcurrency || 0;
  const box = input(draft.concurrency ?? "", plugin ? t("{n}, as its plugin says", { n: plugin }) : t("No limit"), "number");
  box.classList.add("concurrency");
  // the queue past it (#892): past either, a request is turned away (429)
  const queue = input(draft.queueLimit ?? "", t("No bound"), "number");
  queue.classList.add("queue-limit");
  const wait = input(draft.queueWait ?? "", t("As long as it takes"), "number");
  wait.classList.add("queue-wait");
  // requests a minute (coeo91: OpenRouter's free models take 20)
  const rpm = input(draft.maxRPM ?? "", t("No limit"), "number");
  rpm.classList.add("rpm");
  // the rest wait in reserve (01huadalang: ZCode bans 3 per IP)
  const accounts = input(draft.maxAccounts ?? "", p?.pluginAccounts ? t("{n}, as its plugin says", { n: p.pluginAccounts }) : t("No limit"), "number");
  accounts.classList.add("max-accounts");
  for (const [b, max, k] of [[box, 1000, "concurrency"], [queue, 10000, "queueLimit"], [wait, 3600, "queueWait"], [rpm, 10000, "maxRPM"], [accounts, 1000, "maxAccounts"]]) {
    b.min = "0";
    b.max = String(max);
    b.step = "1";
    b.inputMode = "numeric";
    b.oninput = () => {
      draft[k] = b.value;
      if (k === "concurrency") document.querySelectorAll(".alane").forEach(laneText);
    };
  }
  return [
    ...field(t("Requests at once"), box, (plugin ? t("Over it, requests queue and go out in order; empty takes the plugin's {n}, 0 is no limit", { n: plugin }) : t("Over it, requests queue and go out in order; 0 or empty is no limit"))),
    ...field(t("Accounts at once"), accounts, t("How many of its accounts or keys take requests at once, the first in the list; the next takes over when one runs out or fails. 0 is no limit")),
    ...field(t("Requests per minute"), rpm, t("How many requests each key or account sends in any minute, retries included; one more waits for room, up to 2 minutes. 0 or empty is no limit")),
    ...field(t("Queue size"), queue, t("How many requests may wait for each key or account; one more is turned away at once. 0 or empty is no bound")),
    ...field(t("Queue wait"), wait, t("Seconds a request waits for a free slot before it is turned away. 0 or empty waits as long as it takes")),
  ];
}
// priceRateField: a relay's rate on the official price (#819), which
// Usage's costs are multiplied by; empty is the price as listed
function priceRateField() {
  const box = input(draft.priceRate ?? "", t("1, the official price"));
  box.classList.add("price-rate");
  box.inputMode = "decimal";
  box.oninput = () => { draft.priceRate = box.value; };
  return field(t("Price rate"), box, t("Costs are counted at the official price times this, as a relay bills, like 0.8 or 1.5; a price you set for a model stays as set"));
}
// countFreeField: provider.CountFree (jiabubu: a free daily quota)
function countFreeField() {
  const [l, c] = tick(t("Count its models as free"), !!draft.countFree);
  l.classList.add("count-free");
  c.onchange = () => { draft.countFree = c.checked; };
  return field(t("Free for me"), l, t("For a free quota, like a daily allowance: Free first uses its models before paid ones, and Cheapest first counts them as costing nothing. Prices and the costs Usage counts stay as listed."));
}
// billingWord: how a provider bills, as its badge says it
// (provider.BillingKind); "" when magpie can't tell
function billingWord(kind) {
  return { plan: t("Plan"), payg: t("Pay as you go") }[kind] || "";
}
// billingField sets the provider's billing override.
function billingField() {
  const seg = segs([["", t("Auto")], ["plan", t("Plan")], ["payg", t("Pay as you go")]], draft.billing || "", (v) => { draft.billing = v; });
  seg.classList.add("billing");
  return field(t("Billing"), seg);
}
// a provider's hours at its own rate (#2463), drawn by ratewindows.js
function rateWindowsField() {
  const box = el("div", "stack rate-windows"), d = draft;
  loadAsset("ratewindows.js").then(() => magpieCore.rateWindowsPaint(box, d), statusErr);
  return field(t("Rate windows"), box);
}
// pluginOptionsField: a plugin's declared switches (auth.options, #2038),
// confirmed first where it asks, kept as draft.pluginOptions[key]. Those
// that say placement "top" are drawn under the accounts, above Routing
// (#5269); the rest under the models. The note goes with the first drawn.
function pluginOptionsField(sub, top) {
  const all = sub?.plugin?.options || [];
  const opts = all.filter((o) => (o.placement === "top") === !!top);
  if (!opts.length) return [];
  const first = top || !all.some((o) => o.placement === "top");
  const now = (o) => (draft.pluginOptions && o.key in draft.pluginOptions ? draft.pluginOptions[o.key] : !!o.on);
  const set = (o, on) => {
    const own = { ...draft.pluginOptions };
    if (on === !!o.on) delete own[o.key]; else own[o.key] = on;
    if (Object.keys(own).length) draft.pluginOptions = own; else delete draft.pluginOptions;
  };
  const box = el("div", "stack plugin-options");
  for (const o of opts) {
    const row = el("div", "plugin-option");
    row.dataset.key = o.key;
    const text = el("div", "plugin-option-text");
    const label = optionWords(o, "label"), about = optionWords(o, "description"), ask = optionWords(o, "confirm");
    text.append(el("div", "n", label));
    if (about) text.append(el("div", "hint", about));
    const draw = () => {
      const seg = segs([["off", t("Off")], ["on", t("On")]], now(o) ? "on" : "off", async (v) => {
        if (v === "on" && !now(o) && ask && !(await confirmAction(t("Turn on {name}?", { name: label }), ask, t("Turn on")))) {
          seg.replaceWith(draw());
          return;
        }
        set(o, v === "on");
      });
      return seg;
    };
    row.append(text, draw());
    box.append(row);
  }
  box.classList.toggle("top", !!top);
  return field(t("Plugin options"), box, first ? t("{plugin} declares these and reads them as it works; nothing runs on its own when one changes.", { plugin: sub.plugin.name || sub.plugin.pid }) : "");
}
// a plugin option's words in the window's language (plugins#590)
function optionWords(o, which) {
  const m = o[which + "s"] || {};
  return m[locale] || m[locale.split("-")[0]] || o[which] || "";
}
// said under the models while a filtersModels switch is on, as saved
function pluginFilterNote(sub) {
  return (sub?.plugin?.options || []).filter((o) => o.filtersModels && o.on)
    .map((o) => t("Only some models are listed: the plugin option “{option}” is on.", { option: optionWords(o, "label") })).join(" ");
}
// savePluginOptions saves the draft's changed plugin options, by its own id.
async function savePluginOptions(sub) {
  const pid = sub?.plugin?.pid;
  if (!pid) return;
  for (const [key, on] of Object.entries(draft.pluginOptions || {})) {
    prefs = await writingPrefs(api("settings/plugin-option", { provider: pid, key, on }));
  }
}
// priceRateOfDraft: as saved, null for none, undefined if typed wrong
function priceRateOfDraft() {
  const v = String(draft.priceRate ?? "").trim();
  if (!v) return null;
  const n = decimalOf(v);
  if (!(n >= 0 && n <= 1000) || Math.abs(n * 1000 - Math.round(n * 1000)) > 1e-6) return undefined;
  return n;
}
// shown opens every fold x sits in (the editor's Advanced), so a field a
// Save names is there to see and type in; it gives x back
function shown(x) {
  for (let d = x?.closest("details"); d; d = d.parentElement?.closest("details")) d.open = true;
  return x;
}
// An editor's fold opens as an iOS disclosure: it and the dialog grow on one
// spring, rows in one by one; at once with Reduce motion or for a Save
// (shown). A click while it moves turns it back.
const foldMoves = new WeakMap();
document.addEventListener("click", (e) => {
  const sum = e.target.closest?.(".editor details.more > summary");
  const d = sum?.parentElement, inner = d?.querySelector(":scope > .inner");
  if (!inner) return;
  const was = foldMoves.get(d);
  const closing = was ? !was.closing : d.open;
  // told now, not at the toggle a task later: a redraw in between would
  // read it as it was
  d.onfold?.(!closing);
  if (calm()) return;
  e.preventDefault();
  const box = d.closest(".modal .dialog");
  // where it is now, partway included; a shut fold's content still
  // measures its whole height
  const from = was || closing ? inner.getBoundingClientRect().height : 0;
  const boxFrom = box?.getBoundingClientRect().height;
  const fade = was ? +getComputedStyle(inner).opacity : 1;
  for (const x of was?.anims || []) x.cancel();
  // and where it ends, measured as it will be
  inner.style.overflow = "";
  d.open = !closing;
  const to = closing ? 0 : inner.getBoundingClientRect().height;
  const boxTo = box?.getBoundingClientRect().height;
  d.open = true;
  d.classList.toggle("closing", closing);
  inner.style.overflow = "hidden";
  const shape = closing ? { duration: 280, easing: IOS_EASE } : { duration: 460, easing: SPRING };
  const pad = getComputedStyle(inner).paddingTop;
  const grow = inner.animate([
    { height: from + "px", paddingTop: from ? pad : "0px" },
    { height: to + "px", paddingTop: closing ? "0px" : pad },
  ], shape);
  const anims = [grow];
  if (box && Math.abs(boxTo - boxFrom) > 0.5) anims.push(box.animate([{ height: boxFrom + "px" }, { height: boxTo + "px" }], shape));
  if (closing) anims.push(inner.animate([{ opacity: fade }, { opacity: 0, offset: 0.55 }, { opacity: 0 }], { duration: shape.duration, easing: "ease-out" }));
  else {
    if (fade < 1) anims.push(inner.animate([{ opacity: fade }, { opacity: 1 }], { duration: 200, easing: "ease-out" }));
    // the rows come in from just above, one after another; those past
    // the first dozen together
    let i = 0;
    for (const row of inner.children) {
      if (row.style.display === "none" || row.hidden) continue;
      anims.push(row.animate([{ opacity: 0, transform: "translateY(-6px)" }, { opacity: 1, transform: "none" }],
        { duration: 300, delay: 30 + Math.min(i++, 12) * 14, easing: IOS_EASE, fill: "backwards" }));
    }
  }
  const move = { anims, closing };
  foldMoves.set(d, move);
  grow.finished.then(() => {
    if (foldMoves.get(d) !== move) return;
    foldMoves.delete(d);
    inner.style.overflow = "";
    d.classList.remove("closing");
    if (closing) d.open = false;
  }, () => {});
}, true); // before the editor, which keeps its clicks to itself
// groupAdvanced: the editor's Advanced rows under small headings
// (advgroups.js, fetched as Providers first draws, so an editor opens with
// them in place)
const advMod = () => (advMod.p ||= loadAsset("advgroups.js").catch(() => {}).finally(() => advMod.done = true));
const groupAdvanced = (b) => magpieCore.advGroups?.(b);
// advancedSet says whether a setting under the editor's Advanced is set,
// which opens it: none hides behind a fold
function advancedSet(d, p) {
  return (d.headers || []).some(([k]) => (k || "").trim()) || !!(d.extraBody || "").trim() || !!(d.replyHeaders || d.passHeaders || "").trim() ||
    !!d.proxyMode || Object.values(d.accountProxies || {}).some((x) => x?.mode) || Object.values(d.keyPriceRates || {}).some((v) => String(v).trim()) ||
    [d.concurrency, d.maxAccounts, d.queueLimit, d.queueWait, d.maxRPM, d.priceRate, d.topUpRate ?? p?.topUpRate, d.contexts, d.outputs, d.compacts].some((v) => String(v ?? "").trim()) ||
    !!d.rateWindows?.length ||
    !!(d.searches || d.authHeader || d.passUserAgent === false || d.unredacted || d.countFree || d.billing || d.nativeCompaction || d.balanceToken || d.limitRestOff || d.noBalanceProbe || d.http1 || d.socket || d.imageFilesOff || d.passErrors || d.clientCert || d.serverCA || d.serverPin || d.resolve) ||
    !!d.fallback?.length || !!(p?.balanceToken?.set || p?.connectAgents || p?.maxImages);
}
function priceRateError(ed) {
  shown(ed.querySelector("input.price-rate"))?.focus(NO_SCROLL);
  return editorError(t("Price rate: a number from 0 to 1000, at most three decimals"), "warn");
}
function concurrencyDraft(p) {
  return { concurrency: p?.maxConcurrency == null ? "" : String(p.maxConcurrency), priceRate: p?.priceRate ? String(p.priceRate) : "",
    queueLimit: p?.queueLimit ? String(p.queueLimit) : "", queueWait: p?.queueWait ? String(p.queueWait) : "",
    maxRPM: p?.maxRPM ? String(p.maxRPM) : "", maxAccounts: p?.maxAccounts == null ? "" : String(p.maxAccounts),
    keyPriceRates: { ...p?.keyPriceRates } };
}
// queueOfDraft: { queueLimit, queueWait, maxRPM } as saved, 0 for none, or { bad }
function queueOfDraft() {
  const out = {};
  for (const [k, max] of [["queueLimit", 10000], ["queueWait", 3600], ["maxRPM", 10000]]) {
    const v = String(draft[k] ?? "").trim();
    if (!v) { out[k] = 0; continue; }
    if (!/^\d+$/.test(v) || +v > max) return { bad: k };
    out[k] = +v;
  }
  return out;
}
function queueError(ed, bad) {
  if (bad === "maxRPM") {
    shown(ed.querySelector("input.rpm"))?.focus(NO_SCROLL);
    return editorError(t("Requests per minute: a whole number from 0 to 10000"), "warn");
  }
  shown(ed.querySelector(bad === "queueLimit" ? "input.queue-limit" : "input.queue-wait"))?.focus(NO_SCROLL);
  return editorError(bad === "queueLimit" ? t("Queue size: a whole number from 0 to 10000") : t("Queue wait: a whole number of seconds from 0 to 3600"), "warn");
}
// concurrencyOfDraft: draft[k] as saved, null for none, undefined if typed wrong
function concurrencyOfDraft(k = "concurrency") {
  const v = String(draft[k] ?? "").trim();
  if (!v) return null;
  if (!/^\d+$/.test(v) || +v > 1000) return undefined;
  return +v;
}
function concurrencyError(ed, c = "concurrency", m = t("Requests at once: a whole number from 0 to 1000")) {
  shown(ed.querySelector("input." + c))?.focus(NO_SCROLL);
  return editorError(m, "warn");
}
const accountsError = (ed) => concurrencyError(ed, "max-accounts", t("Accounts at once: a whole number from 0 to 1000"));
function proxyDraft(p) {
  const v = (p?.proxy || "").trim();
  // each account's own (accountProxies), by its name in lower case
  const accountProxies = {};
  for (const [u, x] of Object.entries(p?.accountProxies || {})) {
    accountProxies[u] = x === "direct" ? { mode: "direct", url: "" } : x.startsWith("@") ? { mode: "saved", url: "", ref: x } : { mode: "custom", url: x };
  }
  const ref = v.startsWith("@");
  return { proxyMode: !v ? "" : v === "direct" ? "direct" : ref ? "saved" : "custom", proxyURL: v && v !== "direct" && !ref ? v : "", proxyRef: ref ? v : "", accountProxies };
}
// asTyped: the editor's form as it stands, for Refresh and the Tests to
// ask with before a Save — a key just pasted over the saved one is the one
// tried, and nothing is saved by it. Outside the editor, nothing.
function asTyped() {
  if (!draft) return {};
  // many keys pasted (361 on Discord) are asked about by the first
  const keys = splitKeys(draft.key || "");
  const body = { typed: true, key: keys.length > 1 ? keys[0] : (draft.key || "").trim(), chat: (draft.chat || "").trim(), responses: (draft.responses || "").trim(), anthropic: (draft.anthropic || "").trim(), gemini: (draft.gemini || "").trim(), modelsURL: (draft.modelsURL || "").trim() };
  Object.assign(body, movedURLs(draft));
  // a System One base is asked at POST …/systemone, not on the three APIs
  // and one given beside a conversation URL, under More endpoints
  if (draft.api === "decide" || !draft.preset && (draft.decide || "").trim()) body.decide = (draft.decide || "").trim();
  if (draft.headers) body.headers = headersOf(draft.headers);
  // the extra body typed, when it reads; one that doesn't is the saved one's
  const xb = extraBodyOf(draft.extraBody);
  if (xb.value) body.extraBody = xb.value;
  const proxy = draft.proxyMode === undefined ? null : proxyOfDraft();
  if (proxy !== null) body.proxy = proxy;
  // asked unchecked as it would be saved; magpie takes it only for a
  // provider of the user's own
  body.insecureTLS = !!draft.insecureTLS;
  body.http1 = !!draft.http1;
  // a client certificate typed (#5596) and connect addresses are tried as they would be saved
  magpieCore.tlsTyped?.(draft, body);
  return body;
}
const CERT_FIELDS = ["clientCert", "clientKey", "serverCA", "serverPin"];

// proxyOfDraft is the draft's proxy as it is saved, or null when Custom
// has no address yet.
function proxyOfDraft() {
  if (draft.proxyMode === "direct") return "direct";
  if (draft.proxyMode === "saved") return draft.proxyRef || null;
  if (draft.proxyMode !== "custom") return "";
  return (draft.proxyURL || "").trim() || null;
}

// accountProxyPicker: one proxy per account of a subscription holding
// several (gakki: one Codex account through one proxy, another through
// another) — the provider's own (the row above), none, or its own address.
const ACCOUNT_PROXY_HINT = "Each account can go through a proxy of its own; Provider's proxy is the one above";
function accountProxyPicker(a, p) {
  const ls = [...(a?.logins || [])];
  ls.sort((x, y) => (y.active ? 1 : 0) - (x.active ? 1 : 0));
  return proxyLines(ls.map((l) => ({ k: l.user.toLowerCase(), name: accountShownOf(p, l.user), user: l.user })), ACCOUNT_PROXY_HINT);
}
// keyProxyPicker is accountProxyPicker for a provider's keys (Beyfish_Wang
// on X: 不同 key 走不同的代理), each by its fingerprint, named as the
// Accounts list names it. null for a provider with one key.
const KEY_PROXY_HINT = "Each key can go through a proxy of its own; Provider's proxy is the one above";
function keyProxyPicker(p) {
  return proxyLines((p?.keyList || []).map((k) => ({ k: k.id, name: k.name || k.masked, key: k.id, info: k })), KEY_PROXY_HINT, true);
}
// proxyLines: a line for each account or key, keys folded as keyFold
// does (@NetRozee on X); a key not drawn keeps its proxy.
// A key's own price rate draws its lines here too (keyrates.js):
// lineOf draws one, own says it has a value of its own, cls is the box's.
function proxyLines(items, hint, foldKeys, { lineOf = proxyLine, own = (it) => !!draft.accountProxies[it.k]?.mode, cls = "acct-proxies" } = {}) {
  if (items.length < 2) return null;
  draft.accountProxies = draft.accountProxies || {};
  const box = el("div", cls);
  const tail = el("div", "hint", t(hint));
  if (!foldKeys || items.length <= KEYS_FOLD) {
    for (const it of items) box.append(lineOf(it));
    box.append(tail);
    return box;
  }
  let q = null; // the filter's text while the whole list is open
  let tools = null;
  const draw = () => {
    for (const n of [...box.childNodes]) if (n !== tools && n !== tail) n.remove();
    const add = (n) => box.insertBefore(n, tail);
    if (q === null) {
      for (const it of items.filter((it, i) => i < KEYS_FIRST || own(it)).slice(0, KEYS_PAGE)) add(lineOf(it));
      const more = el("button", "text acct-proxy-more", t("All {n} keys", { n: items.length }));
      more.type = "button";
      more.onclick = () => { q = ""; openTools(); draw(); tools.querySelector("input").focus(NO_SCROLL); };
      add(more);
      return;
    }
    const matched = items.filter((it) => keyMatches(it.info, q));
    for (const it of matched.slice(0, KEYS_PAGE)) add(lineOf(it));
    if (!matched.length) add(el("div", "hint acct-proxy-none", t("No key matches")));
    else if (matched.length > KEYS_PAGE) add(el("div", "hint acct-proxy-rest", t("{n} more — type to narrow them down", { n: matched.length - KEYS_PAGE })));
  };
  const close = () => { q = null; tools?.remove(); tools = null; draw(); };
  const openTools = () => {
    tools = el("div", "acct-proxy-tools");
    const f = input("", t("Filter {n} keys — name, key, off, resting…", { n: items.length }));
    f.className = "acct-proxy-filter";
    f.setAttribute("aria-label", f.placeholder);
    // only the lines are drawn again: the filter stays in the page, so an
    // IME's text never lands twice (#1055)
    f.oninput = () => { q = f.value; draw(); };
    f.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Escape") { if (f.value) { f.value = ""; f.oninput(); } else close(); } };
    const fewer = el("button", "text", t("Show fewer"));
    fewer.type = "button";
    fewer.onclick = close;
    tools.append(f, fewer);
    box.prepend(tools);
  };
  box.append(tail);
  draw();
  return box;
}
// proxyLine: one account's or key's line of proxyLines
function proxyLine(it) {
  const k = it.k;
  const cur = draft.accountProxies[k] || { mode: "", url: "" };
  const line = el("div", "acct-proxy");
  if (it.user) line.dataset.user = it.user;
  if (it.key) line.dataset.key = it.key;
  const who = el("span", "who", it.name);
  who.title = it.name;
  const addr = input(cur.url || "", "http://127.0.0.1:7890");
  addr.className = "proxy-url";
  addr.classList.toggle("off", cur.mode !== "custom");
  const login = proxyLoginRow(addr, (v) => { draft.accountProxies[k] = { ...(draft.accountProxies[k] || { mode: "custom" }), url: v }; });
  const saved = savedProxyButton(cur.ref, (v) => { draft.accountProxies[k] = { ...(draft.accountProxies[k] || {}), ref: v }; });
  const place = (v) => {
    addr.classList.toggle("off", v !== "custom");
    addr.classList.toggle("gone", v === "saved");
    login.classList.toggle("off", v !== "custom");
    login.classList.toggle("gone", v === "saved");
    saved.hidden = v !== "saved";
  };
  const seg = segs(withSavedMode([["", t("Provider's proxy")], ["direct", t("Direct")], ["custom", t("Custom")]], cur.mode === "saved"), cur.mode || "", (v) => {
    const now = { ...(draft.accountProxies[k] || {}), mode: v };
    if (v === "saved" && !now.ref) {
      now.ref = firstSavedRef();
      saved.textContent = saved.title = savedProxyName(now.ref);
    }
    draft.accountProxies[k] = now;
    place(v);
  });
  seg.classList.add("proxy-mode");
  place(cur.mode || "");
  const row = el("div", "proxy-row");
  row.append(seg, addr, saved);
  line.append(who, row, login);
  return line;
}
// accountProxiesOfDraft is each account's own proxy as it is saved — the
// accounts that follow the provider's left out — or { missing: user } when
// one's Custom has no address yet.
function accountProxiesOfDraft() {
  const out = {};
  for (const [u, x] of Object.entries(draft.accountProxies || {})) {
    if (x.mode === "direct") out[u] = "direct";
    else if (x.mode === "saved" && x.ref) out[u] = x.ref;
    else if (x.mode === "custom") {
      const v = (x.url || "").trim();
      if (!v) return { missing: u };
      out[u] = v;
    }
  }
  return { map: out };
}

// a key's own price rate (@tnt12231 on X), in keyrates.js, and any other
// part keyrates.js draws for a provider with two or more keys (f)
// (on: two keys or more, unless said); a relay's top-up rate
// (@YIXIE233 on X) is drawn there too
function keyRateField(p, f = "keyPriceRateField", on = p?.keyList?.length > 1) {
  if (!on) return [];
  const at = el("span"), editorDraft = draft;
  loadAsset("keyrates.js").then(() => {
    if (at.isConnected && draft === editorDraft) at.replaceWith(...magpieCore[f](p));
  }, () => {});
  return [at];
}

// headers as ordered [name, value, json?] rows that survive a redraw; headersOf folds them back
function headerRows(obj) {
  return Object.entries(obj || {}).map(([k, v]) => [k, v, false]);
}
function headersOf(rows) {
  const out = {};
  const own = !!newAPIUserOf(rows, false);
  for (const [k, v] of rows || []) {
    let name = (k || "").trim();
    let val = (v || "").trim();
    // a user id typed as a name (zxc56823): userIDHeader in provider.go
    if (/^\d+$/.test(name) && !val) {
      if (own) continue;
      [name, val] = ["New-Api-User", name];
    }
    if (!name || !val) continue;
    for (const had of Object.keys(out)) if (had.toLowerCase() === name.toLowerCase()) delete out[had];
    // minify only a JSON blob; a plain value like "2.0" must stay verbatim
    out[name] = looksJSON(val) ? minifyJSON(val) : val;
  }
  return out;
}
// minifyJSON collapses a value to one line when it is valid JSON, so a
// pretty-printed blob in the editor never reaches the wire with newlines.
function minifyJSON(s) {
  try { return JSON.stringify(JSON.parse(s)); } catch { return s; }
}
function prettyJSON(s) {
  try { return JSON.stringify(JSON.parse(s), null, 2); } catch { return s; }
}
function looksJSON(s) {
  s = (s || "").trim();
  return s.startsWith("{") || s.startsWith("[");
}
// hints are the optional headers a preset's vendor documents: each one not
// in the list yet is offered as a button that adds its row, value left empty.
function headerEditor(hints = []) {
  const box = el("div", "headers");
  const render = box.render = () => {
    box.replaceChildren();
    draft.headers.forEach((row, i) => {
      const line = el("div", "pair");
      const name = input(row[0], t("Header-Name"));
      name.oninput = () => { row[0] = name.value; };

      // the value: a one-line box, or (when the row is expanded) a full-width
      // textarea that pretty-prints JSON for editing. The toggle is always
      // offered — a value only becomes JSON after you paste it in.
      let valCtl;
      if (row[2]) {
        valCtl = el("textarea", "json");
        valCtl.value = prettyJSON(row[1]);
        valCtl.spellcheck = false;
        valCtl.wrap = "off"; // each JSON line stays on one line; scroll instead
        valCtl.rows = Math.min(16, Math.max(4, valCtl.value.split("\n").length));
        valCtl.placeholder = t("value");
        valCtl.oninput = () => {
          row[1] = valCtl.value;
          valCtl.classList.toggle("bad", looksJSON(valCtl.value) && !parses(valCtl.value));
        };
        valCtl.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Escape") cancelEdit(); };
      } else {
        valCtl = input(row[1], t("value"));
        valCtl.oninput = () => { row[1] = valCtl.value; };
      }

      const side = el("div", "side");
      const j = el("button", "text" + (row[2] ? " on" : ""), "{ }");
      j.title = row[2] ? t("Collapse to one line") : t("Edit as JSON");
      j.onclick = () => { row[2] = !row[2]; if (!row[2]) row[1] = minifyJSON(row[1]); render(); };
      side.append(j);
      const del = el("button", "text danger", "×");
      del.title = t("Remove header");
      del.onclick = () => { draft.headers.splice(i, 1); render(); };
      side.append(del);

      if (row[2]) {
        line.classList.add("col");
        const top = el("div", "hhead");
        top.append(name, side);
        line.append(top, valCtl);
      } else {
        line.append(name, valCtl, side);
      }
      box.append(line);
    });
    const adds = el("div", "hadds");
    const add = el("button", "text", t("+ Add header"));
    add.onclick = () => { draft.headers.push(["", "", false]); render(); };
    adds.append(add);
    const pre = el("button", "text hpresets", t("Presets"));
    pre.onclick = () => { if (pre.classList.contains("open")) return closeProtoMenu(); loadAsset("headerpresets.js").then(() => magpieCore.headerPresetsOpen(pre, draft.headers, render), statusErr); };
    adds.append(pre);
    for (const h of hints) {
      if (draft.headers.some((r) => (r[0] || "").trim().toLowerCase() === h.toLowerCase())) continue;
      const b = el("button", "text", "+ " + h);
      b.title = t("Add the {h} header; its value is yours to fill in", { h });
      b.onclick = () => { draft.headers.push([h, "", false]); render(); [...box.querySelectorAll(".pair")].pop()?.querySelectorAll("input, textarea")[1]?.focus(); };
      adds.append(b);
    }
    box.append(adds);
  };
  render();
  return box;
}
function parses(s) { try { JSON.parse(s); return true; } catch { return false; } }

// a new-api user id: New-Api-User's value, or a name of digits with no value
const nauRow = (r) => (r[0] || "").trim().toLowerCase() === "new-api-user";
const digitRow = (r) => /^\d+$/.test((r[0] || "").trim()) && !(r[1] || "").trim();
function newAPIUserOf(rows, typed = true) {
  const r = (rows || []).find((r) => nauRow(r) && (r[1] || "").trim()) || (typed && (rows || []).find(digitRow));
  return r ? (r[1] || r[0]).trim() : "";
}
function setNewAPIUser(rows, id) {
  for (let i = rows.length; i--;) if (digitRow(rows[i])) rows.splice(i, 1);
  let row = rows.find(nauRow);
  if (!row && !id) return;
  if (!row) row = rows.find((r) => !(r[0] || "").trim() && !(r[1] || "").trim()) || (rows.push(["", "", false]), rows.at(-1));
  row[0] = row[0] || "New-Api-User";
  row[1] = id;
}

// extra body fields (#1604): provider.ExtraBodyReserved's are refused
const EXTRA_BODY_RESERVED = ["model", "stream", "messages", "input", "contents", "system", "systemInstruction", "system_instruction", "instructions", "tools"];
function extraBodyText(obj) {
  return obj && Object.keys(obj).length ? JSON.stringify(obj, null, 2) : "";
}
// headers never passed on: ReplyHeaderPassable's (#4145), RequestHeaderPassable's
const REPLY_NEVER = ["alt-svc", "api-key", "authentication-info", "authorization", "cache-control", "clear-site-data", "connection", "content-security-policy", "cookie", "date", "host", "keep-alive", "link", "location", "origin", "refresh", "retry-after", "server", "set-cookie", "set-cookie2", "strict-transport-security", "te", "trailer", "transfer-encoding", "upgrade", "vary", "www-authenticate", "x-accel-buffering", "x-api-key"];
const REPLY_NEVER_PREFIX = ["content-", "proxy-", "access-control-", "sec-", "x-magpie-"];
const REQUEST_NEVER = ["accept", "accept-encoding", "api-key", "authentication-info", "authorization", "connection", "cookie", "expect", "host", "keep-alive", "origin", "set-cookie", "set-cookie2", "te", "trailer", "transfer-encoding", "upgrade", "www-authenticate", "x-api-key", "x-goog-api-key"];
const REQUEST_NEVER_PREFIX = ["content-", "proxy-", "sec-", "x-magpie-"];
// replyHeadersOf is the list a save sends, or why it can't
function replyHeadersOf(text, req) {
  const value = (text || "").split(",").map((x) => x.trim()).filter(Boolean);
  for (const n of value) {
    if (!/^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/.test(n)) return { value, error: t("\"{h}\" isn't a header name", { h: n }) };
    const k = n.toLowerCase();
    if ((req ? REQUEST_NEVER : REPLY_NEVER).includes(k) || (req ? REQUEST_NEVER_PREFIX : REPLY_NEVER_PREFIX).some((x) => k.startsWith(x))) return { value, error: req ? t("{h} is never passed on: it carries a key, or magpie or the connection writes it", { h: n }) : t("{h} is never passed on: magpie writes it, or it would act on magpie's own address", { h: n }) };
  }
  return { value };
}
// extraBodyOf is the object a save sends ({} for none), or why it can't be
function extraBodyOf(text) {
  const s = (text || "").trim();
  if (!s) return { value: {} };
  let v;
  try { v = JSON.parse(s); } catch { return { error: t("not valid JSON") }; }
  if (!v || typeof v !== "object" || Array.isArray(v)) return { error: t("write a JSON object, like {\"prompt_cache_key\": \"${sessionId}\"}") };
  const seen = new Set();
  for (const k of Object.keys(v)) {
    const name = k.trim().replace(/^!/, "").trim();
    if (!name) return { error: t("a field needs a name") };
    if (EXTRA_BODY_RESERVED.includes(name)) return { error: t("magpie sets {k} itself, so it can't be added", { k: name }) };
    if (seen.has(name)) return { error: t("{k} is named twice", { k: name }) };
    seen.add(name);
  }
  return { value: v };
}
function extraBodyEditor() {
  const box = el("div", "extra-body");
  const ta = el("textarea", "json");
  ta.value = draft.extraBody || "";
  ta.spellcheck = false;
  ta.wrap = "off";
  ta.rows = Math.min(12, Math.max(3, ta.value.split("\n").length));
  ta.placeholder = "{\n  \"prompt_cache_key\": \"${sessionId}\"\n}";
  const why = el("div", "why");
  why.setAttribute("aria-live", "polite");
  const check = () => {
    const err = (draft.extraBody || "").trim() ? extraBodyOf(draft.extraBody).error || "" : "";
    ta.classList.toggle("bad", !!err);
    ta.setAttribute("aria-invalid", err ? "true" : "false");
    why.textContent = err;
  };
  ta.oninput = () => { draft.extraBody = ta.value; check(); };
  ta.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Escape") cancelEdit(); };
  check();
  box.append(ta, why);
  return box;
}

// iconPicker: a custom provider's icon — one of the built-in ones, or a
// picture of the user's own, which magpie keeps in ~/.config/magpie/icons.
// A routing group's icon: its providers' icons stacked, the first on top,
// so which providers a group routes over shows at a glance.
function stackIcon(icons) {
  if (!icons || icons.length < 2) return icon(icons?.[0] || "generic");
  const e = el("span", "ic-stack");
  for (const n of icons.slice(0, 3)) {
    const d = el("span", "disc");
    d.append(icon(n || "generic"));
    e.append(d);
  }
  if (icons.length > 3) e.append(el("span", "disc more", "+" + (icons.length - 3)));
  return e;
}

function optionIcon(o) {
  if (o.effortOf) return effortIcon(o.effortOf);
  if (o.svg) { const e = el("span", "ic"); e.append(svg(o.svg, 16, 1.4)); return e; }
  return o.icons?.length ? stackIcon(o.icons) : icon(o.icon);
}

// The picker's own section for routing groups (agent.RoutingGroups), and
// its mark on the rail: one model fanning out to several providers.
const ROUTING_GROUPS = "Routing groups";
const dot = (x, y) => `M${x - 1.4} ${y}a1.4 1.4 0 1 0 2.8 0a1.4 1.4 0 1 0 -2.8 0`;
const FAN = [dot(2.9, 8), dot(13.1, 3.4), dot(13.1, 8), dot(13.1, 12.6),
  "M4.3 8h7.4", "M4.3 8c2.6 0 3.2-4.6 5.8-4.6h1.6", "M4.3 8c2.6 0 3.2 4.6 5.8 4.6h1.6"].join(" ");

// Icons no preset uses, there to be picked for a provider of one's own
// (Tom on X: Built-in icons 太少了): vendors' and platforms' marks from
// lobehub/icons, as the presets' are.
const MORE_ICONS = [
  "ai21", "ai360-color", "alibaba-color", "alibabacloud-color", "anyscale-color", "aws",
  "azureai-color", "baichuan-color", "baidu-color", "bailian-color", "baseten", "burncloud-color",
  "bytedance-color", "cerebras", "chatglm-color", "chutes", "codebuddy-color", "cohere-color",
  "cometapi-color", "copilot-color", "coze", "deepinfra-color", "deepmind-color", "doubao-color",
  "featherless-color", "friendli", "gemma-color", "giteeai", "github", "glama", "gmicloud",
  "google-color", "grok", "huawei-color", "huggingface-color", "hunyuan-color", "hyperbolic-color",
  "iflytekcloud-color", "inference", "infinigence-color", "internlm-color", "jina", "kilocode",
  "kling-color", "lambda", "leptonai-color", "liquid", "llmapi", "longcat", "metaai-color",
  "microsoft-color", "monica-color", "morph-color", "nebius", "newapi-color", "nousresearch",
  "nova-color", "novita-color", "openwebui", "parasail", "perplexity-color", "phala-color", "poe",
  "ppio-color", "qiniu-color", "reka", "replicate", "roocode", "sambanova-color",
  "sensenova-color", "snowflake-color", "sophnet-color", "spark-color", "straico-color",
  "submodel-color", "targon-color", "tencent-color", "tiangong-color", "upstage-color",
  "venice-color", "vertexai-color", "vllm-color", "voyage-color", "wenxin-color", "windsurf",
  "workersai-color", "xiaomimimo", "xinference-color", "yi", "yuanbao-color", "zenmux", "zeroone"
];

function iconPicker(ed) {
  const box = el("div", "icon-pick");
  const draw = () => {
    box.replaceChildren();
    const now = el("span", "icon-now");
    now.append(icon(draft.icon || "generic"));
    box.append(now);
    const file = el("input");
    file.type = "file";
    file.accept = "image/png,image/jpeg,image/gif,image/webp,image/x-icon,image/svg+xml,.ico,.svg";
    file.hidden = true;
    file.onchange = async () => {
      const f = file.files[0];
      if (!f) return;
      try {
        // as base64 in JSON: the app's web view drops a File sent as the body
        const bytes = new Uint8Array(await f.arrayBuffer());
        let bin = "";
        for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
        const data = await api("icons", { data: btoa(bin) });
        draft.icon = data.icon;
        draft.iconFrom = typed = "";
        asking = false;
        editorError("");
        draw();
        syncHead();
      } catch (e) {
        editorError(e.message);
      }
    };
    const choose = el("button", "text", t("Choose a picture…"));
    choose.onclick = () => file.click();
    // the site's icon, a picture's address or the name's letters (usrname1833)
    const base = () => draft[apiField[draft.api]] || draft.chat || draft.responses || draft.anthropic || "";
    const site = el("button", "text", t("Get icon"));
    menuOf(site);
    site.append(svg(CHEV, 11, 1.7));
    // true when the picture is the icon now (hoobnn)
    const get = async (path, body) => {
      site.disabled = true;
      site.textContent = t("Looking…");
      let note = "", kind = "warn", ok = false;
      try {
        const data = await api(path, { name: draft.name || "", ...body });
        draft.icon = data.icon;
        // a typed address only, not the base URL (Refeccd)
        const u = path === "icons/url" && body.url;
        draft.iconFrom = u && !data.failed ? u : "";
        if (data.failed) note = t("That picture couldn't be used, so the icon is the name's letters: {why}", { why: data.failed });
        if (!(asking = !!u)) typed = "";
        ok = !data.failed;
      } catch (e) {
        note = e.message;
        kind = "err";
      }
      draw();
      syncHead();
      editorError(note, kind);
      return ok;
    };
    // an address typed is fetched by Enter, Use, leaving the box or Save,
    // not Enter alone (hoobnn)
    const fetchTyped = ed.iconFlush = () => {
      const v = (typed = (box.querySelector(".icon-url")?.value ?? typed).trim());
      return pending || (!asking || !v || v === draft.iconFrom ? null : (pending = get("icons/url", { url: v, base: base() }).finally(() => pending = null)));
    };
    site.onclick = (e) => {
      e.stopPropagation();
      openProtoMenu(site, [
        { v: "site", name: "Automatic", note: "The site's own icon, looked for from the base URL" },
        { v: "url", name: "Image URL…", note: "A PNG, JPEG, GIF, WebP, ICO or SVG at a public https address" },
        { v: "letter", name: "Letter icon", note: "The name's first letters on a coloured tile" },
      ], "", (v) => {
        if (v === "url") { asking = true; draw(); return box.querySelector(".icon-url").focus({ preventScroll: true }); }
        v === "site" ? get("icons/favicon", { url: base() }) : get("icons/url", { base: base() });
      }, "Icon");
    };
    const builtin = el("button", "text", t("Built-in icons"));
    builtin.onclick = () => { open = !open; draw(); };
    box.append(file, choose, site, builtin);
    if (draft.icon && draft.icon !== "generic") {
      const reset = el("button", "text", t("Default"));
      reset.onclick = () => { draft.icon = ""; draft.iconFrom = ""; typed = ""; asking = false; draw(); syncHead(); };
      box.append(reset);
    }
    if (asking) {
      const u = input(typed, "https://example.com/icon.png", "url");
      u.className = "icon-url";
      u.setAttribute("aria-label", t("Image URL"));
      u.onkeydown = (e) => {
        e.stopPropagation();
        if (e.key === "Escape") { typed = draft.iconFrom || ""; asking = false; draw(); box.querySelector("[aria-haspopup]").focus({ preventScroll: true }); }
        else if (e.key === "Enter") fetchTyped();
      };
      u.oninput = () => typed = u.value;
      const use = el("button", "text", t("Use"));
      u.onchange = use.onclick = fetchTyped;
      box.append(u, use);
    }
    if (open) {
      const grid = el("div", "icon-grid");
      const names = [...new Set([...(providers.presets || []).map((p) => p.icon), ...MORE_ICONS].filter((n) => n && n !== "generic"))]
        .sort((a, b) => a.replace(/-color$/, "").localeCompare(b.replace(/-color$/, "")));
      // well over a hundred of them: a vendor is found by its name
      const find = input(seek, t("Find an icon…"));
      find.onkeydown = (e) => e.stopPropagation();
      find.oninput = () => {
        seek = find.value;
        const f = seek.trim().toLowerCase();
        for (const b of grid.querySelectorAll("button")) b.hidden = !!f && !b.title.includes(f);
      };
      for (const n of names) {
        const b = el("button", n === draft.icon ? "on" : "");
        b.title = n.replace(/-color$/, "");
        b.append(icon(n));
        b.onclick = () => { draft.icon = n; draft.iconFrom = typed = ""; asking = open = false; draw(); syncHead(); };
        grid.append(b);
      }
      box.append(find, grid);
      find.oninput();
    }
  };
  let open = false, seek = "", asking = !!draft.iconFrom, typed = draft.iconFrom || "", pending = null;
  // the dialog's title shows the icon too
  const syncHead = () => {
    const old = ed.querySelector(".ehead .ic");
    if (old) old.replaceWith(icon(draft.icon || "generic"));
  };
  draw();
  return box;
}


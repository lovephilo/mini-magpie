// Application shell orchestration: initial load/refresh loop, update badge, view routing, scroll guard, sidebar, and header/footer controls.

// again: the window came back (focused, or shown again), which only reads
// what is on the page anew. It must not put a page's skeleton up over what
// it shows: under focus-follows-mouse (Hyprland; Zhenzhen on Discord) the
// pointer crossing into the window blanked the Usage chart each time.
async function load(again) {
  again = again === true;
  if (!load.done) renderAgentsLoading();
  // the gateway page too waits for the state first: its skeleton, not a
  // blank page, until then (#123)
  if (view === "providers" && !providers) renderProvidersLoading();
  if (providersPage(view) && !providers) magpie.call(view, "loading");
  try {
    const since = prefsWrites, hid = hiddenIds().join(), visibilitySince = agentsVisibilityRevision;
    const asked = api("state");
    // the panel's allowances asked beside the state, not after it (#3134)
    const early = mode === "panel" && !load.done;
    if (early) panelQuotasNow(again);
    // the first load draws the state kept from the last read while the
    // fresh one (seconds, #1519) is read; an agent leaves only once that says so
    let relang = false, shown = null;
    if (!load.done) {
      const last = await Promise.race([api("state?last=1").catch(() => null), asked.then(() => null, () => null)]);
      if (last?.last && !load.done) {
        state = shown = last;
        relang = applyPrefs(state.settings, state.fx);
        tintPanel();
        tintTitleBar();
        renderAgents();
        if (mode === "panel") renderPanelQuota(true);
      }
    }
    let next = await asked;
    // a change made on the rows drawn from it answered with a state read
    // after this one was asked for: that one stands
    if (shown && state !== shown) next = state;
    // a setting changed while this was on its way (it can take seconds):
    // what came back is from before it, and would put the old theme back
    if (!prefsSettled(since) && load.done) next.settings = state.settings;
    if (visibilitySince !== agentsVisibilityRevision) {
      const { agentOrder, agentsHidden, agentsShown } = state.settings;
      next.settings = { ...next.settings, agentOrder, agentsHidden, agentsShown };
    }
    state = next;
    load.done = true;
    // the library may have drawn itself before the saved language was known
    if (applyPrefs(state.settings, state.fx) || relang) {
      again = false; // the Usage page too is drawn again, in the new language
      if (view === "plugins") magpieCore.loadPlugins?.();
      magpie.call(view, "relang"); // a plugin's page
    }
    // a Library drawn before the state came counted the hidden agents too
    else if (view === "library" && hiddenIds().join() !== hid) magpie.call("library", "redraw");
    tintPanel();
    tintTitleBar();
    renderAgents();
    readLoads(true);
    redrawSuffix();
    redrawNoNames();
    // Update all's outcome stays until the agents are read again
    if (cliAll && cliAll.done >= cliAll.n) cliAll = null;
    paintUpdateAll(true);
    loadCLIs(); // after the rows, never holding them up
    loadInstalls();
    // the Providers page made ready behind the one shown (#1519)
    if (mode !== "panel" && !(view === "providers" || providersPage(view))) prefetchProviders();
    if (mode === "panel") { renderPanelQuota(true); if (!early) panelQuotasNow(again); panelAccounts(); }
    // an open provider editor is someone typing: coming back to the window
    // must not rebuild it under them
    if ((view === "providers" || providersPage(view)) && !(editing || adding)) await loadProviders();
    // the window back on the Usage page reads the tab shown as its own timer
    // does: drawn again only on a change, with no skeleton between; on the
    // Overview, where the allowances are, that is opening them (#1588)
    if (view === "usage") await magpie.call("usage", "refresh", again);
    // the Masking page names agents and providers from what came back
    if (view === "masking") await magpie.call("masking", "refresh", again);
    // so is an open sync form (WebDAV, export, import): its passwords are
    // never sent back, so a rebuild would empty it
    if (view === "settings" && !syncOpen) await loadSettings();
  } catch (e) {
    statusErr(e);
  }
  renderUpdateBadge();
  cliBehindOnce();
  if (state?.configBlocked && !configBlockedAsked && $("#modal").hidden) configBlockedAsk(state.configBlocked);
  whatsNewOnce();
  recoveredOnce();
}

// recoveredOnce tells, once each, of a file of magpie's own a crash left
// unreadable (all zero, #1505) that was read back from its last good copy:
// the accounts in it are as they were then, a later change may be missing.
const recoveredShown = new Set();
function recoveredOnce() {
  const fresh = (state?.recovered || []).filter((n) => !recoveredShown.has(n.path + "\n" + n.at));
  if (!fresh.length) return;
  for (const n of fresh) recoveredShown.add(n.path + "\n" + n.at);
  const files = fresh.map((n) => n.file).join(", ");
  const bak = fresh.length === 1 && fresh[0].bak && !fresh[0].bak.startsWith("0001-") ? new Date(fresh[0].bak) : null;
  status(bak
    ? t("{file} was damaged (the computer likely stopped mid-write), so magpie restored it from its backup of {time}. A change made after that may be missing; the damaged file is kept beside it.", { file: files, time: bak.toLocaleString(intlLang()) })
    : t("{file} was damaged (the computer likely stopped mid-write), so magpie restored it from its backup. A change made after that may be missing; the damaged file is kept beside it.", { file: files }), "warn", 20000);
}

// installFrom: the window's tab, for the new version to open on (Windows, Linux)
function installFrom() {
  return mode === "window" ? { view } : {};
}

// updateBusy: what a restart would cut short (#577), and the window in use
function updateBusyText(b, using) {
  const parts = using ? [t("waiting while you use magpie")] : [];
  if (b?.requests) parts.push(t("{n} in flight", { n: b.requests }));
  if (b?.tools) parts.push(t("{n} awaiting tool results", { n: b.tools }));
  return parts.join(" · ");
}

// updatePath: the update's state or notes in the page's language (freecss on Discord)
function updatePath(p) {
  return p + (p.includes("?") ? "&" : "?") + "lang=" + encodeURIComponent(locale);
}

// input: in use, so an update waits (inUseAt)
let usedAt = 0, usedOpen;
for (const k of "pointerdown keydown input wheel".split(" ")) addEventListener(k, () => {
  const open = $("#modal")?.hidden === false, now = Date.now();
  if (now - usedAt < 2e4 && open === usedOpen) return;
  usedAt = now, usedOpen = open;
  api("update/using", { open }).catch(() => {});
}, true);

// renderUpdateBadge shows the header's Update pill once a newer magpie is
// downloaded or out; Settings or its × keeps it away (u.quiet: the × holds
// for 3 days, not only until the next release, minutes later; an urgent
// release lights it through that).

async function renderUpdateBadge() {
  const b = $("#update"), label = b.querySelector("span");
  const u = await api(updatePath("update")).catch(() => null);
  if (servedAnew(u)) return;
  if (u) updateLast = u, u.at = Date.now();
  // pulling: a click is downloading it again, and restarts once it's in
  const pulling = !!u && !!b.dataset.pulling && ["checking", "downloading", "ready"].includes(u.state);
  if (b.dataset.pulling && !pulling) {
    delete b.dataset.pulling;
    b.classList.remove("busy");
  }
  // a package manager's magpie: Settings names its command, no pill
  const on = pulling || (!!u && !u.quiet && !updatePillOff(u.latest) && (u.state === "ready" || (u.state === "available" && !u.packaged) || u.state === "found" || (u.state === "error" && u.retry)));
  if (b.hidden !== !on) b.hidden = !on;
  if (!on) return;
  const hide = $("#updateHide");
  hide.setAttribute("aria-label", t("Hide for 3 days"));
  hide.onclick = b.oncontextmenu = (e) => {
    e.preventDefault();
    skipUpdate(u.latest);
  };
  const restart = async () => {
    b.classList.add("busy");
    label.textContent = t("Updating…");
    // an answer means it didn't: the password prompt dismissed, the swap
    // failed, or a newer version is out and downloading first (dawnmarch7429)
    const a = await api("update/install", installFrom()).catch(() => ({}));
    if (!a) return backAsNew(u.current);
    if (a) {
      if (["checking", "downloading"].includes(a.state)) b.dataset.pulling = "1";
      else b.classList.remove("busy");
      if (a.waiting) b.dataset.armed = String(Date.now());
      renderUpdateBadge();
    }
  };
  if (pulling && u.state === "ready") {
    delete b.dataset.pulling;
    // the click's restart, armed in the app while the feed was asked or
    // the newer version downloaded, is made there: shown as waiting
    if (!u.waiting) return restart();
    b.classList.remove("busy");
  } else if (pulling) {
    b.title = label.textContent = downloadingText(u);
    setTimeout(renderUpdateBadge, 700);
    return;
  }
  if (b.classList.contains("busy")) return;
  // a restart waiting for the gateway to be idle (#577): a click restarts
  // at once; one just after the click that armed it is taken as a double
  // click, not as "now"
  if (u.state === "ready" && u.waiting) {
    label.textContent = t("Waiting to update");
    const a = { v: u.latest, busy: updateBusyText(u.busy, u.using) || "…" };
    b.title = u.handover ? t("magpie restarts to update to {v} once the replies through a Claude subscription have finished: {busy}. Other requests carry on across the restart. Click to restart now.", a) : t("magpie restarts to update to {v} once the agents' requests through the gateway have finished: {busy}. Click to restart now.", a);
    b.onclick = () => {
      if (Date.now() - (+b.dataset.armed || 0) < 1500) return;
      b.classList.add("busy");
      label.textContent = t("Restarting…");
      api("update/install", { ...installFrom(), when: "now" }).then((a) => {
        if (!a) return backAsNew(u.current);
        b.classList.remove("busy");
        renderUpdateBadge();
      }, () => backAsNew(u.current));
    };
    clearTimeout(b.waitPoll);
    b.waitPoll = setTimeout(() => {
      api(updatePath("update")).then(() => renderUpdateBadge(), () => backAsNew(u.current));
    }, 1500);
    return;
  }
  // a swap that failed says so where it was clicked, not only in the tooltip
  label.textContent = u.state === "ready" && u.error ? t("Update failed") : t("Update");
  b.title = u.state === "ready" ? t("Restart to update to {v}", { v: u.latest })
    : u.state === "error" ? t("Couldn't download {v}", { v: u.latest }) + " · " + t("Click to try again")
    : u.state === "found" ? t("{v} is out", { v: u.latest }) + (u.size ? " · " + t("{done} MB", { done: (u.size / 1e6).toFixed(1) }) : "") + " · " + t("Click to download and restart")
    : u.stuck ? updateStuck(u) + " " + t("Click to open the download page.")
    : t("{v} is out", { v: u.latest });
  if (u.error) b.title += "\n" + u.error;
  b.onclick = () => {
    // what changed is shown first, and a click there restarts (#844); one
    // that failed restarts again at once
    if (u.state === "ready") return u.error ? restart() : confirmUpdate(u, restart, b);
    // found (#2296) or failed: a click downloads it, and restarts once it's in
    if (u.state === "error" || u.state === "found") {
      b.dataset.pulling = "1";
      b.classList.add("busy");
      label.textContent = t("Downloading…");
      return api("update/install", {}).then(renderUpdateBadge, renderUpdateBadge);
    }
    if (web && u.url) return window.open(u.url, "_blank", "noopener");
    api("update/install", {}).catch(() => {});
  };
}

// downloadingText: the pill's percent (none for an unknown size, inaction on
// Discord) and speed, then the step after the bytes (esir_tech on Discord)
const UPDATE_STEPS = { retry: "Reconnecting…", verify: "Verifying…", unpack: "Unpacking…", signature: "Checking signature…" };
function downloadingText(u) {
  const p = u?.total > 0 ? Math.floor(((u.done || 0) / u.total) * 100) : NaN, s = UPDATE_STEPS[u?.step];
  if (s && u.step !== "retry") return t(s);
  return (s ? t(s) : Number.isFinite(p) ? t("Downloading… {p}%", { p: Math.min(100, Math.max(0, p)) }) : t("Downloading…")) + (u?.speed ? " · " + speedText(u.speed) : "");
}
const speedText = (b) => (b >= 1e6 ? t("{n} MB/s", { n: (b / 1e6).toFixed(1) }) : t("{n} KB/s", { n: Math.max(1, Math.round(b / 1e3)) }));

function updatePillOff(v) {
  const s = state?.settings || {};
  return !!s.noUpdatePill || (!!v && s.updateSkip === v);
}

// skipUpdate hides the pill until a version newer than v ("" shows it again)
async function skipUpdate(v) {
  $("#update").hidden = true;
  try {
    const ns = await writingPrefs(api("settings/update-skip", { version: v }));
    prefs = ns;
    if (state) state.settings = ns;
    if (v) status(t("Update hidden for 3 days; Settings still has it"), "ok", 3000);
  } catch (e) {
    statusErr(e);
  }
  renderUpdateBadge();
  if (view === "settings" && prefs) renderSettings();
}

// backAsNew waits, in magpie web, for the version the page restarted into
// to answer in its place, and reloads the page from it (#111).
async function backAsNew(was) {
  if (!web) return;
  for (let i = 0; i < 180; i++) {
    await new Promise((r) => setTimeout(r, 1000));
    const u = await fetch("/api/update").then((r) => (r.ok ? r.json() : null)).catch(() => null);
    if (u && u.current !== was) return location.reload();
  }
}

// servedAnew reloads, once, a page another magpie version now answers for
// (visamzh on X); the badge and the Version row ask
let reloadingAnew = false;
function servedAnew(u) {
  if (!web || !pageVersion || !u?.current || u.current === pageVersion) return false;
  if (!reloadingAnew) { reloadingAnew = true; location.reload(); }
  return true;
}

// updateStuck: why magpie can't replace itself: a folder it may not write
// to off the Mac (C:\, #1277), or a container, whose image gets updated
function updateStuck(u) {
  const p = u.packaged;
  if (p) return p.command ? t("{manager} installed magpie ({pkg}), so {manager} updates it, not magpie: {cmd}", { manager: p.manager, pkg: p.package, cmd: p.command }) : t("{manager} installed magpie, so {manager} updates it, not magpie.", { manager: p.manager });
  // the version's own image: latest, daily and stable may hold another (fishmagic80 on X)
  if (u.stuck === "container") return t("magpie runs in a container, so it can't update itself; pull the image of {v} (docker pull {image}) and recreate the container from it.", { v: u.latest, image: u.image });
  if (u.stuck === "not-writable") return t("magpie can't write to the folder it runs from ({dir}), so it can't update itself; move it to a folder you can write to and open it from there.", { dir: u.stuckDir || "" });
  return u.stuck === "translocated"
    ? t("macOS is running magpie from a temporary copy, so it can't update itself; move magpie to Applications and open it from there.")
    : t("magpie is running from its disk image, so it can't update itself; drag it to Applications and open it from there.");
}


// ---------- header / footer ----------

// ---------- where the reader is ----------
// For every view (gui-shell.md, "A click never moves"):
let purposeUntil = 0, held = null;
// guardUntil is purposeUntil when the window is the click guard's own (a
// field brought back into sight, backToReader): it lets that scroll stand,
// but it isn't the reader's, so an app menu the click opens stays open.
let guardUntil = 0;
const readerScrolls = (ms) => { quotaFocus = ""; purposeUntil = Math.max(purposeUntil, performance.now() + ms); held = null; guardUntil = 0; };
function scrollOnPurpose(e, ms = 1000) {
  if (!e?.isTrusted || performance.now() - e.timeStamp > 1000) {
    console.warn("magpie: a scroll not asked for by the reader was refused");
    return false;
  }
  readerScrolls(ms);
  return true;
}
// arrived: a scroll asked for is done. Where it left v is where the reader
// is now, and what redraws after it (a load come in, which WebKit lets pull
// the view up while it is drawn) is put back there, not taken as theirs.
function arrived(v) {
  readerLeaves(v);
  purposeUntil = performance.now();
}
const SCROLL_KEYS = new Set(["PageUp", "PageDown", "Home", "End", "ArrowUp", "ArrowDown", " "]);
// Enter/Space can move focus to another field (opening a form, or validation).
// Reveal that field only when the keyboard action moved it out of sight.
function keyboardFocus(e) {
  const before = document.activeElement;
  // The click guard first puts back any native focus scroll; inspect its result.
  requestAnimationFrame(() => requestAnimationFrame(() => {
    const focused = document.activeElement;
    if (focused === before) return;
    const v = focused?.closest(".view");
    if (!v || v.hidden) return;
    const r = focused.getBoundingClientRect(), b = v.getBoundingClientRect();
    if ((r.top < b.top || r.bottom > b.bottom) && scrollOnPurpose(e, 400)) focused.scrollIntoView({ block: "nearest" });
  }));
}
// A wheel or touch may scroll before the page hears of it: what was put back
// is kept a moment, and a wheel or touch before it, the same way, gives it
// back. macOS 13's WebKit may never tell of one (issenn): three put back the
// same way in a second, not by a click's hold (h), are the reader's, and so
// is each after it within a second.
let putBack = [], run = null; // { v, by: px put back, at, h: held }, the last second's
function puttingBack(v, from, h) {
  const by = from - v.scrollTop, at = performance.now(), d = Math.sign(by);
  putBack = putBack.filter((p) => at - p.at < 1000);
  if (Math.abs(by) < 1) return;
  putBack.push({ v, by, at, h });
  if (h) return;
  const mine = putBack.filter((p) => p.v === v && !p.h && Math.sign(p.by) === d);
  if (mine.length < 3 && !(run?.v === v && run.d === d && at - run.at < 1000)) return;
  run = { v, d, at }; putBack = putBack.filter((p) => !mine.includes(p)); flings();
  for (const p of mine) v.scrollTop += p.by;
  if (!deaf) { deaf = true; try { localStorage.setItem("magpie.unheardWheels", "1"); } catch {} }
}
// Seen once (kept), a scroll at rest waits before it is put back; a second
// the same way within 80ms, nothing laid out anew, or one down to the end is
// the reader's. A wheel heard late gives back what was put back (issennknight,
// macOS 13)
let deaf = false;
try { deaf = localStorage.getItem("magpie.unheardWheels") === "1"; } catch {}
const waits = new WeakMap();
function waitsBack(v) {
  const d = Math.sign(Math.round(v.scrollTop - (readerAt.get(v) ?? 0))), w = waits.get(v);
  if (!d) return false;
  clearTimeout(w?.t); waits.delete(v);
  if (w?.d === d && w.h === v.scrollHeight && performance.now() - w.at < 80) { readerWay.set(v, d); readerLeaves(v); flings(); return true; }
  const h = v.scrollHeight;
  waits.set(v, { d, h, at: performance.now(), t: setTimeout(() => { waits.delete(v); if (d > 0 && h === v.scrollHeight && v.scrollTop + v.clientHeight >= h - 1) { readerWay.set(v, d); readerLeaves(v); } else if (performance.now() >= purposeUntil && held?.v !== v) { const from = v.scrollTop; backToReader(v); puttingBack(v, from, false); } }, 120) });
  return true;
}
// Given back is what was put back after the reader's input was made (its
// timeStamp is when it was made, not when the page was told) and went the
// way it goes: not a scroll by code from before it.
function givesBack(e, dir) {
  if (!e.isTrusted || !dir) return;
  const now = performance.now(), mine = (p) => p.at >= e.timeStamp - 50 && now - p.at < 1000 && Math.sign(p.by) === dir && !p.v.hidden;
  const back = putBack.filter(mine);
  putBack = putBack.filter((p) => !mine(p));
  for (const p of back) p.v.scrollTop += p.by;
}
// marks a box that scrolls in a page while it overflows (.holds, app.css)
const holds = (e) => { for (let b = e.target; b instanceof Element && !b.matches(".view,body"); b = b.parentNode) b.classList.toggle("holds", b.scrollHeight > b.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(b).overflowY)); };
addEventListener("pointerover", holds, { capture: true, passive: true });
let touchY = null;
addEventListener("wheel", (e) => { holds(e); flings(); givesBack(e, Math.sign(e.deltaY)); }, { capture: true, passive: true });
addEventListener("touchstart", (e) => { touchY = e.touches[0]?.clientY ?? null; }, { capture: true, passive: true });
addEventListener("touchmove", (e) => {
  readerScrolls(250);
  const y = e.touches[0]?.clientY;
  if (y == null) return;
  // a finger going up scrolls the view down
  if (touchY != null) givesBack(e, Math.sign(touchY - y));
  touchY = y;
}, { capture: true, passive: true });
// A flick goes on after the finger lifts, and a trackpad's coast after the
// fingers do (WebKit on the Mac plays it with no wheel), with no event to say
// so: each of their scrolls keeps the next one the reader's till it rests.
// Put back, the page shook (jiakun_zhao on X: 滚动会抽搐; issenn: 高频振动并复位).
let flingUntil = 0;
const flings = () => { flingUntil = performance.now() + 250; readerScrolls(250); };
addEventListener("touchend", flings, { capture: true, passive: true });
addEventListener("scroll", () => { if (performance.now() < flingUntil) flings(); }, { capture: true, passive: true });
// a drag, not the tremble of a click
let downAt = null;
// A scrollbar drag is the reader's, but Chromium and WebView2 send no
// pointermove: a press in the bar band holds its scrolls as the reader's
// till the lift (emo172, #1089), and lets go of the last click's hold, which
// would fight the drag.
let barDrag = null;
// WebKit sends the drag's last scrolls after the lift, once the gesture is
// over, so the reader's window is held open past it for them, as a flick's is
const barLifted = () => {
  if (!barDrag) return;
  readerScrolls(250);
  barDrag = null;
};
// The middle button's autoscroll (Windows) is the reader's scroll: put back,
// each of its scrolls twitched the page (#2767). From a trusted middle press,
// the view it lands in follows it and lets go of what a click held, till it
// ends as Chromium ends it: the next press (only its pointerup arrives), a
// key, blur, or the lift after moving past 15px. More in gui-shell.md.
let panning = null; // { v, from: [x, y], far, lifted }
const panEnds = () => { panning = null; };
addEventListener("pointerdown", (e) => {
  downAt = [e.clientX, e.clientY];
  panEnds();
  if (e.button === 1 && e.isTrusted) {
    const pv = e.target instanceof Element ? e.target.closest(".view") : null;
    if (pv && !pv.hidden && pv.scrollHeight > pv.clientHeight) { panning = { v: pv, from: downAt, far: false, lifted: false }; held = null; }
  }
  const v = e.target;
  const bar = v instanceof Element && v.classList.contains("view") ? v.offsetWidth - v.clientWidth : 0;
  barDrag = v instanceof Element && v.classList.contains("view") && !v.hidden && bar > 0 &&
    e.clientX >= v.getBoundingClientRect().right - bar ? v : null;
  if (barDrag) held = null;
}, { capture: true, passive: true });
addEventListener("pointerup", (e) => {
  barLifted();
  if (!panning) return;
  if (panning.lifted || e.button !== 1 || panning.far || Math.hypot(e.clientX - panning.from[0], e.clientY - panning.from[1]) > 15) panEnds();
  else panning.lifted = true;
}, { capture: true, passive: true });
addEventListener("pointercancel", barLifted, { capture: true, passive: true });
addEventListener("pointermove", (e) => {
  if (panning && !panning.lifted && Math.hypot(e.clientX - panning.from[0], e.clientY - panning.from[1]) > 15) panning.far = true;
  if (e.buttons && downAt && Math.hypot(e.clientX - downAt[0], e.clientY - downAt[1]) > 6) readerScrolls(250);
}, { capture: true, passive: true });
addEventListener("keyup", panEnds, true);
addEventListener("blur", panEnds);
addEventListener("keydown", (e) => {
  panEnds();
  const typing = e.target.closest?.("input, textarea, select, [contenteditable]");
  if (e.key === "Tab" || (!typing && SCROLL_KEYS.has(e.key))) readerScrolls(400);
  if (e.isTrusted && e.key === "Enter") keyboardFocus(e);
}, true);
addEventListener("keyup", (e) => {
  if (e.isTrusted && e.key === " " && !e.target.closest?.("input, textarea, select, [contenteditable]")) keyboardFocus(e);
}, true);
const readerAt = new WeakMap();
// what had the focus when the reader last scrolled a view themselves: they
// took it out of sight, and it isn't brought back (backToReader)
const scrolledFrom = new WeakMap();
// Where the reader is is the view's scrollTop, unless the view names a part
// to keep in place (keepInView, the Routing page's lists under parts that
// redraw on their own): then it is where that part is on screen as the
// reader leaves it, and the view follows it (scroll anchoring WebKit lacked).
// A view whose part comes and goes (`only`, the Usage page's cards) leaves
// the browser's own anchoring on while it keeps none.
const pinOf = new Map(), pinAt = new WeakMap(), pinOnly = new WeakSet();
function keepInView(v, part, only) {
  pinOf.set(v, part);
  if (only) pinOnly.add(v);
  else v.style.overflowAnchor = "none"; // the browser's own would anchor on another part, and fight this
  pinSizes.observe(v);
  for (const c of v.children) pinSizes.observe(c);
}
function readerLeaves(v) {
  readerAt.set(v, v.scrollTop);
  // a view at its top stays at its top: nothing in it is kept in place
  const p = pinOf.has(v) && v.scrollTop >= 1 ? pinOf.get(v)() : null;
  pinAt.set(v, p ? [p, onScreen(p, v), p.parentElement] : null);
  if (pinOnly.has(v)) v.style.overflowAnchor = p ? "none" : "";
}
// the cards the reader moves stay where they put them: none is kept in place
// till the reader scrolls again (keepInView's part is none while arranging),
// the browser's own anchoring back as it is with none
function unpin(v) {
  pinAt.delete(v);
  v.style.overflowAnchor = "";
}
function pinnedAt(v) {
  const a = pinAt.get(v);
  // a part drawn again (a card by its data-key) is found again in its box
  if (a && !a[0].isConnected && a[0].dataset.key) a[0] = a[2].querySelector(`:scope>[data-key="${CSS.escape(a[0].dataset.key)}"]`) || a[0];
  return a && a[0].isConnected && a[0].offsetParent ? v.scrollTop + onScreen(a[0], v) - a[1] : null;
}
// laid out, not yet painted: a view with a part kept in place follows it
// as soon as what's above it has changed size, before the reader sees it
// (followPin; a part redrawn or moved with nothing changing size calls it)
function followPin(v) {
  if (pinOf.has(v) && (!pinOnly.has(v) || pinAt.get(v)) && !v.hidden && held?.v !== v && performance.now() >= purposeUntil) backToReader(v);
}
const pinSizes = new ResizeObserver(() => { for (const v of pinOf.keys()) followPin(v); });
function backToReader(v) {
  if (v.hidden) return;
  const pinned = pinnedAt(v);
  // to the nearest whole pixel: WebKit's scrollTop drops the fraction, so
  // the part kept slid by up to a pixel each time what's above it grew by
  // one, and two of those by nearly two (#1804)
  const want = Math.round(Math.max(0, Math.min(pinned ?? readerAt.get(v) ?? 0, v.scrollHeight - v.clientHeight)));
  if (pinned != null) readerAt.set(v, want);
  if (Math.abs(v.scrollTop - want) < 0.5) return;
  v.scrollTop = want;
  // a field focused out of sight still comes into view, no further than needed,
  // unless the reader scrolled it away (scrolledFrom): else a middle press's
  // button, left behind by the autoscroll, pulled the page back to it.
  const f = document.activeElement;
  if (f && f !== document.body && f !== scrolledFrom.get(v) && v.contains(f)) {
    const r = f.getBoundingClientRect(), b = v.getBoundingClientRect();
    if (r.bottom > b.bottom || r.top < b.top) { readerScrolls(1000); guardUntil = purposeUntil; f.scrollIntoView({ block: "nearest" }); }
  }
}
// A load come in puts the view back where the reader left it, a redraw
// having pulled it up; under a wheel the place last heard is late, and a
// move the way the reader goes (readerWay) is theirs (gui-shell.md)
const readerWay = new WeakMap();
function backAfterLoad(v) {
  const at = readerAt.get(v);
  if (!v.hidden && (barDrag === v || performance.now() < purposeUntil && at != null && readerWay.get(v) === Math.sign(Math.round(v.scrollTop - at)))) readerLeaves(v);
  else backToReader(v);
}
// Where an element is on the screen in its view. What's held is the element
// clicked or, once it's gone or hidden (drawn again), the nearest still
// there of its neighbours, its parents and theirs; one moving as it plays
// (a row springing open) is passed over, so the page doesn't follow the play.
const onScreen = (n, v) => n.getBoundingClientRect().top - v.getBoundingClientRect().top;
// Only a play that moves it counts: a colour or a fade easing in (the hover
// of the button just clicked, its label fading to its new words) leaves it
// where it is. Were those passed over too, the page would be held by
const MOVES = /^(transform|translate|rotate|scale|top|bottom|left|right|inset|margin|offset-|position)/;
const moving = (a) => a.playState === "running" && (a.transitionProperty ? MOVES.test(a.transitionProperty)
  : !a.effect?.getKeyframes || a.effect.getKeyframes().some((k) => Object.keys(k).some((p) => MOVES.test(p.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase())))));
const atRest = (n) => n.isConnected && n.offsetParent && !n.getAnimations().some(moving);
// The room is an empty block last in the view (padding at its foot would
// count in its height only a frame later), put back when a redraw of the
// view takes it out.
const room = new WeakMap(); // px kept at a view's foot, past its content
const roomOf = (v) => (v.querySelector(":scope > .view-room") ? room.get(v) || 0 : 0);
function setRoom(v, px) {
  px = Math.max(0, Math.round(px));
  let r = v.querySelector(":scope > .view-room");
  if (!px) { r?.remove(); room.delete(v); return; }
  if (!r) { r = document.createElement("div"); r.className = "view-room"; r.setAttribute("aria-hidden", "true"); }
  if (r !== v.lastElementChild) v.append(r);
  r.style.height = px + "px";
  room.set(v, px);
}
// Where the view's content ends, the room aside; never scrollHeight less
// the room, which is never under the view's height (#355).
function contentEnd(v) {
  const top = v.getBoundingClientRect().top - v.scrollTop;
  let end = 0;
  for (const c of v.children) {
    if (c.classList.contains("view-room") || !c.getClientRects().length) continue;
    end = Math.max(end, c.getBoundingClientRect().bottom + (parseFloat(getComputedStyle(c).marginBottom) || 0) - top);
  }
  return end + (parseFloat(getComputedStyle(v).paddingBottom) || 0);
}
// only as much room as keeps the view where it is: none once the content
// reaches the view's foot again, or the view is back at its top
function fitRoom(v) {
  const r = roomOf(v);
  if (r) setRoom(v, v.scrollTop < 1 ? 0 : Math.min(r, v.scrollTop + v.clientHeight - contentEnd(v)));
}
// A view drawn again whole (the Library's page) has none of what was clicked
// left, nor its parents: what's held is then what is now where it was, of
// the same kind (#458)
const pathIn = (v, n) => { const p = []; for (; n !== v; n = n.parentElement) p.unshift(Array.prototype.indexOf.call(n.parentElement.children, n)); return p; };
const atPath = (v, p) => p.reduce((n, i) => n?.children[i], v);
function standIn(h) {
  for (const c of h.chain) {
    const s = atPath(h.v, c[2]);
    if (s && s !== c[0] && s.tagName === c[0].tagName && s.classList[0] === c[0].classList[0] && atRest(s)) { c[0] = s; return c; }
  }
}
// where the held parts are in the page, and how tall it is: what the hold
// left (h.lay), and a redraw changes, a scroll not. Only parts that scroll
// with the page and are in it: one drawn again (the Usage page's tabs, the
const scrolls = (n, v) => { for (; n && n !== v; n = n.parentElement) if (/sticky|fixed/.test(getComputedStyle(n).position)) return false; return !!n; };
function laid(h) {
  const at = [];
  for (const [n] of h.chain) if (at.length < 3 && n.isConnected && n.offsetParent && scrolls(n, h.v)) at.push([n, onScreen(n, h.v) + h.v.scrollTop]);
  return { sh: h.v.scrollHeight, at };
}
const redrawn = (h) => !h.lay || Math.abs(h.v.scrollHeight - h.lay.sh) >= 1.5 || h.lay.at.some(([n, y]) => !n.isConnected || !(Math.abs(onScreen(n, h.v) + h.v.scrollTop - y) < 1.5));
function hold(h) {
  // held by what can be seen: an empty part (a row's value with nothing in it
  // yet) has no height, so "moved by less than half its height" below never
  // held, and Add to PATH on Settings' About slid the view 11px off its top
  // once the page was a little taller than the window (#2296)
  const a = h.chain.find(([n]) => atRest(n) && n.offsetHeight) || h.chain.find(([n]) => atRest(n)) || (h.chain.some(([n]) => n.isConnected) ? null : standIn(h));
  if (!a) { h.lay = laid(h); return; }
  const v = h.v, d = onScreen(a[0], v) - a[1];
  if (Math.abs(d) >= 1) {
    let want = v.scrollTop + d;
    const max = v.scrollHeight - v.clientHeight;
    // a view at its top when clicked stays there: a line come in above what
    // was clicked (less than its height) moves it down, not the view (#2134,
    // #961, 10-22)
    if (h.top && want > 0 && Math.abs(d) < a[0].getBoundingClientRect().height) want = 0;
    // a view at its top when clicked stays there rather than be given room
    // to scroll down: a chip saved in the panel's Profiles came in above the
    // button held, and room made for the button slid the chip up under the
    // tabs, out of sight
    if (want > max && h.top) want = max;
    // room only while a third of the window still shows the view, never a
    // blank page; the browser's own clamp stands instead
    if (want > max && contentEnd(v) - want < v.clientHeight / 3) want = max;
    if (want > max) setRoom(v, want + v.clientHeight - contentEnd(v));
    v.scrollTop = want;
  }
  fitRoom(v);
  readerLeaves(v);
  h.lay = laid(h);
}
let holding = false; // one frame loop, whatever the clicks
// A window made wider or narrower lays the whole page out again, the sidebar
// coming or going with it: nothing the click did, and what it held is no
// longer where it was read, so the page isn't scrolled after it
let heldWidth = innerWidth;
// It is the reader's place that is kept instead: where they were, or as far
// down as the page goes, while it is laid out again. Crossing SIDE_AT, the
// browser clamps the view to each layout it passes through (app.css's
let relaidUntil = 0;
const relaid = new ResizeObserver(() => {
  if (performance.now() > relaidUntil) { relaid.disconnect(); return; }
  const v = $("#view-" + view);
  if (v && !v.hidden && !held && performance.now() >= purposeUntil) backToReader(v);
});
addEventListener("resize", () => {
  if (innerWidth === heldWidth) return;
  heldWidth = innerWidth;
  held = null;
  const v = $("#view-" + view);
  if (!v || v.hidden) return;
  relaidUntil = performance.now() + 1000;
  relaid.disconnect();
  // the view itself too: the header growing shorter as the page zooms out
  // makes it taller with no part of it changing size, and it was left
  // clamped to the shorter height, 6px short of its foot
  relaid.observe(v);
  for (const c of v.children) if (!c.classList.contains("view-room")) relaid.observe(c);
});
// A part that grows as it plays is held again once laid out, before paint,
// or what was clicked trembles a frame late
const heldSizes = new ResizeObserver(() => { if (held) hold(held); });
function keepHeld() {
  const h = held;
  if (h && (h.v.hidden || performance.now() > h.until)) held = null;
  if (!held) { holding = false; heldSizes.disconnect(); return; }
  hold(held);
  requestAnimationFrame(keepHeld);
}
addEventListener("click", (e) => {
  const readers = performance.now() < purposeUntil;
  // what came before the click (Space pressed on a button, a tremble, the lift of a tap) is no scroll
  purposeUntil = flingUntil = 0;
  // a pick in a menu (in body, outside any view) is a click on the pill that
  // opened it: what it changes comes in around that pill, which stays put (#961)
  const at = protoMenu?.box.contains(e.target) ? protoMenu.anchor : e.target;
  const v = at.closest?.(".view");
  if (!v || v.hidden) { held = null; return; }
  // a click before a frame holds the one before it first, and a scroll the
  // page hasn't heard of yet is put back, not kept as the reader's (#1554)
  if (held?.v === v) hold(held);
  else if (!readers && barDrag !== v) backToReader(v);
  const chain = [];
  const from = at.closest?.("[data-unrolls]")?.parentElement || at;
  for (let n = from; n && n !== v; n = n.parentElement) {
    for (const m of [n, n.previousElementSibling, n.nextElementSibling]) if (m instanceof HTMLElement && m.offsetParent) chain.push([m, onScreen(m, v), pathIn(v, m)]);
  }
  held = chain.length ? { v, chain, until: performance.now() + 4000, top: v.scrollTop < 1 } : null;
  heldSizes.disconnect();
  if (held) for (const c of v.children) if (!c.classList.contains("view-room")) heldSizes.observe(c);
  if (held && !holding) { holding = true; requestAnimationFrame(keepHeld); }
}, true);
for (const v of document.querySelectorAll(".view")) {
  v.tabIndex = -1;
  v.addEventListener("scroll", () => {
    if (v.hidden) return;
    if (panning?.v === v) readerScrolls(250);
    if (performance.now() < purposeUntil || barDrag === v) {
      const by = v.scrollTop - (readerAt.get(v) ?? v.scrollTop);
      if (Math.abs(by) >= 1) readerWay.set(v, Math.sign(by));
      fitRoom(v); readerLeaves(v); scrolledFrom.set(v, document.activeElement); return;
    }
    const from = v.scrollTop;
    // a click's hold takes what a redraw moved; a scroll with the page laid
    // out as the hold left it is put back as at rest, so the reader's run
    // is theirs a click before it too (issennknight: a profile opened, then
    // wheeled through, held still for 4s)
    const h = held?.v === v && redrawn(held);
    if (held?.v === v) hold(held);
    else if (deaf && waitsBack(v)) return;
    else backToReader(v);
    puttingBack(v, from, h);
  }, { passive: true });
}
addEventListener("scroll", () => loadAsset("scrollends.js"), { capture: true, passive: true, once: true });

let settingsLoad = Promise.resolve(); // show()'s read of Settings, for openSettingsAt
async function show(v) {
  const jump = jumpNext;
  jumpNext = false;
  // a built-in page a plugin's page replaces (magpie.page.replaces) opens that
  v = magpie.replacing?.(v) || v;
  if (gatewayMode && GATEWAY_HIDES.includes(v)) v = "providers";
  v = offView(v);
  if (v !== view) {
    if (v === "plugins" && pluginUpdates) magpieCore.pluginTabTo?.("installed");
    if (view === "providers" && (editing !== null || importing)) {
      if (!await cancelEdit(true)) return false;
    } else if (!$("#modal").hidden && !$("#modal").classList.contains("out")) {
      if (view === "library" && modalFormDirty() && !(await confirmDiscard())) return false;
      // a dialog closed by leaving its page asks nothing more: left set, it
      // took the next page's Escape (#3779, the plugin page's Sign in)
      confirmAsk = null;
      if (view === "library") magpie.call("library", "close"); else closeModal();
    }
    if (rtView(view) && magpie.call("routing", "dirty")) {
      if (!(await confirmDiscard())) return false;
      magpie.call("routing", "discard");
    }
    if (view === "library" && magpie.call("library", "dirty")) {
      if (!(await confirmDiscard())) return false;
      magpie.call("library", "discard");
    }
    // the page left lets go of what was only for this visit
    magpie.call(view, "leave");
  }
  if (v !== view && !jump) backTo = null;
  view = v;
  renderBack();
  window.hideAccounts?.page();
  if (mode === "window") { try { localStorage.setItem("magpie.lastView", v); } catch { /* not kept */ } }
  const title = pageName(v);
  $("#pageTitle").dataset.en = title;
  $("#pageTitle").textContent = t(title);
  if (mode === "window") {
    markNav(v);
    if (!sideNav()) slide($("#nav"), "nav");
    else navTopGo($("#nav").querySelector("button[data-view].on"), true);
  }
  $("#prefs").classList.toggle("on", v === "settings");
  if (v === "settings") $("#prefs").setAttribute("aria-current", "page"); else $("#prefs").removeAttribute("aria-current");
  navSubs();
  for (const id of ["agents", "providers", "plugins", "settings", ...magpie.pages()]) $("#view-" + id).hidden = v !== id;
  // back to where the reader was in it, and again once it has what it loads
  const back = () => backAfterLoad($("#view-" + v));
  requestAnimationFrame(back);
  closePicker();
  closeAgentModels();
  if (v !== "providers" && editing !== null) cancelEdit(true);
  // a plugin's page loads what it shows; back once it has
  magpie.call(v, "open")?.then?.(back);
  if (v === "providers" && providersBehind) renderProviders();
  if (v === "providers" || rtView(v) || providersPage(v)) loadProviders().then(back, statusErr);
  // Routing's accounts' windows as Usage read them (#1833), never an asked read
  // and Providers' balances (rowBalance, plugins/usage/page.js)
  if ((rtView(v) || v === "providers" && !featuresOff.has("usage")) && (!quotas || Date.now() - quotasAt > 60e3)) loadQuotas();
  if (v === "settings") (settingsLoad = loadSettings()).then(back, settingsUnread);
  if (v === "plugins") magpieCore.loadPlugins?.()?.then(back);
  syncTitle();
  syncURL();
  return true;
}


if (mode === "window") for (const b of $("#nav").querySelectorAll("button[data-view]")) {
  // beside the sidebar the selection goes as the finger comes down, as the
  // sub-rows' does; let go off the row, or the page kept (a draft not
  // given up), it goes back
  b.onpointerdown = (e) => { if (e.button === 0) navTopGo(b, true); };
  b.onpointercancel = () => navTopGo(navTopOn(), true);
  b.onpointerleave = (e) => { if (e.buttons & 1) navTopGo(navTopOn(), true); };
  b.onclick = () => { if (magpieCore.navFold?.(b.dataset.view)) return b.blur(); show(b.dataset.view).then((went) => { if (!went) navTopGo(navTopOn(), true); }); b.blur(); };
}
// gateway mode's pages' tabs; the page open, one of them, gives way to Providers
function setGatewayMode(on) {
  gatewayMode = on;
  document.body.classList.toggle("gateway-mode", on);
  if (mode !== "window") return;
  navHides();
  if (on && GATEWAY_HIDES.includes(view)) show("providers");
  else if (!sideNav()) slide($("#nav"), "nav");
  navSubs();
}
// offView: v, or the page a plugin switched off sends it to (yyddbds)
function offView(v) {
  // a page left out of the sidebar (navMine) still opens when asked for
  const gone = (x) => featureHides($(`#nav button[data-view="${x}"]`));
  if (!gone(v)) return v;
  if (v === "groups" && !gone("routing")) return "routing";
  return gatewayMode || gone("agents") ? "providers" : "agents";
}
// a list the sidebar keeps: the pages hidden (navpages.js), the lists folded (navicons.js navFold)
const navList = (k) => { try { return JSON.parse(localStorage.getItem("magpie.nav" + k) || "[]"); } catch { return []; } };
const navMine = () => navList("Hidden");
function navHides() {
  if (mode !== "window") return;
  // the reader's own order (navorder.js), imported only once there is one
  magpieCore.navArrange ? magpieCore.navArrange() : navList("Order").length && loadAsset("navorder.js").then(navHides, () => {});
  for (const b of $("#nav").querySelectorAll("button[data-view]")) b.hidden = (gatewayMode && GATEWAY_HIDES.includes(b.dataset.view)) || featureHides(b) || navMine().includes(b.dataset.view);
}
function applyFeatures(list) {
  if (!Array.isArray(list)) return;
  for (const f of list) if (f.schema) magpie.configure(f.id, f.config);
  const off = new Set(list.filter((f) => !f.on).map((f) => f.id));
  if (off.size === featuresOff.size && [...off].every((id) => featuresOff.has(id))) return;
  featuresOff = off;
  featureStyle();
  if (mode === "panel" && panelTab !== "agents") setPanelTab(panelTab); // its tab may be gone
  if (mode !== "window") return;
  navHides();
  magpieCore.routingGroupsHome?.();
  if (offView(view) !== view) show(offView(view));
  else if (!sideNav()) slide($("#nav"), "nav");
  setSetTab(setTab);
  navSubs();
}
function renderBuiltins(box, list, done) {
  const broken = list.find((f) => f.broken)?.broken;
  const rows = list.flatMap((f) => {
    const r = el("div", "row pref feat-row");
    r.dataset.id = f.id;
    const who = el("div", "who");
    who.append(el("div", "name", t(f.name)), el("div", "sub", t(f.sub)));
    if (f.inUse > 0) who.append(el("div", "sub feat-why", t(f.use, { n: f.inUse })));
    const line = el("div", "sub feat-go");
    featWho[f.id]?.(line, f, who); // what it does now (plugins/search)
    featGo(line, f);
    if (line.childNodes.length) who.append(line);
    const b = libSwitch("use-credits", f.on, t(f.name));
    b.disabled = f.inUse > 0 || !!broken;
    if (f.inUse > 0) b.title = t("In use, so it stays on");
    b.onclick = async () => {
      if (b.disabled) return;
      b.disabled = true;
      try {
        const next = await api("plugins/builtin", { id: f.id, on: !f.on });
        if (state.settings) state.settings.builtins = next;
        applyFeatures(next);
        done(next);
        status(t("Saved"), "ok", 1500);
      } catch (err) {
        b.disabled = false;
        status(t(err.message), "err");
      }
    };
    r.append(who, b);
    if (!f.on || !f.schema || broken || f.page) return [r]; // a page has its own
    const form = magpie.ui.form(f.schema, f.config, async (change) => {
      try {
        const next = await api("plugins/builtin", { id: f.id, config: change });
        if (state.settings) state.settings.builtins = next;
        applyFeatures(next);
        done(next);
        status(t("Saved"), "ok", 1500);
      } catch (err) {
        status(t(err.message), "err");
        done(list);
      }
    });
    for (const s of form) {
      s.classList.add("feat-set");
      s.dataset.of = f.id;
    }
    return [r, ...form];
  });
  const out = [];
  if (broken) out.push(el("p", "feat-say warn", t("plugins.yml can't be read, so every built-in plugin stays as it was: {error}", { error: broken })));
  box.replaceChildren(...out, ...rows);
}
magpieCore.renderBuiltins = renderBuiltins;
const featWho = {};
// featGo: a built-in's row goes to its settings and its page, as their
// settings and page go back (featOff, Masking's head; netube99 on X)
function featGo(line, f) {
  const [tab, row] = f.setAt?.split(" ") || [];
  const to = [];
  // not to settings hidden while it is off (Observability, warm-ups)
  if (tab && (f.on || !$(row)?.closest("[data-feature]"))) to.push([t("Settings") + " › " + $("#setTab-" + tab).textContent, (e) => openSettingsAt(e, tab, row + " .row")]);
  const nav = f.on && $(`#nav [data-view="${f.page || f.opens}"]`);
  if (nav && !nav.hidden) to.push([nav.textContent, () => { jumpFrom(nav.dataset.view); nav.click(); }]);
  for (const [say, go] of to) {
    const b = el("button", "link", say);
    b.type = "button";
    b.onclick = go;
    line.append(line.childNodes.length ? " · " : "", b);
  }
}
// featOff: the settings of a built-in switched off say so, and turn it on
function featOff(box, s, id, sub) {
  if (s.builtins?.find((f) => f.id === id)?.on !== false) return;
  const r = el("div", "row pref feat-off"), who = el("div", "who"), val = el("div", "val");
  r.dataset.of = id;
  who.append(el("div", "name", t("Off in Plugins › Built-in")), el("div", "sub", sub));
  const on = el("button", "text", t("Turn on"));
  on.type = "button";
  on.onclick = async () => {
    on.disabled = true;
    try {
      applyFeatures(prefs.builtins = await api("plugins/builtin", { id, on: true }));
      renderSettings();
      status(t("Saved"), "ok", 1500);
    } catch (err) {
      on.disabled = false;
      status(t(err.message), "err");
    }
  };
  val.append(on);
  r.append(who, val);
  box.append(r);
}
// openSettings: the Settings page, in the window (the panel opens it there)
function openSettings() {
  if (mode !== "window") { api("window/main?view=settings", {}); return; }
  // a pick list or a menu open over the page is put away with it
  closeProtoMenu();
  closeAgentMenu();
  show("settings");
}
// Back to the page a settings link came from (the owner, 11-10)
function jumpFrom(to) {
  if (to === view) return;
  backTo = { view, edit: view === "providers" && typeof editing == "string" ? editing : null,
    tab: view === "settings" ? setShown : null, q: view === "settings" ? $("#setQ").value : "" };
  jumpNext = true;
}
function pageName(v) {
  return magpie.page(v)?.title ?? ({ agents: "Agents", providers: "Providers", plugins: "Plugins", settings: "Settings" })[v];
}
function renderBack() {
  const b = $("#navBack"), on = !!backTo && backTo.view !== view;
  if (on) {
    const say = t("Back to {page}", { page: t(pageName(backTo.view)) });
    b.dataset.tt = say;
    b.setAttribute("aria-label", say);
  }
  if (b.hidden === !on) return;
  b.hidden = !on;
  fitTop();
}
$("#navBack").onclick = async () => {
  const b = backTo;
  if (!b) return;
  if (b.edit) await openProvider(b.edit);
  else if (!await show(b.view)) return;
  if (!b.tab) return;
  setSetTab(b.tab);
  if (b.q) { $("#setQ").value = b.q; searchSettings(b.q); }
};
// openSettingsAt: Settings at a row, in sight and lit; e is the click
async function openSettingsAt(e, tab, row) {
  const go = scrollOnPurpose(e, 3000);
  closeProtoMenu();
  closeAgentMenu();
  jumpFrom("settings");
  if (!await show("settings")) return;
  if (setQuery) { $("#setQ").value = ""; searchSettings(""); }
  setSetTab(tab, true);
  // a selector: the row as drawn from the page's read
  if (typeof row == "string") row = await settingsLoad.then(() => $(row), () => null);
  if (!row) return;
  if (go) { row.scrollIntoView({ block: "center" }); arrived($("#view-settings")); }
  row.classList.remove("flash");
  void row.offsetWidth; // the light goes again on a second click
  row.classList.add("flash");
}
$("#prefs").onclick = () => { magpieCore.navFold?.("settings") || openSettings(); $("#prefs").blur(); };
// Settings' search from any page (canlee886 on X): it finds the settings of
// every page, finder.js. Back goes to the page it was brought up from
async function findAnywhere() {
  $("#find").blur();
  if (mode !== "window") return openSettings();
  closeProtoMenu();
  closeAgentMenu();
  jumpFrom("settings");
  if (!await show("settings")) return;
  const q = $("#setQ");
  q.focus({ preventScroll: true });
  q.select();
}
$("#find").onclick = findAnywhere;


async function refreshPage(kind) {
  switch (kind) {
    case "agents":
      state = await api("agents/rescan", {});
      renderAgents();
      await Promise.all([loadInstalls(), loadCLIs()]);
      return t("Agents looked for again");
    case "usage":
      await magpie.call("usage", "reload");
      return t("Usage refreshed");
    case "allowances":
      await loadQuotas("all");
      return t("Allowances refreshed");
    case "requests":
      await loadPanelUse();
      return t("Usage refreshed");
  }
  state = await api("sync", {});
  renderAgents();
  if (providers) await loadProviders();
  return t("Model lists refreshed");
}
syncTitle();

$("#sync").onclick = async () => {
  const b = $("#sync");
  if (b.classList.contains("spin")) return;
  b.classList.add("spin");
  const kind = refreshKind();
  try {
    status(await refreshPage(kind), "ok");
  } catch (e) {
    status(kind === "models" ? t("Sync failed: {e}", { e: e.message }) : e.message, "err");
  } finally {
    b.blur();
    // stop at the end of a turn, on the compositor's clock (#16)
    const spins = b.querySelector("svg").getAnimations({ subtree: true });
    const stop = () => b.classList.remove("spin");
    if (spins.length && spins.every((a) => a.effect?.updateTiming)) {
      for (const a of spins) a.effect.updateTiming({ iterations: (a.effect.getComputedTiming().currentIteration || 0) + 1 });
      Promise.all(spins.map((a) => a.finished)).then(stop, stop);
    } else stop();
  }
};
$("#open").onclick = () => api("window/main", {});
$("#openMain").onclick = () => api("window/main", {});

$("#quit").onclick = () => api("window/quit", {});
$("#winclose").onclick = () => winRuntime.then((w) => w?.Window.Close()); // hides it: the tray stays
$(".top").addEventListener("dblclick", (e) => {
  if (document.body.classList.contains("linux") && !e.target.closest("button, nav")) winRuntime.then((w) => w?.Window.ToggleMaximise());
});
if (mode === "window") { $("#open").remove(); $("#openMain").remove(); $("#quit").remove(); }
else { $("#nav").remove(); $("#side").remove(); }
if (mode !== "window" || !document.body.classList.contains("linux")) $("#winclose").remove();

// The title bar's pin keeps the window above other apps' windows, for Usage
// or Routing watched while working elsewhere (NovaStudiosss on X): in the
// app's main window, where boot.js says it can be pinned (ontop.go). Pressed,
// the pin is filled; each click is saved in turn, and one that fails puts
// back what is saved.
let onTop = !!window.bootPrefs?.onTop, onTopSaved = onTop, onTopQueue = Promise.resolve();
function renderOnTop() {
  const b = $("#pin");
  if (!b) return;
  b.classList.toggle("on", onTop);
  b.setAttribute("aria-pressed", String(onTop));
  b.dataset.enTitle = onTop ? "Stop keeping on top" : "Keep on top";
  b.title = t(b.dataset.enTitle);
}
if (mode === "window" && window.bootPrefs?.pin && !web) {
  $("#pin").hidden = false;
  renderOnTop();
  $("#pin").onclick = () => {
    onTop = !onTop;
    renderOnTop();
    const want = onTop;
    onTopQueue = onTopQueue.then(async () => {
      try {
        onTopSaved = (await api("window/ontop?on=" + (want ? 1 : 0), {})).onTop;
      } catch (e) {
        onTop = onTopSaved;
        renderOnTop();
        statusErr(e);
      }
    });
  };
} else $("#pin").remove();

// reload the config files when the panel comes back into view
// The magpie in the corner flaps and wags its tail as the window opens and
// when the pointer comes over it.
function wag() {
  const logo = document.querySelector(".brand .logo");
  if (!logo || logo.classList.contains("wag") || calm()) return;
  logo.classList.add("wag");
  logo.querySelector(".tail").addEventListener("animationend", () => logo.classList.remove("wag"), { once: true });
}
document.querySelector(".brand")?.addEventListener("mouseenter", wag);
setTimeout(wag, 250);

// magpie web on a phone, or a browser as narrow: the tabs are a bar at the foot
function phoneWeb() { return document.body.classList.contains("web") && matchMedia("(max-width: 760px), (pointer: coarse) and (max-width: 1024px)").matches; }
matchMedia("(max-width: 760px), (pointer: coarse) and (max-width: 1024px)").addEventListener?.("change", () => { layoutNav(); fitTop(); });

// A narrow window has no room for the whole header: the name goes, leaving
// the magpie, and Update becomes its arrow; narrower still, the tabs stop
// centring and take the room between, and at the narrowest they draw in,
// further still when they don't fit (the 560px window at 150%).
function fitTop() {
  const top = $(".top"), nav = $("#nav"), brand = $(".brand"), actions = $(".actions"), st = $(".side-top");
  st?.classList.remove("tight");
  st?.classList.toggle("tight", st.scrollWidth > st.clientWidth);
  // a phone's browser: the tabs have a row of their own (app.css), at their size;
  // and beside the sidebar the header holds only where the reader is and the icons
  if (phoneWeb() || sideNav()) { top.classList.remove("spare", "tight", "cramped", "inrow", "crowded", "packed"); return; }
  const fits = () => {
    const a = actions.getBoundingClientRect();
    // the buttons sit against the padding; under a page zoom (the text size)
    // their edge can measure a hair past it, which isn't running off (#457)
    if (a.right > top.getBoundingClientRect().right - parseFloat(getComputedStyle(top).paddingRight) + 0.5) return false;
    const lead = $("#navBack").offsetParent ? $("#navBack") : brand.offsetParent ? brand : $("#sideToggle");
    const left = lead.offsetParent ? lead.getBoundingClientRect().right
      : top.getBoundingClientRect().left + parseFloat(getComputedStyle(top).paddingLeft);
    if (!nav?.offsetParent) return left + 8 <= a.left;
    const n = nav.getBoundingClientRect();
    return left + 8 <= n.left && n.right + 8 <= a.left;
  };
  top.classList.remove("spare", "tight", "cramped", "inrow", "crowded", "packed");
  if (fits()) return;
  // Find goes first: ⌘K and Settings' own box still reach it
  top.classList.add("spare");
  if (fits()) return;
  top.classList.add("tight");
  if (fits()) return;
  // the tabs closer together are tried in the middle first (#442)
  top.classList.add("cramped");
  if (fits()) return;
  top.classList.add("inrow");
  if (fits()) return;
  top.classList.add("crowded");
  if (!fits()) top.classList.add("packed");
}
const topFit = new ResizeObserver(fitTop);
for (const e of [".top", ".brand", ".actions"]) topFit.observe($(e));
document.fonts?.ready.then(fitTop);
// a font picked later (Settings' Font) can still be loading when it's applied
document.fonts?.addEventListener("loadingdone", fitTop);

// the shown page's tab; Routing's for its groups in the header's row,
// which has no room for theirs (app.css)
function markNav(v) {
  const tab = v === "groups" && !sideNav() ? "routing" : v;
  for (const b of $("#nav").querySelectorAll("button[data-view]")) {
    const on = b.dataset.view === tab;
    b.classList.toggle("on", on);
    if (on) b.setAttribute("aria-current", "page"); else b.removeAttribute("aria-current");
  }
}

// ---- the sidebar ----------------------------------------------------------
// A wide window has its pages down a sidebar, as a Mac app's; narrower
// (and on a phone) they go back into the header as tabs, as iPadOS's
// sidebar does. It is the same #nav, moved between the two.
var SIDE_AT = 1024;
var sideQuery = matchMedia(`(min-width: ${SIDE_AT}px)`);
function sideNav() { return document.body.classList.contains("side-nav"); }
// the reader's own layout, picked with the title bar's button
// (toggleSideNav) and kept for the window as a Mac app keeps its sidebar
// shown or hidden: "side" or "top" at every width, the sidebar narrower in a
// narrow window (app.css); none picked, the sidebar from SIDE_AT
var navPick = "";
try { navPick = localStorage.getItem("magpie.navLayout") || ""; } catch { /* by the width, then */ }
if (navPick !== "side" && navPick !== "top") navPick = "";
function layoutNav() {
  if (mode !== "window") return;
  // magpie web on a phone has its own tab bar (phonetabs.js) and no title bar
  if (phoneWeb()) loadAsset("phonetabs.js").catch(() => {});
  const on = !phoneWeb() && (navPick ? navPick === "side" : sideQuery.matches);
  if (layoutNav.done && on === sideNav()) {
    // the button goes with the phone's layout all the same
    const was = $("#sideToggle").hidden;
    renderSideToggle();
    if ($("#sideToggle").hidden !== was) fitTop();
    return;
  }
  layoutNav.done = true;
  const side = $("#side"), nav = $("#nav"), brand = $(".brand"), prefs = $("#prefs"), btn = $("#sideToggle");
  document.body.classList.toggle("side-nav", on);
  side.hidden = !on;
  $("#crumb").hidden = !on;
  if (on) {
    side.addEventListener("pointerover", () => loadAsset("navlamp.js").catch(() => {}), { once: true });
    side.querySelector(".side-top").append(btn, brand);
    side.querySelector(".side-scroll").append(nav);
    side.querySelector(".side-foot").prepend(prefs);
    nav.querySelector(":scope > .thumb")?.remove();
  } else {
    $(".top").prepend(btn, brand);
    $("#crumb").after(nav);
    $(".actions").insertBefore(prefs, $("#winclose"));
  }
  markNav(view);
  navSubsAt = "";
  // the sidebar coming or going isn't a list opening
  navSubs.quiet = true;
  navSubs();
  navSubs.quiet = false;
  if (!on) slide(nav, "nav"); else { sideGwRead(); renderSideGw(); }
  navTopGo(navTopOn(), false);
  sideWidth();
  renderSideToggle();
  fitTop();
  magpieCore.addToolsFloat?.(true);
}
// the sidebar's width, the reader's own once dragged (sideDrag), else
// app.css's; at most ~a third of a narrow window
var SIDE_MIN = 168, SIDE_MAX = 320;
var sideW = 0;
try { sideW = Math.round(+localStorage.getItem("magpie.sideWidth")) || 0; } catch { /* app.css's, then */ }
function sideFit(w) { return Math.round(Math.max(SIDE_MIN, Math.min(w, SIDE_MAX, innerWidth * 0.36))); }
function sideWidth() {
  const edge = $("#sideEdge");
  if (sideW) document.body.style.setProperty("--side-w", sideFit(sideW) + "px");
  else document.body.style.removeProperty("--side-w");
  if (!edge || !sideNav()) return;
  const w = Math.round($("#side").getBoundingClientRect().width);
  edge.setAttribute("aria-valuenow", String(w));
  edge.setAttribute("aria-valuemin", String(SIDE_MIN));
  edge.setAttribute("aria-valuemax", String(sideFit(SIDE_MAX)));
  edge.setAttribute("aria-label", t("Sidebar width"));
}
function sideKeep(w) {
  sideW = sideFit(w);
  try { localStorage.setItem("magpie.sideWidth", String(sideW)); } catch { /* this time only */ }
  sideWidth();
}
// dragged, its edge follows the pointer; dragged well past its narrowest,
// it folds away, as a Mac app's sidebar does, the width kept for when it
// comes back. The arrow keys move it too
function sideDrag(edge) {
  edge.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || !sideNav()) return;
    e.preventDefault();
    edge.setPointerCapture(e.pointerId);
    const from = $("#side").getBoundingClientRect().width - e.clientX;
    document.body.classList.add("side-drag");
    let w = 0;
    const move = (m) => {
      const want = from + m.clientX;
      // folded, it comes back as wide as it was before this drag
      if (want < SIDE_MIN - 64) { w = 0; end(); sideWidth(); toggleSideNav(); return; }
      w = sideFit(want);
      document.body.style.setProperty("--side-w", w + "px");
    };
    const end = () => {
      edge.removeEventListener("pointermove", move);
      edge.removeEventListener("pointerup", end);
      edge.removeEventListener("pointercancel", end);
      if (edge.hasPointerCapture(e.pointerId)) edge.releasePointerCapture(e.pointerId);
      document.body.classList.remove("side-drag");
      if (w) sideKeep(w);
    };
    edge.addEventListener("pointermove", move);
    edge.addEventListener("pointerup", end);
    edge.addEventListener("pointercancel", end);
  });
  edge.addEventListener("keydown", (e) => {
    const step = e.shiftKey ? 32 : 8;
    const d = { ArrowLeft: -step, ArrowRight: step }[e.key];
    if (!d || !sideNav()) return;
    e.preventDefault();
    sideKeep($("#side").getBoundingClientRect().width + d);
  });
  addEventListener("resize", () => { if (sideW) sideWidth(); });
}
// a sidebar box's overlay bar, as a Mac's (app.css .side-bar)
function sideBars() {
  const side = $("#side");
  if (!side) return;
  for (const box of side.querySelectorAll(".side-scroll, .side-foot")) {
    const bar = document.createElement("div");
    bar.className = "side-bar";
    bar.setAttribute("aria-hidden", "true");
    bar.hidden = true;
    const thumb = document.createElement("i");
    bar.append(thumb);
    side.append(bar);
    let fade = 0;
    const place = () => {
      const ch = box.clientHeight, sh = box.scrollHeight;
      bar.hidden = !ch || sh <= ch + 1;
      if (bar.hidden) return;
      bar.style.top = box.offsetTop + "px";
      bar.style.height = ch + "px";
      const h = Math.max(24, Math.round(ch * ch / sh));
      // the foot is laid from its end (app.css): scrollTop 0 there
      const from = getComputedStyle(box).flexDirection === "column-reverse" ? sh - ch : 0;
      const y = Math.round((ch - h) * (box.scrollTop + from) / (sh - ch));
      thumb.style.height = h + "px";
      thumb.style.transform = `translateY(${y}px)`;
    };
    const rest = () => { clearTimeout(fade); fade = setTimeout(() => { if (!bar.matches(":hover") && !bar.classList.contains("drag")) bar.classList.remove("on"); }, 900); };
    box.addEventListener("scroll", () => { place(); if (bar.hidden) return; bar.classList.add("on"); rest(); }, { passive: true });
    bar.addEventListener("pointerleave", rest);
    // a click on the bar off the thumb pages the box toward it, as a Mac's does
    bar.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      if (e.target !== thumb) {
        const r = thumb.getBoundingClientRect();
        box.scrollTop += (e.clientY < r.top ? -1 : 1) * box.clientHeight * 0.9;
        return;
      }
      bar.setPointerCapture(e.pointerId);
      bar.classList.add("drag");
      const y0 = e.clientY, top0 = box.scrollTop;
      const per = (box.scrollHeight - box.clientHeight) / Math.max(1, box.clientHeight - thumb.offsetHeight);
      const move = (m) => { box.scrollTop = top0 + (m.clientY - y0) * per; };
      const end = () => {
        bar.removeEventListener("pointermove", move);
        bar.removeEventListener("pointerup", end);
        bar.removeEventListener("pointercancel", end);
        if (bar.hasPointerCapture(e.pointerId)) bar.releasePointerCapture(e.pointerId);
        bar.classList.remove("drag");
        rest();
      };
      bar.addEventListener("pointermove", move);
      bar.addEventListener("pointerup", end);
      bar.addEventListener("pointercancel", end);
    });
    if (window.ResizeObserver) {
      const ro = new ResizeObserver(place);
      ro.observe(box);
      new MutationObserver(() => { for (const c of box.children) ro.observe(c); place(); }).observe(box, { childList: true, subtree: true });
    }
    addEventListener("resize", place);
    place();
  }
}
// the sidebar's button in the title bar, as a Mac app has it, at every
// width; ⌃⌘S as the Mac's View menu has it
function renderSideToggle() {
  const b = $("#sideToggle");
  if (!b) return;
  b.hidden = mode !== "window" || phoneWeb();
  const label = t(sideNav() ? "Hide sidebar" : "Show sidebar");
  const keys = web ? "" : /^Mac/.test(navigator.platform) ? "⌃⌘S" : "Ctrl+Shift+S";
  b.title = keys ? `${label} (${keys})` : label;
  b.setAttribute("aria-label", label);
  b.setAttribute("aria-pressed", String(sideNav()));
}
function toggleSideNav() {
  if (mode !== "window" || phoneWeb()) return;
  navPick = sideNav() ? "top" : "side";
  try { localStorage.setItem("magpie.navLayout", navPick); } catch { /* this time only */ }
  navMorph(layoutNav);
}
// the layouts trade places as one motion (.nav-morph); at once without view
// transitions, for less motion, and on Linux (WebKitGTK crashes in one);
// a transition past MORPH_MAX is cut short
var MORPH_MAX = 1500;
function navMorph(change) {
  if (navCalm() || !document.startViewTransition || document.body.classList.contains("linux")) { change(); return; }
  const root = document.documentElement;
  root.classList.add("nav-morph");
  const vt = document.startViewTransition(change);
  const stuck = setTimeout(() => vt.skipTransition(), MORPH_MAX);
  vt.finished.finally(() => { clearTimeout(stuck); root.classList.remove("nav-morph"); });
}
// each page's own tabs, listed in the sidebar (navSubs)
var NAV_SUBS = {
  usage: () => $("#usageTab"),
  library: () => $("#view-library .lib-tabs"),
  plugins: () => $("#view-plugins .lib-tabs"),
  settings: () => $("#setTabs"),
};
// each tab's mark, from navicons.js (loaded with the first list)
// NAV_SUB_IC is populated lazily by navicons.js on magpieCore.NAV_SUB_IC.
function navSubItems(v) { return [...(NAV_SUBS[v]?.()?.querySelectorAll(":scope > button") || [])].filter((b) => !b.hidden); }
var navSubsAt = "";
function navSubs() {
  if (mode !== "window") return;
  const nav = $("#nav");
  // a group none of whose pages shows (gateway mode's) leaves out its name
  for (const gl of nav.querySelectorAll(".nav-gl")) {
    let any = false;
    for (let n = gl.nextElementSibling; n && !n.matches(".nav-gl"); n = n.nextElementSibling) if (n.dataset.view && !n.hidden && !n.dataset.replaced) any = true;
    gl.hidden = !any;
  }
  const side = sideNav();
  const items = side ? navSubItems(view) : [];
  const at = view === "settings" ? $("#prefs") : nav.querySelector(`button[data-view="${view}"]`);
  // the open page's row folds its list (navicons.js navFold), and says so
  const folds = side && at && items.length > 1, shut = folds && navList("Folded").includes(view);
  const sig = [side, view, locale, pluginUpdates, shut, ...items.map((b) => b.textContent.trim() + (b.classList.contains("on") ? "*" : ""))].join("|");
  if (sig === navSubsAt) return;
  navSubsAt = sig;
  magpieCore.navFoldRows?.(at, folds, shut);
  let box = document.querySelector(".nav-sub:not(.leaving)");
  const want = folds && !shut;
  const above = at?.id === "prefs";
  if (box && (!want || box.dataset.view !== view || (above ? box.nextElementSibling : box.previousElementSibling) !== at)) { navSubLeave(box); box = null; }
  if (folds && !magpieCore.NAV_SUB_IC) loadAsset("navicons.js").then(() => { navSubsAt = ""; navSubs(); }, () => {});
  if (want) {
    const fresh = !box;
    if (fresh) {
      box = el("div", "nav-sub");
      box.setAttribute("role", "tablist");
      box.dataset.view = view;
      box.append(el("i", "nav-hl"));
      box.onkeydown = (e) => {
        const all = [...box.querySelectorAll(".nav-s")], i = all.indexOf(document.activeElement);
        const to = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: all.length - 1 }[e.key];
        if (i < 0 || to === undefined) return;
        e.preventDefault();
        all[(to + all.length) % all.length].focus();
      };
      if (above) at.before(box); else at.after(box);
      box.parentElement.classList.add("with-sub");
    }
    box.setAttribute("aria-label", (at.querySelector("span[data-t]") || at.querySelector("span"))?.textContent || "");
    for (const s of box.querySelectorAll(".nav-s, .nav-sl")) s.remove();
    (magpieCore.navSections?.(view, items, t) || items.map((b, i) => [b, i])).forEach(([b, i, head]) => {
      if (head) box.append(el("span", "nav-sl", head));
      const [name, n] = b.textContent.trim().split(" · ");
      const s = el("button", "nav-s");
      s.type = "button";
      s.setAttribute("role", "tab");
      if (b.id) s.dataset.of = b.id;
      const cur = b.classList.contains("on");
      s.classList.toggle("cur", cur);
      s.setAttribute("aria-selected", String(cur));
      s.tabIndex = cur ? 0 : -1;
      s.append(magpieCore.navSubIc?.(view, b) || el("i", "nav-s-ic"), el("span", "", name));
      if (b.dataset.sub === "installed" && pluginUpdates) {
        const up = el("em", "up", t(pluginUpdates === 1 ? "1 update" : "{n} updates", { n: pluginUpdates }));
        s.title = t("Newer versions of your plugins are out: update them under Installed");
        s.append(up);
      } else if (n) s.append(el("em", "", n));
      // the selection goes as the finger comes down, as iOS's does
      s.onpointerdown = (e) => { if (e.button === 0) navSubGlide(box, s); };
      s.onpointercancel = () => navSubGlide(box, box.querySelector(".nav-s.cur"));
      s.onpointerleave = (e) => { if (e.buttons & 1) navSubGlide(box, box.querySelector(".nav-s.cur")); };
      s.onclick = (e) => {
        navSubGlide(box, s);
        for (const o of box.querySelectorAll(".nav-s")) o.classList.toggle("cur", o === s);
        const b = navSubItems(view)[i];
        if (!b) return;
        const other = !b.classList.contains("on");
        b.click();
        if (other && scrollOnPurpose(e)) $("#view-" + view).scrollTop = 0;
      };
      box.append(s);
    });
    navSubMark(box, !fresh);
    if (fresh && !navSubs.quiet) navSubEnter(box);
  }
  renderCrumb(items);
}
// the sidebar's lists open and fold the way iOS's do: a spring that
// starts quick and settles slowly, the rows coming in one after another
var NAV_EASE = "cubic-bezier(.32, .72, 0, 1)";
const navCalm = calm;
// the selection is one shape that slides to the row picked
function navSubMark(box, glide) {
  const hl = box.querySelector(".nav-hl"), cur = box.querySelector(".nav-s.cur");
  hl.classList.toggle("still", !glide);
  hl.hidden = !cur;
  if (!cur) return;
  hl.style.transform = `translateY(${cur.offsetTop}px)`;
  hl.style.height = cur.offsetHeight + "px";
  if (!glide) requestAnimationFrame(() => hl.classList.remove("still"));
}
// the selection set off to a row now, ahead of the page (navSubMark puts
// it on the tab the page then shows)
function navSubGlide(box, row) {
  const hl = box.querySelector(".nav-hl");
  if (!hl || !row || hl.hidden) return;
  hl.style.transform = `translateY(${row.offsetTop}px)`;
  hl.style.height = row.offsetHeight + "px";
}
// the open page's row is marked by one shape too (.nav-top-hl), sent on a
// spring; a press that changes its mind turns it with the speed it has
var NAV_SPRING = { response: 0.42, damping: 0.84 }; // seconds, fraction: SwiftUI's terms
var navTop = { row: null, y: 0, h: 0, vy: 0, vh: 0, at: 0, raf: 0, seen: false };
const navTopOn = () => $("#nav")?.querySelector("button[data-view].on") || null;
function navTopHl() {
  const nav = $("#nav");
  let hl = nav.querySelector(":scope > .nav-top-hl");
  if (!hl) {
    hl = el("i", "nav-top-hl");
    hl.hidden = true;
    nav.append(hl);
    // the rows moved at rest: the shape stays on its row
    new ResizeObserver(() => { if (!navTop.raf && navTop.row && !hl.hidden) navTopPut(hl, navTop.row); }).observe(nav);
  }
  return hl;
}
function navTopDraw(hl) {
  hl.style.transform = `translateY(${navTop.y}px)`;
  hl.style.height = navTop.h + "px";
}
function navTopPut(hl, row) {
  Object.assign(navTop, { y: row.offsetTop, h: row.offsetHeight, vy: 0, vh: 0 });
  navTopDraw(hl);
}
// navTopGo sends the shape to row, still unless glide
function navTopGo(row, glide) {
  if (mode !== "window" || !$("#nav")) return;
  const nav = $("#nav"), hl = navTopHl();
  const to = sideNav() && row && !row.hidden && row.offsetParent ? row : null;
  nav.classList.toggle("hl-on", !!to);
  // the same row at rest, or the window opening: put there, not sent
  if (to && ((to === navTop.row && !navTop.raf) || !navTop.seen)) glide = false;
  navTop.row = to;
  if (!to) { cancelAnimationFrame(navTop.raf); navTop.raf = 0; hl.hidden = true; return; }
  const appearing = hl.hidden;
  hl.hidden = false;
  if (!navTop.seen) requestAnimationFrame(() => requestAnimationFrame(() => { navTop.seen = !hl.hidden; }));
  if (appearing || !glide || navCalm()) {
    cancelAnimationFrame(navTop.raf);
    navTop.raf = 0;
    navTopPut(hl, to);
    // back from Settings, whose row is at the foot: it comes up in place
    if (appearing && glide && !navCalm()) hl.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 240, easing: NAV_EASE });
    return;
  }
  if (!navTop.raf) { navTop.at = performance.now(); navTop.raf = requestAnimationFrame(navTopStep); }
}
// where row comes to rest once a list above it has folded (小李 on Discord)
function navTopLands(row) {
  let y = row.offsetTop;
  for (const b of row.parentElement.querySelectorAll(":scope > .nav-sub.leaving")) {
    if (!(b.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING)) continue;
    const cs = getComputedStyle(b);
    y -= b.offsetHeight + parseFloat(cs.marginTop) + parseFloat(cs.marginBottom);
  }
  return y;
}
function navTopStep(now) {
  const nav = $("#nav"), hl = nav?.querySelector(":scope > .nav-top-hl"), row = navTop.row;
  if (!hl || !row?.isConnected) { navTop.raf = 0; return; }
  const dt = Math.min(1 / 30, Math.max(0, (now - navTop.at) / 1000));
  navTop.at = now;
  const k = (2 * Math.PI / NAV_SPRING.response) ** 2, c = 4 * Math.PI * NAV_SPRING.damping / NAV_SPRING.response;
  const ty = navTopLands(row), th = row.offsetHeight;
  // a few small steps a frame keep the spring true at any frame rate
  for (let i = 0, d = dt / 4; i < 4; i++) {
    navTop.vy += (k * (ty - navTop.y) - c * navTop.vy) * d;
    navTop.y += navTop.vy * d;
    navTop.vh += (k * (th - navTop.h) - c * navTop.vh) * d;
    navTop.h += navTop.vh * d;
  }
  const still = Math.abs(ty - navTop.y) < 0.25 && Math.abs(navTop.vy) < 4 && Math.abs(th - navTop.h) < 0.25 && Math.abs(navTop.vh) < 4;
  // at rest once there, and nothing above it still folding
  if (still && !nav.querySelector(".nav-sub.moving, .nav-sub.leaving")) {
    navTopPut(hl, row);
    navTop.raf = 0;
    return;
  }
  navTopDraw(hl);
  navTop.raf = requestAnimationFrame(navTopStep);
}
function navSubEnter(box) {
  if (navCalm()) return;
  const cs = getComputedStyle(box);
  const to = { height: box.offsetHeight + "px", marginTop: cs.marginTop, marginBottom: cs.marginBottom, opacity: 1 };
  box.classList.add("moving");
  box.animate([{ height: "0px", marginTop: "0px", marginBottom: "0px", opacity: 0 }, to], { duration: 300, easing: NAV_EASE })
    .finished.then(() => box.classList.remove("moving"), () => {});
  // Settings' rises from its button, the nearest row first
  const up = !!box.closest(".side-foot");
  const rows = [...box.querySelectorAll(".nav-s")];
  if (up) rows.reverse();
  rows.forEach((s, i) => s.animate(
    [{ opacity: 0, transform: `translateY(${up ? 6 : -6}px)` }, { opacity: 1, transform: "none" }],
    { duration: 260, delay: 40 + Math.min(i, 12) * 20, easing: NAV_EASE, fill: "backwards" }));
  box.querySelector(".nav-hl").animate([{ opacity: 0 }, { opacity: 1 }], { duration: 200, delay: 80, fill: "backwards" });
}
// a folding list is out of reach at once
function navSubLeave(box) {
  // the foot holding Settings' tabs is .with-sub, not :has(), which Safari
  // before 15.4 can't parse (#5919)
  const p = box.parentElement, gone = () => { box.remove(); p.classList.toggle("with-sub", !!p.querySelector(":scope>.nav-sub")); };
  box.classList.add("leaving");
  box.removeAttribute("role");
  box.inert = true;
  for (const s of box.querySelectorAll(".nav-s")) s.classList.replace("nav-s", "nav-s-gone");
  if (navCalm() || navSubs.quiet) { gone(); return; }
  const cs = getComputedStyle(box);
  box.classList.add("moving");
  box.animate([{ height: box.offsetHeight + "px", marginTop: cs.marginTop, marginBottom: cs.marginBottom, opacity: 1 },
    { height: "0px", marginTop: "0px", marginBottom: "0px", opacity: 0 }], { duration: 240, easing: NAV_EASE, fill: "forwards" })
    .finished.then(gone, gone);
}
// the header beside the sidebar: the group, the page, and its tab
function renderCrumb(items) {
  const c = $("#crumb");
  if (!c || c.hidden) return;
  const parts = [];
  if (view === "settings") parts.push($("#prefs .side-l").textContent);
  else {
    const b = $(`#nav button[data-view="${view}"]`);
    let gl = b?.previousElementSibling;
    while (gl && !gl.matches(".nav-gl")) gl = gl.previousElementSibling;
    if (gl) parts.push(gl.textContent);
    // a plugin's page's tab has its own title, not one translated here
    if (b) parts.push((b.querySelector("span[data-t]") || b.querySelector("span"))?.textContent || "");
  }
  const on = items.find((b) => b.classList.contains("on"));
  if (on) parts.push(on.textContent.trim().split(" · ")[0]);
  c.replaceChildren(...parts.flatMap((p, i) => i ? [el("i", "", "/"), el(i === parts.length - 1 ? "b" : "span", "", p)] : [el(parts.length === 1 ? "b" : "span", "", p)]));
}
// the gateway at the sidebar's foot, boot.js's until providers says (#3429)
var sideGwAt = window.bootPrefs?.sideGateway;
function sideGwRead() {
  if (!(sideGwRead.due && sideNav() && (!sideGwAt || sideGwAt.boot))) return;
  // the list is not read yet: the read the Providers page is made ready
  // with (#1519) serves both, one read, not two
  if (!providers && mode !== "panel") {
    prefetchProviders();
    if (providersEarly) return void providersEarly.read.then((r) => renderSideGw(r?.gateway), () => {});
  }
  api("providers").then((r) => renderSideGw(r?.gateway), () => {});
}
function renderSideGw(g) {
  const b = $("#sideGw");
  if (!b) return;
  if (g) sideGwAt = g;
  g = sideGwAt;
  b.hidden = !g?.url;
  if (b.hidden) return;
  // a page other machines open (magpie web) says where they reach it,
  // MAGPIE_PUBLIC_URL, as the Gateway page does (#1551; noahhrreion)
  const url = self.sideLAN?.(g) || web && g.publicURL || g.url;
  let host = url;
  try { host = new URL(url).host; } catch {}
  b.classList.toggle("off", !g.running);
  const s = b.querySelector("span");
  s.textContent = g.running ? t("Gateway") + " " + host : t("Gateway stopped");
  // the address is what the line is for: a language whose word for the
  // gateway leaves it no room ("Zugangspunkt") says the address alone, the
  // word kept in its tooltip
  if (g.running && s.scrollWidth > s.clientWidth) s.textContent = host;
  b.title = (g.running ? t("Gateway") + " " + url : url) + (web || url == g.url ? "" : " · " + g.url);
}
if (mode === "window") {
  $("#sideGw").onclick = () => { show("gateway"); $("#sideGw").blur(); };
  sideQuery.addEventListener?.("change", layoutNav);
  layoutNav();
  $("#sideToggle").onclick = toggleSideNav;
  sideDrag($("#sideEdge"));
  sideBars();
  if (!web) addEventListener("keydown", (e) => {
    const mac = /^Mac/.test(navigator.platform);
    const mod = mac ? e.metaKey && e.ctrlKey && !e.shiftKey : e.ctrlKey && e.shiftKey && !e.metaKey;
    if (!mod || e.altKey || e.repeat || e.code !== "KeyS") return;
    e.preventDefault();
    toggleSideNav();
  }, true);
  // the page's strip drawn again (a count, another language, a tab picked
  // there or by a link) is drawn again in the sidebar, once a frame
  let queued = false;
  const again = () => { if (queued) return; queued = true; requestAnimationFrame(() => { queued = false; navSubs(); }); };
  const mo = new MutationObserver(() => { again(); if (document.body.classList.contains("side-nav")) tools(); });
  for (const v of Object.keys(NAV_SUBS)) mo.observe($("#view-" + v), { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "hidden"] });
  // a page whose head is only its tools (Library, Plugins, Settings) has them
  // in the title bar beside the sidebar (app.css): between where the reader
  // is and the window's own buttons, so no row of its own stands empty
  // measured on the next frame, not inside the observer's callback, which
  // would ask for a second layout of the same frame
  let toolsAt = 0;
  const tools = () => {
    if (toolsAt) return;
    toolsAt = requestAnimationFrame(() => {
      toolsAt = 0;
      const top = $(".top"), crumb = $("#crumb"), a = $(".actions").getBoundingClientRect();
      const st = document.documentElement.style, body = document.body;
      const set = (k, v) => { if (st.getPropertyValue(k) !== v) st.setProperty(k, v); };
      set("--top-h", top.offsetHeight + "px");
      set("--tools-r", Math.ceil(innerWidth - a.left + 8) + "px");
      // the room the title and the tools share (#2625): the title whole and
      // the tools with their words; else the tools as icons; else the title
      // cut at its end, so nothing lies over it. Each step is laid out and
      // read again here, in this frame, the next only if it ran over
      const kids = [...crumb.children];
      for (const e of kids) if (e.hidden) e.hidden = false;
      if (!body.classList.contains("side-nav")) {
        body.classList.remove("tools-tight");
        set("--crumb-max", "none");
        return;
      }
      const head = $(":is(#view-library .lib-head, #view-plugins .pm-head, #view-settings .set-head, #addSheet .add-tools.afloat):not([hidden] *)");
      const c = crumb.getBoundingClientRect(), gap = parseFloat(getComputedStyle(crumb).columnGap) || 0;
      const wide = kids.map((e) => (e.tagName === "B" ? e.scrollWidth : e.getBoundingClientRect().width) + gap);
      const whole = Math.ceil(wide.reduce((w, x) => w + x, 0) - (kids.length ? gap : 0));
      const over = () => {
        const h = head.getBoundingClientRect();
        let left = h.right;
        for (const e of head.querySelectorAll("button, label, input")) {
          if (!e.getClientRects().length || e.closest(".lib-tabs, .set-tabs")) continue;
          left = Math.min(left, e.getBoundingClientRect().left);
        }
        return { over: left < h.left - 0.5, need: h.right - left };
      };
      body.classList.remove("tools-tight");
      set("--crumb-max", "none");
      set("--tools-l", Math.ceil(c.left + whole + 16) + "px");
      if (!head || !over().over) return;
      body.classList.add("tools-tight");
      const o = over();
      if (!o.over) return;
      const max = Math.max(0, Math.floor(a.left - 8 - 16 - o.need - c.left));
      // where the reader is keeps its last word: "Work / Library /" goes,
      // a part and its slash at a time, before "MCP servers" is cut
      let w = whole;
      for (let i = 0; i + 1 < kids.length - 1 && w > max; i += 2) {
        kids[i].hidden = kids[i + 1].hidden = true;
        w -= wide[i] + wide[i + 1];
      }
      set("--crumb-max", max + "px");
      set("--tools-l", Math.ceil(c.left + max + 16) + "px");
    });
  };
  magpieCore.sideTools = tools;
  const ro = new ResizeObserver(tools);
  for (const e of [$(".top"), $("#crumb"), $(".actions")]) ro.observe(e);
  addEventListener("resize", tools);
  // the address shown from the start, not only once a page has read the
  // providers: read for the sidebar only while there is one
  setTimeout(() => { sideGwRead.due = true; sideGwRead(); }, 1500);
}

// loadBack: a window shown again hears visibilitychange and focus together;
// one read for both. A read asked over a second ago gets one more after it.
// a view's entrance held while out of sight ends as the window is back: a
// page shown with it held at its first frame was a blank pane under its
// header and sidebar (WaiooT on X)
function playViews() { for (const v of $$(".view")) for (const a of v.getAnimations?.() || []) try { a.finish(); } catch {} }
function loadBack() {
  const f = loadBack.flight;
  if (f && performance.now() - f.at < 1000) return f.done;
  if (f) return (f.next ||= f.done.then(() => loadBack()));
  const flight = { at: performance.now() };
  flight.done = load(true).finally(() => { if (loadBack.flight === flight) loadBack.flight = null; });
  loadBack.flight = flight;
  return flight.done;
}
// and one gone from view, hidden or closed (which hides it first), says
// so: what its Sessions and Usage pages keep goes 30 s later unless a page
// asks again (pageAwayFor)
document.addEventListener("visibilitychange", () => { if (!document.hidden) { playViews(); loadBack(); wag(); refreshLanes(); } else fetch("/api/page-away", { method: "POST", keepalive: true }).catch(() => {}); });
// an agent's config can be rewritten, or the agent run round magpie, while the
// window is up: ask what drifted now and then, and redraw only on a change —
// never under an open menu
setInterval(async () => {
  if (document.hidden || !state?.agents || document.querySelector(".pop:not([hidden])")) return;
  readLoads(true);
  let drift;
  try { drift = await api("drift"); } catch { return; }
  let changed = false;
  for (const a of state.agents) {
    const d = drift[a.id] || undefined;
    if (JSON.stringify(d) !== JSON.stringify(a.drift)) { a.drift = d; changed = true; }
  }
  if (changed) renderAgents();
}, 15000);
// the Usage head says when its sum is empty, which leaves the refresh at
// the content's edge: a class for app.css, as Safari before 15.4 has no
// :has() (#usageCost is filled and emptied in many places)
{
  const cost = $("#usageCost"), noSum = () => cost.parentElement.classList.toggle("no-sum", !cost.childNodes.length);
  noSum();
  new MutationObserver(noSum).observe(cost, { childList: true });
}
// the Usage head is made tight, as at a narrow window, wherever its sum
// would be cut (#1599, sean908): between 640px and the width its tabs, its
// periods with Custom named and the refresh need, the sum was the one
{
  const head = $("#usageCost").parentElement;
  let frame = 0;
  const fit = () => {
    frame = 0;
    if (!head.offsetWidth) return;
    head.classList.remove("tight");
    const cost = $("#usageCost"), sum = cost.querySelector("b"), unpriced = cost.querySelector("span.unpriced");
    // and wherever how many it couldn't price would be cut, the sum or not
    // beside it (#1856): that count stays whole as the sum does
    head.classList.toggle("tight", !!sum && sum.getBoundingClientRect().right > cost.getBoundingClientRect().right + 0.5 ||
      !!unpriced && (unpriced.scrollWidth > unpriced.clientWidth + 1 || !unpriced.clientWidth));
  };
  const later = () => { if (!frame) frame = requestAnimationFrame(fit); };
  // the sum's own box too: it can shrink with the head's width the same,
  // when what is beside it grows after the head was fitted
  const ro = new ResizeObserver(later);
  ro.observe(head);
  ro.observe($("#usageCost"));
  new MutationObserver(later).observe(head, { childList: true, subtree: true, characterData: true });
}
window.addEventListener("focus", () => loadBack());
setInterval(renderUpdateBadge, 15 * 60 * 1000); // a window left open still hears of a new version
// a browser's page on screen hears of it within a minute (servedAnew)
if (web) setInterval(() => { if (!document.hidden) renderUpdateBadge(); }, 60e3);
// renderPluginDot puts a dot on Plugins while a plugin's update waits for
// the reader (someone else's plugin, or one pinned; the community's update
// by themselves)
async function renderPluginDot() {
  const b = mode === "window" && document.querySelector('#nav button[data-view="plugins"]');
  if (!b) return;
  const u = await api("plugins/updates").catch(() => null);
  const n = u?.waiting?.length || 0;
  b.classList.toggle("has-dot", n > 0);
  // the dot says itself where the reader acts on it: Installed, under
  // Plugins in the sidebar, reads "1 update" in its count's place
  if (pluginUpdates !== n) { pluginUpdates = n; navSubs(); }
  if (n) b.title = t(n === 1 ? "An update for {name} is out" : "Updates for {n} plugins are out", { n, name: u.waiting[0].package });
  else b.removeAttribute("title");
}
var pluginUpdates = 0;
magpieCore.renderPluginDot = renderPluginDot;
renderPluginDot();
window.addEventListener("focus", renderPluginDot);
setInterval(renderPluginDot, 15 * 60 * 1000);

// Agents page: agent rows, connect/disconnect, Get Started, CLI versions/updates, visibility/order, model lists, and What's New.

// ---------- agents view ----------

function optionFor(field, value) {
  return field.options.find((o) => o.value === value);
}

// a pick as "Name · Provider", as namedIn says it (nb5p); a routing group by name
const optNamed = (o, v) => o ? (o.label || o.value) + (o.group && o.group !== ROUTING_GROUPS ? " · " + o.group : "") : v;

// directSaid: a model the agent asks its own vendor for itself, magpie not
// in the way (Claude Code on its own sign-in), so its config names no magpie
// endpoint — which read as magpie having failed to set it up
function directSaid(a, opt) {
  if (!opt?.direct) return "";
  return t("Not through magpie: {agent} asks {vendor} for it directly, with its own sign-in or key, so {path} has no magpie endpoint — that is expected.", { agent: a.name, vendor: opt.direct, path: a.path });
}

// Rows in the shape of the list while magpie first reads the agents; a
// reload keeps the rows it has until the new ones are in.
function renderAgentsLoading() {
  const page = $("#view-agents");
  page.classList.add("loading");
  page.setAttribute("aria-busy", "true");
  const list = $("#agents");
  list.replaceChildren();
  homeAgentPrefRows();
  for (let i = 0; i < 5; i++) {
    const row = el("div", "row agent ag-sk-row");
    const who = el("div", "who");
    who.append(el("span", "skeleton ag-sk-name"));
    // the panel says what is set in words at the right; the window has two
    // setting columns
    const rest = el("div", mode === "panel" ? "ag-sk-sum" : "fields");
    if (mode === "panel") rest.append(el("span", "skeleton ag-sk-value"), el("span", "skeleton ag-sk-bars"));
    else rest.append(el("span", "skeleton ag-sk-field"), el("span", "skeleton ag-sk-field"));
    row.append(el("span", "skeleton ag-sk-icon"), who, rest);
    list.append(row);
  }
  fit(); // the panel as tall as the rows, not as it was
}

let agentArranging = false, agentRenderPending = false;
function renderAgents() {
  renderCodexSubagentModel(); // and this one
  if (agentArranging) { agentRenderPending = true; return; }
  if (unhideCleared()) return; // it renders again with the hiding dropped
  const page = $("#view-agents");
  page.classList.remove("loading");
  page.removeAttribute("aria-busy");
  const list = $("#agents");
  list.replaceChildren();
  homeAgentPrefRows(); // an opened row's, back in the page (ysm119)
  agentsLead(list);
  self.gatewaySkewLine?.(list);
  if (!state.agents.length) {
    const e = el("div", "empty-state");
    e.append(el("b", "", t("No agents found")), el("span", "", t("Install Pi or enable an Agent plugin to get started.")));
    list.append(e);
  }
  const { shown: used, folded } = arrangeAgents();
  if (mode === "panel") $("#ptabN").textContent = state.agents.length || "";
  const agentRow = (a, inFold) => {
    const row = el("div", "row agent");
    row.dataset.id = a.id;
    row.title = a.path;
    row.oncontextmenu = (ev) => { ev.preventDefault(); openAgentMenu(row.querySelector(".ag-handle"), a, inFold, { x: ev.clientX, y: ev.clientY }); };
    const who = el("div", "who");
    who.append(el("div", "name", a.name));
    // the model picker takes the wide column, everything else the narrow one,
    // so the controls line up down the list
    const fields = el("div", "fields");
    const wide = (f) => f.label === "model" || f.label === "large" || f.label === "executor" || f.label === "planner";
    // a field with nothing to pick and nothing set isn't drawn (#1499)
    const none = (f) => (f.key === "effort" || toggled(f) || f.label === "subagents" || f.label === "gateway" || f.label === SUB_EFFORT || f.label === SUB_MODEL || f.label === COMPACT_MODEL || f.label === "sign-in" || f.key === "small" || asideAccount(a, f)) && !f.options.length && !f.value;
    const shownFields = a.fields.filter((f) => !grouped(a, f) && !none(f) && !codexOwnSub(a, f) && !codexRowed(a, f) && !hermesBot(f) && !protocolField(f));
    const tiers = tierMenu(a);
    if (tiers) shownFields.push(tiers);
    const sorted = shownFields.sort((x, y) => wide(y) - wide(x) || extra(x) - extra(y));
    const plain = sorted.filter((f) => !extra(f)).length;
    // the squares share one cell, side by side
    const extras = el("span", "extras-cell");
    const fieldBtn = (f, cls) => {
      const b = el("button", "field " + cls);
      const opt = optionFor(f, f.value);
      b.title = t("{label}: {value}", { label: t(f.label), value: f.value || t("agent default") }) + (opt?.note ? ` · ${opt.note}` : "");
      if (f.value && opt?.direct) b.title += "\n" + directSaid(a, opt);
      const effort = f.key === "effort" || f.label === "effort" || f.label === "thinking" || TIER_EFFORTS.includes(f.label) || f.label === SUB_EFFORT;
      if (opt?.icon || opt?.icons?.length) b.append(optionIcon(opt));
      // no logo of its own: effort's icon, or the agent's for its default
      else if (effort) b.append(effortIcon(f));
      else if (!f.value && !f.menu && a.icon) b.append(icon(a.icon));
      else if (!wide(f) || !f.value) b.append(el("span", "k", t(f.label)));
      if ((f.label === "executor" || f.label === "planner") && !b.querySelector(".k")) b.append(el("span", "k", t(f.label)));
      const shown = f.menu ? f.summary : effort ? effortName(opt || { value: f.value }) : (opt?.label || f.value || t(FOLLOWS_MODEL.includes(f.label) ? "same as model" : "default"));
      if (f.menu) b.title = f.options.map((o) => `${o.label}: ${o.note}`).join("\n");
      b.append(el("span", "v" + (f.value || f.custom ? "" : " empty"), shown));
      if (f.value && opt?.fast) b.append(fastTag(opt.ultra));
      if (f.value && opt?.ref) { b.dataset.ref = opt.ref; const g = loadTag(loadOf(opt.ref)); if (g) b.append(g); }
      const c = el("span", "chev");
      c.append(svg(CHEV, 11, 1.7));
      b.append(c);
      b.dataset.key = f.key;
      const fieldState = a.native?.fields?.[f.key];
      if (fieldState?.detail) b.title += "\n" + t(fieldState.detail);
      if (fieldState?.status === "unavailable") b.classList.add("drifted");
      b.onclick = (ev) => openPicker(a, f, b, ev);
      return b;
    };
    for (const f of sorted) {
      if (extra(f)) { extras.append(extraField(a, f)); continue; }
      fields.append(fieldBtn(f, plain === 1 ? "solo" : wide(f) ? "main" : "side"));
    }
    // an agent that takes the gateway only from its environment (agy): a
    // square that copies the command starting it on magpie
    // one with nothing else to set (Cursor Private Inference) has the
    // command as its one control, in words
    const launchOnly = !!a.launch && !a.fields.length && !a.import;
    if (a.launch && !launchOnly) extras.append(launchButton(a));
    // the panel's settings open in a sheet (connectPanel)
    // the speed its model goes at, a line of the opened row after Effort
    if (mode === "panel") fields.append(speedLazy(a));
    if (mode === "panel" && agentPrefsOf(a)) fields.append(agentPrefsButton(a));
    if (extras.childNodes.length) fields.append(extras);
    // an app taking magpie by a link (Cindy): its row opens it
    if (a.import && mode !== "panel") fields.append(importButton(a));
    if (launchOnly && mode !== "panel") fields.append(launchSolo(a));
    // the panel shows what's set as words, and a row's controls only
    // once it's opened: one row at a time, in place
    let sum = null, openBox = null;
    const effortOf = (f) => f.key === "effort" || f.label === "effort" || f.label === "thinking";
    if (mode === "panel" && (a.import || launchOnly)) {
      // in words like the rest, the row itself the link (or the command)
      const act = a.import ? importButton(a) : launchSolo(a);
      sum = el("span", "ag-sum");
      sum.append(a.import ? el("span", "v" + (a.added ? "" : " empty"), a.added ? "magpie" : t("Add magpie")) : el("span", "v empty", t("Copy launch command")), el("span"));
      const c = el("span", "chev");
      c.append(a.import ? svg(OUT, 10, 1.6) : svg(LAUNCH_GLYPH, 10, 1.5));
      sum.append(c);
      row.title = act.title;
      row.onclick = (ev) => {
        if (ev.target.closest(".ag-handle, .ag-fix, .ag-show")) return;
        act.click();
      };
    } else if (mode === "panel") {
      sum = el("span", "ag-sum");
      const main = sorted.find((f) => !extra(f) && !f.menu && !effortOf(f));
      const opt = main && optionFor(main, main.value);
      // the model in words, its logo coming in beside them on hover
      const v = el("span", "v" + (main?.value ? "" : " empty"));
      if (main?.value && (opt?.icon || opt?.icons?.length)) {
        const mi = el("span", "mi");
        mi.setAttribute("aria-hidden", "true");
        mi.append(el("span", "mi-in"));
        mi.firstChild.append(optionIcon(opt));
        // its width to open to, read as the pointer comes onto the row:
        // before :hover is styled, so the box eases open from nothing
        row.addEventListener("pointerenter", () => {
          if (!mi.style.getPropertyValue("--w")) mi.style.setProperty("--w", mi.firstChild.offsetWidth + "px");
        });
        v.append(mi);
      }
      v.append(el("span", "vt", menuFromList(a) ? menuSaid(a.models) : main ? (opt?.label || main.value || t("default")) : ""));
      sum.append(v);
      // how much effort as three bars, in a column of its own down the list:
      // none lit for the default, off, none or auto, or for an agent that has
      // no such setting
      const ef = a.fields.find(effortOf);
      sum.append(effortBars(ef));
      const c = el("span", "chev");
      c.append(svg(CHEV, 10, 1.6));
      sum.append(c);
      // opened: each setting on a line of its own, named, and the effort as
      // its levels side by side
      // .ag-in clips while the row opens or closes, .ag-body holds the lines
      openBox = el("div", "ag-open");
      const body = el("div", "ag-body");
      openBox.append(el("div", "ag-in"));
      openBox.firstChild.append(body);
      for (const b of [...fields.querySelectorAll(":scope > .field")]) {
        const f = sorted.find((x) => x.key === b.dataset.key) || (b.dataset.key === "tiers" ? tiers : null);
        if (f && effortOf(f)) { body.append(effortSeg(a, f)); continue; }
        if (f && !b.querySelector(":scope > .k")) b.prepend(el("span", "k", t(f.label)));
        body.append(b);
      }
      // Claude Desktop's: which models its own menu lists, under its
      // provider
      if (menuFromList(a)) {
        const m = menuButton(a, "main");
        m.prepend(el("span", "k", t("Models")));
        body.append(m);
      }
      if (extras.childNodes.length) body.append(extras);
      row.classList.toggle("open", panelOpenAgent === a.id);
      row.setAttribute("aria-expanded", String(panelOpenAgent === a.id));
      row.onclick = (ev) => {
        if (ev.target.closest(".ag-open, .ag-handle, .ag-fix, .ag-show")) return;
        const open = panelOpenAgent !== a.id;
        panelOpenAgent = open ? a.id : null;
        // the panel's edge moves with the rows, on their curve
        let grow = open ? openBox.querySelector(".ag-body").offsetHeight : 0;
        for (const r of $("#agents").querySelectorAll(".row.agent.open")) {
          grow -= r.querySelector(".ag-in")?.offsetHeight || 0;
          r.classList.remove("open");
          r.setAttribute("aria-expanded", "false");
        }
        row.classList.toggle("open", open);
        row.setAttribute("aria-expanded", String(open));
        fit(grow, open ? ROW_OPEN : ROW_CLOSE);
        const settle = (ev) => {
          if (ev.target !== openBox || ev.propertyName !== "grid-template-rows") return;
          openBox.removeEventListener("transitionend", settle);
          fit();
        };
        openBox.addEventListener("transitionend", settle);
      };
    }
    // one hidden by hand says its way back in words
    if (inFold && isHidden(a)) {
      row.classList.add("put-away");
      const back = el("button", "ag-show");
      back.type = "button";
      back.title = t("Hidden by you · show it in the list again");
      back.append(svg(EYE, 12, 1.5), el("span", "", t("Show")));
      back.onclick = (e) => { e.stopPropagation(); setAgentHidden(a, false); };
      who.append(back);
    }
    // its CLI uninstalled (#2177, #2173): only that it is gone, and the
    // switch of one still connected
    if (a.cliMissing) {
      row.classList.add("gone");
      row.classList.remove("open");
      row.removeAttribute("aria-expanded");
      row.onclick = null;
      row.append(agentHandle(a, row, inFold), who);
      if (mode === "panel") {
        const gone = el("span", "ag-sum");
        gone.append(el("span", "v empty", t("CLI not found")), el("span"), el("span"));
        gone.onmouseenter = () => { gone.title = goneSaid(a); };
        row.append(gone);
        return row;
      }
      who.append(cliTag(a));
      if (a.wired && connectable(a)) row.append(connectSwitch(a));
      return row;
    }
    // on the name's line; a row with 「接入」 says it under the name
    const kind = mode !== "panel" ? connectKind(a) : "";
    if (a.drift) {
      row.classList.add("drifted");
      if (!kind) who.append(driftFix(a));
    }
    // the CLI's version and its update (#202)
    if (mode !== "panel") who.append(cliTag(a));
    if (mode !== "panel" && isHere(a)) who.append(Object.assign(el("span", "ag-missing ag-here", t(HERE_TAG)), { title: t(HERE_TIP, { agent: a.name }) }));
    // which of magpie's models its lists show, on a line under the name
    if (mode !== "panel" && a.models && !kind) {
      const line = el("div", "ag-models-line");
      line.append(modelsEntry(a));
      who.append(line);
      who.classList.add("with-models");
    }
    // connected to magpie or not, said under the name, with where the agent
    // picks among magpie's models itself
    const sw = connectable(a) ? connectSwitch(a) : null;
    if (kind) {
      row.append(agentHandle(a, row, inFold), who);
      connectRow(a, row, who, { fields, extras, fieldBtn, sw, kind });
      return row;
    }
    if (sw && openBox) {
      const line = el("div", "ag-conn-row");
      line.append(el("span", "k", t("magpie")), el("span", "ag-conn-said", connectSaid(a)), sw);
      openBox.querySelector(".ag-body").prepend(line);
    }
    row.append(agentHandle(a, row, inFold), who);
    if (sum) row.append(sum, ...(openBox ? [openBox] : []));
    else row.append(fields, ...(sw ? [sw] : []));
    return row;
  };
  // the extras column is there for every row once any agent has one, so the
  // pickers keep lining up down the list
  // (a row whose CLI is gone has none)
  const setUp = state.agents.filter((a) => !a.cliMissing);
  const sq = (a) => a.fields.filter((f) => extra(f) && !codexRowed(a, f));
  list.classList.toggle("extras", setUp.some((a) => sq(a).length || tierMenu(a) || a.launch));
  // as wide as the row with the most squares
  list.style.setProperty("--extras", Math.max(1, ...setUp.map((a) => sq(a).filter((f) => !grouped(a, f)).length + (tierMenu(a) ? 1 : 0) + (a.launch ? 1 : 0))));
  if (!folded.length) {
    for (const a of used) list.append(agentRow(a));
  } else {
    // the ones in use stay put; the rest unroll beneath them like a scroll
    for (const a of used) list.append(agentRow(a));
    const fold = el("div", "agent-fold" + (showAllAgents ? " open" : ""));
    const inner = el("div", "agent-fold-inner");
    inner.inert = !showAllAgents;
    fold.style.setProperty("--n", folded.length);
    // the ones nothing is set on, then, last and least, the ones hidden by
    // hand (0xZaTe on Discord: listed first, right under the agents in use,
    // hidden read as pinned, 反而更显眼了). Under the others the hidden ones
    // are a disclosure of their own, shut until it is opened, as a Finder
    // sidebar section is; with nothing else folded, the fold is theirs.
    const byHand = folded.filter(isHidden), unset = folded.filter((a) => !isHidden(a));
    if (!byHand.length) showHiddenAgents = false;
    let i = 0;
    const rows = (group, into) => {
      for (const a of group) {
        const row = agentRow(a, true);
        row.style.setProperty("--i", i++);
        into.append(row);
      }
    };
    const cap = (text) => {
      const c = el("div", "agent-fold-cap", text);
      c.style.setProperty("--i", i);
      inner.append(c);
    };
    if (unset.length) {
      cap(t("Not set up"));
      rows(unset, inner);
    }
    if (byHand.length && !unset.length) {
      cap(t("Hidden"));
      rows(byHand, inner);
    } else if (byHand.length) {
      const line = el("button", "agent-fold-cap agent-hid-line");
      line.type = "button";
      line.style.setProperty("--i", i);
      line.title = t("Hidden by you · click to see them");
      const hc = el("span", "chev");
      hc.append(svg(CHEV, 9, 1.8));
      line.append(el("span", "", t("Hidden ({n})", { n: byHand.length })), hc);
      const hf = el("div", "agent-hid-fold" + (showHiddenAgents ? " open" : ""));
      const hi = el("div", "agent-hid-inner");
      hi.inert = !showHiddenAgents;
      hf.id = "agentsHidden";
      line.setAttribute("aria-controls", hf.id);
      line.setAttribute("aria-expanded", String(showHiddenAgents));
      rows(byHand, hi);
      hf.append(hi);
      hf.addEventListener("transitionend", (e) => { if (e.target === hf) fit(); });
      line.onclick = (e) => {
        showHiddenAgents = !showHiddenAgents;
        const room = hi.scrollHeight;
        fit(showHiddenAgents ? room : -room, showHiddenAgents ? UNROLL : ROLLUP);
        hf.classList.toggle("open", showHiddenAgents);
        hi.inert = !showHiddenAgents;
        line.setAttribute("aria-expanded", String(showHiddenAgents));
        if (showHiddenAgents) unrollInView(hf, line, e);
      };
      inner.append(line, hf);
    }
    fold.append(inner);
    const more = el("button", "agent-more");
    more.dataset.unrolls = ""; // it goes down with the rows it opens
    const label = el("span", "", "");
    const chev = el("span", "chev");
    chev.append(svg(CHEV, 10, 1.8));
    more.append(label, chev);
    const labelFor = () => {
      // what is folded, and how many of them were hidden by hand
      label.textContent = showAllAgents ? t("Show less")
        : !unset.length ? t("{n} hidden agents", { n: byHand.length })
        : !used.length ? t("Show all {n} agents", { n: unset.length })
        : t("Show {n} more", { n: unset.length });
      more.setAttribute("aria-expanded", String(showAllAgents));
    };
    labelFor();
    // settled: the soft edge goes, and a folded scroll gives the panel its room
    // back. A hidden window never ends its transition, so a timer backs it up.
    let settle;
    const settled = () => {
      clearTimeout(settle);
      fold.classList.remove("moving");
      fit();
    };
    fold.addEventListener("transitionend", (e) => { if (e.target === fold) settled(); });
    more.onclick = (e) => {
      showAllAgents = !showAllAgents;
      // a fold of hidden ones only is the hidden ones' disclosure: Show on
      // one of them leaves the rest open under their own line
      if (!unset.length) showHiddenAgents = showAllAgents;
      // the panel's edge moves with the scroll, on the same beat and curve
      const room = inner.scrollHeight;
      fit(showAllAgents ? room : -room, showAllAgents ? UNROLL : ROLLUP);
      clearTimeout(settle);
      settle = setTimeout(settled, 900);
      fold.classList.add("moving");
      fold.classList.toggle("open", showAllAgents);
      inner.inert = !showAllAgents;
      labelFor();
      if (!calm()) {
        label.animate([{ opacity: 0, transform: "translateY(3px)" }, { opacity: 1, transform: "none" }], { duration: 260, easing: "cubic-bezier(.22, 1, .36, 1)" });
      }
      if (showAllAgents) unrollInView(fold, more, e);
    };
    // the button, then what it unrolls: the rest come in under it, and the
    // rows above stay where they are (the scroll unrolling above the button
    // pushed it off the foot of a panel at its tallest, or, held there, drew
    // the whole list up past it)
    list.append(more, fold);
  }

  agentsManageButton(list);
  confirmAsk?.refreshAgents?.();
  paintUpdateAll();
  paintInstalls();
  renderProfiles();
  fit(0, agentsGlide);
  agentsGlide = null;
}

// renderProfiles draws the saved profiles as chips, one on its way dimmed.
// A click on a chip shows what the profile holds, and its Apply applies it
// (#467).
function renderProfiles() {
  const chips = $("#profiles");
  if (!state.profiles.some((p) => p.name === profileOpen)) profileOpen = null;
  chips.replaceChildren();
  $(".profiles > .chip-input")?.remove(); // a name field open goes with the list it was for
  $(".profiles").classList.remove("naming", "detailed");
  $("#save").textContent = t("＋ Save current");
  $("#save").title = t("A profile holds each agent's settings and model list, and who gets what from the Library. Providers, routing and Settings stay as they are.");
  // the panel's button names the profile in use, else how many there are
  // (superhtoooth on X: a count read as a name)
  const cur = state.profiles.find((p) => p.inUse);
  const n = $("#profN");
  n.textContent = cur ? cur.name : state.profiles.length || "";
  n.classList.toggle("cur", !!cur);
  n.title = cur ? t("In use") : "";
  if (!state.profiles.length) chips.append(el("span", "hint", t("none yet · save the agents' settings and the Library's picks to switch back in one click")));
  for (const p of state.profiles) {
    const c = el("button", "chip");
    c._profile = p.name;
    if (profilePending.has(p.name)) c.classList.add("pending");
    const lib = profileLibrary(p.library);
    c.title = tipLines(p.inUse && t("In use"), p.summary, lib);
    // the one the setup is now, ticked as a menu ticks the item in effect
    if (p.inUse) {
      c.classList.add("cur");
      c.setAttribute("aria-current", "true");
      c.append(el("span", "cur-tick", "✓"));
    }
    c.append(el("span", "", p.name));
    if (lib) c.append(el("span", "lib"));
    // the setup as it is now, saved over this profile; it, and ×, on a
    // second click (#478)
    const u = el("span", "x");
    u._arm = "save";
    u.onclick = (ev) => { ev.stopPropagation(); armOrDo(p.name, "save"); };
    const x = el("span", "x");
    x._arm = "delete";
    x.onclick = (ev) => { ev.stopPropagation(); armOrDo(p.name, "delete"); };
    c.append(u, x);
    paintArm(c);
    c.setAttribute("aria-expanded", "false");
    c.onclick = () => toggleProfile(c, p);
    chips.append(c);
  }
  const open = state.profiles.find((p) => p.name === profileOpen);
  if (open) showProfile([...chips.children].find((c) => c._profile === open.name), open);
}

// profileArm is a chip's ↻ or × clicked once: it then reads "Overwrite?"
// or "Delete?", and a second click does it (#478: either acted on the first
// click, so a slip overwrote or deleted a profile). It goes after a few
// seconds, on Escape, or when the other one is clicked.
let profileArm = null;
const ARM = {
  save: { glyph: "↻", title: "Update to the current setup", armed: "Overwrite?", armedTitle: "Click again to update {name} to the current setup" },
  delete: { glyph: "×", title: "Delete profile", armed: "Delete?", armedTitle: "Click again to delete {name}" },
};

function armOrDo(name, action) {
  if (profileArm?.name === name && profileArm.action === action) {
    disarmProfile();
    profileAction(action, name, action === "save");
    return;
  }
  clearTimeout(profileArm?.timer);
  profileArm = { name, action, timer: setTimeout(disarmProfile, 3500) };
  for (const c of $("#profiles").children) paintArm(c);
}

function disarmProfile() {
  if (!profileArm) return false;
  clearTimeout(profileArm.timer);
  profileArm = null;
  for (const c of $("#profiles").children) paintArm(c);
  return true;
}

// paintArm draws a chip's ↻ and × as profileArm has them.
function paintArm(c) {
  for (const s of c.querySelectorAll?.(":scope > .x") || []) {
    const a = ARM[s._arm], on = profileArm?.name === c._profile && profileArm.action === s._arm;
    s.classList.toggle("arm", on);
    s.textContent = on ? t(a.armed) : a.glyph;
    s.title = on ? t(a.armedTitle, { name: c._profile }) : t(a.title);
  }
}

// profileOpen is the profile whose details are shown, by name. However they
// close — a second click on the chip, their ×, Escape, Apply, the panel's
// list closed — they stay closed, the list opening again on the chips alone
// (#478: closed by hand they came back with the list).
let profileOpen = null;

function toggleProfile(chip, p) {
  if (profileOpen === p.name) closeProfileDetail();
  else {
    profileOpen = p.name;
    showProfile(chip, p);
    fit();
  }
}

// closeProfileDetail closes the details shown, if any: false if none were.
// Details on the page close whether or not profileOpen still names them.
function closeProfileDetail() {
  if (!profileOpen && !$("#profiles > .prof-detail")) return false;
  profileOpen = null;
  $("#profiles > .prof-detail")?.remove();
  $(".profiles").classList.remove("detailed");
  for (const c of $("#profiles").querySelectorAll(".chip.on")) { c.classList.remove("on"); c.setAttribute("aria-expanded", "false"); }
  fit();
  return true;
}

// profileEscape is Escape for the profiles: it takes back a ↻ or × waiting
// for its second click, else closes the details, else the panel's list —
// one at a time, and never the tray panel with them (#478: Escape on the
// details hid the whole panel). False if there was nothing to close.
function profileEscape() {
  if (disarmProfile()) return true;
  const chip = $("#profiles .chip.on");
  if (closeProfileDetail()) { chip?.focus(NO_SCROLL); return true; }
  if (mode === "panel" && profBox.classList.contains("open")) { closeProfiles(); profBtn.focus(NO_SCROLL); return true; }
  return false;
}

// showProfile draws what a profile holds, by agent, under its chip's line;
// in the panel, where the list opens upward from its foot, over it, its
// Apply at its foot by the chip, so the chip clicked stays where it is as the
// details come in.
function showProfile(chip, p) {
  const chips = $("#profiles"), box = $(".profiles");
  chips.querySelector(":scope > .prof-detail")?.remove();
  box.classList.remove("detailed");
  for (const c of chips.querySelectorAll(".chip.on")) { c.classList.remove("on"); c.setAttribute("aria-expanded", "false"); }
  if (!chip) return;
  chip.classList.add("on");
  chip.setAttribute("aria-expanded", "true");
  const panel = mode === "panel";
  const was = chip.getBoundingClientRect().top;
  const line = [...chips.querySelectorAll(":scope > .chip")].filter((c) => c.offsetTop === chip.offsetTop);
  const d = profileDetail(p, panel);
  box.classList.add("detailed"); // the window's label and Save at the chips' first line
  if (panel) line[0].before(d);
  else line[line.length - 1].after(d);
  // grown past its height, the panel's list scrolls the details in above
  // the chip rather than the chip down
  if (panel) box.scrollTop += chip.getBoundingClientRect().top - was;
}

function profileDetail(p, footed) {
  const d = el("div", "prof-detail");
  d.setAttribute("role", "group");
  d.setAttribute("aria-label", p.name);
  const head = el("div", "pd-head");
  const apply = el("button", "text primary pd-apply", t("Apply"));
  apply.type = "button";
  apply.title = t("Apply {name} to the agents", { name: p.name });
  apply.onclick = () => profileAction("use", p.name);
  const close = el("button", "pd-close", "×");
  close.type = "button";
  close.title = t("Close");
  close.setAttribute("aria-label", t("Close"));
  close.onclick = () => {
    const chip = $("#profiles .chip.on");
    closeProfileDetail();
    chip?.focus(NO_SCROLL);
  };
  const rename = el("button", "text pd-rename", t("Rename"));
  rename.type = "button";
  rename.onclick = () => loadAsset("profilerename.js").then(() => magpieCore.profRename(d, p), statusErr);
  head.append(el("span", "pd-name", p.name));
  if (p.inUse) head.append(el("span", "pd-cur", t("In use")));
  head.append(apply, rename, close);
  if (!footed) d.append(head);
  const groups = p.agents || [];
  if (!groups.length) d.append(el("div", "pd-none", t("No agent settings saved")));
  for (const g of groups) {
    const sec = el("div", "pd-agent");
    const gh = el("div", "pd-gh");
    gh.append(icon(g.icon || "generic"), el("span", "pd-gn", g.name));
    const rows = el("dl", "pd-fields");
    const row = (label, value, cls) => {
      const v = el("dd", cls || "", value);
      v.title = value;
      rows.append(el("dt", "", label), v);
    };
    for (const f of g.fields || []) {
      const effort = f.key === "effort" || f.label === "effort" || f.label === "thinking";
      // a Claude Code tier left to follow the main model (#480), and to what
      const main = f.follows && g.fields.find((x) => x.key === f.follows && !x.hidden)?.value;
      if (f.hidden) row(t(f.label), "••••••", "pd-hidden");
      else if (f.follows) row(t(f.label), main ? t("follows the main model ({model})", { model: main }) : t("follows the main model"), "pd-default");
      else if (!f.value) row(t(f.label), t("agent default"), "pd-default");
      else row(t(f.label), effort ? effortName({ value: f.value }) : f.value);
    }
    // the models its list shows, which applying it switches to (#1368)
    const m = g.models;
    if (m) row(t("Model list"), m.only ? t("only the {n} picked", { n: m.picked }) : m.hidden ? t("{n} hidden", { n: m.hidden }) : t("every model shown"), m.only || m.hidden ? "" : "pd-default");
    if (g.servers?.length) row(t("MCP servers"), g.servers.join(t(", ")));
    if (g.skills?.length) row(t("Skills"), g.skills.join(t(", ")));
    if (g.instructions) row(t("Instructions"), t("on"));
    sec.append(gh, rows);
    d.append(sec);
  }
  if (groups.some((g) => g.fields?.some((f) => f.hidden))) d.append(el("div", "pd-none", t("•••••• looks like a key or a token, and is not shown")));
  if (footed) { head.classList.add("pd-foot"); d.append(head); }
  return d;
}

// driftFix: an amber pill after a drifted agent's name (its config was
// rewritten since magpie set it) that sets magpie's settings again; what is
// off is its tooltip. With the config right but its address not answering
// (#1013), or its requests through a proxy that drops them (Codex,
// Muma102kMichael on X), it explains what needs to change.
function driftFix(a, label = "Apply again") {
  const d = a.drift, f = a.fields.find((x) => x.key === d.field);
  const want = (f && optionFor(f, d.want)?.label) || d.want;
  const fix = el("button", "ag-fix");
  fix.type = "button";
  fix.title = `${t(DRIFT_WHY[d.kind] || DRIFT_WHY.unwired, { agent: a.name, model: want })}\n${tNotice(d.detail)}`;
  const explain = d.kind === "unreachable" || d.kind === "proxied";
  if (explain) label = "How to fix";
  fix.setAttribute("aria-label", t(label));
  fix.append(svg(explain ? INFO_I : REAPPLY, 11, 1.8), el("span", "", t(label)));
  fix.onclick = (e) => {
    e.stopPropagation();
    if (explain) explainDrift(a);
    else reapplyAgent(a, fix);
  };
  return fix;
}

// explainDrift: what has to listen at an address an agent can't reach
// magpie by, or let it through a proxy — too long for the status line, so a
// dialog of its own. Until it is fixed, Disconnect puts the agent's config
// back as it was, one click away.
function explainDrift(a) {
  const ed = el("div", "editor");
  const head = el("div", "ehead");
  head.append(el("b", "", t(DRIFT_WHY[a.drift.kind] || DRIFT_WHY.unreachable, { agent: a.name })));
  ed.append(head);
  ed.append(el("p", "lib-confirm drift-why", tNotice(a.drift.detail)));
  const bar = el("div", "bar");
  const ok = el("button", "text primary", t("OK"));
  ok.onclick = cancelAsk;
  bar.append(el("span", "grow"));
  if (a.wired) {
    const off = el("button", "text drift-off", t("Disconnect from magpie"));
    off.title = t(DISCONNECT_TIP, { agent: a.name });
    off.onclick = (e) => { e.stopPropagation(); closeConfirmAsk(); askDisconnect(a); };
    bar.append(off);
  }
  bar.append(ok);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  ok.focus(NO_SCROLL);
}

const DRIFT_WHY = {
  unwired: "{agent} no longer goes through magpie — its config was changed",
  replaced: "{agent} was switched off {model} outside magpie",
  bypassed: "{agent} was used without going through magpie — restart it after applying",
  unreachable: "{agent} is set up, but nothing answers at the address it reaches magpie by",
  proxied: "{agent} reaches magpie through a proxy that doesn't pass its requests on",
};

// an i in a circle: the pill that explains rather than acts
const INFO_I = "M8 14.5a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM8 7.25V11M8 5v.01";

const REAPPLY = "M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2.5v3.25h-3.25";

// An unplugged plug: the agent taken off magpie.
const UNPLUG = "M6 2v3M10 2v3M4.5 5h7v2.5a3.5 3.5 0 0 1-7 0zM8 11v3M2 2l12 12";
const DISCONNECT_TIP = "Take magpie's endpoint, key and models out of {agent}'s config, restoring its own";

// an agent is connected with a switch (agent.Connect), off takes out what magpie wrote
// the field magpie is picked in: the first, or Gemini CLI's model, its
// first being how it signs in
const connectField = (a) => a.fields.find((f) => f.options.some((o) => o.ref)) || a.fields.find((f) => f.options.some((o) => o.value === "magpie"));
// connectable: magpie has models for it — in its pickers, or every one
// hidden from its lists, which leave its pickers but not the way back (#356)
function connectable(a) {
  return !a.import && (!!connectField(a) || !!a.models?.listed);
}

// arranged: the agents' order and who is hidden, as the server answered
const arranged = (s) => { state.settings = { ...state.settings, agentOrder: s.agentOrder || [], agentsHidden: s.agentsHidden || [], agentsShown: s.agentsShown || [] }; };
// noneLeft: every model taken out of a's list, said as its list opens
const noneLeft = (a) => status(t("None of magpie's models is left in {agent}'s model list: pick one, then connect {agent}", { agent: a.name }), "err");
// PICKS_IN is where an agent picks a model itself, for the words under it.
const PICKS_IN = { pi: "/model" };

function connectSaid(a) {
  if (!a.wired) return t("Not connected · {agent} uses its own settings", { agent: a.name });
  if (menuFromList(a)) return t("Connected · {n} models in {agent}'s model menu", { n: a.models.shown, agent: a.name });
  const at = PICKS_IN[a.id];
  return at ? t("Connected · pick magpie's models with {cmd} in {agent}", { cmd: at, agent: a.name }) : t("Connected · magpie's models are in {agent}'s model list", { agent: a.name });
}

// connectedSaid: what the switch connected an agent on, and why (#726:
// switched on, Codex kept its last pick, Claude Code started on a Sonnet
// through magpie and Antigravity on some model, with nothing to say why).
// c is agent.Connection: how the model was chosen.
const CONN_WAS = "{agent} is connected to magpie · on {model} through magpie, the model it was on";
const CONNECTED_HOW = {
  again: "{agent} is connected to magpie · back on {model}, what it was on when it was switched off",
  same: CONN_WAS,
  alike: CONN_WAS,
  default: "{agent} is connected to magpie · on {model} through magpie: it had no model set, so the first of its own",
  first: "{agent} is connected to magpie · on {model} through magpie: magpie doesn't serve the model it was on",
  remote: "{agent} is connected to magpie · on {model}, as on the remote magpie",
};
function connectedSaid(a, c) {
  const plain = t("{agent} is connected to magpie", { agent: a.name });
  if (a.native && c?.how === "joined") return plain;
  if (c?.how === "joined") return t("{agent} is connected to magpie · it stays on its own last pick; magpie's models join its {cmd}", { agent: a.name, cmd: PICKS_IN[a.id] || "/model" });
  const now = state.agents.find((x) => x.id === a.id);
  const f = now && startField(now);
  const model = f?.value ? optionFor(f, f.value)?.label || f.value : "";
  return CONNECTED_HOW[c?.how] && model ? t(CONNECTED_HOW[c.how], { agent: a.name, model }) : plain;
}

// menuOf: b opens a menu, closed now
const menuOf = (b) => (b.setAttribute("aria-haspopup", "menu"), b.setAttribute("aria-expanded", "false"));
// libSwitch: a lib-switch button, on or not, named label
function libSwitch(cls, on, label) {
  const b = el("button", "lib-switch " + cls + (on ? " on" : ""));
  b.type = "button";
  b.setAttribute("role", "switch");
  b.setAttribute("aria-checked", String(!!on));
  if (label) b.setAttribute("aria-label", label);
  b.append(el("i"));
  return b;
}
function connectSwitch(a) {
  const s = libSwitch("ag-conn", a.wired, t("Connect {agent} to magpie", { agent: a.name }));
  s.title = a.wired ? t("Connected · switch off to put back what {agent} had before magpie", { agent: a.name }) : t("Switch on and {agent}'s model list gets magpie's models", { agent: a.name });
  // the list opened from a failed connect, drawn again while it is open
  if (!a.wired) holdAgentModels(a, s);
  s.onclick = async (e) => {
    e.stopPropagation();
    if (a.wired) { askDisconnect(a); return; }
    if (s.disabled) return;
    s.disabled = true;
    s.classList.add("on");
    try {
      state = await api("agents/connect/" + a.id, {});
      renderAgents();
      const msg = connectedSaid(a, state.connected);
      saidOk(msg, msg !== t("{agent} is connected to magpie", { agent: a.name }) ? 7000 : undefined);
    } catch (err) {
      s.disabled = false;
      s.classList.remove("on");
      // every model taken out of its list: the Pick that puts one back is
      // in a connected agent's row only, so its list opens here (塔哥 on
      // Discord: Grok Build, all hidden, then switched off, couldn't be
      // connected again)
      if (err.code === "all_hidden") {
        noneLeft(a);
        openAgentModels(a, s, e);
        return;
      }
      status(t(err.message), "err");
    }
  };
  return s;
}

// ---------- 「接入」 in the window: does the agent go through magpie ----------

const listsMenu = (a) => !!a.menu;
const menuFromList = (a) => listsMenu(a) && a.wired && !!a.models;

// menuSaid: the models such an agent lists, as its list's ticks are (NG_shiyu on X)
function menuSaid(c) {
  if (!c.shown) return t("No models");
  if (c.shown >= c.listed) return t("All {n} models", { n: c.listed });
  const names = c.names || [];
  if (c.shown <= 2 && names.length >= c.shown) return names.slice(0, c.shown).join(", ");
  return t("Showing {shown} / {listed} models", { shown: c.shown, listed: c.listed });
}

// menuButton: where the model picker stands in another agent's row, the
// models its own menu lists, several picked at once (openAgentModels)
function menuButton(a, cls = "ag-start") {
  const b = el("button", "field ag-menu " + cls);
  b.type = "button";
  b.dataset.key = "models";
  fillMenuButton(b, a);
  b.onclick = (ev) => openAgentModels(a, b, ev);
  holdAgentModels(a, b);
  return b;
}
function fillMenuButton(b, a) {
  const c = a.models;
  const k = b.querySelector(":scope > .k");
  b.replaceChildren(...(k ? [k] : []));
  b.append(icon("magpie"));
  b.append(el("span", "v" + (c.shown ? "" : " empty"), menuSaid(c)));
  b.append(el("span", "chev", svg(CHEV, 11, 1.7)));
  const pick = t("Pick which models {agent} lists", { agent: a.name });
  b.title = pick + "\n" + t("{agent} reads its model list as it starts: quit and reopen it after a change", { agent: a.name });
  b.setAttribute("aria-label", pick + ": " + menuSaid(c));
}

let agentExpanded = null; // the connected agent opened in the window
let agentExpandRequest = 0; // a later click supersedes a settings read or closing animation
const staleSeen = {}; // agent id → the running copies the reader was told of
const previews = {}; // agent id → its disconnect preview, as last read

const anyMagpieModels = () => state.agents.some((a) => connectField(a)?.options.some((o) => o.ref));

// connectKind: "ok", "empty", "no", "link" (Cindy) or "" (the row as it was)
function connectKind(a) {
  if (a.cliMissing) return "no";
  if (a.import) return "link";
  if (connectable(a)) return "ok";
  if (a.fields.length && !anyMagpieModels()) return "empty";
  return "";
}

// the models it lists the reader hasn't seen yet: counted once, said in
// bold for a while, then counted as seen
const SEEN_KEY = "magpie.agentModelsSeen";
let seenTimer = null;
function newModels(a) {
  if (!a.wired || !a.models) return 0;
  let seen = {};
  try { seen = JSON.parse(localStorage.getItem(SEEN_KEY) || "{}") || {}; } catch { /* none kept */ }
  const was = seen[a.id], now = a.models.shown;
  const keep = () => { try { seen[a.id] = now; localStorage.setItem(SEEN_KEY, JSON.stringify(seen)); } catch { /* not kept */ } };
  if (was === undefined || now <= was) { if (was !== now) keep(); return 0; }
  clearTimeout(seenTimer);
  seenTimer = setTimeout(() => { keep(); renderAgents(); }, 12000);
  return now - was;
}

const staleNow = (a) => a.wired && a.stale > 0 && staleSeen[a.id] !== a.stale;
// a copy left on the old list (agent.StaleCopy's kind), and its reopen
const STALE_HOW = {
  app: ["The {agent} app, started {when}: closing its window keeps it running. Quit it with {cmd} and open it again.", "⌘Q"],
  ide: ["{agent} in an editor (VS Code, Cursor…), started {when}: reload that editor's window."],
  // another app's own Codex (Agents Anywhere's), named by that app
  embedded: ["{app}'s own {agent}, started {when}: quit {app} and open it again."],
  cli: ["A {agent} in a terminal, started {when}: quit it and start it again."],
};

// the folded row's words for one kind of copy left; more are counted (#1374)
const STALE_SHORT = {
  app: "Connected · quit and reopen the {agent} app",
  ide: "Connected · reload the editor's window",
  embedded: "Connected · reopen {app}",
  cli: "Connected · restart {agent} in the terminal",
};
function staleSaid(a) {
  const copies = a.staleCopies || [];
  if (!copies.length || copies.some((c) => !STALE_HOW[c.kind])) return { text: t("Connected · takes effect once {agent} is reopened", { agent: a.name }) };
  // each copy whole, with its start, for the hover where the words are cut
  const title = copies.map((c) => t(STALE_HOW[c.kind][0], { agent: a.name, when: ago(c.since), app: c.app || "" }).replace("{cmd}", STALE_HOW[c.kind][1] || "")).join("\n");
  const kinds = new Set(copies.map((c) => c.kind + "\0" + (c.app || "")));
  if (kinds.size > 1) return { text: t("Connected · {n} copies of {agent} to reopen", { n: copies.length, agent: a.name }), title };
  return { text: t(STALE_SHORT[copies[0].kind], { agent: a.name, app: copies[0].app || "" }), title };
}

// connectLine: the dot and the words under an agent's name
function connectLine(a, kind) {
  const line = el("div", "ag-st");
  const dot = el("span", "ag-dot");
  const words = el("span", "ag-st-t");
  line.append(dot, words);
  const say = (s, cls) => { words.textContent = s; if (cls) line.classList.add(cls); };
  // the reason wraps, never cut short: it is the row's only words
  if (kind === "no") { say(t("CLI not found"), "why"); return line; }
  if (kind === "link") {
    if (a.added == null) say(t("Opens {name} to add magpie as a provider — confirm it there", { name: a.name }));
    else if (a.added) say(t("Added · magpie is a provider in {agent}", { agent: a.name }), "on");
    else say(t("Not added · {agent} asks to add magpie when its link opens", { agent: a.name }));
    return line;
  }
  if (kind === "empty") { say(t("Add a key or a subscription first; then there are models to connect")); return line; }
  if (!a.wired && a.native && a.native.provider !== "disconnected") {
    say(t(a.native.detail), "bad");
    if (a.native.provider === "invalid") line.append(driftFix(a, "Reconnect"));
    return line;
  }
  if (!a.wired) {
    const src = a.source || "";
    if (src === "key") say(t("Not connected · now on an API key of its own"));
    else if (src.startsWith("providers:")) {
      const n = src.slice(10);
      say(t(n === "1" ? "Not connected · now has 1 provider of its own" : "Not connected · now has {n} providers of its own", { n }));
    }
    else say(t("Not connected · {agent} uses its own settings", { agent: a.name }));
    return line;
  }
  if (a.native) {
    say(connectSaid(a), "on");
    return line;
  }
  if (a.drift) {
    say(t(DRIFT_WHY[a.drift.kind] || DRIFT_WHY.unwired, { agent: a.name, model: a.drift.want }), "bad");
    words.title = tNotice(a.drift.detail) || "";
    line.append(driftFix(a, "Reconnect"));
    return line;
  }
  line.classList.add("on");
  if (staleNow(a)) {
    const { text, title } = staleSaid(a);
    say(text, "wait");
    if (title) words.title = title;
    return line;
  }
  const fresh = newModels(a);
  if (fresh) {
    const [pre, post] = t("Connected · {n} models · {new} show in new {agent} sessions", { n: a.models.shown, agent: a.name }).split("{new}");
    words.append(pre, el("b", "", t("{n} new", { n: fresh })), post || "");
    return line;
  }
  const at = PICKS_IN[a.id];
  if (menuFromList(a)) say(connectSaid(a));
  else if (at && a.models) say(t("Connected · {n} models in {agent}'s {cmd}", { n: a.models.shown, agent: a.name, cmd: at }));
  else say(connectSaid(a));
  return line;
}

// expandLink opens a connected agent's row, and closes it again
function expandLink(a) {
  const open = agentExpanded === a.id;
  const b = el("button", "ag-link" + (open ? " open" : ""));
  b.type = "button";
  b.setAttribute("aria-expanded", String(open));
  // it opens more than models; their count is in the status line
  b.append(el("span", "", open ? t("Collapse") : t("Details")));
  if (!open) {
    b.append(el("span", "chev", svg(CHEV_R, 10, 1.6)));
  }
  b.onclick = async (e) => {
    e.stopPropagation();
    const request = ++agentExpandRequest;
    const want = open ? null : a.id;
    const own = want && agentPrefsOf(a);
    const compact = own && own.includes("fullContextRow") && !magpieCore.agentCompactFill;
    const spd = want && speedOf(a) && !magpieCore.speedField;
    // sheet measures once: its settings are read first (#5360, chiperman)
    if ((own && (!prefs || compact)) || spd) {
      const label = [...b.childNodes];
      b.disabled = true;
      saving(b, t("Loading…"));
      try { await Promise.all([own && !prefs && loadSettings(), compact && loadAsset("agentcompact.js"), spd && loadAsset("agentspeed.js")]); }
      catch (e) { if (request === agentExpandRequest && b.isConnected) statusErr(e); return; }
      finally { b.disabled = false; doneSaving(b); b.replaceChildren(...label); }
      if (request !== agentExpandRequest || !b.isConnected || view !== "agents") return;
    }
    const shut = document.querySelector("#agents .row.agent.expanded > .ag-exp");
    agentExpanded = want;
    // the one open slides shut first, then the list is drawn again
    sheet(shut, false, () => {
      if (request !== agentExpandRequest || agentExpanded !== want) return;
      renderAgents();
      if (want) sheet(document.querySelector(`#agents .row.agent[data-id="${CSS.escape(want)}"] > .ag-exp`), true);
    });
  };
  return b;
}

// sheet slides a row's opened part open or shut, as a sheet moves on iOS:
// its height on iOS's own curve, what is in it fading in a little below
function sheet(box, open, done) {
  if (!box || !box.animate || calm()) { done?.(); return; }
  const cs = getComputedStyle(box);
  const full = { height: box.offsetHeight + "px", paddingTop: cs.paddingTop, paddingBottom: cs.paddingBottom, marginTop: cs.marginTop, marginBottom: cs.marginBottom, borderTopWidth: cs.borderTopWidth, opacity: 1 };
  const none = { height: "0px", paddingTop: "0px", paddingBottom: "0px", marginTop: "0px", marginBottom: "0px", borderTopWidth: "0px", opacity: 0 };
  const ease = "cubic-bezier(.32, .72, 0, 1)";
  box.style.overflow = "hidden";
  const run = box.animate(open ? [none, full] : [full, none], { duration: open ? 320 : 220, easing: ease, fill: open ? "none" : "forwards" });
  for (const c of box.children) c.animate(open ? [{ opacity: 0, transform: "translateY(-6px)" }, { opacity: 1, transform: "none" }] : [{ opacity: 1 }, { opacity: 0 }], { duration: open ? 280 : 150, delay: open ? 40 : 0, easing: open ? ease : "ease-out", fill: "backwards" });
  run.onfinish = () => { if (open) box.style.overflow = ""; done?.(); };
  run.oncancel = run.onfinish;
}

// startField: the field an agent's model is picked in (#1582)
function startField(a) {
  return a.fields.find((f) => f.key === "model" && f.options.length) || connectField(a);
}

// startButton picks the model an agent starts on, from the row (#834)
function startButton(a, f, fieldBtn) {
  const b = fieldBtn(f, "ag-start");
  if (!a.wired && !a.native && f.key !== "model" && !f.options.some((o) => o.direct)) {
    b.replaceChildren(el("span", "v empty", t("Pick a model")));
    b.append(el("span", "chev", svg(CHEV, 11, 1.7)));
    b.title = t("Pick one of magpie's models: {agent} is connected and starts on it", { agent: a.name });
    b.onclick = (ev) => openPicker(a, f, b, ev, (o) => !!o.ref);
  } else if (!a.wired) {
    b.title += "\n" + t("Pick one of magpie's models: {agent} is connected and starts on it", { agent: a.name });
  } else if (!f.value) {
    b.querySelector(".v").textContent = t("Its last pick");
    b.title = t("Unset, {agent} starts on its own last pick", { agent: a.name });
  }
  // Codex's is the very value its /model picks: one choice
  return b;
}

// connectRow finishes a window row that has 「接入」
function connectRow(a, row, who, { fields, extras, fieldBtn, sw, kind }) {
  // its list open, what was picked there until the state has it
  if (agentModels?.a.id === a.id && agentModels.count) a.models = agentModels.count;
  row.classList.add("conn");
  row.classList.toggle("unplugged", kind === "ok" && !a.wired);
  who.classList.add("with-models");
  who.append(connectLine(a, kind));
  // a hidden one's Show centred in the row, as its switch is (#842)
  const back = who.querySelector(":scope > .ag-show");
  if (back) row.append(back);
  // the model it starts on, beside the switch; picked, it connects (the owner)
  const start = kind === "ok" && !listsMenu(a) ? startField(a) : null;
  if (start) fields.querySelector(`:scope > [data-key="${CSS.escape(start.key)}"]`)?.remove();
  if (kind === "ok") {
    if (a.wired) {
      // a click on the row off its controls opens it, as on the Mac (NG_shiyu)
      const link = expandLink(a);
      row.append(link);
      row.onclick = (ev) => {
        if (ev.target.closest("button, a, input, label, [role], .ag-exp, .ag-handle")) return;
        if (!getSelection()?.isCollapsed) return; // words being selected
        link.click();
      };
    }
    // the square copying the command that starts it on magpie (agy), the
    // only way it takes magpie: on the row, before the model
    const launch = a.wired && fields.querySelector(".field.launch");
    if (launch) row.append(launch);
    if (start) row.append(startButton(a, start, fieldBtn));
    // Claude Desktop's: which models its own menu lists
    else if (menuFromList(a)) row.append(menuButton(a));
    row.append(sw);
  } else if (kind === "empty") {
    const add = el("button", "ag-add", t("Add a provider"));
    add.type = "button";
    add.onclick = (e) => { e.stopPropagation(); addProviderFromAgents(); };
    const off = libSwitch("ag-conn", false, t("Connect {agent} to magpie", { agent: a.name }));
    off.disabled = true;
    off.title = t("Add a key or a subscription first; then there are models to connect");
    row.append(add, off);
  } else if (kind === "link") {
    // its link where a model stands, the switch's room kept (the owner)
    const b = importButton(a);
    b.classList.add("ag-start");
    row.append(b, el("span", "ag-conn-gap"));
  } else row.append(el("span", "ag-cant", t("Can't connect")));
  if (kind === "ok" && a.wired && agentExpanded === a.id) {
    row.classList.add("expanded");
    // the speed its model goes at, beside Effort under New sessions
    fields.append(speedLazy(a));
    row.append(connectPanel(a, { fields: fields.querySelector(".field") ? fields : null, extras, fieldBtn }));
  }
}

let panelAccts = null;

// the panel's list for it and the Usage tab's: the kept one, a fresh read
// only with none kept, one read at a time
async function panelAccounts() {
  if (!panelSeveral()) return;
  const s = await (panelAccounts.p ||= api("providers?last=1").then((s) => s || api("providers")).catch(() => null).finally(() => panelAccounts.p = null));
  const key = (l) => JSON.stringify(l?.providers?.filter((p) => p.account).map((p) => [p.id, p.account, p.switchOnly, p.keepLoginAs]));
  if (!s || panelAccts === s || key(s) === key(panelAccts)) return;
  panelAccts = s;
  renderAgents();
  renderPanelQuota(true);
}

function panelSeveral() {
  const seen = new Set();
  return (quotas || []).some((q) => q.user && !q.balance && (seen.has(q.provider) || !seen.add(q.provider)));
}

// agentsLead: above the window's list, what 「接入」 does, said once
function agentsLead(list) {
  let lead = $("#agentsLead");
  if (!lead) {
    lead = el("div", "ag-lead");
    lead.id = "agentsLead";
    list.before(lead);
  }
  lead.replaceChildren();
  // a new user's first view: the Get started card in the welcome's place,
  // in the panel as in the window
  const g = guideShown();
  lead.classList.toggle("guiding", !!g);
  if (g) {
    lead.hidden = false;
    lead.classList.remove("welcome");
    lead.append(guideCard(g));
    return;
  }
  const kinds = mode === "panel" ? [] : state.agents.map(connectKind);
  lead.hidden = !kinds.some((k) => k === "ok" || k === "empty");
  if (lead.hidden) return;
  const first = !state.agents.some((a) => a.wired);
  lead.classList.toggle("welcome", first);
  if (!first) {
    const [pre, post] = t("Switch an agent on and the models you set up in magpie show up as the {magpie} provider in its own model list; or pick its model right here.").split("{magpie}");
    lead.append(pre, el("b", "", "magpie"), post || "");
    return;
  }
  lead.append(el("b", "ag-lead-h", t("Let your agents use the models you set up in magpie")));
  lead.append(el("p", "", t("Switch an agent on and your models show up as the magpie provider in its own model list, to change in the agent. Or pick a model right here: the agent is connected and starts on it. Switch it off and it goes back to how it was.")));
  if (!anyMagpieModels()) {
    const add = el("button", "text primary", t("Add a provider"));
    add.type = "button";
    add.onclick = () => addProviderFromAgents();
    lead.append(add);
  }
}

// ---------- Get started (wangye1644294 on X): three steps, each ticked from what is so ----------

// the templates offered as a starter, most harmless first: each behind
// the other changes no model the agent asked for until one fails
const GUIDE_TEMPLATES = ["steady", "thrifty", "smart"];
const GUIDE_TEMPLATE_NAMES = { smart: "Hard to strong, easy to cheap", thrifty: "Cheap first", steady: "Never stuck" };
const GUIDE_TEMPLATE_SAYS = {
  smart: "A hard task goes to the strongest model, an easy one and compaction to a cheap one",
  thrifty: "A cheap model first; the strongest for high reasoning, or when the cheap ones fail",
  steady: "The strongest model of each provider, each behind the other: one down doesn't stop the agent",
};
const GUIDE_X = "M4.5 4.5l7 7M11.5 4.5l-7 7";
const GUIDE_CHIPS = 6; // agents named on the card; the rest are in the list under it
// guideGroups: /api/groups as the card last read it, and for which served
// count, read again when the models change or a group is added
let guideGroups = null, guideGroupsFor = null, guideGroupsBusy = false;
let guideBusy = ""; // what the card is doing: "hide", "template", an agent's id

// guideShown: the steps' state when the card is to be shown, else null
function guideShown() {
  if (gatewayMode || !state || state.settings?.guideHidden) return null;
  const source = (state.served || 0) > 0 || anyMagpieModels();
  const agent = state.agents.some((a) => a.wired);
  if (source && agent) return null;
  const own = guideGroups?.groups?.filter((x) => !x.auto) || [];
  return { source, agent, routing: own.length > 0, own };
}

function guideStep(n, done, title, say) {
  const li = el("li", "guide-step" + (done ? " done" : ""));
  const tick = el("span", "guide-tick");
  tick.setAttribute("aria-hidden", "true");
  if (done) tick.append(svg(CHECK, 12, 2));
  else tick.textContent = String(n);
  const body = el("div", "guide-body");
  const h = el("b", "guide-title", title);
  body.append(h);
  if (say) body.append(el("span", "guide-say", say));
  li.append(tick, body);
  li.setAttribute("aria-label", (done ? t("Done") + ": " : "") + title);
  return { li, body };
}

function guideCard(g) {
  const card = el("section", "guide");
  card.setAttribute("aria-label", t("Get started"));
  const head = el("div", "guide-head");
  const steps = [g.source, g.agent];
  head.append(el("b", "guide-h", t("Get started")), el("span", "guide-n", t("{n} of {m} done", { n: steps.filter(Boolean).length, m: steps.length })));
  const x = el("button", "guide-x");
  x.type = "button";
  x.title = t("Hide Get started");
  x.setAttribute("aria-label", x.title);
  x.append(svg(GUIDE_X, 12, 1.6));
  x.disabled = guideBusy === "hide";
  x.onclick = (e) => { e.stopPropagation(); hideGuide(); };
  head.append(x);
  card.append(head);
  const list = el("ol", "guide-steps");

  // 1: a model source
  const one = guideStep(1, g.source, t("Add a model source"),
    g.source ? t("{n} models ready to use", { n: state.served || 0 }) : t("A subscription you already pay for, a provider, or an API key"));
  one.li.dataset.step = "source";
  if (!g.source) {
    const add = el("button", "text primary guide-go", t("Add a provider"));
    add.type = "button";
    add.onclick = (e) => {
      e.stopPropagation();
      if (mode === "window") addProviderFromAgents();
      else api("window/main?view=providers", {}).catch(statusErr);
    };
    one.body.append(add);
  }
  list.append(one.li);

  // 2: an agent, those found here named, each connected in a click
  const found = state.agents.filter((a) => connectKind(a) === "ok" || connectKind(a) === "empty");
  const two = guideStep(2, g.agent, t("Connect an agent"),
    g.agent ? "" : found.length ? t("magpie found these on this computer. Click one to connect it:") : t("Install Pi or enable an Agent plugin to get started."));
  two.li.dataset.step = "agent";
  if (!g.agent && found.length) {
    const chips = el("div", "guide-agents");
    for (const a of found.slice(0, GUIDE_CHIPS)) {
      const b = el("button", "guide-agent");
      b.type = "button";
      b.dataset.id = a.id;
      b.append(icon(a.icon), el("span", "", a.name));
      const ready = connectKind(a) === "ok";
      b.disabled = !ready || !!guideBusy;
      b.classList.toggle("busy", guideBusy === a.id);
      b.title = ready ? t("Switch on and {agent}'s model list gets magpie's models", { agent: a.name }) : t("Add a key or a subscription first; then there are models to connect");
      b.onclick = (e) => { e.stopPropagation(); guideConnect(a, e); };
      chips.append(b);
    }
    if (found.length > GUIDE_CHIPS) chips.append(el("span", "guide-more", t("+{n} more below", { n: found.length - GUIDE_CHIPS })));
    two.body.append(chips);
  }
  list.append(two.li);

  // 3, optional: a routing group of the user's own models
  const three = guideStep(3, g.routing, t("Set up routing (optional)"),
    g.routing ? g.own.map((x) => x.name || x.id).join(", ") : t("A routing group sends each request to the right model, and to the next one when a model fails"));
  three.li.dataset.step = "routing";
  three.li.dataset.feature = "routing groups";
  three.li.classList.add("optional");
  if (!g.routing && g.source) {
    guideLoadGroups();
    const acts = el("div", "guide-acts");
    const tp = GUIDE_TEMPLATES.map((k) => guideGroups?.templates?.find((x) => x.kind === k && !x.need && x.group?.members?.length)).find(Boolean);
    if (tp) {
      const name = t(GUIDE_TEMPLATE_NAMES[tp.kind] || tp.group.name);
      const add = el("button", "text primary guide-go guide-tpl", t("Add “{name}”", { name }));
      add.type = "button";
      add.dataset.kind = tp.kind;
      add.title = t(GUIDE_TEMPLATE_SAYS[tp.kind] || "") + "\n" + tp.group.members.join(" → ");
      add.disabled = !!guideBusy;
      add.onclick = (e) => { e.stopPropagation(); guideTemplate(tp, name); };
      acts.append(add);
    }
    const open = el("button", "text guide-open", t("Open routing groups"));
    open.type = "button";
    open.dataset.feature = "routing";
    open.onclick = (e) => {
      e.stopPropagation();
      if (mode === "window") show("groups");
      else api("window/main?view=groups", {}).catch(statusErr);
    };
    acts.append(open);
    three.body.append(acts);
    if (tp) three.body.append(el("span", "guide-say guide-tpl-say", t(GUIDE_TEMPLATE_SAYS[tp.kind] || "")));
  }
  list.append(three.li);
  card.append(list);
  return card;
}

// guideLoadGroups reads the groups and templates for step 3, once for
// each count of models served, and draws the card again with them
function guideLoadGroups(again) {
  const key = String(state.served || 0);
  if (guideGroupsBusy || (!again && guideGroupsFor === key)) return;
  guideGroupsBusy = true;
  guideGroupsFor = key;
  api("groups").then((gs) => { guideGroups = gs; }, () => { /* the step links to Routing still */ })
    .finally(() => { guideGroupsBusy = false; if (view === "agents" || mode === "panel") guideRedraw(); });
}

// guideRedraw draws the lead again, and the panel to its height
function guideRedraw() {
  const list = $("#agents");
  if (!list || !state) return;
  agentsLead(list);
  fit();
}

async function guideConnect(a, ev) {
  if (guideBusy) return;
  guideBusy = a.id;
  guideRedraw();
  try {
    state = await api("agents/connect/" + a.id, {});
    guideBusy = "";
    renderAgents();
    const msg = connectedSaid(a, state.connected);
    saidOk(msg, 7000);
  } catch (err) {
    guideBusy = "";
    guideRedraw();
    // every model taken out of its list: its list opens at its chip, as
    // at the row's switch (connectSwitch)
    const chip = err.code === "all_hidden" && document.querySelector(`.guide-agent[data-id="${CSS.escape(a.id)}"]`);
    if (chip) {
      noneLeft(a);
      openAgentModels(a, chip, ev);
      return;
    }
    status(t(err.message), "err");
  }
}

async function guideTemplate(tp, name) {
  if (guideBusy) return;
  guideBusy = "template";
  guideRedraw();
  try {
    guideGroups = await api("groups/template", { kind: tp.kind, name });
    guideBusy = "";
    status(t("Added {name}", { name }), "ok");
    // the agents' pickers list the new group
    state = await api("state");
    renderAgents();
  } catch (err) {
    guideBusy = "";
    guideRedraw();
    status(t(err.message), "err");
  }
}

async function hideGuide() {
  if (guideBusy) return;
  guideBusy = "hide";
  guideRedraw();
  try {
    prefs = await writingPrefs(api("settings/guide", { hidden: true }));
    state.settings = prefs;
    guideBusy = "";
    renderAgents();
    status(t("Get started hidden; Settings › General brings it back"), "ok");
  } catch (err) {
    guideBusy = "";
    guideRedraw();
    status(t(err.message), "err");
  }
}

async function addProviderFromAgents() {
  if (!await show("providers")) return;
  // the list not read yet (the page's first opening): clicked before it is
  // in, the button drew a list of nothing and threw; read, an empty list
  // opens the sheet itself
  if (!providers) { try { await loadProviders(); } catch { return; } }
  if (!adding) $("#addProvider")?.click();
}

// connectPanel: a connected agent's row, opened
function connectPanel(a, { fields, fieldBtn }) {
  const box = el("div", "ag-exp");
  const settings = el("div", "ag-settings");
  box.append(settings);
  box.onclick = (e) => e.stopPropagation();
  const kv = (k, ...v) => {
    const r = el("div", "ag-kv");
    const val = el("div", "ag-v");
    val.append(...v);
    r.append(el("div", "ag-k", k), val);
    settings.append(r);
    return val;
  };
  const line = (...parts) => {
    const l = el("div", "ag-vl");
    l.append(...parts);
    return l;
  };
  const code = (s) => el("code", "ag-code", s);
  // where it picks, and when the copies running take it
  const at = PICKS_IN[a.id];
  if (at) {
    const parts = [];
    // the command in the words as code, wherever the language puts it
    const said = (s, cmd) => { const [pre, post] = t(s, { agent: a.name }).split("{cmd}"); return line(pre, code(cmd), post || ""); };
    parts.push(said("Pick any model in {agent}'s {cmd}.", at));
    if (staleNow(a)) {
      const w = line();
      w.classList.add("ag-warn");
      w.append(el("span", "ag-dot"), el("span", "", t(a.stale === 1 ? "1 running {agent} still has the old list" : "{n} running {agent} still have the old list", { n: a.stale, agent: a.name })));
      const later = el("button", "ag-quiet", t("Got it"));
      later.type = "button";
      later.onclick = () => { staleSeen[a.id] = a.stale; renderAgents(); };
      w.append(later);
      parts.push(w);
      // which copy is left, and how it is reopened
      for (const c of a.staleCopies || []) {
        const how = STALE_HOW[c.kind];
        if (!how) continue;
        const [pre, post] = t(how[0], { agent: a.name, when: ago(c.since), app: c.app || "" }).split("{cmd}");
        const l = line(pre, ...(how[1] ? [code(how[1]), post || ""] : []));
        l.classList.add("ag-stale-copy");
        parts.push(l);
      }
    }
    kv(t("In {agent}", { agent: a.name }), ...parts);
  } else if (menuFromList(a)) {
    kv(t("In {agent}", { agent: a.name }), line(t("{agent}'s model menu lists the models picked here; switch among them there. It reads the list as it starts: quit and reopen it after a change.", { agent: a.name })));
  }
  // Hermes' other profiles, each on its own model: lines of the one Hermes
  // row, which has no row per profile (geekbb on X), yet each profile's model
  // is still picked here (Norethcy on X: v0.1.4022 lost them)
  const bots = a.fields.filter(hermesBot);
  if (bots[0]) kv(t("Other profiles"), ...bots.map((f) => line(el("span", "ag-tier", f.label), fieldBtn(f, "ag-pick"), el("span", "ag-hint", "hermes -p " + f.key.slice(8)))));
  // which of magpie's models it lists, by whose they are
  if (a.models) {
    const chips = line();
    chips.classList.add("ag-chips");
    for (const g of a.models.by || []) {
      const c = el("span", "ag-chip");
      if (g.icons?.length) c.append(optionIcon({ icons: g.icons }));
      else if (g.icon) c.append(icon(g.icon));
      c.append(el("span", "", g.name === ROUTING_GROUPS ? t(g.name) : g.name), el("span", "n", String(g.n)));
      chips.append(c);
    }
    const hidden = a.models.listed - a.models.shown;
    if (hidden > 0) chips.append(el("span", "ag-hint", t("{n} hidden", { n: hidden })));
    const pick = el("button", "ag-quiet");
    pick.type = "button";
    pick.append(el("span", "", t("Pick")));
    pick.append(el("span", "chev", svg(CHEV_R, 10, 1.6)));
    pick.onclick = (ev) => openAgentModels(a, pick, ev);
    holdAgentModels(a, pick);
    chips.append(pick);
    kv(t("Model list"), chips);
    // its own Provider in model names, over Settings' (KillTry27355 on X);
    // an agent whose list doesn't take magpie's names has none
    if (!a.noNames) { const v = kv(t("Provider in model names")), put = () => v.append(line(magpieCore.agentSuffixPick(a))); magpieCore.agentSuffixPick ? put() : loadAsset("agentsuffix.js").then(put, () => {}); }
  }
  // which API magpie's models are asked on, in the app's menu; an api
  // typed in its file by hand shows as it is (xiaomanweiman on X)
  const f = a.fields.find(protocolField);
  if (f?.options.length) {
    const b = el("button", "field ag-pick ag-protocol"), c = el("span", "chev");
    b.append(el("span", "v" + (f.value ? "" : " empty"), t(optionFor(f, f.value)?.label || f.value)), c);
    c.append(svg(CHEV, 11, 1.7));
    b.dataset.key = f.key;
    b.onclick = (ev) => openPicker(a, f, b, ev);
    kv(t("Protocol"), line(b));
  }
  // what a new session starts on: optional, the agent's own last pick
  // unset; Codex's is the very value its /model picks, so one choice
  // the model it starts on is on the row; what goes with it here
  if (fields) {
    // each setting named, as the tray panel's opened rows name them
    for (const b of fields.querySelectorAll(":scope > .field")) {
      const f = a.fields.find((x) => x.key === b.dataset.key);
      if (f && !b.querySelector(":scope > .k")) b.prepend(el("span", "k", t(f.label)));
    }
    kv(t("New sessions"), line(fields));
  }
  if (a.native) for (const [key, detail] of Object.entries(a.native.fields || {})) {
    if (detail.detail) { const f = a.fields.find((x) => x.key === key); kv(t(f?.label || key), line(t(detail.detail))); }
  }
  // its own settings (agentPrefRows), shown once read
  const own = agentPrefsOf(a);
  if (own) {
    const list = el("div", "list prefs ag-prefs");
    homeAgentPrefRows();
    list.append(...own.map((id) => $("#" + id)));
    if (a.telemetry) list.append(telemetryRow(a));
    kv(t("Settings"), list);
    agentCompactIn(list, own, a);
    if (!prefs) {
      list.hidden = true;
      loadSettings().then(() => { list.hidden = false; }, statusErr);
    }
  }
  if (a.launch) {
    const cp = el("button", "ag-quiet", t("Copy"));
    cp.type = "button";
    cp.onclick = () => copy(a.launch, t("Launch command"), null, t("Copied — run it to start {name} on magpie", { name: a.name }));
    // a function magpie gave the user's shells starts it (agy): typed in a
    // new terminal; the command is for one open before
    if (a.typed) {
      kv(t("Start it with"), line(code(a.typed), el("span", "ag-hint", t("in a new terminal"))));
      kv(t("In a terminal open now"), line(code(a.launch), cp));
    } else kv(t("Start it with"), line(code(a.launch), cp));
  }
  // the files magpie changed, and the way back
  const foot = el("div", "ag-foot");
  const files = el("span", "ag-files");
  const view = el("button", "ag-quiet");
  view.type = "button";
  view.hidden = true;
  const diff = el("div", "ag-diff-box");
  diff.hidden = true;
  view.onclick = () => {
    diff.hidden = !diff.hidden;
    view.firstChild.textContent = diff.hidden ? t("View") : t("Hide changes");
    view.classList.toggle("open", !diff.hidden);
  };
  view.append(el("span", "", t("View")));
  view.append(el("span", "chev", svg(CHEV_R, 10, 1.6)));
  const off = el("button", "ag-quiet red", t("Disconnect and restore"));
  off.type = "button";
  off.onclick = () => askDisconnect(a);
  foot.append(files, view, el("span", "grow"), off);
  box.append(foot, diff);
  const fill = (changes) => {
    if (!changes?.length) return;
    files.replaceChildren(t("Changed "));
    changes.forEach((c, i) => {
      if (i) files.append(" · ");
      files.append(el("span", "ag-path", i ? c.path.split("/").pop() : c.path));
    });
    view.hidden = false;
    diff.replaceChildren(changesList(changes));
  };
  if (previews[a.id]) fill(previews[a.id]);
  loadPreview(a).then((preview) => fill(preview.changes), () => {});
  return box;
}

async function loadPreview(a) {
  const r = await api("agents/preview/" + a.id);
  if (r?.error) throw new Error(r.error);
  previews[a.id] = r?.changes || [];
  return { changes: previews[a.id], revision: typeof r?.revision === "string" ? r.revision : "" };
}

// changesList: what connecting changed (− old, + new), or with back
// what disconnecting does
function changesList(changes, back) {
  const box = el("div", "ag-diff");
  for (const c of changes) {
    const f = el("div", "ag-diff-file");
    const h = el("div", "ag-diff-path"), gone = !c.removed == !back;
    h.append(el("span", "", c.path));
    if (c.removed || c.created) h.append(el("span", gone ? "ag-tag del" : "ag-tag", t(gone ? "Deleted" : "Created")));
    f.append(h);
    const line = (l) => {
      const op = back ? (l.op == "-" ? "del" : "back") : l.op == "+" ? "add" : "old";
      // the indent shows where it was, and isn't struck through
      const r = el("div", "ag-diff-line " + op), code = el("code"), ind = l.text.match(/^\s*/)[0];
      code.append(el("span", "ind", ind), el("span", "t", l.text.slice(ind.length)));
      r.append(el("span", "op", op == "back" ? "↺" : op == "add" ? "+" : "−"), code);
      if (op == "back") r.append(el("span", "ag-tag", t("value before connecting")));
      if (back && l.was) r.title = t("Now: {line}", { line: l.was });
      return r;
    };
    // a list magpie wrote whole (Claude Code's modelPicker, Codex's
    // catalog) is a few lines and the rest on asking
    const lines = (c.lines || []).flatMap((l) => back ? l : l.op == "~" ? [{ text: l.text }, { op: "+", text: l.was }] : { op: l.op == "-" ? "+" : "", text: l.text }), FEW = 8;
    f.append(...lines.slice(0, FEW).map(line));
    if (lines.length > FEW + 2) {
      const rest = el("button", "ag-diff-more", t("{n} more lines", { n: lines.length - FEW }));
      rest.type = "button";
      rest.onclick = () => rest.replaceWith(...lines.slice(FEW).map(line));
      f.append(rest);
    } else f.append(...lines.slice(FEW).map(line));
    box.append(f);
  }
  return box;
}

// askDisconnect takes magpie out of an agent's config once asked (agent.Disconnect)
function askDisconnect(a) {
  const ed = el("div", "editor disconnect-ask");
  const head = el("div", "ehead");
  head.append(icon(a.icon), el("b", "", t("Disconnect {agent} from magpie?", { agent: a.name })));
  ed.append(head);
  ed.append(el("p", "lib-confirm", t("{agent} goes back to how it was before it was connected; these are the places put back.", { agent: a.name })));
  // what changes, line by line, read from a dry run on a copy (preview.go);
  // where none can be had, the old words
  const said = el("p", "lib-confirm", t("magpie takes its endpoint, key, models and effort out of {agent}'s config, restoring what it had. Providers and accounts stay.", { agent: a.name }));
  const body = el("div", "ag-diff-wrap");
  const show = (changes) => {
    if (changes?.length) body.replaceChildren(changesList(changes, 1));
    else body.replaceChildren(said);
  };
  if (previews[a.id]) show(previews[a.id]);
  else body.append(el("div", "ag-diff-loading", t("Reading what changes…")));
  let previewBlocked = !!a.native, revision = "", offline = false;
  loadPreview(a).then((preview) => {
    show(preview.changes);
    revision = preview.revision;
    previewBlocked = !!a.native && !revision;
    go.disabled = previewBlocked;
  }, (err) => { if (!a.native) { show(null); return; } previewBlocked = true; go.disabled = true; body.replaceChildren(el("p", "lib-confirm", t(err.message))); });
  ed.append(body, el("p", "ag-note", t("The Library's MCP servers, skills and hooks stay")));
  const bar = el("div", "bar");
  const go = el("button", "text primary danger-fill", t("Disconnect and restore"));
  go.disabled = previewBlocked;
  go.onclick = async (e) => {
    e.stopPropagation();
    if (previewBlocked) return;
    go.disabled = true;
    go.classList.add("busy");
    try {
      state = await api("agents/" + (offline ? "disconnect-offline/" : "disconnect/") + a.id, offline ? { revision } : {});
      closeConfirmAsk();
      delete previews[a.id];
      if (agentExpanded === a.id) agentExpanded = null;
      renderAgents();
      const msg = t(offline ? "Saved settings restored; magpie was removed from {agent}" : "{agent} no longer goes through magpie; its own settings are back", { agent: a.name });
      saidOk(msg);
    } catch (err) {
      go.disabled = false;
      go.classList.remove("busy");
      if (!offline && err.code === "runtime_unavailable" && err.offline === "disconnect" && revision) {
        offline = true;
        head.querySelector("b").textContent = t("Restore saved settings and remove magpie?");
        ed.querySelector(".lib-confirm").textContent = t("Restore saved settings and remove magpie without contacting Aside? Close Aside first if it is running.");
        go.textContent = t("Restore saved settings and remove magpie");
        cancel.focus(NO_SCROLL);
        return;
      }
      status(t(err.message), "err");
    }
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

async function keepAgent(a) {
  try { state = await api("agents/keep/" + a.id, {}); renderAgents(); } catch (e) { statusErr(e); }
}

// reapplyAgent writes what magpie set on the agent into its config again.
async function reapplyAgent(a, btn) {
  glyphBusy(btn, true);
  try {
    state = await api("agents/reapply/" + a.id, {});
    renderAgents();
    document.querySelector(`.agent[data-id="${CSS.escape(a.id)}"] .field`)?.classList.add("flash");
    const msg = t("{agent} goes through magpie again", { agent: a.name });
    saidOk(msg);
  } catch (e) {
    glyphBusy(btn, false);
    statusErr(e);
  }
}

// ---------- the agents' CLIs (#202) ----------
// Each agent's CLI shows its version after its name; a newer one out and its
// installer known (its updater, npm, bun, pnpm, Homebrew), a pill updates
// it. The versions come after the rows are drawn, never holding them up.

let cliInfo = {}; // agent id → { version, latest, via, command, update }
const cliBusy = new Set(); // the ones being updated now
const CLI_UP = "M8 2.5v8M4.5 7 8 10.5 11.5 7M3.5 13.5h9";
const CLI_SPIN = "M13.5 8a5.5 5.5 0 1 1-5.5-5.5";

// glyphBusy shows an icon button at work with the spinner the others turn
// (saving, a CLI's update): its glyph is put aside for the arc and comes
// back when it is done. A glyph turning on itself said nothing but that
// it was turning (a skill's update arrow went round, @wiirhan on X).
function glyphBusy(b, on) {
  const g = b?.querySelector("svg");
  if (!g) return;
  b.classList.toggle("busy", on);
  if (on) b.held ||= (g.replaceWith(svg(CLI_SPIN, g.getAttribute("width"))), g);
  else if (b.held) g.replaceWith(b.held), b.held = 0;
}

function cliTag(a) {
  const box = el("span", "ag-cli");
  // its settings are here, its CLI isn't: uninstalled, its folder left
  // behind (#843); Install another agent has it again
  if (a.cliMissing) {
    const m = el("span", "ag-missing", t("CLI not found"));
    // said as the pointer comes: Install another agent's list comes after
    // the rows
    m.title = goneSaid(a);
    m.onmouseenter = () => { m.title = goneSaid(a); };
    box.append(m);
    return box;
  }
  const c = cliInfo[a.id];
  if (!c?.version && !c?.app) return box;
  if (c.version) {
    // beside its desktop app's version, the CLI's says it is the CLI's
    const v = el("span", "ag-ver", c.app ? t("CLI {v}", { v: c.version }) : c.version);
    v.title = !c.via ? t("{agent} {v} · magpie can't tell how it was installed — update it the way you installed it", { agent: a.name, v: c.version })
      : c.update ? t("{agent} {v} is installed · {latest} is out", { agent: a.name, v: c.version, latest: c.latest })
      : t("{agent} {v} · up to date", { agent: a.name, v: c.version });
    box.append(v);
    // found in a folder magpie adds to its own PATH that a terminal's
    // doesn't have (an npm install under a Node nvm no longer uses):
    // listed though `which` finds nothing, so it says where it is
    // (悠悠哥 on Discord: Codex 0.162.1 with no codex on PATH); where the
    // row is too tight for the note, the version's tip says it
    if (c.offPath && c.path) {
      const o = el("span", "ag-missing ag-offpath", t("Not on your terminal's PATH"));
      o.title = v.title = t("magpie found {agent} {v} at {path}. That folder is one magpie looks in, but your terminal's PATH doesn't have it, so a terminal won't find {agent} there. If it was left behind by an uninstall, delete it.", { agent: a.name, v: c.version, path: c.path });
      box.append(o);
    }
  }
  if (c.update || cliBusy.has(a.id)) {
    const b = el("button", "ag-up");
    b.type = "button";
    // npm's global folder under Program Files: Windows asks first
    b.title = c.admin ? t("Updates with {cmd}, as administrator: Windows asks first", { cmd: c.command }) : t("Updates with {cmd}", { cmd: c.command });
    paintCLIButton(b, c, cliBusy.has(a.id));
    b.onclick = (e) => { e.stopPropagation(); updateCLI(a, b); };
    box.append(b);
  }
  // the desktop app (the Codex app, #1334): its version, which updates
  // itself; one connection serves the app and the CLI
  if (c.app) {
    box.classList.add("with-app");
    const v = el("span", "ag-ver ag-app", t("App {v}", { v: c.app }));
    v.title = t("The {agent} app {v}. It reads the same settings as the CLI: connecting {agent} here connects both", { agent: a.name, v: c.app });
    box.append(v);
  }
  return box;
}

function paintCLIButton(b, c, busy) {
  b.classList.toggle("busy", busy);
  b.setAttribute("aria-busy", String(busy));
  // beside its app's version, it says it updates the CLI: "Update to
  // 0.2.2-rc.1" next to "App 0.2.2-rc.2" read as a step back (roger1huh on X)
  const text = busy ? t("Updating…") : t(c.app ? "Update CLI to {v}" : "Update to {v}", { v: c.latest });
  // named even where a tight row shows only the arrow
  b.setAttribute("aria-label", text);
  b.replaceChildren(svg(busy ? CLI_SPIN : CLI_UP, 11, 1.8), el("span", "", text));
}

// paintCLI draws an agent's CLI again where it is, the row left as it is
function paintCLI(id) {
  const a = state?.agents?.find((x) => x.id === id);
  if (!a) return;
  for (const old of document.querySelectorAll(`#agents .row.agent[data-id="${CSS.escape(id)}"] .ag-cli`)) old.replaceWith(cliTag(a));
}

let cliLoading = null;
async function loadCLIs(again = 0) {
  if (mode === "panel" || cliLoading) return;
  cliLoading = (async () => {
    let r;
    try { r = await api("agents/cli"); } catch { return; } // it just isn't shown
    const next = r?.agents || {};
    const was = cliInfo;
    cliInfo = next;
    for (const id of new Set([...Object.keys(was), ...Object.keys(next)])) {
      if (JSON.stringify(was[id]) !== JSON.stringify(next[id])) paintCLI(id);
    }
    paintUpdateAll();
    // some were still being asked: they are ready in a moment
    if (r?.pending && again < 3) setTimeout(() => loadCLIs(again + 1), 4000);
  })();
  try { await cliLoading; } finally { cliLoading = null; }
}

// updateCLI updates one agent's CLI; "" when it went well, else why not.
// Quiet (Update all) leaves the saying to the caller. Each version it went
// from and to is said once (37FlowAI on X: "Pi 从 v1.0x 更新到 v1.10").
async function updateCLI(a, btn, quiet = false) {
  if (cliBusy.has(a.id)) return t("{agent} is already being updated", { agent: a.name });
  const from = cliInfo[a.id]?.version;
  cliBusy.add(a.id);
  if (btn) paintCLIButton(btn, cliInfo[a.id] || {}, true); // in place: what was clicked stays
  else paintCLI(a.id);
  paintUpdateAll();
  try {
    const c = await api("agents/cli/" + encodeURIComponent(a.id), {});
    cliInfo[a.id] = c;
    if (cliAll && quiet) cliAll.changed.push(versionChange(a.name, from, c.version));
    if (!quiet) status(from && from !== c.version ? t("{agent} updated: {from} → {v}", { agent: a.name, from, v: c.version })
      : t("{agent} updated to {v}", { agent: a.name, v: c.version }), "ok");
    return "";
  } catch (e) {
    if (!quiet) status(e.message, "err", 12000);
    cliBusy.delete(a.id);
    await loadCLIs(); // what it is now
    return e.message;
  } finally {
    cliBusy.delete(a.id);
    paintCLI(a.id);
    paintUpdateAll();
  }
}

// "Pi 1.0.9 → 1.1.0", or the name and the version now when the one before
// isn't known or is the same
const versionChange = (name, from, to) => from && to && from !== to ? `${name} ${from} → ${to}` : [name, to].filter(Boolean).join(" ");

// ---------- Update all (#727) ----------
// Two or more agents' CLIs behind: a line updates them all, one at a time
// (parallel npm installs collide); it stays until the agents are read again.

let cliAll = null; // { n, done, now, failed: [{ name, msg }], changed: ["Pi 1.0.9 → 1.1.0"] } once Update all is clicked

const updatable = () => (state?.agents || []).filter((a) => cliInfo[a.id]?.update && !cliBusy.has(a.id));

// fresh: the agents were read again, so a line with nothing to offer goes
function paintUpdateAll(fresh = false) {
  const list = $("#agents");
  if (mode === "panel" || !list) return;
  let bar = $("#agentsUpdates");
  const ups = updatable();
  const running = !!cliAll && cliAll.done < cliAll.n;
  if (!running && ups.length < 2 && (fresh || !bar)) { bar?.remove(); return; }
  if (!bar) {
    bar = el("div", "ag-updates");
    bar.id = "agentsUpdates";
    bar.setAttribute("role", "status");
    list.before(bar);
  }
  const say = el("span", "ag-updates-say");
  const parts = [say];
  bar.classList.toggle("failed", !running && !!cliAll?.failed.length);
  if (running) {
    say.textContent = t("Updating {agent}… ({i} of {n})", { agent: cliAll.now, i: cliAll.done + 1, n: cliAll.n });
    const b = el("button", "ag-up ag-up-all busy");
    b.type = "button";
    b.setAttribute("aria-busy", "true");
    b.append(svg(CLI_SPIN, 11, 1.8), el("span", "", t("Updating…")));
    parts.push(b);
  } else if (cliAll) {
    say.textContent = updatedSay();
    // one line, cut short when narrow: every change and error in full here
    say.title = [...cliAll.changed, ...cliAll.failed.map((f) => f.msg)].join("\n");
  } else {
    // what is behind now, the ones being updated by their own pill too
    const behind = (state?.agents || []).filter((a) => cliInfo[a.id]?.update || cliBusy.has(a.id));
    say.textContent = behind.length >= 2 ? t("{n} agents have updates: {names}", { n: behind.length, names: behind.map((a) => a.name).join(", ") })
      : behind.length ? t("{agent} has an update", { agent: behind[0].name })
      : t("Every agent is up to date");
  }
  if (!running && ups.length >= 2) {
    const b = el("button", "ag-up ag-up-all");
    b.type = "button";
    b.title = ups.map((a) => `${a.name}: ${cliInfo[a.id].version} → ${cliInfo[a.id].latest}`).join("\n");
    b.append(svg(CLI_UP, 11, 1.8), el("span", "", t("Update all")));
    b.onclick = (e) => { e.stopPropagation(); updateAllCLIs(); };
    parts.push(b);
  }
  bar.replaceChildren(...parts);
}

async function updateAllCLIs() {
  if (cliAll && cliAll.done < cliAll.n) return;
  const ups = updatable();
  if (!ups.length) return;
  cliAll = { n: ups.length, done: 0, now: ups[0].name, failed: [], changed: [] };
  for (const a of ups) {
    cliAll.now = a.name;
    paintUpdateAll();
    const err = await updateCLI(a, null, true);
    if (err) cliAll.failed.push({ name: a.name, msg: err });
    cliAll.done++;
  }
  paintUpdateAll();
  if (!cliAll.failed.length) status(updatedSay(), "ok");
  else status(cliAll.failed.map((f) => f.msg).join(" · "), "err", 12000);
}

// how an Update all went, with each agent's versions from and to
function updatedSay() {
  const ok = cliAll.n - cliAll.failed.length, list = cliAll.changed.join(", ");
  if (!cliAll.failed.length) return t("{n} agents updated: {list}", { n: ok, list });
  const names = cliAll.failed.map((f) => f.name).join(", ");
  return ok ? t("{ok} of {n} agents updated: {list} · {failed} didn't: {names}", { ok, n: cliAll.n, list, failed: cliAll.failed.length, names })
    : t("{ok} of {n} agents updated · {failed} didn't: {names}", { ok, n: cliAll.n, failed: cliAll.failed.length, names });
}

// ---------- installing the agents not here (#727) ----------
// Under the list, the agents magpie knows that aren't on this machine, each
// with its vendor's install commands to copy into a terminal: the vendor's

let installInfo = []; // [{ id, name, icon, commands: [{ via, command }] }]

// goneSaid: why an agent whose CLI is gone has nothing to set, and where
// it is installed again, when Install another agent knows (Hermes has no
// command there)
function goneSaid(a) {
  return installInfo.some((x) => x.id === a.id)
    ? t("{agent}'s settings are still here ({path}), but its command-line program isn't found: it may have been uninstalled. Install another agent, below the list, has its install command.", { agent: a.name, path: a.path })
    : t("{agent}'s settings are still here ({path}), but its command-line program isn't found: it may have been uninstalled. Its settings are offered here again once it is installed.", { agent: a.name, path: a.path });
}
let installsOpen = null; // null: as the list has it (open with no agents)
const VIA = { script: "Installer", powershell: "PowerShell", brew: "Homebrew", npm: "npm" };

let pluginAgents = []; // the names of the agents a suggested plugin adds, not installed

async function loadInstalls() {
  if (mode === "panel") return;
  // the plugins' agents come from the market, which may be fetched: the
  // commands aren't held for them
  api("plugins/agents").then((r) => { pluginAgents = Array.isArray(r) ? r : []; paintInstalls(); }, () => {});
  let r;
  try { r = await api("agents/install"); } catch { return; } // it just isn't shown
  installInfo = Array.isArray(r) ? r : [];
  paintInstalls();
}

// installNote: what the commands want. With no Node.js on this machine the
// server gives each npm command Node's install first (node: nvm, nvm-mac
// or winget), and the note says so, and what may still be asked for.
function installNote(items) {
  // npm's global folder is Node.js's own under Program Files (新v学员 on
  // Discord): npm install -g there wants a terminal opened as administrator
  const admin = items.flatMap((x) => x.commands).find((c) => c.admin)?.admin;
  const note = installNoteFor(items);
  return admin ? note + " " + t("npm installs into {prefix} here, which only an administrator can change: run the npm commands in a terminal opened as administrator, or first move npm's global folder to one of your own (npm config set prefix \"%APPDATA%\\npm\").", { prefix: admin }) : note;
}

function installNoteFor(items) {
  const node = items.flatMap((x) => x.commands).find((c) => c.node)?.node;
  const after = t("Run a command in a terminal, then come back: magpie lists the agent here once it is installed.");
  if (node === "winget") return t("No Node.js was found here, so the npm commands install it with winget first; run them in PowerShell. If npm isn't found after Node.js is installed, open a new terminal and run the npm install again.") + " " + after;
  if (node) {
    const s = t("No Node.js was found here, so the npm commands install it with nvm first.") + " " + after;
    return node === "nvm-mac" ? s + " " + t("On a Mac, nvm needs Xcode's Command Line Tools: if it asks for them, run xcode-select --install, then the command again.") : s;
  }
  return t("Run a command in a terminal, then come back: magpie lists the agent here once it is installed. The npm commands need Node.js (nodejs.org).");
}

function paintInstalls() {
  const list = $("#agents");
  if (mode === "panel" || !list) return;
  let box = $("#agentsInstall");
  const here = new Set((state?.agents || []).map((a) => a.id));
  // one listed above by its settings alone, its CLI gone (#843), is
  // offered again too
  const items = installInfo.filter((x) => x.missing || !here.has(x.id));
  if (!items.length && !pluginAgents.length) { box?.remove(); return; }
  if (!box) {
    box = el("section", "ag-install");
    box.id = "agentsInstall";
    list.after(box);
  }
  const open = installsOpen ?? !(state?.agents || []).length;
  const head = el("button", "ag-install-head");
  head.type = "button";
  head.setAttribute("aria-expanded", String(open));
  head.dataset.unrolls = ""; // it stays put, and its commands open beneath it
  head.append(el("span", "", t("Install another agent ({n})", { n: items.length })), el("span", "chev", svg(CHEV, 10, 1.8)));
  head.onclick = (e) => {
    e.stopPropagation();
    installsOpen = !open;
    paintInstalls();
    $("#agentsInstall .ag-install-head")?.focus(NO_SCROLL);
  };
  const parts = items.length ? [head] : [];
  if (open) {
    if (items.length) parts.push(el("p", "ag-install-note", installNote(items)));
    for (const x of items) {
      const r = el("div", "ag-install-row");
      r.dataset.id = x.id;
      const who = el("div", "ag-install-who");
      // one whose settings are left (#843) says so under its name
      const name = el("span", "ag-install-name");
      name.append(el("b", "", x.name));
      if (x.missing) {
        const m = el("span", "ag-install-missing", t("CLI not found"));
        m.title = t("{agent}'s settings are still here, but its command-line program isn't found", { agent: x.name });
        name.append(m);
      }
      who.append(icon(x.icon || x.id), name);
      const cmds = el("div", "ag-install-cmds");
      for (const c of x.commands) {
        const line = el("div", "ag-install-cmd");
        line.append(el("span", "ag-install-via", c.node ? t("Node.js + npm") : t(VIA[c.via] || c.via)), el("code", "", c.command), copyBtn(c.command, t("{agent}'s install command", { agent: x.name })));
        cmds.append(line);
      }
      r.append(who, cmds);
      parts.push(r);
    }
  }
  // the agents plugins add, installed from Plugins as every plugin is: in
  // sight with the commands folded (the owner: not folded away with them)
  if (pluginAgents.length) parts.push(pluginAgentsRow());
  box.replaceChildren(...parts);
}

function pluginAgentsRow() {
  const r = el("button", "ag-install-row ag-install-plugins");
  r.type = "button";
  const who = el("div", "ag-install-who");
  const ic = el("span", "puzzle");
  ic.append(svg(PUZZLE, 15, 1.4));
  const name = el("span", "ag-install-name");
  name.append(el("b", "", t("More in Plugins")));
  who.append(ic, name);
  const names = el("span", "ag-install-pnames", pluginAgents.join(t(", ")));
  r.append(who, names, el("span", "chev", svg(CHEV_R, 11, 1.6)));
  r.title = t("Agents magpie has no setup of its own for: install a plugin for one in the Plugins tab, and it is listed here");
  r.onclick = (e) => openPluginAgents(e);
  return r;
}

// openPluginAgents: the Plugins tab, at its Agents
async function openPluginAgents(e) {
  if (mode !== "window") { api("window/main?view=plugins", {}).catch(() => {}); return; }
  if (!await show("plugins")) return;
  magpieCore.pluginAgentsTo?.(e);
}

// ---------- the agents' order, and the ones put away ----------
// Kept in magpie's own settings (agentOrder, agentsHidden, agentsShown),
// never in an agent's files. An agent the order doesn't name — one
// installed since — follows the ordered ones, in magpie's own order.

let agentsGlide = null; // how the panel's edge moves after the next render
let panelOpenAgent = null; // the one agent row the panel has opened

// set up: a model, a provider, a role given one, not an effort or a switch;
// one with 「接入」's switch only when connected or drifted (#726).
const tweak = (f) => toggled(f) || f.key === "effort" || f.key.endsWith("_effort");
const onMagpie = (a) => !!(a.added || a.wired || a.drift);
// one whose only control is its launch command (Cursor Private Inference)
// has nothing set to tell by, and stays up while it is there
// one whose CLI is gone has nothing to set, and stays up only while
// it is connected, to be disconnected
const agentUsed = (a) => a.cliMissing ? onMagpie(a) : onMagpie(a) || (!connectable(a) && a.fields.some((f) => f.value && !tweak(f))) || (!!a.launch && !a.fields.length && !a.import);

// importButton: the one control of an app magpie is added to by its import
// link: magpie, once the app has it, or an offer to add it
function importButton(a) {
  const b = el("button", "field solo import");
  b.type = "button";
  b.title = a.added
    ? t("{name} has magpie as a provider · click to add it again", { name: a.name })
    : t("Opens {name} to add magpie as a provider — confirm it there", { name: a.name });
  b.append(icon("magpie"), el("span", "v" + (a.added ? "" : " empty"), a.added ? "magpie" : t("Add magpie")));
  b.append(el("span", "chev", svg(OUT, 11, 1.6)));
  b.onclick = (ev) => {
    ev.stopPropagation();
    // the host's own app, even from a browser on another machine
    api("open", { url: a.import }).then(() => status(t("Sent to {name}: confirm adding magpie there", a), "ok"), statusErr);
  };
  return b;
}
// unhid: the agents whose hiding unhideCleared dropped here. A state answered
// while that was being saved (a pick's, which is read once the agent's files
// are written) can still name them hidden; they stay shown unless hidden by
// hand again.
const unhid = new Set();
const hiddenIds = () => (state.settings?.agentsHidden || []).filter((id) => !unhid.has(id));
const isHidden = (a) => hiddenIds().includes(a.id);

// unhideCleared: a hidden agent whose settings change so that nothing is set
// on it any more goes under Not set up, its hiding dropped (Hu9956, #842):
const agentSeen = new Map(); // each agent's settings when last rendered
const agentSig = (a) => JSON.stringify([!!a.wired, !!a.added, !!a.drift, a.fields.filter((f) => !tweak(f)).map((f) => [f.key, f.value || ""])]);
function unhideCleared() {
  const hidden = hiddenIds();
  const cleared = [];
  for (const a of state.agents || []) {
    const was = agentSeen.get(a.id), now = agentSig(a);
    agentSeen.set(a.id, now);
    if (was !== undefined && was !== now && hidden.includes(a.id) && !agentUsed(a)) cleared.push(a);
  }
  if (!cleared.length) return false;
  for (const a of cleared) unhid.add(a.id);
  saveArrangement(state.settings?.agentOrder || [], hiddenIds(), []);
  status(t("{agent} has nothing set on it now · it is under Not set up, no longer hidden", { agent: cleared.map((a) => a.name).join(", ") }), "ok", 4000);
  return true;
}

// arrangeAgents: the rows in view, in order, and the folded rest. Folded is
// what was hidden by hand, and what nothing is set on — noise in a picker —
// unless none is set up yet (a fresh magpie has nothing to show
// otherwise).
function arrangeAgents() {
  const s = state.settings || {};
  const order = s.agentOrder || [], hidden = new Set(hiddenIds());
  const rank = (a) => { const i = order.indexOf(a.id); return i < 0 ? order.length : i; };
  const all = state.agents.map((a, i) => [a, i]).sort(([x, i], [y, j]) => rank(x) - rank(y) || i - j).map(([a]) => a);
  // with 「接入」 there to use, folding starts once one is on magpie, not for a
  // model an agent not connected has in its own files (#726); with magpie
  // having nothing to connect, once any is set
  const counts = all.some(connectable) ? onMagpie : agentUsed;
  const anyUsed = all.some((a) => !hidden.has(a.id) && counts(a));
  // a new user's first view is Get started alone: its second step names the
  // agents found here, each connected in a click, and the whole list is
  // folded under it until one is, a step at a time rather than every agent
  // at once (Renzexi01 on X: 一进来就这么复杂)
  const guiding = !anyUsed && !!guideShown();
  // what is set on it alone decides where one not hidden goes: pinned in view
  // by hand, one cleared stayed up among the set ones with nothing to say why
  const inView = (a) => !guiding && !hidden.has(a.id) && (!anyUsed || agentUsed(a));
  return { all, shown: all.filter(inView), folded: all.filter((a) => !inView(a)) };
}

async function saveArrangement(order, hidden, shown) {
  const prev = state.settings;
  state.settings = { ...prev, agentOrder: order, agentsHidden: hidden, agentsShown: shown };
  renderAgents();
  try {
    const s = await api("agents/arrange", { order, hidden, shown });
    arranged(s);
  } catch (e) {
    state.settings = prev;
    renderAgents();
    statusErr(e);
  }
}

// Bulk visibility changes only magpie's arrangement, never agent configs.
let agentsVisibilitySaving = false;
// Ignore state reads begun before a completed visibility write. A fresh read
// still owns the truth, including changes made by the tray or another window.
let agentsVisibilityRevision = 0;
function agentsManageButton(list) {
  if (mode === "panel" || !state.agents.length) return;
  let bar = $("#agentsManage");
  if (!bar) {
    bar = el("div", "ag-manage-bar");
    bar.id = "agentsManage";
    const more = list.querySelector(":scope > .agent-more");
    if (more) { more.before(bar); bar.append(more); }
    else list.append(bar);
    const button = el("button", "ag-manage-button");
    button.type = "button";
    button.append(svg("M2 3.5h2M6 3.5h8M2 8h2M6 8h8M2 12.5h2M6 12.5h8", 14, 1.5), el("span", "", t("Manage")));
    button.setAttribute("aria-label", t("Manage agents"));
    button.title = t("Manage agents");
    // its dialog, in agentsmanager.js, loaded when it opens
    button.onclick = () => magpieCore.openAgentsManager ? magpieCore.openAgentsManager() : loadAsset("agentsmanager.js").then(() => magpieCore.openAgentsManager(), statusErr);
    bar.append(button);
  }
  bar.querySelector(".ag-manage-button").disabled = agentsVisibilitySaving;
}

// moveAgent puts the agent at index `to` among the rows in view; the folded
// ones keep their places after them.
function moveAgent(id, to) {
  const { shown, folded } = arrangeAgents();
  const ids = shown.map((a) => a.id);
  const from = ids.indexOf(id);
  if (from < 0 || to < 0 || to >= ids.length || to === from) return;
  ids.splice(to, 0, ...ids.splice(from, 1));
  const s = state.settings || {};
  saveArrangement([...ids, ...folded.map((a) => a.id)], hiddenIds(), []);
}

const HERE = "Don't sync picks to your other computers", HERE_TAG = "Not synced", HERE_TIP = "{agent}'s picks (model, effort…) stay as set here: sync, a Restore and a backup file neither bring another computer's in nor take these to the others";
const HERE_GLYPH = "M3.5 4.5h9v6h-9zM2 12.5h12";
const isHere = (a) => !!state.settings?.agentsHere?.includes(a.id);
async function setAgentHere(a, on) {
  try {
    const s = await api("agents/here", { agent: a.id, on });
    state.settings = { ...state.settings, agentsHere: s.agentsHere || [] };
    renderAgents();
    status(t(on ? "{agent}'s picks stay on this computer" : "{agent}'s picks sync with your other computers again", { agent: a.name }), "ok", 2500);
  } catch (e) { statusErr(e); }
}
function setAgentHidden(a, hide) {
  const s = state.settings || {};
  const { all } = arrangeAgents();
  let hidden = hiddenIds().filter((x) => x !== a.id);
  if (hide) { hidden.push(a.id); unhid.delete(a.id); }
  // the rows that change go on the panel's edge, as the fold does
  agentsGlide = hide ? ROLLUP : UNROLL;
  saveArrangement(all.map((x) => x.id), hidden, []);
  // hidden, it says where it went; shown unset, why it stays folded
  const still = !hide && arrangeAgents().folded.includes(a);
  const until = connectable(a) ? "{agent} is no longer hidden · it stays under Not set up until it is connected"
    : "{agent} is no longer hidden · it stays under Not set up until a model is picked for it";
  status(t(hide ? "{agent} hidden · find it under Hidden at the bottom"
    : still ? until : "{agent} shown", { agent: a.name }), "ok", hide || still ? 4000 : 1800);
}

const ALT = /^Mac/.test(navigator.platform) ? "⌥" : "Alt+";
const SHIFT = /^Mac/.test(navigator.platform) ? "⇧" : "Shift+";
// the arrows of a row menu's Move up and Move down (agents, routing groups)
const MOVE_UP = "M8 12.5v-9M4 7.25l4-3.75 4 3.75", MOVE_DOWN = "M8 3.5v9M4 8.75l4 3.75 4-3.75";
// Move to Top and Move to Bottom: the arrow to a bar (a provider row's menu)
const MOVE_TOP = "M8 13v-7.5M4.5 9l3.5-3.5 3.5 3.5M3.5 2.75h9", MOVE_BOTTOM = "M8 3v7.5M4.5 7l3.5 3.5 3.5-3.5M3.5 13.25h9";
const EYE_OFF = "M6.6 3.7A6.9 6.9 0 0 1 8 3.5c3.75 0 6.25 4.5 6.25 4.5a11 11 0 0 1-1.5 2M4.4 4.4C2.7 5.55 1.75 8 1.75 8S4.25 12.5 8 12.5c1.2 0 2.25-.45 3.1-1.05M6.75 6.75a1.75 1.75 0 0 0 2.5 2.5M2 2l12 12";
const EYE = "M1.75 8S4.25 3.5 8 3.5 14.25 8 14.25 8 11.75 12.5 8 12.5 1.75 8 1.75 8ZM8 9.75a1.75 1.75 0 1 0 0-3.5 1.75 1.75 0 0 0 0 3.5Z";

// agentHandle is the row's logo, which is also its handle: drag it to move
// the row, click it (or right-click the row) for Move up, Move down and
// Hide; Alt+↑/↓ moves it from the keyboard. The grip that says so is drawn
// in the row's margin on hover (app.css), not over the logo.
function agentHandle(a, row, inFold) {
  const b = el("button", "ag-handle");
  b.type = "button";
  b.setAttribute("aria-label", t("Arrange {agent}", { agent: a.name }));
  b.setAttribute("aria-haspopup", "menu");
  b.title = inFold ? t(isHidden(a) ? "Show {agent}" : "Hide {agent}", { agent: a.name }) : t(a.wired ? "Drag to reorder · click to move, hide or disconnect from magpie" : "Drag to reorder · click to move or hide");
  b.append(icon(a.icon));
  b.onkeydown = (e) => {
    if (inFold || !e.altKey || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
    e.preventDefault();
    const { shown } = arrangeAgents();
    const i = shown.findIndex((x) => x.id === a.id);
    moveAgent(a.id, i + (e.key === "ArrowUp" ? -1 : 1));
    // the rows were drawn anew: keep the keyboard on this one
    $(`#agents .row.agent[data-id="${CSS.escape(a.id)}"] .ag-handle`)?.focus();
  };
  b.onclick = (e) => { if (!b.dataset.dragged) openAgentMenu(b, a, inFold); delete b.dataset.dragged; };
  if (!inFold) b.onpointerdown = (e) => dragAgent(e, b, row);
  return b;
}

// dragAgent moves a row in view up and down the list with the pointer; the
// others make room as it passes, and letting go keeps the new order.
function dragAgent(e, handle, row) {
  if (agentArranging) return;
  const list = $("#agents");
  agentArranging = dragRows(e, handle, row, list, [...list.children].filter((r) => r.classList.contains("agent")),
    (to) => moveAgent(row.dataset.id, to), closeAgentMenu, () => {
      agentArranging = false;
      if (agentRenderPending) { agentRenderPending = false; renderAgents(); }
    });
}

// dragScroll: the box a drag scrolls, and how fast a pointer at y scrolls it
function dragScroll(list) {
  let scroll = list.parentElement;
  while (scroll && !/(auto|scroll)/.test(getComputedStyle(scroll).overflowY)) scroll = scroll.parentElement;
  scroll ||= document.scrollingElement;
  const bounds = scroll.getBoundingClientRect(), edge = 36;
  // an edge scrolls once the pointer has left it
  let up = false, down = false;
  return { scroll, scroll0: scroll.scrollTop, speedAt: (y) => {
    if (y >= bounds.top + edge) up = true;
    if (y <= bounds.bottom - edge) down = true;
    return up && y < bounds.top + edge ? -Math.min(1, (bounds.top + edge - y) / edge)
      : down && y > bounds.bottom - edge ? Math.min(1, (y - bounds.bottom + edge) / edge) : 0;
  } };
}
// dragListen: a drag's listeners (letting go saves; Escape, blur, resize cancel).
// A finger or pen is captured by what it pressed, a grip inside the handle
// too: the handle taking the capture makes that child lose it, and its
// lostpointercapture bubbles up here, so only the handle's own cancels
// (chet030714 on X: a page's row couldn't be dragged on a phone).
function dragListen(handle, move, finish) {
  const cancel = (e) => finish(false, e);
  const on = [[document, "pointermove", move, { passive: false }], [document, "pointerup", (e) => finish(true, e)],
    [document, "pointercancel", cancel], [handle, "lostpointercapture", (e) => e.target == handle && cancel(e)], [window, "blur", cancel], [window, "resize", cancel],
    [document, "keydown", (e) => { if (e.key == "Escape") { e.preventDefault(); e.stopImmediatePropagation(); cancel(); } }, true]];
  for (const [t, n, f, o] of on) t.addEventListener(n, f, o);
  return () => { for (const [t, n, f, o] of on) t.removeEventListener(n, f, o); };
}

// A trackpad tap can slide a few px: a press let go within 300ms and 12px is a click, not a drag.
const tapLike = (t0, x0, y0, ev) => ev?.type === "pointerup" && performance.now() - t0 < 300 && Math.hypot(ev.clientX - x0, ev.clientY - y0) < 12;

// Shared pointer sorter: transforms each frame, one commit on release. Rows are
// placed each frame by the list's top, as what's above it changes (yuancjun)
function dragRows(e, handle, row, list, rows, commit, start = () => {}, idle = () => {}) {
  if (e.button !== 0 || e.isPrimary === false || rows.length < 2) return false;
  const from = rows.indexOf(row);
  if (from < 0) return false;
  const base = () => list.getBoundingClientRect().top - list.scrollTop - rows[0].offsetTop;
  const lift = rows[0].getBoundingClientRect().top - base() - rows[0].offsetTop, grab = e.clientY - row.getBoundingClientRect().top;
  const { scroll, speedAt } = dragScroll(list);
  let dragging = false, ended = false, to = from, y = e.clientY, frame = 0, lastTime = 0;
  const y0 = y, x0 = e.clientX, t0 = performance.now(), pointer = e.pointerId;
  const paint = (time) => {
    frame = 0;
    if (!rows.every((r) => r.isConnected)) return finish(false);
    if (!dragging) return;
    const dt = Math.min(32, lastTime ? time - lastTime : 16);
    lastTime = time;
    const speed = speedAt(y);
    if (speed) scroll.scrollTop += speed * dt * .6;
    const b = base() + lift, tops = rows.map((r) => b + r.offsetTop), heights = rows.map((r) => r.offsetHeight), h = heights[from];
    const lo = tops[0] - tops[from], hi = tops.at(-1) + heights.at(-1) - h - tops[from];
    const d = Math.max(lo, Math.min(hi, y - grab - tops[from]));
    row.style.transform = `translateY(${d}px)`;
    const mid = tops[from] + d + h / 2;
    to = from;
    if (d > 0) { while (to < rows.length - 1 && mid >= tops[to + 1] + heights[to + 1] / 2) to++; }
    else { while (to > 0 && mid <= tops[to - 1] + heights[to - 1] / 2) to--; }
    // held at the top or the foot it goes there (#499)
    if (d <= lo && from > 0) to = 0;
    else if (d >= hi && from < rows.length - 1) to = rows.length - 1;
    rows.forEach((r, i) => {
      if (i === from) return;
      const shift = i > from && i <= to ? -h : i < from && i >= to ? h : 0;
      r.style.transform = shift ? `translateY(${shift}px)` : "";
    });
    frame = requestAnimationFrame(paint);
  };
  const move = (ev) => {
    if (ev.pointerId !== pointer) return;
    if (!row.isConnected || !handle.isConnected) return finish(false, ev);
    y = ev.clientY;
    if (!dragging) {
      if (Math.abs(y - y0) < 4) return;
      dragging = true;
      handle.dataset.dragged = "1";
      start();
      list.classList.add("sorting");
      row.classList.add("dragging");
      getSelection()?.removeAllRanges();
      handle.setPointerCapture(pointer);
    }
    ev.preventDefault();
    if (!frame) frame = requestAnimationFrame(paint);
  };
  const finish = (save, ev) => {
    if (ended || (ev?.pointerId != null && ev.pointerId !== pointer)) return;
    if (save && dragging && tapLike(t0, x0, y0, ev)) { save = false; delete handle.dataset.dragged; }
    if (save && dragging && ev) {
      y = ev.clientY;
      cancelAnimationFrame(frame);
      paint(performance.now());
    }
    if (ended) return;
    ended = true;
    cancelAnimationFrame(frame);
    off();
    if (handle.hasPointerCapture(pointer)) handle.releasePointerCapture(pointer);
    list.classList.remove("sorting");
    row.classList.remove("dragging");
    rows.forEach((r) => { r.style.transform = ""; });
    if (save && dragging && to !== from) commit(to);
    idle();
    // The click dispatched after pointerup must not rename, toggle or remove
    // (a tap-like press lets it through).
    setTimeout(() => delete handle.dataset.dragged, 0);
  };
  const off = dragListen(handle, move, finish);
  return true;
}

// dragCards is dragRows for a grid: the card goes to the order that puts it
// nearest where it is held, and a slot shows where. layout(rects) gives each
// card's place in an order; by default card k stands where card k is now.
function dragCards(e, handle, card, list, cards, commit, idle = () => {}, layout = null) {
  if (e.button !== 0 || e.isPrimary === false || cards.length < 2) return false;
  const from = cards.indexOf(card);
  if (from < 0) return false;
  const rects = cards.map((c) => c.getBoundingClientRect());
  const place = layout?.(rects) || ((order) => {
    const at = [];
    order.forEach((i, k) => { at[i] = { left: rects[k].left, top: rects[k].top }; });
    return at;
  });
  const orderTo = (to) => { const o = cards.map((_, i) => i); o.splice(to, 0, ...o.splice(from, 1)); return o; };
  const { scroll, scroll0, speedAt } = dragScroll(list);
  let dragging = false, ended = false, to = from, x = e.clientX, y = e.clientY, frame = 0, lastTime = 0, slot = null;
  const x0 = x, y0 = y, t0 = performance.now(), pointer = e.pointerId;
  const r0 = rects[from], box = list.getBoundingClientRect();
  const paint = (time) => {
    frame = 0;
    if (!card.isConnected) return finish(false);
    if (!dragging) return;
    const dt = Math.min(32, lastTime ? time - lastTime : 16);
    lastTime = time;
    const speed = speedAt(y);
    if (speed) scroll.scrollTop += speed * dt * .6;
    const dx = x - x0, dy = y - y0 + scroll.scrollTop - scroll0;
    card.style.transform = `translate(${dx}px, ${dy}px)`;
    // the order shown is kept until another is clearly nearer
    const fx = r0.left + dx, fy = r0.top + dy, far = (at) => Math.hypot(at[from].left - fx, at[from].top - fy);
    let at = place(orderTo(to)), best = far(at) - 8;
    for (let i = 0; i < cards.length; i++) {
      if (i === to) continue;
      const a = place(orderTo(i)), d = far(a);
      if (d < best) { best = d; to = i; at = a; }
    }
    cards.forEach((c, i) => {
      if (i === from) return;
      const mx = at[i].left - rects[i].left, my = at[i].top - rects[i].top;
      c.style.transform = Math.abs(mx) > .5 || Math.abs(my) > .5 ? `translate(${mx}px, ${my}px)` : "";
    });
    const fresh = !slot;
    if (fresh) {
      slot = el("div", "drag-slot");
      slot.setAttribute("aria-hidden", "true");
      slot.style.width = r0.width + "px";
      slot.style.height = r0.height + "px";
    }
    slot.style.transform = `translate(${at[from].left - box.left - list.clientLeft}px, ${at[from].top - box.top - list.clientTop}px)`;
    if (fresh) list.prepend(slot);
    if (speed) frame = requestAnimationFrame(paint);
  };
  const move = (ev) => {
    if (ev.pointerId !== pointer) return;
    if (!card.isConnected || !handle.isConnected) return finish(false, ev);
    x = ev.clientX;
    y = ev.clientY;
    if (!dragging) {
      if (Math.hypot(x - x0, y - y0) < 4) return;
      dragging = true;
      handle.dataset.dragged = "1";
      list.classList.add("sorting");
      card.classList.add("dragging");
      getSelection()?.removeAllRanges();
      handle.setPointerCapture(pointer);
    }
    ev.preventDefault();
    if (!frame) frame = requestAnimationFrame(paint);
  };
  const finish = (save, ev) => {
    if (ended || (ev?.pointerId != null && ev.pointerId !== pointer)) return;
    if (save && dragging && tapLike(t0, x0, y0, ev)) { save = false; delete handle.dataset.dragged; }
    if (save && dragging && ev) {
      x = ev.clientX;
      y = ev.clientY;
      cancelAnimationFrame(frame);
      paint(performance.now());
    }
    if (ended) return;
    ended = true;
    cancelAnimationFrame(frame);
    off();
    if (handle.hasPointerCapture(pointer)) handle.releasePointerCapture(pointer);
    list.classList.remove("sorting");
    card.classList.remove("dragging");
    slot?.remove();
    cards.forEach((c) => { c.style.transform = ""; });
    if (save && dragging && to !== from) commit(to);
    idle();
    setTimeout(() => delete handle.dataset.dragged, 0);
  };
  const off = dragListen(handle, move, finish);
  return true;
}

// ---------- an agent's model list ----------



// modelsEntry: the line under an agent's name counting the models its
// lists show ("All 41 models", or "Showing 5 / 32 models"); it opens the
// list to take models out of them and put them back.
function modelsEntry(a) {
  const b = el("button", "ag-models");
  b.type = "button";
  fillModelsEntry(b, a);
  b.onclick = (ev) => openAgentModels(a, b, ev);
  if (holdAgentModels(a, b) && agentModels.count) { a.models = agentModels.count; fillModelsEntry(b, a); }
  return b;
}
function fillModelsEntry(b, a) {
  const c = a.models;
  b.replaceChildren();
  // the words in one box, so the flex line keeps the spaces round the number
  const words = el("span");
  if (c.shown >= c.listed) words.append(t("All {n} models", { n: c.listed }));
  else {
    const [pre, post] = t("Showing {shown} / {listed} models", { listed: c.listed }).split("{shown}");
    words.append(pre, el("b", "", String(c.shown)), post || "");
  }
  b.append(words);
  b.append(el("span", "chev", svg(CHEV_R, 10, 1.6)));
  b.title = t("Pick which models {agent} lists", { agent: a.name });
}

const ctxShort = (n) => !n ? "" : n >= 1e6 ? (n % 1e6 ? (n / 1e6).toFixed(1) : n / 1e6) + "M" : Math.round(n / 1e3) + "K";

let agentModels = null;
// the list being fetched, before its box is up: a second click on the line
// takes it back, as it would close the box, and another open or a close
// supersedes it — each fetch that came back drew a box of its own, and the
// one agentModels no longer held stayed on the screen, nothing closing it
let agentModelsLoading = null;
function closeAgentModels() {
  agentModelsLoading?.drop();
  const m = agentModels;
  if (!m) return;
  agentModels = null;
  m.anchor.classList.remove("open");
  popGhost(m.box);
  m.box.remove();
  document.removeEventListener("mousedown", m.outside, true);
  document.removeEventListener("keydown", m.keys, true);
  document.removeEventListener("scroll", m.scrolled, true);
  removeEventListener("resize", closeAgentModels);
  if (!m.changed) return;
  // its pickers drop what was taken out at once, so the one opened next
  // (the mousedown on it is what closed the list) has it gone (#927); what
  // was put back comes with the state
  if (m.hidden) for (const f of m.a.fields || []) f.options = f.options.filter((o) => !o.ref || !m.hidden.has(o.ref) || o.value === f.value);
  // the agent's own, left out, go as the server leaves them out
  // (agent.Picks): from a picker of magpie's models, but its default, the
  // one it is set to and those magpie's list shows it too (served: Codex's
  // ChatGPT models)
  if (m.ownHidden) {
    for (const f of m.a.fields || []) {
      if (f.options.some((o) => o.ref)) f.options = f.options.filter((o) => o.ref || o.served || !o.value || o.value === f.value);
    }
  }
  // the agents' pickers list what's left once the writes are in
  m.saving.then(async () => { state = await api("state"); renderAgents(); }).catch(() => {});
}

// holdAgentModels: a button that opens an agent's list, drawn again while
// that list is open or still loading. The list stays, held to the new
// button: one loading came up at the old one, gone from the page, so a
// redraw while it loaded (a refresh, or the state re-read after a changed
// list) dropped the click. Says whether the list is open.
function holdAgentModels(a, b) {
  if (agentModelsLoading?.id === a.id) agentModelsLoading.anchor = b;
  if (agentModels?.a.id !== a.id) return false;
  b.classList.add("open");
  agentModels.anchor = b;
  return true;
}

async function openAgentModels(a, anchor, ev) {
  ev.stopPropagation();
  const again = agentModels?.a.id === a.id || agentModelsLoading?.id === a.id;
  closeAgentModels();
  closePicker();
  if (again) return;
  // a click elsewhere while it loads is one away from it, as it is once open
  const loading = agentModelsLoading = {
    id: a.id,
    anchor,
    away: (e) => { if (!loading.anchor.contains(e.target)) loading.drop(); },
    drop() {
      if (agentModelsLoading === loading) agentModelsLoading = null;
      document.removeEventListener("mousedown", loading.away, true);
    },
  };
  document.addEventListener("mousedown", loading.away, true);
  // every agent's list goes in the order dragged here (Codex's, #855; the
  // others', #1052)
  // only: the agent is shown only the models ticked for it, a new one off
  // until it is ticked (#1337), not every one not taken out
  // own: its pickers offer models the agent reaches on its own beside
  // magpie's (DeepSeek Harness's), which ownHidden leaves out (#1642)
  let models, ordered = false, only = false, own = false, ownHidden = false;
  try { ({ models, ordered, only = false, own = false, ownHidden = false } = await api("agent-models/" + encodeURIComponent(a.id))); }
  catch (e) {
    if (agentModelsLoading === loading) { loading.drop(); statusErr(e); }
    return;
  }
  if (agentModelsLoading !== loading) return;
  loading.drop();
  // the button as it is drawn now
  anchor = loading.anchor;
  if (!anchor.isConnected) return;
  const box = el("div", "pop am-pop");
  box.setAttribute("role", "dialog");
  box.setAttribute("aria-label", t("{agent}'s model list", { agent: a.name }));
  const head = el("div", "am-head");
  head.append(el("div", "am-t", t("{agent}'s model list", { agent: a.name })),
    el("div", "am-d", t("Models turned off don't show in {agent}'s model picker; other agents can still use them.", { agent: a.name })));
  // the models the agent reaches itself, not through magpie, shown in its
  // picker beside magpie's or left out (MizuIro-H, #1642): not in the list
  // below, which is magpie's catalog, so a switch of their own
  const ownBox = el("label", "am-own");
  const ownSay = el("span", "", t("Show {agent}'s own models", { agent: a.name }));
  const ownSw = libSwitch("use-credits", !ownHidden, ownSay.textContent);
  ownBox.title = t("The models {agent} reaches itself, not through magpie. Off: its model picker offers magpie's alone; the one it is set to stays", { agent: a.name });
  ownBox.append(ownSw, ownSay);
  if (own) head.append(ownBox);
  const tools = el("div", "am-tools");
  const search = el("label", "am-search");
  search.innerHTML = '<svg viewBox="0 0 16 16" width="12" height="12"><circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="m10.5 10.5 3 3" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>';
  const q = el("input");
  q.type = "text";
  q.spellcheck = false;
  q.autocomplete = "off";
  q.placeholder = t("Search models");
  search.append(q);
  const seg = el("div", "am-seg");
  const segAll = el("button", "on", t("All")), segOn = el("button", "", t("Shown")), segOrder = el("button", "", t("Order"));
  segAll.type = segOn.type = segOrder.type = "button";
  seg.append(segAll, segOn, segOrder);
  tools.append(search, seg);
  const list = el("div", "am-list");
  const foot = el("div", "am-foot");
  // every one at once, the model in use aside
  const hideAll = el("button", "am-reset am-hide", t("Hide all"));
  const reset = el("button", "am-reset", t("Show all"));
  hideAll.type = reset.type = "button";
  const unorder = el("button", "am-reset", t("Default order"));
  unorder.type = "button";
  const footNote = el("span", "");
  // whether a model that comes later is shown, or stays off until ticked:
  // the agent's own switch, not every agent's (nianlee-official, #1337)
  const onlyBox = el("label", "am-only");
  const onlySay = el("span", "", t("Only models I pick"));
  const onlySw = libSwitch("use-credits", only, onlySay.textContent);
  onlyBox.title = t("Off: new models are shown. On: only the models ticked here are shown, and a model added later, of any provider, stays off until you tick it");
  onlyBox.append(onlySw, onlySay);
  // takes back a first click on Hide all or Show all (twice, below)
  let disarm = () => {};
  foot.append(onlyBox, el("span", "sp"), hideAll, el("span", "am-dot", "·"), reset);
  // groups as the catalog has them, routing groups first; a long one
  // starts folded, unless the agent is set to a model in it
  const groups = [];
  const regroup = () => {
    groups.length = 0;
    for (const m of models) {
      let g = groups.find((x) => x.name === m.group);
      if (!g) groups.push(g = { name: m.group, icon: m.icon, models: [] });
      g.models.push(m);
    }
    groups.sort((x, y) => (y.name === ROUTING_GROUPS) - (x.name === ROUTING_GROUPS));
  };
  regroup();
  // folding is for telling providers apart: routing groups don't count,
  // so a group switched on never folds away the one provider's models
  // (shiqi_40904 on Discord)
  const providers = groups.filter((g) => g.name !== ROUTING_GROUPS).length;
  const shut = new Set(groups.filter((g) => providers > 1 && g.models.length > 8 && !g.models.some((m) => m.inUse)).map((g) => g.name));
  // with a few providers, a rail of them down the left: one picked shows
  // its models alone, so a long list is one click away rather than a
  // scroll down past the others (蓝猫 on Discord); a search looks in all
  const railed = groups.length > 2 && innerWidth >= 600;
  let pick = "";
  const rail = el("div", "am-rail");
  if (railed) {
    const body = el("div", "am-body");
    body.append(rail, list);
    box.classList.add("railed");
    box.append(head, tools, body, foot);
  } else box.append(head, tools, list, foot);
  const drawRail = () => {
    if (!railed) return;
    const top = rail.scrollTop;
    rail.replaceChildren();
    // each provider ticked, cleared or part ticked at its right: a click
    // ticks every model of it, or clears them, without picking it first
    // (coolAndyHe on X: one or two providers, not every one); all
    // providers' tick is the foot's Show all or Hide all, asked twice
    const item = (name, label, lead, ms, flip) => {
      const on = ms.filter((m) => !m.hidden).length;
      const free = ms.filter((m) => !m.inUse);
      const full = free.every((m) => !m.hidden);
      const row = el("div", "am-rr");
      const b = el("button", "am-ri" + (pick === name ? " on" : ""));
      b.type = "button";
      b.setAttribute("aria-pressed", String(pick === name));
      b.append(lead, el("span", "rn", label), el("span", "c", `${on}/${ms.length}`));
      b.title = label;
      b.onclick = () => { pick = name; q.value = ""; list.scrollTop = 0; draw(); };
      const k = el("button", "am-rk" + (on === ms.length ? " on" : on ? " part" : ""));
      k.type = "button";
      k.setAttribute("role", "checkbox");
      k.setAttribute("aria-checked", on === ms.length ? "true" : on ? "mixed" : "false");
      k.title = full ? t("Hide all") : t("Show all");
      k.setAttribute("aria-label", `${label}: ${k.title}`);
      k.disabled = !free.length;
      if (on === ms.length) k.append(svg("m3.5 8.5 3 3 6-7", 10, 2));
      else if (on) k.append(svg("M4 8h8", 10, 2));
      k.onclick = () => flip(full, free);
      row.append(b, k);
      rail.append(row);
    };
    const all = el("span", "ic");
    all.append(svg("M3 4.5h10M3 8h10M3 11.5h10", 14, 1.5));
    item("", t("All providers"), all, models, (full) => (full ? hideAll : reset).click());
    for (const g of groups) {
      const route = g.name === ROUTING_GROUPS;
      item(g.name, route ? t(g.name) : g.name, route ? svg(FAN, 14, 1.5) : icon(g.icon || "generic"), g.models, (full, free) => {
        for (const m of free) { m.hidden = full; if (full) kept.add(m.id); }
        save();
        draw();
      });
    }
    rail.scrollTop = top;
  };
  // under "Shown", one just turned off stays until the view changes
  let onlyShown = false, kept = new Set();
  // under "Order", the models shown, as the agent lists them
  let ordering = false;

  const me = agentModels = { a, anchor, box, saving: Promise.resolve(), changed: false };
  const save = () => {
    me.changed = true;
    // one its visibility kept, ticked, has the agent shown its provider
    // (or its group): the provider's others are listed from then on, off
    // until ticked (whysugarsweet on X)
    const widen = models.filter((m) => m.kept && !m.hidden).map((m) => m.id);
    for (const w of models.filter((m) => m.kept && !m.hidden)) {
      for (const m of models) if (m.kept && (m === w || w.group !== ROUTING_GROUPS && m.group === w.group)) m.kept = false;
    }
    const hidden = models.filter((m) => m.hidden).map((m) => m.id);
    me.hidden = new Set(hidden);
    // by whose they are, as the state counts them, for a connected row's chips
    const by = [];
    for (const m of models) {
      if (m.hidden) continue;
      let g = by.find((x) => x.name === m.group);
      if (!g) by.push(g = m.group === ROUTING_GROUPS ? { name: m.group, icons: m.icons, n: 0 } : { name: m.group, icon: m.icon, n: 0 });
      g.n++;
    }
    const names = models.filter((m) => !m.hidden).slice(0, 3).map((m) => m.name);
    const listed = models.filter((m) => !m.kept).length;
    // a kept one is off and not listed: it counts in neither
    const count = { shown: models.length - hidden.length, listed, by, names };
    me.count = a.models = count;
    // the line under the name counts them, a menu's button names them; an
    // opened row is drawn again
    if (me.anchor.classList.contains("ag-models")) fillModelsEntry(me.anchor, a);
    else if (me.anchor.classList.contains("ag-menu")) {
      fillMenuButton(me.anchor, a);
      const row = me.anchor.closest(".row.agent");
      for (const said of row?.querySelectorAll(".ag-st.on .ag-st-t, .ag-conn-said") || []) said.textContent = connectSaid(a);
      row?.querySelector(".ag-sum .vt")?.replaceChildren(menuSaid(count));
    } else renderAgents();
    // shown only its picks, the ones ticked are what is sent: a model that
    // came since the list was opened isn't among them, so it stays off
    const body = only ? { shown: models.filter((m) => !m.hidden).map((m) => m.id) } : { hidden };
    if (widen.length) body.widen = widen;
    me.saving = me.saving.then(() => api("agent-models/" + encodeURIComponent(a.id), body))
      .then((r) => {
        if (!widen.length || !r?.models) return;
        const still = new Map(r.models.map((m) => [m.id, !!m.kept]));
        for (const m of models) if (still.has(m.id)) m.kept = still.get(m.id);
      })
      .catch(statusErr);
  };
  onlySw.onclick = (e) => {
    e.preventDefault();
    disarm();
    only = !only;
    onlySw.classList.toggle("on", only);
    onlySw.setAttribute("aria-checked", String(only));
    me.changed = true;
    // the models shown stay as they are, so the list drawn needs nothing
    // new; what comes back is the same, but for one added meanwhile
    const want = only;
    me.saving = me.saving.then(() => api("agent-models/" + encodeURIComponent(a.id), { only: want }))
      .catch((err) => {
        statusErr(err);
        if (only !== want) return;
        only = !want;
        onlySw.classList.toggle("on", only);
        onlySw.setAttribute("aria-checked", String(only));
      });
  };
  ownSw.onclick = (e) => {
    e.preventDefault();
    disarm();
    ownHidden = !ownHidden;
    ownSw.classList.toggle("on", !ownHidden);
    ownSw.setAttribute("aria-checked", String(!ownHidden));
    me.changed = true;
    me.ownHidden = ownHidden;
    const want = ownHidden;
    me.saving = me.saving.then(() => api("agent-models/" + encodeURIComponent(a.id), { ownHidden: want }))
      .catch((err) => {
        statusErr(err);
        if (ownHidden !== want) return;
        me.ownHidden = ownHidden = !want;
        ownSw.classList.toggle("on", !ownHidden);
        ownSw.setAttribute("aria-checked", String(!ownHidden));
      });
  };
  // the shown models as the agent lists them: as dragged, or, before any
  // drag, Codex's own (a ChatGPT account's) ahead of magpie's, as its
  // /model has them
  const inOrder = () => {
    const shown = models.filter((m) => !m.hidden);
    return ordered ? shown : [...shown.filter((m) => m.own), ...shown.filter((m) => !m.own)];
  };
  const saveOrder = (ids) => {
    me.changed = true;
    me.saving = me.saving.then(() => api("agent-models/" + encodeURIComponent(a.id), { order: ids }))
      .catch(statusErr);
    return me.saving;
  };
  const moveTo = (id, to) => {
    const shown = inOrder();
    const from = shown.findIndex((m) => m.id === id);
    to = Math.max(0, Math.min(shown.length - 1, to));
    if (from < 0 || to === from) return false;
    shown.splice(to, 0, ...shown.splice(from, 1));
    // the hidden after them, as they were; the groups keep the new order
    models.splice(0, models.length, ...shown, ...models.filter((m) => m.hidden));
    for (const g of groups) g.models.sort((x, y) => models.indexOf(x) - models.indexOf(y));
    ordered = true;
    saveOrder(shown.map((m) => m.id));
    return true;
  };
  const drawOrder = () => {
    const top = list.scrollTop;
    list.replaceChildren();
    const body = el("div", "am-rows am-order");
    body.setAttribute("role", "list");
    const shown = inOrder();
    shown.forEach((m, i) => {
      const r = el("div", "am-mr am-or");
      r.tabIndex = 0;
      r.dataset.id = m.id;
      r.setAttribute("role", "listitem");
      r.title = t("Drag to move · Alt+↑/↓ from the keyboard");
      const lg = m.group === ROUTING_GROUPS ? svg(FAN, 14, 1.5) : icon(m.logo || m.icon || "generic");
      lg.classList.add("lg");
      r.append(el("span", "grip"), el("span", "ix", String(i + 1)), lg, el("span", "n", m.name),
        el("span", "x", m.group === ROUTING_GROUPS ? t(m.group) : m.group));
      r.onkeydown = (e) => {
        if (!e.altKey || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
        e.preventDefault();
        if (!moveTo(m.id, i + (e.key === "ArrowUp" ? -1 : 1))) return;
        draw();
        list.querySelector(`.am-or[data-id="${CSS.escape(m.id)}"]`)?.focus(NO_SCROLL);
      };
      r.onpointerdown = (e) => dragRows(e, r, r, body, [...body.children], (to) => { moveTo(m.id, to); draw(); });
      body.append(r);
    });
    list.append(body);
    if (!shown.length) list.append(el("div", "am-none", t("No matches.")));
    list.scrollTop = top;
    unorder.disabled = !ordered;
  };
  const draw = () => {
    if (ordering) return drawOrder();
    const top = list.scrollTop;
    list.replaceChildren();
    const words = q.value.trim().toLowerCase();
    drawRail();
    for (const g of groups) {
      if (pick && !words && g.name !== pick) continue;
      const rows = g.models.filter((m) => (!onlyShown || !m.hidden || kept.has(m.id)) &&
        (!words || [m.name, m.id, g.name].some((s) => s.toLowerCase().includes(words))));
      if (!rows.length) continue;
      const on = g.models.filter((m) => !m.hidden).length;
      const folded = !words && !pick && shut.has(g.name);
      const sec = el("section", "am-g" + (folded ? " shut" : "") + (g.name === ROUTING_GROUPS ? " routes" : ""));
      const gh = el("div", "am-gh");
      const fold = el("button", "am-fold");
      fold.type = "button";
      fold.setAttribute("aria-expanded", String(!folded));
      const tw = el("span", "tw");
      tw.append(svg(CHEV, 10, 1.7));
      fold.append(tw, g.name === ROUTING_GROUPS ? svg(FAN, 14, 1.5) : icon(g.icon || "generic"),
        el("span", "gn", g.name === ROUTING_GROUPS ? t(g.name) : g.name), el("span", "c", `${on} / ${g.models.length}`));
      fold.onclick = () => { shut.has(g.name) ? shut.delete(g.name) : shut.add(g.name); draw(); };
      const free = g.models.filter((m) => !m.inUse);
      const allOn = free.every((m) => !m.hidden);
      const all = el("button", "am-all", allOn ? t("Hide all") : t("Show all"));
      all.type = "button";
      all.hidden = !free.length;
      all.onclick = () => {
        for (const m of free) { m.hidden = allOn; if (allOn) kept.add(m.id); }
        save();
        draw();
      };
      gh.append(fold, all);
      sec.append(gh);
      if (!folded) {
        const body = el("div", "am-rows");
        for (const m of rows) {
          const r = el("button", "am-mr" + (m.hidden ? " off" : "") + (m.inUse ? " lock" : ""));
          r.type = "button";
          r.setAttribute("role", "menuitemcheckbox");
          r.setAttribute("aria-checked", String(!m.hidden));
          r.title = m.inUse ? t("{agent} is set to it, so it stays", { agent: a.name }) : m.id;
          const n = el("span", "n", m.name);
          if (m.inUse) n.append(el("span", "am-tag", t("Current")));
          const ck = el("span", "ck");
          if (!m.hidden) ck.append(svg("m3.5 8.5 3 3 6-7", 12, 1.9));
          // a routing group: its providers' icons stacked, as everywhere
          // else, a lone one in a disc like them; a model: its maker's
          // logo, or an empty slot, so the names line up
          const route = g.name === ROUTING_GROUPS;
          let lg;
          if (route && m.icons?.length > 1) lg = stackIcon(m.icons);
          else if (route && m.icons?.length) {
            const d = el("span", "disc");
            d.append(icon(m.icons[0] || "generic"));
            lg = el("span", "ic-stack");
            lg.append(d);
          } else lg = m.logo && !route ? icon(m.logo) : el("span", "ic");
          if (route && !m.icons?.length) lg.append(svg(FAN, 14, 1.5));
          lg.classList.add("lg");
          r.append(lg, n, el("span", "x", ctxShort(m.context)), ck);
          if (m.inUse) r.setAttribute("aria-disabled", "true");
          else r.onclick = () => {
            m.hidden = !m.hidden;
            if (m.hidden) kept.add(m.id);
            save();
            draw();
          };
          body.append(r);
        }
        sec.append(body);
      }
      list.append(sec);
    }
    if (!list.childNodes.length) list.append(el("div", "am-none", t("No matches.")));
    list.scrollTop = top;
    // anything else done in the list takes back a first click there
    disarm();
    reset.disabled = !models.some((m) => m.hidden);
    hideAll.disabled = !models.some((m) => !m.hidden && !m.inUse);
  };
  q.oninput = () => { list.scrollTop = 0; draw(); };
  const view = (shown, order = false) => {
    onlyShown = shown;
    ordering = order;
    kept = new Set();
    segAll.classList.toggle("on", !shown && !order);
    segOn.classList.toggle("on", shown && !order);
    segOrder.classList.toggle("on", order);
    // ordering is of the whole list: no search, no provider picked, and the
    // foot puts magpie's own order back rather than showing or hiding
    box.classList.toggle("ordering", order);
    // Codex's /model lists them as handed (#855); another
    // agent is handed them in it, and one that sorts its own menu may sort
    // them again
    footNote.textContent = !order ? ""
      : a.id === "codex" ? t("Drag to put them in the order {agent} lists them; new models go last", { agent: a.name })
      : t("Drag to put them in the order magpie hands them to {agent}; new models go last", { agent: a.name });
    if (order) foot.replaceChildren(footNote, el("span", "sp"), unorder);
    else foot.replaceChildren(onlyBox, el("span", "sp"), hideAll, el("span", "am-dot", "·"), reset);
    list.scrollTop = 0;
    draw();
  };
  segAll.onclick = () => view(false);
  segOn.onclick = () => view(true);
  segOrder.onclick = () => view(false, true);
  unorder.onclick = async () => {
    unorder.disabled = true;
    const r = await saveOrder([]);
    ordered = false;
    // magpie's own order, as the list comes back
    if (r?.models) {
      const was = new Map(models.map((m) => [m.id, m]));
      models.splice(0, models.length, ...r.models.map((m) => was.get(m.id) || m));
      regroup();
    }
    draw();
  };
  // every model of every provider at once is a lot to pick again by hand,
  // and with one provider picked on the left it read as that one's (#920):
  // a first click says how many, of every provider, and a second does it
  const twice = (b, armed, go) => {
    b.onclick = () => {
      if (!b.dataset.armed) {
        disarm();
        b.dataset.armed = "1";
        b.textContent = armed();
        onlyBox.hidden = true;
        b._t = setTimeout(disarm, 4000);
        return;
      }
      disarm();
      go();
      save();
      draw();
    };
  };
  disarm = () => {
    for (const [b, label] of [[hideAll, t("Hide all")], [reset, t("Show all")]]) {
      clearTimeout(b._t);
      if (!b.dataset.armed) continue;
      delete b.dataset.armed;
      b.textContent = label;
    }
    onlyBox.hidden = false;
  };
  twice(reset, () => t("Show {n} hidden, of every provider? Click again", { n: models.filter((m) => m.hidden).length }), () => {
    for (const m of models) m.hidden = false;
  });
  twice(hideAll, () => t("Hide {n}, of every provider? Click again", { n: models.filter((m) => !m.inUse && !m.hidden).length }), () => {
    for (const m of models) if (!m.inUse && !m.hidden) { m.hidden = true; kept.add(m.id); }
  });
  draw();

  document.body.append(box);
  // under the line, or over it where there's no room; the list scrolls
  const r = anchor.getBoundingClientRect(), pad = 8, top = popTop(pad);
  const w = Math.min(railed ? 580 : 380, innerWidth - pad * 2);
  box.style.width = w + "px";
  const x = Math.max(pad, Math.min(r.left - 10, innerWidth - w - pad));
  box.style.left = x + "px";
  box.style.setProperty("--ox", Math.max(18, Math.min(w - 18, r.left + Math.min(r.width, 60) / 2 - x)) + "px");
  const below = innerHeight - r.bottom - 8 - pad, above = r.top - 8 - top;
  const want = Math.min(560, box.scrollHeight);
  if (want > below && above > below) {
    box.classList.add("up");
    box.style.bottom = innerHeight - r.top + 8 + "px";
    box.style.maxHeight = Math.min(560, above) + "px";
  } else {
    box.style.top = r.bottom + 8 + "px";
    box.style.maxHeight = Math.min(560, below) + "px";
  }
  anchor.classList.add("open");
  me.outside = (e) => { if (!box.contains(e.target) && !me.anchor.contains(e.target)) closeAgentModels(); };
  me.keys = (e) => {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    closeAgentModels();
    me.anchor.focus(NO_SCROLL);
  };
  me.scrolled = (e) => { if (scrollCloses(box, e)) closeAgentModels(); };
  document.addEventListener("mousedown", me.outside, true);
  document.addEventListener("keydown", me.keys, true);
  document.addEventListener("scroll", me.scrolled, true);
  addEventListener("resize", closeAgentModels);
  q.focus(NO_SCROLL);
}

let agentMenu = null;
function closeAgentMenu() {
  if (!agentMenu) return;
  agentMenu.anchor.classList.remove("open");
  agentMenu.box.remove();
  document.removeEventListener("mousedown", agentMenu.outside, true);
  document.removeEventListener("keydown", agentMenu.keys, true);
  document.removeEventListener("scroll", agentMenu.scroll, true);
  removeEventListener("resize", closeAgentMenu);
  agentMenu = null;
}
function openAgentMenu(anchor, a, inFold, at) {
  if (!anchor) return;
  const again = agentMenu?.anchor === anchor;
  closeAgentMenu();
  if (again) return;
  const { shown } = arrangeAgents();
  const i = shown.findIndex((x) => x.id === a.id);
  const reapply = !a.cliMissing && (a.drift || a.fields.some((f) => optionFor(f, f.value)?.ref));
  // coolmantou, lileo0668
  const terminal = a.terminal && mode != "panel" && !web;
  const term = [
    ...terminal ? [{ name: "Open in terminal", icon: LAUNCH_GLYPH, sep: true, run: () => api("agents/open", { agent: a.id }).catch(statusErr) }] : [],
    ...a.command ? [{ name: "Copy launch command", icon: COPY_ICON, sep: !terminal, run: () => copy(a.command, t("Launch command")) }] : [],
    // its whole file at hand, as CC Switch has it (InkCoalW on X)
    ...a.path && mode != "panel" && !web ? [{ name: "Show settings file", icon: "M4.5 2.5h5l2.5 2.5v8.5h-7.5zM9.5 2.5V5H12", run: () => api("agents/reveal", { agent: a.id }).catch(statusErr) }] : []];
  const acts = inFold && isHidden(a)
    ? [{ name: "Show", icon: EYE, run: () => setAgentHidden(a, false) }]
    : inFold
    ? [{ name: "Hide", icon: EYE_OFF, run: () => setAgentHidden(a, true) }, ...term]
    : [
        { name: "Move up", icon: MOVE_UP, key: ALT + "↑", off: i <= 0, run: () => moveAgent(a.id, i - 1) },
        { name: "Move down", icon: MOVE_DOWN, key: ALT + "↓", off: i < 0 || i >= shown.length - 1, run: () => moveAgent(a.id, i + 1) },
        ...term,
        // its own settings, as the square on its row opens them
        ...(agentPrefsOf(a) ? [{ name: t("{agent} settings", { agent: a.name }), literal: true, icon: PREFS_GLYPH, sep: true, run: () => openAgentPrefs(a) }] : []),
        // its picks kept off sync, as an MCP server can be (chenxiang0010)
        ...(a.fields.length ? [{ name: HERE, icon: isHere(a) ? CHECK : HERE_GLYPH, sep: !agentPrefsOf(a), tip: t(HERE_TIP, { agent: a.name }), run: () => setAgentHere(a, !isHere(a)) }] : []),
        // for a config rewritten in a way magpie can't see: set it again anyway
        ...(reapply ? [{ name: "Apply again", icon: REAPPLY, sep: true, run: () => reapplyAgent(a) }] : []),
        ...(a.drift?.kind === "replaced" ? [{ name: "Keep current settings", icon: CHECK, run: () => keepAgent(a) }] : []),
        // everything magpie wrote comes out, what the user had goes back (Fate on Discord)
        ...(a.wired ? [{ name: "Disconnect from magpie", icon: UNPLUG, sep: !reapply, tip: t(DISCONNECT_TIP, { agent: a.name }), run: () => askDisconnect(a) }] : []),
        { name: "Hide", icon: EYE_OFF, sep: true, run: () => setAgentHidden(a, true) },
        ...magpie.actions?.("agent", { agent: { id: a.id, name: a.name } }) || [],
      ];
  openRowMenu(anchor, acts, at);
}
// openRowMenu: a small menu of acts under anchor, the one an agent row's
// right-click opens, and a model chip's
function openRowMenu(anchor, acts, at) {
  const box = el("div", "pop row-menu");
  box.setAttribute("role", "menu");
  const items = [];
  for (const o of acts) {
    if (o.sep) box.append(el("div", "rm-sep"));
    const b = el("button", "rm-item");
    b.type = "button";
    b.setAttribute("role", "menuitem");
    b.disabled = !!o.off;
    // a plugin's item (magpie.actions) is named in its own words
    b.append(svg(o.icon, 13, 1.5), el("span", "rm-name", o.literal ? o.name : t(o.name)));
    if (o.key) b.append(el("span", "rm-key", o.key));
    if (o.tip) b.title = o.tip;
    // an item that is off can say why, under its name and as its title
    if (o.why) { b.classList.add("has-why"); b.title = o.why; b.querySelector(".rm-name").append(el("span", "rm-why", o.why)); }
    // the click goes along, so an item that opens something below can
    // bring it into view (scrollOnPurpose)
    b.onclick = (e) => { e.stopPropagation(); closeAgentMenu(); o.run(e); };
    hoverFocus(b);
    box.append(b);
    if (!o.off) items.push(b);
  }
  document.body.append(box);
  placeMenu(box, anchor, "left", -4, at);
  anchor.classList.add("open");
  const outside = (e) => { if (!box.contains(e.target) && !anchor.contains(e.target)) closeAgentMenu(); };
  // a long menu scrolls inside itself; only a scroll outside it closes it
  const scroll = (e) => { if (scrollCloses(box, e)) closeAgentMenu(); };
  const keys = (e) => {
    const k = items.indexOf(document.activeElement);
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeAgentMenu(); anchor.focus(NO_SCROLL); }
    else if (e.key === "Tab") closeAgentMenu();
    else if ((e.key === "ArrowDown" || e.key === "ArrowUp") && items.length) {
      stepFocus(e, items, k);
    }
  };
  document.addEventListener("mousedown", outside, true);
  document.addEventListener("keydown", keys, true);
  document.addEventListener("scroll", scroll, true);
  addEventListener("resize", closeAgentMenu);
  agentMenu = { box, anchor, outside, keys, scroll };
  items[0]?.focus(NO_SCROLL);
}

// Claude Code's tiers, each a model of its own, in one button
const TIERS = ["opus", "sonnet", "haiku", "fable"];
// and each an effort of its own (#536), in the same menu, under its model
const TIER_EFFORTS = TIERS.map((tier) => tier + " effort");
// fields that fall back to the agent's model when unset ("smol", not
// "small", another agent's own picker)
const FOLLOWS_MODEL = [...TIERS, "subagents", "smol", "slow"];
// omp's roles share one square (#1397); unset, what omp does
const OMP_UNSET = {
  plan: "omp's own pick", vision: "omp's own pick", advisor: "the slow role's model, else omp's own pick",
  commit: "the smol role's model", tiny: "the smol role's model", memory: "the tiny role's model, else the smol role's",
};
const OMP_OWN_PICK = Object.keys(OMP_UNSET);
const OMP_ROLES = ["subagents", "smol", "slow", ...OMP_OWN_PICK];
// omp or one of its named profiles (omp#<name>)
const ompAgent = (a) => a.id.split("#")[0] === "omp";
// the roles a square lists; a field one of their levels
const menuRoles = (a) => ompAgent(a) ? OMP_ROLES : TIERS;
const roleLevel = (label) => TIER_EFFORTS.includes(label) || OMP_ROLES.some((r) => label === r + " thinking");
const grouped = (a, f) => menuRoles(a).includes(f.label) || roleLevel(f.label);
// fields that take a model, as the model picker opens for them
const ROLE_MODELS = [...FOLLOWS_MODEL, ...OMP_OWN_PICK];
// agents with no default model of their own, whose Default leaves the pick
// to them (#709)
const PICKS_ITSELF = ["pi", "omo", "prime-agent", "mu"];

// A field that follows the model unless set is a small square after the
// pickers, which a row has no room for (#469, Yc on Discord).
const SUB_EFFORT = "subagent effort";
// the model magpie puts every Codex (or Claude Desktop) subagent on,
// whatever its lead asked for (willz on Discord, #1633)
const SUB_MODEL = "subagent model";
// DeepSeek Harness's compaction square: the model the gateway puts its
// compactions on, not the session's, whose provider may be out of its
// limit (Musikrv77852 on X, #5395)
const COMPACT_MODEL = "compaction model";
const COMPACT_UNSET = "the session's model";
const leadPicks = (a, f) => f.label === "subagents" && a.id === "codex";
const LEAD_PICKS = "The model a subagent starts on when Codex's lead names none; the lead may still name another. To hold every subagent to one model, set the subagent model";
// Codex's two subagent squares read alike (the owner, HoGee_xxl on X): the
// card shows the subagent model alone. A pick there, Lead's pick again too
// (luckymanjc), takes away Codex's [agents] default_subagent_model, said
// till then. With none of magpie's models to pick, Codex's square stays.
const codexSub = (a) => a.id === "codex" && a.fields.some((f) => f.label === SUB_MODEL && (f.options.length || f.value));
const codexOwnSub = (a, f) => f.label === "subagents" && codexSub(a);
// named rows in Codex's settings: no square too (the owner, 10-25)
const hermesBot = (f) => f.key.startsWith("profile:");
// Pi's protocol, the api magpie's models are asked on (pi_protocol.go): a
// row of its own in the opened row, not a control on the row
const protocolField = (f) => f.label === "protocol";
const codexRowed = (a, f) => a.id === "codex" && !gatewayMode && f.label === SUB_MODEL;
// Lead's pick ("") takes the model the lead names; Same as the lead holds
// every subagent to the lead's own (cleverpigo on X)
const CODEX_SUB_LEAD = "lead";
const LEADS_PICK = "Lead's pick";
const SAME_AS_LEAD = "Same as the lead";
const SUB_MODEL_UNSET = "The lead picks each subagent's model, or the lead's own ({model}) if it names none. Pick one here to use it for every subagent.";
const SUB_MODEL_UNSET_PLAIN = "The lead picks each subagent's model, or the lead's own if it names none. Pick one here to use it for every subagent.";
const SUB_MODEL_LEAD = "Every subagent runs on the lead's model ({model}), even when the lead names another. Lead's pick lets the lead choose again.";
const SUB_MODEL_LEAD_PLAIN = "Every subagent runs on the lead's model, even when the lead names another. Lead's pick lets the lead choose again.";
const SUB_MODEL_SET = "Every subagent runs on this model, even when the lead names another. Lead's pick lets the lead choose again.";
const SUB_MODEL_OLD = "Codex's config still starts subagents on {model} when the lead names none; picking here replaces it.";
// codexSubSaid: the subagent model's name, what it does
function codexSubSaid(a, f) {
  const opt = optionFor(f, f.value);
  const main = a.fields.find((x) => x.key === "model");
  const lead = main && (optionFor(main, main.value)?.label || main.value);
  const old = a.fields.find((x) => x.label === "subagents")?.value;
  const name = f.value === CODEX_SUB_LEAD ? t(SAME_AS_LEAD) : f.value ? opt?.label || f.value : t(LEADS_PICK);
  const line = f.value === CODEX_SUB_LEAD ? (lead ? t(SUB_MODEL_LEAD, { model: lead }) : t(SUB_MODEL_LEAD_PLAIN))
    : f.value ? t(SUB_MODEL_SET) : (lead ? t(SUB_MODEL_UNSET, { model: lead }) : t(SUB_MODEL_UNSET_PLAIN)) + (old ? "\n" + t(SUB_MODEL_OLD, { model: optionFor(a.fields.find((x) => x.label === "subagents"), old)?.label || old }) : "");
  return { name, line, old, lead };
}
const extra = (f) => f.key === "tiers" || FOLLOWS_MODEL.includes(f.label) || f.label === "sign-in" || toggled(f) || f.label === SUB_EFFORT || f.label === SUB_MODEL || f.label === COMPACT_MODEL;
const EXTRA_GLYPH = {
  subagents: "M4.5 2.75v10.5M4.5 9.25c0-2.2 1.6-3.75 3.9-3.75h3.35M9.9 3.6l1.9 1.9-1.9 1.9",
  // a feather for omp's smol role, an hourglass for its slow one
  smol: "M12.75 3.25c-4.5 0-8 3.5-8 8v1.5M12.75 3.25c0 4-2.75 7-6.75 7.25M4.75 12.75l-1.5 1.5",
  slow: "M4.5 2.5h7M4.5 13.5h7M5.25 2.5c0 3 5.5 3 5.5 5.5s-5.5 2.5-5.5 5.5M10.75 2.5c0 3-5.5 3-5.5 5.5s5.5 2.5 5.5 5.5",
  tiers: "M8 2.6 2.75 5.4 8 8.2l5.25-2.8zM2.75 8.1 8 10.9l5.25-2.8M2.75 10.8 8 13.6l5.25-2.8",
  "sign-in": "M8 2.5a2.75 2.75 0 1 1 0 5.5 2.75 2.75 0 0 1 0-5.5zM3 13.5c.4-2.4 2.4-3.9 5-3.9s4.6 1.5 5 3.9",
  ultracode: "M3 4.25h4M3 8h2.5M3 11.75h4M9.5 4.25l3.5 3.75-3.5 3.75",
  statusline: "M2.75 3.25h10.5v9.5H2.75zM2.75 10h10.5M4.75 11.4h3.5",
  // the subagents' branch, with effort's rising bars after it
  [SUB_EFFORT]: "M3.25 2.75v10.5M3.25 9.25c0-2.2 1.6-3.75 3.9-3.75h.6M9.25 13.25v-2M11.5 13.25v-4M13.75 13.25v-6",
  // the subagents' branch, ending on a pin: their model, set by magpie
  [SUB_MODEL]: "M4 2.75v10.5M4 9.25c0-2.2 1.6-3.75 3.9-3.75h1.1M11.75 3.25a2.25 2.25 0 1 1 0 4.5 2.25 2.25 0 0 1 0-4.5zM11.75 7.75v4",
  // two corners drawn in: a conversation compacted
  [COMPACT_MODEL]: "M3 3l3.25 3.25M6.25 3.5v2.75H3.5M13 13l-3.25-3.25M9.75 12.5V9.75h2.75",
};
const SAME_SESSION = "Same as the session";
function extraField(a, f) {
  if (toggled(f)) return fieldToggle(a, f);
  const said = f.label === SUB_MODEL && codexSub(a) ? codexSubSaid(a, f) : null;
  const set = !!(f.value || f.custom || said?.old);
  const b = el("button", "field extra" + (set ? " set" : ""));
  b.append(svg(EXTRA_GLYPH[f.label] || EXTRA_GLYPH.tiers, 13, 1.5));
  const opt = optionFor(f, f.value);
  b.title = said ? t("{label}: {value}", { label: t(f.label), value: said.name }) + "\n" + said.line
    : f.label === SUB_EFFORT ? subEffortTitle(a, f, opt) : f.menu ? menuTitle(f)
    : t("{label}: {value}", { label: t(f.label), value: t(opt?.label || f.value || (f.label === SUB_MODEL ? "the model the lead asks for" : f.label === COMPACT_MODEL ? COMPACT_UNSET : leadPicks(a, f) ? "the lead's pick, else same as model" : "same as model")) }) + (opt?.note && !FOLLOWS_MODEL.includes(f.label) ? "\n" + t(opt.note) : "") + (leadPicks(a, f) ? "\n" + t(LEAD_PICKS) : "");
  b.setAttribute("aria-label", b.title);
  b.dataset.key = f.key;
  // the menu as the state is now
  b.onclick = (ev) => {
    const now = f.key === "tiers" && state.agents.find((x) => x.id === a.id);
    openPicker(now || a, (now && tierMenu(now)) || f, b, ev);
  };
  return b;
}

// menuTitle: a menu square's title, its summary and then each of its entries
function menuTitle(f) {
  return t("{label}: {value}", { label: t(f.label), value: f.summary }) + "\n" + f.options.map((o) => `${t(o.label)}: ${o.note}`).join("\n");
}

// subEffortTitle: the effort subagents start at, and unset, what that means:
// Codex runs one at the session's effort, or, given a model of its own, at
// that model's default; Claude Code's (#536), including Desktop's Code
// tab, at the effort its request asks for
function subEffortTitle(a, f, opt) {
  return t("{label}: {value}", { label: t(f.label), value: effortName(opt || { value: f.value }) }) +
    (f.value ? "" : "\n" + t("the session's effort, or the subagent model's own default"));
}

// agentPrefsButton: the panel's line that opens the agent's own settings
// (openAgentPrefs), named as its other lines are
function agentPrefsButton(a) {
  const b = el("button", "field side agent-prefs-open");
  b.type = "button";
  const c = el("span", "chev");
  c.append(svg(CHEV_R, 10, 1.6));
  // what is in it, by the rows' own names
  homeAgentPrefRows();
  const names = agentPrefsOf(a).map((id) => $("#" + id)).filter((r) => !r.hidden).map((r) => r.querySelector(".name").textContent);
  if (a.telemetry) names.push(t("Telemetry"));
  b.append(el("span", "k", t("Settings")), el("span", "v", names.join(" · ")), c);
  b.title = t("{agent} settings", { agent: a.name });
  b.setAttribute("aria-label", b.title);
  b.setAttribute("aria-haspopup", "dialog");
  b.onclick = (ev) => { ev.stopPropagation(); openAgentPrefs(a); };
  return b;
}

// launchButton copies the command that starts an agent on magpie, for one
// that takes the gateway only from its environment (agy)
function launchButton(a) {
  const b = el("button", "field extra launch");
  b.type = "button";
  b.append(svg(LAUNCH_GLYPH, 13, 1.5));
  b.title = (a.typed
    ? t("Type {command} in a new terminal to start {name} on magpie · click to copy the command for a terminal open now:", { command: a.typed, name: a.name })
    : t("{name} takes magpie only from its environment · click to copy the command that starts it:", { name: a.name })) + "\n" + a.launch;
  b.setAttribute("aria-label", b.title);
  b.onclick = (ev) => {
    ev.stopPropagation();
    copy(a.launch, t("Launch command"), null, t("Copied — run it to start {name} on magpie", { name: a.name }));
  };
  return b;
}
// launchSolo is the one control of an agent that takes magpie only from
// how it is started and has nothing else to set: the command, in words
function launchSolo(a) {
  const b = el("button", "field solo import launch-solo");
  b.type = "button";
  b.title = t("{name} takes magpie only from its environment · click to copy the command that starts it:", { name: a.name }) + "\n" + a.launch;
  b.append(icon("magpie"), el("span", "v empty", t("Copy launch command")));
  const c = el("span", "chev");
  c.append(svg(LAUNCH_GLYPH, 11, 1.5));
  b.append(c);
  b.onclick = (ev) => {
    ev.stopPropagation();
    copy(a.launch, t("Launch command"), null, t("Copied — run it to start {name} on magpie", { name: a.name }));
  };
  return b;
}
const LAUNCH_GLYPH = "M2.5 3.5h11v9h-11zM5 6.5l2 1.75L5 10M8.5 10h2.5";

function tierMenu(a) {
  const omp = ompAgent(a);
  const tiers = a.fields.filter((f) => menuRoles(a).includes(f.label));
  if (!tiers.length || !tiers.some((f) => f.options.length)) return null;
  const main = a.fields.find((f) => f.key === "model");
  const mainName = main && (optionFor(main, main.value)?.label || main.value);
  const unset = (f) => omp && OMP_OWN_PICK.includes(f.label) ? t(OMP_UNSET[f.label])
    : main ? t("same as model ({model})", { model: mainName }) : t("the chat's model; for a Claude chat, its provider's model of the tier");
  // a tier's effort, or an omp role's thinking level
  const effortOf = (f) => a.fields.find((e) => (e.label === f.label + " effort" || e.label === f.label + " thinking") && (e.options.length || e.value));
  const level = (e) => e?.value ? effortName(optionFor(e, e.value) || { value: e.value }) : "";
  const custom = tiers.filter((f) => f.value || effortOf(f)?.value);
  const name = (f) => optionFor(f, f.value)?.label || f.value;
  return {
    key: "tiers", label: omp ? "roles" : "tiers", value: "", menu: true, custom: custom.length > 0,
    summary: custom.length ? custom.map((f) => level(effortOf(f)) ? `${t(f.label)} (${level(effortOf(f))})` : t(f.label)).join(", ") : main ? t("same as model") : t("not set"),
    options: tiers.flatMap((f) => {
      const e = effortOf(f);
      // an omp role: one line, its level picked after its model (hongzaitou on X)
      const model = {
        value: f.key, label: t(f.label), icon: optionFor(f, f.value)?.icon || (main && optionFor(main, main.value)?.icon),
        note: (f.value ? name(f) : unset(f)) + (omp && level(e) ? " · " + level(e) : ""),
      };
      return e && !omp ? [model, { value: e.key, label: t(e.label), effortOf: e, note: level(e) || levelUnset(a) }] : [model];
    }),
  };
}

// Which effort a Claude Code tier runs at, said where both are picked
// (@lightwlh on X): unset, the session's (New sessions' effort, or /effort
// in it), so its button reads "follows session"; set, its own, whatever the
// session's is, and the session's effort's title says a tier with its own
// runs at that one. ownSaid puts line s in b's title, or takes it out;
// tierOwn reads f, a tier's effort just picked, as the slider's copy holds
// it, since the agent's own field still has the old value.
const ownSaid = (b, on, s) => b.title = b.title.replace(s = "\n" + t(s), "") + (on ? s : "");
const tierOwn = (a, b, f) => ownSaid(b, a.fields.some((x) => TIER_EFFORTS.includes(x.label) && (x.label === f?.label ? f.value : x.value)), "A tier with an effort of its own runs at that one");
function tierSaid(b, v) {
  ownSaid(b, v, "Used whatever the session's effort or /effort is");
  if (!v) b.querySelector(".v").textContent = t("follows session");
}
// levelUnset: what a role's level is when none is set
const levelUnset = (a) => ompAgent(a) ? t("the session's thinking level") : t("the effort Claude Code asks for");

// The tray panel has no scrollbars to speak of, so it grows to fit instead.
// The agents' scroll unrolls and rolls up on these, in app.css as in the
// panel's own height.
const UNROLL = { ms: 340, ease: ".23,1,.32,1" };
// A row opens and closes on a critically damped spring, as iOS moves things:
// it sets off gently, not at a jump, and settles without a long tail. The
// curve is that spring fitted to a cubic-bezier, which the panel's edge can
// take too; app.css has the same (--row-spring).
const ROW_OPEN = { ms: 320, ease: ".25,.3,.1,1" };
const ROW_CLOSE = { ms: 260, ease: ".25,.3,.1,1" };
const ROLLUP = { ms: 260, ease: ".23,1,.32,1" };
// a tab picked: --ease-out, as .nav-hl
const TAB_GLIDE = { ms: 240, ease: ".23,1,.32,1" };

// tintPanel hands the colour the panel's page shows to the system, to paint
// under the page, which then leaves its own background clear: the page is
// drawn a frame or two after the panel grows, and what shows at the new edge
// meanwhile is that colour, not a dark band. ms is how long a change of theme
// fades.
async function tintPanel(ms = 0) {
  if (mode !== "panel") return;
  const probe = tintPanel.probe || (tintPanel.probe = document.body.appendChild(el("div", "tint-probe")));
  const c = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
  c.fillStyle = "#010203";
  const none = c.fillStyle;
  c.fillStyle = getComputedStyle(probe).backgroundColor;
  if (c.fillStyle === none) return; // a colour the canvas can't read
  // what the page shows: its thin paint over the webview's white
  const paint = c.fillStyle;
  c.fillStyle = "#fff";
  c.fillRect(0, 0, 1, 1);
  c.fillStyle = paint;
  c.fillRect(0, 0, 1, 1);
  const rgba = [...c.getImageData(0, 0, 1, 1).data].join(",");
  if (rgba === tintPanel.last) return;
  tintPanel.last = rgba;
  try {
    const r = await api("window/tint?c=" + rgba + "&ms=" + ms, {});
    document.body.classList.toggle("tinted", !!r?.ok);
  } catch {
    tintPanel.last = null;
    document.body.classList.remove("tinted");
  }
}
if (mode === "panel") {
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => tintPanel(450));
}

// tintTitleBar paints Windows' own title bar the window's page colour, dark
// or light as the page is, so the bar and the page are one surface as on the
// Mac, not a grey strip above it (light over a dark page). wait lets a change
// of theme finish fading first: the colour read is where it ends.
function tintTitleBar(wait = 0) {
  if (mode !== "window" || web || !document.documentElement.classList.contains("win")) return;
  clearTimeout(tintTitleBar.t);
  tintTitleBar.t = setTimeout(async () => {
    const c = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    c.fillStyle = "#fff";
    c.fillRect(0, 0, 1, 1);
    c.fillStyle = getComputedStyle(document.body).backgroundColor;
    c.fillRect(0, 0, 1, 1);
    const [r, g, b] = c.getImageData(0, 0, 1, 1).data;
    const rgba = [r, g, b, 255].join(",");
    if (rgba === tintTitleBar.last) return;
    tintTitleBar.last = rgba;
    // the bar's own text and buttons light on a dark page, dark on a light one
    const dark = 0.2126 * r + 0.7152 * g + 0.0722 * b < 128;
    try { await api("window/titlebar?c=" + rgba + "&dark=" + (dark ? 1 : 0), {}); } catch { tintTitleBar.last = null; }
  }, wait);
}
if (mode === "window") {
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => tintTitleBar(460));
}

// extra is room about to be taken (or given back), e.g. by agents unrolling;
// glide moves the panel's edge there over time instead of at once.
// The panel is as tall as the tab showing, shrinking too (refeccd on
// Discord); a tab picked glides there. Margins count; tabs lay out at once.
function fit(extra = 0, glide) {
  if (mode !== "panel") return;
  const body = document.body, v = $("#view-agents"), tab = body.dataset.ptab, f = parseFloat, vs = getComputedStyle(v);
  delete body.dataset.ptab;
  const n = { agents: extra, usage: 0, stats: 0, routing: 0 };
  for (const c of v.children) {
    const cs = getComputedStyle(c), px = cs.display == "none" ? 0 : c.offsetHeight + f(cs.marginTop) + f(cs.marginBottom);
    const o = { agentsLead: "agents", agents: "agents", panelQuota: "usage", panelUsage: "stats", panelRouting: "routing" }[c.id];
    for (const t in n) if (!o || o == t) n[t] += px;
  }
  const h = Math.ceil(body.clientHeight - v.offsetHeight + f(vs.paddingTop) + f(vs.paddingBottom) + n[n[tab] === undefined ? "agents" : tab]);
  if (tab) body.dataset.ptab = tab;
  if (h === fit.last) return;
  fit.last = h;
  const still = !glide || calm();
  fitSend("window/fit?h=" + h + (still ? "" : "&ms=" + glide.ms + "&ease=" + glide.ease));
}
// fitSend asks for one height at a time: Wails serves requests on their own
// goroutines, so two fits could land in either order and the older keep the
// panel short (robot_yz on X). One asked meanwhile waits; only the latest goes.
function fitSend(path) {
  if (fitSend.busy) { fitSend.next = path; return; }
  fitSend.busy = true;
  api(path, {}).catch(() => {}).finally(() => {
    fitSend.busy = false;
    const next = fitSend.next;
    fitSend.next = null;
    if (next) fitSend(next);
  });
}


// ---------- what's new ----------
// After an update the window (or magpie web) shows each release's changes
// since the one last run, once; Settings' version row opens it again.
const ISSUES = "https://github.com/lovephilo/mini-magpie/issues/";
let whatsNewAsked = false;
// cliBehindOnce: the terminal's magpie is a copy, not the installer's
// link, so it can't follow updates (#531); advice once per load, window only
let cliBehindAsked = false;
function cliBehindOnce() {
  if (cliBehindAsked || mode === "panel" || !$("#modal").hidden) return; // another dialog owns the screen: the advice waits for the next load
  cliBehindAsked = true;
  if (!state?.cliBehind) return;
  const ed = el("div", "editor");
  const head = el("div", "ehead");
  head.append(el("b", "", t("The `magpie` command is a copy")));
  ed.append(head);
  ed.append(el("p", "lib-confirm", t("The `magpie` command at {path} is a copied file, not the installer's link to the app: it won't follow the app's updates, and an old copy can break what a new one fixed. Re-run the installer, or link it by hand.", { path: state.cliBehind })));
  const bar = el("div", "bar");
  const quiet = el("button", "text", t("Hide until the next version"));
  quiet.onclick = async (e) => {
    e.stopPropagation();
    try { await api("cli-behind/quiet", {}); } catch (err) { return statusErr(err); }
    closeConfirmAsk();
  };
  const ok = el("button", "text primary", t("OK"));
  ok.onclick = cancelAsk;
  bar.append(el("span", "grow"), quiet, ok);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  ok.focus(NO_SCROLL);
}
// configBlockedAsk: a folder magpie can't write (a ~/.config sudo made root's,
// YouWhat); its Repair dialog is in cfgblocked.js, loaded when needed
let configBlockedAsked = false;
const configBlockedAsk = (p) => mode !== "panel" && p && loadAsset("cfgblocked.js").then(() => magpieCore.cfgBlockedAsk(p));
async function whatsNewOnce() {
  if (whatsNewAsked || mode === "panel" || document.hidden || !$("#modal").hidden) return;
  whatsNewAsked = true;
  const w = await api(updatePath("whatsnew")).catch(() => null);
  // something else opened meanwhile: the notes wait for the next load
  if (!w?.show || !w.releases?.length || !$("#modal").hidden) { if (w?.show) whatsNewAsked = false; return; }
  api("whatsnew/seen", {}).catch(() => {});
  showWhatsNew(w.releases, true, { total: w.total });
}

// openWhatsNew: Settings' way back to the notes, up to the waiting update;
// last: the range picked (wnRange); a failed ask keeps the last shown
let wnKept = null;
async function openWhatsNew(b, last = "") {
  if (b) { b.disabled = true; b.classList.add("busy"); }
  const w = await api(updatePath("whatsnew?all=1" + (last && "&last=" + last))).catch(() => null);
  if (b) { b.disabled = false; b.classList.remove("busy"); }
  let list = w?.releases || [], failed = !w || !!w.error;
  if (!failed) wnKept = list;
  else if (!list.length && wnKept) list = wnKept;
  if (!list.length && !w?.current) return status(t("Couldn't load the release notes"), "err");
  showWhatsNew(list, false, { failed, current: w?.current, url: w?.url, last, retry: () => openWhatsNew(null, last) });
}

// The release notes' dialogs (What's new, the update's ask) are in
// whatsnew.js, loaded when one opens; the tray's panel restarts as before.
const notesJS = () => loadAsset("whatsnew.js");
const showWhatsNew = (...a) => notesJS().then(() => magpieCore.wnShow(...a));
async function confirmUpdate(u, go, b) {
  if (mode === "panel" || !$("#modal").hidden) return go();
  b?.classList.add("busy");
  try { await notesJS(); } catch { b?.classList.remove("busy"); return go(); }
  return magpieCore.wnConfirm(u, go, b);
}


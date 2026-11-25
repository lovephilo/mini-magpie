// Model picker popover and saved profiles bar.

// ---------- picker ----------

function score(q, o) {
  if (!q) return 1;
  const lv = o.value.toLowerCase(), ll = (o.label || "").toLowerCase();
  if (lv === q || ll === q) return 100;
  if (lv.startsWith(q) || ll.startsWith(q)) return 60;
  if (lv.includes(q) || ll.includes(q)) return 40;
  let i = 0;
  for (const ch of lv) if (ch === q[i]) i++;
  if (i === q.length) return 20;
  if ((o.note || "").toLowerCase().includes(q) || (o.group || "").toLowerCase().includes(q)) return 10;
  return 0;
}

// popTop is the highest a popover's top edge may go, pad under the window's
// own chrome: on a Mac window the traffic lights are drawn over the page's
// header.top, so a list that opens upward in a short window stops under it
function popTop(pad) {
  const b = document.body.classList;
  if (!b.contains("window") || !b.contains("mac")) return pad;
  const head = document.querySelector("header.top");
  return Math.max(0, head ? head.getBoundingClientRect().bottom : 0) + pad;
}

function placePop(anchor, w, h) {
  const pop = $("#pop");
  const r = anchor.getBoundingClientRect(), pad = 8, top = popTop(pad);
  w = Math.min(w, innerWidth - pad * 2);
  // a window too short for it holds it to the room between the chrome and
  // the foot, and its list scrolls, rather than running off the bottom
  const most = innerHeight - pad - top;
  pop.style.maxHeight = "";
  if (!(parseFloat(getComputedStyle(pop).maxHeight) <= most)) pop.style.maxHeight = most + "px";
  h = Math.min(h, most);
  pop.style.width = w + "px";
  let x = Math.max(pad, Math.min(r.left, innerWidth - w - pad));
  let y = r.bottom + 5;
  pop.classList.remove("up");
  pop.style.left = x + "px";
  // it grows out of the button's middle, or near the edge it's held to
  pop.style.setProperty("--ox", Math.max(16, Math.min(w - 16, r.left + r.width / 2 - x)) + "px");
  // h is the most it can be: opened upward, its bottom edge is held to the
  // button, so a short list sits on the button rather than h above it
  if (y + h > innerHeight - pad && r.top - 5 - h >= top) {
    pop.classList.add("up");
    pop.style.top = "auto";
    pop.style.bottom = innerHeight - r.top + 5 + "px";
    holdPop(pop, r.top - 5 - top);
    return;
  }
  if (y + h > innerHeight - pad) y = Math.max(top, innerHeight - pad - h);
  pop.style.bottom = "auto";
  pop.style.top = y + "px";
  holdPop(pop, innerHeight - pad - y);
}

// holdPop keeps the pop to the room it was placed in: on a phone it grew
// past h, and a picker opened upward ran off the top
function holdPop(pop, room) {
  if (!(parseFloat(getComputedStyle(pop).maxHeight) <= room)) pop.style.maxHeight = room + "px";
}

// an agent's switch: a square a click turns on or off, lit while on.
const TOGGLES = {
  ultracode: { label: "ultracode", note: "Claude plans a workflow for each substantive task", said: "{agent} ultracode → {value}" },
  // its note is the agent's own, on its field's on (Codex's footer isn't Claude Code's)
  statusline: { label: "status line", said: "{agent} status line → {value}" },
};
function toggled(f) { return Object.hasOwn(TOGGLES, f.key); }
function fieldToggle(a, f) {
  const k = TOGGLES[f.key];
  const on = f.value === "on";
  const b = el("button", "field extra" + (on ? " set" : ""));
  b.append(svg(EXTRA_GLYPH[f.key], 13, 1.5));
  b.title = t("{label}: {value}", { label: t(k.label), value: t(on ? "on" : "off") }) + "\n" + t(k.note || f.options?.find((o) => o.value == "on")?.note || "");
  b.setAttribute("aria-label", b.title);
  b.setAttribute("aria-pressed", String(on));
  b.dataset.key = f.key;
  b.onclick = async (ev) => {
    ev.stopPropagation();
    try {
      state = await api("set", { agent: a.id, field: f.key, value: on ? "" : "on" });
      renderAgents();
      saidOk(t(k.said, { agent: a.name, value: t(on ? "off" : "on") }));
    } catch (e) { statusErr(e); }
  };
  return b;
}

// oneRowPerModel: an alias and its dated id (claude-opus-4-5 and
// claude-opus-4-5-20251101, models.dev's two names of one model) are one
// row, the alias's; the dated one's while it is the value set, or starred
// where the alias isn't, so a pick or a star made before still shows (#496).
function oneRowPerModel(options, cur) {
  const byValue = new Map(options.map((o) => [o.value, o]));
  const gone = new Set();
  for (const o of options) {
    const alias = o.alias && byValue.get(o.alias);
    if (alias) gone.add(o.value === cur || (alias.value !== cur && isFavorite(o) && !isFavorite(alias)) ? alias : o);
  }
  return options.filter((o) => !gone.has(o));
}

// foldSame: magpie's rows for the account the agent is signed in to itself
// fold into one row a click opens, after the agent's own rows of its group;
// the value set keeps its row (#496), and a query shows every row.
function foldSame(items) {
  if (!pick.modelPicker || pick.groupFilter === "favorites" || $("#q").value.trim()) return items;
  const same = items.filter((o) => o.same && o.value !== pick.field.value);
  if (!same.length) return items;
  const first = same[0];
  const row = { fold: true, open: !!pick.unfold, n: same.length, group: first.group, icon: first.icon,
    account: (first.note || "").replace(/ · via magpie$/, "") };
  const out = items.filter((o) => !same.includes(o));
  const own = out.findLastIndex((o) => o.group === first.group);
  out.splice(own >= 0 ? own + 1 : items.indexOf(first), 0, row, ...(pick.unfold ? same : []));
  return out;
}

// toggleFold opens or closes the folded rows, the fold's row staying under
// the pointer (or the keys' cursor) where it was
function toggleFold() {
  pick.unfold = !pick.unfold;
  filter((o) => o.fold);
}

// unservedRows: the user's routing groups the field doesn't offer, last in
// the groups' section with why (field.unserved), so none is gone from the
// picker without a word (@CHENGJIAHEGOXIS on X: DeepSeek-API-Agents, on
// on the Routing page, was in no section of Codex's). One the gateway
// serves, which only the agent's own lists leave out, is picked as any
// other and put back in them (pick); the rest can't be picked.
const unservedRows = (f, only) => only ? [] : (f.unserved || []).map((u) => ({ ...u, group: ROUTING_GROUPS, note: t(u.why), unserved: !u.pick }));

// openPicker drops the option list under a field button. `only` narrows the
// options (the providers page offers one vendor's models at a time).
function openPicker(agent, field, anchor, ev, only) {
  ev.stopPropagation();
  const again = pick?.anchor === anchor;
  closePicker();
  if (again) return;
  const cur = field.value;
  let options = field.options.filter((o) => !only || only(o));
  // the picker's own choices, routing groups, each provider's, then the
  // agent's own models, which hid magpie's below the fold (abledo)
  const rest = options.filter((o) => !o.reset && o.group !== ROUTING_GROUPS);
  options = [...options.filter((o) => o.reset), ...options.filter((o) => !o.reset && o.group === ROUTING_GROUPS), ...unservedRows(field, only), ...rest.filter((o) => !o.direct), ...rest.filter((o) => o.direct)];
  const effortPicker = !only && (field.key === "effort" || field.label === "effort" || field.label === "thinking" || field.label === SUB_EFFORT || roleLevel(field.label));
  options = oneRowPerModel(options, cur);
  // models of one provider that would read alike say what tells them apart
  if (!effortPicker) {
    const tells = modelTells(options.filter((o) => !o.reset && !o.run && !o.custom), (o) => o.label || "", (o) => o.value, (o) => o.group || "");
    if (tells.size) options = options.map((o) => tells.has(o.value) && !o.reset && !o.run && !o.custom ? { ...o, tell: tells.get(o.value) } : o);
  }
  // the current model first, the rest in catalog order (effort keeps low →
  // high); its group stays as `home` for the rail (#1229)
  const groups = [...new Set(options.map((o) => o.group).filter(Boolean))];
  const i = options.findIndex((o) => o.value === cur);
  // Lifted out of its section, a model another provider lists by the same
  // name, in any case, says whose it is (renderList): WorkBuddy AI's
  // Deepseek-V4.1-Flash on top read as WorkBuddy's DeepSeek-V4.1-Flash,
  // and WorkBuddy AI's section, Hy4 alone, as if magpie had dropped it
  // (ADNANYURTSEVER3 on X).
  if (!effortPicker && !field.menu && i > 0) {
    const [c] = options.splice(i, 1);
    const name = (c.label || "").toLowerCase();
    const whose = !!name && !!c.group && c.group !== ROUTING_GROUPS && options.some((o) => o.group && o.group !== c.group && (o.label || "").toLowerCase() === name);
    options.unshift({ ...c, group: "", home: c.group, whose });
  }
  else if (i < 0 && cur && !only) options.unshift({ value: cur, note: t("current value") });
  // the agent's own default: magpie's wiring comes out and the key is removed
  if (FOLLOWS_MODEL.includes(field.label)) {
    const main = agent.fields.find((f) => f.key === "model");
    const mainName = main && (optionFor(main, main.value)?.label || main.value);
    options.unshift(main && leadPicks(agent, field) ? { value: "", label: t("Lead's pick"), note: t("{model} unless the lead names another", { model: mainName }), icon: optionFor(main, main.value)?.icon, reset: true }
      : main ? { value: "", label: t("Same as model"), note: mainName, icon: optionFor(main, main.value)?.icon, reset: true }
      : { value: "", label: t("Not set"), note: t("the chat's model; for a Claude chat, its provider's model of the tier"), icon: agent.icon, reset: true });
  } else if (field.label === SUB_MODEL && codexSub(agent) && !options.some((o) => o.value === "")) {
    const said = codexSubSaid(agent, { ...field, value: "" });
    const main = agent.fields.find((f) => f.key === "model");
    const leadIcon = (main && optionFor(main, main.value)?.icon) || agent.icon;
    options.unshift({ value: "", label: t(LEADS_PICK), note: said.lead ? t("{model} unless the lead names another", { model: said.lead }) : t("the lead's model unless it names another"), icon: leadIcon, reset: true },
      { value: CODEX_SUB_LEAD, label: t(SAME_AS_LEAD), note: said.lead ? t("{model}, for every subagent", { model: said.lead }) : t("the lead's model, for every subagent"), icon: leadIcon, reset: true });
  } else if (!only && !field.menu && !field.onPick && !options.some((o) => o.value === "")) {
    // Pi picks the first provider signed in when none is set (#709)
    const note = agent.id === "reasonix" && ["model", "planner"].includes(field.key) ? "restore the previous {field} selection"
      : PICKS_ITSELF.includes(agent.id) && field.key === "model" ? "clears the default model; {agent} picks one on its own"
      : field.label === SUB_MODEL ? "each subagent on the model {agent}'s lead asks for"
      : field.label === COMPACT_MODEL ? "each compaction on the session's model"
      : ompAgent(agent) && OMP_OWN_PICK.includes(field.label) ? OMP_UNSET[field.label]
      : asideAccount(agent, field) ? "the account active in {agent}"
      : hermesBot(field) ? "put back what {agent} had before magpie"
      : "what {agent} ships with";
    options.unshift({ value: "", label: t("Default"), note: t(note, { agent: agent.name, field: t(field.label) }), icon: agent.icon, reset: true });
  }
  // Default is the agent as installed; this is the agent as it was before
  // magpie, beside it so the two aren't taken for each other
  if (agent.wired && field.key === "model" && !only && !field.menu && !field.onPick) {
    const at = options.findIndex((o) => !o.reset);
    options.splice(at < 0 ? options.length : at, 0, { value: "\0disconnect", label: t("Disconnect from magpie"), note: t("put back what {agent} had before magpie", { agent: agent.name }), svg: UNPLUG, reset: true, run: () => askDisconnect(agent) });
  }
  const modelPicker = (["model", "small", "large", SUB_MODEL, COMPACT_MODEL, "executor", "planner", ...ROLE_MODELS].includes(field.label) || hermesBot(field)) && !only;
  pick = { agent, field, options, groups, anchor, cursor: 0, free: !only && !field.menu, modelPicker, effortPicker, groupFilter: "all" };
  if (modelPicker) { readSpeeds(); readLoads(); }
  anchor.classList.add("open");
  const pop = $("#pop");
  pop.classList.toggle("model-picker", modelPicker);
  pop.classList.toggle("effort-picker", effortPicker);
  // a choice explained in a sentence (Codex's sign-in) shows all of it
  pop.classList.toggle("explained", field.label === "sign-in");
  pop.hidden = false;
  $("#effortControl").hidden = !effortPicker;
  pop.querySelector(".search").hidden = effortPicker;
  pop.querySelector(".picker-body").hidden = effortPicker;
  placePop(anchor, ...pickSize(pick));
  if (effortPicker) {
    renderEffortPicker();
    $("#effortRange").focus();
    return;
  }
  const q = $("#q");
  q.value = "";
  q.placeholder = field.placeholder || (modelPicker && extra(field) ? t("{field} — filter, or type any model id…", { field: t(field.label) }) : modelPicker ? t("Filter, or type any model id…") : t("Filter {field}…", { field: t(field.label) }));
  filter();
  // On touch screens leave the keyboard closed until the filter is tapped,
  // so opening a model list leaves room to browse its choices.
  if (!web || !matchMedia("(pointer: coarse)").matches) q.focus();
}

function pickSize(p) {
  return p.effortPicker ? [232, 96] : p.modelPicker ? [Math.min(490, innerWidth - 16), Math.min(420, innerHeight - 16)] : [p.options.some((o) => o.note && o.note !== o.value) ? 372 : 300, 340];
}

// a resize moves an open picker with its button, frame by frame while the
// page settles, or closes it once the button is out of sight (#1134); a
// touch keyboard only moves it
function followPick(n, last) {
  if (!pick) return;
  const a = pick.anchor, r = a.getBoundingClientRect(), k = r.left + " " + r.bottom;
  if (!a.isConnected || (!matchMedia("(pointer: coarse)").matches && (r.bottom < 0 || r.top > innerHeight || r.right < 0 || r.left > innerWidth))) return closePicker();
  if (k != last) { placePop(a, ...pickSize(pick)); n = 0; }
  if (n < 9) followPick.f = requestAnimationFrame(() => followPick(n + 1, k));
}
addEventListener("resize", () => followPick(cancelAnimationFrame(followPick.f)));

function effortName(option) {
  // the agent's default, with the level it takes then when the agent says
  // (Codex: the model's default_reasoning_level), so Default doesn't read
  // as a level of its own that turned into medium (lgtm)
  if (!option?.value) return option?.takes ? t("default ({level})", { level: t(option.takes) }) : t("default");
  return t(option.label || option.value);
}

// The thinking levels agents name, lowest first; off and none are no
// thinking at all.
const EFFORT_ORDER = ["off", "none", "minimal", "low", "medium", "high", "xhigh", "max"];

// effortStops are an effort field's options with its value among them when
// it isn't one, as the panel's slider has its stops: a level in its place
// (max above high), anything else — unset, auto, one magpie doesn't know —
// first.
function effortStops(f) {
  const options = f?.options || [];
  if (!f || options.some((o) => o.value === f.value)) return options;
  const r = EFFORT_ORDER.indexOf(f.value);
  const i = r < 0 ? 0 : options.findIndex((o) => EFFORT_ORDER.indexOf(o.value) > r);
  const cut = i < 0 ? options.length : i;
  return [...options.slice(0, cut), { value: f.value }, ...options.slice(cut)];
}

// effortLit: how many of n bars an effort lights, as far as its stop goes
// among the levels: none for the default, off, none, auto or a value that
// isn't a level, all n for the highest.
function effortLit(f, n) {
  const levels = effortStops(f).filter((o) => o.value && !["off", "none", "auto"].includes(o.value) &&
    (EFFORT_ORDER.includes(o.value) || f.options?.includes(o)));
  const at = levels.findIndex((o) => o.value === f.value);
  return at < 0 ? 0 : Math.max(1, Math.round(((at + 1) / levels.length) * n));
}

// An effort level as four bars filled up to it.
function effortIcon(f) {
  const lit = effortLit(f, 4);
  const e = el("span", "ic effort-ic");
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 16 16");
  s.innerHTML = [4, 7, 10, 13].map((h, i) =>
    `<rect x="${1.25 + i * 3.6}" y="${14.5 - h}" width="2.6" height="${h}" rx="1" fill="currentColor" opacity="${i < lit ? 1 : 0.28}"/>`).join("");
  e.append(s);
  return e;
}

// effortBars: the panel's effort at a glance, three bars lit up to it.
function effortBars(f) {
  const e = el("span", "eff");
  e.dataset.l = effortLit(f, 3);
  e.append(el("i"), el("i"), el("i"));
  if (f) e.title = t("{label}: {value}", { label: t(f.label), value: effortName(optionFor(f, f.value) || { value: f.value }) });
  return e;
}

// effortSeg: an opened panel row's effort, as the effort picker's slider,
// drawn rather than native so the thumb glides from stop to stop. A level
// shows at once, bars and all; the write follows, in order, so a slow agent
// config never holds the thumb (巨卡).
function effortSeg(a, f) {
  // a value that isn't one of the levels offered is a stop of its own, as
  // the picker's current value is (shown as the lowest level, a touch wrote
  // that level over it)
  const options = effortStops(f);
  const last = Math.max(1, options.length - 1);
  const box = el("div", "effort-control");
  const head = el("div", "effort-head");
  const value = el("b");
  head.append(el("span", "", t(f.label)), value);
  const track = el("div", "eslide");
  track.tabIndex = 0;
  track.setAttribute("role", "slider");
  track.setAttribute("aria-label", t(f.label));
  track.setAttribute("aria-valuemin", "0");
  track.setAttribute("aria-valuemax", String(options.length - 1));
  const rail = el("span", "rail");
  rail.append(el("span", "fill"));
  const ticks = el("span", "effort-ticks");
  ticks.setAttribute("aria-hidden", "true");
  ticks.append(...options.map((_, i) => {
    const dot = el("i");
    dot.style.setProperty("--at", i / last);
    return dot;
  }));
  track.append(rail, ticks, el("span", "knob"));
  const ends = el("div", "effort-ends");
  ends.setAttribute("aria-hidden", "true");
  ends.append(el("span", "", effortName(options[0])), el("span", "", effortName(options[options.length - 1])));
  box.append(head, track, ends);
  let at = options.findIndex((o) => o.value === f.value);
  const show = (i) => {
    at = i;
    track.style.setProperty("--p", i / last);
    [...ticks.children].forEach((dot, j) => { dot.classList.toggle("on", j < i); dot.classList.toggle("cur", j === i); });
    value.textContent = effortName(options[i]);
    track.setAttribute("aria-valuenow", String(i));
    track.setAttribute("aria-valuetext", effortName(options[i]));
  };
  let saving = Promise.resolve();
  const commit = () => {
    const o = options[at];
    if (!o || o.value === f.value) return;
    f.value = o.value;
    box.closest(".row")?.querySelector(".ag-sum .eff")?.replaceWith(effortBars(f));
    saving = saving.then(async () => {
      state = await api("set", { agent: a.id, field: f.key, value: o.value });
      effortSaid(a, f, o);
    }).catch((e) => { statusErr(e); renderAgents(); });
  };
  const stopAt = (x) => {
    const r = rail.getBoundingClientRect();
    return Math.round(Math.max(0, Math.min(1, (x - r.left) / r.width)) * last);
  };
  track.onpointerdown = (ev) => {
    track.setPointerCapture(ev.pointerId);
    track.classList.add("drag");
    show(stopAt(ev.clientX));
  };
  track.onpointermove = (ev) => { if (track.classList.contains("drag")) show(stopAt(ev.clientX)); };
  track.onpointerup = track.onpointercancel = () => {
    if (!track.classList.contains("drag")) return;
    track.classList.remove("drag");
    commit();
  };
  track.onkeydown = (ev) => {
    const to = { ArrowLeft: at - 1, ArrowDown: at - 1, ArrowRight: at + 1, ArrowUp: at + 1, Home: 0, End: options.length - 1 }[ev.key];
    if (to === undefined) return;
    ev.preventDefault();
    show(Math.max(0, Math.min(options.length - 1, to)));
    commit();
  };
  show(at);
  return box;
}

// effortSaid: an effort set, and what the agent says of it, such as that an
// open Claude Code session keeps the level it started with.
function effortSaid(a, f, o) {
  const msg = `${a.name} ${t(f.label)} → ${effortName(o)}`;
  saidOk(msg);
}

function renderEffortPicker() {
  const range = $("#effortRange");
  const options = pick.options;
  const selected = Math.max(0, options.findIndex((o) => o.value === pick.field.value));
  range.max = String(Math.max(0, options.length - 1));
  range.value = String(selected);
  $("#effortTitle").textContent = t(pick.field.label);
  $("#effortMin").textContent = effortName(options[0]);
  $("#effortMax").textContent = effortName(options[options.length - 1]);
  // a dot at every level, so the stops show before the thumb gets there
  const ticks = $("#effortTicks");
  ticks.replaceChildren(...options.map((_, i) => {
    const dot = el("i");
    dot.style.setProperty("--at", options.length > 1 ? i / (options.length - 1) : 0);
    return dot;
  }));
  const update = () => {
    const i = Number(range.value);
    [...ticks.children].forEach((dot, j) => { dot.classList.toggle("on", j < i); dot.classList.toggle("cur", j === i); });
    $("#effortValue").textContent = effortName(options[i]);
    const fill = `${options.length > 1 ? 100 * i / (options.length - 1) : 0}%`;
    range.style.setProperty("--fill", fill);
    range.closest(".effort-track").style.setProperty("--fill", fill);
    range.setAttribute("aria-valuetext", effortName(options[i]));
  };
  range.oninput = update;
  range.onchange = () => {
    const opened = pick;
    const option = options[Number(range.value)];
    if (!opened || !option || option.value === opened.field.value) return;
    opened.field.value = option.value;
    const value = opened.anchor.querySelector(".v");
    if (value) {
      value.textContent = effortName(option);
      value.classList.toggle("empty", !option.value);
    }
    opened.anchor.querySelector(".effort-ic")?.replaceWith(effortIcon(opened.field));
    // a square (the subagents' effort) says it in its title, lit while set
    if (opened.field.label === SUB_EFFORT && !opened.anchor.classList.contains("ag-eff")) {
      opened.anchor.classList.toggle("set", !!option.value);
      opened.anchor.title = subEffortTitle(opened.agent, opened.field, option);
      opened.anchor.setAttribute("aria-label", opened.anchor.title);
    }
    // a tier's effort, opened from the tiers' square: that square's title
    // and light follow the level
    if ((roleLevel(opened.field.label) || opened.field.label === SUB_EFFORT) && opened.anchor.classList.contains("ag-eff")) {
      opened.anchor.title = t("{label}: {value}", { label: t(opened.field.label), value: option.value ? effortName(option) : levelUnset(opened.agent) });
      if (TIER_EFFORTS.includes(opened.field.label)) {
        tierSaid(opened.anchor, option.value);
        for (const b of opened.anchor.closest(".row.agent").querySelectorAll('.field[data-key="effort"]')) tierOwn(opened.agent, b, opened.field);
      }
      opened.anchor.setAttribute("aria-label", opened.anchor.title);
    } else if (roleLevel(opened.field.label)) {
      const menu = tierMenu(opened.agent);
      if (menu) {
        opened.anchor.classList.toggle("set", menu.custom);
        opened.anchor.title = menuTitle(menu);
        opened.anchor.setAttribute("aria-label", opened.anchor.title);
      }
    }
    // Persist every settled slider value, but keep the compact control open so
    // the user can compare adjacent levels. Queue writes to preserve ordering
    // when keyboard input changes several stops quickly.
    opened.effortSave = (opened.effortSave || Promise.resolve()).then(async () => {
      const next = await api("set", { agent: opened.agent.id, field: opened.field.key, value: option.value });
      state = next;
      effortSaid(opened.agent, opened.field, option);
    }).catch(statusErr);
  };
  range.onkeydown = (ev) => {
    if (ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); closePicker(); }
  };
  update();
}

// filter lists the options the query finds; keep: the row for the cursor,
// the first by default
function filter(keep) {
  if (!pick) return;
  const q = $("#q").value.trim().toLowerCase();
  let source = pick.options;
  if (pick.modelPicker && pick.groupFilter === "favorites") source = source.filter((o) => isFavorite(o));
  else if (pick.modelPicker && pick.groupFilter !== "all") source = source.filter((o) => (o.group || o.home) === pick.groupFilter || o.reset);
  const scored = source.map((o) => ({ o, i: pick.options.indexOf(o), s: score(q, o) })).filter((x) => x.s > 0);
  // with a query, best matches first; without, catalog order keeps the groups together
  // (and a model several providers serve, found by its name, fastest
  // first: modelSpeeds, axuhere on X)
  if (q) scored.sort((a, b) => b.s - a.s || (pick.modelPicker ? speedRank(a.o) - speedRank(b.o) : 0) || a.i - b.i);
  pick.items = scored.map((x) => x.o);
  const typed = $("#q").value.trim();
  if (typed && pick.free && ["model", "small", "large", "executor", "planner", ...ROLE_MODELS].includes(pick.field.label) && !pick.items.some((o) => o.value === typed)) {
    pick.items.push({ value: typed, note: t("use as typed"), custom: true });
  }
  // a picker that takes a name it doesn't list (a rule's agents: one known
  // only by its User-Agent) offers what is typed as the field reads it, or
  // the option that name already is
  const own = typed && pick.field.typed?.(typed);
  if (own) {
    const listed = pick.options.find((o) => o.value === own.value);
    if (!pick.items.includes(listed)) pick.items.push(listed || { ...own, custom: true });
  }
  pick.items = foldSame(pick.items);
  // a model the filter finds among those kept for routing groups, which
  // aren't offered: said why, rather than missing without a word
  pick.kept = pick.modelPicker && q ? (state?.unlisted || []).filter((m) => [m.id, m.name].some((s) => s?.toLowerCase().includes(q))).slice(0, 3) : [];
  pick.cursor = typeof keep === "function" ? Math.max(0, pick.items.findIndex(keep)) : 0;
  renderPickerRail();
  renderList();
}

function updatePickerRailSelection() {
  const rail = $("#pickerRail");
  const active = rail.querySelector(`.rail-item[data-group="${CSS.escape(pick?.groupFilter || "all")}"]`);
  for (const b of rail.querySelectorAll(".rail-item")) b.classList.toggle("on", b === active);
  const thumb = rail.querySelector(".rail-thumb");
  if (active && thumb) {
    thumb.style.opacity = "1";
    thumb.style.transform = `translate3d(0, ${active.offsetTop}px, 0)`;
  }
}

function switchPickerGroup(id) {
  if (!pick?.modelPicker || id === pick.groupFilter) return;
  const railItems = [...$("#pickerRail").querySelectorAll(".rail-item")];
  const from = railItems.findIndex((b) => b.dataset.group === pick.groupFilter);
  const to = railItems.findIndex((b) => b.dataset.group === id);
  pick.groupFilter = id;
  updatePickerRailSelection();
  $("#q").focus();

  const list = $("#list");
  pick.groupAnimation?.cancel();
  const reduced = calm();
  if (reduced) { filter(); return; }
  const direction = to >= from ? 1 : -1;
  const token = (pick.groupTransition || 0) + 1;
  pick.groupTransition = token;
  const out = list.animate([
    { opacity: 1, transform: "translate3d(0, 0, 0)" },
    { opacity: 0, transform: `translate3d(${-direction * 5}px, 0, 0)` },
  ], { duration: 75, easing: "cubic-bezier(.4, 0, 1, 1)", fill: "forwards" });
  pick.groupAnimation = out;
  out.finished.then(() => {
    if (!pick || pick.groupTransition !== token) return;
    out.cancel();
    filter();
    const incoming = list.animate([
      { opacity: 0, transform: `translate3d(${direction * 7}px, 0, 0)` },
      { opacity: 1, transform: "translate3d(0, 0, 0)" },
    ], { duration: 190, easing: "cubic-bezier(.22, 1, .36, 1)" });
    pick.groupAnimation = incoming;
  }).catch(() => {});
}

// a rail icon's name, beside it on the right: the browser's own tooltip
// came up under the pointer, over the icon below — Devin's name on ZCode's
// Z, as if that were ZCode's (Elan on X). Hovering from one icon to the
// next moves it at once; the first waits a moment, as a tooltip does.
let railTip = null, railTipTimer = 0, railTipShownAt = 0;
function showRailTip(b, now) {
  clearTimeout(railTipTimer);
  const warm = railTip?.classList.contains("on") || performance.now() - railTipShownAt < 400;
  const show = () => {
    if (!b.isConnected || !pick?.modelPicker) return;
    if (!railTip) { railTip = el("div", "rail-tip"); railTip.setAttribute("role", "tooltip"); document.body.append(railTip); }
    railTip.textContent = b.getAttribute("aria-label");
    const r = b.getBoundingClientRect(), w = railTip.offsetWidth;
    const right = r.right + 8 + w <= innerWidth - 4;
    railTip.style.left = (right ? r.right + 8 : Math.max(4, r.left - 8 - w)) + "px";
    railTip.style.top = r.top + r.height / 2 + "px";
    railTip.classList.toggle("left", !right);
    railTip.classList.add("on");
    railTipShownAt = performance.now();
  };
  if (now || warm) show(); else railTipTimer = setTimeout(show, 450);
}
function hideRailTip() {
  clearTimeout(railTipTimer);
  if (railTip?.classList.contains("on")) { railTip.classList.remove("on"); railTipShownAt = performance.now(); }
}
$("#pickerRail").addEventListener("scroll", hideRailTip, { passive: true });

function renderPickerRail() {
  const rail = $("#pickerRail");
  rail.hidden = !pick?.modelPicker;
  if (!pick?.modelPicker) { rail.replaceChildren(); rail.dataset.signature = ""; return; }
  const groups = pick.groups;
  const signature = groups.join("\u001f");
  if (rail.dataset.signature !== signature) {
    rail.replaceChildren();
    rail.dataset.signature = signature;
    rail.append(el("span", "rail-thumb"));
    const add = (id, title, child) => {
      const b = el("button", "rail-item");
      b.dataset.group = id;
      b.setAttribute("aria-label", title);
      b.append(child);
      b.onclick = () => { hideRailTip(); switchPickerGroup(id); };
      b.onpointerenter = () => showRailTip(b, false);
      b.onpointerleave = hideRailTip;
      b.onfocus = () => { if (b.matches(":focus-visible")) showRailTip(b, true); };
      b.onblur = hideRailTip;
      rail.append(b);
    };
    add("all", t("All models"), svg("M3 3h4v4H3zM9 3h4v4H9zM3 9h4v4H3zM9 9h4v4H9z", 15, 1.4));
    add("favorites", t("Favorites"), svg("m8 2 1.8 3.7 4.1.6-3 2.9.7 4.1L8 11.4l-3.6 1.9.7-4.1-3-2.9 4.1-.6z", 16, 1.4));
    if (groups.length) rail.append(el("span", "rail-sep"));
    for (const group of groups) {
      const sample = pick.options.find((o) => (o.group || o.home) === group);
      if (group === ROUTING_GROUPS) add(group, t(group), svg(FAN, 16, 1.5));
      else add(group, group, icon(sample?.groupIcon || sample?.icon || "generic"));
    }
  }
  queueMicrotask(updatePickerRailSelection);
}

// namedFree: a model its vendor names free (OpenRouter's foo/bar:free, a
// free-model), "free" as a word of its id or name, not freedom-7b (#185)
function namedFree(...names) {
  return names.some((n) => /(^|[^a-z])free($|[^a-z])/i.test(n || ""));
}

// freeWhy: why a model is free: its plan's word, its provider's $0 price
// (provider.PricedFree, jiangguochao666 on X) or its name
const freeWhy = (plan, zero) => t(plan ? "free: it doesn't use the plan's credits" : zero ? "free: listed at $0 on this provider" : "free: so its name says");

// freeBadge: the green FREE by a model, and why it is free
function freeBadge(plan, zero) {
  const f = el("span", "badge free", t("free"));
  f.title = freeWhy(plan, zero);
  return f;
}

// rateTag: the plan's credits a request to a model costs, as its vendor
// lists them (Qoder's 0.5×, WorkBuddy's x0.03), small and grey by it, so a
// cheap one is picked without opening the vendor's app (01huadalang on
// Discord); a discount's price before it struck through, as Qoder's
// client shows it (a free one's beside its FREE)
function rateTag(rate = 0, was = 0) {
  if (!(rate > 0) && !(was > rate)) return null;
  const times = (n) => (n < 0.01 ? "<0.01" : String(+n.toFixed(2))) + "×";
  const tag = el("span", "badge rate");
  if (was > rate) tag.append(el("s", "", times(was)));
  if (rate > 0) tag.append(el("span", "", times(rate)));
  tag.title = rate > 0
    ? (was > rate ? t("costs {rate} credits a request, {was} before the discount", { rate: times(rate), was: times(was) }) : t("costs {rate} credits a request", { rate: times(rate) }))
    : t("free now, {was} before the discount", { was: times(was) });
  return tag;
}

// loadTag: how busy its plugin says the model is now (magpie.load)
function loadTag(n) {
  if (n == null) return null;
  const g = el("span", "badge ctx load", Math.round(n) + "%");
  g.title = t("{n}% busy now, as its plugin says", { n: Math.round(n) });
  return g;
}

// modelTells: id → tell for the entries whose label (label(x)) another of
// the same key(x) shares (sunset on Discord). A tell is the id less the
// path segments every id of the label starts and ends with (buddy/x,
// cline/x → buddy, cline); an id left with nothing, or tells alike, say
// the whole id.
function modelTells(items, label = (x) => x.name || x.id, id = (x) => x.id, key = () => "") {
  const by = new Map();
  for (const x of items || []) {
    const v = id(x), l = label(x);
    if (!v || !l) continue;
    const k = key(x) + "\0" + l;
    if (!by.has(k)) by.set(k, new Set());
    by.get(k).add(v);
  }
  const out = new Map();
  for (const set of by.values()) {
    if (set.size < 2) continue;
    const ids = [...set], segs = ids.map((v) => v.split("/"));
    const first = segs[0];
    let pre = 0;
    while (segs.every((s) => s.length > pre && s[pre] === first[pre])) pre++;
    let suf = 0;
    while (segs.every((s) => s.length - suf > pre && s[s.length - 1 - suf] === first[first.length - 1 - suf])) suf++;
    let tells = segs.map((s, i) => s.slice(pre, s.length - suf).join("/") || ids[i]);
    if (new Set(tells).size < tells.length) tells = ids;
    ids.forEach((v, i) => out.set(v, tells[i]));
  }
  return out;
}

// tellTag: a model's tell (modelTells), quiet and after its name on a chip
// or a picker's row
function tellTag(tell) {
  return tell ? el("span", "mtell", tell) : null;
}

// contextTag: the small grey 1M by a model that holds a million tokens or
// more (Cursor's names said it, and no longer do); the usual 128K–400K
// aren't marked, as nearly every model has one of those; nor is a name
// that says it itself ("GPT-5.5 Mini (1M)", kept to tell it from another)
function contextTag(n, name) {
  if (!(n >= 1e6) || /\b\d+M\b/.test(name || "")) return null;
  const m = n / 1e6;
  const tag = el("span", "badge ctx", (Number.isInteger(m) ? m : m.toFixed(1)) + "M");
  tag.title = t("holds {n} tokens", { n: n.toLocaleString(intlLang()) });
  return tag;
}

// pathTag: magpie or the vendor direct, by a picker's model (#834)
function pathTag(o) {
  if (!pick?.agent || o.custom || o.run) return null;
  let tag = null;
  if (o.ref || o.via) {
    tag = el("span", "badge path via", t("via magpie"));
    tag.title = t("{agent} asks magpie for it", { agent: pick.agent.name });
  } else if (o.direct) {
    tag = el("span", "badge path direct", t("direct, not via magpie"));
    tag.title = t("straight to {vendor}, not through magpie", { vendor: o.direct });
  } else if (o.reset && o.value === "" && leavesMagpie(pick.agent, pick.field, "", o)) {
    tag = el("span", "badge path direct", t("off magpie"));
    tag.title = t("{agent} as installed: magpie's endpoint and models come out", { agent: pick.agent.name });
  }
  return tag;
}

// modelSpeeds: each ref's speed this week, read once a minute at most
let modelSpeeds = {}, speedsRead = 0;
function readSpeeds() {
  if (Date.now() - speedsRead < 60000) return;
  speedsRead = Date.now();
  api("model-speeds").then((s) => {
    modelSpeeds = s || {};
    if (pick?.modelPicker) { const o = pick.items?.[pick.cursor]; filter(o && ((x) => x === o)); }
  }).catch(() => { speedsRead = 0; });
}

// speedRank: a 200-token reply's seconds
function speedRank(o) {
  const s = o.ref && modelSpeeds[o.ref];
  if (!s || !(s.ttft || s.tps)) return Infinity;
  return (s.ttft || 0) / 1000 + (s.tps ? 200 / s.tps : 0);
}

// speedTag: tok/s, else the first token's wait
function speedTag(o) {
  const s = o.ref && modelSpeeds[o.ref];
  if (!s || !(s.ttft || s.tps)) return null;
  const secs = ((s.ttft || 0) / 1000).toFixed(1);
  const tag = el("span", "badge ctx speed", s.tps ? t("{n} tok/s", { n: Math.round(s.tps) }) : secs + "s");
  tag.title = s.tps && s.ttft ? t("first token in {s}s, {n} tokens a second", { s: secs, n: Math.round(s.tps) }) : s.ttft ? t("first token in {s}s", { s: secs }) : t("{n} tok/s", { n: Math.round(s.tps) });
  return tag;
}

// modelLoads: by ref lowercased, read every 30s at most (axelburks)
let modelLoads = {}, loadsRead = 0;
function readLoads(rows) {
  if (Date.now() - loadsRead < 3e4 || (rows && !$(".field[data-ref]"))) return;
  loadsRead = Date.now();
  api("model-loads").then((l) => {
    l ||= {};
    if (JSON.stringify(l) === JSON.stringify(modelLoads)) return;
    modelLoads = l;
    for (const b of $$(".field[data-ref]")) {
      b.querySelector(".load")?.remove();
      const g = loadTag(loadOf(b.dataset.ref));
      if (g) b.insertBefore(g, b.querySelector(".chev"));
    }
    if (pick?.modelPicker) { const o = pick.items?.[pick.cursor]; filter(o && ((x) => x === o)); }
  }).catch(() => { loadsRead = 0; });
}
// loadOf: ref's load, a model@size's its model's
function loadOf(ref) {
  const k = (ref || "").toLowerCase(), at = k.lastIndexOf("@");
  return modelLoads[k] ?? (at > k.indexOf("/") + 1 ? modelLoads[k.slice(0, at)] : null);
}

// groupHead: a picker section's header; the agent's own models' says whose
// sign-in, not magpie's provider of that name (maxleebeta)
function groupHead(o) {
  const li = el("li", "group", o.group === ROUTING_GROUPS ? t(o.group) : o.group);
  const a = pick.agent?.name;
  if (!o.direct || !a || o.group === a || o.group.startsWith(a + " ")) return { key: o.group, li };
  li.classList.add("own");
  li.append(el("span", "own-sign", " · " + t("{agent}'s own sign-in", { agent: a })));
  return { key: o.group + "\0own", li };
}

function renderList() {
  const list = $("#list");
  list.replaceChildren();
  if (!pick.items.length) { list.append(el("div", "none", t("No matches."))); for (const m of pick.kept || []) list.append(keptNote(m)); return; }
  const hasIcons = pick.items.some((o) => o.icon || o.effortOf);
  const q = $("#q").value.trim();
  let group = null;
  pick.items.forEach((o, idx) => {
    const head = o.group && groupHead(o);
    if (!q && head && head.key !== group) list.append(head.li);
    if (!q) group = head ? head.key : o.group ?? group;
    if (o.fold) { list.append(foldRow(o, idx, hasIcons)); return; }
    const li = el("li", (idx === pick.cursor ? "sel" : "") + (o.value === pick.field.value || pick.field.picked?.(o.value) ? " cur" : "") + (o.custom ? " custom" : "") + (o.reset ? " reset" : "") + (o.unserved ? " unserved" : ""));
    if (o.unserved) li.setAttribute("aria-disabled", "true");
    li.dataset.i = idx;
    if (hasIcons) li.append(optionIcon(o));
    const words = el("span", "option-words");
    // a choice of magpie's own (Codex's sign-in) reads in the page's language
    const own = pick.field.label === "sign-in" || protocolField(pick.field);
    words.append(el("span", "v", own ? t(o.label || o.value) : o.label || o.value));
    const tell = tellTag(o.tell);
    if (tell) words.append(tell);
    if (o.free || o.zero || (pick.modelPicker && o.value && namedFree(o.value, o.label))) words.append(freeBadge(o.free, o.zero));
    const rate = rateTag(o.rate, o.rateWas);
    if (rate) words.append(rate);
    const ctx = contextTag(o.context, o.label);
    if (ctx) words.append(ctx);
    const speed = pick.modelPicker && speedTag(o);
    if (speed) words.append(speed);
    const busy = pick.modelPicker && loadTag(loadOf(o.ref));
    if (busy) words.append(busy);
    // an Aside account's note: its e-mail (as is), then magpie's words
    let note = o.note && o.note !== (o.label || o.value) ? (own ? t(o.note) : asideAccount(pick.agent, pick.field) ? o.note.split(" · ").map((w) => t(w)).join(" · ") : o.note) : "";
    // which way the model goes, a tag the note's ellipsis can't cut (#726)
    const path = pathTag(o);
    if (path) { words.append(path); note = note.replace(/(^| · )via magpie$/, ""); }
    if (q && o.group && !note) note = o.group;
    if (o.whose && pick.groupFilter !== o.home && !note.split(" · ").includes(o.home)) note = note ? o.home + " · " + note : o.home;
    // a note cut off by its ellipsis reads whole on hover (#907)
    if (note) { const n = el("span", "n", note); n.title = note; words.append(n); }
    li.append(words);
    if (o.run) li.title = t(DISCONNECT_TIP, { agent: pick.agent.name });
    if (pick.modelPicker && o.value && !o.custom && !o.run && !o.why) {
      const star = el("button", "favorite" + (isFavorite(o) ? " on" : ""));
      star.title = isFavorite(o) ? t("Remove from favorites") : t("Add to favorites");
      star.setAttribute("aria-pressed", String(isFavorite(o)));
      star.append(svg("m8 2 1.8 3.7 4.1.6-3 2.9.7 4.1L8 11.4l-3.6 1.9.7-4.1-3-2.9 4.1-.6z", 14, 1.4));
      star.onclick = (ev) => {
        ev.stopPropagation();
        const key = favoriteKey(o);
        if (isFavorite(o)) { modelFavorites.delete(key); modelFavorites.delete(o.value); } else modelFavorites.add(key);
        keep("modelFavorites", [...modelFavorites]);
        filter();
      };
      li.append(star);
    }
    if (o.fastFor && o.ref && !o.run) li.append(fastToggle(o));
    const ck = el("span", "check");
    ck.append(svg(CHECK, 12, 1.8));
    li.append(ck);
    li.onmousemove = () => { if (pick.cursor !== idx) { pick.cursor = idx; renderList(); } };
    li.onclick = () => commit(o.value);
    list.append(li);
  });
  for (const m of pick.kept || []) list.append(keptNote(m));
  if (pick.field.foot) list.append(el("li", "menu-foot", t(pick.field.foot)));
  list.querySelector(`li[data-i="${pick.cursor}"]`)?.scrollIntoView({ block: "nearest" });
}

// fastToggle: a model with a fast mode (a ChatGPT account's GPT, Cursor's
// -fast, …) is sent in it, or not, for the agent the picker is of (#954),
// switched by the model as a routing group's member is. Where ultraOk
// (#1954), a click steps usual → Fast → Ultrafast → usual
const BOLT = "M9.25 1.75 3.75 9h4l-1 5.25L12.25 7h-4z";
function fastToggle(o) {
  const b = el("button", "fast" + (o.fast ? " on" : "") + (o.fast && o.ultra ? " ultra" : ""));
  const name = o.label || o.value;
  const agent = pick.agent.name || o.fastFor;
  // on a provider the user added (ownFast, #1615) fast is only asked for:
  // magpie can't know the provider serves it
  b.title = o.ownFast
    ? (o.fast ? t("{model} is asked for OpenAI's fast mode for {agent}, where your provider serves it. Click to send it as {agent} asks", { model: name, agent })
      : t("Ask your provider for OpenAI's fast mode (service_tier \"priority\") on {model} for {agent}: quicker, at a higher price, where it serves it", { model: name, agent }))
    : o.fast && o.ultra ? t("{model} is sent Ultrafast for {agent} where the account offers it, and fast where it doesn't. Click to send it at the usual speed", { model: name, agent })
    : o.fast && o.ultraOk ? t("{model} is sent fast for {agent}: quicker, at a higher price. Click to send it Ultrafast, where the account offers it", { model: name, agent })
    : o.fast ? t("{model} is sent fast for {agent}: quicker, at a higher price. Click to send it at the usual speed", { model: name, agent })
    : t("Send {model} fast for {agent}: quicker, at a higher price", { model: name, agent });
  b.setAttribute("aria-pressed", String(!!o.fast));
  b.setAttribute("aria-label", t(o.fast && o.ultra ? "Ultrafast" : "Fast"));
  b.append(boltIcon(o.fast && o.ultra, 14));
  b.onclick = async (ev) => {
    ev.stopPropagation();
    const was = { fast: !!o.fast, ultra: !!(o.fast && o.ultra) };
    const next = !was.fast ? { fast: true, ultra: false } : o.ultraOk && !was.ultra ? { fast: true, ultra: true } : { fast: false, ultra: false };
    setFast(o, next.fast, next.ultra);
    try {
      await api("agent-fast", { for: o.fastFor, ref: o.ref, fast: next.fast, ...(next.ultra ? { ultra: true } : {}) });
      status(t(next.ultra ? "{model} is sent Ultrafast for {agent}" : next.fast ? "{model} is sent fast for {agent}" : "{model} is sent at the usual speed for {agent}", { model: name, agent }), "ok");
    } catch (e) {
      setFast(o, was.fast, was.ultra);
      statusErr(e);
    }
  };
  return b;
}
// speedLazy: the Speed beside Model and Effort (agentspeed.js), for an
// agent whose model has a fast mode; Details imports it before it measures
const speedOf = (a, f = a.fields.find((f) => f.key == "model")) => f && optionFor(f, f.value)?.fastFor;
const speedLazy = (a, at = el("span", "field")) => !speedOf(a) ? "" : magpieCore.speedField ? magpieCore.speedField(a) || "" : (at.hidden = 1, loadAsset("agentspeed.js").then(() => at.replaceWith(magpieCore.speedField(a) || ""), () => {}), at);

// boltIcon: Fast's bolt, or Ultrafast's two
function boltIcon(ultra, size) {
  if (!ultra) return svg(BOLT, size, 1.4);
  const s = el("span", "bolts");
  s.append(svg(BOLT, size, 1.4), svg(BOLT, size, 1.4));
  return s;
}
// setFast marks the model fast or not in every list it is in for the agent:
// the open picker's, and the agent's fields (its tiers pick the same model)
function setFast(o, fast, ultra = false) {
  const mark = (x) => { if (x.ref === o.ref && x.fastFor === o.fastFor) { x.fast = fast; x.ultra = ultra; } };
  for (const a of state.agents) for (const f of a.fields) (f.options || []).forEach(mark);
  [...(pick?.options || []), ...(pick?.items || []), o].forEach(mark);
  // the field's button says it of the model it has
  const anchor = pick?.anchor;
  if (anchor?.classList.contains("field") && optionFor(pick.field, pick.field.value)?.ref === o.ref) {
    anchor.querySelector(".fast-tag")?.remove();
    if (fast) anchor.querySelector(".v")?.after(fastTag(ultra));
  }
  if (pick) renderList();
}
// fastTag: the bolt after a field's model that is sent fast, two for
// Ultrafast
function fastTag(ultra) {
  const s = el("span", "fast-tag" + (ultra ? " ultra" : ""));
  s.title = t(ultra ? "Ultrafast" : "Fast");
  s.append(boltIcon(ultra, 11));
  return s;
}

// foldRow: the one row the models on the agent's own account through
// magpie fold into (foldSame), opened or closed at a click
function foldRow(o, idx, hasIcons) {
  const li = el("li", "fold" + (o.open ? " open" : "") + (idx === pick.cursor ? " sel" : ""));
  li.dataset.i = idx;
  li.setAttribute("role", "button");
  li.setAttribute("aria-expanded", String(o.open));
  if (hasIcons) li.append(optionIcon(o));
  const words = el("span", "option-words");
  words.append(el("span", "v", t(o.n === 1 ? "{n} model via magpie" : "{n} models via magpie", { n: o.n })));
  words.append(el("span", "n", o.account ? t("{account} · the account {agent} is signed in to", { account: o.account, agent: pick.agent.name }) : t("the account {agent} is signed in to", { agent: pick.agent.name })));
  li.append(words);
  const chev = el("span", "chev");
  chev.append(svg("m6 4 4 4-4 4", 12, 1.6));
  li.append(chev);
  li.title = t(o.open ? "Fold them away again" : "The same models as {agent}'s own, through magpie: click to show them", { agent: pick.agent.name });
  li.onmousemove = () => { if (pick.cursor !== idx) { pick.cursor = idx; renderList(); } };
  // the filter keeps the keys: the picker stays open, and the arrows,
  // Enter and Esc go on working
  li.onmousedown = (ev) => ev.preventDefault();
  li.onclick = (ev) => { ev.stopPropagation(); toggleFold(); };
  return li;
}

// keptNote: a model of a provider set to "Only through routing groups",
// found by the picker's filter. It isn't offered: in a group, that group
// is, picked here at a click; in none, nothing uses it, and a click makes
// a group of it.
function keptNote(m) {
  const li = el("li", "kept");
  li.append(icon(m.icon || "generic"));
  const words = el("span", "kept-words");
  const model = m.name || m.id;
  words.append(el("b", "", model));
  const via = m.groups.map((g) => pick.options.find((o) => o.ref === g && o.group === ROUTING_GROUPS)).filter(Boolean);
  const act = el("button", "text action");
  if (via.length) {
    words.append(el("span", "", t("{provider} is used only through routing groups: agents reach {model} by picking {group}.", { provider: m.provider, model, group: via.map((o) => o.label || o.value).join(", ") })));
    act.textContent = t("Pick {group}", { group: via[0].label || via[0].value });
    act.onclick = (ev) => { ev.stopPropagation(); commit(via[0].value); };
  } else {
    words.append(el("span", "", t("{provider} is used only through routing groups, and {model} is in none, so no agent can use it. Make a group of it, or untick “Only through routing groups” in {provider}'s models.", { provider: m.provider, model })));
    act.textContent = t("Make a routing group of it");
    act.dataset.feature = "routing groups";
    act.onclick = (ev) => {
      ev.stopPropagation();
      closePicker();
      if (mode !== "window") api("window/main?view=groups&newgroup=" + encodeURIComponent(m.id), {}).catch(statusErr);
      else magpieCore.newGroupWith?.(m.id, m.name, ev);
    };
  }
  li.append(words, act);
  return li;
}

function move(d) {
  if (!pick || !pick.items.length) return;
  pick.cursor = (pick.cursor + d + pick.items.length) % pick.items.length;
  renderList();
}

async function commit(value) {
  if (!pick || value == null) return;
  const { agent, field, anchor, levelNext } = pick;
  const opt = pick.options.find((o) => o.value === value);
  if (opt?.unserved) return; // a group no provider serves now: its row says why
  if (field.multi && !opt?.run) {
    // a picker that takes several (a group's models, PAMI on Discord)
    // stays open: each pick adds one, or takes it out again, and is ticked
    field.onPick(value, opt);
    if (opt) renderList();
    else { $("#q").value = ""; filter(); } // a model typed in is in now
    // the filter keeps the keys, for the next one and Escape
    if (!web || !matchMedia("(pointer: coarse)").matches) $("#q").focus(NO_SCROLL);
    return;
  }
  closePicker();
  if (opt?.run) return opt.run(); // an act rather than a value (Disconnect from magpie)
  if (field.onPick) return field.onPick(value, opt); // a picker opened for something other than an agent's setting
  if (field.menu) {
    // a tier chosen: its model, then an omp role's level
    const tier = agent.fields.find((f) => f.key === value);
    if (tier) openPicker(agent, tier, anchor, { stopPropagation() {} });
    if (tier && pick && ompAgent(agent)) pick.levelNext = true;
    return;
  }
  if (levelNext) {
    const write = value === field.value ? null : setPick(agent, field, value, opt);
    return Promise.resolve(write).then(() => roleLevelStep(agent.id, field.key, anchor));
  }
  if (value === field.value && (value || field.label !== SUB_MODEL || !codexSubSaid(agent, field).old)) return;
  if (agent.native) return setPick(agent, field, value, opt);
  // a pick that takes a connected agent off magpie (its Default, or a
  // model of its own asked of its vendor directly) is asked first, as the
  // switch's off is: it moved Claude Code under Not set up at a click
  // (#726)
  if (leavesMagpie(agent, field, value, opt)) { askLeave(agent, field, value, opt); return; }
  return setPick(agent, field, value, opt);
}

// roleLevelStep: an omp role's level, once it is on a model
function roleLevelStep(id, key, anchor) {
  const a = state.agents.find((x) => x.id === id);
  const lf = a?.fields.find((f) => f.key === key + "_thinking");
  const role = a?.fields.find((f) => f.key === key);
  if (!lf?.options.length || !role?.value || pick) return;
  const at = anchor.isConnected ? anchor : document.querySelector(`.agent[data-id="${CSS.escape(id)}"] .field[data-key="tiers"]`);
  if (at) openPicker(a, lf, at, { stopPropagation() {} });
}

// asideAccount: Aside's account field, which of its accounts (~/.aside/u/N)
// magpie configures; empty follows the one Aside has active (#1499)
function asideAccount(a, f) {
  return a?.id === "aside" && f?.key === "account";
}

// leavesMagpie: picking value in field takes the connected agent off
// magpie: its Default in the field it is connected through (Set("") takes
// out what magpie wired in), or a model of its own it asks its vendor for
// directly (Claude Code's own, which unroutes it). From one of its own
// models already, the pick doesn't move it off magpie.
function leavesMagpie(a, field, value, opt) {
  if (a?.native || !a?.wired || !connectable(a)) return false;
  // Reasonix restores each role separately; either role can keep its provider.
  if (a.id === "reasonix" && value === "") {
    return !!optionFor(field, field.value)?.ref && !a.fields.some((f) => f !== field && optionFor(f, f.value)?.ref);
  }
  if (field !== (startField(a) || connectField(a))) return false;
  if (optionFor(field, field.value)?.direct) return false;
  return value === "" || !!opt?.direct;
}

// askLeave: what such a pick does, and the way back, before it is made.
// Default isn't Disconnect: it leaves the agent as installed, where
// Disconnect puts back what it had before magpie, so both are offered.
function askLeave(a, field, value, opt) {
  const model = opt?.label || value;
  const ed = el("div", "editor disconnect-ask leave-ask");
  const head = el("div", "ehead");
  head.append(icon(a.icon), el("b", "", t("Take {agent} off magpie?", { agent: a.name })));
  ed.append(head);
  ed.append(el("p", "lib-confirm", value === "" && a.id === "reasonix"
    ? t("Restores {agent}'s previous {field} selection. Magpie's provider and private credential are removed when neither executor nor planner uses them.", { agent: a.name, field: t(field.label) })
    : value === ""
    ? t("Default is {agent} as installed: magpie's endpoint and models come out, and {agent} starts on its own default model. What it had before magpie isn't put back; Disconnect and restore does that.", { agent: a.name })
    : t("{model} is {agent}'s own model: {agent} asks {vendor} for it itself, with its own sign-in, not through magpie. Picking it takes {agent} off magpie, and it starts on {model}.", { agent: a.name, model, vendor: opt.direct })));
  const others = state.agents.some((x) => x.id !== a.id && onMagpie(x) && !isHidden(x));
  ed.append(el("p", "lib-confirm", others
    ? t("The switch that connects it to magpie goes off, and {agent} is listed under Not set up with the agents not connected. Switch it on again to go back through magpie.", { agent: a.name })
    : t("The switch that connects it to magpie goes off. Switch it on again to go back through magpie.")));
  const bar = el("div", "bar");
  const go = el("button", "text primary", value === "" ? t("Use default") : t("Use {model}", { model }));
  go.onclick = (e) => { e.stopPropagation(); closeConfirmAsk(); setPick(a, field, value, opt); };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel);
  if (value === "") {
    const restore = el("button", "text", t("Disconnect and restore"));
    restore.onclick = (e) => { e.stopPropagation(); closeConfirmAsk(); askDisconnect(a); };
    bar.append(restore);
  }
  bar.append(go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cancel.focus(NO_SCROLL);
}

// setPick writes a value picked for an agent's field
async function setPick(agent, field, value, opt) {
  // The pick shows at once: the row is drawn with it before magpie has
  // written the config and answered with the whole state, which can take
  // seconds (every agent's lists are read again for it). The answer then
  // draws what the config really says; a refused pick puts the old one back.
  const was = field.value;
  if (agent.native) {
    try { state = await api("set", { agent: agent.id, field: field.key, value }); renderAgents(); }
    catch (err) {
      if (err.code === "runtime_unavailable" && err.offline === "stage") {
        const ed = el("div", "editor disconnect-ask");
        ed.append(el("p", "lib-confirm", t("Aside is unavailable. Save this model for its next start?")));
        const bar = el("div", "bar"), cancel = el("button", "text", t("Cancel")), save = el("button", "text primary", t("Save for next start"));
        cancel.onclick = () => closeConfirmAsk();
        save.onclick = async () => {
          save.disabled = true;
          try { state = await api("agents/stage/" + agent.id, { field: field.key, value }); closeConfirmAsk(); renderAgents(); }
          catch (err) { save.disabled = false; status(t(err.message), "err"); }
        };
        bar.append(cancel, save); ed.append(bar); confirmAsk = ed; openModal(ed);
        cancel.focus(NO_SCROLL);
      } else status(t(err.message), "err");
    }
    return;
  }
  const leaving = leavesMagpie(agent, field, value, opt);
  const seq = commit.seq = (commit.seq || 0) + 1;
  field.value = value;
  const picked = performance.now();
  // the green flash runs on through the row drawn again with the answer
  const flash = () => {
    const b = document.querySelector(`.agent[data-id="${CSS.escape(agent.id)}"] .field[data-key="${grouped(agent, field) ? "tiers" : field.key}"]`);
    const gone = performance.now() - picked;
    if (!b || gone > 1200) return;
    b.style.animationDelay = `${-gone}ms`;
    b.classList.add("flash");
  };
  renderAgents();
  flash();
  try {
    // a group the agent's lists leave out is put back in them first, so
    // the agent is given it before it is set to it
    if (opt?.pick) await api("agent-models/" + encodeURIComponent(agent.id), { show: opt.ref });
    const next = await api("set", { agent: agent.id, field: field.key, value });
    // a later pick is already on its way: its answer is the one to draw
    if (seq !== commit.seq) return;
    state = next;
    renderAgents();
    flash();
    const shown = opt?.label || value;
    if (state.notice) status(withNotice(`${agent.name} → ${shown}`, state.notice), "warn", 9000);
    else if (leaving && value === "") status(t(agent.id === "reasonix" ? "{agent} no longer goes through magpie; its own settings are back" : "{agent} no longer goes through magpie · on its own default", { agent: agent.name }), "ok", 6000);
    else if (opt?.direct) status(`${agent.name} ${t(field.label)} → ${shown} · ${t("straight to {vendor}, not through magpie", { vendor: opt.direct })}`, "ok", 6000);
    else status(`${agent.name} ${t(field.label)} → ${shown}`, "ok");
    if (providers) loadProviders();
  } catch (e) {
    if (seq === commit.seq && field.value === value) {
      field.value = was;
      renderAgents();
    }
    statusErr(e);
  }
}

// popGhost leaves a likeness of the picker where it was, to fade and sink
// away while the real one is already put back for its next opening.
function popGhost(pop) {
  if (pop.hidden || calm()) return;
  const g = pop.cloneNode(true);
  g.removeAttribute("id");
  g.querySelectorAll("[id]").forEach((e) => e.removeAttribute("id"));
  g.classList.add("leaving");
  g.setAttribute("aria-hidden", "true");
  g.inert = true;
  pop.after(g);
  // what a clone doesn't carry: where its lists were scrolled, what was typed
  const from = pop.querySelectorAll("*"), to = g.querySelectorAll("*");
  from.forEach((e, i) => {
    if (e.scrollTop) to[i].scrollTop = e.scrollTop;
    if (e.tagName === "INPUT") to[i].value = e.value;
  });
  const done = () => g.remove();
  g.addEventListener("animationend", done, { once: true });
  setTimeout(done, 400);
}

function closePicker() {
  if (!pick) return;
  hideRailTip();
  pick.groupAnimation?.cancel();
  popGhost($("#pop"));
  pick.anchor.classList.remove("open");
  $("#pop").hidden = true;
  $("#pop").classList.remove("model-picker", "effort-picker", "explained");
  $("#pop .search").hidden = false;
  $("#pop .picker-body").hidden = false;
  $("#effortControl").hidden = true;
  pick = null;
}

$("#q").addEventListener("input", filter);
$("#q").addEventListener("keydown", (e) => {
  if (e.key === "ArrowDown" || (e.ctrlKey && e.key === "n")) { e.preventDefault(); move(1); }
  else if (e.key === "ArrowUp" || (e.ctrlKey && e.key === "p")) { e.preventDefault(); move(-1); }
  else if (e.key === "Enter") { e.preventDefault(); if (pick?.items[pick.cursor]?.fold) toggleFold(); else commit(pick?.items[pick.cursor]?.value); }
  else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closePicker(); }
});
document.addEventListener("mousedown", (e) => {
    if (pick && !$("#pop").contains(e.target) && !pick.anchor.contains(e.target)) closePicker();
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || pick) return;
  if (editing !== null) cancelEdit();
  else if (adding && !$("#view-providers").hidden && providers.providers.length) closeAddSheet();
  else if (profileEscape()) e.preventDefault();
  else if (mode === "panel") api("window/hide", {});
});

// ---------- profiles ----------

// profileLibrary is what a profile gives out from the Library, in a few
// words; "" for one saved without it.
function profileLibrary(l) {
  if (!l) return "";
  const parts = [];
  if (l.servers) parts.push(t(l.servers === 1 ? "{n} server" : "{n} servers", { n: l.servers }));
  if (l.skills) parts.push(t(l.skills === 1 ? "{n} skill" : "{n} skills", { n: l.skills }));
  if (l.instructions) parts.push(t("instructions"));
  return parts.length ? t("+ Library: {what}", { what: parts.join(t(", ")) }) : t("+ Library: nothing on");
}

// profilePending are the profiles a save, update, delete, rename or use is
// on its way for: the click shows at once, not seconds later when magpie
// has read every agent again. An error puts the list back.
const profilePending = new Set();

// A rename (to) keeps what the profile holds and its details open (#2721).
async function profileAction(action, name, update, to) {
  const before = state.profiles, open = profileOpen, key = to || name;
  // where magpie will list it: by name, as Go's sort.Strings has them
  const byName = (l) => l.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  if (action === "delete") state.profiles = before.filter((p) => p.name !== name);
  else if (to) {
    state.profiles = byName(before.map((p) => (p.name === name ? { ...p, name: to } : p)));
    if (open === name) profileOpen = to;
  } else if (action === "save" && !before.some((p) => p.name === name)) state.profiles = byName([...before, { name, summary: "" }]);
  if (action !== "delete") profilePending.add(key);
  renderProfiles();
  fit();
  try {
    const data = await api("profile/" + action, { name, to });
    profilePending.delete(key);
    state = data;
    renderAgents();
    if (action === "use") {
      // the details close, renderAgents having drawn them again (#489:
      // profileOpen dropped first, closeProfileDetail found nothing open and
      // left them there, their × doing nothing)
      closeProfileDetail();
      closeProfiles(); // the agents, as they are now, in sight
      let msg = t(data.changed === 1 ? "{name} applied · {n} setting changed" : "{name} applied · {n} settings changed", { name, n: data.changed });
      const lib = data.library;
      if (lib?.missing?.length) msg += " · " + t("skipped, no longer in the Library: {names}", { names: lib.missing.map((m) => m.replace(/^\w+:/, "")).join(", ") });
      if (lib?.problems?.length) status(msg + " · " + t("some of the Library couldn't be given; see Library"), "err", 6000);
      else status(msg, "ok", lib?.missing?.length ? 6000 : 3500);
    }
    else if (action === "save") status(t(update ? "Updated {name} to the current setup" : "Saved {name}", { name }), "ok");
    else if (to) status(t("Renamed {name} to {new}", { name, new: to }), "ok");
    else status(t("Deleted {name}", { name }));
  } catch (e) {
    profilePending.delete(key);
    state.profiles = before;
    profileOpen = open;
    renderProfiles();
    fit();
    statusErr(e);
  }
}

// ＋ Save current opens a name field beside it, and the button is Save; a
// click on it saves as Enter does (it did nothing: the field lost focus to
// it and went). The field goes where the button is, not at the head of the
// list: in the panel it drew the list up under the tabs, the field's top
// cut off, or put the button out of sight below it.
const saveCurrent = $("#save");
const saveField = () => $(".profiles > .chip-input");
const closeSave = (input) => {
  input.remove();
  if (!saveField()) { saveCurrent.textContent = t("＋ Save current"); $(".profiles").classList.remove("naming"); }
};
saveCurrent.onmousedown = (e) => { if (saveField()) e.preventDefault(); }; // the field keeps focus
saveCurrent.onclick = () => {
  const open = saveField();
  if (open) {
    if (open.value.trim()) profileAction("save", open.value.trim());
    else open.focus(NO_SCROLL);
    return;
  }
  const input = el("input", "chip-input");
  input.placeholder = t("Profile name");
  input.onkeydown = (e) => {
    if (e.key === "Enter" && input.value.trim()) profileAction("save", input.value.trim());
    else if (e.key === "Escape") closeSave(input);
    e.stopPropagation();
  };
  input.onblur = () => setTimeout(() => closeSave(input), 100);
  saveCurrent.before(input);
  $(".profiles").classList.add("naming"); // for the panel's hint: :has() came in Safari 15.4 (#220)
  saveCurrent.textContent = t("Save");
  input.focus(NO_SCROLL);
};


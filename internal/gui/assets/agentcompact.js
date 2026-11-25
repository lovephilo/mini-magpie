// An agent's Long conversations, one row in its sheet (molianyin4227 on
// Discord: models differ, so one size for every agent fits none; the owner,
// 11-12: two rows for one thing, every agent's above this agent's, read as
// the same setting twice). It shows what this agent does, its own value
// else every agent's, and a change is its own (settings.AgentCompacts);
// every agent's row stays in Settings for when no agent holds it. app.js
// imports this when an agent's sheet holds Long conversations, so it weighs
// nothing on the core.
const compactFill = function (list, a) {
  const kind = a.id;
  const row = el("div", "row pref agent-compact");
  row.dataset.agent = kind;
  const who = el("div", "who"), box = el("div");
  // Grok Build compacts at a percent of the window of its own, and with no
  // size typed for it or for every agent, that is where it compacts
  // (settings.ForAgent: @taktoshilite on X, a 1M model compacted at 27%)
  const sub = kind === "grok"
    ? t("Grok Build compacts at 85% of the window, or at the size picked; a smaller size is faster and cheaper. magpie's models only: a subscription's own models keep their own.")
    : t("{agent} compacts at 272K or the size picked; the full window is slower and costlier. magpie's models only: a subscription's own models keep their own.", { agent: a.name });
  who.append(el("div", "name", t("Long conversations")), el("div", "sub", sub));
  row.append(who, box);
  // what Codex's own config holds back, said under the row (renderAgentPrefs)
  const held = el("div", "compact-helds");
  let drawn;
  const draw = () => {
    if (kind === "codex") held.replaceChildren(...list.querySelectorAll("#fullContextSegs .compact-held"));
    // the opened row is built before the settings are read; drawn again then,
    // and only when its values changed, so the page under it holds still
    const s = prefs || {}, own = (s.agentCompacts || {})[kind];
    const key = JSON.stringify([own, s.compactAt, s.fullContext]);
    if (key === drawn) return;
    drawn = key;
    const full = own ? !!own.full : !!s.fullContext || (kind === "grok" && !s.compactAt);
    const at = own ? own.at || 0 : s.compactAt || 0;
    const set = (body) => writingPrefs(api("settings/agent-compact", { agent: kind, own: true, ...body }))
      .then((ns) => { prefs = ns; renderSettings(); if (row.isConnected) draw(); }).catch(settingsErr);
    const size = contextsText({ "*": at || 272000 });
    const sg = segs([["at", t("Compact at {n}", { n: size.toUpperCase() })], ["full", t("Full window")]], full ? "full" : "at",
      (v) => set({ full: v === "full", at }));
    const num = input(at ? size : "", "272k");
    num.className = "words compact-num";
    num.hidden = full;
    num.title = t("Compact at");
    num.setAttribute("aria-label", t("Compact at"));
    num.onchange = () => {
      const r = parseContexts(num.value);
      if (r.error || Object.keys(r.map).some((k) => k !== "*")) return status(t("Compact at: {v} is not a number of tokens like 272k", { v: num.value.trim() }), "err");
      set({ full: false, at: r.map["*"] || 0 });
    };
    const line = el("div", "compact-at");
    line.append(sg, num);
    box.replaceChildren(line, held);
  };
  draw();
  list.querySelector(".agent-compact")?.remove();
  // every agent's row gives its place to this one (app.css .own-compact)
  list.classList.add("own-compact");
  const above = list.querySelector("#fullContextRow");
  above ? above.after(row) : list.append(row);
  // every agent's values, and Codex's hints, change when that row is drawn
  const seen = new MutationObserver(() => row.isConnected ? draw() : seen.disconnect());
  // Details can build this list before attaching it to the page.
  const segsBox = list.querySelector("#fullContextSegs");
  if (segsBox) seen.observe(segsBox, { childList: true });
};

// The user's own settings of the agent's (agent.Field.Own: Claude Code's
// permission mode, EricChenChannel on X), seldom changed, so folded under
// Advanced after the sheet's list; written in the agent's own config, never
// taken back when magpie lets go of the agent.
function ownFieldsFold(list, a) {
  const own = a.own || [];
  if (!own.length) return;
  queueMicrotask(() => {
    if (!list.parentNode) return;
    list.parentNode.querySelector(":scope > .own-fields")?.remove();
    const fold = el("details", "prefs-more own-fields");
    const inner = el("div", "list prefs");
    fold.append(el("summary", "", t("Advanced")), inner);
    for (const f of own) {
      const label = f.label[0].toUpperCase() + f.label.slice(1);
      const row = el("div", "row pref own-field");
      row.dataset.key = f.key;
      const who = el("div", "who"), val = el("div", "val");
      who.append(el("div", "name", t(label)));
      row.append(who, val);
      const draw = (cur) => {
        const opts = [{ v: "", name: "Not set", note: "" }, ...f.options.map((o) => ({ v: o.value, name: o.label || o.value, note: o.note || "" }))];
        const known = opts.find((o) => o.v === cur);
        const b = el("button", "sess-pick");
        b.type = "button";
        b.setAttribute("aria-label", t(label));
        b.setAttribute("aria-haspopup", "menu");
        b.setAttribute("aria-expanded", "false");
        b.append(el("span", "", known ? t(known.name) : cur), svg(CHEV, 11, 1.6));
        b.onclick = (e) => {
          e.stopPropagation();
          if (b.classList.contains("open")) return closeProtoMenu();
          openProtoMenu(b, opts, cur, (v) => {
            if (v === cur) return;
            api("set", { agent: a.id, field: f.key, value: v }).then((ns) => {
              state = ns;
              if (row.isConnected) draw(v);
              status(t("Takes effect when {agent} next starts", { agent: a.name }), "ok");
            }, (err) => status(t(err.message), "err"));
          }, label, "sess-menu", "right");
        };
        val.replaceChildren(b);
      };
      draw(f.value || "");
      inner.append(row);
    }
    list.after(fold);
  });
}

// Its own context windows come in the same sheet, last (agentwindow.js).
magpieCore.agentCompactFill = function (list, a, ids) {
  if (ids.includes("fullContextRow")) compactFill(list, a);
  ownFieldsFold(list, a);
  if (a.fields.length) import("./agentwindow.js").then(() => magpieCore.agentWindowFill(list, a), () => {});
};

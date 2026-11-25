// Provider editor modal: endpoints/API detection, model chips, routing/fallback, subscriptions, accounts, and key lanes.


const PROTOS = [["chat", "OpenAI", "Chat Completions — most agents"], ["responses", "Responses", "OpenAI Responses — what Codex speaks"], ["anthropic", "Anthropic", "Anthropic Messages — what Claude Code speaks"], ["gemini", "Gemini", "Gemini generateContent — what the Gemini CLI speaks"], ["decide", "System One", "A System One decision API a routing group can ask at the start of a turn"]];
// apiLabel: the name an API (a protocol) goes by in the editor
const apiLabel = (proto) => (PROTOS.find(([k]) => k === proto) || [])[1] || proto;
const decideOnly = (p) => !!p?.decide && !(p.chat || p.responses || p.anthropic || p.gemini);
// A decision model is listed by its provider or set to use System One.
const decidesModel = (p, id) => !!p.decide && (decideOnly(p) || p.models?.find((m) => m.id === id)?.api === "decide" || (p.deciders ? p.deciders.includes(id) : id.split("/").some((s) => /^jev(?:-|$)/i.test(s))));
// modelAPIs: those p has a URL for, if 2+ (01huadalang, Kayphoon), and
// System One beside a conversation URL (axelburks)
const modelAPIs = (p) => {
  const of = (k) => ((draft?.id === p.id ? draft[k] : undefined) ?? p[k] ?? "").trim();
  const urls = ["chat", "responses", "anthropic", "gemini"].filter(of);
  const decide = p.decideAPIKind && urls.length > 0 && of("decide");
  return PROTOS.filter(([k]) => urls.length > 1 && urls.includes(k) || decide && k === "decide");
};

// pickedOf: the models the user picked for p, only the picks (#614).
function pickedOf(p) {
  const on = p.models.filter((m) => m.on);
  if (!Array.isArray(p.chosen)) return on.map((m) => m.id); // no picks said: those served, as before
  const picks = new Set(p.chosen);
  // one with no URL for its API stays picked (#2094)
  return p.models.filter((m) => (m.on || m.noAPI) && picks.has(m.id)).map((m) => m.id);
}

// baseAPIOf: the API a saved Base URL is shown as, the saved pick first (01huadalang).
function baseAPIOf(p) {
  const picked = p.baseAPI === "chat" ? "openai" : p.baseAPI;
  if (picked && p[apiField[picked]]) return picked;
  return p.chat ? "openai" : p.anthropic ? "anthropic" : p.responses ? "responses" : p.gemini ? "gemini" : p.decide ? "decide" : "openai";
}

// draftOf is a saved provider as its editor's form holds it.
function draftOf(p) {
  return { id: p.id, name: p.name, preset: p.preset, chat: p.chat, responses: p.responses, anthropic: p.anthropic, gemini: p.gemini || "", catalog: p.catalog, decide: p.decide || "", key: "", api: baseAPIOf(p), chosen: pickedOf(p), none: !!p.noModels, best: !!p.bestInFamily, extra: [], headers: headerRows(p.headers), extraBody: extraBodyText(p.extraBody), replyHeaders: (p.replyHeaders || []).join(", "), passHeaders: (p.passHeaders || []).join(", "), icon: p.icon || "", iconFrom: p.iconFrom || "", fallback: [...(p.fallback || [])], unlisted: !!p.unlisted, hiddenDrawers: [...(p.hiddenDrawers || [])], hiddenVideomakers: [...(p.hiddenVideomakers || [])], searches: !!p.searches, unredacted: !!p.unredacted, countFree: !!p.countFree, billing: p.billing || "", insecureTLS: !!p.insecureTLS, http1: !!p.http1, clientCert: p.clientCert || "", clientKey: p.clientKey || "", serverCA: p.serverCA || "", serverPin: p.serverPin || "", resolve: p.resolve, socket: p.socket || "", limitRestOff: !!p.limitRestOff, noBalanceProbe: !!p.noBalanceProbe, upstreamProviders: !!p.upstreamProviders, passErrors: !!p.passErrors, imageFilesOff: !!p.imageFilesOff, nativeCompaction: !!p.nativeCompaction, passUserAgent: p.passUserAgent !== false, authHeader: p.authHeader || "", balanceURL: p.balanceURL || "", balancePath: p.balancePath || "", balanceMethod: p.balanceMethod || "", modelsURL: p.modelsURL || "", listOff: !!p.listOff, contexts: contextsText(p.contexts), outputs: contextsText(p.outputs), compacts: contextsText(p.compacts), keysUrl: p.keysUrl || "", ...proxyDraft(p), ...concurrencyDraft(p), rateWindows: (p.rateWindows || []).map((w) => ({ ...w })) };
}

const presetDetails = (id) => providers.presets.find((pr) => pr.id === id) || providers.savedPresets?.find((pr) => pr.id === id);

// duplicateProvider opens the Add form on a copy of p, its key p's unless another is pasted (#268).
function duplicateProvider(p) {
  const name = t("{name} copy", { name: p.name });
  editing = p.preset && presetDetails(p.preset) ? { preset: p.preset } : { custom: true };
  const d = draftOf(p);
  draft = { ...d, id: slug(name), name, chosen: [], extra: d.chosen, copyOf: p.id };
  renderProviders();
}

// closeWhenClean: an editor's Cancel says Close while nothing waits for its
// Save; its switches and pills that act at once are done already
function closeWhenClean(ed, cancel) {
  const say = () => { cancel.textContent = t(providerDirty() ? "Cancel" : "Close"); };
  for (const ev of ["input", "change", "click"]) ed.addEventListener(ev, () => setTimeout(say));
  say();
}
// renderEditor: an existing provider (p), a new preset (presetID), or custom.
function renderEditor(p, presetID) {
  // its own icons, not the page's kept ones, which the rows after it take back
  const kept = keptIcons;
  keptIcons = null;
  try {
    const editor = drawEditor(p, presetID);
    if (draft && draft !== providerDraftRef) {
      providerDraftRef = draft;
      providerDraftBase = providerDraftValue();
    }
    const cancel = p && editor.querySelector(":scope > .bar .ed-cancel");
    if (cancel) closeWhenClean(editor, cancel);
    return editor;
  } finally { keptIcons = kept; }
}
function drawEditor(p, presetID) {
  const pr = presetDetails(presetID || p?.preset);
  const isNew = !p, custom = !pr && !p?.account, decides = !!(p?.decide || draft?.decide || pr?.decide);
  // a preset added again only through "Add another"
  const another = isNew && !!pr?.added;
  // Model settings folded afresh (#868)
  if (!draft) naming = unpickedShown = picksLeft = null;
  draft = draft || (p
    ? draftOf(p)
    : pr
      ? { id: pr.id, name: pr.name, preset: pr.id, key: "", chosen: [], extra: [], headers: [] }
      : { id: "", name: "", preset: "", chat: "", responses: "", anthropic: "", decide: "", catalog: "", key: "", api: "openai", chosen: [], extra: [], headers: [], icon: "" });
  const ed = el("div", "editor roomy" + (isNew ? " new" : ""));
  ed.onclick = (e) => e.stopPropagation();

  {
    const h = el("div", "ehead");
    const copyOf = draft.copyOf && providers.providers.find((x) => x.id === draft.copyOf);
    h.append(icon(p?.icon || (copyOf && draft.icon) || pr?.icon || "generic"), el("b", "", p ? p.name : copyOf ? t("Copy of {name}", { name: copyOf.name }) : pr ? pr.name : t("Custom provider")));
    if (pr?.note) h.append(el("span", "note", t(pr.note)));
    h.append(el("span", "grow"));
    // a region's own page (Tencent Cloud's), following the region picked
    // below; a partner's /go link is named by where it goes (siteHost)
    const at = regionAt(pr, draft)?.website ? regionAt(pr, draft) : pr;
    const site = at?.website || p?.website || hostSite(p);
    if (site) {
      const b = el("button", "link site", hostOf(at?.siteHost || site) + " ↗");
      b.dataset.url = site;
      b.onclick = () => api("open", { url: b.dataset.url });
      h.append(b);
    }
    if (p) h.append(providerSwitch(p));
    ed.append(h);
    if (p?.off) ed.append(el("div", "hint off-note", t("Switched off: agents aren't given its models and no request goes to it. Its keys and settings are kept; switch it on to use it again.")));
    if (p?.self) {
      const [keep, cb] = tick(t("Use it anyway"), !!p.keepSelf);
      cb.onchange = () => accountAction("provider/keepself", { id: p.id, keepSelf: cb.checked }, t(cb.checked ? "{name} is used anyway" : "{name} is left out: it is this magpie", { name: p.name }));
      const note = el("div", "hint off-note self-note", selfNote(p));
      note.append(keep);
      ed.append(note);
    }
  }

  // the agents already pointed here; a new one is pointed in the Agents tab
  if (p) {
    const on = p.agents.filter((a) => a.current);
    if (on.length) {
      const chips = el("div", "achips");
      for (const a of on) {
        const c = el("button", "achip on");
        c.append(icon(a.icon), el("span", "n", a.name), el("span", "m", a.group || a.model));
        c.title = a.group ? t("{agent} is on the routing group {group}, {model} here among its members — click to change", { agent: a.name, group: a.group, model: a.model })
          : t("{agent} is on {model} — click to change", { agent: a.name, model: a.model });
        c.onclick = (ev) => pickForAgent(a, p, c, ev);
        chips.append(c);
      }
      ed.append(...field(t("Agents"), chips, ""));
    }
  }

  let name, url;
  const remoteNew = isNew && pr?.id === "remote-magpie";
  if (another && !remoteNew) {
    name = input(draft.name === pr.name ? "" : draft.name, t("e.g. {name} · Work", { name: pr.name }));
    const hint = el("div", "hint");
    const idHint = () => { hint.textContent = t("id {id} — a number is added if it is taken", { id: draft.id }); };
    name.oninput = () => { draft.name = name.value.trim() || pr.name; draft.id = slug(name.value) || pr.id; idHint(); };
    idHint();
    const wrap = el("div");
    wrap.append(name, hint);
    ed.append(el("label", "", t("Name")), wrap);
  }
  // an added preset's name is the user's (yapechan on Discord); empty, the preset's
  if (p && pr && !p.account) {
    name = input(draft.name === pr.name ? "" : draft.name, pr.name);
    name.className = "provider-name";
    name.oninput = () => { draft.name = name.value.trim() || pr.name; };
    ed.append(...field(t("Name"), name));
  }
  // an added provider's id can change: its models are picked by it, and
  // the agents and routing groups on them move to the new one
  const idField = () => {
    const idIn = input(draft.id, p.id);
    const hint = el("div", "hint");
    const idOf = () => slug(draft.id) || p.id;
    const show = () => {
      hint.textContent = t(decideOnly(p) ? "Routing groups name its models as {id} for their classifier" : "Agents pick its models as {id}", { id: idOf() + "/…" }) +
        (idOf() !== p.id ? " · " + t("agents and routing groups on {id} move to it", { id: p.id + "/…" }) : "");
    };
    idIn.oninput = () => { draft.id = idIn.value; show(); };
    idIn.onblur = () => { draft.id = idIn.value = idOf(); show(); };
    show();
    const w = el("div");
    w.append(idIn, hint);
    ed.append(el("label", "", t("ID")), w);
  };
  if (p && !p.account && !custom) idField();
  let fillEndpoints = () => {};
  // what a pasted curl command fills beyond the key (curlOf): a custom
  // provider's Base URL and its API, and a new one's models
  let curlBase = null, curlModel = null;
  // a URL typed and not saved that a protocol switch carried to another
  // protocol: the protocol it was typed for, and the URL as typed
  let carried = null;
  // the Web search row, shown while there is an API it can search on
  const searchable = () => !!((draft.anthropic || "").trim() || (draft.responses || "").trim());
  let showSearch = () => {};
  // the Masking row, shown while every address is on this computer or
  // the local network
  let showLocal = () => {};
  // the Certificate rows, shown over https:// (#2383, #5596)
  let showTLS = () => {};
  let pinBody = () => {};
  // the Key header row, for a third-party Anthropic API
  let showAuth = () => {};
  // the Compaction row, for a Responses API (CarriesCompaction)
  let showCompaction = () => {};
  let showSocket = () => {};
  const carriesCompaction = () => !!((draft.responses ?? (isNew && pr ? pr.responses : "")) || "").trim();
  if (custom) {
    name = input(draft.name, t("e.g. My Relay"));
    name.oninput = () => { draft.name = name.value; if (isNew) draft.id = slug(name.value); };
    ed.append(...field(t("Name"), name));
    if (p) idField();

    // the base URL is the chosen protocol's; Responses alone where only it serves (#73)
    const seg = el("div", "segs base-apis");
    for (const [v, hint] of [["openai", "…/v1 — chat completions, and responses when the vendor has it"], ["responses", "…/v1 — for a vendor that serves only the Responses API, not chat completions"], ["anthropic", "the root URL, what ANTHROPIC_BASE_URL would take"], ["gemini", "…/v1beta — Google's Gemini API (generateContent), or one that answers as it does; the key goes in x-goog-api-key"], ["decide", "a decision API's root, POST …/systemone under it: its models are a routing group's classifier, never an agent's"]]) {
      const b = el("button", "opt" + (draft.api === v ? " on" : ""), t(API_NAMES[v]));
      b.title = t(hint);
      b.onclick = () => {
        if (draft.api === v) return;
        // each protocol keeps its own URL (#105, #73, #1231)
        const from = apiField[draft.api], to = apiField[v];
        carried = null;
        if (!draft[to] && draft[from] && draft[from] !== (p?.[from] || "")) {
          carried = { from, value: draft[from] };
          draft[to] = respellURL(draft[from], v);
          draft[from] = p?.[from] || "";
        }
        showApi(v);
      };
      b.dataset.api = v;
      seg.append(b);
    }
    const showApi = (v) => {
      draft.api = v;
      url.value = draft[apiField[v]] || "";
      for (const x of seg.querySelectorAll(".opt")) x.classList.toggle("on", x.dataset.api === v);
      slide(seg, "api");
      url.placeholder = urlHint(v);
      fillEndpoints();
      showSearch();
      showLocal();
      showTLS();
      showAuth();
      showCompaction();
      showSocket();
    };
    queueMicrotask(() => slide(seg, "api"));
    url = input(draft[apiField[draft.api]], urlHint(draft.api), "url");
    url.classList.add("base-url");
    url.oninput = () => {
      draft[apiField[draft.api]] = url.value;
      if (carried) { draft[carried.from] = carried.value; carried = null; fillEndpoints(); }
      showSearch(); showLocal(); showTLS(); showAuth(); showCompaction(); showSocket();
    };
    const urlWrap = el("div", "stack");
    urlWrap.append(seg, url);
    // the APIs a detection found: URLs set, a 404/405 one cleared
    const useDetected = (rs) => {
      carried = null;
      for (const x of rs) {
        if (x.ok) draft[x.protocol] = x.base;
        else if ((x.status === 404 || x.status === 405) && (draft[x.protocol] || "").trim().replace(/\/+$/, "") === x.base) draft[x.protocol] = "";
      }
      const v = draft[apiField[draft.api]] ? draft.api : ["openai", "responses", "anthropic", "gemini", "decide"].find((a) => draft[apiField[a]]);
      showApi(v || draft.api);
      draft.onModelPrefs?.(); // the APIs a model can be given follow the URLs
    };
    draft.onV1 = (rs) => {
      for (const x of rs) if (x.v1 && (draft[x.protocol] || "").trim().replace(/\/+$/, "") + "/v1" === x.v1) draft[x.protocol] = x.v1;
      showApi(draft.api);
    };
    curlBase = (api, base) => {
      carried = null;
      draft[apiField[api]] = base;
      showApi(api);
      draft.onModelPrefs?.();
    };
    // Detect asks OpenAI's, Anthropic's and Gemini's APIs (#1346)
    urlWrap.append(detectAPIs(p, () => url.value, useDetected));
    ed.append(...field("Base URL", urlWrap));
  }

  const adv = edAligned(el("details", "more advanced"));
  adv.open = advanced && advanced.of === editing ? advanced.open : advancedSet(draft, p) || (custom && !!(draft.balanceURL || "").trim());
  const of = editing;
  adv.onfold = (open) => { advanced = { of, open }; };
  adv.append(el("summary", "", t("Advanced")));
  const advIn = el("div", "inner");
  adv.append(advIn);
  // a plugin's panels for this provider (magpie.panels' provider), told
  // which: rows of the form, before Advanced
  const panels = p && magpie.slot?.("provider", { provider: { id: p.id, name: p.name || p.id } }) || "";
  // Routing, Rate limited and Stays: changed by few, so under Advanced, at
  // its top, and opening it when one isn't its default (the owner, 11-12)
  const routingAdvanced = (p) => {
    if (!(advanced && advanced.of === editing) && ((draft.routing ?? p.routing) || (draft.affinity ?? p.affinity) || (draft.sink ?? p.sink))) adv.open = true;
    return renderRouting(p);
  };

  const unmaskRow = (hint, urls) => {
    const [ltk, lcb] = tick(t("Send requests unmasked"), !!draft.unredacted);
    const row = field(t("Masking"), ltk, hint), note = el("div", "hint unmasked-away");
    row[1].append(note);
    showLocal = () => {
      const host = draft.unredacted && (urls ? awayHost(urls()) : p.name);
      note.hidden = !(note.textContent = host ? t("{host} isn't on this computer or your local network: turned on, requests go to it unmasked.", { host }) : "");
      if (draft.unredacted && urls) askLANNames(urls(), showLocal);
    };
    lcb.onchange = () => { draft.unredacted = lcb.checked; showLocal(); };
    showLocal();
    return row;
  };

  if (p?.account) {
    const a = p.account;
    if (subOf(a.agent)) {
      // switched connected or not (Greatrobbort on X)
      const alone = /^c(laude|odex)$/.test(a.agent) ? " " + t("Just want accounts switched? {agent} needn't be connected to magpie.", { agent: a.agentName }) : "";
      ed.append(...field(t("Accounts"), renderAccounts(a, p), (p.routing ? t("Tick every account to use; Routing says how requests spread over them.") + (subOf(a.agent).own ? " " + t("Only requests through magpie use them; {agent} itself stays signed in as it is.", { agent: a.agentName || p.name }) : "") : subOf(a.agent).single ? t("{agent} keeps one account; the gateway runs it for every request. Signing in to another replaces it.", { agent: a.agentName }) : subOf(a.agent).own && (a.logins || []).some((l) => l.own) ? t("The gateway uses the first. Tick more and it moves on to the next when the one before it is out of quota. {agent} itself stays signed in as it is.", { agent: a.agentName && a.agentName !== a.agent ? a.agentName : p.name }) : subOf(a.agent).own || subOf(a.agent).plugin ? t("The gateway uses the first. Tick more and it moves on to the next when the one before it is out of quota.") : t("{agent} signs in to the first. Tick more and magpie moves on to the next when the one before it is out of quota. Sessions already running keep theirs until restarted.", { agent: a.agentName })) + alone));
      ed.append(...pluginOptionsField(subOf(a.agent), true));
      if ((a.logins || []).filter((l) => l.active || l.on).length > 1) advIn.append(...routingAdvanced(p));
    } else {
      const acct = el("div", "acct");
      acct.append(icon(a.agentIcon), el("span", "n", a.user), hideAccounts.eye(a.user, p.id), planChip(accountPlan(a)));
      ed.append(...field(t("Account"), acct, t("{agent}'s sign-in, read from its own files. Sign out there and this provider goes away.", { agent: a.agentName })));
    }
    ed.append(...field(t("Models"), renderModels(p), pluginFilterNote(subOf(a.agent))));
    if (p.drawIds?.length) ed.append(...renderDrawers(p));
    if (p.filmIds?.length) ed.append(...renderVideomakers(p));
    ed.append(...retrievalRows(p));
    // the subscription's own warm-up, check-in and resets first
    // and Advanced opened when one is on, as for Routing: the user who set
    // a warm-up finds it where it went (ChrisYagao on X: "我的预热去哪里了")
    if (subOf(a.agent)) advIn.append(...provPrefsField(a.agent, () => !(advanced && advanced.of === of) && provPrefsOn(a.agent) && (adv.open = true)));
    // the Codex client, from Agents › Codex too, which gateway mode has not
    if (a.agent === "codex") {
      const box = el("div", "codex-client"), draw = () => box.replaceChildren(codexMenuBtn(CODEX_CLIENTS, prefs?.codexClient, "Codex client", "codexClient", "client", draw));
      draw();
      if (!prefs) loadSettings().then(draw, () => {});
      advIn.append(...field(t("Codex client"), box, t("Which Codex requests to your ChatGPT accounts say they come from: the CLI or the desktop app")));
    }
    // a subscription's window too: Codex's backend says 272K for models
    // that take 872K (#120)
    const cx = input(draft.contexts || "", t("e.g. 128k · or gpt-6=1m, comma separated"));
    advIn.append(...field(t("Context window"), contextPicks(p, cx), t("How long a request the models take, told to the agents; empty leaves it to the vendor and models.dev")));
    advIn.append(...outputField(p));
    advIn.append(...compactField(p));
    if (p.carriesCompaction) advIn.append(...nativeCompactionField(() => true)[0]);
    advIn.append(...field(t("Fallback"), renderFallback(p), fallbackHint(p)));
    const proxies = el("div", "stack");
    proxies.append(proxyPicker());
    const perAccount = subOf(a.agent) ? accountProxyPicker(a, p) : null;
    if (perAccount) proxies.append(perAccount);
    advIn.append(...field(t("Proxy"), proxies));
    advIn.append(...concurrencyField(p));
    advIn.append(...priceRateField(), ...countFreeField(), ...billingField(), ...rateWindowsField());
    advIn.append(...unmaskRow(""));
    ed.append(...pluginOptionsField(subOf(a.agent)));
    // a plugin's provider is reached inside magpie: its plugin:// URLs go
    // nowhere to show or test
    const urls = [p.chat, p.responses, p.anthropic].filter(Boolean);
    if (urls.length && !urls.some((u) => u.startsWith("plugin://"))) ed.append(...field(t("Endpoints"), renderEndpoints(p, p)));
    ed.append(panels, adv);
    groupAdvanced(advIn);
    const bar = el("div", "bar");
    // removing only hides it from magpie; the agent stays signed in
    const del = el("button", "text danger", t("Remove"));
    del.title = t("{agent} stays signed in; magpie just stops offering it", { agent: a.agentName });
    del.onclick = () => providerAction("delete", { id: p.id }, t("{name} removed", { name: p.name }));
    bar.append(del, el("span", "grow"));
    const cancel = el("button", "text ed-cancel", t("Cancel"));
    cancel.onclick = cancelEdit;
    const saveBtn = el("button", "text primary", t("Save"));
    saveBtn.onclick = () => {
      if (pickingNone()) return editorError(t("Pick a model first."), "warn");
      const cx = parseContexts(draft.contexts || "");
      if (cx.error) return contextError(ed, cx.error);
      const ox = parseContexts(draft.outputs || "");
      if (ox.error) return outputError(ed, ox.error);
      const cpx = parseContexts(draft.compacts || "");
      if (cpx.error) return compactError(ed, cpx.error);
      const maxImages = magpieCore.maxImagesOf?.(ed);
      if (maxImages === false) return;
      const proxy = proxyOfDraft();
      if (proxy === null) return proxyError(ed);
      const own = accountProxiesOfDraft();
      if (own.missing) {
        const line = [...ed.querySelectorAll(".acct-proxy")].find((x) => x.dataset.user.toLowerCase() === own.missing);
        shown(line?.querySelector(".proxy-url"))?.focus(NO_SCROLL);
        return editorError(t("Proxy of {user}: type its address, like http://127.0.0.1:7890", { user: line?.dataset.user || own.missing }), "warn");
      }
      const maxConcurrency = concurrencyOfDraft();
      if (maxConcurrency === undefined) return concurrencyError(ed);
      const maxAccounts = concurrencyOfDraft("maxAccounts");
      if (maxAccounts === undefined) return accountsError(ed);
      const queue = queueOfDraft();
      if (queue.bad) return queueError(ed, queue.bad);
      const priceRate = priceRateOfDraft();
      if (priceRate === undefined) return priceRateError(ed);
      const rateWindows = magpieCore.rateWindowsOfDraft?.();
      if (rateWindows === false) return magpieCore.rateWindowsError(ed);
      if (priceTypedError(ed)) return;
      const picked = accountModelsDraft(p);
      if (picked === false) return pickError();
      const body = { id: p.id, models: chosenIds(), noModels: noneChosen(), bestInFamily: bestChosen(), unlisted: draft.unlisted, hiddenDrawers: draft.hiddenDrawers, hiddenVideomakers: draft.hiddenVideomakers, fallback: draft.fallback, contexts: cx.map, outputs: ox.map, compacts: cpx.map, maxImages, proxy, accountProxies: own.map, maxConcurrency, maxAccounts, ...queue, priceRate, rateWindows, modelPrefs: modelPrefsOfDraft(), unredacted: !!draft.unredacted, countFree: !!draft.countFree, billing: draft.billing || "", ...(p.carriesCompaction ? { nativeCompaction: !!draft.nativeCompaction } : {}), ...routingOfDraft(p) };
      saving(saveBtn, t("Saving…"));
      saveAccountModelsDraft(picked).then(() => savePluginOptions(subOf(a.agent))).then(() => providerAction("save", body, t("{name} saved", { name: p.name })), (e) => { doneSaving(saveBtn); editorError(e.message || String(e)); }); };
    bar.append(cancel, saveBtn);
    ed.append(bar);
    return ed;
  }

  // A preset can expose an endpoint field for an existing configuration.
  let endpoint = null;
  if (pr?.endpoint) {
    if (draft.chat === undefined) { draft.chat = p?.chat || ""; draft.responses = p?.responses || ""; }
    endpoint = input(draft.chat || draft.responses || "", pr.endpoint, "url");
    endpoint.classList.add("endpoint");
    endpoint.oninput = () => { draft.chat = draft.responses = endpoint.value.trim(); refreshEndpoints(); showCompaction(); showSocket(); };
    ed.append(...field(t("Endpoint"), endpoint, pr.endpointHint ? t(pr.endpointHint) : ""));
  }

  // a local server's address moves each URL, keeping its path
  // (provider.AtAddress); shown first, never folded (mengxiangziyou on X)
  let address = null, addressField = null;
  if (pr?.kind === "local") {
    // a saved provider's URLs start it; a new one's are the preset's
    const own = draft.chat !== undefined;
    // oMLX's decision API (#1641) is the same server's, and moves with it
    draft.addressFrom ??= { chat: draft.chat ?? pr.chat ?? "", responses: draft.responses ?? pr.responses ?? "", anthropic: draft.anthropic ?? pr.anthropic ?? "", decide: draft.decide ?? (p?.decide || pr.decide || "") };
    draft.addressWas ??= own ? originOf(draft.addressFrom) : "";
    draft.address ??= draft.addressWas;
    address = input(draft.address, originOf(pr));
    address.inputMode = "url";
    address.classList.add("address");
    // the Jev endpoint field follows the decision API until typed
    address.oninput = () => {
      draft.address = address.value;
      refreshEndpoints();
      const du = ed.querySelector("input.decide-url");
      if (du && draft.decide === draft.addressFrom.decide) du.value = movedURLs(draft)?.decide || draft.decide;
    };
    const keys = address.onkeydown;
    address.onkeydown = (e) => { keys(e); if (e.key === "Enter" && isNew) save(); };
    addressField = field(t("Server address"), address, t("Where the server listens; change the port, or give another computer's address"));
  }

  // null, not false, with no key (willz)
  const copied = (!p && draft.copyOf && providers.providers.find((x) => x.id === draft.copyOf)) || null;
  const keyHint = p?.key.set ? t("{masked} · paste a new key to replace it", { masked: p.key.masked })
    : copied?.key.set ? t("{masked} · {name}'s key, or paste another", { masked: copied.key.masked, name: copied.name })
    : t(pr?.keyHint || (p?.key.optional || copied?.key.optional ? "optional for local servers" : "paste an API key"));
  const key = input(draft.key || "", keyHint, "password");
  // many keys pasted at once (361 on Discord): the first is the key, the others its accounts
  const keyCount = el("span", "hint key-count");
  const countKeys = () => {
    const n = splitKeys(key.value).length;
    keyCount.textContent = n > 1 ? t("{n} keys", { n }) : "";
    keyCount.title = n > 1 ? t("The first is tried first; the other {n} are added to its accounts", { n: n - 1 }) : "";
  };
  key.oninput = () => { draft.key = key.value; countKeys(); };
  // a pasted curl command fills the form (@mark_li21 on X)
  const fromCurl = (e) => {
    const text = e.clipboardData?.getData("text") || "";
    const c = magpieCore.curlOf?.(text) || magpieCore.envOf?.(text);
    if (!c) return false;
    const env = !!c.bases;
    e.preventDefault();
    const took = [], notes = [];
    if (curlBase) {
      for (const [api, base] of env ? c.bases : c.api ? [[c.api, c.base]] : []) {
        curlBase(api, base);
        took.push(t("Base URL") + " (" + t(API_NAMES[api]) + ")");
      }
    }
    // no key box when keys are Accounts: none taken unseen
    if (c.key && key.isConnected) { key.value = draft.key = c.key; countKeys(); took.push(t("API key")); }
    if (curlModel && c.model) { curlModel(c.model); took.push(t("model {model}", { model: c.model })); }
    if (took.length) notes.push(env ? t("Filled in from the pasted text: {what}.", { what: took.join(" · ") }) : t("Filled in from the curl command: {what}.", { what: took.join(" · ") }));
    if (curlBase && !c.api) notes.push(t("Its URL isn't an address ending in /chat/completions, /messages or /responses: type the base URL."));
    if (curlBase && c.urlHole) notes.push(t("Replace {part} in the base URL.", { part: c.urlHole }));
    if (c.placeholder) notes.push(t("Its key, {key}, only stands for one: paste your own API key.", { key: c.placeholder }));
    if (!c.key) shown(key)?.focus({ preventScroll: true });
    editorError(notes.join(" "), "note");
    return true;
  };
  // not fromCurl itself: an on-handler giving back false cancels the paste
  if (url) url.onpaste = (e) => { fromCurl(e); };
  key.onpaste = (e) => {
    if (fromCurl(e)) return;
    const keys = splitKeys(e.clipboardData?.getData("text") || "");
    if (keys.length < 2) return;
    e.preventDefault();
    // an input keeps no line breaks: the keys are kept comma separated
    key.value = draft.key = keys.join(", ");
    countKeys();
  };
  countKeys();
  key.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter" && isNew) save(); else if (e.key === "Escape") cancelEdit(); };
  const side = el("div", "side");
  side.append(keyCount);
  const eye = el("button", "text", t("Show"));
  let revealed = false; // the saved key is in the box, not a draft
  eye.onclick = async () => {
    if (key.type === "password") {
      if (!key.value && p?.key.set) {
        try { key.value = (await api("provider/key", { id: p.id })).key; revealed = true; } catch (e) { statusErr(e); return; }
      }
      key.type = "text"; eye.textContent = t("Hide");
    } else {
      if (revealed && !draft.key) key.value = "";
      revealed = false;
      key.type = "password"; eye.textContent = t("Show");
    }
  };
  side.append(eye);
  const keysUrl = p?.keysUrl || pr?.keysUrl;
  // the link follows the plan picked: a region's keysUrl goes with its
  // endpoints, and one without falls back to the preset's own page
  if (keysUrl) {
    const b = el("button", "link", t("Get a key ↗"));
    b.onclick = () => {
      api("open", { url: draft?.keysUrl || pr?.keysUrl || p?.keysUrl });
    };
    side.append(b);
  }
  const keyWrap = el("div", "pair");
  keyWrap.append(key, side);
  if (addressField) ed.append(...addressField);
  if (p?.keyList?.length) ed.append(...field(t("Accounts"), renderKeyAccounts(p), p.routing ? t("Tick every key to use; Routing says how requests spread over them.") : t("Tick every key to use. Requests go to the first; when it runs out of quota or hits a rate limit, the next ticked key takes over.")));
  if (p?.keyList?.filter((k) => k.on).length > 1) advIn.append(...routingAdvanced(p));
  // keys are replaced in Accounts; the box is for no key yet (Kylin_Cloud on X)
  if (!p?.keyList?.length) ed.append(...field(t("API key"), keyWrap, isNew ? t("Kept in ~/.config/magpie/providers.json, readable by you alone. Nothing is read from your shell.") : ""));

  // blank, the preset's (treeman_26897)
  if (remoteNew) {
    const idIn = input(draft.remoteID ?? "", draft.id);
    name = input(draft.remoteName ?? (draft.name === pr.name ? "" : draft.name), pr.name);
    name.className = "provider-name";
    idIn.className = "provider-id";
    name.oninput = idIn.oninput = () => {
      draft.remoteName = name.value;
      draft.remoteID = idIn.value;
      draft.name = name.value.trim() || pr.name;
      draft.id = slug(idIn.value) || slug(name.value) || pr.id;
      idIn.placeholder = draft.id;
    };
    name.onkeydown = idIn.onkeydown = key.onkeydown;
    ed.append(...field(t("Name"), name), ...field(t("ID"), idIn));
  }
  // off when added
  if ((p?.preset || pr?.id) === "remote-magpie" && !p?.account) {
    // KoiLx0 on X: its skills and prompts; an agent connected there,
    // installed here, connected here too, one disconnected here stays so
    // (agent.SetConnectAgents)
    for (const [k, say, head, to] of [
      ["libraryMCP", t("Add its MCP servers to the Library"), t("MCP servers"), ed],
      ["libraryShared", t("Use its skills and prompts"), t("Skills and prompts"), ed],
      ["connectAgents", t("Connect new agents to this remote"), t("Agents"), advIn],
    ]) {
      const [l, c] = tick(say, (draft[k] ??= !!p?.[k]));
      l.classList.add(k.replace(/(?=[A-Z])/, "-").toLowerCase());
      c.onchange = () => (draft[k] = c.checked);
      to.append(...field(head, l));
    }
  }
  // lcc580 on X
  if ((p?.preset || pr?.id) === "remote-magpie") {
    const [l, c] = tick(t("With the provider serving it there"), !!draft.upstreamProviders);
    l.classList.add("upstream-providers");
    c.onchange = () => { draft.upstreamProviders = c.checked; draft.onUpstreamProviders?.(); };
    ed.append(...field(t("Model names"), l));
  }

  // A user-defined provider can have its own picture; presets keep theirs.
  if (custom) ed.append(...field(t("Icon"), iconPicker(ed), ""));

  // the user's own request headers, a preset's or a custom one's
  if (custom) {
    if (!draft.headers.length) draft.headers.push(["", ""]);
    advIn.append(...field(t("Headers"), headerEditor(), t("Extra HTTP headers sent to the vendor, applied after auth. For gateways that need a private scheme. ${sessionId} in a value is the conversation's id; ${threadId} is the thread's, where the agent names one (Codex), else the same.")));
  } else {
    advIn.append(...field(t("Headers"), headerEditor(pr?.headerHints || []), t("Optional headers sent with every request to {p}, applied after auth. ${sessionId} in a value is the conversation's id; ${threadId} is the thread's, where the agent names one (Codex), else the same.", { p: pr?.name || p?.name })));
  }
  // and JSON fields of the user's own for each request's body (#1604)
  advIn.append(...field(t("Extra body"), extraBodyEditor(), t("JSON fields added to the body of every request to the vendor. A field the request has already is kept; write \"!name\" to replace it. ${sessionId} is the conversation's id; ${threadId} is the thread's, where the agent names one (Codex), else the same.")));
  // and headers of the vendor's reply passed on to the agent (#4145)
  const replyIn = input(draft.replyHeaders || "", "X-Trace-Id, X-Foo");
  replyIn.classList.add("reply-headers");
  replyIn.oninput = () => { draft.replyHeaders = replyIn.value; };
  advIn.append(...field(t("Reply headers"), replyIn, t("Headers of the vendor's reply passed on to the agent, separated by commas, in any case. Request IDs (X-Request-Id, Request-Id, X-OneAPI-Request-ID) always are; cookies, CORS and the body's own headers never.")));
  const passIn = input(draft.passHeaders || "", "X-Tenant-Id");
  passIn.classList.add("pass-headers");
  passIn.oninput = () => { draft.passHeaders = passIn.value; };
  advIn.append(...field(t("Request headers to pass"), passIn, t("Headers of the agent's request passed on as sent, separated by commas. The agent's value stands over a header above. Keys, cookies and the connection's own never are.")));
  const proxies = el("div", "stack");
  proxies.append(proxyPicker());
  const perKey = keyProxyPicker(p);
  if (perKey) proxies.append(perKey);
  advIn.append(...field(t("Proxy"), proxies));
  advIn.append(...concurrencyField(p));
  advIn.append(...priceRateField(), ...keyRateField(p, "topUpRateField", custom || p?.topUpRate), ...keyRateField(p), ...countFreeField(), ...billingField(), ...rateWindowsField());

  // a relay that searches the web as its vendor does gets a client's search as sent (#359)
  if (custom) {
    const [stk, scb] = tick(t("Searches the web by itself"), !!draft.searches);
    scb.onchange = () => { draft.searches = scb.checked; };
    const row = field(t("Web search"), stk, t("For a relay in front of Anthropic's or OpenAI's API: Claude Code's WebSearch and Codex's web_search and web.run go to it as sent, not through magpie's search. magpie doesn't automatically search with it for other models, but you can name it as the searcher."));
    showSearch = () => { for (const e of row) e.style.display = searchable() ? "" : "none"; };
    showSearch();
    advIn.append(...row);
  }

  // a third-party Anthropic API's key header: both, or one for a service refusing two (Aloha)
  const twoKeyHeaders = () => {
    if (p?.account) return false;
    if (p && !custom) return !!p.bothAuth;
    const a = ((draft.anthropic ?? (isNew && pr ? pr.anthropic : "")) || "").trim();
    if (!a) return false;
    let host = "";
    try { host = new URL(/^[a-z]+:\/\//i.test(a) ? a : "https://" + a).hostname.toLowerCase(); } catch { return true; }
    return !host.endsWith("anthropic.com");
  };
  if (!p?.account) {
    const seg = segs([["", t("Both")], ["x-api-key", "x-api-key"], ["bearer", "Authorization: Bearer"]], draft.authHeader || "", (v) => { draft.authHeader = v; });
    seg.classList.add("auth-header");
    const row = field(t("Key header"), seg, t("Which header the API key goes in on the Anthropic API. Most services take both; pick one for a service that refuses the two together. magpie also switches to one by itself when a service says so."));
    showAuth = () => { for (const e of row) e.style.display = twoKeyHeaders() ? "" : "none"; };
    showAuth();
    advIn.append(...row);
  }

  // the agent's User-Agent (#1851); an account or ownClient keeps its own
  const uaPassable = () => !p?.account && !(p ? p.ownClient : pr?.ownClient);
  if (uaPassable()) {
    const [utk, ucb] = tick(t("Send the agent's own User-Agent"), draft.passUserAgent !== false);
    ucb.onchange = () => { draft.passUserAgent = ucb.checked; };
    advIn.append(...field(t("User-Agent"), utk, t("Off, every request goes as magpie. A User-Agent set in Headers above always wins.")));
  }

  const addressOf = (k) => (draft[k] ?? (isNew && pr ? pr[k] : "")) || "";
  // another magpie masks by its own Settings (CrazyMouse_TT on X)
  const remote = (p?.preset || pr?.id) === "remote-magpie";
  advIn.append(...unmaskRow(t(remote ? "The other magpie gets requests as written and masks them by its own Settings › Privacy. Off, they are masked here first." : "For a model running on this computer or your local network: secrets, personal data and your masked words go to it as written. Leave it off for a local relay or proxy that passes requests on to a vendor."), () => remote ? [] : ["chat", "responses", "anthropic", "gemini", "decide"].map(addressOf)));

  // a user's provider whose certificate nothing trusts (#2383, provider.TakesInsecureTLS)
  const tlsTakes = () => custom && (!p || !!p.takesInsecureTLS);
  const onHTTPS = () => ["chat", "responses", "anthropic", "gemini", "decide"].map(addressOf).some((u) => /^\s*https:\/\//i.test(u));
  if (tlsTakes()) {
    const [ctk, ccb] = tick(t("Don't check its certificate"), !!draft.insecureTLS);
    ctk.classList.add("insecure-tls");
    ccb.onchange = () => { draft.insecureTLS = ccb.checked; };
    const row = field(t("Certificate"), ctk, t("For your own server with a self-signed certificate or one from your company's CA. magpie then can't tell it from another machine answering at its address: turn it on only on a network you trust."), t("Turn it on only on a network you trust."));
    const [htk, hcb] = tick(t("HTTP/1.1 only"), !!draft.http1);
    hcb.onchange = () => { draft.http1 = hcb.checked; };
    const hrow = field(t("HTTP version"), htk);
    showTLS = () => { for (const e of [...row, ...hrow]) e.style.display = onHTTPS() ? "" : "none"; };
    showTLS();
    ed.append(...row);
    advIn.append(...hrow);
  }
  // a client certificate and server CA (#5596, mTLS), and a self-signed
  // server's certificate pinned (Zhangzhangi on X), in tlscerts.js
  const certTakes = () => p ? !!p.takesClientCert : (custom || remote);
  const certAt = document.createComment("");
  advIn.append(certAt);
  // an editor closed before the import is in (#6216) has no draft, or
  // another editor's: no rows for it
  const certDraft = draft;
  loadAsset("tlscerts.js").then(() => draft === certDraft && magpieCore.tlsCertRows({ p, pr, draft, at: certAt, certTakes, onHTTPS, addressOf, asTyped, show: (f) => { const was = showTLS; showTLS = () => { was(); f(); }; showTLS(); }, save: (f) => { pinBody = f; } }), statusErr);
  // Responses over WebSocket (#5781), its row in socketrow.js
  const socketable = () => !p?.account && /^\s*https?:\/\//i.test(addressOf("responses"));
  const sockAt = document.createComment("");
  advIn.append(sockAt);
  loadAsset("socketrow.js").then(() => draft === certDraft && magpieCore.socketRow({ p, draft, at: sockAt, socketable, addressOf, show: (f) => { showSocket = f; f(); } }), statusErr);
  // off, a 429 or quota refusal rests none of its keys (LimitRestOff, zoecats)
  if (custom) {
    const [rtk, rcb] = tick(t("Set it aside when out of quota or rate limited"), !draft.limitRestOff);
    rcb.onchange = () => { draft.limitRestOff = !rcb.checked; };
    advIn.append(...field(t("Rests"), rtk, t("Off: a 429 or an out-of-quota refusal doesn't rest its keys, and the next request is sent to it as usual. For a relay whose limits pass in a moment.")));
  }

  if (p ? p.takesPassErrors : custom) {
    const b = el("button", "sess-pick pass-errors"), d = draft;
    loadAsset("passerrors.js").then(() => magpieCore.passErrorsFill(b, d), statusErr);
    advIn.append(...field(t("Errors"), b));
  }

  // image-files, on DeepSeek's own API (#5407)
  if (p?.takesImageFiles) {
    const [itk, icb] = tick(t("Upload images once and send them by file id"), !draft.imageFilesOff);
    itk.classList.add("image-files");
    icb.onchange = () => { draft.imageFilesOff = !icb.checked; };
    advIn.append(...field(t("Images"), itk, t("Off: an agent's images are sent inline on every turn.")));
  }

  let balFix = null, balSlot = null;
  if (custom) {
    balSlot = el("div", "bal-slot");
    balSlot.style.display = "contents";
    advIn.append(balSlot);
  }
  if (p?.balanceToken?.takes || custom) {
    const saved = !!p?.balanceToken?.set;
    const tok = input(draft.balanceToken || "", saved && !draft.clearBalanceToken ? t("saved · paste a new one to replace it") : t("optional · the account's system access token"), "password");
    tok.oninput = () => { draft.balanceToken = tok.value.trim(); };
    tok.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Escape") cancelEdit(); };
    const pair = el("div", "pair");
    pair.append(tok);
    if (saved && !draft.clearBalanceToken) {
      const side = el("div", "side");
      const drop = el("button", "text", t("Remove"));
      drop.onclick = () => { draft.clearBalanceToken = true; draft.balanceToken = ""; tok.value = ""; tok.placeholder = t("optional · the account's system access token"); drop.remove(); balFix?.refresh(); };
      side.append(drop);
      pair.append(side);
    }
    const tokHelp = custom
      ? t("Leave it empty to read the key's own balance: most relays tell it at the Balance URL above (a sub2api relay's …/v1/usage, a new-api relay's …/api/usage/token). Only for the whole account's balance: a new-api relay's System Access Token, or a sub2api panel's login token (a JWT, sent as a Bearer); it is used for nothing else.")
      : p.balanceURL
      ? t("What the Balance URL is asked with in place of the key, when it wants the account's own token: a new-api relay's System Access Token, or a sub2api panel's login token (a JWT, sent as a Bearer); it is used for nothing else.")
      : t("A key tells only what is left on itself. For the whole account's balance on the Usage page, generate a System Access Token in {p}'s settings and paste it here; it is used for nothing else.", { p: pr?.name || p.name });
    const [label, wrap] = field(t("Account balance"), pair, tokHelp);
    if (custom) {
      balFix = balanceFix(p);
      wrap.append(balFix);
      // whatever is typed may make it or unmake it, but the User ID keeps its place
      ed.addEventListener("input", (e) => { if (!e.target.closest?.(".bal-uid")) balFix.refresh(); });
    }
    advIn.append(label, wrap);
  }

  // regional endpoints or plans: one selector the base URLs follow
  let refreshEndpoints = () => {}, onRegion = () => {};
  if (pr?.regions?.length) {
    const seg = el("div", "segs regions");
    const cur = regionAt(pr, draft) || pr.regions.find((r) => r.decide && r.decide === (draft.decide ?? pr.decide)) || pr.regions[0];
    for (const r of pr.regions) {
      const b = el("button", "opt" + (r.id === cur.id ? " on" : ""), t(r.name));
      b.onclick = () => {
        draft.chat = r.chat || ""; draft.responses = r.responses || ""; draft.anthropic = r.anthropic || "";
        draft.keysUrl = r.keysUrl || "";
        const site = ed.querySelector(".ehead .link.site");
        if (site && pr.regions.some((x) => x.website)) {
          site.dataset.url = r.website || pr.website;
          site.textContent = hostOf((r.website ? r : pr).siteHost || site.dataset.url) + " ↗";
        }
        onRegion(r);
        for (const x of seg.querySelectorAll(".opt")) x.classList.toggle("on", x === b);
        slide(seg, "regions");
        refreshEndpoints();
      };
      seg.append(b);
    }
    queueMicrotask(() => {
      slide(seg, "regions");
      // the region in use in view, where they scroll
      const on = seg.querySelector(":scope > .on");
      if (on && seg.scrollWidth > seg.clientWidth) seg.scrollLeft = on.offsetLeft - (seg.clientWidth - on.offsetWidth) / 2;
    });
    ed.append(...field(t(pr.regionLabel || "Region"), seg, t(pr.splitAccounts ? "pick the region of your {p} account" : "which endpoint {p} is reached through", { p: pr.name })));
  }

  if (p) ed.append(...field(t("Models"), renderModels(p), ""));
  if (p?.drawIds?.length) ed.append(...renderDrawers(p));
  if (p?.filmIds?.length) ed.append(...renderVideomakers(p));
  ed.append(...retrievalRows(p));
  {
    // the window agents are told a model has, over what the vendor or
    // models.dev says: one for all of them, and model=size for one
    const cx = input(draft.contexts || "", t("e.g. 128k · or gpt-6=1m, comma separated"));
    if (!decideOnly(p || pr)) advIn.append(...field(t("Context window"), contextPicks(p, cx), t("How long a request the models take, told to the agents; empty leaves it to the vendor and models.dev")));
    if (!decideOnly(p || pr)) advIn.append(...outputField(p));
    if (!decideOnly(p || pr)) {
      advIn.append(...compactField(p));
      const [row, refresh] = nativeCompactionField(carriesCompaction);
      advIn.append(...row);
      showCompaction = refresh;
    }
  }
  if (p && !decideOnly(p)) advIn.append(...field(t("Fallback"), renderFallback(p), fallbackHint(p)));
  else if (custom) {
    const ex = input(draft.extra.join(", "), t("model ids, comma separated · e.g. gpt-5.5, claude-sonnet-5"));
    const pick = addFormModels(ex);
    ex.oninput = () => { draft.extra = typedIds(ex.value); pick.draw(); };
    curlModel = (id) => {
      if (!draft.extra.includes(id)) draft.extra = [...draft.extra, id];
      ex.value = draft.extra.join(", ");
      pick.draw();
    };
    ed.append(...field(t("Models"), pick.box, t("Optional: Fetch models to pick from the vendor's list, or type ids; none picked, magpie asks for the list after saving.")));
  }

  // Jev's endpoint may be its gateway's own (Cloudflare's …/ai/run)
  if (decides && !custom && (p?.preset || pr?.id) !== "remote-magpie") {
    if (draft.decide === undefined) draft.decide = p?.decide || pr?.decide || "";
    const du = input((address && movedURLs(draft)?.decide) || draft.decide, pr?.decide || "https://…", "url");
    du.classList.add("decide-url");
    du.oninput = () => { draft.decide = du.value; };
    onRegion = (r) => {
      if (r.decide) draft.decide = du.value = r.decide;
      else if (!pr?.decide) draft.decide = du.value = r.chat && r.chat === p?.chat ? p?.decide || "" : "";
    };
    const jev = decideOnly(p || pr) && /jev/i.test(pr?.name || p?.name || "");
    const hint = jev ? t("The address Jev is asked at; paste the one from your gateway's docs, e.g. Cloudflare's …/accounts/<account id>/ai/run") : t("The address its decision models are asked at, POST …/systemone under it");
    ed.append(...field(t(jev ? "Jev endpoint" : "System One endpoint"), du, hint));
  }

  if (!custom && !(decides && !p)) {
    const ebox = el("div");
    const row = field(t("Endpoints"), ebox, "");
    refreshEndpoints = () => {
      const base = p || pr || {};
      const src = { chat: draft.chat || base.chat || "", responses: draft.responses || base.responses || "", anthropic: draft.anthropic || base.anthropic || "", decide: (pr && !pr.decide ? draft.decide ?? base.decide : base.decide) || "" };
      Object.assign(src, address && movedURLs(draft));
      ebox.replaceChildren(renderEndpoints(p, src));
    };
    refreshEndpoints();
    ed.append(...row);
  }
  ed.append(panels, adv);
  groupAdvanced(advIn);

  if (custom) {
    const more = edAligned(el("details", "more"));
    more.append(el("summary", "", t("More endpoints")));
    const inner = el("div", "inner");
    // the other protocols' URLs, drawn again when the base URL's changes
    const eps = el("div");
    eps.style.display = "contents";
    fillEndpoints = () => {
      eps.replaceChildren();
      const add = (label, key, ph, hint) => {
        if (apiField[draft.api] === key) return;
        const i = input(draft[key], ph, "url");
        i.oninput = () => { draft[key] = i.value; if (carried?.from === key) carried = null; showSearch(); showLocal(); showTLS(); showAuth(); showCompaction(); showSocket(); draft.onModelPrefs?.(); };
        eps.append(...field(t(label), i, t(hint)));
      };
      add("OpenAI URL", "chat", "https://…/v1", "if the vendor also serves chat completions");
      add("Anthropic URL", "anthropic", "https://…", "if the vendor also serves Anthropic messages");
      add("Responses URL", "responses", "https://…/v1", "if the vendor serves the OpenAI Responses API (Codex uses it natively)");
      add("Gemini URL", "gemini", "https://…/v1beta", "if the vendor serves Google's Gemini API (generateContent)");
      // beside a conversation URL: a model can then be set to System One
      // under Model settings, for a routing group to ask
      add("System One URL", "decide", "https://…/v1", "if the vendor also serves a decision API, POST …/systemone under it; a model set to System One under Model settings is asked there");
    };
    fillEndpoints();
    inner.append(eps);
    const mu = input(draft.modelsURL, "https://…/v1/models", "url");
    mu.oninput = () => { draft.modelsURL = mu.value; };
    inner.append(...field(t("Models URL"), mu, t("Where the vendor lists its models, when that isn't under the base URL; asked with the key")));
    const cat = input(draft.catalog, t("models.dev ids, e.g. openai, deepseek"));
    cat.oninput = () => { draft.catalog = cat.value; };
    inner.append(...field(t("Catalog"), cat, t("Display names, reasoning levels and list prices for the models; for a gateway that serves several vendors, list them all, first match wins")));
    const bal = input(draft.balanceURL, "https://…/api/usage/token", "url");
    bal.classList.add("bal-url");
    bal.oninput = () => { draft.balanceURL = bal.value; balPath.placeholder = balanceFieldOf(bal.value); };
    const method = segs([["", "GET"], ["POST", "POST"]], draft.balanceMethod === "POST" ? "POST" : "", (v) => { draft.balanceMethod = v; });
    method.classList.add("bal-method");
    method.setAttribute("role", "group");
    method.setAttribute("aria-label", t("Balance request method"));
    method.title = t("How the Balance URL is asked: GET, or POST with no body for a vendor that answers only a POST");
    const balAsk = el("div", "pair bal-ask");
    balAsk.append(method, bal);
    if (p && !draft.balanceURL) loadAsset("balfound.js").then(() => magpieCore.balFound(balAsk, p, draft, bal, () => balPath), () => {});
    balSlot.append(...field(t("Balance URL"), balAsk, t("Where the vendor tells what is left on the key, asked with it like a chat request; {key} in it or in a header is each key's own, for a vendor that takes the key in the URL (…?key={key}); shown on the Usage page")));
    const balPath = input(draft.balancePath, balanceFieldOf(draft.balanceURL));
    balPath.classList.add("bal-path");
    balPath.oninput = () => { draft.balancePath = balPath.value; };
    // asked as the form has it, before a Save: what the Usage page would show
    const balPair = el("div", "pair");
    balPair.append(balPath);
    if (p) {
      const side = el("div", "side");
      const check = el("button", "text action bal-check", t("Check balance"));
      check.title = t("Ask the Balance URL now, as the form has it");
      side.append(check);
      balPair.append(side);
      const res = el("div", "bal-res");
      check.onclick = async () => {
        check.classList.add("busy");
        res.className = "bal-res wait"; res.textContent = "…"; res.title = "";
        const body = { id: p.id, balanceURL: (draft.balanceURL || "").trim(), balancePath: (draft.balancePath || "").trim(), balanceMethod: draft.balanceMethod || "", noBalanceProbe: !!draft.noBalanceProbe, headers: headersOf(draft.headers) };
        if (draft.balanceToken) body.balanceToken = draft.balanceToken;
        else if (draft.clearBalanceToken) body.clearBalanceToken = true;
        try {
          const r = await api("provider/balance", body);
          res.className = "bal-res " + (r.error ? "bad" : r.ok ? "ok" : "");
          res.textContent = r.error ? balanceError(r.error) || r.error : r.ok ? t("Balance") + " " + r.amount : t(r.looked ? "No balance at /v1/usage or /api/usage/token" : "No Balance URL to ask");
          if (r.looked) magpieCore.balFoundShow?.(r);
          res.title = r.error || "";
        } catch (e) { res.className = "bal-res bad"; res.textContent = e.message; }
        check.classList.remove("busy");
      };
      balPair.append(res);
      balPair.classList.add("wrap");
    }
    balSlot.append(...field(t("Balance field"), balPair, t("Where the amount is in the reply, e.g. data.balance; it can be a sum with + - * / and brackets, e.g. data.total / 500000 or (1 - credits.used / 70) %; \"$\" in front adds the sign, \"%\" after it shows a percent, with a bar; several, each with a label, go apart by \";\", e.g. 5h: a.used / a.cap %; $credits.left; a list's items are a.*.used, or a[status=active].used for those that match, put in sum(), max(), min() or count(); an amount the reply hasn't shows \"—\" and the others still show")));
    more.append(inner);
    ed.append(more);
  }

  const bar = el("div", "bar");
  if (p) {
    const del = el("button", "text danger", t("Remove"));
    del.onclick = () => providerAction("delete", { id: p.id }, t("{name} removed", { name: p.name }));
    bar.append(del);
  }
  if (p && pr?.kind === "remote") {
    const more = el("button", "text", t("Add another {name}", { name: pr.name }));
    more.title = t("One more {name} provider, with its own key, headers and models", { name: pr.name });
    more.onclick = async () => { if (await leaveDraft()) reEdit({ preset: pr.id }); };
    bar.append(more);
  }
  if (p) {
    const dup = el("button", "text", t("Duplicate"));
    dup.title = t("A new provider with {name}'s URLs, key, headers, models and balance settings, to change before adding", { name: p.name });
    dup.onclick = async () => { if (await leaveDraft()) duplicateProvider(p); };
    bar.append(dup);
  }
  bar.append(el("span", "grow"));
  const cancel = el("button", "text ed-cancel", t("Cancel"));
  cancel.onclick = cancelEdit;
  const saveBtn = el("button", "text primary", t(isNew ? "Add" : "Save"));
  const save = () => {
    if (p && pickingNone()) return editorError(t("Pick a model first."), "warn");
    // a typed icon address first; one that fails stays (hoobnn)
    const waiting = custom && ed.iconFlush?.();
    if (waiting) return waiting.then((ok) => ok && save());
    // new: an Add never replaces a provider that has the id already
    const body = { id: p ? slug(draft.id) || p.id : draft.id, from: p?.id, name: draft.name, preset: draft.preset, key: draft.key || "", chat: draft.chat, responses: draft.responses, anthropic: draft.anthropic, gemini: (draft.gemini || "").trim(), catalog: draft.catalog, models: p ? chosenIds() : draft.extra, headers: headersOf(draft.headers), new: isNew };
    if (isNew && draft.copyOf) body.copyOf = draft.copyOf;
    const xb = extraBodyOf(draft.extraBody);
    if (xb.error) { shown(ed.querySelector(".extra-body textarea"))?.focus(NO_SCROLL); return editorError(t("Extra body: {why}", { why: xb.error }), "warn"); }
    body.extraBody = xb.value;
    const rh = replyHeadersOf(draft.replyHeaders);
    if (rh.error) { shown(ed.querySelector(".reply-headers"))?.focus(NO_SCROLL); return editorError(t("Reply headers: {why}", { why: rh.error }), "warn"); }
    body.replyHeaders = rh.value;
    const ph = replyHeadersOf(draft.passHeaders, true);
    if (ph.error) { shown(ed.querySelector(".pass-headers"))?.focus(NO_SCROLL); return editorError(t("Request headers to pass: {why}", { why: ph.error }), "warn"); }
    body.passHeaders = ph.value;
    if (decides || custom) body.decide = (draft.decide || "").trim();
    if (custom) {
      // the API picked for the Base URL is saved with it, and one left with
      // no URL is said rather than lost: the editor would open on another
      if (!(draft[apiField[draft.api]] || "").trim() && ["chat", "responses", "anthropic", "gemini", "decide"].some((k) => (draft[k] || "").trim())) {
        ed.querySelector(".base-url")?.focus(NO_SCROLL);
        return editorError(t("Base URL: type the {api} URL, or pick the API the URL you have is for", { api: t(API_NAMES[draft.api]) }), "warn");
      }
      body.baseAPI = draft.api === "openai" ? "chat" : draft.api;
    }
    if (custom) { body.icon = draft.icon || "generic"; body.iconFrom = draft.iconFrom || ""; body.balanceURL = (draft.balanceURL || "").trim(); body.balancePath = (draft.balancePath || "").trim(); body.balanceMethod = draft.balanceMethod || ""; body.modelsURL = (draft.modelsURL || "").trim(); }
    if (p?.takesListOff) body.listOff = !!draft.listOff;
    if (p) { body.fallback = draft.fallback; body.unlisted = draft.unlisted; body.hiddenDrawers = draft.hiddenDrawers; body.hiddenVideomakers = draft.hiddenVideomakers; body.noModels = noneChosen(); body.bestInFamily = bestChosen(); body.modelPrefs = modelPrefsOfDraft(); Object.assign(body, routingOfDraft(p)); }
    body.searches = !!draft.searches && searchable();
    for (const k of ["libraryMCP", "libraryShared", "connectAgents"]) if (draft[k] != null) body[k] = draft[k];
    if (twoKeyHeaders()) body.authHeader = draft.authHeader || "";
    body.unredacted = !!draft.unredacted;
    body.countFree = !!draft.countFree;
    body.billing = draft.billing || "";
    if (tlsTakes()) { body.insecureTLS = !!draft.insecureTLS && onHTTPS(); body.http1 = !!draft.http1 && onHTTPS(); }
    if (certTakes()) for (const k of CERT_FIELDS) body[k] = onHTTPS() ? (draft[k] || "").trim() : "";
    pinBody(body, certTakes());
    if (socketable()) body.socket = draft.socket || "";
    if (custom) body.limitRestOff = !!draft.limitRestOff;
    body.noBalanceProbe = !!draft.noBalanceProbe;
    if ((p?.preset || pr?.id) === "remote-magpie") body.upstreamProviders = !!draft.upstreamProviders;
    if (p?.takesImageFiles) body.imageFilesOff = !!draft.imageFilesOff;
    if (p ? p.takesPassErrors : custom) body.passErrors = !!draft.passErrors;
    if (!decideOnly(p || pr)) body.nativeCompaction = !!draft.nativeCompaction && carriesCompaction();
    if (uaPassable()) body.passUserAgent = draft.passUserAgent !== false;
    const cx = parseContexts(draft.contexts || "");
    if (cx.error) return contextError(ed, cx.error);
    body.contexts = cx.map;
    if (!decideOnly(p || pr)) {
      const ox = parseContexts(draft.outputs || "");
      if (ox.error) return outputError(ed, ox.error);
      body.outputs = ox.map;
      const cpx = parseContexts(draft.compacts || "");
      if (cpx.error) return compactError(ed, cpx.error);
      body.compacts = cpx.map;
      if ((body.maxImages = magpieCore.maxImagesOf?.(ed)) === false) return;
    }
    body.proxy = proxyOfDraft();
    if (body.proxy === null) return proxyError(ed);
    if (perKey) {
      const own = accountProxiesOfDraft();
      if (own.missing) {
        const line = ed.querySelector(`.acct-proxy[data-key="${own.missing}"]`);
        shown(line?.querySelector(".proxy-url"))?.focus(NO_SCROLL);
        return editorError(t("Proxy of {user}: type its address, like http://127.0.0.1:7890", { user: line?.querySelector(".who")?.textContent || own.missing }), "warn");
      }
      body.accountProxies = own.map;
    }
    body.maxConcurrency = concurrencyOfDraft();
    if (body.maxConcurrency === undefined) return concurrencyError(ed);
    body.maxAccounts = concurrencyOfDraft("maxAccounts");
    if (body.maxAccounts === undefined) return accountsError(ed);
    const queue = queueOfDraft();
    if (queue.bad) return queueError(ed, queue.bad);
    Object.assign(body, queue);
    body.priceRate = priceRateOfDraft();
    if (body.priceRate === undefined) return priceRateError(ed);
    if ((body.keyPriceRates = magpieCore.keyPriceRates?.(ed, body)) === null) return;
    body.rateWindows = magpieCore.rateWindowsOfDraft?.();
    if (body.rateWindows === false) return magpieCore.rateWindowsError(ed);
    if (p && priceTypedError(ed)) return;
    if (draft.balanceToken) body.balanceToken = draft.balanceToken;
    else if (draft.clearBalanceToken) body.clearBalanceToken = true;
    if (isNew && custom && !body.name) { name.focus(); return editorError(t("Give it a name"), "warn"); }
    if (isNew && custom && !body.chat && !body.anthropic && !body.responses && !body.gemini && !body.decide) { url.focus(); return editorError(t("A base URL is needed"), "warn"); }
    if (endpoint && !body.chat && !body.responses) { endpoint.focus(); return editorError(t(pr.endpointNeeded || "Your resource's endpoint is needed"), "warn"); }
    if (address) {
      const a = (draft.address || "").trim();
      if (localAddress(a) === null) { address.focus(NO_SCROLL); return editorError(t("Address: {v} isn't an address like http://localhost:11434", { v: a }), "warn"); }
      Object.assign(body, movedURLs(draft));
    }
    editorError("");
    const picked = accountModelsDraft(p);
    if (picked === false) return pickError();
    saving(saveBtn, t(isNew ? "Adding…" : "Saving…"));
    const okMsg = t(isNew ? "{name} added" : "{name} saved", { name: draft.name || draft.id });
    saveAccountModelsDraft(picked).then(() => providerAction("save", body, okMsg), (e) => { doneSaving(saveBtn); editorError(e.message || String(e)); });
  };
  saveBtn.onclick = save;
  bar.append(cancel, saveBtn);
  ed.append(bar);
  setTimeout(() => (isNew ? (custom || another ? name : endpoint || key) : null)?.focus(), 0);
  return ed;
}

// contextsText is a provider's contexts as the editor shows them: the one
// for all its models first, then model=size.
function contextsText(cx) {
  if (!cx) return "";
  const size = (n) => n % 1e6 === 0 ? n / 1e6 + "m" : n % 1e3 === 0 ? n / 1e3 + "k" : String(n);
  const out = cx["*"] ? [size(cx["*"])] : [];
  for (const [id, n] of Object.entries(cx).sort()) if (id !== "*") out.push(id + "=" + size(n));
  return out.join(", ");
}

// contextPicks: the usual windows under the context field, a model's own most too (#120)
function contextPicks(p, cx) {
  cx.classList.add("contexts");
  const size = (n) => contextsText({ "*": n });
  const picks = [128e3, 200e3, 256e3, 400e3, 512e3, 1e6];
  // above the window its vendor says, not the one set here: a model set to
  // its most still offers it
  const big = (p?.models || []).filter((m) => m.max > ("listed" in m ? m.listed || 0 : m.context || 0));
  if (big.length) {
    const tops = [...new Set(big.map((m) => m.max))];
    const value = () => {
      const on = big.filter((m) => draft.chosen?.includes(m.id));
      return contextsText(Object.fromEntries((on.length ? on : big).map((m) => [m.id, m.max])));
    };
    picks.push({
      label: tops.length === 1 ? t("Each model's most · {n}", { n: size(tops[0]).toUpperCase() }) : t("Each model's most"),
      title: big.map((m) => `${m.id}: ${size(m.max).toUpperCase()}`).join("\n"), value, most: true,
    });
  }
  return sizePicks(cx, "contexts", picks, null, limitsSaid);
}

// limitsSaid: Model settings' rows follow Advanced
const limitsSaid = () => { for (const f of Object.values(draft?.onLimits || {})) f(); };

// sizePicks: a field's usual sizes as chips under it (or picks of its own,
// whose value is a function); a chip sets its size for all the models.
// Compact at's (given p), with models to name, opens All models and each
// model instead, so several get one size at once (Yanzhongixuy on X).
function sizePicks(box, key, ns, p, after = () => {}) {
  const row = el("div", "cxpicks"), now = () => parseContexts(box.value).map;
  const picks = ns.map((n) => n.value ? n : { n, label: contextsText({ "*": n }).toUpperCase(), value: () => contextsText({ "*": n }) });
  const light = () => picks.forEach((pk, i) => row.children[i].classList.toggle("on", !!box.value.trim() && (p && Object.values(now() || {}).includes(pk.n) || sameContexts(box.value, pk.value()))));
  const put = (v) => { box.value = draft[key] = v; light(); after(); };
  for (const pk of picks) {
    const b = el("button", "cxpick" + (pk.most ? " most" : ""), pk.label), n = pk.n;
    b.type = "button";
    if (pk.title) b.title = pk.title;
    b.onclick = () => {
      const map = now(), ids = [...new Set([...(p?.models?.length ? servedIds(p) : []), ...Object.keys(map || {})])].filter((id) => id !== "*");
      if (!p || !ids.length || !map) return put(pk.value());
      const set = (on) => {
        const m = now() || {};
        for (const id of ["*", ...ids]) if (on.includes(id)) m[id] = n; else if (m[id] === n) delete m[id];
        put(contextsText(m));
      };
      openProtoMenu(b, [{ v: "*", name: "All models" }, ...ids.map((id) => ({ v: id, name: id, literalName: true }))], ["*", ...ids].filter((id) => map[id] === n), set, t("Compact at {n}", { n: pk.label }), "", "left", true, ids.length > 8 ? "Search models" : "");
    };
    row.append(b);
  }
  box.oninput = () => { draft[key] = box.value; light(); after(); };
  light();
  const wrap = el("div", "cxfield");
  wrap.append(box, row);
  return wrap;
}

// outputField: the editor's Max output, set as the window is (ARNO, #875),
// and under it Images per request (#6849) from maximages.js
function outputField(p, at = el("span")) {
  const ox = input(draft.outputs || "", t("e.g. 32k · or gpt-6=128k, comma separated"));
  ox.classList.add("outputs");
  at.hidden = 1;
  loadAsset("maximages.js").then(() => at.isConnected && at.replaceWith(...magpieCore.maxImagesField(p)), () => {});
  return [...field(t("Max output"), sizePicks(ox, "outputs", [8e3, 16e3, 32e3, 64e3, 128e3], null, limitsSaid), t("The most a reply may hold, told to the agents as their max tokens and sent as max_tokens on Anthropic's API when the agent names none; empty leaves it to the vendor and models.dev")), at];
}

// nativeCompactionField: Codex's own compaction on the provider (#1099),
// where the wire carries it; show says when, for typed URLs
function nativeCompactionField(show) {
  const [ntk, ncb] = tick(t("Codex compacts on this provider"), !!draft.nativeCompaction);
  ntk.classList.add("native-compaction");
  ncb.onchange = () => { draft.nativeCompaction = ncb.checked; };
  const row = field(t("Compaction"), ntk, t("Codex's compaction is asked of this provider as Codex sent it, and the summary it seals goes back to Codex unchanged. Off, magpie writes the summary. A conversation compacted this way continues only on this provider and account: another is refused with an error, never sent without the context."), t("A conversation compacted this way continues only on this provider and account."));
  const refresh = () => { for (const e of row) e.style.display = show() ? "" : "none"; };
  refresh();
  return [row, refresh];
}

// compactField is the editor's Compact at (#876): where Codex and Claude
// Code compact a conversation on its models when their window is longer,
// one for all of them and model=size for one, as the window is set.
function compactField(p) {
  const cp = input(draft.compacts || "", t("e.g. 500k · or deepseek-v4-flash=272k, comma separated"));
  cp.classList.add("compacts");
  const wrap = sizePicks(cp, "compacts", [128e3, 200e3, 272e3, 500e3, 1e6], p);
  return field(t("Compact at"), wrap, t("Where Codex, Claude Code and Grok Build compact a long conversation on these models; empty follows Long conversations, in their settings on the Agents page (else in Settings), and a size at or above a model's window runs it to its whole window"));
}

function compactError(ed, v) {
  shown(ed.querySelector("input.compacts"))?.focus(NO_SCROLL);
  return editorError(t("Compact at: {v} is not a number of tokens like 272k", { v }), "warn");
}

function contextError(ed, v) {
  shown(ed.querySelector("input.contexts"))?.focus(NO_SCROLL);
  return editorError(t("Context window: {v} is not a length like 128k or 1m", { v }), "warn");
}

const pickError = () => editorError(t("Pick at least one model for the account, or choose All models"), "warn");

function proxyError(ed) {
  shown(ed.querySelector(".proxy-url"))?.focus(NO_SCROLL);
  return editorError(t("Proxy: type its address, like http://127.0.0.1:7890"), "warn");
}

function outputError(ed, v) {
  shown(ed.querySelector("input.outputs"))?.focus(NO_SCROLL);
  return editorError(t("Max output: {v} is not a number of tokens like 32k", { v }), "warn");
}

// parseContexts reads "128k, gpt-6=1m" back: sizes by model id, "*" for
// all; error is the first part that isn't a size.
// two context lists with the same map
const sameContexts = (a, b) => JSON.stringify(parseContexts(a).map || {}) === JSON.stringify(parseContexts(b).map || {});
function parseContexts(text) {
  const map = {};
  for (const part of text.split(/[,，\n]/).map((x) => x.trim()).filter(Boolean)) {
    const i = part.lastIndexOf("=");
    const id = i < 0 ? "*" : part.slice(0, i).trim(), v = (i < 0 ? part : part.slice(i + 1)).trim().toLowerCase().replace(/_/g, "");
    const m = /^(\d+(?:\.\d+)?)([km]?)$/.exec(v);
    if (!m || !id) return { error: part };
    const n = Math.round(parseFloat(m[1]) * (m[2] === "m" ? 1e6 : m[2] === "k" ? 1e3 : 1));
    if (n > 0) map[id] = n;
  }
  return { map };
}

// fetchImportIcon: the link's logo, swapped in when it lands; a failure is silent
function fetchImportIcon(p, head, ed) {
  const host = hostOf(p.iconUrl);
  const note = el("div", "hint", t("Fetching {host}’s icon…", { host: host || t("the vendor") }));
  ed.append(note);
  api("import/icon", { url: p.iconUrl }).then((r) => {
    p.icon = r.icon;
    delete p.iconUrl;
    const old = head.firstChild;
    const now = icon(p.icon);
    old ? old.replaceWith(now) : head.prepend(now);
    note.remove();
  }).catch(() => note.remove());
}

// renderImport: what a magpie://import link would add, for the user to
// check. Nothing is saved until they press Add; the key stays hidden unless
// they ask to see it.
function renderImport(im) {
  const ed = el("div", "editor new import");
  ed.onclick = (e) => e.stopPropagation();
  const p = im.provider || {};
  const h = el("div", "ehead");
  h.append(icon(p.icon || "generic"), el("b", "", im.error ? t("Import link") : p.name));
  if (!im.error) h.append(el("span", "note", t("from a link")));
  ed.append(h);
  const bar = el("div", "bar");
  bar.append(el("span", "grow"));
  const cancel = el("button", "text", t(im.error ? "Close" : "Cancel"));
  cancel.onclick = cancelEdit;
  bar.append(cancel);
  if (im.error) {
    ed.append(el("div", "warnbox", t("This link can't be imported: {e}", { e: im.error })), bar);
    return ed;
  }

  const hosts = [...new Set([p.chat, p.responses, p.anthropic, p.gemini].filter(Boolean).map(hostOf))];
  ed.append(el("div", "warnbox", t("Added from a link. Your prompts and this key will go to {hosts}; add it only if you trust the site that sent you here.", { hosts: hosts.join(", ") })));

  const name = input(im.name ?? p.name, t("e.g. My Relay"));
  name.oninput = () => { im.name = name.value; };
  ed.append(...field(t("Name"), name));

  const key = input(im.key ?? p.key ?? "", t(p.key ? "" : "paste an API key"), "password");
  key.oninput = () => { im.key = key.value; };
  key.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") add(); else if (e.key === "Escape") cancelEdit(); };
  const side = el("div", "side");
  const eye = el("button", "text", t("Show"));
  eye.onclick = () => { const on = key.type === "password"; key.type = on ? "text" : "password"; eye.textContent = t(on ? "Hide" : "Show"); };
  side.append(eye);
  if (p.keysUrl && !p.key) { const b = el("button", "link", t("Get a key ↗")); b.onclick = () => api("open", { url: p.keysUrl }); side.append(b); }
  const keyWrap = el("div", "pair");
  keyWrap.append(key, side);
  ed.append(...field(t("API key"), keyWrap, p.key ? t("From the link. Kept in ~/.config/magpie/providers.json, readable by you alone.") : ""));

  ed.append(...field(t("Endpoints"), renderEndpoints(null, p), ""));
  if (p.models?.length) {
    const chips = el("div", "mchips");
    for (const m of p.models) {
      const c = el("span", "mchip on", m);
      if (namedFree(m)) c.append(freeBadge(false));
      chips.append(c);
    }
    ed.append(...field(t("Models"), chips, ""));
  }
  if (p.balanceURL) ed.append(...field(t("Balance URL"), el("code", "imp-bal", [p.balanceMethod, p.balanceURL, p.balancePath].filter(Boolean).join(" ")), ""));
  if (im.replaces) ed.append(edAligned(el("div", "warnbox soft", t("Replaces your {name}, key and all.", { name: im.replaces }))));

  // icon= over the catalog's or preset's, fetched once the dialog is open
  if (p.iconUrl) fetchImportIcon(p, h, ed);

  const addBtn = el("button", "text primary", t(im.replaces ? "Replace" : "Add"));
  const add = () => {
    const n = (im.name ?? p.name).trim();
    if (!n) { name.focus(); return status(t("Give it a name"), "warn"); }
    saving(addBtn, t(im.replaces ? "Replacing…" : "Adding…"));
    providerAction("save", { ...p, name: n, key: (im.key ?? p.key ?? "").trim() }, t("{name} added", { name: n }));
  };
  addBtn.onclick = add;
  bar.append(addBtn);
  ed.append(bar);
  setTimeout(() => (p.key ? addBtn : key).focus(), 0);
  return ed;
}

// Which of the vendor's models the agents get to see: click to toggle, type
// to add one the vendor's list lacks, Fetch models to ask the vendor again.
// The endpoints a provider serves, with a Test that reports against each one.
function renderEndpoints(p, src) {
  const eps = el("div", "eps");
  const slots = {};
  const urls = src || {};
  for (const [proto, label, hint] of PROTOS) {
    if (!urls[proto]) continue;
    const e = el("div", "ep");
    const pl = el("span", "pl", label);
    pl.title = t(hint);
    e.append(pl, el("code", "", urls[proto]), slots[proto] = el("span", "res"));
    eps.append(e);
  }
  if (p) {
    const test = testButton(p, t("Test"), t("Send a tiny request through each endpoint"), async () => {
      for (const s of Object.values(slots)) { s.className = "res wait"; s.textContent = "…"; if (s.nextElementSibling?.classList.contains("copy")) s.nextElementSibling.remove(); }
      try {
        const r = await provTest(p.id, asTyped());
        for (const x of r.results) {
          const s = slots[x.protocol];
          if (!s) continue;
          s.nextElementSibling?.classList.contains("copy") && s.nextElementSibling.remove();
          if (x.unserved) {
            // the vendor serves this key nothing on this API (sub2api's
            // "This group does not allow /v1/messages dispatch"): no fault
            // of the key, whose models go by its other APIs
            s.className = "res";
            s.replaceChildren(el("span", "", t("Not served for this key")));
            s.title = x.error;
            continue;
          }
          s.className = "res " + (x.ok ? "ok" : "bad");
          s.replaceChildren();
          s.append(svg(x.ok ? CHECK : "M4.5 4.5l7 7M11.5 4.5l-7 7", 10, 2));
          const result = x.ok ? ledTook(x.ms) : x.status ? `${x.status} · ${x.error}` : x.error;
          s.append(el("span", "", x.account ? t("Tested {user}: {result}", { user: x.account, result }) : result));
          s.title = x.ok ? t("model {model}", { model: x.model }) : x.error;
          // a failed test's words can be copied whole, to hand to an agent
          // (imwritingbugs on X)
          s.nextElementSibling?.classList.contains("copy") && s.nextElementSibling.remove();
          if (!x.ok) s.after(copyBtn(x.status ? `${x.status} · ${x.error}` : x.error, t("Error")));
        }
      } catch (e) { for (const s of Object.values(slots)) { s.className = "res"; s.textContent = ""; } testErr(e); }
    });
    eps.append(test);
  }
  return eps;
}

// showRest: the button at the foot of a long model list that draws the
// models left out of it (#685: "… 4 more, filter to find them" named none of
// them, so there was nothing to filter by). It goes down with what it opens.
function showRest(n, open) {
  const b = el("button", "text action mchips-rest", t("Show the other {n}", { n }));
  b.dataset.unrolls = "";
  b.onclick = (e) => { e.preventDefault(); open(); };
  return b;
}

// detectAPIs: which APIs answer at the base URL typed, each sent the
// smallest request (01huadalang); "Use these" takes those that answered.
// DETECT_MAX: the most models one detection asks (provider.DetectMax)
const DETECT_MAX = 30;
// addFormModels: the add form's models, typed in (ex) or picked from the
// vendor's list before anything is saved (#578); a chip ticked is in
// draft.extra, which the Save sends as the models.
function addFormModels(ex) {
  const box = el("div", "stack add-models");
  const row = el("div", "detect-row");
  const go = el("button", "text action fetch-models", t("Fetch models"));
  go.title = t("Ask the vendor for its model list with the URL and key typed, to pick from; nothing is saved");
  row.append(ex, go);
  const out = el("div", "models add-models-list");
  out.hidden = true;
  box.append(row, out);
  let listed = [], showAll = false;
  const q = input("", "");
  q.classList.add("add-models-filter");
  q.oninput = () => draw();
  q.onkeydown = (e) => e.stopPropagation();
  const chips = el("div", "mchips");
  const acts = el("div", "detect-acts");
  const sync = () => { ex.value = draft.extra.join(", "); };
  const draw = () => {
    if (!listed.length) return;
    chips.replaceChildren();
    const f = q.value.trim().toLowerCase();
    let shown = 0, hidden = 0;
    const match = listed.filter((m) => !f || m.id.toLowerCase().includes(f) || (m.name || "").toLowerCase().includes(f));
    const tells = modelTells(listed);
    for (const m of match) {
      const on = draft.extra.includes(m.id);
      // past 120 only the picked are drawn, till the rest are asked for
      if (shown >= 120 && !f && !showAll && !on) { hidden++; continue; }
      const c = el("button", "mchip pick" + (on ? " on" : ""));
      c.append(el("span", "", m.name || m.id));
      const tell = tellTag(tells.get(m.id));
      if (tell) c.append(tell);
      if (m.name) c.title = m.id;
      c.dataset.model = m.id;
      c.onclick = (e) => { e.preventDefault(); draft.extra = on ? draft.extra.filter((x) => x !== m.id) : [...draft.extra, m.id]; sync(); draw(); };
      chips.append(c);
      shown++;
    }
    if (hidden) chips.append(showRest(hidden, () => { showAll = true; draw(); }));
    if (f && !match.length) chips.append(el("span", "hint", t("No model here matches “{q}”.", { q: q.value.trim() })));
    acts.replaceChildren();
    const picked = draft.extra.filter((id) => listed.some((m) => m.id === id)).length;
    acts.append(el("span", "hint", t("{n} of {all} picked", { n: picked, all: listed.length })));
    const all = el("button", "text action", t(f ? "Pick those shown" : "Pick all"));
    all.onclick = (e) => { e.preventDefault(); draft.extra = [...draft.extra, ...match.map((m) => m.id).filter((id) => !draft.extra.includes(id))]; sync(); draw(); };
    const none = el("button", "text action", t("Pick none"));
    none.onclick = (e) => { e.preventDefault(); const ids = new Set(listed.map((m) => m.id)); draft.extra = draft.extra.filter((id) => !ids.has(id)); sync(); draw(); };
    acts.append(all, none);
  };
  go.onclick = async (e) => {
    e.preventDefault();
    const body = { ...asTyped(), preset: draft.preset || "", name: draft.name || "" };
    if (!body.chat && !body.responses && !body.anthropic && !body.modelsURL) { status(t("Type the base URL first"), "warn"); return; }
    go.classList.add("busy");
    out.hidden = false;
    out.replaceChildren(el("span", "hint", t("Asking the vendor…")));
    try {
      const r = await api("provider/list", body);
      listed = r?.models || [];
      out.replaceChildren();
      if (!listed.length) { out.append(el("span", "hint", t(r?.retrieval ? emptyModelsHint(r) : "The vendor's list is empty. Type the model ids instead."))); return; }
      q.placeholder = t("filter {n} models…", { n: listed.length });
      // the picks' count and Pick all / none above the chips: they stay put
      if (listed.length > 24) out.append(q);
      out.append(acts, chips);
      draw();
    } catch (err) { out.replaceChildren(el("span", "hint err", err.message)); }
    finally { go.classList.remove("busy"); }
  };
  return { box, draw };
}

function detectAPIs(p, base, use) {
  const box = el("div", "detect");
  const row = el("div", "detect-row");
  const go = el("button", "text action", t("Detect APIs"));
  go.title = t("Send the smallest request to each API (OpenAI chat completions, Responses, Anthropic messages, Gemini generateContent) at this URL, to see which answer");
  const each = el("button", "text action detect-each", t("Each picked model"));
  each.title = t("Ask every model picked below on each API, to see which API serves which model (up to {n}, a few at a time)", { n: DETECT_MAX });
  const model = input(draft.detectModel || "", t("model to try · empty picks one from the vendor's list"));
  model.classList.add("detect-model");
  model.oninput = () => { draft.detectModel = model.value; };
  model.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") go.click(); else if (e.key === "Escape") cancelEdit(); };
  row.append(go, model, each);
  const out = el("div", "eps detect-out");
  out.hidden = true;
  box.append(row, out);
  // the APIs by row: each one's URL and how it answered
  const byAPI = (results) => {
    for (const x of results) {
      const e = el("div", "ep");
      e.dataset.api = x.protocol;
      const [, label, hint] = PROTOS.find(([k]) => k === x.protocol) || [x.protocol, x.protocol, ""];
      const pl = el("span", "pl", label);
      pl.title = t(hint);
      const res = el("span", "res " + (x.ok ? "ok" : "bad"));
      res.append(svg(x.ok ? CHECK : CROSS, 10, 2));
      const why = x.status ? `${x.status} · ${x.error}` : t(x.error || "");
      res.append(el("span", "", x.ok ? ledTook(x.ms) : why));
      res.title = (x.model ? t("model {model}", { model: x.model }) : "") + (x.ok ? "" : "\n" + why);
      e.append(pl, el("code", "", x.base || "—"), res);
      if (!x.ok) e.append(copyBtn(why, t("Error")));
      out.append(e);
    }
  };
  // what is missing, or what went wrong, said here under the buttons
  // rather than in the toast at the top (#1545)
  const say = (msg, kind) => { out.hidden = false; out.replaceChildren(el("span", "hint detect-say " + kind, msg)); };
  // the models the form has picked, saved or not: a new provider's typed
  // or ticked in its Models field (draft.extra), a saved one's chips with
  // the ids still in its add box
  const picked = () => p ? chosenIds() : (draft.extra || []).filter((id, i, all) => id && all.indexOf(id) === i);
  // no key typed, none saved and none copied: a refusal is likely the key
  const keyless = () => {
    if ((draft.key || "").trim() || p?.key?.set) return false;
    const of = !p && draft.copyOf && providers.providers.find((x) => x.id === draft.copyOf);
    return !of?.key?.set;
  };
  const noneAnswered = () => el("span", "hint", keyless() ? t("None answered, and no API key is typed: paste the key under API key and detect again")
    : t("None answered: check the URL and the key, or type a model the vendor serves"));
  const ask = async (btn, extra) => {
    const typedBase = (base() || "").trim();
    if (!typedBase && !(draft.chat || draft.responses || draft.anthropic || draft.gemini || "").trim()) { say(t("Type the base URL first"), "warn"); return null; }
    btn.classList.add("busy");
    out.hidden = false;
    out.replaceChildren(el("span", "hint", t("Asking each API…")));
    try {
      // the URL typed is asked as each API takes it, not as the field
      // holding it would send it; URLs given under More endpoints as they are.
      // The form as it stands is asked and nothing is saved: a saved
      // provider's key (or the copied one's) stands for a key not typed.
      const body = { ...asTyped(), id: p?.id, base: typedBase, ...extra };
      if (!p && draft.copyOf) Object.assign(body, { new: true, copyOf: draft.copyOf });
      for (const k of ["chat", "responses", "anthropic", "gemini"]) if (body[k] === typedBase) body[k] = "";
      const r = await api("provider/detect", body);
      out.replaceChildren();
      return r;
    } catch (e) { say(e.message, "err"); return null; }
    finally { btn.classList.remove("busy"); }
  };
  go.onclick = async () => {
    const m = model.value.trim();
    // no model typed: one of those the form has picked, else the vendor's
    const r = await ask(go, m ? { model: m } : { model: "", picked: picked().slice(0, DETECT_MAX) });
    if (!r) return;
    byAPI(r.results);
    const ok = r.results.filter((x) => x.ok);
    const acts = el("div", "detect-acts");
    if (!ok.length) acts.append(noneAnswered());
    else {
      const take = el("button", "text action", t("Use these"));
      take.title = t("Set the URLs of the APIs that answered; one not found there is cleared");
      take.onclick = () => { use(r.results); take.disabled = true; take.textContent = t("Taken · save to keep"); };
      acts.append(take);
      // one model the provider serves, answering on some APIs only:
      // it can be asked on one of them alone
      const pm = p && m && p.models.find((x) => x.id === m);
      if (pm && ok.length < r.results.filter((x) => x.base).length) {
        for (const x of ok) {
          const label = apiLabel(x.protocol);
          const b = el("button", "text action", t("Ask {model} on {api} only", { model: m, api: label }));
          b.title = t("Staged in Model settings and made with the Save; Auto there gives it back");
          b.onclick = () => {
            stageAPI(pm, x.protocol);
            if (!draft[x.protocol]) use(r.results);
            for (const o of acts.querySelectorAll(".pick-api")) o.classList.toggle("on", o === b);
            draft.onModelPrefs?.();
            status(t("{model} is asked on {api} once saved", { model: m, api: label }), "ok");
          };
          b.classList.add("pick-api");
          acts.append(b);
        }
      }
    }
    out.append(acts);
  };
  // a model's API staged in Model settings: the one it has saved stages nothing
  const stageAPI = (pm, proto) => {
    const prefs = draft.modelPrefs = draft.modelPrefs || {};
    const id = pm.id;
    prefs[id] = prefs[id] || {};
    if ((pm.api || "") === proto) delete prefs[id].api; else prefs[id].api = proto;
    if (!Object.keys(prefs[id]).length) delete prefs[id];
  };
  each.onclick = async () => {
    if (draft.api === "decide") { say(t("A decision API is asked with one model: type it and press Detect APIs"), "warn"); return; }
    const ids = picked();
    if (!ids.length) { say(t("Pick models first, or type one and press Detect APIs"), "warn"); return; }
    const r = await ask(each, { detectModels: ids });
    if (!r) return;
    byAPI(r.results);
    // the APIs asked: those with a URL
    const asked = r.results.filter((x) => x.base).map((x) => x.protocol);
    const grid = el("div", "detect-grid");
    grid.style.gridTemplateColumns = `minmax(0, 1.3fr) repeat(${asked.length}, minmax(0, 1fr))`;
    grid.append(el("span", "dg-head", t("Model")), ...asked.map((a) => el("span", "dg-head", apiLabel(a))));
    // a model that answered on one API alone, of two or more asked, is
    // given that one by the Use these
    const only = {};
    for (const md of r.models) {
      const name = el("code", "dg-model", md.model);
      name.title = md.model;
      grid.append(name);
      const okOn = [];
      for (const a of asked) {
        const x = md.results.find((y) => y.protocol === a) || {};
        const cell = el("span", "dg-cell " + (x.ok ? "ok" : "bad"));
        cell.dataset.model = md.model;
        cell.dataset.api = a;
        cell.append(svg(x.ok ? CHECK : CROSS, 10, 2));
        const why = x.status ? `${x.status} · ${x.error || ""}` : t(x.error || "");
        cell.append(el("span", "", x.ok ? ledTook(x.ms) : why));
        cell.title = `${md.model} · ${apiLabel(a)}\n` + (x.ok ? t("Answered in {took}", { took: ledTook(x.ms) }) : why);
        if (x.ok) okOn.push(a);
        grid.append(cell);
      }
      if (okOn.length === 1 && asked.length > 1) only[md.model] = okOn[0];
    }
    out.append(grid);
    if (ids.length > r.models.length) out.append(el("span", "hint", t("Only the first {n} of {all} models were asked", { n: r.models.length, all: ids.length })));
    const acts = el("div", "detect-acts");
    if (!r.results.some((x) => x.ok)) acts.append(noneAnswered());
    else {
      const take = el("button", "text action", t("Use these"));
      // only a saved provider's models are given an API; a new one's, in
      // Model settings once it is saved
      const give = p ? Object.entries(only).map(([id, a]) => [p.models.find((x) => x.id === id), a]).filter(([pm]) => pm) : [];
      take.title = give.length ? t("Set the URLs of the APIs that answered, and give each model that answered on one API only that API (staged in Model settings, made with the Save)")
        : t("Set the URLs of the APIs that answered; one not found there is cleared");
      take.onclick = () => {
        for (const [pm, a] of give) stageAPI(pm, a);
        use(r.results);
        take.disabled = true;
        take.textContent = t("Taken · save to keep");
        if (give.length) status(t("{n} models are asked on the one API that answered them once saved", { n: give.length }), "ok");
      };
      acts.append(take);
      if (give.length) acts.append(el("span", "hint", give.map(([pm, a]) => t("{model}: {api} only", { model: pm.id, api: apiLabel(a) })).join(" · ")));
    }
    out.append(acts);
  };
  return box;
}

function modelTestWhy(p) {
  if (p.modelTest === "decide") return t("A classifier's models aren't sent test requests: Test under Endpoints asks Jev's endpoint for them.");
  if (p.modelTest === "own-api") return t("{name} is reached through its own API, which magpie translates each agent request for, so a test request can't be sent to it on its own. Ask the model from an agent to try it.", { name: p.name });
  return "";
}

const modelTests = {};

const testsOn = {};
async function provTest(id, body) {
  const run = Math.random().toString(36).slice(2), ac = new AbortController(), on = testsOn[id] ||= new Map();
  on.set(run, ac);
  testBtns(id);
  try {
    const r = await api("provider/test", { ...body, id, run }, null, ac.signal);
    if (editing === id && r?.results?.some((x) => x.v1)) draft?.onV1?.(r.results);
    return r;
  }
  catch (e) { e.stopped = ac.signal.aborted; throw e; }
  finally { on.delete(run); testBtns(id); }
}
const testErr = (e) => e.stopped ? status(t("Test stopped")) : statusErr(e);
function testBtns(id) {
  const on = testsOn[id]?.size;
  for (const b of document.querySelectorAll("[data-tests]")) if (b.dataset.tests === id) b.textContent = on ? t("Stop") : b.dataset.label, b.title = on ? "" : b.dataset.tip;
}
function testButton(p, label, tip, run) {
  const b = el("button", "text action", label), on = () => testsOn[p.id];
  Object.assign(b.dataset, { tests: p.id, label, tip });
  b.title = tip;
  b.onclick = () => on()?.size ? on().forEach((ac, run) => { ac.abort(); api("provider/teststop", { run }).catch(() => {}); }) : run();
  if (on()?.size) queueMicrotask(() => testBtns(p.id));
  return b;
}

// typedIds: the model ids typed in an add box or a Models field: split at
// commas and line breaks only, since an id can hold a space ("Opus 5.5",
// #1976)
const typedIds = (v) => (v || "").split(/[,\n]/).map((id) => id.trim()).filter(Boolean);

// chosenIds: the models picked, with the ids still in the add box, which
// a Save takes as if Enter had been pressed on them
function chosenIds() {
  const typed = typedIds(draft.typed);
  // ids typed join what the list serves, drawn dashed (none while some
  // are picked), as a click on a chip it doesn't serve does
  return [...typed[0] && draft.dashed || [], ...draft.chosen, ...typed].filter((id, i, all) => all.indexOf(id) === i);
}

// noneChosen: Select none kept, nothing picked or served (#1818)
const noneChosen = () => !!draft.none && !chosenIds().length;
// Picked only, none picked: Save is refused (yuancjun)
const pickingNone = () => !!draft.picking && !chosenIds().length;
// bestChosen: Best in family kept, with nothing picked
const bestChosen = () => !!draft.best && !draft.none && !chosenIds().length;

// servedIds: the picks; none after Select none; else the vendor's list's
const servedIds = (p) => draft.chosen[0] ? draft.chosen : draft.none || draft.picking ? [] : p.models.filter((m) => draft.best ? m.best : m.on).map((m) => m.id);

// modelsOpen: models let out to full height (#833). MCHIPS_MAX: .mchips' max-height
let modelsOpen = false;
// whether a provider's chips were last tall enough to fold, by its id
const foldNeeded = {};
// unpickedShown: the editor showing unpicked models under Picked only (yyddbds)
let unpickedShown = null;
// picksLeft: picks set aside, given back when Picked only is clicked again (yyddbds)
let picksLeft = null;
const MCHIPS_MAX = 240;
function emptyModelsHint(p) {
  if (p.retrieval) return "Only embedding and rerank models are listed. They need no pick: ask them on /v1/embeddings and /v1/rerank.";
  return "The vendor's list is empty. Fetch models again, or type a model id.";
}
// queuedSaid: a model test's result its vendor queued, which is no answer:
// routing gives way to the next member at once, and the last one's wait
// can end in the queue's 503 (@sufeng1894 on X)
const queuedSaid = (x) => t("Queued at its vendor, not answered: {queue}", { queue: x.queued });
function renderModels(p) {
  // a chip's dot: how its model answered, when it has been asked
  const tested = (c, id) => {
    const got = modelTests[p.id];
    if (!got || !(id in got)) return;
    const x = got[id];
    // queued: neither green nor a failure (queuedSaid)
    c.append(el("span", "tdot " + (!x ? "wait" : x.queued ? "queued" : x.ok ? "ok" : "bad")));
    // the API it was asked on said, where the answer says (01huadalang:
    // 右键选择测试只能测试出是不是通的，不能说什么协议是通的)
    const via = x?.protocol ? apiLabel(x.protocol) : "";
    c.title = !x ? t("Testing…") : x.queued ? queuedSaid(x) : x.ok ? (via ? t("Answered via {api} in {took}", { api: via, took: ledTook(x.ms) }) : t("Answered in {took}", { took: ledTook(x.ms) })) : (via ? via + " · " : "") + (x.status ? x.status + " · " : "") + x.error;
  };
  // a chip's right-click tests that model alone (yonghe); off, saying why, where it can't be (ARNO)
  const noTest = modelTestWhy(p);
  // the API a model is asked on (01huadalang), staged as Model settings stages it
  const apis = modelAPIs(p);
  const apiNow = (id) => draft.modelPrefs?.[id]?.api ?? p.models.find((m) => m.id === id)?.api ?? "";
  // a model on none of the provider's APIs isn't offered and is dimmed (#2094)
  // dashed: what the vendor's list serves (Best in family: m.best)
  const dashed = () => p.models.filter((m) => !noAPI(m) && (!draft.best || m.best)).slice(0, 24).map((m) => m.id);
  const noAPI = (m) => {
    const set = draft.modelPrefs?.[m.id]?.api;
    if (set === "decide") return false;
    if (set === undefined || !p.speaks?.length) return !!m.noAPI;
    const on = set ? [set] : (m.auto || []);
    return on.length > 0 && !on.some((a) => p.speaks.includes(a));
  };
  const pickAPI = (c, id) => {
    const m = p.models.find((x) => x.id === id) || { id };
    const auto = (m.auto || []).map(apiLabel).join(" · ");
    const opts = [{ v: "", name: "Auto", note: auto ? t("As its vendor's list says: {apis}", { apis: auto }) : "Each API the provider has, as it answers" },
      ...apis.map(([k, l, hint]) => ({ v: k, name: l, note: hint }))];
    openProtoMenu(c, opts, apiNow(id), (v) => {
      if (v === apiNow(id)) return;
      const prefs = draft.modelPrefs = draft.modelPrefs || {};
      prefs[id] = prefs[id] || {};
      if (v === (m.api || "")) delete prefs[id].api; else prefs[id].api = v;
      if (!Object.keys(prefs[id]).length) delete prefs[id];
      draw();
      status(v ? t("{model} is asked on {api} once saved", { model: id, api: apiLabel(v) }) : t("{model} is asked as its vendor's list says once saved", { model: id }), "ok");
    }, "API this model is asked on", "model-api-menu");
  };
  // staged as Model settings' tick stages it (archsiono on X)
  const setImages = (id, m, v) => {
    const P = draft.modelPrefs = draft.modelPrefs || {}, x = P[id] = P[id] || {};
    delete x.ownImages;
    if (v === !!m.images) delete x.images; else x.images = v;
    if (!Object.keys(x).length) delete P[id];
    draw();
    draft.onModelPrefs?.();
    status(t(v ? "{model} accepts images once saved" : "{model} doesn't accept images once saved", { model: id }), "ok");
  };
  const menu = (c, id) => {
    // a decision model is asked a System One question where the server
    // says its API takes one (decideTest)
    const noTest = decidesModel(p, id) ? (p.decideTest ? "" : modelTestWhy({ modelTest: "decide" })) : modelTestWhy(p);
    if (!noTest) c.title = (c.title ? c.title + "\n" : "") + t("Right-click to test just this model");
    c.oncontextmenu = (e) => {
      e.preventDefault();
      const again = agentMenu?.anchor === c || protoMenu?.anchor === c;
      closeAgentMenu();
      closeProtoMenu();
      if (again) return;
      const acts = [noTest ? { name: "Test this model", icon: PLAY_ICON, off: true, why: noTest, run() {} }
        : { name: "Test this model", icon: PLAY_ICON, run: () => testOne(id) }];
      if (!noTest && !decidesModel(p, id)) {
        if (Object.hasOwn(p.testsAs || {}, "codex")) {
          acts.push({ name: "Test as Codex", icon: PLAY_ICON, tip: t("Asked as {agent} asks, for a relay that serves only {agent}", { agent: "Codex" }), run: () => testOne(id, "codex") });
        }
        if (p.testPicks) acts.push({ name: "Test on account…", icon: PLAY_ICON, tip: t("Pick the account or key the test is sent to"), run: () => openProtoMenu(c, p.testPicks.map((k) => ({ v: k.id, name: k.name, literalName: true })), null, (v) => testOne(id, "", v), "Account to test", "model-account-menu") });
      }
      // its id as agents and the gateway name it, to paste where a model is
      // typed (ARNO, Discord: 右击菜单除了测试模型外，还能添加拷贝模型id的功能)
      acts.push({ name: "Copy model ID", icon: COPY_ICON, tip: id, run: () => copy(id, id, null, t("Model ID {model} copied", { model: id })) });
      if (apis.length && (!decidesModel(p, id) || apiNow(id) === "decide")) {
        const now = apiNow(id);
        acts.push({ name: now ? t("Asked on {api}…", { api: apiLabel(now) }) : t("Asked on: Auto…"), icon: "M2.5 5h11M2.5 11h11M10.5 2.5 13.5 5l-3 2.5M5.5 8.5 2.5 11l3 2.5", tip: t("Pick the API this model is asked on"), run: () => pickAPI(c, id) });
      }
      if (!decidesModel(p, id)) {
        const m = p.models.find((x) => x.id === id) || {}, x = draft.modelPrefs?.[id];
        const on = x?.ownImages ? !!m.ownImages : x?.images ?? !!m.images;
        acts.push({ name: on ? "Turn off image input" : "Turn on image input", icon: "M2.5 3.5h11v9h-11zM2.5 10.5l3-3 2.5 2.5 2-2 3 3", tip: t("Whether agents are told {id} can see images", { id }), run: () => setImages(id, m, !on) });
      }
      if (p.marksKinds && !decidesModel(p, id)) acts.push(kindAct(c, p, id, draw));
      openRowMenu(c, acts, { x: e.clientX, y: e.clientY });
    };
    // the API it is asked on, when one is picked (or staged)
    const now = apis.length && (!decidesModel(p, id) || apiNow(id) === "decide") ? apiNow(id) : "";
    if (now) {
      const tag = el("span", "badge mapi-tag", apiLabel(now));
      tag.title = t("Asked on {api} alone; right-click to change", { api: apiLabel(now) });
      c.append(tag);
    }
    if (p.marksKinds && !decidesModel(p, id)) kindTag(c, modelKindNow(p, id));
  };
  const box = el("div", "models");
  const chips = el("div", "mchips");
  const names = el("div", "mnames");
  names.dataset.provider = p.id;
  const q = p.models.length > 24 ? input("", t("filter {n} models…", { n: p.models.length })) : null;
  let showAll = false;
  // the chips are held to a few lines, scrolled within, and let out to
  // their full height and folded back (#833), while taller than those lines;
  // kept open from one editor to the next till folded
  const fold = el("button", "agent-more mchips-fold");
  fold.dataset.unrolls = ""; // it goes down with the models it lets out
  const foldLabel = el("span", "", "");
  const foldChev = el("span", "chev");
  foldChev.append(svg(CHEV, 10, 1.8));
  fold.append(foldLabel, foldChev);
  fold.onclick = (e) => { e.preventDefault(); modelsOpen = !modelsOpen; drawFold(); };
  const drawFold = () => {
    chips.classList.toggle("open", modelsOpen);
    fold.setAttribute("aria-expanded", modelsOpen);
    foldLabel.textContent = t(modelsOpen ? "Collapse the list" : "Expand the list");
    fold.title = t(modelsOpen ? "Hold the models to a few lines again" : "Show every model at once, not in a small box to scroll");
    // held at MCHIPS_LINES (app.css .mchips); folds when taller
    const measure = () => {
      if (!chips.isConnected) return;
      const most = Math.min(MCHIPS_MAX, innerHeight * 0.4);
      fold.hidden = !(foldNeeded[p.id] = chips.scrollHeight > (modelsOpen ? most : chips.clientHeight) + 1);
    };
    // measured once on the page, till then as last (indexyz)
    fold.hidden = !foldNeeded[p.id];
    if (chips.isConnected) measure();
    else queueMicrotask(() => chips.isConnected ? measure() : requestAnimationFrame(measure));
  };
  const draw = () => {
    if (agentMenu && chips.contains(agentMenu.anchor)) closeAgentMenu();
    if (draft.chosen[0]) draft.picking = false;
    chips.replaceChildren();
    const f = (q?.value || "").trim().toLowerCase();
    let shown = 0, hidden = 0, unpicked = 0;
    // Picked only, unfiltered: the picks alone (unpickedShown)
    const picksOnly = draft.chosen[0] && !f && unpickedShown !== p.id && !decideOnly(p);
    // none picked: what the vendor's list serves is drawn as served (#614,
    // #1818), none after Select none
    const served = draft.chosen[0] || draft.picking || decideOnly(p) || draft.none ? new Set() : new Set(dashed());
    // an id added by hand joins them too (chosenIds)
    draft.dashed = [...served];
    // models that would read alike say what tells them apart (modelTells)
    const tells = modelTells(p.models);
    // a filter is a search: what it doesn't match is left out
    for (const m of p.models) {
      const on = draft.chosen.includes(m.id);
      if (f && !m.id.toLowerCase().includes(f) && !(m.name || "").toLowerCase().includes(f) && !(m.default || "").toLowerCase().includes(f)) continue;
      // past the first 80 only the picked are drawn, till the rest are asked for (#685)
      if (picksOnly && !on) { unpicked++; continue; }
      if (shown >= 80 && !f && !showAll && !on) { hidden++; continue; }
      const off = m.disabled;
      const c = el("button", "mchip pick" + (on ? " on" : served.has(m.id) ? " auto" : "") + (noAPI(m) || off ? " noapi" : ""));
      c.append(el("span", "", m.name && m.name !== m.id ? m.name : m.id));
      if (off) c.append(el("span", "badge", t("disabled")));
      const tell = tellTag(tells.get(m.id));
      if (tell) c.append(tell);
      // which keys list it, when not all do (keysTag, in keyrates.js)
      if (m.keys) loadAsset("keyrates.js").then(() => c.append(magpieCore.keysTag(p, m)), () => {});
      // one the plan serves at no cost to it (WorkBuddy's x0.00 credits)
      // or one its vendor names free (#185), or lists at $0
      const free = m.free || m.zero || namedFree(m.id, m.name);
      if (free) c.append(el("span", "badge free", t("free")));
      const rate = rateTag(m.rate, m.rateWas);
      if (rate) c.append(rate);
      const load = loadTag(m.load);
      if (load) c.append(load);
      const ctx = contextTag(m.context, m.name);
      if (ctx) c.append(ctx);
      if (m.default) c.title = `${m.id} · ${m.default}`;
      else if (m.name && m.name !== m.id) c.title = m.id;
      if (free) c.title = (c.title || m.id) + " · " + freeWhy(m.free, m.zero);
      if (noAPI(m)) c.title = (c.title || m.id) + "\n" + t("{p} has no URL for the API its list serves it on ({apis}), so agents aren't offered it. Add that URL, or set the API it is asked on in Model settings.", { p: p.name, apis: (apiNow(m.id) ? [apiNow(m.id)] : m.auto || []).map(apiLabel).join(" · ") });
      if (off) c.title = (c.title || m.id) + "\n" + t("Disabled in Settings › Models ({pattern}): refused on every route", { pattern: off });
      if (served.has(m.id)) c.title = (c.title || m.id) + "\n" + t(draft.unlisted ? "Routing groups use it: none are picked, so the vendor's list is used" : "Agents see it: none are picked, so the vendor's list is used") + "\n" + t("Click to pick just this model");
      else if (on && draft.unlisted && !decideOnly(p)) c.title = (c.title || m.id) + "\n" + t("Picked: the routing groups it is in use it. Agents don't see it.");
      // an agent's own list can leave a pick out (Kylin_Cloud on X)
      const by = !draft.unlisted && (on || served.has(m.id)) ? hiders(m.id) : [];
      if (by.length) c.title = (c.title || m.id) + "\n" + t("Left out of {agents}'s model list, on the Agents page", { agents: by.join(", ") });
      const kb = !draft.unlisted && (on || served.has(m.id)) ? p.keptBy?.[m.id] || [] : [];
      if (kb.length) c.title = (c.title || m.id) + "\n" + t("Kept out of agents' lists by {groups}, a routing group listed alone", { groups: kb.join(", ") });
      tested(c, m.id);
      menu(c, m.id);
      // a click picks it (#681); the last unpicked leaves none (#1831).
      // With none picked, a served (dashed) one is picked alone (#681), and
      // one the list doesn't serve joins those it does: a relay's 25th
      // model clicked left the 24 served out (onkashiko on X), where the
      // TUI's toggle adds it to them
      c.onclick = () => {
        draft.chosen = on ? draft.chosen.filter((x) => x !== m.id) : [...served.has(m.id) ? [] : served, ...draft.chosen, m.id];
        draft.none = true;
        unpickedShown = p.id;
        draw();
      };
      chips.append(c);
      shown++;
    }
    for (const id of draft.chosen) {
      if (p.models.some((m) => m.id === id) || (f && !id.toLowerCase().includes(f))) continue;
      const c = el("button", "mchip on own");
      c.append(el("span", "", id));
      c.title = t("Added by hand");
      tested(c, id);
      menu(c, id);
      c.onclick = () => { draft.chosen = draft.chosen.filter((x) => x !== id); draft.none = true; draw(); };
      chips.append(c);
    }
    if (hidden || unpicked) chips.append(showRest(hidden || unpicked, () => { if (unpicked) unpickedShown = p.id; else showAll = true; draw(); }));
    if (!p.models.length && !draft.chosen[0]) chips.append(el("span", "hint", t(emptyModelsHint(p))));
    // the list is of models agents chat with: image, embedding and speech
    // models are left out of it, and an image model is set in Settings
    else if (f && !chips.children.length) chips.append(el("span", "hint", t("No model here matches “{q}”. Image, embedding and speech models aren't listed, as agents can't chat with them: pick an image model in Settings › Models › Images.", { q: q.value.trim() })));
    drawNames();
    drawFold();
    drawWorkOn();
    drawServes();
    why.textContent = decideOnly(p) ? t("Agents never see them: a routing group picks one as its classifier.")
      : !draft.chosen[0] && draft.picking ? t("Pick a model first.")
      : !draft.chosen[0] && draft.none ? t("None selected: no agent or routing group uses its models. Its balance and usage still show. Click a model to pick it.")
      : bestChosen() && !draft.unlisted ? t("Best in family: agents see the newest model of each family it lists (dashed), up to {n}. A newer one it lists later takes the old one's place.", { n: 24 })
      : draft.unlisted ? t(draft.chosen[0] ? "Agents don't see them: only the routing groups they are in use them." : "Vendor's list: agents don't see it, the routing groups its models are in use up to {n} of it (dashed). Click a dashed one to pick just it.", { n: 24 })
      : t(draft.chosen[0] ? "Agents see the models picked." : "Vendor's list: agents see up to {n} of its models (dashed), and those it lists later. Click a dashed one to pick just it.", { n: 24 });
    drawLost();
    drawHiders();
  };
  // agents whose own list (the Agents page) leaves a model out
  const hiders = (id) => (p.agents || []).filter((a) => a.hides?.includes(id)).map((a) => a.name);
  const drawHiders = () => {
    hid.replaceChildren();
    const ids = draft.unlisted || decideOnly(p) ? [] : servedIds(p);
    const lines = (p.agents || []).map((a) => [a.name, ids.filter((id) => a.hides?.includes(id))]).filter(([, l]) => l.length);
    // a group listed alone keeps its models out of every agent's list,
    // this switch off or on (hayden4608 on Discord)
    const kept = [...new Set(ids.flatMap((id) => p.keptBy?.[id] || []))].map((g) => [g, ids.filter((id) => p.keptBy?.[id]?.includes(g))]);
    hid.hidden = !lines.length && !kept.length;
    const few = (l) => l.slice(0, 6).join(", ") + (l.length > 6 ? " …" : "");
    for (const [agent, l] of lines.slice(0, 4)) hid.append(el("div", "", t("{agent}'s model list leaves out {models}: shown again from there, on the Agents page.", { agent, models: few(l) })));
    for (const [group, l] of kept.slice(0, 4)) hid.append(el("div", "", t("The routing group {group} is listed alone, so agents don't see {models}: change its Model lists on the Routing page.", { group, models: few(l) })));
  };
  // its models in no routing group while it is kept for groups: said
  const drawLost = () => {
    lost.replaceChildren();
    const ids = servedIds(p);
    const none = decideOnly(p) || !draft.unlisted ? [] : ids.filter((id) => !p.groups?.[id]?.length && !decidesModel(p, id));
    lost.hidden = !none.length;
    if (!none.length) return;
    lost.append(t("In no routing group, so no agent can use them now: {models}.", { models: none.slice(0, 8).join(", ") + (none.length > 8 ? " …" : "") }));
    if (!p.unlisted) { lost.append(" " + t("Once saved, make a group of them in Routing groups.")); return; }
    for (const id of none.slice(0, 4)) {
      const b = el("button", "text action", t("Make a routing group of {model}", { model: id }));
      b.dataset.feature = "routing groups";
      b.onclick = (ev) => { if (mode !== "window") api("window/main?view=groups&newgroup=" + encodeURIComponent(p.id + "/" + id), {}); else magpieCore.newGroupWith?.(p.id + "/" + id, "", ev); };
      lost.append(b);
    }
  };
  // Model settings: staged in draft.modelPrefs, made with the Save (ARNO)
  const drawNames = () => {
    // redrawn at its scroll and height, or WebKit moves the editor
    const top = names.scrollTop, tall = names.offsetHeight;
    names.replaceChildren();
    names.hidden = naming !== p.id;
    if (names.hidden) return;
    names.style.minHeight = tall + "px";
    const head = el("div", "mnhead"); // its title, search and Fold (#868)
    const fold = el("button", "text action", t("Fold"));
    fold.title = t("Fold Model settings");
    fold.onclick = (e) => {
      e.stopPropagation();
      naming = null;
      rename.classList.remove("on");
      drawNames();
      rename.focus(NO_SCROLL);
    };
    head.append(el("b", "", t("Model settings")), fold);
    names.append(head);
    const ids = servedIds(p);
    if (!ids.length) { names.append(el("span", "hint", t("Pick a model first."))); return; }
    const prefs = draft.modelPrefs = draft.modelPrefs || {};
    draft.onModelPrefs = drawNames;
    const sfx = el("div", "msuffix suffix-said");
    const sfxSaid = el("span", "hint");
    const first = p.models.find((x) => x.id === ids[0]) || { id: ids[0], name: ids[0] };
    const sayLabel = (mode) => {
      const name = prefs[first.id]?.name ?? (first.default ? first.name : "");
      const base = name || first.default || first.name || first.id;
      // named by the provider serving it there (lcc580 on X)
      const up = draft.upstreamProviders && first.by && !(name && (mode || suffixMode()) === "own");
      let label = up ? (name || first.plain || base) + " · " + (p.name || p.id) + " › " + first.by : suffixed(base, p.name || p.id, !!name, mode);
      // a remote magpie's model: its name there (ARNO)
      if (!up && !name && first.plain && label === base) label = first.plain;
      sfxSaid.textContent = t("Agents’ lists show “{label}”", { label });
    };
    sayLabel();
    draft.onUpstreamProviders = () => sayLabel();
    sfx.dataset.mode = suffixMode();
    sfx.drawnAgain = sayLabel;
    const where = el("button", "text action", t("Change in Settings"));
    where.type = "button";
    where.hidden = gatewayMode; // Settings has no such row then
    where.onclick = (e) => openSettingsAt(e, "general", $("#plainNamesSegs").closest(".row"));
    sfx.append(sfxSaid, el("span", "where", t("“Provider in model names” is one setting for every provider")), where);
    sfx.append(noNamesLine("span", "said"));
    names.append(sfx);
    const apis = modelAPIs(p);
    for (const id of ids) {
      const m = p.models.find((x) => x.id === id) || { id, name: id };
      const own = m.default || m.name || m.id;
      const pref = () => prefs[id] = prefs[id] || {};
      const savedName = m.default ? m.name : "";
      const levels = m.efforts || [];
      const savedKept = m.kept?.length || m.given ? m.kept || [] : levels;
      const nameNow = () => prefs[id]?.name ?? savedName;
      // none of its levels kept: no reasoning field (yuexian7)
      const noneNow = () => prefs[id]?.reasonless ?? !!m.reasonless;
      const keptNow = () => noneNow() ? [] : prefs[id]?.efforts ? (prefs[id].efforts.length || m.given ? prefs[id].efforts : levels) : savedKept;
      const imagesNow = () => prefs[id]?.ownImages ? !!m.ownImages : prefs[id]?.images ?? !!m.images;
      const row = el("div", "mname");
      const name = input(nameNow(), own);
      name.title = t("The name agents and magpie show for {id}; empty for its own", { id: m.id });
      name.onchange = () => {
        const v = name.value.trim();
        if (v === savedName) delete pref().name; else pref().name = v;
        drawReset();
      };
      name.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") name.blur(); else if (e.key === "Escape") { name.value = nameNow(); name.blur(); } };
      const who = el("div", "mwho");
      // its own id, even when listed as another (axelburks)
      who.append(name, el("code", "", m.vendor || m.id));
      row.append(who);
      // the model it is the same as, for the groups magpie finds (#583)
      const sameNow = () => prefs[id]?.same ?? m.same ?? "";
      const sameBox = el("label", "msame");
      const same = input(sameNow(), m.merge || m.id);
      same.title = t("The model other providers serve that {id} is the same as: the routing groups magpie finds put them together, and what no list gives for {id} is that model's: its window, reply limit, reasoning levels, images and list price. Empty: by its own id", { id: m.id });
      same.spellcheck = false;
      same.onchange = () => {
        const v = same.value.trim();
        if (v === (m.same || "")) delete pref().same; else pref().same = v;
        drawReset();
      };
      same.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") same.blur(); else if (e.key === "Escape") { same.value = sameNow(); same.blur(); } };
      sameBox.append(el("span", "", t("Same as")), same);
      row.append(sameBox);
      magpieCore.modelSamePick ? magpieCore.modelSamePick(sameBox, same) : loadAsset("modellimits.js").then(() => magpieCore.modelSamePick(sameBox, same), () => {});
      // the id it is listed by here, asked for by its own (zeewell on X)
      const savedID = m.vendor ? m.id : "";
      const idNow = () => prefs[id]?.id ?? savedID;
      let idInput = null;
      if (m.ids) {
        const idBox = el("label", "msame mlocal");
        idInput = input(idNow(), m.vendor || m.id);
        idInput.title = t("The id magpie lists {id} by at this provider: agents, routing groups, the groups magpie finds, gateway keys and Usage all use it, and the provider is still asked for {own}. Empty: its own id", { id: m.id, own: m.vendor || m.id });
        idInput.spellcheck = false;
        idInput.onchange = () => {
          const v = idInput.value.trim();
          if (v === savedID) delete pref().id; else pref().id = v;
          drawReset();
        };
        idInput.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") idInput.blur(); else if (e.key === "Escape") { idInput.value = idNow(); idInput.blur(); } };
        idBox.append(el("span", "", t("Listed as")), idInput);
        row.append(idBox);
      }
      // its window and reply limit (sayagoodbyeplz on Discord), in modellimits.js
      const limits = [];
      const limitsAgain = () => { for (const x of limits) x.again(); drawReset(); };
      if (!decideOnly(p)) {
        const at = el("span", "mlimits");
        row.append(at);
        const fill = () => limits.push(...magpieCore.modelLimitsFill(at, m, p, () => drawReset()));
        magpieCore.modelLimitsFill ? fill() : loadAsset("modellimits.js").then(() => { fill(); limitsAgain(); }, () => {});
        (draft.onLimits = draft.onLimits || {})[id] = limitsAgain;
      }
      // its cost, $ / 1M tokens (#819); empty: the list's
      const parts = [["input", "Input"], ["output", "Output"], ["cache_read", "Cache read"], ["cache_write", "Cache write"], ["cache_write_1h", "Cache write 1h"]];
      const tierParts = parts.slice(0, 4);
      const priceNow = () => prefs[id]?.ownPrice ? null : prefs[id]?.price ?? m.price ?? null;
      const shown = (n) => String(Math.round(n * 1e6) / 1e6);
      const listTier = m.list?.tiers?.[0];
      const priceBox = el("div", "mprice");
      priceBox.title = m.remoteList
        ? t("What {id} costs, in US dollars per million tokens, as the Usage page counts it; empty: what the other magpie counts it at, shown greyed. A price set here isn't multiplied by the provider's price rate", { id: m.id })
        : t("What {id} costs, in US dollars per million tokens, as the Usage page counts it; empty: its list price, shown greyed. A price set here isn't multiplied by the provider's price rate", { id: m.id });
      if (m.list?.peak == "ollama") priceBox.title += "\n" + t("Off-peak price, the list's or one set here: the Usage page doubles it from 12:00 to 18:00 UTC, Monday to Friday");
      else if (m.list?.peak) priceBox.title += "\n" + t("Off-peak price, the list's or one set here: the Usage page doubles it from 01:00 to 04:00 and 06:00 to 10:00 UTC, Monday to Friday{x}", { x: m.list.peak == "deepseek" ? t(", except on Chinese public holidays") : "" });
      priceBox.append(el("span", "", t("Price, $ / 1M tokens")));
      const typed = draft.priceTyped?.[id];
      const cell = (value, placeholder, k, label) => {
        const i = input(value, placeholder);
        i.defaultValue = i.value;
        i.inputMode = "decimal";
        i.dataset.part = k;
        i.setAttribute("aria-label", label);
        blurOnEnter(i);
        i.onchange = () => takePrice();
        return i;
      };
      const oneHour = (pr) => pr ? pr.cache_write_1h || 2 * pr.input : 0;
      const cells = parts.map(([k, l], n) => {
        const box = el("label", "mpart");
        const pr = priceNow();
        const value = typed ? typed[n] : !pr ? "" : k === "cache_write_1h" ? pr.cache_write_1h ? shown(pr.cache_write_1h) : "" : shown(pr[k]);
        const placeholder = !m.list ? "" : k === "cache_write_1h" ? shown(oneHour(m.list)) : shown(m.list[k]);
        const i = cell(value, placeholder, k, t(l));
        if (k === "cache_write_1h") {
          box.title = t("A cache write kept for an hour, as Anthropic bills it; empty: 2× input");
          box.hidden = !/claude/i.test(m.id) && !m.list?.cache_write_1h && !pr?.cache_write_1h && !(typed && typed[n]);
        }
        box.append(el("span", "", t(l)), i);
        priceBox.append(box);
        return i;
      });
      // the long-context price, else a link to it
      const tierRow = el("div", "mtier");
      tierRow.title = t("What the whole request costs when its input — cached tokens and cache writes included — is over this many tokens, as OpenAI bills gpt-6-astra over 272K; empty: the list's");
      const tierNow = () => priceNow()?.tiers?.[0];
      const above = cell(typed ? typed[parts.length] : tierNow() ? tokenSize(tierNow().above) : "", listTier ? tokenSize(listTier.above) : "272K", "above", t("Over input tokens"));
      above.classList.add("mabove");
      const overBox = el("label", "mpart");
      overBox.append(el("span", "", t("Long-context price, over")), above);
      tierRow.append(overBox);
      const tierCells = tierParts.map(([k, l], n) => {
        const box = el("label", "mpart");
        const i = cell(typed ? typed[parts.length + 1 + n] : tierNow() ? shown(tierNow()[k]) : "", listTier ? shown(listTier[k]) : "", "tier_" + k, t("Long-context price") + " · " + t(l));
        box.append(el("span", "", t(l)), i);
        tierRow.append(box);
        return i;
      });
      const moreTier = el("button", "text action mtier-add", t("Long-context price"));
      moreTier.title = tierRow.title;
      let tierOpen = false;
      moreTier.onclick = (e) => { e.preventDefault(); tierOpen = true; drawTier(); above.focus(NO_SCROLL); };
      const drawTier = () => {
        tierRow.hidden = !tierOpen && !tierNow() && !listTier;
        moreTier.hidden = !tierRow.hidden;
      };
      priceBox.append(moreTier, tierRow);
      drawTier();
      const showPrice = () => {
        const pr = priceNow();
        cells.forEach((c, i) => { const k = parts[i][0]; c.value = !pr ? "" : k === "cache_write_1h" ? pr.cache_write_1h ? shown(pr.cache_write_1h) : "" : shown(pr[k]); });
        const tr = tierNow();
        above.value = tr ? tokenSize(tr.above) : "";
        tierCells.forEach((c, i) => { c.value = tr ? shown(tr[tierParts[i][0]]) : ""; });
        drawTier();
      };
      const takePrice = () => {
        const v = cells.map((c) => c.value.trim());
        const tv = [above, ...tierCells].map((c) => c.value.trim());
        const x = pref();
        delete x.price; delete x.ownPrice;
        if (draft.priceTyped) delete draft.priceTyped[id];
        if (v.every((s) => s === "") && tv.every((s) => s === "")) {
          if (m.price) x.ownPrice = true;
          drawReset();
          return;
        }
        const bad = (msg) => { status(msg, "err"); showPrice(); drawReset(); };
        const price = {};
        for (const [i, [k]] of tierParts.entries()) {
          const n = v[i] === "" ? m.list?.[k] ?? (k.startsWith("cache") ? 0 : NaN) : decimalOf(v[i]);
          // one box typed stays till the other is (PAMI)
          if (Number.isNaN(n) && v[i] === "" && v.every((s) => s === "" || decimalOf(s) >= 0)) {
            (draft.priceTyped = draft.priceTyped || {})[id] = [...v, ...tv];
            status(t("{id} has no list price: give its input and output prices", { id: m.id }), "warn");
            drawReset();
            return;
          }
          if (!Number.isFinite(n) || n < 0) return bad(Number.isNaN(n) && v[i] === "" ? t("{id} has no list price: give its input and output prices", { id: m.id }) : t("A price is a number of dollars, 0 or more"));
          price[k] = n;
        }
        if (v[4] !== "") {
          const n = decimalOf(v[4]);
          if (!(n >= 0)) return bad(t("A price is a number of dollars, 0 or more"));
          if (n > 0) price.cache_write_1h = n;
        }
        // typed, else the list's, else the price's own
        const from = tierNow() || listTier;
        if (tv.some((s) => s !== "")) {
          const size = tv[0] === "" ? from?.above : tokensTyped(tv[0]);
          if (!(size > 0)) return bad(t("A long-context price starts over a number of input tokens, like 272K"));
          const tier = { above: size };
          for (const [i, [k]] of tierParts.entries()) {
            const n = tv[i + 1] === "" ? from?.[k] ?? price[k] : decimalOf(tv[i + 1]);
            if (!(n >= 0)) return bad(t("A price is a number of dollars, 0 or more"));
            tier[k] = n;
          }
          price.tiers = [tier, ...((priceNow() || m.list)?.tiers || []).slice(1).filter((x) => x.above > size)];
        } else if (m.list?.tiers?.length) price.tiers = m.list.tiers;
        if (!m.price || !samePrice(m.price, price)) x.price = price;
        showPrice();
        drawReset();
      };
      row.append(priceBox);
      const [img, imgCb] = tick(t("Accepts images"), imagesNow());
      img.title = t("Whether agents are told {id} can see images", { id: m.id });
      imgCb.onchange = () => {
        const x = pref();
        delete x.ownImages;
        if (imgCb.checked === !!m.images) delete x.images;
        else x.images = imgCb.checked;
        drawReset();
      };
      row.append(img);
      const apiNow = () => prefs[id]?.api ?? m.api ?? "";
      let apiSeg = null;
      if (apis.length || m.api) {
        const items = [["", t("Auto")], ...apis.map(([k, l]) => [k, l])];
        if (m.api && !items.some(([k]) => k === m.api)) items.push([m.api, (PROTOS.find(([k]) => k === m.api) || [])[1] || m.api]);
        apiSeg = segs(items, apiNow(), (v) => {
          if (v === (m.api || "")) delete pref().api; else pref().api = v;
          drawReset();
        });
        apiSeg.classList.add("mapi");
        apiSeg.title = t("The API {id} is asked on. Auto: as the vendor's list says, else each URL the provider has; pick one when the vendor serves it on that one only", { id: m.id });
        for (const [i, b] of [...apiSeg.querySelectorAll(".opt")].entries()) {
          b.dataset.api = items[i][0];
          if (items[i][0]) b.title = t((PROTOS.find(([k]) => k === items[i][0]) || [])[2] || "");
        }
        row.append(apiSeg);
      }
      // levels: any if unknown (m.given); none kept sends no reasoning
      const boxes = [];
      const noneSaid = el("span", "hint mnone", t("No reasoning field sent"));
      noneSaid.title = t("None ticked: magpie sends {id} no reasoning field, whatever effort the agent asks, as for a model that doesn't reason", { id: m.id });
      const drawNone = () => { noneSaid.hidden = !noneNow(); };
      if (levels.length > 1 || levels.length && !m.given) {
        const lv = el("div", "mlevels");
        lv.title = t(m.given ? "Its reasoning levels aren't known: tick the ones it takes" : "Reasoning levels agents are offered; none ticked: it is sent no reasoning field");
        for (const l of levels) {
          const [tk, cb] = tick(t(l), keptNow().includes(l));
          cb.onchange = () => {
            const kept = keptNow();
            const next = levels.filter((x) => x === l ? cb.checked : kept.includes(x));
            if (!next.length && !m.given) {
              // none kept: no reasoning field
              delete pref().efforts;
              if (m.reasonless) delete pref().reasonless; else pref().reasonless = true;
              drawNone();
              drawReset();
              return;
            }
            if (m.reasonless) pref().reasonless = false; else delete pref().reasonless;
            const all = next.length === levels.length && !m.given;
            if (all ? !m.kept?.length : next.join() === savedKept.join()) delete pref().efforts;
            else pref().efforts = all ? [] : next;
            drawNone();
            drawReset();
          };
          boxes.push([l, cb]);
          lv.append(tk);
        }
        lv.append(noneSaid);
        drawNone();
        row.append(lv);
      }
      // headers of its own, sent after the provider's, one both name as its
      // (axelburks on Discord); a key's provider's alone
      const savedHeaders = m.headers || {};
      const headersNow = () => prefs[id]?.headers ?? savedHeaders;
      const hrows = draft.modelHeaderRows = draft.modelHeaderRows || {};
      const hbox = el("div", "headers mheaders");
      const takeHeaders = () => {
        const out = {};
        for (const [k, v] of hrows[id] || []) {
          const n = (k || "").trim(), val = (v || "").trim();
          if (!n || !val) continue;
          for (const had of Object.keys(out)) if (had.toLowerCase() === n.toLowerCase()) delete out[had];
          out[n] = val;
        }
        const same = (a, b) => JSON.stringify(Object.entries(a).sort()) === JSON.stringify(Object.entries(b).sort());
        if (same(out, savedHeaders)) delete pref().headers; else pref().headers = out;
        drawReset();
      };
      const drawHeaders = () => {
        hbox.replaceChildren();
        hrows[id] = hrows[id] || headerRows(headersNow());
        hrows[id].forEach((r, i) => {
          const line = el("div", "pair");
          const k = input(r[0], t("Header-Name")), v = input(r[1], t("value"));
          for (const [box, n] of [[k, 0], [v, 1]]) {
            box.spellcheck = false;
            box.oninput = () => { r[n] = box.value; takeHeaders(); };
            box.onkeydown = (e) => e.stopPropagation();
          }
          const del = el("button", "text danger", "×");
          del.title = t("Remove header");
          del.onclick = (e) => { e.preventDefault(); hrows[id].splice(i, 1); takeHeaders(); drawHeaders(); };
          const side = el("div", "side");
          side.append(del);
          line.append(k, v, side);
          hbox.append(line);
        });
        const add = el("button", "text action mheader-add", t("+ Add header"));
        add.title = t("Headers sent with {id}'s requests alone, after the provider's; one the provider has too is sent as this model's", { id: m.id });
        add.onclick = (e) => { e.preventDefault(); hrows[id].push(["", "", false]); drawHeaders(); [...hbox.querySelectorAll(".pair input")].at(-2)?.focus(NO_SCROLL); };
        hbox.append(add);
      };
      if (p.takesModelHeaders) {
        drawHeaders();
        row.append(hbox);
      }
      const unsaved = el("span", "hint munsaved", t("unsaved"));
      unsaved.title = t("Made when the provider is saved; Cancel drops it");
      const reset = el("button", "text action", t("Restore default"));
      reset.title = t("Its own name, every reasoning level it has, whether it sees images, the API it is asked on, the model it is the same as, its own id, its list price, its listed window and reply limit, and no headers or system prompt of its own");
      reset.onclick = () => {
        prefs[id] = {};
        if (draft.priceTyped) delete draft.priceTyped[id];
        if (m.default) prefs[id].name = "";
        if (m.kept?.length) prefs[id].efforts = [];
        if (m.reasonless) prefs[id].reasonless = false;
        if (m.imageSet) prefs[id].ownImages = true;
        name.value = nameNow();
        imgCb.checked = imagesNow();
        for (const [l, cb] of boxes) cb.checked = keptNow().includes(l);
        drawNone();
        if (m.api) prefs[id].api = "";
        if (m.same) prefs[id].same = "";
        same.value = sameNow();
        if (savedID) prefs[id].id = "";
        if (idInput) idInput.value = idNow();
        if (m.price) prefs[id].ownPrice = true;
        showPrice();
        if (apiSeg) { for (const b of apiSeg.querySelectorAll(".opt")) b.classList.toggle("on", b.dataset.api === apiNow()); slide(apiSeg, "api"); }
        if (Object.keys(savedHeaders).length) prefs[id].headers = {};
        hrows[id] = [];
        if (p.takesModelHeaders) drawHeaders();
        for (const x of limits) if (x.own()) { x.i.value = ""; x.i.onchange(); }
        drawReset();
      };
      const drawReset = () => {
        const x = prefs[id];
        if (x && !Object.keys(x).length) delete prefs[id];
        const limitsMoved = limits.some((x) => (x.own() || 0) !== x.saved());
        unsaved.hidden = !prefs[id] && !draft.priceTyped?.[id] && !limitsMoved;
        // staged back to its own already, there is nothing to restore
        const images = prefs[id]?.ownImages ? false : prefs[id]?.images !== undefined ? prefs[id].images !== !!m.ownImages : !!m.imageSet;
        const custom = nameNow() !== "" || noneNow() || (prefs[id]?.efforts ? prefs[id].efforts.length > 0 : !!m.kept?.length) || images || apiNow() !== "" || sameNow() !== "" || idNow() !== "" || priceNow() !== null || !!draft.priceTyped?.[id] || Object.keys(headersNow()).length > 0 || limits.some((x) => x.own());
        reset.hidden = !custom;
      };
      row.append(unsaved, reset);
      drawReset();
      names.append(row);
    }
    if (ids.length > 5) magpieCore.modelFind ? magpieCore.modelFind(names, head) : loadAsset("modelfind.js").then(() => magpieCore.modelFind(names, head), () => {});
    names.style.minHeight = "";
    names.scrollTop = top;
  };
  // what it serves, in words (#1831, #2068)
  const serves = el("div", "segs mserves");
  const servesOpts = [["list", "Vendor's list", "Serve the vendor's list, up to {n} of it (dashed), models it lists later too"], ["picked", "Picked only", "Serve only the models picked"], ["best", "Best in family", "Best in family: agents see the newest model of each family it lists (dashed), up to {n}. A newer one it lists later takes the old one's place."], ["none", "Usage only", "Route nothing to it: no agent or routing group uses its models, and those it lists later aren't added. Its balance and usage still show."]].map(([v, name, tip]) => {
    const b = el("button", "opt", t(name));
    b.dataset.serves = v;
    b.title = t(tip, { n: 24 });
    b.onclick = () => {
      if (v !== "picked" && draft.chosen[0]) picksLeft = { id: p.id, picks: [...draft.chosen] };
      if (v !== "picked") { draft.chosen = []; draft.typed = ""; draft.none = v === "none"; draft.best = v === "best"; draft.picking = false; }
      else {
        if (!draft.chosen[0] && picksLeft?.id === p.id) { draft.chosen = picksLeft.picks; draft.none = true; }
        // none picked: it picks none, not the first 24 (yuancjun)
        draft.picking = !draft.chosen[0];
        unpickedShown = null; draft.best = false;
      }
      draw();
    };
    serves.append(b);
    return b;
  });
  const servesMode = () => draft.chosen[0] || draft.picking ? "picked" : draft.none ? "none" : draft.best ? "best" : "list";
  const drawServes = () => {
    const now = servesMode();
    for (const b of servesOpts) { b.classList.toggle("on", b.dataset.serves === now); b.setAttribute("aria-pressed", b.dataset.serves === now); }
    if (serves.isConnected) slide(serves, "serves");
  };
  // every model at once (those the filter shows, when there is one), or none
  const bulk = el("div", "mbulk");
  const allOn = el("button", "text action", t("Select all"));
  allOn.title = t("Pick every model listed that this provider can serve (those the filter shows)");
  allOn.onclick = () => {
    const f = (q?.value || "").trim().toLowerCase();
    const ids = p.models.filter((m) => !noAPI(m)).filter((m) => !f || m.id.toLowerCase().includes(f) || (m.name || "").toLowerCase().includes(f) || (m.default || "").toLowerCase().includes(f)).map((m) => m.id);
    draft.chosen = [...draft.chosen, ...ids.filter((id) => !draft.chosen.includes(id))];
    draft.none = true;
    draw();
  };
  const allOff = el("button", "text action", t("Select none"));
  allOff.title = t("Unpick every model");
  allOff.onclick = () => { draft.chosen = []; draft.none = true; draft.picking = false; draw(); };
  bulk.append(allOn, allOff);
  // just the free ones, offered when the list has free and paid
  const isFree = (m) => m.free || m.zero || namedFree(m.id, m.name);
  if (p.models.some(isFree) && !p.models.every(isFree)) {
    const freeOn = el("button", "text action", t("Free only"));
    freeOn.title = t("Pick only the free models (those the filter shows), unpicking the others");
    freeOn.onclick = () => {
      const f = (q?.value || "").trim().toLowerCase();
      draft.chosen = p.models.filter((m) => isFree(m) && !noAPI(m) && (!f || m.id.toLowerCase().includes(f) || (m.name || "").toLowerCase().includes(f) || (m.default || "").toLowerCase().includes(f))).map((m) => m.id);
      draft.none = true;
      draw();
    };
    bulk.append(freeOn);
  }
  // unpicks those whose last test failed (H20 on Discord)
  const workOn = el("button", "text action works-only", t("Working only"));
  const failedPicks = () => {
    const got = modelTests[p.id] || {};
    const ids = servedIds(p);
    return [ids, ids.filter((id) => got[id] && !got[id].ok)];
  };
  workOn.onclick = () => {
    const [ids, bad] = failedPicks();
    if (!bad.length) return;
    draft.chosen = ids.filter((id) => !bad.includes(id));
    draft.none = true;
    draw();
    status(t(bad.length === 1 ? "Unpicked 1 model that didn't answer" : "Unpicked {n} models that didn't answer", { n: bad.length }), "ok");
  };
  const drawWorkOn = () => {
    // in the row only once a test has answered, not there hidden till then
    if (!Object.values(modelTests[p.id] || {}).some((x) => x)) { workOn.remove(); return; }
    if (!workOn.isConnected) bulk.append(workOn);
    const bad = failedPicks()[1].length;
    workOn.disabled = !bad;
    workOn.title = bad ? t("Unpick the models whose last test failed; those that answered, and those not tested, stay picked")
      : t("Every picked model that was tested answered");
  };
  if (!decideOnly(p)) { box.append(serves); queueMicrotask(drawServes); }
  if (q || p.models.length > 1) {
    if (q) { q.oninput = draw; bulk.prepend(q); }
    box.append(bulk);
  }
  box.append(chips, fold, names);
  const foot = el("div", "mfoot");
  // a model the list leaves out, added by its id (Tom on X)
  const add = input(draft.typed || "", t("add a model id…"));
  const addOne = el("button", "text action", t("Add model"));
  addOne.title = t("Add a model the list doesn't have, by its id (several: comma separated)");
  addOne.disabled = !add.value.trim();
  const take = () => { if (!add.value.trim()) return; draft.chosen = chosenIds(); draft.typed = add.value = ""; addOne.disabled = true; draw(); };
  addOne.onclick = take;
  add.oninput = () => { draft.typed = add.value; addOne.disabled = !add.value.trim(); };
  add.onkeydown = (e) => {
    e.stopPropagation();
    if (e.key === "Enter") take();
    else if (e.key === "Escape") cancelEdit();
  };
  // there before the Save (耍赖天都爱), "again" once fetched; asked with
  // the key typed, merged as Refetch merges
  const refresh = el("button", "text action fetch-models", t(p.fetched ? "Fetch models again" : "Fetch models"));
  refresh.title = t("Ask the vendor for its model list with the key typed here, and again after the key moves to another group: picks it no longer lists are dropped, ids added by hand stay");
  refresh.onclick = async () => {
    refresh.classList.add("busy");
    try {
      const r = await api("provider/models", { ...asTyped(), id: p.id });
      status(t("{p}: {n} models", { p: p.name, n: r.count }), "ok");
      // picks the vendor dropped leave this editor's draft too, or Save put them back
      if (r.dropped?.length && editing === p.id && draft) draft.chosen = draft.chosen.filter((x) => !r.dropped.includes(x));
      // the redraw keeps the draft and its picks (#464)
      await loadProviders();
    } catch (e) { statusErr(e); refresh.classList.remove("busy"); }
  };
  // a tiny request to each model agents see (a vendor that answers can have one that doesn't),
  // with the first ticked key that serves it (keySeeing, water5433)
  const byKey = p.keyList?.filter((k) => k.on)[1] ? "\n" + t("Each model is tested with the first ticked key that can serve it") : "";
  const testAll = testButton(p, t("Test models"), t("Send a tiny request to each model agents see, to find the ones that don't answer") + byKey + "\n" + t("Right-click a model to test just it"), async () => {
    let ids = servedIds(p).filter((id) => p.decideTest || !decidesModel(p, id));
    // a provider of image models alone: the ones ticked are drawn with (AlphaChatFun)
    if (!ids.length) { const off = draft.hiddenDrawers || p.hiddenDrawers || []; ids = (p.drawIds || []).filter((id) => !off.includes(id)); }
    if (!ids.length) { status(t("Pick a model first."), "err"); return; }
    const got = modelTests[p.id] = {};
    for (const id of ids) got[id] = null;
    draw();
    try {
      const r = await provTest(p.id, { ...asTyped(), test: ids });
      r.results.forEach((x, i) => { got[ids[i]] = x; });
      const i = r.results.findIndex((x) => !x.ok), x = r.results[i], bad = r.results.filter((x) => !x.ok).length;
      // a queued model didn't answer, though it isn't a failure either
      const k = r.results.findIndex((x) => x.queued);
      status(x ? t("{n} of {all} models didn't answer; {model}: {error}", { n: bad, all: ids.length, model: ids[i], error: (x.status ? x.status + " · " : "") + x.error })
        : k >= 0 ? ids[k] + ": " + queuedSaid(r.results[k])
        : t("All {n} models answered", { n: ids.length }), x ? "err" : k >= 0 ? "" : "ok");
    } catch (e) { delete modelTests[p.id]; testErr(e); }
    draw();
  });
  // one model, the others' results kept
  // on one of its accounts or keys, where it has several: the result says which (tmr11235 on X)
  const testOne = async (id, as, account) => {
    const got = modelTests[p.id] = modelTests[p.id] || {};
    got[id] = null;
    draw();
    try {
      const r = await provTest(p.id, { ...asTyped(), test: [id], as, account });
      const x = got[id] = r.results[0];
      const api = x.protocol ? apiLabel(x.protocol) : "", took = ledTook(x.ms), model = id, error = (x.status ? x.status + " · " : "") + x.error;
      status((x.queued ? model + ": " + queuedSaid(x) : x.ok ? (api ? t("{model} answered via {api} in {took}", { model, api, took }) : t("{model} answered in {took}", { model, took }))
        : api ? t("{model} didn't answer via {api}: {error}", { model, api, error }) : t("{model} didn't answer: {error}", { model, error })) + (p.testPicks && x.account ? " · " + x.account : ""), x.queued ? "" : x.ok ? "ok" : "err");
    } catch (e) { delete got[id]; testErr(e); }
    draw();
  };
  const rename = el("button", "text action" + (naming === p.id ? " on" : ""), t("Model settings"));
  rename.title = t("Rename the models agents see, set what each costs at this provider, or offer fewer of their reasoning levels");
  rename.onclick = () => { naming = naming === p.id ? null : p.id; rename.classList.toggle("on", naming === p.id); drawNames(); };
  foot.append(add, addOne, refresh);
  if (noTest) { testAll.disabled = true; testAll.title = testAll.dataset.tip = noTest; }
  foot.append(testAll);
  foot.append(rename);
  // a plugin's list that failed is its defaults, not the vendor's
  if (p.listOff) {} // the ids added are the list
  else if (p.fetched && !p.listError) foot.append(el("span", "hint", t("vendor list · {when}", { when: ago(p.fetched) })));
  // a signed-in account's list, until the vendor gives one, is magpie's own
  else if (p.models.length) foot.append(el("span", "hint", t(p.account ? "magpie's list · Fetch models asks the vendor" : decideOnly(p) ? "Jev's names · Fetch models asks the vendor" : "from models.dev · Fetch models asks the vendor")));
  let forget = null;
  if (p.fetched && !p.account && !p.listOff) {
    // the fetched list stands in for the picks when none are made
    forget = el("button", "text action", t("Forget"));
    forget.title = t("Drop the list fetched from the vendor; the models.dev one is used until models are fetched again");
    forget.onclick = async () => {
      forget.classList.add("busy");
      try { await api("provider/unfetch", { id: p.id }); await loadProviders(); } // the picks stay in the draft, as on a Fetch models
      catch (e) { statusErr(e); forget.classList.remove("busy"); }
    };
    foot.append(forget);
  }
  box.append(foot);
  // a plugin whose list failed shows its defaults (Cursor's Auto alone):
  // why, rather than a short list that looks like the account's
  if (p.listError) box.append(el("div", "hint model-hint warn list-error", t("{p} couldn't list its models: {error}", { p: p.name, error: p.listError })));
  const why = el("div", "hint");
  const [tk, cb] = tick(t("Only through routing groups"), !!draft.unlisted);
  cb.onchange = () => { draft.unlisted = cb.checked; draw(); };
  tk.title = t("Its models leave the list agents pick from; the routing groups they are in still use them");
  // with routing groups switched off, only while it is ticked: then it is in use
  if (!draft.unlisted) tk.dataset.feature = "groups";
  if (!decideOnly(p)) box.append(tk);
  // the vendor's list never asked for (axelburks on Discord: Ark's names
  // models by ids that can't be asked for): only the ids added are served
  if (p.takesListOff) {
    const [ltk, lcb] = tick(t("Fetch the model list"), !draft.listOff);
    ltk.classList.add("list-on");
    const showFetch = () => { refresh.hidden = !!draft.listOff; if (forget) forget.hidden = !!draft.listOff; };
    lcb.onchange = () => { draft.listOff = !lcb.checked; showFetch(); };
    showFetch();
    box.append(ltk);
  }
  const lost = el("div", "hint model-hint warn");
  const hid = el("div", "hint model-hint agent-hides");
  box.append(why, lost, hid);
  draw();
  return box;
}

function renderDrawers(p) {
  return field(t("Image models"), mediaChips("mchips drawers", p.drawIds, "hiddenDrawers", p, p.drawNames), p.drawPicks ? t("ChatGPT's image backend picks the GPT Image version itself and doesn't say which; to choose one, use an OpenAI API key") : t("Settings › Models › Images lists the ticked ones. Agents don't chat with these, so they aren't among its models."));
}

// renderVideomakers: its video models, ticked to be offered (axelburks on Discord)
function renderVideomakers(p) {
  return field(t("Video models"), mediaChips("mchips videomakers", p.filmIds, "hiddenVideomakers", p), t("Only the ticked ones are offered when making a video. Agents don't chat with these, so they aren't among its models."));
}

// retrievalRows: its embedding and rerank models, which need no pick and
// aren't among its models since agents don't chat with them: they were
// nowhere to be seen (@rfiacne on X)
function retrievalRows(p) {
  return [["Embedding models", p?.embedIds], ["Rerank models", p?.rerankIds]].flatMap(([l, v]) => {
    if (!v) return [];
    const d = el("div", "mchips still");
    d.append(...v.map((id) => el("span", "mchip", id)));
    return field(t(l), d);
  });
}

function mediaChips(cls, ids, key, p, names) {
  const chips = el("div", cls);
  draft[key] ||= [...(p[key] || [])];
  for (const id of ids) {
    const c = el("button", "mchip pick");
    c.type = "button";
    const n = names?.[id];
    c.append(el("span", "", n || id));
    if (n) c.title = id;
    const show = () => { const on = !draft[key].includes(id); c.classList.toggle("on", on); c.setAttribute("aria-pressed", on); };
    c.onclick = () => {
      draft[key] = draft[key].includes(id) ? draft[key].filter((x) => x !== id) : [...draft[key], id];
      show();
    };
    show();
    // its right-click says what it makes, as a chat model's does: a
    // video model its id doesn't name sat among the image models with
    // no way to move it (iceloon on X)
    if (p.marksKinds) {
      const tag = () => kindTag(c, modelKindNow(p, id));
      tag();
      c.oncontextmenu = (e) => {
        e.preventDefault();
        const again = agentMenu?.anchor === c || protoMenu?.anchor === c;
        closeAgentMenu(); closeProtoMenu();
        again || openRowMenu(c, [kindAct(c, p, id, tag)], { x: e.clientX, y: e.clientY });
      };
    }
    chips.append(c);
  }
  return chips;
}

// what a model makes, said by the user (shen-joe, #1399), staged in
// draft.modelPrefs as its API is: a chat model's, or an image or video
// model's, listed apart (p.mediaKinds)
const KIND_NAMES = { "": "Auto", image: "Image model", video: "Video model" };
const savedModelKind = (p, id) => p.models.find((m) => m.id === id)?.kind ?? p.mediaKinds?.[id] ?? "";
const modelKindNow = (p, id) => draft.modelPrefs?.[id]?.kind ?? savedModelKind(p, id);

// kindAct: the right-click menu's Makes… for p's model id, staged in
// draft.modelPrefs; redraw shows what was staged
function kindAct(c, p, id, redraw) {
  const k = modelKindNow(p, id);
  return { name: k ? t("Makes: {kind}…", { kind: t(KIND_NAMES[k]) }) : t("Makes: Auto…"), icon: "M2.5 4h11v8h-11zM6.5 6.25v3.5L9.5 8z", tip: t("Say this model makes images or videos, when the provider's model list doesn't"), run: () => openProtoMenu(c, [{ v: "", name: "Auto", note: "As its vendor's model list and its name say" },
    { v: "image", name: "Image model", note: "Draws at the provider's images API (/images/generations), listed under Image generation" },
    { v: "video", name: "Video model", note: "Makes videos at the provider's videos API (POST /videos, then GET /videos/<id>)" }], k, (v) => {
    if (v == k) return;
    const P = draft.modelPrefs ||= {}, x = P[id] ||= {};
    if (v == savedModelKind(p, id)) delete x.kind; else x.kind = v;
    if (!Object.keys(x).length) delete P[id];
    redraw();
    status(t(v === "video" ? "{model} makes videos once saved" : v === "image" ? "{model} draws images once saved" : "{model} makes what its vendor's list says once saved", { model: id }), "ok");
  }, "What this model makes", "model-kind-menu") };
}

// kindTag: chip c's tag of what the user said it makes, or none
function kindTag(c, kind) {
  c.querySelector(".mkind-tag")?.remove();
  if (kind) c.append(Object.assign(el("span", "badge mkind-tag", t(kind === "video" ? "video" : "image")), { title: t("{kind}, as you said; right-click to change", { kind: t(KIND_NAMES[kind]) }) }));
}

// renderRouting: spread over keys or accounts and stickiness, staged in
// the draft and made with Save (01huadalang on Discord)
const ROUTINGS = [
  ["", "Quota first", "Not load balancing: every request, new conversations too, goes to the one account whose quota renews soonest, since what it has left is lost then, until it runs low or can't answer. Keys go in their order. To spread requests evenly, pick In turn or Least used first. One out of credit sits out half an hour, one out of quota until it resets, one rate limited as long as the vendor asks, and one that fails a minute, longer each time it fails again."],
  ["order", "In order", "Requests go to the first; the next takes over when the one before runs out of quota, hits a rate limit or fails."],
  // dzxx0496 on Discord: free accounts one after another, the first not
  // taking the requests back once it renews (routes.Drain)
  ["drain", "Until used up", "Requests stay on one until it is used up, then go to the next in the list and stay there: one before it that renews meanwhile doesn't take them back. One rate limited or failing is passed over while it rests, and requests come back to it after."],
  // the unit that goes round is the user's message (affine's "new-turn"),
  // not a session (Wing8Aqua on X)
  ["rotate", "In turn", "Each message you send goes to the next one, round the list; the agent's tool calls for it stay on the same one. A move costs some prompt cache; with Stays on Session, a whole conversation stays on one instead."],
  ["usage", "Least used first", "Each request goes to the one used least: a subscription by the share of its allowance used, a key by the tokens it served in the last hours."],
  ["pace", "Use before expiry", "Each request goes to the subscription with the most left per hour until it is lost, at its reset or as credits expire; one at 90% of its five hours waits until the others can't answer, a week at 90% is still spent before its reset. A key goes by the tokens it served in the last hours."],
  ["weight", "By weight", "Requests spread over the keys or accounts by the weight set beside each: one weighing 3 takes three requests for every one weighing 1 takes, evenly over a few requests. One that fails is passed over while it rests, and the others share its requests; a conversation stays with it as Stays says."],
  ["free", "Free first", "Requests go to what costs nothing first: the models their vendor serves at no cost to this subscription's allowance or credits, in their listed order, and only when those can't answer to one that spends them. Nothing that cost nothing is left unused."],
  ["fast", "Speed first", "Requests go to the one that has answered this model fastest lately, by its time to the first token and how fast it writes; those within a tenth of each other keep their listed order. One not measured lately gets one request in five, so it is measured again, and one that fails is passed over while it rests."],
];
// drawRotFig shows In turn's figure (rotfig.js, imported when first
// drawn) in box while on, as Stays has it; off, the box is hidden and empty
const drawRotFig = (b, on, a) => (b.hidden = !on) ? b.replaceChildren() : (drawRotFig.p ||= loadAsset("rotfig.js")).then(() => b.hidden || b.replaceChildren(magpieCore.rotateFigure(a)));
// the routings besides Smart are the built-in plugin rotation's
// (plugins/rotation): off, their options leave the page (data-feature),
// and Smart is left — one in use keeps it on
const ROTATION = new Set(["order", "drain", "rotate", "usage", "pace", "weight", "free", "fast", "cheap", "expiring", "fit"]);
// jsRoutings: the routings JS gateway plugins serve now ("<plugin>/<name>",
// settings' jsRoutings, plugins/middleware's), and saved, a routing none
// serves now, shown as it is: its pool is tried in its listed order
function jsRoutings(saved) {
  const out = (state.settings?.jsRoutings || []).map((r) => [r.id, r.id,
    t("Routed by {name}, a routing of the gateway plugin {plugin}: it orders the accounts or keys for each request. If it fails or takes too long, they are tried in their listed order.", { name: r.name, plugin: r.plugin }), true]);
  if (saved && !ROUTINGS.some(([id]) => id === saved) && !out.some(([id]) => id === saved))
    out.push([saved, saved, t("No plugin serves this routing now, so requests go to the accounts or keys in their listed order. Turn on the gateway plugin that serves it on the Plugins page.")]);
  return out;
}
// routingSegs: segs of routings, theirs marked as the plugin's: the
// built-in rotation's, and the JS gateway plugins' (plugins/middleware)
function routingSegs(items, current, onPick) {
  const box = segs(items, current, onPick);
  [...box.querySelectorAll(".opt")].forEach((b, i) => {
    if (ROTATION.has(items[i][0])) b.dataset.feature = "rotation";
    else if (items[i][3]) b.dataset.feature = "middleware";
  });
  return box;
}
const routingsOf = (p) => [...ROUTINGS, ...jsRoutings(p.routing || "")];
// as on the Routing page's list of these (routing/client.js AFF_OPTS)
const STAYS = [
  ["", "Auto", "A conversation stays with the account or key that answered it while what the vendor cached of it is worth keeping — within a turn always, across turns while it's fresh."],
  ["session", "Session", "A conversation stays with the account or key that answered it for the whole session, while it can answer."],
  ["turn", "Within a turn", "A conversation stays put within a turn, while the agent sends tool results back; when you speak again, routing decides afresh."],
  ["off", "Off", "Every request is routed afresh, whoever answered its conversation before."],
  ["strict", "Strict", "A conversation stays with the account or key that answered it and never moves to another, even past its usage cap: when that one is rate limited or out of quota, the error goes to the agent. New conversations are routed as usual."],
];
// one rate limited with quota left keeps its place or goes to the back
// (provider.Sink, as routing/client.js SINK_OPTS)
const SINKS = [
  [false, "Keeps its place", "One rate limited while it still has quota rests as long as the vendor asks, then takes its place in the order again."],
  [true, "Goes to the back", "One rate limited (429) while it still has quota goes to the back of the order, behind every one not rate limited since, and comes round again once those ahead of it are rate limited in turn — so the load goes round rather than back to the first each time. Out of quota, it rests as usual. Kept until magpie restarts."],
];
// routingOfDraft: what the editor's Save sends of them — only what was
// picked and differs from what is saved
function routingOfDraft(p) {
  const out = {};
  if (draft?.routing !== undefined && draft.routing !== (p.routing || "")) out.routing = draft.routing;
  if (draft?.affinity !== undefined && draft.affinity !== (p.affinity || "")) out.affinity = draft.affinity;
  if (draft?.sink !== undefined && draft.sink !== !!p.sink) out.sink = draft.sink;
  return out;
}
// how magpie moves the agent's sign-in (provider.SignInMovesOf)
function signInMovesLine(p, agent) {
  const m = p.signInMoves;
  if (!m) return "";
  if (m.mode === "gateway") return t("{agent}'s requests go through magpie, which sends each one to an account with room; its own sign-in stays where you put it.", { agent });
  if (m.mode !== "moves") return "";
  const on = m.share >= 100
    ? t("When the account {agent} is signed in to is used up, magpie signs it in to the next ticked account with room.", { agent })
    : t("When the account {agent} is signed in to reaches {share}%, magpie signs it in to the next ticked account with room.", { agent, share: m.share });
  return on + (locale === "zh" || locale === "zh-TW" || locale === "ja" ? "" : " ") + (m.back ? t("It goes back to the first once that has room again.") : t("It stays on that one till it runs low too."));
}
function renderRouting(p) {
  const routingNow = () => draft.routing ?? (p.routing || "");
  const affinityNow = () => draft.affinity ?? (p.affinity || "");
  const sinkNow = () => draft.sink ?? !!p.sink;
  // what Codex or Claude Code sends past magpie goes to the account it is
  // signed in to, which magpie moves on once Smart would count it spent
  // and back once the first has room (provider.KeepOnAnAccountWithRoom,
  // #209, #408)
  const a = p.account;
  // — at 98%, In order once used up (#530), never when kept on the first (#524)
  const own = (routing) => !a || a.agent !== "codex" ? ""
    : " " + (p.signInMoves?.mode === "gateway" && !keptLogin(p) && !p.keepLogin
      ? signInMovesLine(p, a.agentName)
      : keptLogin(p)
      ? t("Routing picks the account for each request through magpie, in the accounts' order; {agent} on its own stays signed in to {user}, whatever it has left.", { agent: a.agentName, user: keptLogin(p) })
      : p.keepLogin && !p.switchOnly
      ? t("Routing picks the account for each request through magpie; {agent} on its own stays signed in to the first account, whatever it has left.", { agent: a.agentName })
      : routing === "drain"
        // Until used up keeps the requests on the next, and the sign-in
        // with them (provider.returnsToFirst; WalterAIBuilder on X)
        ? t("Routing picks the account for each request through magpie; {agent} on its own uses the one it is signed in to, which magpie moves to the next ticked account with room once it is used up, and keeps it there till that one is used up too.", { agent: a.agentName })
      : routing === "order"
        ? t("Routing picks the account for each request through magpie; {agent} on its own uses the one it is signed in to, which magpie moves to the next ticked account with room once it is used up, and back to the first once that has room again.", { agent: a.agentName })
        : a.agent === "codex" && !p.switchOnly || p.keepLogin
        ? t("Routing picks the account for each request through magpie; {agent} on its own uses the one it is signed in to, which magpie moves to the next ticked account with room once it is 98% used, and back to the first once that has room again.", { agent: a.agentName })
        : t("Routing picks the account for each request through magpie; {agent} on its own uses the one it is signed in to, which magpie moves to the next ticked account with room once it is 98% used, and keeps it there till that one is 98% used too.", { agent: a.agentName }));
  // what the Save will make of it differs from what it is: said beside it
  const unsaved = () => {
    const u = el("span", "hint munsaved", t("unsaved"));
    u.title = t("Made when the provider is saved; Cancel drops it");
    return u;
  };
  const rHint = el("div", "hint expl"), rUnsaved = unsaved();
  // In turn drawn under its words, as Stays has it
  const rFig = el("div", "rot-wrap"), drawFig = () => drawRotFig(rFig, routingNow() === "rotate", affinityNow());
  const drawRouting = () => {
    const cur = routingsOf(p).find(([id]) => id === routingNow()) || ROUTINGS[0];
    rHint.textContent = (ROUTINGS.includes(cur) ? t(cur[2]) : cur[2]) + own(cur[0]);
    drawFig();
    rUnsaved.hidden = routingNow() === (p.routing || "");
    // in turn and by weight go round already
    kLabel.hidden = kWrap.hidden = routingNow() === "rotate" || routingNow() === "weight";
    // each key's or account's weight shows beside it while by weight
    for (const l of document.querySelectorAll(".accts")) if (l.dataset.provider === p.id) l.classList.toggle("weighted", routingNow() === "weight");
  };
  const rPick = routingSegs(routingsOf(p).map(([id, name, , js]) => [id, ROUTINGS.some((r) => r[0] === id) ? t(name) : name, , js]), routingNow(), (routing) => { draft.routing = routing; drawRouting(); });
  const rRow = el("div", "route-pick");
  rRow.append(rPick, rUnsaved);
  const rWrap = el("div", "fld");
  rWrap.append(rRow, rHint, rFig);
  const kHint = el("div", "hint expl"), kUnsaved = unsaved();
  const drawSink = () => {
    kHint.textContent = t(SINKS[sinkNow() ? 1 : 0][2]);
    kUnsaved.hidden = sinkNow() === !!p.sink;
  };
  const kPick = segs(SINKS.map(([on, name]) => [on ? "sink" : "", t(name)]), sinkNow() ? "sink" : "", (v) => { draft.sink = v === "sink"; drawSink(); });
  kPick.classList.add("sink-pick");
  const kRow = el("div", "route-pick");
  kRow.append(kPick, kUnsaved);
  const kWrap = el("div", "sink-wrap fld"), kLabel = el("label", "", t("Rate limited"));
  kWrap.append(kRow, kHint);
  const sHint = el("div", "hint expl"), sUnsaved = unsaved();
  const drawStays = () => {
    const cur = STAYS.find(([id]) => id === affinityNow()) || STAYS[0];
    sHint.textContent = t(cur[2]);
    sUnsaved.hidden = affinityNow() === (p.affinity || "");
    drawFig();
  };
  const sPick = segs(STAYS.map(([id, name]) => [id, t(name)]), affinityNow(), (affinity) => { draft.affinity = affinity; drawStays(); });
  const sRow = el("div", "route-pick");
  sRow.append(sPick, sUnsaved);
  const sWrap = el("div", "fld");
  sWrap.append(sRow, sHint);
  drawRouting();
  drawSink();
  drawStays();
  return [el("label", "", t("Routing")), rWrap, kLabel, kWrap, el("label", "", t("Stays")), sWrap];
}

// renderFallback: where requests go when this provider can't take them —
// out of quota, rate limited, overloaded or down — tried top to bottom.
function renderFallback(p) {
  const box = el("div", "fallback");
  const list = el("div", "fbl");
  const sugg = el("div", "mchips");
  const q = input("", t("add a model or routing group: filter, or type provider/model…"));
  const all = [];
  // a routing group too, routed as itself (01huadalang)
  for (const g of providers.gateway?.groups || []) all.push({ id: g.id, label: g.name, g: g.providers?.join(" ") || "" });
  for (const o of providers.providers) {
    if (!o.ready || o.off) continue;
    const tells = modelTells(o.models.filter((m) => m.on));
    for (const m of o.models) if (m.on) all.push({ id: o.id + "/" + m.id, label: o.name + " · " + (m.name || m.id) + (tells.has(m.id) ? " · " + tells.get(m.id) : ""), icon: o.icon });
  }
  const tell = () => el("span", "mtell", t("routing group"));
  let open = false;
  const add = (id) => { if (id && !draft.fallback.includes(id)) draft.fallback.push(id); q.value = ""; draw(); };
  const draw = () => {
    list.replaceChildren();
    draft.fallback.forEach((id, i) => {
      const known = all.find((x) => x.id === id);
      const row = el("div", "fbrow");
      const g = id.startsWith("group/");
      row.append(el("span", "i", String(i + 1)), g ? svg(FAN, 16, 1.5) : icon(known?.icon || "generic"), el("span", "n", known ? known.label : id), ...(g ? [tell()] : []), el("span", "grow"));
      if (!known) row.title = t(g ? "No routing group {id} now; it is skipped" : "No provider serves {id} now; it is skipped", { id });
      if (i) {
        const up = el("button", "text", t("Up"));
        up.onclick = () => { draft.fallback.splice(i - 1, 0, draft.fallback.splice(i, 1)[0]); draw(); };
        row.append(up);
      }
      const rm = el("button", "text", t("Remove"));
      rm.onclick = () => { draft.fallback.splice(i, 1); draw(); };
      row.append(rm);
      list.append(row);
    });
    sugg.replaceChildren();
    if (!open && !q.value.trim()) return;
    const f = q.value.trim().toLowerCase();
    const hits = all.filter((x) => !draft.fallback.includes(x.id) && !x.id.startsWith(p.id + "/") && (x.id + " " + x.label + " " + (x.g ?? "")).toLowerCase().includes(f));
    for (const x of hits.slice(0, 12)) {
      const c = el("button", "mchip");
      c.append(...(x.g != null ? [svg(FAN, 12, 1.5), el("span", "", x.label), tell()] : [el("span", "", x.label)]));
      c.title = x.id;
      c.onmousedown = (e) => e.preventDefault(); // keep the box focused
      c.onclick = () => add(x.id);
      sugg.append(c);
    }
    // only the first dozen are drawn: the rest are said to be there
    if (hits.length > 12) sugg.append(el("span", "hint", t("{n} more — type to narrow", { n: hits.length - 12 })));
    if (!hits.length && f) sugg.append(el("span", "hint", f.includes("/") ? t("Enter adds {id}", { id: q.value.trim() }) : t("No model or routing group matches")));
  };
  q.onfocus = () => { open = true; draw(); };
  q.onblur = () => { open = false; draw(); };
  q.oninput = draw;
  q.onkeydown = (e) => {
    e.stopPropagation();
    if (e.key === "Enter" && q.value.trim()) add(q.value.trim().includes("/") ? q.value.trim() : sugg.querySelector(".mchip")?.title);
    else if (e.key === "Escape") cancelEdit();
  };
  box.append(list, q, sugg);
  draw();
  return box;
}
function fallbackHint(p) {
  return t("When {name} is out of quota, rate limited or down, a request goes to these instead, top first. It only happens before any of the reply is sent, and {name} then sits out a minute.", { name: p.name });
}

// ---------- subscriptions ----------
//
// ChatGPT signs in through the app. Installed plugins supply their own sign-in.

const CHATGPT_SUBSCRIPTION = { agent: "codex", name: "ChatGPT", icon: "openai", plans: "Plus · Pro · Business", importable: true };
const subOf = (agent) => agent === CHATGPT_SUBSCRIPTION.agent ? CHATGPT_SUBSCRIPTION : pluginSubs().find((sub) => sub.agent === agent);
const subNames = (ids) => ids.map((id) => subOf(id)?.name || id).join(", ");

function pluginSubs() {
  return ((providers || panelAccts)?.plugins || []).map((plugin) => ({
    agent: plugin.id, pid: plugin.pid, name: plugin.name, icon: plugin.icon, plugin, own: true,
    single: !!plugin.single, importable: plugin.importable,
    get plans() { return t("from the plugin {spec}", { spec: plugin.spec }); },
  }));
}

function importSay(agent) {
  if (agent === "codex") {
    return {
      from: t("Bring in accounts from Codex's auth.json, codexbar's config.json, or exports from Cockpit Tools, CLIProxyAPI or Sub2API"),
      intro: t("Choose or paste one or more files: Codex's auth.json, codexbar's config.json (in ~/.codexbar), or an export from Cockpit Tools, CLIProxyAPI or Sub2API. Each account's sign-in is refreshed with ChatGPT before it is added."),
      spent: t("This takes the sign-in over: the tool the file came from (Codex on another computer, codexbar, Cockpit Tools, CLIProxyAPI) is signed out of that account and has to sign in again. The file itself is only read."),
      kept: t("Each account is kept with the file's access token and never renewed, so the tool it came from stays signed in. Once that token expires, import it again."),
      checking: t("Checking the accounts with {vendor}…", { vendor: "ChatGPT" }),
      checks: t("Each account's sign-in is refreshed and its account looked up, as signing in does."),
    };
  }
  const plugin = subOf(agent)?.plugin;
  const from = (plugin && inLang(plugin.importFroms, plugin.importFrom)) || t("Import accounts from a file…");
  return { from, intro: from, checking: t("Checking the accounts with {vendor}…", { vendor: plugin?.name || agent }), checks: t("Each account's sign-in is refreshed and its account looked up, as signing in does.") };
}
// the sign-in under way: { id, agent, url, state, installing, error }
let signing = null;
// stopSignIn tells the server the sign-in under way is given up
const stopSignIn = () => { if (signing?.id) api("signin/" + signing.id + "/cancel", {}).catch(() => {}); };
const signingOpen = () => signing?.state === "waiting" || signing?.state === "installing";
let justAdded = ""; // the account that just came in, to greet it
const accountToolsOpen = new Set(); // rows whose ⋯ is open

async function startSignIn(agent, site, o = {}) {
  if (signingOpen()) api("signin/" + signing.id + "/cancel", {}).catch(() => {});
  if (signing?.behind) api("signin/" + signing.behind + "/cancel", {}).catch(() => {});
  const sub = subOf(agent);
  if (sub?.plugin) return startPluginSignIn(sub, undefined, {}, o);
  if (!site && remotePage) site = "device";
  const keep = { site, forUser: o.user, picked: o.proxy };
  signing = { agent, ...keep, proxy: o.proxy ?? signInProxyOf(agent, o.user), state: "starting" };
  renderProviders();
  try {
    const body = { agent };
    if (site) body.site = site;
    if (o.user) body.user = o.user;
    if (o.proxy != null) body.proxy = o.proxy;
    if (o.linkOnly) body.linkOnly = true;
    signing = { ...(await api("signin", body)), ...keep };
    if (web && signing.url && !signing.linkOnly) signInPage(signing.url);
    renderProviders();
    followSignIn(signing.id);
  } catch (e) {
    signing = { agent, ...keep, proxy: o.proxy ?? signInProxyOf(agent, o.user), state: "failed", error: e.message };
    renderProviders();
  }
}

// openSignInPage: in magpie web a new tab the browser may block, then Open
// again (treeMan); no noopener, the one way to learn it, cut at once.
const openBlocked = "\u0000blocked";
function openSignInPage(url) {
  if (!web) return api("open", { url });
  let w = null;
  try { w = window.open(url, "_blank"); } catch {}
  if (!w) return Promise.reject(new Error(openBlocked));
  try { w.opener = null; } catch {}
  return Promise.resolve(null);
}

// the sign-in's page opened; a page that can't open said in its sign-in
function signInPage(url, id = signing.id) {
  openSignInPage(url).catch((e) => {
    if (signing?.id === id) { signing = { ...signing, openError: e.message }; renderProviders(); }
  });
}

async function followSignIn(id) {
  while (signing?.id === id && signingOpen()) {
    await new Promise((r) => setTimeout(r, 800));
    let st;
    try { st = await api("signin/" + id); } catch { continue; }
    if (signing?.id !== id) continue;
    if (st.state === "waiting" || st.state === "installing") {
      // the CLI it needed is in: now the vendor's page can open
      if (signing.state === "installing" && st.state === "waiting" && st.url && !st.opened && !signing.linkOnly) {
        signInPage(st.url, id);
      }
      if (signing.state !== st.state || signing.url !== st.url || signing.code !== st.code) { signing = { ...st, ...signingKept() }; renderProviders(); }
      continue;
    }
    if (st.state === "done") return signedIn(st);
    // a failed one keeps its site and way, for Try again
    signing = st.state === "canceled" ? null : { ...st, ...signingKept() };
    renderProviders();
  }
}

// signingKept: a sign-in's site, way, account and proxy across updates
function signingKept() {
  return { site: signing.site, method: signing.method, inputs: signing.inputs, forUser: signing.forUser, picked: signing.picked, askProxy: signing.askProxy, customProxy: signing.customProxy, openError: signing.openError, linkOnly: signing.linkOnly };
}

// signInProxyOf: the proxy an account's sign-in goes through when none is
// picked, as the server picks it (#1663): the account's own, else its
// subscription's, else the global one ("")
function signInProxyOf(agent, user) {
  const p = providers?.providers?.find((x) => x.account?.agent === agent);
  const own = user && p?.accountProxies?.[String(user).trim().toLowerCase()];
  return own || (p?.proxy || "").trim();
}

// signedIn: a sign-in done — the account opened in the editor.
async function signedIn(st) {
  signing = null;
  justAdded = st.user;
  delete loginUsage[st.agent]; // what was fetched before has nothing on the new account
  providers = await api("providers?wait=1"); // with its vendor's list (#204)
  const p = providers.providers.find((x) => x.account?.agent === st.agent);
  if (p) { editing = p.id; draft = null; adding = false; presetQuery = ""; }
  renderProviders();
  const who = st.user || subOf(st.agent)?.name || st.agent;
  // signed in but listed nowhere (#155): say so rather than "added"
  if (!p) status(t("{user} signed in, but magpie can't list it — please report this", { user: who }), "err");
  // an account listed already is said to be, not added (#413)
  else if (st.again) status(t("{user} is already listed — its sign-in was renewed", { user: who }), "ok");
  else if (st.token) status(t("{user} added; requests through magpie use it beside your other accounts", { user: who }), "ok");
  else status(st.using ? t("Signed in as {user}", { user: who }) : t("{user} added — switch to it any time", { user: who }), "ok");
  state = await api("state");
  renderAgents();
  setTimeout(() => { justAdded = ""; }, 2000);
}

// startPluginSignIn: as OpenCode's `auth login`: way, questions, then the
// browser (its code pasted back) or a key.
async function startPluginSignIn(sub, method, inputs = {}, o = {}) {
  const ms = sub.plugin.methods || [];
  if (!ms.length) {
    signing = { agent: sub.agent, state: "failed", error: t("The plugin has no way to sign in to {name}", { name: sub.name }) };
    return renderProviders();
  }
  if (method == null) {
    if (ms.length > 1) {
      signing = { agent: sub.agent, state: "method", forUser: o.user, picked: o.proxy };
      return renderProviders();
    }
    method = 0;
  }
  const keep = { method, inputs, forUser: o.user, picked: o.proxy };
  signing = { agent: sub.agent, ...keep, proxy: o.proxy ?? signInProxyOf(sub.agent, o.user), state: "starting" };
  renderProviders();
  try {
    const r = await api("plugin-signin/prompt", { provider: sub.pid, method, inputs });
    if (signing?.agent !== sub.agent) return;
    if (r.prompt) {
      signing = { agent: sub.agent, ...keep, prompt: r.prompt, state: "prompt" };
      return renderProviders();
    }
    if (ms[method].type === "api") {
      // keyless, or its own questions asked the key (keyAsked): no key field
      const noKey = ms[method].keyless === true || ms[method].keyAsked === true;
      signing = { agent: sub.agent, ...keep, state: noKey ? "starting" : "key" };
      if (noKey) return pluginKey(sub, "");
      return renderProviders();
    }
    const body = { provider: sub.pid, method, inputs };
    if (o.user) body.user = o.user;
    if (o.proxy != null) body.proxy = o.proxy;
    signing = { ...(await api("plugin-signin", body)), ...keep };
    // opened: the plugin's own CLI opened the page already (Grok Build's)
    if (web && signing.url && !signing.opened && !signing.linkOnly) signInPage(signing.url);
    renderProviders();
    followSignIn(signing.id);
  } catch (e) {
    if (signing?.agent !== sub.agent) return;
    signing = { agent: sub.agent, ...keep, proxy: o.proxy ?? signInProxyOf(sub.agent, o.user), state: "failed", error: e.message };
    renderProviders();
  }
}

// pluginAnswer: one of a sign-in method's questions answered, checked by
// the plugin before the next is asked.
async function pluginAnswer(sub, value) {
  const flow = signing;
  try {
    const r = await api("plugin-signin/prompt", { provider: sub.pid, method: flow.method, inputs: flow.inputs, key: flow.prompt.key, value });
    if (signing !== flow) return;
    if (r.error) {
      signing = { ...flow, error: r.error, value };
      return renderProviders();
    }
    startPluginSignIn(sub, flow.method, r.inputs, { user: flow.forUser, proxy: flow.picked });
  } catch (e) {
    if (signing === flow) { signing = { ...flow, error: e.message, value }; renderProviders(); }
  }
}

// pluginKey: an "api" method's key, which the plugin keeps.
async function pluginKey(sub, key) {
  const flow = signing;
  signing = { ...flow, busy: true };
  renderProviders();
  try {
    const st = await api("plugin-signin", { provider: sub.pid, method: flow.method, inputs: flow.inputs, key });
    if (signing?.agent === sub.agent) signedIn(st);
  } catch (e) {
    if (signing?.agent === sub.agent) {
      // a key its own questions asked and the plugin turned away is asked
      // again on Try again, not sent again as it was
      const again = flow.state === "starting" && sub.plugin.methods?.[flow.method]?.keyAsked === true ? { inputs: {} } : {};
      signing = { ...flow, ...again, state: flow.state === "starting" ? "failed" : flow.state, error: e.message };
      renderProviders();
    }
  }
}

// inLang: a plugin's sign-in words (labels, messages, hints) in the window's language
const inLang = (by, s) => (by && typeof by === "object" && (by[locale] || by[locale.split("-")[0]])) || s;

// renderPluginAsk: a plugin sign-in's step before the browser — the way
// to sign in, a question, or the key.
function renderPluginAsk(sub) {
  const box = el("div", "signing plugin-ask");
  const tt = el("span", "tt");
  box.append(tt);
  const flow = signing;
  const close = el("button", "text", t("Cancel"));
  close.onclick = cancelSignIn;
  if (signing.state === "method") {
    tt.append(el("span", "n", t("How do you sign in to {name}?", { name: sub.name })),
      el("span", "s", t("The plugin {spec} signs in and sends {name}'s requests; magpie only passes them on.", { spec: sub.plugin.spec, name: sub.name })));
    const ch = el("div", "choices");
    box.append(close, ch);
    sub.plugin.methods.forEach((m, i) => {
      const b = el("button", "text primary", inLang(m.labels, m.label) || t(m.type === "api" ? "API key" : "Browser"));
      b.dataset.method = String(i);
      b.onclick = () => startPluginSignIn(sub, i, {}, { user: flow.forUser, proxy: flow.picked });
      ch.append(b);
    });
    return box;
  }
  const q = signing.prompt;
  const form = el("form", "callback-form");
  const why = el("span", "s why", flow.error || "");
  if (flow.state === "prompt" && q.type === "select") {
    tt.append(el("span", "n", inLang(q.messages, q.message)), why);
    const ch = el("div", "choices");
    box.append(close, ch);
    for (const o of q.options || []) {
      const b = el("button", "text primary", inLang(o.labels, o.label));
      const hint = inLang(o.hints, o.hint);
      if (hint) b.title = hint;
      b.onclick = () => pluginAnswer(sub, o.value);
      ch.append(b);
    }
    if (sub.plugin.methods.length > 1 && !Object.keys(flow.inputs || {}).length) {
      const acts = tt.appendChild(el("span", "acts"));
      const other = el("button", "link other-ways", t("Other ways to sign in…"));
      other.onclick = () => {
        signing = { agent: sub.agent, state: "method", forUser: flow.forUser, picked: flow.picked };
        renderProviders();
      };
      acts.append(other);
    }
    return box;
  }
  const key = flow.state === "key";
  // the key's field is titled by the way's label, as OpenCode's dialog
  // is, unless that only says "API key"; the plugin's placeholder hints
  // at what the key looks like
  const way = key ? sub.plugin.methods?.[flow.method] || {} : {};
  const own = (way.label || "").trim();
  const label = key ? (own && own.toLowerCase() !== "api key" ? inLang(way.labels, own) : t("{name} API key", { name: sub.name })) : inLang(q.messages, q.message);
  tt.append(el("span", "n", label));
  // a key, and a question the plugin marks "password" (a token, #1982),
  // are typed unseen
  const inp = input(flow.value || "", key ? (way.placeholder || "") : (q.placeholder || ""), key || q.type === "password" ? "password" : "text");
  inp.setAttribute("aria-label", label);
  inp.autocomplete = "off";
  inp.disabled = !!flow.busy;
  const go = el("button", "text primary", t(key ? "Sign in" : "Next"));
  go.type = "submit";
  go.disabled = !!flow.busy;
  inp.onkeydown = (e) => e.stopPropagation();
  const submit = (e) => {
    e.preventDefault();
    if (signing !== flow || flow.busy) return;
    if (key) pluginKey(sub, inp.value);
    else pluginAnswer(sub, inp.value);
  };
  form.onsubmit = submit;
  go.onclick = submit;
  form.append(inp, go);
  tt.append(form, why);
  box.append(close);
  setTimeout(() => { if (inp.isConnected && !inp.disabled) inp.focus(NO_SCROLL); });
  return box;
}

function cancelSignIn() {
  stopSignIn();
  if (signing?.behind) api("signin/" + signing.behind + "/cancel", {}).catch(() => {});
  signing = null;
  renderProviders();
}

// A sign-in goes through its account's proxy (#1663); another can be
// picked. proxyShown hides the name and password.
function proxyShown(u) {
  if (String(u || "").startsWith("@")) return savedProxyName(u);
  return String(u || "").replace(/^([a-z][a-z0-9+.-]*:\/\/)[^@/]*@/i, "$1");
}
function proxyName(v) {
  return !v ? t("Global proxy") : v === "direct" ? t("Direct") : proxyShown(v);
}

// signInThrough: the sign-in under way started again through proxy v.
function signInThrough(sub, v) {
  const f = signing;
  const o = { user: f?.forUser, proxy: v };
  if (!sub.plugin) return startSignIn(sub.agent, f?.site, o); // which ends this one
  if (f?.id && signingOpen()) api("signin/" + f.id + "/cancel", {}).catch(() => {});
  startPluginSignIn(sub, f?.method, f?.inputs || {}, o);
}

// signInProxyChoices: global, none, the subscription's, its accounts', or
// typed; no global while the subscription has its own and accounts.
function signInProxyChoices(sub) {
  const p = providers?.providers?.find((x) => x.account?.agent === sub.agent);
  const own = (p?.proxy || "").trim();
  const me = String(signing.forUser || "").trim().toLowerCase();
  const others = (p?.account?.logins || []).some((l) => String(l.user || "").trim().toLowerCase() !== me);
  const opts = [];
  const seen = new Set(["", "direct"]);
  const add = (v, note) => {
    if (seen.has(v)) return;
    seen.add(v);
    opts.push({ v, name: proxyShown(v), literalName: true, note });
  };
  if (!own || own === "direct" || !others) opts.push({ v: "", name: "Global proxy", note: "Follows the proxy in Settings" });
  opts.push({ v: "direct", name: "Direct", note: "Through no proxy" });
  if (own) add(own, t("{name}'s proxy", { name: sub.name }));
  for (const [u, v] of Object.entries(p?.accountProxies || {})) add((v || "").trim(), t("{user}'s proxy", { user: u }));
  for (const x of savedProxyList()) add("@" + x.id, "");
  if (signing.proxy) add(signing.proxy, "");
  opts.push({ v: "\x01", name: "Custom…", note: "http://, https:// or socks5://" });
  return opts;
}

// signInProxyLink: the proxy the sign-in goes through, a link that picks
// another.
function signInProxyLink(sub) {
  const b = el("button", "link via", t("Proxy: {proxy}", { proxy: proxyName(signing.proxy) }));
  // the whole address too, which a narrow sheet cuts short
  b.title = proxyName(signing.proxy) + "\n" + t("The sign-in goes through this proxy, as the account's requests will. One picked here is kept as the account's.");
  menuOpener(b);
  b.onclick = (e) => {
    e.stopPropagation();
    const flow = signing;
    openProtoMenu(b, signInProxyChoices(sub), flow.askProxy ? "\x01" : flow.proxy || "", (v) => {
      if (signing !== flow) return;
      if (v === "\x01") { flow.askProxy = true; return renderProviders(); }
      if (v === (flow.proxy || "") && !flow.askProxy) return;
      signInThrough(sub, v);
    }, "Sign in through");
  };
  return b;
}

// signInProxyForm: a proxy typed in to sign in through.
function signInProxyForm(sub) {
  const flow = signing;
  const form = el("form", "callback-form proxy-ask");
  const label = t("Proxy");
  const inp = input(flow.customProxy || "", "http://127.0.0.1:7890");
  inp.setAttribute("aria-label", label);
  inp.autocomplete = "off";
  inp.onkeydown = (e) => e.stopPropagation();
  const go = el("button", "text primary", t("Sign in through it"));
  go.type = "submit";
  go.disabled = !inp.value.trim();
  const login = proxyLoginRow(inp, (v) => { flow.customProxy = v; }, () => { go.disabled = !inp.value.trim(); });
  // the fields' keys stay out of the sheet's, as the address's are
  for (const f of login.querySelectorAll("input")) f.onkeydown = inp.onkeydown;
  const submit = (e) => {
    e.preventDefault();
    const v = (flow.customProxy || "").trim();
    if (signing !== flow || !v) return;
    signInThrough(sub, v);
  };
  form.onsubmit = submit;
  go.onclick = submit;
  form.append(inp, go, login);
  setTimeout(() => { if (inp.isConnected) inp.focus(NO_SCROLL); });
  return form;
}

async function startExport(agent) {
  try { await loadAsset("acctexport.js"); } catch (err) { return statusErr(err); }
  stopSignIn();
  signing = { agent, state: "export", format: "sub2api", off: new Set() };
  renderProviders();
}

// dropSigningIn: an editor closing leaves no sign-in waiting (#526); an
// import being read finishes.
function dropSigningIn(id) {
  const p = typeof id === "string" && providers?.providers?.find((x) => x.id === id);
  if (!p?.account || !signing || signing.agent !== p.account.agent || signing.state === "importing") return;
  if (signing.id) api("signin/" + signing.id + "/cancel", {}).catch(() => {});
  signing = null;
}

// renderSigning: where a sign-in stands, in place of the button that
// started it — waiting on the browser, or what went wrong.
// ChatGPT's other way in: the browser's, or a code on its device page (codex_device_signin.go)
function codexWay(sub, device, o) {
  const b = el("button", "link codex-way", device ? t("Sign in in the browser instead") : t("Sign in with a code instead"));
  b.dataset.way = device ? "browser" : "device";
  if (!device) b.title = t("For magpie on a server or in Docker: enter a code on ChatGPT's page, with no address to copy back");
  b.onclick = () => startSignIn(sub.agent, b.dataset.way, o);
  return b;
}
function renderSigning(sub) {
  const box = el("div", "signing" + (signing.state === "failed" ? " failed" : ""));
  const tt = el("span", "tt");
  if (signing.state === "export") return magpieCore.accountExportSheet(sub);
  if (signing.state === "import" || signing.state === "importing" || signing.state === "imported") return renderLoginImport(sub);
  if (signing.state === "method" || signing.state === "prompt" || signing.state === "key") return renderPluginAsk(sub);
  if (signing.state === "failed") {
    box.append(el("span", "mark", "!"));
    tt.append(el("span", "n", t("Sign-in didn't finish")), el("span", "s", signing.error || ""));
    box.append(tt);
    const again = el("button", "text primary", t("Try again"));
    const o = { user: signing.forUser, proxy: signing.picked };
    again.onclick = () => sub.plugin ? startPluginSignIn(sub, signing.method, signing.inputs || {}, o) : startSignIn(sub.agent, signing.site, o);
    const close = el("button", "text", t("Cancel"));
    close.onclick = cancelSignIn;
    const acts = el("span", "acts");
    if (sub.agent === "codex" && !sub.plugin && signing.site === "device") acts.append(codexWay(sub, true, o));
    acts.append(signInProxyLink(sub));
    tt.append(acts);
    if (signing.askProxy) tt.append(signInProxyForm(sub));
    box.append(close, again);
    return box;
  }
  box.append(el("span", "spinner"));
  if (signing.state === "installing") {
    tt.append(el("span", "n", t("Installing {cli}…", { cli: signing.installing })),
      el("span", "s", t("{name} is used through its own CLI, which isn't on this computer yet. magpie is installing it with the official installer; the sign-in page opens as soon as it's done.", { name: sub.name })));
    box.append(tt);
    const x = el("button", "text", t("Cancel"));
    x.onclick = cancelSignIn;
    box.append(x);
    return box;
  }
  tt.append(el("span", "n", t("Finish signing in to {name} in your browser", { name: sub.name })),
    el("span", "s", signing.state === "starting" ? t("Starting the sign-in…")
      : signing.linkOnly && !signing.opened ? t("magpie didn't open the sign-in page, as set in Settings. Copy the link below into the browser you sign in with.")
      : signing.openError === openBlocked ? t("Your browser blocked the sign-in page from opening. Open it with Open again below, or copy the link into a browser.")
      : signing.openError ? t("magpie couldn't open your browser: {error}. Open the sign-in link below in a browser yourself.", { error: signing.openError })
      : sub.plugin ? (signing.instructions || (signing.pasteCode ? t("magpie opened the sign-in page. Paste the code it shows below.") : t("magpie opened the sign-in page. The account shows up here as soon as you're done.")))
      : signing.pasteCode ? t("magpie opened the sign-in page. Paste the code it shows below.")
      : signing.code && sub.agent === "codex" ? t("magpie opened ChatGPT's device page. Enter this code there; the account shows up here as soon as you're done.")
      : t("magpie opened the sign-in page. The account shows up here as soon as you're done.")));
  // "as set in Settings" leads there: Privacy's Sign-in pages
  if (signing.state !== "starting" && signing.linkOnly && !signing.opened) {
    const go = el("button", "text", t("Settings") + " ›");
    go.type = "button";
    go.onclick = (e) => openSettingsAt(e, "privacy", "#signInOpenRow");
    tt.lastChild.append(" ", go);
  }
  if (signing.code) {
    const code = el("span", "devcode");
    code.append(el("code", "", signing.code), copyBtn(signing.code, t("Code")));
    tt.append(code);
  }
  box.append(tt);
  if (signing.url) {
    // the link, to copy into another browser or profile
    const link = el("span", "signlink");
    const u = el("code", "", signing.url);
    u.title = t("Open it in another browser or profile: copy it there");
    const cp = copyBtn(signing.url, t("Sign-in link"));
    cp.title = t("Copy link");
    const acts = el("span", "acts");
    const open = el("button", "link", signing.linkOnly && !signing.opened ? t("Open in browser") : t("Open again"));
    // one that fails says why, where "magpie opened the sign-in page" was (#2043)
    // a poll may have put a fresh copy of the same sign-in in its place
    const flow = signing;
    const same = () => signing && signing.id === flow.id && signing.agent === flow.agent;
    open.onclick = () => api("open", { url: flow.url }).then(() => {
      if (same() && signing.openError) { signing = { ...signing, openError: "" }; renderProviders(); }
    }, (e) => {
      if (same()) { signing = { ...signing, openError: e.message }; renderProviders(); }
    });
    // Copy link, then Open to its right: a sign-in kept to its link is
    // copied into a private window or another profile, or opened here
    link.append(u, cp, open);
    tt.append(link);
    acts.append(signInProxyLink(sub));
    tt.append(acts);
    if (signing.askProxy) tt.append(signInProxyForm(sub));
  } else if (signing.state === "waiting") {
    // a sign-in run by the vendor's CLI, no page of magpie's to show
    tt.append(el("span", "acts", signInProxyLink(sub)));
    if (signing.askProxy) tt.append(signInProxyForm(sub));
  }
  if (signing.pasteCallback || signing.pasteCode || signing.pasteKey) {
    const flow = signing;
    const what = flow.pasteCode ? t("Code") : flow.pasteKey ? t("API key") : t("Callback URL");
    if (flow.pasteKey) {
      // Command Code's page posts its key to magpie unseen: a browser that
      // can't reach magpie (Docker) has no address to paste, so a key made
      // on the keys page finishes it, as Command Code's CLI takes one
      const s = el("span", "s", t("If the page can't reach magpie (it runs on a server or in Docker), make an API key on {name}'s keys page and paste it here.", { name: sub.name }) + " ");
      if (flow.keysURL) {
        const keys = el("button", "link", t("Open the keys page"));
        keys.onclick = () => api("open", { url: flow.keysURL }).catch(() => {});
        s.append(keys);
      }
      tt.append(s);
    } else if (flow.callbackBlocked) {
      // the port the page sends the browser back to couldn't be opened, so
      // only the pasted address finishes this sign-in (#1782)
      tt.append(el("span", "s port-blocked", flow.callbackBlocked === "reserved"
        ? t("The system reserved sign-in callback port {port}. The final browser page may not load. Copy its whole address and paste it here.", { port: flow.callbackPort })
        : t("Another program has port {port}, where the sign-in comes back, so the page the browser ends on won't finish the sign-in. Copy its whole address and paste it here.", { port: flow.callbackPort })));
    } else if (!flow.pasteCode) tt.append(el("span", "s", t("If the page the browser ends on won't load (magpie runs on a server or in Docker), copy its whole address and paste it here.")));
    const form = el("form", "callback-form");
    const url = input(flow.callbackURL || "", what, flow.pasteKey ? "password" : "text");
    url.setAttribute("aria-label", what);
    url.autocomplete = "off";
    url.disabled = !!flow.callbackSubmitted || !!flow.callbackSubmitting;
    const submit = el("button", "text primary", t("Finish sign-in"));
    submit.type = "submit";
    submit.disabled = url.disabled || !url.value.trim();
    const why = el("span", "s why", flow.callbackError || "");
    url.oninput = () => { flow.callbackURL = url.value; submit.disabled = !!flow.callbackSubmitted || !!flow.callbackSubmitting || !url.value.trim(); };
    const finish = async (e) => {
      e.preventDefault();
      if (flow.callbackSubmitted || flow.callbackSubmitting || signing !== flow) return;
      flow.callbackSubmitting = true;
      submit.disabled = true;
      url.disabled = true;
      why.textContent = "";
      try {
        await api("signin/" + flow.id + "/callback", { url: url.value });
        flow.callbackSubmitted = true;
        url.disabled = true;
      } catch (err) {
        if (signing !== flow) return;
        flow.callbackError = why.textContent = err.message;
        url.disabled = false;
        submit.disabled = !url.value.trim();
      } finally {
        flow.callbackSubmitting = false;
      }
    };
    form.onsubmit = finish;
    submit.onclick = finish;
    form.append(url, submit);
    tt.append(form, why);
  }
  // the row of other ways, made when the first one goes in
  const acts = () => tt.querySelector(".acts") || tt.appendChild(el("span", "acts"));
  const keyWay = sub.plugin && signing.method != null && !signing.pasteCode && !signing.pasteKey && signing.state === "waiting"
    ? (sub.plugin.methods || []).findIndex((m) => m.type === "api") : -1;
  if (keyWay >= 0 && keyWay !== signing.method) {
    const k = el("button", "link", t("Use an API key instead"));
    k.title = t("If the page can't reach magpie (it runs on a server or in Docker)");
    k.onclick = () => {
      stopSignIn();
      startPluginSignIn(sub, keyWay);
    };
    acts().append(k);
  }
  const others = sub.plugin && signing.state === "waiting"
    && sub.plugin.methods.some((_, i) => i !== signing.method && i !== keyWay);
  if (others) {
    const other = el("button", "link other-ways", t("Other ways to sign in…"));
    other.onclick = () => {
      stopSignIn();
      signing = { agent: sub.agent, state: "method", forUser: signing.forUser, picked: signing.picked };
      renderProviders();
    };
    acts().append(other);
  }
  if (sub.agent === "codex" && !sub.plugin && signing.state === "waiting")
    acts().append(codexWay(sub, signing.site === "device", { user: signing.forUser, proxy: signing.picked }));
  if (sub.importable) {
    // an account another tool is signed in to comes in from its file
    const imp = el("button", "link", importSay(sub.agent).instead || t("Import from a file instead…"));
    imp.title = importSay(sub.agent).from;
    imp.onclick = () => startImport(sub.agent);
    acts().append(imp);
  }
  // the one way to put it away (#526): a Close beside Open again did what
  // this does, two buttons for one thing
  const x = el("button", "text", t("Cancel"));
  x.title = t("Stop waiting for this sign-in");
  x.onclick = cancelSignIn;
  box.append(x);
  return box;
}

// The backend returns the native key/login order and the new First account.
// Do not keep a second display order that can disagree with routing.
let accountArranging = false, accountSaving = false, accountRenderPending = false;
function accountArrangementDone() {
  accountArranging = false;
  if (accountRenderPending) { accountRenderPending = false; renderProviders(); }
}
function arrangeAccountRows(list, p) {
  const rows = [...list.children].filter((r) => r.dataset.accountId);
  if (rows.length < 2) return;
  list.classList.add("reorderable");
  const move = async (row, to) => {
    const current = [...list.children].filter((r) => r.dataset.accountId);
    const from = current.indexOf(row);
    if (accountSaving || to < 0 || to >= current.length || to === from) return;
    accountSaving = accountArranging = true;
    list.setAttribute("aria-busy", "true");
    const before = [...list.children];
    const focus = document.activeElement === row;
    list.insertBefore(row, to > from ? current[to].nextSibling : current[to]);
    current.splice(to, 0, ...current.splice(from, 1));
    if (focus) row.focus(NO_SCROLL);
    let order = current.map((r) => r.dataset.accountId);
    // a folded list (keyFold) sends every key: the shown ones take the
    // places they had among them, the others stay where they were
    if (list.accountOrder) {
      const shown = new Set(order), next = [...order];
      order = list.accountOrder.map((id) => (shown.has(id) ? next.shift() : id));
    }
    try {
      providers = await api("provider/arrange", { id: p.id, accountOrder: order });
      accountRenderPending = true;
      status(t("Account order saved"), "ok");
    } catch (e) {
      list.replaceChildren(...before);
      // A failed account switch can still have refreshed the agent's sign-in.
      // Reconcile with the backend rather than claiming a local rollback undid it.
      try { providers = await api("providers"); } catch (_) { /* keep the last known list */ }
      accountRenderPending = true;
      statusErr(e);
    } finally {
      accountSaving = false;
      list.removeAttribute("aria-busy");
      accountArrangementDone();
      if (focus) document.querySelector(`.accts [data-account-id="${CSS.escape(row.dataset.accountId)}"]`)?.focus(NO_SCROLL);
    }
  };
  for (const row of rows) {
    row.tabIndex = 0;
    row.setAttribute("role", "group");
    row.setAttribute("aria-label", row.querySelector(".n").textContent + " · " + t("Drag to reorder · Alt+↑/↓ to move"));
    row.title = t("Drag to reorder · Alt+↑/↓ to move");
    row.addEventListener("click", (e) => {
      if (row.dataset.dragged) { e.preventDefault(); e.stopImmediatePropagation(); }
    }, true);
    row.onkeydown = (e) => {
      if (e.target !== row || !e.altKey || !["ArrowUp", "ArrowDown"].includes(e.key) || accountArranging) return;
      e.preventDefault(); e.stopPropagation();
      const current = [...list.children].filter((r) => r.dataset.accountId);
      move(row, current.indexOf(row) + (e.key === "ArrowUp" ? -1 : 1));
    };
    row.onpointerdown = (e) => {
      if (accountArranging || e.target.closest("input, textarea, select, a, [contenteditable=true], button:not(.rename)")) return;
      // Text selection is native; drag the row's background/empty space instead.
      if (e.target.closest(".n:not(button), .plan, .aq, .acct-models")) return;
      const current = [...list.children].filter((r) => r.dataset.accountId);
      accountArranging = dragRows(e, row, row, list, current, (to) => move(row, to), () => {},
        () => { if (!accountSaving) accountArrangementDone(); });
    };
  }
}

// renderAccounts: an agent's accounts, first on top; the gateway moves to the next ticked one out of quota
// forgetOwnTitle: what Remove does to the agent's own sign-in, which magpie
// only reads — it is hidden, and shows again when the agent signs in anew.
function forgetOwnTitle(a) {
  return t("magpie stops showing and using {agent}'s own sign-in; its files are left as they are, and it shows again when {agent} signs in anew", { agent: a.agentName });
}

// keptLogin: the account Codex or Claude Code is kept signed in to in
// place of the first (#524), "" when none or switch-only (#1907)
function keptLogin(p) {
  const a = p?.account;
  if (!a || a.agent !== "codex" || !p.keepLogin || p.switchOnly || !p.keepLoginAs) return "";
  const as = p.keepLoginAs.toLowerCase();
  return (a.logins || []).find((l) => (l.user || "").toLowerCase() === as)?.user || "";
}

// loginsInOrder: an agent's accounts as its provider lists them and the
// gateway tries them, the one it is signed in to first — unless it is
// kept signed in to one of the user's choosing (p given), when the order
// is the accounts' own
function loginsInOrder(a, p) {
  const ls = a.logins?.length ? [...a.logins] : [{ user: a.user, plan: a.plan, active: true, on: true }];
  if (p && keptLogin(p)) return ls;
  return ls.sort((x, y) => (y.active ? 1 : 0) - (x.active ? 1 : 0));
}

// the editor's First, and its Make first or Use (putFirst), which the
// panel's Usage tab shares
function firstLogin(a, p) {
  const ls = loginsInOrder(a, p);
  return keptLogin(p) ? ls.find((l) => (l.active || l.on) && !l.paused && !l.lapsed)?.user : ls.find((l) => l.active)?.user;
}

function byQuotaOf(p, r = p?.routing || "") {
  return p?.account && ["", "usage", "pace"].includes(r) ? ROUTINGS.find(([id]) => id === r)?.[1] : "";
}
function firstNoteOf(p, user) {
  return t("{user} is first in the order; {routing} still goes by each account's quota, so the order only settles ties. In order uses the first first.", { user, routing: t(byQuotaOf(p)) });
}

function putFirst(a, p, l) {
  const sub = subOf(a.agent), byQuota = byQuotaOf(p), on = !l.paused && (l.active || l.on);
  if (keptLogin(p)) {
    const ls = loginsInOrder(a, p);
    return accountAction("provider/arrange", { id: p.id, accountOrder: [l.user, ...ls.filter((x) => x !== l).map((x) => x.user)] }, byQuota ? firstNoteOf(p, l.user) : t("The gateway now uses {user} first", { user: l.user }));
  }
  return accountAction("login/switch", { agent: a.agent, user: l.user }, on && byQuota ? (sub?.own ? "" : t("{agent} is now signed in as {user}", { agent: a.agentName, user: l.user }) + " ") + firstNoteOf(p, l.user) : sub?.own ? t("The gateway now uses {user} first", { user: l.user }) : t("{agent} is now signed in as {user}", { agent: a.agentName, user: l.user }));
}

function renderAccounts(a, p) {
  const sub = subOf(a.agent);
  const list = el("div", "accts");
  const ls = loginsInOrder(a, p);
  if (p) list.dataset.provider = p.id, list.classList.toggle("weighted", (draft?.routing ?? (p.routing || "")) === "weight");
  // refused by its vendor (#1363, #1793): Sign in again and Remove
  const signedOut = (l) => (sub?.plugin ? !!l.lapsed || SIGN_IN_GONE.test(quota?.[l.user]?.error || "") : SIGN_IN_GONE.test(l.lapsed || ""));
  const several = ls.filter((l) => ((l.active && !l.paused) || l.on)).length > 1;
  // each one's weight (provider.AccountWeights), for its share
  const isOn = (l) => !l.paused && (l.active || l.on), wOf = (l) => Math.max(p?.accountWeights?.[String(l.user).toLowerCase()] || 0, 1), weights = ls.filter(isOn).reduce((n, l) => n + wOf(l), 0);
  // kept signed in to one (#524): the first is the order's
  const kept = keptLogin(p);
  const firstUser = firstLogin(a, p);
  const byQuota = byQuotaOf(p);
  const makeFirst = (l) => {
    const b = el("button", "text", t("Make first"));
    b.title = byQuota ? firstNoteOf(p, l.user) : t("The gateway uses this account first; {agent} stays signed in to {user}", { agent: a.agentName, user: kept });
    b.onclick = () => { b.classList.add("busy"); putFirst(a, p, l); };
    return b;
  };
  // pausable while another is on (#263)
  const pausable = a.agent === "codex" && ls.some((l) => !l.active && l.on);
  const quota = loginUsageOf(a.agent);
  // signed out while spent, back once it has room (#408)
  const back = ls.find((l) => l.returns && !l.active);
  for (const l of ls) {
    const on = isOn(l);
    const row = el("div", "acc" + (on ? " in-use" : " off") + (l.user === justAdded ? " new" : ""));
    // its Remove, titled as given; true: the own account's, else the plain one
    const forgetOf = (title) => {
      const f = el("button", "text quiet", t("Remove"));
      if (title) f.title = title !== true ? title : l.own ? forgetOwnTitle(a) : t("magpie forgets this account's sign-in; the account itself is untouched");
      f.onclick = () => accountAction("login/forget", { agent: a.agent, user: l.user }, t("{user} removed", { user: l.user }));
      return f;
    };
    row.dataset.accountId = l.user;
    const dot = el("button", "dot tick");
    if (on) dot.append(svg(CHECK, 10, 2.2));
    if (l.active && (pausable || l.paused)) {
      dot.title = l.paused ? t("Resume: the gateway uses this account first again") : t("Pause: the gateway uses the other accounts, {agent} stays signed in to this one", { agent: a.agentName });
      dot.onclick = () => accountAction("login/" + (l.paused ? "on" : "off"), { agent: a.agent, user: l.user });
    } else if (l.active && sub?.own && several) {
      dot.title = t("Stop using this account; the next ticked one is used first");
      dot.onclick = () => accountAction("login/off", { agent: a.agent, user: l.user });
    } else if (l.active) {
      dot.title = sub?.own ? t("The gateway uses this account first; tick another to stop using it") : t("{agent} is signed in to this account", { agent: a.agentName });
      dot.classList.add("fixed");
    } else {
      dot.title = on ? t("Stop using this account") : t("Use this account too");
      dot.onclick = () => accountAction("login/" + (on ? "off" : "on"), { agent: a.agent, user: l.user });
    }
    // one line, First or Make first at its right end (the owner, 10-29)
    const line = el("div", "acc-line");
    row.append(line);
    line.append(dot, accountNameButton(p, l.user), planChip(accountPlan({ agent: a.agent, plugin: a.plugin, plan: l.plan })));
    if (p && on && several) line.append(keyWeight(p, { name: l.user }, wOf(l), weights, "provider/accountweight", { id: p.id, account: l.user }));
    // its own models (#474), when there is another account to send the rest to
    const [amPill, amBox] = ls.length > 1 || accountModelsOf(p, l.user).length ? accountModels(p, l.user, false, l.user) : [];
    // what is set shows on it; the rest waits under ⋯ on a line below
    const tools = el("div", "acc-tools");
    const pill = (x) => (x.classList.contains("set") ? line : tools).append(x);
    if (amPill) pill(amPill);
    // its usage cap: the share of each window it is used to at most
    const cap = accountCapOf(p, l.user);
    // alone, the cap holds back only magpie's (𝕏 on Discord); Codex
    // connected, or failing over through magpie, sends its own turns to
    // the gateway, which holds a lone capped account there and goes on to
    // the fallbacks (not_4O4 on X)
    const direct = l.active && !several && a.agent === "codex" && !state.agents?.some((x) => x.id === "codex" && (x.wired || x.failover)) ? a.agentName : "";
    if (p) pill(accountCapPill(p, l.user, cap, direct));
    // and each window's own, set on its meter (willz on Discord)
    const capFor = (w) => windowCapOf(p, l.user, w);
    // how many requests it has out at once, and waiting (#892)
    if (p) pill(laneLimitPill(p, l.user, p.id + "@" + String(l.user).toLowerCase(), l.user));
    // its credits, as on its Usage card (jojonas_xyz on X)
    if (a.agent === "codex" && !sub?.plugin) {
      const c = creditsRow({ provider: "codex", user: l.user }, "acc-credits");
      if (c) tools.append(c);
    }
    if (a.agent === "codex" && !sub?.plugin && !l.active && (l.accessOnly || !l.lapsed)) {
      const [ao, cb] = tick(t("Access token only"), !!l.accessOnly);
      ao.classList.add("acc-access-only");
      ao.title = t("magpie never renews this sign-in, so another computer signed in to it stays signed in. Once its access token expires, import it again.");
      cb.onchange = () => accountAction("login/" + (cb.checked ? "access-only" : "renewed"), { agent: a.agent, user: l.user });
      (l.accessOnly ? line : tools).append(ao);
    }
    const held = capHeldOf(quota?.[l.user], capFor);
    if (held) line.append(capHeldNote(held, held.cap, several, direct, !p?.capStop && p?.fallback?.length));
    line.append(el("span", "grow"));
    if (l.accessOnly && l.lapsed) {
      row.classList.add("signed-out");
      line.append(el("span", "using", t("Access expired")));
      const again = el("button", "text", t("Import again"));
      again.onclick = () => startImport(a.agent, true);
      line.append(again, forgetOf(true));
    } else if (signedOut(l)) {
      row.classList.add("signed-out");
      line.append(el("span", "using", t("Sign-in required")));
      const again = el("button", "text", t("Sign in again"));
      again.onclick = () => startSignIn(a.agent, undefined, { user: l.user });
      line.append(again, forgetOf(true));
    } else if (l.active && kept && l.user !== firstUser) {
      // signed in to, kept so, and tried at its place in the order
      const signed = el("span", "using", l.paused ? t("Paused") : t("Signed in"));
      signed.title = t("{agent} is kept signed in to this account; requests through magpie go to the accounts in their order", { agent: a.agentName });
      line.append(signed);
      if (on) line.append(makeFirst(l));
    } else if (l.active) {
      const using = el("span", "using", l.paused ? t("Paused") : back ? t("First for now") : several ? t("First") : t("In use"));
      if (back && !l.paused) using.title = t("{user} was nearly used up, so magpie signed {agent} in to this one; it goes back to {user} once that has room again", { user: back.user, agent: a.agentName });
      line.append(using);
      if (l.own) {
        line.append(forgetOf(l.own));
      } else if (a.agent === "codex" && ls.length === 1) {
        // Codex's only account: signed out, as codex logout does
        const out = el("button", "text quiet", t("Sign out"));
        out.title = t("Signs Codex out of this account, as codex logout does");
        out.onclick = () => askSignOutLogin(a, l);
        line.append(out);
      } else if (a.agent === "codex") {
        // switched to another first, then removed (ForgetLogin, #4532)
        line.append(forgetOf(t("{agent} is signed in to another of its accounts, and magpie forgets this one; the account itself is untouched", { agent: a.agentName })));
      }
    } else {
      const forget = forgetOf(true);
      if (l === back) {
        const again = el("span", "using", t("First again once it has room"));
        again.title = t("magpie signs {agent} back in to this account once it has room again", { agent: a.agentName }) + (a.agent === "codex" ? " " + t("To spend its credits first: ⋯ › Use credits › Before moving to another account.") : "");
        line.append(again);
      }
      if (kept) {
        // Make first is the order's; the sign-in stays where it is
        line.append(forget);
        if (l.user === firstUser) line.append(el("span", "using", t("First")));
        else if (on) line.append(makeFirst(l));
      } else if (l.accessOnly) {
        const only = el("span", "using", t("magpie only"));
        only.title = t("Kept access token only: requests through magpie use it until it expires; Codex itself isn't signed in to it, as Codex would renew it");
        line.append(forget, only);
      } else {
        const use = el("button", "text", on ? t("Make first") : t("Use"));
        use.title = on && byQuota ? firstNoteOf(p, l.user) : sub?.own ? t("The gateway uses this account first") : t("Sign {agent} in to this account", { agent: a.agentName });
        use.onclick = () => { use.classList.add("busy"); putFirst(a, p, l); };
        line.append(forget, use);
      }
    }
    if (quota && !l.lapsed) line.querySelector(".plan").after(accountRefresh(a.agent, p, l.user));
    const aq = accountQuota(l.lapsed ? { [l.user]: { error: t(l.lapsed) } } : quota, l.user, capFor, p ? (m, w) => windowCapMeter(m, p, l.user, w) : null, a.agent);
    // its plan's end, under its line (danzi002)
    if (l.until) aq.append(Object.assign(planSpan({ until: l.until }), { className: "aq-until" }));
    // Check in now (xwoffice_91592)
    const ci = !l.lapsed && quota?.[l.user];
    if (ci?.checkinKey && checkinDue(ci)) {
      const s = el("span"), f = () => magpieCore.ciAcctFill(s, ci, a.agent, l.user);
      aq.append(s);
      magpieCore.ciAcctFill ? f() : loadAsset("checkinnow.js").then(f, () => {});
    }
    row.append(aq);
    row.classList.add("with-aq"); // not :has(.aq), which Safari 15.0 lacks (#220)
    if (p) row.append(...accountRestLines(p, l.user)); // maxleebeta on Discord
    // Remove goes under ⋯ too, but beside Sign in again while signed out
    if (!row.classList.contains("signed-out")) tools.append(...line.querySelectorAll(":scope > .text.quiet"));
    if (tools.childElementCount) {
      const key = (p?.id || a.agent) + "@" + String(l.user).toLowerCase(), more = el("button", "acc-more");
      more.type = "button";
      more.append(svg(DOTS, 14, 2.4));
      more.title = t("Settings for {user}", { user: l.user });
      more.setAttribute("aria-label", more.title);
      const shown = (v) => { row.classList.toggle("tools-open", v); more.setAttribute("aria-expanded", v); v ? accountToolsOpen.add(key) : accountToolsOpen.delete(key); };
      shown(accountToolsOpen.has(key) || !!amBox);
      more.onclick = () => shown(!row.classList.contains("tools-open"));
      line.querySelector(".grow").after(more);
      row.append(tools);
    }
    if (amBox) row.append(amBox);
    list.append(row);
  }
  // the owner, 11-11; off: the account kept (#524)
  if (a.agent === "codex" && several && p) {
    const box = el("div", "auto-switch"), on = !!p.switchOnly || !p.keepLogin;
    const head = el("label", "as-head");
    const name = el("span", "as-name", t("Switch {agent}'s account automatically", { agent: a.agentName }));
    const sw = libSwitch("use-credits", on, name.textContent);
    if (p.switchOnly) {
      sw.disabled = true;
      sw.title = t("Always on while magpie only switches {agent}'s sign-in", { agent: a.agentName });
    }
    head.append(name, sw);
    box.append(head);
    loadAsset("autoswitchtip.js").then(() => magpieCore.autoSwitchTip(box, head, p), () => {});
    let keepAs = kept;
    const post = (keepLogin) => {
      const body = { id: p.id, keepLogin };
      if (keepLogin && keepAs) body.keepLoginAs = keepAs;
      accountAction("provider/keeplogin", body, !keepLogin ? t("magpie moves {agent} to an account with room again", { agent: a.agentName })
        : keepAs ? t("{agent} stays signed in to {user}", { agent: a.agentName, user: keepAs }) : t("{agent} stays signed in to the first account", { agent: a.agentName }));
    };
    sw.onclick = () => { sw.disabled = true; post(on); };
    if (on) {
      const say = signInMovesLine(p, a.agentName);
      if (say) box.append(el("div", "sign-in-moves", say));
    } else {
      const opts = [{ v: "", name: t("the first account"), note: "", literalName: true }];
      for (const l of ls) if (!l.lapsed && !l.accessOnly) opts.push({ v: l.user, name: l.user, note: "", literalName: true });
      const as = el("button", "sess-pick keep-as" + (keepAs ? " set" : ""));
      as.type = "button";
      as.title = t("The account {agent} stays signed in to", { agent: a.agentName });
      as.dataset.value = keepAs;
      menuOf(as);
      as.append(el("span", "", keepAs || t("the first account")), svg(CHEV, 11, 1.6));
      as.onclick = (e) => {
        e.stopPropagation();
        if (as.classList.contains("open")) return closeProtoMenu();
        openProtoMenu(as, opts, keepAs, (v) => {
          if (v === keepAs) return;
          keepAs = v;
          as.dataset.value = v;
          as.classList.toggle("set", !!v);
          as.firstChild.textContent = v || t("the first account");
          post(true);
        }, "Account to stay signed in to", "sess-menu");
      };
      const keepRow = el("div", "as-keep");
      keepRow.append(el("span", "", t("Keep {agent} signed in to", { agent: a.agentName })), as);
      box.append(keepRow);
    }
    list.append(box);
  }
  const cx = a.agent === "codex", ag = { agent: a.agentName };
  if (p && cx && several) {
    const [only, cb] = tick(t("Only switch {agent}'s sign-in", ag), p.switchOnly);
    const [tip, on, off] = [t("When an account is used up, magpie signs {agent} in to the next one, and requests go straight to OpenAI. Open {agent} sessions keep their account until reopened.", ag), t("magpie only switches {agent}'s sign-in; its requests go straight to OpenAI", ag), t("A connected {agent} fails over to your other accounts through magpie again", ag)];
    only.title = tip;
    cb.onchange = () => accountAction("provider/switchonly", { id: p.id, switchOnly: cb.checked }, cb.checked ? on : off);
    list.append(el("div", "switch-only", only));
  }
  // how a pool ends at its caps (plugins#349)
  const capped = (l) => accountCapOf(p, l.user) || windowCapsOf(p, l.user);
  if (p && (ls.some(capped) || p.capStop || p.capCareful)) {
    const box = el("div", "pool-ends");
    for (const [k, say, tip] of [["capStop", "Don't go to fallbacks when every account is at its cap", "Off: once every account in use is at its cap, requests go on to this provider's fallbacks (other providers or keys). On: they get 429 and nothing else is tried."],
      ["capCareful", "Check usage again near a cap", "On: an account near its cap has its usage read again before a request. One whose usage can't be read is held."]]) {
      const [l, c] = tick(t(say), !!p[k]);
      l.title = t(tip);
      c.onchange = () => accountAction("provider/" + k.toLowerCase(), { id: p.id, [k]: c.checked }, t("Saved"));
      box.append(l);
    }
    const open = ls.filter((l) => !l.paused && (l.active || l.on) && !capped(l)).map((l) => l.user);
    if (open.length) box.append(el("span", "note", t("No cap on {users}: used to 100% of each window", { users: open.join(", ") })));
    list.append(box);
  }
  if (signing?.agent === a.agent) list.append(renderSigning(sub));
  else {
    list.append(addRow(t(sub.single && sub.plugin ? "Sign in again" : sub.single ? "Sign in to another {name} account" : "Add another {name} account", { name: sub.name }), () => startSignIn(a.agent)));
    if (sub.importable) {
      const imp = addRow(importSay(a.agent).row || t("Import accounts from a file…"), () => startImport(a.agent));
      imp.title = importSay(a.agent).from;
      list.append(imp);
    }
    // the link alone, to open where the account can sign in (Wing8Aqua on X)
    if (cx) list.append(addRow(t("Sign in on another computer…"), () => startSignIn(a.agent, undefined, { linkOnly: true })));
    // last of them, and no plus: it adds nothing (the owner, 11-12)
    if (sub.importable && a.agent === "codex") list.append(addRow(t("Export accounts to a file…"), () => startExport(a.agent), EXPORT_GLYPH));
  }
  arrangeAccountRows(list, p);
  return list;
}

// Accounts brought in from another tool's export: magpie checks each with
// the vendor and says what became of it. A sign-in waiting for its address
// is kept behind the import; that address pasted here finishes it.
function startImport(agent, accessOnly = false) {
  const behind = signingOpen() && signing.pasteCallback ? signing.id : signing?.behind;
  if (signingOpen() && signing.id !== behind) api("signin/" + signing.id + "/cancel", {}).catch(() => {});
  signing = { agent, state: "import", text: "", files: [], behind, accessOnly };
  renderProviders();
  document.querySelector(".signing.import textarea")?.focus();
}

async function runImport(agent) {
  const files = signing.files.map((f) => f.text);
  // each file's name, to say which one held no account (a result's file)
  const names = signing.files.map((f) => f.name);
  if (signing.text.trim()) { files.push(signing.text); names.push(t("The pasted text")); }
  if (!files.length) return;
  const behind = signing.behind, accessOnly = agent === "codex" && !!signing.accessOnly;
  signing = { agent, state: "importing", names, behind, accessOnly };
  renderProviders();
  try {
    const r = await api("signin/import", accessOnly ? { agent, files, accessOnly } : { agent, files });
    if (signing?.agent !== agent) return;
    providers = r.providers;
    const added = r.results.filter((x) => x.status === "added" || x.status === "updated");
    signing = { agent, state: "imported", results: r.results, names, behind };
    delete loginUsage[agent];
    const p = providers.providers.find((x) => x.account?.agent === agent);
    if (p && added.length) {
      editing = p.id; draft = null; adding = false; presetQuery = "";
      justAdded = added[0].user;
      setTimeout(() => { justAdded = ""; }, 2000);
    }
    renderProviders();
    const failed = r.results.filter((x) => x.status === "failed").length;
    status(t("{n} added, {m} not added", { n: added.length, m: failed }), added.length || !failed ? "ok" : "err");
    state = await api("state");
    renderAgents();
  } catch (e) {
    if (signing?.agent !== agent) return;
    signing = { agent, state: "import", text: "", files: [], error: e.message, behind, accessOnly };
    renderProviders();
  }
}

const importStatus = { added: "Added", updated: "Updated with this sign-in", exists: "Already in magpie", failed: "Not added" };

function renderLoginImport(sub) {
  const box = el("div", "signing import");
  const tt = el("span", "tt");
  if (signing.state === "importing") {
    box.append(el("span", "spinner"));
    const say = importSay(sub.agent);
    tt.append(el("span", "n", say.checking), el("span", "s", say.checks));
    box.append(tt);
    return box;
  }
  if (signing.state === "imported") {
    box.append(el("span", "mark", "✓"));
    tt.append(el("span", "n", t("Import finished")));
    const rs = el("span", "results");
    for (const r of signing.results || []) {
      const row = el("span", "res " + r.status);
      // a file that held no account is named, not passed over
      const who = r.user || (r.file && signing.names?.[r.file - 1]) || "";
      row.append(el("span", "u", who), el("span", "st", t(importStatus[r.status] || r.status)));
      if (r.error) { row.title = r.error; row.append(el("span", "why", r.error)); }
      rs.append(row);
    }
    tt.append(rs);
    box.append(tt);
    const done = el("button", "text", t("Done"));
    done.onclick = cancelSignIn;
    // the next batch is one click away, beside the last one's results,
    // rather than behind Done (#2131: several Antigravity exports in a row)
    const more = el("button", "text primary", t("Import more…"));
    more.onclick = () => startImport(sub.agent, signing.accessOnly);
    box.append(done, more);
    return box;
  }
  box.append(el("span", "mark", "↑"));
  const say = importSay(sub.agent);
  tt.append(el("span", "n", say.title || t("Import {name} accounts", { name: sub.name })), el("span", "s", say.intro));
  if (say.spent) {
    const spent = el("span", "s", signing.accessOnly ? say.kept : say.spent);
    tt.append(spent);
    if (say.kept) {
      const [ao, cb] = tick(t("Access token only"), !!signing.accessOnly);
      ao.classList.add("import-access-only");
      cb.onchange = () => { signing.accessOnly = cb.checked; spent.textContent = cb.checked ? say.kept : say.spent; };
      tt.append(ao);
    }
  }
  const area = el("textarea");
  area.rows = 3;
  area.spellcheck = false;
  area.autocomplete = "off";
  area.placeholder = t("…or paste it here");
  area.value = signing.text || "";
  const file = el("input");
  file.type = "file";
  file.multiple = true;
  file.accept = ".json,.txt,application/json,text/plain";
  file.hidden = true;
  const names = el("span", "fname", signing.files.map((f) => f.name).join(", "));
  const go = el("button", "text primary", t("Import"));
  const ready = () => { go.disabled = !(signing.files.length || signing.text.trim()); };
  area.oninput = () => { signing.text = area.value; ready(); };
  file.onchange = async () => {
    const picked = [];
    for (const f of file.files) {
      if (f.size > 4 << 20) { status(t("{name} is too big to be an export", { name: f.name }), "err"); continue; }
      picked.push({ name: f.name, text: await f.text() });
    }
    signing.files = picked;
    names.textContent = picked.map((f) => f.name).join(", ");
    ready();
  };
  const pick = el("button", "link", t("Choose files…"));
  pick.onclick = () => file.click();
  const acts = el("span", "acts");
  acts.append(pick, names, file);
  tt.append(acts, area);
  if (signing.error) tt.append(el("span", "s why", signing.error));
  box.append(tt);
  go.onclick = () => runImport(sub.agent);
  ready();
  const close = el("button", "text", t("Cancel"));
  close.onclick = cancelSignIn;
  box.append(close, go);
  return box;
}

// Each account's allowance loads on its own and fills the rows in.
const loginUsage = {}; // agent → { at, data: { user: quota }, loading }
function loginUsageOf(agent) {
  const u = (loginUsage[agent] ||= {});
  if (!u.loading && !(Date.now() - (u.at || 0) < 60000)) {
    u.loading = api("login/usage?agent=" + agent)
      .then((d) => { u.data = d || {}; }, () => { u.data = u.data || {}; })
      .finally(() => {
        u.at = Date.now(); u.loading = null;
        redrawAccounts(agent);
      });
  }
  return u.data;
}

// the readings in: the open editor's accounts drawn again, not the page
// and the editor around them (#5310); the focus kept on the same control
// of the same account (by its first class: a refresh pressed is busy), as
// the readings add controls before it
function redrawAccounts(agent) {
  const p = providers?.providers.find((p) => p.id === editing);
  if (p?.account?.agent !== agent || $(".editor .rename-in, .editor input:focus, .signing.import textarea:focus")) return;
  const old = !accountArranging && !providerArranging && $("#modal:not(.out) .editor .accts:not(.keys)");
  if (!old) return renderProviders(true);
  const f = document.activeElement, id = old.contains(f) && f.closest(".acc")?.dataset.accountId;
  const same = (l) => [...(l.querySelector(`[data-account-id="${CSS.escape(id)}"]`)?.getElementsByTagName(f.tagName) || [])].filter((x) => x.classList[0] == f.classList[0]);
  const at = id ? same(old).indexOf(f) : -1, list = renderAccounts(p.account, p), body = old.closest(".ebody"), top = body?.scrollTop;
  old.replaceWith(list);
  // the place kept, as a full draw keeps it: the focus taken out moved it (scroll anchoring)
  if (body) body.scrollTop = top;
  fieldInputs(list.parentElement.previousElementSibling, list);
  // given back, not pressed: what was pressed stays held where it was
  modalRefocus = true;
  same(list)[at]?.focus(NO_SCROLL);
  modalRefocus = false;
  holdModal();
}

// quotaError says why an allowance can't be read, the raw error in the tooltip.
// SIGN_IN_GONE: a read saying the sign-in is gone (signInGone)
const SIGN_IN_GONE = /sign-in has (expired|lapsed)|sign in again/i;
function quotaError(err, q) {
  if (/sign-in has expired/.test(err)) return t("Signed out — choose Sign in again on this account under Providers");
  // an account whose sign-in its vendor revoked (signin_revoked.go, #1793)
  if (/'s sign-in was revoked; sign in again$/.test(err)) return t("The vendor revoked this sign-in; sign in again");
  if (/no longer supported for Gemini Code Assist for individuals/.test(err)) return t("Google no longer serves personal accounts to Gemini CLI — hover for more");
  if (/magpie accounts project/.test(err)) return t("Needs a Google Cloud project — hover for how");
  if (/^Antigravity (hasn't set|won't serve)/.test(err)) return t("Antigravity hasn't set this account up — hover for why");
  if (/violation of Terms of Service/i.test(err)) return t("Google has suspended this account — hover for details");
  if (/access token is invalid or expired|didn't take the access token/.test(err)) return t("AiHubMix didn't take the access token — paste a new one in the provider's settings");
  if (/this key has no limit/.test(err)) return t("This key has no limit — add the account's access token in the provider's settings to see its balance");
  // a remote magpie's card (remote_quotas.go)
  if (/^nothing read on that magpie yet/.test(err)) return t("Nothing read on that computer yet — refresh this card to have it read");
  if (/^remote magpie doesn't share its quotas/.test(err)) return t("That computer's magpie doesn't share its quotas yet — update magpie there");
  if (/^remote magpie isn't shared/.test(err)) return t("That computer's magpie isn't shared — turn on Settings › Network and sharing › Share on local network there");
  if (/^remote magpie tells this key none of its quotas/.test(err)) return t("That computer's magpie tells this key no quotas: it holds the key to a budget, models or accounts — hover for what to change there");
  if (/^remote magpie didn't take this key/.test(err)) return t("That computer's magpie didn't take this key — use one of its gateway keys in this provider");
  if (/^couldn't reach the remote magpie/.test(err)) return t("Couldn't reach that computer's magpie — check that it is running and its address");
  // a remote magpie's gateway key card (#1547, remote_key_limits.go)
  if (/^remote magpie is too old to tell this key's limit/.test(err)) return t("That computer's magpie is too old to tell this key's limit — update magpie there");
  if (/answered its key's limit in a form magpie doesn't read$/.test(err)) return t("That computer answered this key's limit in a form magpie doesn't read — hover for more");
  // ChatGPT's (errNotAsked, codex_usage_words.go, siwcNoUsage; hmy, danzi002 on Discord)
  if (/not read yet: magpie reads allowances only when you ask/.test(err)) return t("Not read yet — magpie reads allowances only when you ask; refresh this card to read it");
  if (/^ChatGPT's Cloudflare check turned the usage read away/.test(err)) return t("ChatGPT's Cloudflare check stopped the read — usually a proxy or VPN address; try another one");
  const chatgpt = /^ChatGPT answered the usage read with HTTP (\d{3})/.exec(err);
  if (chatgpt) return t("ChatGPT answered HTTP {status} — hover for what it said", { status: chatgpt[1] });
  if (/^couldn't reach chatgpt\.com for the usage read/.test(err)) return t("Couldn't reach ChatGPT — check the network or the proxy");
  if (/^ChatGPT's usage reply isn't one magpie reads/.test(err)) return t("ChatGPT answered in a form magpie doesn't read — hover for what it sent");
  if (/^a ChatGPT API account's usage isn't told through OpenAI's API/.test(err)) return t("OpenAI's API doesn't tell a ChatGPT API account's usage — see chatgpt.com/settings/usage, or add the account as ChatGPT to see it here");
  // a switched-off subscription is not read (errLeftAlone, login_usage.go)
  if (/^not read yet: this subscription is switched off/.test(err)) return t("Switched off, so no allowance is read — switch it on and refresh");
  const bal = balanceError(err);
  if (bal) return bal;
  // a plugin's own usage read failed: its first line (aqiu817/magpie-sensenova#1)
  if (q?.pluginError) {
    const why = String(err).split("\n")[0].trim();
    if (why) return t("Allowance unavailable: {why}", { why: why.length > 160 ? why.slice(0, 159) + "…" : why });
  }
  return t("Allowance unavailable — hover for why");
}

// the Balance field's placeholder (balancePathOf in balance.go)
function balanceFieldOf(raw) {
  let path = "";
  try { path = new URL((raw || "").trim()).pathname.replace(/\/+$/, ""); } catch { return "data.balance"; }
  if (path === "/api/user/self") return "$data.quota / 500000";
  if (path === "/api/usage/token") return "$data.total_available / 500000";
  if (path === "/api/v1/user/profile") return "$data.balance";
  if (path === "/v1/usage") return "$remaining";
  if (path.endsWith("/dashboard/billing/credit_grants")) return "$total_available";
  return "data.balance";
}

// balanceError: a balance read's fix where magpie knows it; "" for any other.
function balanceError(err) {
  if (/takes the API key, not the access token/.test(err)) return t("The Balance URL …/api/usage/token takes the API key, not the access token — set it to …/api/user/self in the provider's settings");
  if (/takes the API key, not the login token/.test(err)) return t("The Balance URL …/v1/usage takes the API key, not the login token — set it to …/api/v1/user/profile in the provider's settings");
  if (/New-Api-User/i.test(err)) return t("Fill in your user ID (shown in the site's personal settings) under the provider's Account balance");
  // errOpenCodeNoBalance: not a reading that failed
  if (/^OpenCode tells no API key its balance/.test(err)) return t("OpenCode doesn't tell an API key its balance — see Zen's credits in the OpenCode console, Overview → Credits");
  if (/^SiliconFlow retired its balance query/.test(err)) return t("SiliconFlow no longer has a balance API — see the balance and vouchers on its console");
  return "";
}

// An account token needs a Balance URL; /api/usage/token and sub2api's
// /v1/usage take API keys only. Other URLs are left alone.
function balanceFix(p) {
  const box = el("div", "bal-fix");
  const origin = (u) => { try { const x = new URL(u); return /^https?:$/.test(x.protocol) ? x.origin : ""; } catch { return ""; } };
  box.refresh = () => {
    box.replaceChildren();
    box.className = "bal-fix";
    const tok = !!draft.balanceToken || (!!p?.balanceToken?.set && !draft.clearBalanceToken);
    if (!tok) return;
    const u = (draft.balanceURL || "").trim();
    let path = "";
    try { path = new URL(u).pathname.replace(/\/+$/, ""); } catch {}
    let why = "";
    if (path === "/api/usage/token") why = t("…/api/usage/token takes the API key, not this token: for the account's balance, new-api uses /api/user/self; sub2api uses /api/v1/user/profile.");
    else if (path === "/v1/usage") why = t("…/v1/usage takes the API key, not this token: for the account's balance, a sub2api panel uses /api/v1/user/profile.");
    else if (!u) why = t("The token needs a Balance URL: a new-api relay uses /api/user/self; a sub2api panel uses /api/v1/user/profile to read the account's balance.");
    if (why) {
      box.classList.add("warn");
      box.append(el("span", "", why));
      const site = origin(u) || origin(draft.chat || draft.anthropic || draft.responses || "");
      if (!site) return;
      // sub2api's /v1/usage has one account query beside it: its panel's
      for (const to of (path === "/v1/usage" ? ["/api/v1/user/profile"] : ["/api/user/self", "/api/v1/user/profile"]).map((q) => site + q)) {
        const use = el("button", "text action", t("Use {url}", { url: to }));
        use.onclick = () => {
          draft.balanceURL = to;
          // An unrelated expression belongs to the user, so changing the
          // endpoint must not overwrite it.
          if (!(draft.balancePath || "").trim() || /total_(available|granted|used)|unlimited_quota|^\s*\$?remaining\s*$/.test(draft.balancePath)) draft.balancePath = balanceFieldOf(to);
          const ed = box.closest(".editor");
          const bal = ed?.querySelector(".bal-url");
          const field = ed?.querySelector(".bal-path");
          if (bal) bal.value = draft.balanceURL;
          if (field) { field.value = draft.balancePath; field.placeholder = balanceFieldOf(draft.balanceURL); }
          // the Balance URL's own fold, not the first one in the editor
          if (bal) shown(bal);
          box.refresh();
        };
        box.append(use);
      }
      return;
    }
    // new-api wants the user's id in New-Api-User (zxc56823)
    if (path === "/api/user/self") {
      draft.headers = draft.headers || [];
      const have = newAPIUserOf(draft.headers);
      const row = el("label", "bal-uid");
      const uid = input(have, t("in the site's personal settings"));
      uid.inputMode = "numeric";
      const bad = () => uid.classList.toggle("bad", !!uid.value.trim() && !/^\d+$/.test(uid.value.trim()));
      bad();
      uid.oninput = () => {
        setNewAPIUser(draft.headers, uid.value.trim());
        bad();
        box.closest(".editor")?.querySelector(".headers")?.render?.();
      };
      row.append(el("span", "bal-uid-name", t("User ID")), uid);
      box.append(row);
      if (!have) box.append(el("span", "bal-uid-why", t("A new-api relay also asks for your user ID with the token. It is in the site's personal settings.")));
    }
  };
  box.refresh();
  return box;
}

// accountRefresh: an account row's refresh, then its rows read again
function accountRefresh(agent, p, user) {
  const b = quotaRefresh({ provider: p?.id || agent, user }, async () => {
    await loginUsage[agent]?.loading;
    if (loginUsage[agent]) loginUsage[agent].at = 0;
    loginUsageOf(agent);
    await loginUsage[agent].loading;
  });
  b.classList.remove("reading");
  b.title = t("Read this account's usage again");
  return b;
}

// accountQuota: an account's allowance as small meters under its name.
function accountQuota(data, user, capFor = () => 0, settable = null, prov) {
  const line = el("div", "aq");
  if (!data) {
    line.append(el("span", "skeleton sk-aq"), el("span", "skeleton sk-aq"));
    return line;
  }
  const q = data[user];
  if (q?.asOf && !q.error) {
    line.classList.add("stale");
    line.append(el("span", "aq-asof", asOfText(q)));
  }
  if (q?.resets?.count && !q.error) {
    // Codex's are used from here too, as on Usage (roamlog on X)
    const words = resetsWords(q.resets), use = prov == "codex" && !q.resets.byWindow;
    const resets = el("span", "aq-w aq-resets" + (use ? " aq-set" : ""));
    resets.title = tipLines(words.textContent, words.title, use && "\n" + resetUseTitle(q));
    resets.append(words.querySelector(".resets-n"));
    if (use) {
      spanBtn(resets).setAttribute("aria-haspopup", "dialog");
      resets.onclick = (e) => { e.stopPropagation(); askReset({ ...q, provider: prov, user }); };
    }
    line.append(resets);
  }
  // an account on no plan says so, whatever else can be read of it
  const noPlan = q?.plan === "No plan" ? [t("No plan")] : [];
  if (q && !q.error && !q.windows?.length && q.balance) {
    // no rolling limits, only what is left to spend
    line.append(el("span", "aq-none", [...noPlan, t("Balance") + " " + q.balance].join(" · ")));
    return line;
  }
  if (!q || q.error || !q.windows?.length) {
    const none = el("span", "aq-none", [...noPlan, q?.error ? quotaError(q.error, q) : t("No allowance reported")].join(" · "));
    line.append(none);
    if (q?.error) line.title = none.title = q.error;
    return line;
  }
  if (q.balance) {
    const balance = el("span", "aq-w aq-balance");
    balance.title = t("What is left on the account besides its windows");
    balance.append(el("span", "aq-n", t("Balance")), el("b", "", q.balance));
    line.append(balance);
  }
  // the two rolling windows fit a line; the per-model ones go in its
  // tooltip; per-model windows of a family are the family's one
  const counted = q.windows.filter((w) => !w.unlimited);
  const ws = familyWindows(counted);
  if (!ws.length) { line.append(el("span", "aq-none", t("Unlimited"))); return line; }
  if (ws.some((w) => w.members)) return poolLine(line, ws, q, capFor, settable);
  line.title = ws.slice(2).map((w) => w.tiers ? tiersText(w) : t(w.name) + " " + quotaText(w)).join(ws !== counted ? "\n" : " · ");
  if (q.asOf) line.title = tipLines(line.title, asOfText(q));
  for (const w of ws.slice(0, 2)) {
    const used = to100(w.used);
    const m = el("span", "aq-w" + (used >= 90 ? " full" : ""));
    const track = el("span", "aq-track");
    const fill = el("i");
    fill.style.width = quotaFill(w) + "%";
    track.append(fill);
    capMark(track, w, capFor(w));
    m.append(el("span", "aq-n", t(w.name)), ...(quotaNoShare(w) ? [] : [track]), el("b", "", quotaText(w)));
    if (w.resetsAt) {
      const at = new Date(w.resetsAt);
      m.title = resetText(at, at.toLocaleString(intlLang()));
      m.append(el("span", "aq-r", resetInText(at)));
    }
    const out = runsOutText(w, (at) => at.toLocaleString(intlLang()));
    if (out) m.title = tipLines(m.title, out);
    if (w.tiers) m.title = tiersText(w);
    line.append(settable ? settable(m, w) : m);
  }
  return line;
}

// poolLine: an account row's pools, each its name then its 5-hour and
// weekly meters, every pool Google reports (01huadalang). The line wraps.
function poolLine(line, ws, q, capFor = () => 0, settable = null) {
  const pools = [];
  for (const w of ws) {
    const k = w.members ? w.pool : "\0" + pools.length;
    const p = pools.find((x) => x.k === k);
    if (p) p.ws.push(w); else pools.push({ k, name: w.members ? w.pool : t(w.name), ws: [w] });
  }
  if (q.asOf) line.title = asOfText(q);
  for (const p of pools) {
    const m = el("span", "aq-w aq-pool" + (p.ws.some((w) => w.used >= 90) ? " full" : ""));
    m.append(el("span", "aq-n", p.name));
    for (const w of p.ws) {
      const track = el("span", "aq-track");
      const fill = el("i");
      fill.style.width = quotaFill(w) + "%";
      track.append(fill);
      capMark(track, w, capFor(w));
      const part = el("span", "aq-win");
      part.append(el("span", "aq-k", w.window ? shortWindow(w.window) : ""), ...(quotaNoShare(w) ? [] : [track]), el("b", "", quotaText(w)));
      m.append(settable ? settable(part, w) : part);
    }
    const w = p.ws[0];
    m.title = p.ws.map((x) => t(x.name) + " " + quotaText(x) + (x.resetsAt ? " · " + resetText(new Date(x.resetsAt), new Date(x.resetsAt).toLocaleString(intlLang())) : "")).join("\n")
      + (w.members ? "\n\n" + poolTip(w) : w.tiers ? "\n\n" + tiersText(w) : "");
    line.append(m);
  }
  return line;
}

// An account's usage cap (provider.AccountCaps): the share of each window
// it is used to at most; past it routing goes on to the others.
const CAP_SHARES = [50, 60, 70, 80, 90];
// an account's own name (provider.AccountNames, #1515); accountUserOf, its plugin usage's (#4416)
function acctIn(m, user) { return m?.[String(user).toLowerCase()] || ""; }
function accountNameOf(p, user) { return acctIn(p?.accountNames, user); }
function accountUserOf(p, user) { return acctIn(p?.accountUsers, user); }
function accountShownOf(p, user) { return accountNameOf(p, user) || accountUserOf(p, user) || user; }
// renameIn: Enter saves, Escape keeps; the blur after a redraw does nothing (#3944)
function renameIn(at, own, hint, save) {
  const i = input(own, hint);
  let over = false;
  const done = (ok) => {
    if (over) return;
    over = true;
    if (ok && i.value.trim() !== own) save(i.value);
    else renderProviders();
  };
  i.className = "rename-in";
  i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") done(true); else if (e.key === "Escape") done(false); };
  i.onblur = () => done(true);
  at.replaceWith(i);
  i.focus();
  return i;
}
// accountNameButton: the account's name on its row; a click renames it
function accountNameButton(p, user) {
  const own = accountNameOf(p, user), vend = accountUserOf(p, user);
  if (!p) return el("span", "n", user);
  const wrap = el("span", "acct-who");
  const name = el("span", "n rename" + (own ? " own-name" : ""), accountShownOf(p, user));
  name.tabIndex = 0;
  name.setAttribute("role", "button");
  name.title = own || vend ? t("{user} · click to rename", { user }) : t("Name this account");
  name.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); name.onclick(); } };
  name.onclick = () => {
    if (String(getSelection?.() || "").length) return;
    renameIn(wrap, own, t("Name, e.g. Personal or Team"), (alias) => accountAction("provider/accountname", { id: p.id, account: user, alias })).maxLength = 64;
  };
  wrap.append(name);
  if (own) wrap.append(el("span", "acct-user", vend || user));
  wrap.append(hideAccounts.eye(user, p.id));
  return wrap;
}
// an account or key list's last row, adding one
// an arrow up out of a tray: what leaves magpie, CLI_UP the other way
const EXPORT_GLYPH = "M8 10.5v-8M4.5 6 8 2.5 11.5 6M3.5 13.5h9";
function addRow(say, go, glyph = PLUS) {
  const b = el("button", "acc add"), ic = el("span", "dot");
  ic.append(svg(glyph, 10, 1.8));
  b.append(ic, el("span", "n", say));
  b.onclick = go;
  return b;
}
function accountCapOf(p, user) { return p?.accountCaps?.[String(user).toLowerCase()] || 0; }
// A window's own cap (provider.AccountWindowCaps, willz on Discord), by
// capId: 1–99, 100 for none, 0 when it follows the account's.
function windowOwnCapOf(p, user, w) {
  return (w?.capId && p?.accountWindowCaps?.[String(user).toLowerCase()]?.[w.capId]) || 0;
}
function windowCapsOf(p, user) { const k = String(user).toLowerCase(); return Object.keys({ ...p?.accountWindowCaps?.[k], ...p?.accountWindowAmounts?.[k] }).length; }
// a window's cap at an amount of its unit (provider.AccountWindowAmounts), 0 for none
function windowAmountOf(p, user, w) {
  return (w?.capId && p?.accountWindowAmounts?.[String(user).toLowerCase()]?.[w.capId]) || 0;
}
// windowCapOf: the share the window holds the account at, 0 for none
function windowCapOf(p, user, w) {
  const amount = windowAmountOf(p, user, w);
  if (amount && w?.limit > 0) return amount / w.limit * 100;
  const own = windowOwnCapOf(p, user, w);
  if (own) return own >= 100 ? 0 : own;
  return w?.ownCap ? 0 : accountCapOf(p, user);
}
// capHeldOf: the fullest window at its cap, its cap and renewal, or null
function capHeldOf(q, capFor) {
  if (!q || q.error || !q.windows?.length) return null;
  const now = Date.now();
  // a window of some models holds only for those (#760)
  const all = { used: 0, cap: 0, back: 0, unknown: false, n: 0 }, some = { used: 0, cap: 0, back: 0, unknown: false, n: 0, names: [] };
  for (const w of q.windows) {
    const cap = w.capped ? capFor(w) : 0;
    if (!cap || w.used < cap) continue;
    const r = w.resetsAt ? Date.parse(w.resetsAt) : 0;
    if (r && r <= now) continue; // renewed since it was read
    const h = w.capsSome ? some : all;
    h.n++;
    if (w.used >= h.used) { h.used = w.used; h.cap = cap; }
    const nm = w.pool && !w.family ? w.pool + " · " + t(w.name) : w.name;
    if (w.capsSome && !some.names.includes(nm)) some.names.push(nm);
    if (!r) h.unknown = true; else h.back = Math.max(h.back, r);
  }
  const h = all.n ? all : some.n ? some : null;
  return h && { used: h.used, cap: Math.ceil(h.cap), back: h.unknown ? 0 : h.back, all: h === all, some: some.names };
}
// directNote: why the cap can't stop an agent signed in itself
function directNote(agent) {
  return t("{agent} is signed in to this account and asks its vendor itself, not through magpie, so with no other account on to move it to, {agent} goes on using it past the cap. Add another account, or pick {agent}'s models via magpie, for the cap to hold it", { agent });
}
// fallsBack: past every account's cap, requests go on to the provider's
// fallbacks (Stop at the caps off)
function capHeldNote(held, cap, several, direct, fallsBack) {
  const back = held.back ? " · " + resetText(new Date(held.back), new Date(held.back).toLocaleString(intlLang())) : "";
  if (direct) {
    const n = el("span", "using acap-held acap-direct", t("At its cap · {agent} still uses it", { agent: direct }));
    n.title = t("A usage window is at {n}%, past this account's {cap}% cap: requests through magpie are refused with a usage-cap error until it renews", { n: Math.round(held.used), cap })
      + back
      + "\n" + directNote(direct);
    return n;
  }
  if (!held.all) {
    const names = held.some.join(", ");
    const n = el("span", "using acap-held", held.back ? t("{names} at its cap · back {in}", { names, in: untilText(held.back) }) : t("{names} at its cap", { names }));
    n.title = t("{names} is at {n}%, past this account's {cap}% cap, so magpie sends the requests it counts to the other accounts until it renews; other models still use this account", { names, n: Math.round(held.used), cap })
      + back
      + (several ? "" : "\n" + (fallsBack ? t("With no other account on, those requests go to this provider's fallbacks until then") : t("With no other account on, those requests are refused with a usage-cap error until then")));
    return n;
  }
  const n = el("span", "using acap-held", held.back ? t("At its cap · back {in}", { in: untilText(held.back) }) : t("At its cap"));
  n.title = t("A usage window is at {n}%, past this account's {cap}% cap, so magpie counts it as used up and sends requests to the other accounts until that window renews", { n: Math.round(held.used), cap })
    + back
    + (several ? "" : "\n" + (fallsBack ? t("With no other account on, requests go to this provider's fallbacks until then") : t("With no other account on, requests are refused with a usage-cap error until then")));
  return n;
}
function capMark(track, w, cap) {
  if (!cap || !w.capped) return;
  const mk = el("span", "aq-cap");
  mk.style.left = (quotaLeft ? 100 - cap : cap) + "%";
  mk.title = t("Usage cap {n}%", { n: Math.round(cap) });
  track.classList.add("capped");
  track.append(mk);
}
// a number typed in a pill: Enter or blur saves, Escape keeps
const capOf = (v) => { v = parseInt(v.replace("%", ""), 10); return v >= 1 && v <= 99 ? v : null; };
function pillNumber(at, val, ph, cls, label, parse, bad, own, set) {
  const i = input(val, ph, "text");
  i.className = "rename-in " + cls;
  i.inputMode = "numeric";
  i.setAttribute("aria-label", label);
  let done = false;
  const finish = (save) => {
    if (done) return;
    done = true;
    const s = i.value.trim(), v = parse(s);
    if (save && s && v == null) { status(bad, "err"); renderProviders(); return; }
    if (save && s && v !== own) set(v);
    else renderProviders();
  };
  i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") finish(true); else if (e.key === "Escape") finish(false); };
  i.onblur = () => finish(true);
  at.replaceWith(i);
  i.focus(NO_SCROLL);
}

// windowCapMeter: a window's meter as the button setting its own cap
function windowCapMeter(m, p, user, w) {
  const ids = (w.tiers || [w]).map((x) => x.capId), owns = ids.map((capId) => windowOwnCapOf(p, user, { capId }));
  const amounts = ids.map((capId) => windowAmountOf(p, user, { capId }));
  const amount = new Set(amounts).size > 1 ? 0 : amounts[0];
  if (!ids.every(Boolean) || w.ownCap && !(owns[0] % 100) && !amount && !(w.limit > 0)) return m;
  const own = new Set(owns).size > 1 ? 0 : owns[0], cap = accountCapOf(p, user);
  const name = t(w.name);
  const unit = w.limit > 0 && w.unit ? t(w.unit) : "";
  const amountText = (v) => (countFormat.format(v) + " " + unit).trim();
  const b = spanBtn(el("span", m.className + " aq-set" + (own || amount ? " own" : "")));
  b.append(...m.childNodes);
  if (amount) b.append(el("span", "aq-own", t("Cap {n}", { n: amountText(amount) })));
  else if (own) b.append(el("span", "aq-own", own >= 100 ? t("No cap") : t("Cap {n}%", { n: own })));
  const reset = m.title || (w.resetsAt ? resetText(new Date(w.resetsAt), new Date(w.resetsAt).toLocaleString(intlLang())) : "");
  b.title = [reset, w.extra && (amount || own && own < 100) ? t("Once this account has spent {n} of its extra usage, magpie sends it nothing past its plan: it is used until its plan runs out, then rests until the plan renews. Click to change", { n: amount ? amountText(amount) : own + "%" })
    : amount ? t("{window} has a cap of its own: magpie counts this account as used up once it has used {n} of {window}, until it renews. Click to change", { window: name, n: amountText(amount) })
    : own >= 100 ? t("No cap on {window}: it is used to 100%, whatever this account's cap. Click to change", { window: name })
    : own ? t("{window} has a cap of its own: magpie counts this account as used up once {window} is at {n}%, until it renews. Click to change", { window: name, n: own })
    : t("Click to give {window} a cap of its own, apart from this account's", { window: name })].filter(Boolean).join("\n");
  menuOpener(b);
  const set = (v) => accountAction("provider/windowcap", { id: p.id, account: user, window: w.capId, ...w.tiers && { windows: ids }, cap: v },
    v === 0 && !w.ownCap ? t("{window} of {who} follows the account's cap", { window: name, who: user })
      : !(v % 100) ? t("{window} of {who} has no cap", { window: name, who: user })
      : t("{who} stops at {n}% of {window}", { who: user, n: v, window: name }));
  const other = () => pillNumber(b, own && own < 100 ? String(own) : "", "1–99", "acap-in", t("Cap for {window}, in percent", { window: name }), capOf, t("A cap is a share from 1% to 99%"), own, set);
  const setAmount = (v) => accountAction("provider/windowcap", { id: p.id, account: user, window: w.capId, ...w.tiers && { windows: ids }, amount: v },
    t("{who} stops at {n} of {window}", { who: user, n: amountText(v), window: name }));
  const amountOf = (v) => { v = Number(v.replace(/[\s,]/g, "")); return v > 0 && Number.isFinite(v) ? v : null; };
  const otherAmount = () => pillNumber(b, amount ? String(amount) : "", unit, "acap-in", t("Cap for {window}, in {unit}", { window: name, unit }), amountOf, t("An amount above 0"), amount, setAmount);
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    const mine = own && own < 100 ? own : 0;
    const shares = CAP_SHARES.includes(mine) || !mine ? CAP_SHARES : [...CAP_SHARES, mine].sort((a, c) => a - c);
    const opts = [
      ...w.ownCap ? [] : [{ v: 0, name: cap ? t("Account's cap · {n}%", { n: cap }) : t("Account's cap · none"), note: t("As the account's other windows"), literalName: true }],
      { v: w.ownCap ? 0 : 100, name: "No cap on this window", note: "Use this window to 100%" },
    ];
    for (const n of shares) opts.push({ v: n, name: n + "%", note: "", literalName: true });
    opts.push({ v: -1, name: "Other…", note: "A share of your own, 1–99%" });
    if (unit) opts.push({ v: -2, name: t("Amount…"), note: amount ? amountText(amount) : t("At most this much {unit}", { unit }), literalName: true });
    openProtoMenu(b, opts, amount ? -2 : w.ownCap ? own % 100 : own, (v) => {
      if (v === -1) return other();
      if (v === -2) return otherAmount();
      if (v !== own || amount) set(v);
    }, t("Cap for {window}", { window: name }), "sess-menu");
  };
  return b;
}
function accountCapPill(p, user, cap, direct, forKey) {
  // with no cap of its own but some windows', it says so
  const byWindow = !cap && windowCapsOf(p, user) > 0;
  const pill = el("button", "acap" + (cap || byWindow ? " set" : ""), cap ? t("Cap {n}%", { n: cap }) : byWindow ? t("Caps by window") : t("No cap"));
  pill.type = "button";
  pill.title = (cap ? t("Stops at {n}% of each usage window: once magpie reads a window at {n}% or past it, it counts this account as used up and sends it nothing more until the window renews. A turn already under way can still take it past {n}%, so the cap doesn't promise the rest is left. Click to change", { n: cap })
    : t("Used to 100% of its usage windows. Click to cap it at a share of each, so magpie goes on to the other accounts past it"))
    + (forKey ? "" : "\n" + t("A window can have a cap of its own: click its meter below"))
    + (direct ? "\n\n" + directNote(direct) : "");
  menuOf(pill);
  const set = (v) => accountAction("provider/accountcap", { id: p.id, account: user, cap: v },
    v ? t("{who} stops at {n}% of each window", { who: user, n: v }) : t("{who} has no usage cap", { who: user }));
  // a share of the user's own, typed where the pill was
  const other = () => pillNumber(pill, cap ? String(cap) : "", "1–99", "acap-in", t("Usage cap, in percent"), capOf, t("A cap is a share from 1% to 99%"), cap, set);
  pill.onclick = (e) => {
    e.stopPropagation();
    if (pill.classList.contains("open")) return closeProtoMenu();
    const shares = CAP_SHARES.includes(cap) || !cap ? CAP_SHARES : [...CAP_SHARES, cap].sort((a, b) => a - b);
    const opts = [{ v: 0, name: "No cap", note: "Use each window to 100%" }];
    for (const n of shares) opts.push({ v: n, name: n + "%", note: "", literalName: true });
    opts.push({ v: -1, name: "Other…", note: "A share of your own, 1–99%" });
    openProtoMenu(pill, opts, cap, (v) => {
      if (v === -1) return other();
      if (v !== cap) set(v);
    }, "Usage cap", "sess-menu");
  };
  return pill;
}

// an account's or key's limit on requests at once (#892), its pill opening the menu
const LANE_LIMITS = [1, 2, 3, 5, 10];
let lanesNow = {}, lanesRead = false, lanesTick;
function laneOwnOf(p, ref) {
  const m = p?.accountConcurrency || {};
  const k = String(ref).toLowerCase();
  return Object.prototype.hasOwnProperty.call(m, k) ? m[k] : null;
}
// laneBase: the provider's limit, as typed in its open editor before Save
function laneBase(p) {
  const d = draft && editing === p?.id ? concurrencyOfDraft() : undefined;
  return d != null ? d : d === null ? p?.pluginConcurrency || 0 : p?.maxConcurrency != null ? p.maxConcurrency : p?.pluginConcurrency || 0;
}
function laneLimitOf(p, ref) {
  const own = laneOwnOf(p, ref);
  return own != null ? own : laneBase(p);
}
function laneText(pill) {
  const p = providers?.providers?.find((x) => x.id === pill.dataset.provider);
  const own = laneOwnOf(p, pill.dataset.ref), limit = laneLimitOf(p, pill.dataset.ref);
  const lane = (lanesRead ? lanesNow : providers?.gateway?.lanes || {})[pill.dataset.who];
  const busy = lane?.busy || 0, waiting = lane?.waiting || 0;
  const v = { n: busy, max: limit, q: waiting };
  const text = !limit ? t(busy ? "{n} running" : "No limit at once", v) : waiting ? t("{n}/{max} running · {q} queued", v) : t(busy ? "{n}/{max} running" : "{n} at once", busy ? v : { n: limit });
  if (pill.textContent !== text) pill.textContent = text;
  lanesTick ||= setInterval(refreshLanes, 2e3);
  pill.classList.toggle("set", own != null || limit + busy > 0);
  const row = pill.closest(".acc"), tools = row?.querySelector(".acc-tools"), line = row?.querySelector(".acc-line"), on = pill.classList.contains("set");
  if (tools && line && !pill.classList.contains("open") && pill !== document.activeElement && pill.parentElement === (on ? tools : line)) on ? line.querySelector(".grow").before(pill) : tools.insertBefore(pill, tools.querySelector(".text.quiet"));
  pill.classList.toggle("busy-lane", !!(limit && busy >= limit));
  pill.classList.toggle("queued", !!waiting);
  const whose = own != null ? t("its own") : t("the provider's");
  pill.title = (limit ? t("At most {n} requests out at once on this one, {whose}; more wait in a queue and go in order. Counted across every model, routing group and agent", { n: limit, whose })
    : t("No limit on requests at once on this one, {whose}", { whose }))
    + (busy || waiting ? "\n" + t("{n} running, {q} queued now", { n: busy, q: waiting }) : "")
    + "\n" + t("Click to change");
}
function laneLimitPill(p, ref, who, name) {
  const pill = el("button", "alane");
  pill.type = "button";
  pill.dataset.provider = p.id;
  pill.dataset.ref = ref;
  pill.dataset.who = who;
  menuOf(pill);
  laneText(pill);
  const own = laneOwnOf(p, ref);
  const set = (v) => accountAction("provider/accountconcurrency", { id: p.id, account: ref, limit: v },
    v == null ? t("{who} takes the provider's limit", { who: name }) : v ? t("{who}: at most {n} requests at once", { who: name, n: v }) : t("{who}: no limit on requests at once", { who: name }));
  const other = () => pillNumber(pill, own ? String(own) : "", "1–1000", "alane-in", t("Requests at once"), (v) => /^\d+$/.test(v) && +v <= 1000 ? +v : null, t("Requests at once: a whole number from 0 to 1000"), own, set);
  pill.onclick = (e) => {
    e.stopPropagation();
    if (pill.classList.contains("open")) return closeProtoMenu();
    const base = laneBase(p);
    const opts = [{ v: "default", name: "Provider's", note: base ? t("{n} at once", { n: base }) : t("No limit") }, { v: 0, name: "No limit", note: "Any number at once" }];
    const nums = own == null || own === 0 || LANE_LIMITS.includes(own) ? LANE_LIMITS : [...LANE_LIMITS, own].sort((a, b) => a - b);
    for (const n of nums) opts.push({ v: n, name: String(n), note: "", literalName: true });
    opts.push({ v: -1, name: "Other…", note: "A number of your own, up to 1000" });
    openProtoMenu(pill, opts, own == null ? "default" : own, (v) => {
      if (v === -1) return other();
      const want = v === "default" ? null : v;
      if (want !== own) set(want);
    }, "Requests at once", "sess-menu");
  };
  return pill;
}
// a key's spend cap, in keyspend.js
function keySpend(row, p, k) {
  if (magpieCore.keySpendFill) return magpieCore.keySpendFill(row, p, k);
  loadAsset("keyspend.js").then(() => magpieCore.keySpendFill(row, p, k), () => {});
}
// refreshLanes rewrites the pills in place; with none in sight its tick stops (#3185)
async function refreshLanes() {
  if (document.hidden || view !== "providers" || !document.querySelector(".alane")) return lanesTick = clearInterval(lanesTick);
  let lanes;
  try { lanes = await api("lanes"); } catch { return; }
  lanesNow = lanes || {};
  lanesRead = true;
  for (const pill of document.querySelectorAll(".alane")) laneText(pill);
}

// A window reads as used or, as the vendors' apps show it, left, the bar
// filling with that: one setting for every meter and the menu bar (#122).
// The vendor's count, if any, stands before the percentage.
let quotaLeft = false;
function to100(v) { return Math.max(0, Math.min(100, v)); }
// quotaNoShare: no share was said (0 is one, absent is not, #3650), or the
// window is a wallet's balance (#3950): its text or figure is all there is
function quotaNoShare(w) { return !!w.text || w.used == null || w.balance != null; }
function spanBtn(b) {
  b.tabIndex = 0;
  b.setAttribute("role", "button");
  b.onkeydown = (e) => { if (e.key == "Enter" || e.key == " ") { e.preventDefault(); b.click(); } };
  return b;
}
function tipLines(...a) { return a.filter(Boolean).join("\n"); }
function quotaFill(w) {
  if (w.used == null) return 0;
  const used = Math.round(to100(w.used));
  return quotaLeft ? 100 - used : used;
}
function quotaText(w) {
  if (w.unlimited) return t("Unlimited");
  if (w.balance != null) return t("{n} left", { n: (countFormat.format(w.balance) + " " + t(w.unit || "")).trim() });
  // a text row used 100 is Claude's overages (claudeOveragesWindow): "In use", said in the reader's language
  if (w.text && w.used >= 100) return t("In use");
  // a Text row's display is said in the reader's language (the image row's "Used up" and "Unknown", #6160)
  if (quotaNoShare(w)) return t(w.display || "No allowance reported");
  const used = to100(w.used);
  const n = quotaLeft ? 100 - used : used;
  const pct = t(quotaLeft ? "{n} left" : "{n} used", { n: (Number.isInteger(n) ? n : n.toFixed(1)) + "%" });
  const count = quotaCount(w);
  return count ? count + " · " + pct : pct;
}
// quotaPace: a window's distance from an even pace, in points (fflake33);
// null with no known start or reset; over: more used than even
function quotaPace(w, now = Date.now()) {
  if (w.unlimited || quotaNoShare(w) || w.historyMissing || !w.startsAt || !w.resetsAt) return null;
  const s = Date.parse(w.startsAt), e = Date.parse(w.resetsAt);
  if (!(e > s) || now < s || now >= e) return null;
  const d = to100(w.used) - (100 * (now - s)) / (e - s);
  const n = Math.round(quotaLeft ? -d : d);
  return { n: n === 0 ? 0 : n, over: Math.round(d) > 0, under: Math.round(d) < 0, by: Math.abs(Math.round(d)) };
}
// paceNumber: +12%, −8% (a true minus), ±0%
function paceNumber(n) {
  return (n > 0 ? "+" : n < 0 ? "−" : "±") + Math.abs(n) + "%";
}
// paceLine: a window's Pace number for its reset line, with what it means
// in its tooltip; null with none
function paceLine(w) {
  const p = quotaPace(w);
  if (!p) return null;
  const span = el("span", "quota-pace" + (p.over ? " over" : ""), t("Pace {n}", { n: paceNumber(p.n) }));
  span.title = p.over ? t("{n} more of this window is used than an even pace through it would have used by now: at this rate it runs out before it resets", { n: p.by + "%" })
    : p.under ? t("{n} less of this window is used than an even pace through it would have used by now: at this rate it lasts until it resets", { n: p.by + "%" })
    : t("Right on an even pace through this window");
  return span;
}
// quotaCount: a window's own count in amounts (WorkBuddy's credits, #659),
// "355 / 500 credits" used or left as the share says; else the vendor's text
const countFormat = new Intl.NumberFormat("en-US", { maximumFractionDigits: 2 });
function quotaCount(w) {
  if (!(w.limit > 0)) return w.display || "";
  const amount = Math.max(0, w.amount || 0), n = quotaLeft ? Math.max(0, w.limit - amount) : amount;
  return (countFormat.format(n) + " / " + countFormat.format(w.limit) + (w.unit ? " " + t(w.unit) : "")).trim();
}
// familyWindows: an account's per-model windows as one a model family
// (Antigravity's levels, 01huadalang), its tightest window as the figure and
// the rest as tiers.
const FAMILY_FIRST = ["Gemini", "Claude"];
function familyWindows(ws) {
  if (ws?.some(isPool)) return poolWindows(ws);
  if (!ws?.some((w) => w.family)) return ws;
  const fams = new Map();
  for (const w of ws) {
    const k = w.family ? "f:" + w.family : "w:" + fams.size;
    if (!fams.has(k)) fams.set(k, []);
    fams.get(k).push(w);
  }
  if (fams.size === ws.length) return ws;
  const soon = (w) => (w.resetsAt ? new Date(w.resetsAt).getTime() : Infinity);
  const out = [];
  for (const tiers of fams.values()) {
    if (!tiers[0].family) { out.push(tiers[0]); continue; }
    const top = tiers.reduce((a, b) => (b.used > a.used || (b.used === a.used && soon(b) < soon(a)) ? b : a));
    out.push({ ...top, name: top.family, tiers });
  }
  const rank = (w) => (w.tiers && FAMILY_FIRST.includes(w.name) ? FAMILY_FIRST.indexOf(w.name) : FAMILY_FIRST.length);
  return out.map((w, i) => [w, i]).sort(([a, i], [b, j]) => rank(a) - rank(b) || i - j).map(([w]) => w);
}
// poolWindows: an account's windows one row a pool, where models share one
// allowance (Antigravity's Gemini, Claude & GPT): the pool's 5-hour window
// then its weekly one, each named with its pool, its models along as
// members for its tooltip (a user on Discord: the three models read the
// same, show the 5 hours and the week left a group). The models' windows
// in no pool go on as families.
const isPool = (w) => w.pool && !w.family;
// poolOfModel: a pool named for one model, its name saying a version
// ("Gemini 4 Argon", apart from the other Gemini models'), not a family's.
const poolOfModel = (p) => /\d/.test(p || "");
// poolWord: a pool's short name for a ring: its first word, with the
// version after it ("Gemini 4" for Gemini 4 Argon, beside Gemini's own).
const poolWord = (p) => { const [a, b] = p.split(/[ &]+/); return /^\d/.test(b || "") ? a + " " + b : a; };
function poolWindows(ws) {
  const pools = new Map();
  for (const w of ws.filter(isPool)) {
    if (!pools.has(w.pool)) pools.set(w.pool, []);
    pools.get(w.pool).push(w);
  }
  const hours = (w) => {
    const m = /^(\d+)\s*(hour|day|week)s?$/i.exec(w.name || "");
    return m ? m[1] * { hour: 1, day: 24, week: 168 }[m[2].toLowerCase()] : Infinity;
  };
  // a family's pools first (Gemini, then Claude & GPT), then the rest, and
  // a model's own pool ("Gemini 4 Argon", one with a version) after them
  // all, as agy's /usage lists it (01huadalang on Discord)
  const first = (p) => { const i = FAMILY_FIRST.indexOf(p.split(/[ &]/)[0]); return poolOfModel(p) ? FAMILY_FIRST.length + 1 : i < 0 ? FAMILY_FIRST.length : i; };
  const rest = ws.filter((w) => !isPool(w) && !(w.pool && pools.has(w.pool)));
  let fam = familyWindows(rest);
  const out = [];
  for (const pool of [...pools.keys()].sort((a, b) => first(a) - first(b))) {
    const members = ws.filter((w) => w.family && w.pool === pool);
    const own = pools.get(pool).sort((a, b) => hours(a) - hours(b));
    // a pool read without its 5 hours (#745) keeps its models' own 5-hour
    // windows as families: they go in the pool's place, before its week,
    // so the card reads in the same order whether or not the summary sent
    // the 5 hours this time (#860: 5h and 7d swapped after a refresh)
    // (a model's own pool stands for no family: Gemini 4 Argon's week
    // takes no Gemini model's 5 hours)
    if (!own.some((w) => hours(w) === 5) && !poolOfModel(pool)) {
      const mine = (w) => { const f = w.tiers ? w.name : w.family; return !!f && pool.toLowerCase().includes(f.toLowerCase()); };
      out.push(...fam.filter(mine));
      fam = fam.filter((w) => !mine(w));
    }
    for (const w of own) out.push({ ...w, name: pool + " · " + t(w.name), window: w.name, members });
  }
  return out.concat(fam);
}
// pooledModels: the models a whole account's card lists under "Every model"
// when its windows are a pool's: the models' own, not the pools' again.
const pooledModels = (ws) => (ws?.some(isPool) ? ws.filter((w) => !isPool(w)) : ws);
// poolTip: what a pool's window counts, and its models, for its tooltip.
function poolTip(w) {
  return t("{pool}: one allowance for these models", { pool: w.pool }) + "\n" + tiersText({ tiers: w.members });
}
// ringParts: a ring's label in two, a pool's first word over its span
// (Gemini / 5h), and so a name that is a group and a span ("Gemini · 7
// days", "Video · 5 hours", "Text · weekly"): on one line its span was
// cut off, and two groups' rings read the same "Gemini …" (tongzhenbao on
// X). Any other name is one line.
const ringParts = (w, m = w.window ? [w.pool, w.window] : w.name?.split(" · ")) => m?.[1] ? [poolWord(m[0]), shortWindow(m[1])] : void 0;
// ringName: a window's name short enough for a ring: a pool's first word
// and its span (Gemini 5h, Claude 7d).
const ringName = (w) => ringParts(w)?.join(" ") || shortWindow(w.name);

// quotaall.js: accounts together, loaded once asked for
function quotaAllJS() {
  return (quotaAllJS.p ||= loadAsset("quotaall.js").then(() => renderQuotas(), () => {}));
}
const quotaAllOf = (...a) => magpieCore.quotaAll ? magpieCore.quotaAll(...a) : void quotaAllJS();
// quotatable.js: the allowances as a table, loaded once chosen. Cards or
// table is the reader's own pick on this computer, cards until then.
let quotaView = kept("quotaView", "cards");
const quotaTableJS = () => (quotaTableJS.p ||= loadAsset("quotatable.js").then(() => renderQuotas(), () => {}));
// tiersText: a family's windows, one a line, for its tooltip.
function tiersText(w) {
  return (w.tiers || []).map((x) => t(x.name) + " " + quotaText(x)
    + (x.resetsAt && x.used > 0 ? " · " + resetInText(new Date(x.resetsAt)) : "")).join("\n");
}

async function setQuotaLeft(on) {
  quotaLeft = on;
  renderQuotas();
  // the panel's "used"/"left" lights up a moment, so a click on a ring is
  // seen to have turned every ring, not to have done nothing (#184)
  for (const m of document.querySelectorAll(".pq-mode")) m.classList.add("flash");
  try {
    prefs = await writingPrefs(api("settings/quota-left", { on }));
    state.settings = prefs;
    if (view === "settings") renderSettings();
  } catch (e) {
    statusErr(e);
  }
}

// resetClock: "14:30", "tomorrow 09:00", "Thu 14:30", else "Oct 12 08:05" (#181).
function resetClock(at, now = new Date()) {
  const time = dateFmt({ hour: "2-digit", minute: "2-digit", ...hourClock() }).format(at);
  const day = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
  const days = Math.round((day(at) - day(now)) / 864e5);
  if (days <= 0) return time;
  if (days === 1) return t("tomorrow {time}", { time });
  if (days <= 6 - ((now.getDay() + 6) % 7)) return dateFmt({ weekday: "short" }).format(at) + " " + time;
  return dateFmt({ month: "short", day: "numeric" }).format(at) + " " + time;
}

function untilText(at) {
  if (at <= Date.now()) return t("Reset time passed");
  const mins = Math.max(1, Math.round((at - Date.now()) / 60000));
  if (mins < 60) return t("in {n}m", { n: mins });
  const h = Math.round(mins / 60);
  if (h < 48) return t("in {n}h", { n: h });
  return t("in {n}d", { n: Math.round(h / 24) });
}

function resetText(at, when = at <= Date.now() ? dateFmt({ year: "numeric", month: "numeric", day: "numeric", hour: "numeric", minute: "numeric", second: "numeric" }).format(at) : resetClock(at)) {
  return t(at <= Date.now() ? "Reset time passed {when}" : "Resets {when}", { when });
}

function resetInText(at) {
  return at <= Date.now() ? t("Reset time passed") : t("resets {in}", { in: untilText(at) });
}

// runsOutText: when the soonest of what a window has left is lost, apart
// from its reset (WorkBuddy's credits come in packages that each end on
// their own day, runsOutAt): "232.4 credits expire tomorrow 00:39"; ""
// when not known or past. Smart routing spends such an account first.
function runsOutText(w, when = resetClock) {
  const at = w.runsOutAt ? new Date(w.runsOutAt) : null;
  if (!at || !(at > Date.now()) || !(w.runsOut > 0)) return "";
  return t("{n} expire {when}", { n: countFormat.format(w.runsOut) + (w.unit ? " " + t(w.unit) : ""), when: when(at) });
}

// accountAction changes which account a provider uses, or which it has,
// and leaves its editor open on the result.
async function accountAction(path, body, okMsg, confirmed = false) {
  const key = path === "keys/remove" && providers?.providers?.find((p) => p.id === body.id)?.keyList?.find((k) => k.id === body.ref);
  if (!confirmed && (path === "login/forget" || path === "keys/remove") && !await confirmRemoval(body.user || key?.name || key?.masked || body.ref,
    "This account or key will stop being used for requests. You will need to add it again to use it.")) return false;
  try {
    providers = await api(path, body);
    if (mode === "panel") panelAccts = providers;
    renderProviders();
    state = await api("state");
    renderAgents();
    saidMoved(okMsg);
    return true;
  } catch (e) {
    if (!editorError(e.message, "err")) status(e.message, "err");
    document.querySelector(".editor .busy")?.classList.remove("busy");
    return false;
  }
}

// An account's or key's own models (#474): kept for some models only, the
// gateway sends it no other; unset, all. Its pill opens them as chips,
// saved apart from the editor's Save, which takes unsaved picks (#2862).
// acctModels is the row being picked: { id, ref, chosen }.
let acctModels = null;
function accountModelsOf(p, ref) { return p.accountModels?.[String(ref).toLowerCase()] || []; }
// accountModelsDraft: the open picker's unsaved picks as accountmodels takes
// them; null when none, false when every model is unpicked.
function accountModelsDraft(p) {
  const a = acctModels;
  if (!p || a?.id !== p.id) return null;
  const own = accountModelsOf(p, a.ref);
  if (own.length === a.chosen.length && a.chosen.every((id) => own.includes(id))) return null;
  return a.chosen.length ? { id: p.id, account: a.ref, allow: [...a.chosen] } : false;
}
async function saveAccountModelsDraft(body) {
  if (!body) return;
  await api("provider/accountmodels", body);
  acctModels = null;
}
// It gives the pill, and the open picker the row ends with, or null.
function accountModels(p, ref, isKey, name) {
  const own = accountModelsOf(p, ref);
  const pill = el("button", "amodels" + (own.length ? " set" : ""), own.length ? t(own.length === 1 ? "1 model" : "{n} models", { n: own.length }) : t("All models"));
  pill.title = own.length ? t("Serves only {models}", { models: own.join(", ") }) : t(isKey ? "Every model of the provider goes to this key. Click to keep it for some only" : "Every model of the provider goes to this account. Click to keep it for some only");
  const open = acctModels?.id === p.id && acctModels.ref === ref;
  pill.classList.toggle("open", open);
  pill.setAttribute("aria-expanded", open ? "true" : "false");
  pill.onclick = () => { acctModels = open ? null : { id: p.id, ref, chosen: [...own] }; renderProviders(); };
  if (!open) return [pill, null];
  const box = el("div", "acct-models");
  const chips = el("div", "mchips");
  // served models, and any the account keeps
  const ids = p.models.filter((m) => m.on).map((m) => m.id);
  const foot = el("div", "acm-foot");
  const save = el("button", "text primary", t("Save"));
  const post = async (allow, msg) => {
    const was = acctModels;
    acctModels = null;
    if (!await accountAction("provider/accountmodels", { id: p.id, account: ref, allow }, msg)) { acctModels = was; renderProviders(); }
  };
  const draw = () => {
    for (const id of acctModels.chosen) if (!ids.includes(id)) ids.push(id);
    chips.replaceChildren();
    const tells = modelTells(ids.map((id) => p.models.find((x) => x.id === id) || { id }));
    for (const id of ids) {
      const m = p.models.find((x) => x.id === id);
      const on = acctModels.chosen.includes(id);
      const c = el("button", "mchip pick" + (on ? " on" : ""));
      c.append(el("span", "", m?.name && m.name !== id ? m.name : id));
      const tell = tellTag(tells.get(id));
      if (tell) c.append(tell);
      if (m?.name && m.name !== id) c.title = id;
      c.onclick = () => { acctModels.chosen = on ? acctModels.chosen.filter((x) => x !== id) : [...acctModels.chosen, id]; draw(); };
      chips.append(c);
    }
    if (!ids.length) chips.append(el("span", "hint", t("Pick the provider's models first.")));
    save.disabled = !acctModels.chosen.length;
  };
  draw();
  save.onclick = () => { save.classList.add("busy"); post(acctModels.chosen, t("{who} serves only {models}", { who: name, models: acctModels.chosen.join(", ") })); };
  const av = el("button", "text action", t("Select all available"));
  av.title = t(isKey ? "Ticks every model this key's own list has, un-ticked ones too" : "Ticks every model this account's own list has, else every model shown");
  av.onclick = async () => {
    const was = acctModels, r = await api("provider/keylisted", { id: p.id, account: ref }).catch((e) => (status(e.message, "warn"), null));
    if (acctModels !== was || r === null) return;
    for (const id of r?.known ? r.models.filter((x) => ids.includes(x)) : ids) if (!was.chosen.includes(id)) was.chosen.push(id);
    chips.isConnected ? draw() : renderProviders();
  };
  const all = el("button", "text action", t("All models"));
  all.title = t("Every model of the provider, as an account without a list of its own");
  all.onclick = () => own.length ? post([], t("{who} serves every model again", { who: name })) : (acctModels = null, renderProviders());
  const x = el("button", "text", t("Cancel"));
  x.onclick = () => { acctModels = null; renderProviders(); };
  foot.append(el("span", "hint", t(isKey ? "Only the models picked go to this key; the others go to the provider's other keys." : "Only the models picked go to this account; the others go to the provider's other accounts.")), el("span", "grow"), av, all, x, save);
  box.append(chips, foot);
  return [pill, box];
}

// keyWeight: a key's or account's weight under By weight, and its share;
// a click edits it in place, Enter or leaving it saves it.
function keyWeight(p, k, w, total, path = "keys/weight", body = { id: p.id, ref: k.id }) {
  const b = el("button", "key-weight", t("Weight {n} · {share}%", { n: w, share: Math.round(100 * w / total) }));
  b.title = t("Its share of the requests: one weighing 3 takes three for every one weighing 1 takes");
  b.onclick = () => {
    const i = input(String(w), "1");
    i.type = "number";
    i.min = "1";
    i.max = "1000";
    i.className = "key-weight-in";
    i.setAttribute("aria-label", t(path[0] == "k" ? "Key weight" : "Account weight"));
    i.title = b.title;
    let done = false;
    const save = (keep) => {
      if (done) return;
      done = true;
      const n = Math.round(Number(i.value));
      if (keep && n >= 1 && n <= 1000 && n !== w) accountAction(path, { ...body, weight: n }, t("{key} weighs {n}", { key: k.name || k.masked, n }));
      else renderProviders();
    };
    i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") save(true); else if (e.key === "Escape") save(false); };
    i.onblur = () => save(true);
    b.replaceWith(i);
    i.focus(NO_SCROLL);
    i.select();
  };
  return b;
}

// renderKeyAccounts: a key provider's accounts, one per key, the same list
// a subscription has. addingKey holds the half-typed new one.
let addingKey = null;
function renderKeyAccounts(p) {
  const list = el("div", "accts keys");
  list.dataset.provider = p.id;
  list.classList.toggle("weighted", (draft?.routing ?? (p.routing || "")) === "weight");
  const several = p.keyList.filter((k) => k.on).length > 1;
  // the weights of those on, for each one's share (#841)
  const weightOf = (k) => Math.max(k.weight || 0, 1);
  const weights = p.keyList.filter((k) => k.on).reduce((n, k) => n + weightOf(k), 0);
  // a long list (361 on Discord: hundreds of keys) is folded: the first
  // few, then All N keys, which opens on a filter and a page of rows
  const fold = keyFold(p);
  const folds = fold.folded ? keyFoldRows(p, fold) : { before: [], after: [] };
  list.append(...folds.before);
  for (const k of fold.shown) {
    const row = el("div", "acc" + (k.on ? " in-use" : " off") + (k.id === justAdded ? " new" : ""));
    row.dataset.accountId = k.id;
    // the dot is the switch: every key ticked is in use
    const dot = el("button", "dot tick");
    if (k.on) dot.append(svg(CHECK, 10, 2.2));
    dot.title = k.on ? t("Stop using this key") : t("Use this key too");
    dot.onclick = () => accountAction("keys/" + (k.on ? "off" : "on"), { id: p.id, ref: k.id });
    const name = el("button", "n rename" + (k.name ? "" : " mono"), k.name || k.masked);
    name.title = t("Rename");
    name.onclick = () => renameIn(name, k.name || "", t("Name, e.g. Personal or Team"), (n) => accountAction("keys/rename", { id: p.id, ref: k.id, name: n }));
    row.append(dot, name);
    if (k.name) row.append(el("span", "plan mono", k.masked));
    // a key rotated at the vendor (#1869): its new value pasted in place
    const edit = el("button", "key-edit");
    edit.title = t("Paste a new value for this key; its name, place and settings stay");
    edit.setAttribute("aria-label", t("Change key"));
    edit.append(svg(PENCIL, 12, 1.4));
    edit.onclick = (e) => {
      e.stopPropagation();
      if (row.querySelector(".key-value-in")) return;
      const i = input("", t("Paste the key's new value"), "password");
      i.className = "rename-in key-value-in";
      let over = false;
      const done = (save) => {
        if (over) return;
        over = true;
        if (save && i.value.trim()) accountAction("keys/replace", { id: p.id, ref: k.id, key: i.value }, t("{key} now uses its new value", { key: k.name || k.masked }));
        else renderProviders();
      };
      i.onkeydown = (ev) => { ev.stopPropagation(); if (ev.key === "Enter") done(true); else if (ev.key === "Escape") done(false); };
      i.onblur = () => done(!!i.value.trim());
      const shown = row.querySelector(".plan.mono");
      if (shown) shown.replaceWith(i);
      else name.after(i);
      i.focus(NO_SCROLL);
    };
    // a double-click on the row is the shortcut, away from its controls
    row.ondblclick = (e) => { if (!e.target.closest("button, input, textarea, .acct-models")) edit.onclick(e); };
    // each key copies its own (#1480)
    const cp = el("button", "copy");
    cp.title = t("Copy");
    cp.append(svg(COPY_ICON, 12, 1.5));
    cp.onclick = async (e) => {
      e.stopPropagation();
      try { copy((await api("provider/key", { id: p.id, account: k.id })).key, k.name || k.masked, cp); } catch (err) { statusErr(err); }
    };
    row.append(cp, edit);
    // one the gateway passes over after a failure: why, and until when, on
    // a line of its own under the key's, so the row's controls stay in reach
    let restLine = null;
    if (restShown(k.rest)) {
      restLine = restLineOf(k.rest, "", t("The gateway passes this key over until then, and tries the next one"), k.name || k.masked, () => { k.rest = null; });
      row.classList.add("resting");
    }
    if (k.on && several) row.append(keyWeight(p, k, weightOf(k), weights));
    const proto = protoPicker(p, k.protocol, (v) => accountAction("keys/protocol", { id: p.id, ref: k.id, protocol: v }));
    if (proto) row.append(proto);
    // set to a protocol the provider has no URL for (#1702): the gateway
    // can't send it there, so the row says so rather than the request
    // quietly going out on another URL
    const lacks = keyLacksURL(p, k);
    if (lacks) {
      const n = el("span", "key-nourl", t("No {api} URL", { api: lacks }));
      n.title = t("This key is set to {api} only, but {name} has no {api} URL, so no request reaches {api} with it. Fill in the {api} URL, or set the key to Any protocol.", { api: lacks, name: p.name });
      row.append(n);
    }
    // its own models (#474), when there is another key to send the rest to
    const [amPill, amBox] = p.keyList.length > 1 || accountModelsOf(p, k.id).length ? accountModels(p, k.id, true, k.name || k.masked) : [];
    if (amPill) row.append(amPill);
    // how many requests it has out at once, and waiting (#892)
    row.append(laneLimitPill(p, k.id, p.id + "#" + k.id, k.name || k.masked));
    row.append(el("span", "grow"));
    // one, under the chips if it doesn't fit (young02036)
    const acts = el("span", "key-acts");
    // off and on by name (wei_VC on X); not the last key on, which the
    // provider's own switch is for. An off key's Switch on always shows
    if (!k.on || several) {
      const sw = el("button", "text key-switch" + (k.on ? " quiet" : ""), k.on ? t("Switch off") : t("Switch on"));
      sw.title = k.on ? t("Stop using this key") : t("Use this key too");
      sw.onclick = () => { sw.classList.add("busy"); accountAction("keys/" + (k.on ? "off" : "on"), { id: p.id, ref: k.id }); };
      acts.append(sw);
    }
    if (!k.active || several) {
      const rm = el("button", "text quiet", t("Remove"));
      rm.onclick = () => accountAction("keys/remove", { id: p.id, ref: k.id }, t("Key removed"));
      acts.append(rm);
    }
    if (k.active) acts.append(el("span", "using", several ? t("First") : t("In use")));
    else if (k.on) {
      const first = el("button", "text", t("Make first"));
      first.onclick = () => { first.classList.add("busy"); accountAction("keys/use", { id: p.id, ref: k.id }, t("{name} tries {key} first", { name: p.name, key: k.name || k.masked })); };
      acts.append(first);
    }
    row.append(acts);
    if (restLine) row.append(restLine);
    if (amBox) row.append(amBox), row.classList.add("with-am");
    keySpend(row, p, k);
    list.append(row);
  }
  list.append(...folds.after);
  if (addingKey?.id === p.id && addingKey.bulk) {
    // many keys at once (361 on Discord): pasted one a line, or separated
    // by commas or spaces; those the provider has are passed over
    const box = el("div", "acc adding bulk");
    const keys = el("textarea", "bulk-keys");
    keys.value = addingKey.key || "";
    keys.rows = 5;
    keys.spellcheck = false;
    keys.placeholder = t("Paste the keys, one a line or separated by commas");
    const count = el("span", "hint bulk-count");
    const add = el("button", "text primary", t("Add"));
    const counted = () => {
      const n = splitKeys(keys.value).length;
      count.textContent = n ? t(n === 1 ? "1 key" : "{n} keys", { n }) : "";
      add.disabled = !n;
    };
    keys.oninput = () => { addingKey.key = keys.value; counted(); };
    counted();
    const go = async () => {
      if (!splitKeys(keys.value).length || add.classList.contains("busy")) return;
      saving(add, t("Adding…"));
      try {
        providers = await api("keys/import", { id: p.id, key: keys.value, protocol: addingKey.protocol || "" });
      } catch (e) {
        doneSaving(add);
        if (!editorError(e.message, "err")) statusErr(e);
        return;
      }
      const { added = 0, had = 0 } = providers;
      addingKey = null;
      renderProviders();
      state = await api("state").catch(() => state);
      renderAgents();
      saidMoved(had ? t("{n} keys added, {m} already there", { n: added, m: had }) : t("{n} keys added — each takes over when the ones before it run out", { n: added }));
    };
    add.onclick = go;
    keys.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) go(); else if (e.key === "Escape") { addingKey = null; renderProviders(); } };
    const one = el("button", "link", t("Add one key"));
    one.onclick = () => { addingKey = { id: p.id, name: "", key: "", protocol: addingKey.protocol }; renderProviders(); };
    const x = el("button", "text", t("Cancel"));
    x.onclick = () => { addingKey = null; renderProviders(); };
    const proto = protoPicker(p, addingKey.protocol || "", (v) => { addingKey.protocol = v; });
    const bar = el("div", "kb");
    bar.append(one);
    if (proto) bar.append(proto);
    bar.append(count, el("span", "grow"), x, add);
    box.append(keys, bar);
    list.append(box);
    queueMicrotask(() => keys.focus(NO_SCROLL));
  } else if (addingKey?.id === p.id) {
    const box = el("div", "acc adding");
    // the key is what's needed; a name is only for telling keys apart
    const name = input(addingKey.name, t("Name (optional), e.g. Team"));
    name.oninput = () => { addingKey.name = name.value; };
    const key = input(addingKey.key, t("paste an API key"), "password");
    key.oninput = () => { addingKey.key = key.value; };
    // several keys pasted into the one field: the box takes them all
    key.onpaste = (e) => {
      const text = e.clipboardData?.getData("text") || "";
      if (splitKeys(text).length < 2) return;
      e.preventDefault();
      addingKey = { id: p.id, name: "", key: text, protocol: addingKey.protocol, bulk: true };
      renderProviders();
    };
    const add = el("button", "text primary", t("Add"));
    // checking a key with its provider can take seconds: the button says
    // so with a spinner, not only a fade
    const go = async () => {
      if (add.classList.contains("busy")) return;
      saving(add, t("Adding…"));
      const id = await keyFingerprint(key.value.trim());
      if (await accountAction("keys/add", { id: p.id, name: name.value, key: key.value, protocol: addingKey.protocol || "" }, t("Key added — it takes over when the ones before it run out"))) {
        addingKey = null; justAdded = id; renderProviders(); setTimeout(() => { justAdded = ""; }, 2000);
      } else doneSaving(add);
    };
    add.onclick = go;
    for (const i of [name, key]) i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") go(); else if (e.key === "Escape") { addingKey = null; renderProviders(); } };
    const x = el("button", "text", t("Cancel"));
    x.onclick = () => { addingKey = null; renderProviders(); };
    const fields = el("div", "kf");
    fields.append(name, key);
    const proto = protoPicker(p, addingKey.protocol || "", (v) => { addingKey.protocol = v; });
    const bar = el("div", "kb");
    if (p.keysUrl) { const g = el("button", "link", t("Get a key ↗")); g.onclick = () => api("open", { url: p.keysUrl }); bar.append(g); }
    const many = el("button", "link", t("Paste several"));
    many.title = t("Add many keys at once, one a line or separated by commas");
    many.onclick = () => { addingKey = { id: p.id, name: "", key: "", protocol: addingKey.protocol, bulk: true }; renderProviders(); };
    bar.append(many);
    if (proto) bar.append(proto);
    bar.append(el("span", "grow"), x, add);
    box.append(fields, bar);
    list.append(box);
    queueMicrotask(() => key.focus());
  } else {
    list.append(addRow(t("Add another key"), () => { addingKey = { id: p.id, name: "", key: "" }; renderProviders(); }));
    // every key at once, one a line, for another magpie's Paste several
    // (@emilochen on X): the row is drawn by keyrates.js (copyAllKeysRow)
    list.append(...keyRateField(p, "copyAllKeysRow"));
  }
  // rows folded away keep their places when the shown ones are dragged
  if (fold.folded) list.accountOrder = p.keyList.map((k) => k.id);
  arrangeAccountRows(list, p);
  return list;
}

// keyFold: which of a provider's keys its list shows. Up to KEYS_FOLD all
// of them; past that the first KEYS_FIRST, or, opened, those the filter
// matches, KEYS_PAGE at most, so hundreds of rows are never drawn at once.
const KEYS_FOLD = 8, KEYS_FIRST = 5, KEYS_PAGE = 50;
let keysOpen = {}; // provider id → { q } while its whole list is open
function keyFold(p) {
  const all = p.keyList;
  if (all.length <= KEYS_FOLD) return { shown: all, folded: false };
  const open = keysOpen[p.id];
  if (!open) return { shown: all.slice(0, KEYS_FIRST), folded: true, open: false, matched: all };
  const matched = all.filter((k) => keyMatches(k, open.q));
  return { shown: matched.slice(0, KEYS_PAGE), folded: true, open: true, matched };
}
// keyMatches: a key the filter's words all find in its name, its masked
// key, or what it is (off, resting, and why)
function keyMatches(k, q) {
  const words = String(q || "").toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return true;
  const resting = k.rest && !k.rest.notice && new Date(k.rest.until) > Date.now();
  const text = [k.name, k.masked, k.on ? "" : "off " + t("turned off"),
    resting ? "resting " + t("resting") + " " + keyFail(k.rest) + " " + t(keyFail(k.rest)) + " " + (k.rest.status || "") : ""].join(" ").toLowerCase();
  return words.every((w) => text.includes(w));
}
// keyDead: a key the gateway is passing over for good reason, not a rate
// limit that ends by itself: its sign-in refused, or its credit gone
function keyDead(k) {
  return !!k.rest && !k.rest.notice && (k.rest.why === "auth" || k.rest.why === "credit") && new Date(k.rest.until) > Date.now();
}
// keyFoldRows: under the rows a folded list shows, All N keys; opened,
// above them the filter and removing many at once, and under them how many
// more the filter holds back
function keyFoldRows(p, fold) {
  const all = p.keyList;
  if (!fold.open) {
    const more = el("button", "acc keys-more");
    more.dataset.provider = p.id;
    const ic = el("span", "dot");
    ic.append(svg(CHEV, 10, 1.8));
    const on = all.filter((k) => k.on).length, dead = all.filter(keyDead).length;
    more.append(ic, el("span", "n", t("All {n} keys", { n: all.length })),
      el("span", "plan", [t("{n} in use", { n: on }), dead ? t("{n} failing", { n: dead }) : ""].filter(Boolean).join(" · ")));
    more.onclick = () => { keysOpen[p.id] = { q: "" }; renderProviders(); focusKeyFilter(p.id); };
    return { before: [], after: [more] };
  }
  const after = [];
  const bar = el("div", "keys-tools");
  bar.dataset.provider = p.id;
  const q = input(keysOpen[p.id].q, t("Filter {n} keys — name, key, off, resting…", { n: all.length }));
  q.className = "keys-filter";
  q.dataset.provider = p.id;
  q.setAttribute("aria-label", q.placeholder);
  // typing redraws the keys list around the filter, which stays in the
  // page: taken out and put back, an IME's text lands twice (#1055)
  q.oninput = () => {
    keysOpen[p.id].q = q.value;
    const list = q.closest(".accts.keys"), fresh = renderKeyAccounts(p);
    const fbar = fresh.querySelector(".keys-tools"), fq = fbar?.querySelector(".keys-filter");
    if (!list || !fq) { renderProviders(); return; }
    replaceKeeping(bar, [...fbar.childNodes].map((n) => n === fq ? q : n));
    list.className = fresh.className;
    replaceKeeping(list, [...fresh.childNodes].map((n) => n === fbar ? bar : n));
  };
  q.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Escape") { if (q.value) q.oninput(q.value = ""); else { delete keysOpen[p.id]; renderProviders(); } } };
  const count = el("span", "hint keys-count", fold.matched.length === all.length ? t("{n} keys", { n: all.length }) : t("{n} of {m} keys", { n: fold.matched.length, m: all.length }));
  const fewer = el("button", "text", t("Show fewer"));
  fewer.onclick = () => { delete keysOpen[p.id]; renderProviders(); };
  bar.append(q, count, el("span", "grow"));
  // removing many at once: those turned off, those failing for good, or
  // those the filter matches; the confirmation names them before they go
  const removeMany = (label, keys) => {
    if (!keys.length || keys.length === all.length) return null;
    const b = el("button", "text keys-remove", label);
    b.onclick = async () => {
      if (!await confirmRemoval(keys.map((k) => k.name || k.masked || k.id).join(", "),
        "This account or key will stop being used for requests. You will need to add it again to use it.")) return;
      b.classList.add("busy");
      accountAction("keys/remove-many", { id: p.id, refs: keys.map((k) => k.id) }, t("{n} keys removed", { n: keys.length }));
    };
    return b;
  };
  const off = all.filter((k) => !k.on), dead = all.filter(keyDead);
  const typed = String(keysOpen[p.id].q || "").trim() !== "";
  for (const b of [
    removeMany(t("Remove {n} turned off", { n: off.length }), off),
    removeMany(t("Remove {n} failing", { n: dead.length }), dead),
    typed ? removeMany(t("Remove the {n} matching", { n: fold.matched.length }), fold.matched) : null,
  ]) if (b) bar.append(b);
  bar.append(fewer);
  if (!fold.matched.length) after.push(el("div", "hint keys-none", t("No key matches")));
  else if (fold.matched.length > fold.shown.length) after.push(el("div", "hint keys-rest", t("{n} more — type to narrow them down", { n: fold.matched.length - fold.shown.length })));
  return { before: [bar], after };
}
function focusKeyFilter(id) {
  document.querySelector(`.keys-filter[data-provider="${CSS.escape(id)}"]`)?.focus(NO_SCROLL);
}

// splitKeys is the keys in text pasted at once, as provider.SplitKeys
// reads them: one a line, or separated by commas, semicolons or spaces.
function splitKeys(text) {
  const out = [];
  for (let f of String(text).split(/[,;，；\s\u3000]+/)) {
    f = f.replace(/^["'`]+|["'`]+$/g, "");
    if (f && !out.includes(f)) out.push(f);
  }
  return out;
}
// restShown: a rest in force, or a rate limit or quota whose rest ended
// before the limit did (r.notice, gateway.LimitNotice, @eachg0 on X):
// shown till the time the vendor named, or, with none, till the gateway
// drops it once the account or key answers again
const restShown = (r) => !!r && (r.notice && !(Date.parse(r.until) > 0) || new Date(r.until) > Date.now());
// a rest's line: why, till when, the vendor's words, Try now (#1869). A
// notice says when the limit resets, or since when, and has no Try now:
// nothing rests
function restLineOf(r, model, title, name, lifted) {
  const e = Date.parse(r.until) > 0, why = (r.status ? r.status + " " : "") + t(keyFail(r)), time = restBack(r.notice && !e ? r.at : r.until);
  const s = el("span", "key-rest", r.notice ? (model ? model + " " : "") + t(e ? "{why} · resets at {time}" : "{why} since {time}", { why, time }) : (model ? t("{model} resting · {why} · back at {time}", { model, why, time }) : t("Resting · {why} · back at {time}", { why, time })) + (r.probed ? " · " + t("checked in the background, back as soon as it answers") : ""));
  s.title = r.notice ? t(e ? "The gateway asks it again; this shows until the limit resets" : "The gateway asks it again; this shows until a request on it is answered") : title;
  const go = el("button", "text key-unrest", t("Try now"));
  go.title = t("Ends the rest: the next request asks it again. Refused again, it rests again.");
  go.onclick = async (e) => {
    e.stopPropagation();
    go.classList.add("busy");
    try {
      await api("gateway/unrest", { key: r.key });
      lifted();
      renderProviders();
      status(t("{key} is asked again from the next request", { key: name }), "ok");
    } catch (err) { go.classList.remove("busy"); statusErr(err); }
  };
  const line = el("div", "key-rest-line");
  line.append(s);
  if (r.error) line.append(Object.assign(el("span", "key-rest-said", r.error), { title: r.error }));
  if (!r.notice) line.append(go);
  return line;
}

const accountRestLines = (p, user) => {
  const u = String(user).toLowerCase(), rs = p.accountRests?.[u] || [];
  return rs.filter(restShown).map((r) => restLineOf(r, r.model, r.model ? t("Until then {model} goes to another account; its other models are used as before", { model: r.model }) : t("The gateway passes this account over until then, and tries the next one"), r.model ? r.model + " · " + user : user, () => p.accountRests[u] = rs.filter((x) => x !== r)));
};

// a key's rest, worded as the Routing page words a failure
const KEY_FAIL = { rate: "rate limited", credit: "out of credit", quota: "quota used up", other: "failed", auth: "sign-in required", verify: "needs verification", refused: "refused (safety filter)", proxy: "proxy not reachable", slow: "slow to start" };
// Rest.Rate: the vendor called it a rate limit
const keyFail = (r) => r.why === "quota" && r.rate ? KEY_FAIL.rate : KEY_FAIL[r.why] || "failed";

// protoPicker: which protocol a key works with. Some relays hand out one
// key for Anthropic and another for OpenAI; a key set to one is used on
// that endpoint only, and the gateway sends each request to the key that
// suits it. Only offered when the provider has more than one endpoint.
const PROTO_OPTS = [
  { v: "", pill: "Any protocol", name: "Any protocol", note: "Used on every endpoint" },
  { v: "anthropic", pill: "Anthropic", name: "Anthropic", note: "Messages API · Claude Code, Claude" },
  { v: "chat", pill: "Chat", name: "Chat Completions", note: "OpenAI API · GPT models, most agents" },
  { v: "responses", pill: "Responses", name: "Responses", note: "OpenAI Responses API · Codex" },
  { v: "gemini", pill: "Gemini", name: "Gemini", note: "Gemini API (generateContent) · Gemini CLI, Gemini models" },
];

// keyLacksURL is the protocol a key is set to when its provider has no URL
// for it (the pill's own name), else "".
function keyLacksURL(p, k) {
  if (!["anthropic", "chat", "responses", "gemini"].includes(k.protocol) || p[k.protocol]) return "";
  return t(PROTO_OPTS.find((o) => o.v === k.protocol).pill);
}

// protoPicker is the key row's protocol badge; clicking it drops a small menu
// that says what each choice is for.
function protoPicker(p, value, onChange) {
  value = value || "";
  const have = ["anthropic", "chat", "responses", "gemini"].filter((x) => p[x]);
  if (have.length < 2 && !value) return null;
  const opts = PROTO_OPTS.filter((o) => !o.v || have.includes(o.v) || o.v === value);
  const pill = el("button", "proto");
  pill.type = "button";
  pill.title = t("Some relays give out a key per protocol. Set it here and the gateway sends each request to the key that fits: Claude models to the Anthropic key, GPT models to the OpenAI one.");
  const paint = () => {
    pill.classList.toggle("set", !!value);
    pill.replaceChildren(el("span", "", t(opts.find((o) => o.v === value).pill)), svg(CHEV, 11, 1.6));
  };
  paint();
  pill.onclick = (e) => {
    e.stopPropagation();
    if (pill.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(pill, opts, value, (v) => {
      if (v !== value) { value = v; paint(); onChange(v); }
    });
  };
  return pill;
}


// keyPill is a key provider's row badge: the key in use, or how many are.
function keyPill(p) {
  const on = (p.keyList || []).filter((k) => k.on);
  if (on.length > 1) return t("{n} keys", { n: on.length });
  return on[0]?.name || p.key.masked;
}

// keyFingerprint is the id the backend gives a key, to greet a new one.
async function keyFingerprint(key) {
  try {
    const h = new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(key)));
    return [...h.slice(0, 5)].map((b) => b.toString(16).padStart(2, "0")).join("");
  } catch { return ""; }
}

// apiField is the draft's URL a custom provider's base URL fills, by the
// protocol chosen for it.
const apiField = { openai: "chat", responses: "responses", anthropic: "anthropic", gemini: "gemini", decide: "decide" };
// the Base URL's APIs as the custom provider's editor names them
const API_NAMES = { openai: "OpenAI compatible", responses: "OpenAI Responses", anthropic: "Anthropic compatible", gemini: "Gemini compatible", decide: "System One" };
// urlHint: the Base URL's placeholder for the API it is for
const urlHint = (api) => api === "anthropic" ? "https://…" : api === "gemini" ? "https://…/v1beta" : "https://…/v1";

// respellURL turns a base URL into the one protocol api is asked at: the
// root for Anthropic, which adds /v1 itself, …/v1 for OpenAI's two,
// …/v1beta for Gemini's (as Google's SDKs add it).
function respellURL(u, api) {
  u = withScheme(u).replace(/\/+$/, "");
  if (api === "anthropic") return u.replace(/\/v1$/, "");
  if (api === "decide") u = u.replace(/\/systemone$/, "");
  if (api === "gemini") return /^https?:\/\/[^/]+\/v1$/.test(u) ? u + "beta" : /^https?:\/\/[^/]+$/.test(u) ? u + "/v1beta" : u;
  return /\/v\d+[a-z]*$/.test(u) || !/^https?:\/\/[^/]+$/.test(u) ? u : u + "/v1";
}

async function providerAction(action, body, okMsg, base = "provider/") {
  if (action === "delete" && !await confirmRemoval(providers?.providers.find((p) => p.id === body.id)?.name || body.id,
    "Its saved configuration will be removed. Agents using it may switch to another provider or their default model.")) return false;
  try {
    const was = editing;
    providers = await api(base + action, body);
    dropSigningIn(was); // saved or removed, the editor takes its sign-in with it
    editing = null;
    draft = null;
    importing = null;
    adding = false;
    presetQuery = "";
    renderProviders();
    state = await api("state");
    renderAgents();
    saidMoved(okMsg);
    return true;
  } catch (e) {
    // a Remove may have gone through before what failed: the list as it is
    // now, and the editor of a provider gone closes, rather than stay open
    // on it for a second Remove to say there is no such provider
    if (action === "delete" && typeof editing === "string") {
      try {
        providers = await api("providers");
        if (!providers.providers.some((p) => p.id === editing)) {
          editing = null; draft = null;
          renderProviders();
          return statusErr(e);
        }
      } catch { /* the error below says enough */ }
    }
    if (!editorError(e.message, "err")) statusErr(e);
    for (const b of document.querySelectorAll(".editor .busy")) doneSaving(b);
  }
}

// saving shows a button's save under way, a spinner and what it is doing in
// place of its label (zola_xynb on X: Save asks the provider for its model
// list, which can take seconds, and a button only faded looked as if the
// click had done nothing); doneSaving puts the label back.
function saving(b, text) {
  b.dataset.label = b.textContent;
  b.classList.add("busy", "saving");
  b.setAttribute("aria-busy", "true");
  b.replaceChildren(svg(CLI_SPIN, 11, 1.8), el("span", "", text));
}

function doneSaving(b) {
  b.classList.remove("busy", "saving");
  b.removeAttribute("aria-busy");
  if (b.dataset.label !== undefined) { b.textContent = b.dataset.label; delete b.dataset.label; }
}

// a move done: what now runs on the plugin said, the agents read again
function saidMoved(okMsg, list = providers?.moved) {
  // one magpie couldn't move (its file unwritable) is still on the model
  // gone, and the change made all the same
  let stuck = false;
  const moved = (list || []).map((m) => {
    const who = m.field === "model" ? m.agent : m.agent + " " + m.field;
    if (m.error) { stuck = true; return t("{agent} is still on {model}, which magpie no longer serves: {error}", { agent: who, model: m.from, error: m.error }); }
    return m.to ? t("{agent} moved to {model}", { agent: who, model: m.to })
      : t("{agent} is back on its default", { agent: who });
  });
  const msg = [okMsg, ...moved].filter(Boolean).join(" · ");
  if (msg) status(msg, stuck ? "warn" : "ok", stuck ? 12000 : moved.length ? 9000 : undefined);
}

// editorError shows what went wrong inside the open provider editor, by its
// buttons, until the next edit or try; the page's status line sits behind
// the dialog. False when no editor is open.
function editorError(msg, kind = "err") {
  const ed = document.querySelector(".editor");
  if (!ed) return false;
  let box = ed.querySelector(".editor-error");
  if (!msg) { box?.remove(); return true; }
  if (!box) {
    box = el("div", "editor-error");
    box.setAttribute("role", "alert");
    const bar = ed.querySelector(":scope > .bar");
    bar ? bar.before(box) : ed.append(box);
    ed.addEventListener("input", () => box.remove(), { once: true });
  }
  box.className = "editor-error " + kind;
  box.textContent = msg;
  return true;
}

function slug(s) { return s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, ""); }
// groupSlug: a routing group's id as provider.GroupSlug derives it, the
// dots kept (gpt-6.1-sol, #968).
function groupSlug(s) { return s.toLowerCase().replace(/[^a-z0-9.]+/g, "-").replace(/\.{2,}/g, ".").replace(/^[-.]+|[-.]+$/g, ""); }
// withScheme: a typed address with its scheme certain, as provider.WithScheme
// has it: http or https already there stays, in any letter case, and is never
// given a second; one saved twice ("http://http://host") is one again; none
// gets def (none, when def is empty).
function withScheme(s, def) {
  s = (s || "").trim();
  return /^[a-z][a-z0-9+.-]*:\/\//i.test(s) ? s.replace(/^(?:https?:\/\/)*(https?)(?=:\/\/)/i, (_, x) => x.toLowerCase()) : s && def ? def + "://" + s : s;
}
function hostOf(u) { try { return new URL(withScheme(u, "https")).host; } catch { return ""; } }

// localAddress is a local server's address as typed, as provider.AtAddress
// takes it: its origin, http when no scheme is given, any path dropped; ""
// for nothing typed, null for what is no address.
function localAddress(s) {
  s = (s || "").trim();
  if (!s) return "";
  if (/\s/.test(s)) return null;
  try {
    const u = new URL(withScheme(s, "http"));
    if ((u.protocol !== "http:" && u.protocol !== "https:") || !u.hostname) return null;
    return u.protocol + "//" + u.host;
  } catch { return null; }
}
// hostSite: the head's link for a provider with no website, its base's
// origin and scheme (#2377); only a host with a dot or a port links
function hostSite(p) {
  const h = (p?.host || "").toLowerCase();
  if (!/[.:]/.test(h)) return "";
  for (const u of [p.chat, p.responses, p.anthropic, p.gemini, p.decide]) {
    // the host as provider.HostOf reads it: past the scheme, up to the path
    const m = /^(https?):\/\/([^/?#]*)/i.exec((u || "").trim());
    if (m && m[2].toLowerCase() === h) return m[1].toLowerCase() + "://" + m[2];
  }
  return "https://" + p.host;
}
// originOf is the origin of the first of a provider's URLs that is set.
function originOf(x) {
  for (const u of [x?.chat, x?.responses, x?.anthropic]) {
    if (!u) continue;
    try { const v = new URL(u); return v.protocol + "//" + v.host; } catch {}
  }
  return "";
}
// movedURLs is a local server's URLs at the Address typed in its editor,
// moved from the ones it opened with, or null while the Address is the one
// it opened with or no address. Moved only then, and never into draft: URLs
// a saved one has apart (another app's, the CLI's) stay as they are after
// an Address is typed and put back.
function movedURLs(d) {
  if (!d?.addressFrom) return null;
  const at = localAddress(d.address);
  if (!at || at === d.addressWas) return null;
  const out = atAddress(d.addressFrom, at);
  // a decision endpoint typed in its own field is the user's: kept as typed
  // (and one with none has none to move)
  if (!out.decide || (d.decide !== undefined && d.decide !== d.addressFrom.decide)) delete out.decide;
  return out;
}
// atAddress is urls each moved to origin, its path kept.
function atAddress(urls, origin) {
  const out = {};
  for (const [k, v] of Object.entries(urls)) out[k] = v && origin ? v.replace(/^[a-z][\w+.-]*:\/\/[^/?#]*/i, origin) : v;
  return out;
}

// the sheet opens below the list: it unrolls on the rows' spring and the
// view goes down with it. The button stays at the view's foot however long
// the list is; with the sheet already open it takes the view down to it,
// and it steps aside while the sheet's head is in sight.
$("#addProvider").onclick = (e) => {
  const view = $("#view-providers"), sheet = $("#addSheet");
  if (!adding) {
    adding = true; reEdit(null);
    return unrollSheet(view, sheet, e);
  }
  if (!scrollOnPurpose(e, 700)) return;
  const from = view.scrollTop;
  const to = Math.min(from + sheet.getBoundingClientRect().top - view.getBoundingClientRect().top - 12, view.scrollHeight - view.clientHeight);
  if (calm()) { view.scrollTop = to; return; }
  const t0 = performance.now(), ease = (x) => 1 - Math.pow(1 - x, 3);
  let set = from;
  const step = (now) => {
    if (Math.abs(view.scrollTop - set) > 2) return; // the reader took it
    const x = Math.min(1, (now - t0) / 520);
    view.scrollTop = Math.round(from + (to - from) * ease(x));
    set = view.scrollTop;
    if (x < 1) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
};
new IntersectionObserver(([en]) => {
  $("#view-providers .after-list").classList.toggle("away", !en.target.hidden && en.isIntersecting);
}, { root: $("#view-providers") }).observe($("#addSheet"));

// closeAddSheet rolls the sheet up. The page doesn't hold on to the close
// clicked in it: what goes away goes, and the list ends at the view's foot as
// it did before the sheet opened. Held, the view kept the sheet's height as
// empty room under the list (the blank #433 was about).
function closeAddSheet() {
  const view = $("#view-providers"), sheet = $("#addSheet");
  if (!adding) return;
  if (held?.v === view) held = null;
  setRoom(view, 0);
  addReturnPick = null;
  rollUpSheet(sheet, () => {
    adding = false; editing = null; draft = null; presetQuery = "";
    renderProviders();
    setRoom(view, 0);
    // back from stepping aside now, not when the observer next looks, so it
    // can take the focus
    view.querySelector(".after-list").classList.remove("away");
    $("#addProvider").focus(NO_SCROLL);
  });
}
$("#addSheet").addEventListener("click", (e) => {
  addReturnPick = e.target.closest("[data-pick]")?.dataset.pick || null;
}, true);

// unrollSheet grows a new sheet at a view's foot, scrolling the view by
// the room it has made until its top is 12px under the view's; the reader
// scrolling takes over
function unrollSheet(view, sheet, e) {
  const from = view.scrollTop, room = view.scrollHeight - view.clientHeight;
  const to = Math.max(from, Math.min(from + sheet.getBoundingClientRect().top - view.getBoundingClientRect().top - 12, room));
  const h = sheet.offsetHeight;
  // how tall the sheet is when it reaches the view's foot, where the view
  // can start to move: from there the view goes down as it grows
  const x0 = Math.max(0, h - (room - from));
  const go = scrollOnPurpose(e, ROW_OPEN.ms + 300); // opened by a click, not by code
  if (!h || calm()) { if (go) view.scrollTop = to; return; }
  const pad = getComputedStyle(sheet);
  sheet.style.overflow = "hidden";
  const grow = sheet.animate([
    { height: "0px", paddingTop: "0px", paddingBottom: "0px" },
    { height: h + "px", paddingTop: pad.paddingTop, paddingBottom: pad.paddingBottom },
  ], { duration: ROW_OPEN.ms + 60, easing: `cubic-bezier(${ROW_OPEN.ease})` });
  for (const c of sheet.children) {
    c.animate([{ opacity: 0, transform: "translateY(-6px)" }, { opacity: 1, transform: "none" }],
      { duration: 260, delay: 40, easing: "cubic-bezier(.23, 1, .32, 1)", fill: "backwards" });
  }
  // what the view is at once the sheet starts at no height: a page that
  // was scrolled to its end is clamped shorter (WebKit), not moved by the reader
  let set = view.scrollTop;
  const follow = () => {
    if (!go || Math.abs(view.scrollTop - set) > 2) return; // the reader took it
    const done = grow.playState === "finished";
    view.scrollTop = Math.round(from + (to - from) * (done ? 1 : Math.min(1, Math.max(0, sheet.offsetHeight - x0) / (h - x0))));
    set = view.scrollTop; // as far as there was room for
    if (!done) requestAnimationFrame(follow);
  };
  const end = () => { sheet.style.overflow = ""; };
  grow.finished.then(() => { end(); follow(); }, end);
  requestAnimationFrame(follow);
}

// unrollInView: the agents' scroll unrolls under the button clicked for it,
// and in a view with no more room below (the panel at its tallest, the
// window scrolled to its end) the view goes down with it, led by the scroll's
function unrollInView(fold, button, e) {
  const v = fold.closest(".view");
  if (!v || !scrollOnPurpose(e, UNROLL.ms + 400)) return;
  let set = v.scrollTop;
  const until = performance.now() + UNROLL.ms + 300;
  const step = () => {
    if (Math.abs(v.scrollTop - set) > 2) return false; // the reader took it
    const b = v.getBoundingClientRect(), pad = parseFloat(getComputedStyle(v).paddingBottom) || 0;
    const want = v.scrollTop + Math.min(fold.getBoundingClientRect().bottom + pad - b.bottom, button.getBoundingClientRect().top - b.top - 4);
    const to = Math.round(Math.max(set, Math.min(want, v.scrollHeight - v.clientHeight)));
    if (to !== v.scrollTop) v.scrollTop = to;
    set = v.scrollTop;
    return true;
  };
  // on each frame's layout, before it is painted, as well as on the frame
  const grown = new ResizeObserver(() => { if (!step()) grown.disconnect(); });
  grown.observe(fold);
  const frame = () => {
    if (step() && performance.now() < until) requestAnimationFrame(frame);
    else grown.disconnect();
  };
  requestAnimationFrame(frame);
}

// rollUpSheet closes it the other way, quicker, and then does what closing
// it does.
function rollUpSheet(sheet, then) {
  if (calm()) return then();
  const pad = getComputedStyle(sheet);
  sheet.style.overflow = "hidden";
  const a = sheet.animate([
    { height: sheet.offsetHeight + "px", paddingTop: pad.paddingTop, paddingBottom: pad.paddingBottom, opacity: 1 },
    { height: "0px", paddingTop: "0px", paddingBottom: "0px", opacity: 0 },
  ], { duration: ROLLUP.ms - 80, easing: `cubic-bezier(${ROLLUP.ease})`, fill: "forwards" });
  // held shut until it is hidden, then let go, so it is never seen whole again
  const done = () => { then(); a.cancel(); sheet.style.overflow = ""; };
  a.finished.then(done, done);
}


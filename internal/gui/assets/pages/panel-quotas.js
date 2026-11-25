// Allowances/quotas loading, history curves, refresh, tray panel views, and shared Usage ledger/chart helpers.

// the panel brought up on its Allowances tab is the reader opening them
// (#1588); the page loaded while the panel is still put away is not
function panelQuotasNow(again) {
  panelTab === "usage" && !document.hidden && (again || document.hasFocus()) ? quotasOpened() : loadQuotas();
}


// ---------- usage ----------

// The subscriptions' quotas come from the vendors and can take a while (or
// never come without a proxy), so they load on their own and the local log
// never waits for them. They don't depend on the period either.
// (quotas, quotasAt, and quotasKept are declared in app.js with core state.)
if (mode === "panel") { const none = [], k = kept("panelQuotas", none); if (k !== none) { quotas = k; quotasKept = true; } }
let quotaHist = []; // each account's windows over time, for the curves (#651)
// quotasOpened: the reader opened what shows the allowances (the Usage
// page's Overview, the tray panel's Allowances tab, a menu bar cell, either
// brought back to the front): an asked read (#1588, #1518), which reads
const QUOTAS_OPEN_GAP = 30e3;
let quotasAskedAt = -Infinity;
function quotasOpened() {
  return loadQuotas(performance.now() - quotasAskedAt >= QUOTAS_OPEN_GAP);
}

// A load is never swallowed by a lesser one on its way. A stale answer
// (X-Magpie-Reading) is asked again every 1.5s, 30s at most (#959).
let quotasLoading = null, quotasLater = 0, quotasTries = 0;
// accounts the gateway is reading yet (X-Magpie-Reading, asked again):
// their cards keep the room they had (usageWaiting in page.js)
let quotasReading = false;
let quotaRefreshVersion = 0;
const quotaRefreshVersions = new Map();
function loadQuotas(asked, again) {
  const r = (a) => (a === "all" ? 2 : +!!a);
  if (quotasLoading && r(asked) <= r(quotasLoading.asked)) return quotasLoading;
  if (asked) { quotasAskedAt = performance.now(); quotaCycleHolds.clear(); }
  if (!again) quotasTries = 0;
  let reading = false, same = false, began;
  const p = Promise.resolve(quotasLoading).catch(() => {})
    .then(() => {
      began = quotaRefreshVersion;
      // the curves come on their own: the allowances now never wait for
      // them (a remote magpie's history can take seconds; #3192)
      loadQuotaHist();
      return api("usage/quotas" + (asked ? "?asked=1" + (asked === "all" ? "&all=1" : "") : ""), undefined, (h) => { reading = h.get("X-Magpie-Reading") === "1"; });
    })
    .then((q) => {
      // an answer that isn't a list of cards is a read that failed: what
      // was read before stays, as it does when the read is refused
      if (q != null && !Array.isArray(q)) { quotas = quotas || []; quotasKept = reading = false; return; }
      q = keepRefreshedQuotas(q || [], began);
      // Whole-page reads are serialized; no older one still needs these
      // markers. A card reply must not retire them while a GET is pending.
      for (const [key, version] of quotaRefreshVersions) if (version <= began) quotaRefreshVersions.delete(key);
      same = !!again && !!quotas && JSON.stringify(q || []) === JSON.stringify(quotas);
      quotas = q || []; quotasAt = Date.now(); quotasKept = false;
      if (mode === "panel") try { localStorage.setItem("magpie.panelQuotas", JSON.stringify(quotas)); } catch {}
    }, () => { quotas = quotas || []; quotasKept = reading = false; })
    .finally(() => {
      if (quotasLoading === p) quotasLoading = null;
      quotasReading = reading && quotasTries < 20;
      if (!same) renderQuotas(true);
      if (view === "usage") loadUpstream();
      globalThis.markBalances?.();
      if (reading && !quotasLater && ++quotasTries <= 20) quotasLater = setTimeout(() => { quotasLater = 0; loadQuotas(false, true); }, 1500);
      if (mode === "panel" && state?.agents && !panelAccts) panelAccounts();
    });
  p.asked = asked;
  quotasLoading = p;
  if (mode !== "panel") globalThis.quotaReading?.(p);
  return p;
}

// loadQuotaHist reads the allowances' history for the curves, and draws
// them again only when it differs from what is drawn, or on its first
// answer, an empty one too (the cards stop waiting on it: usageWaiting).
// Of two reads on their way, the later asked is the one that stands.
let quotaHistSeq = 0, quotaHistV = 0;
function loadQuotaHist() {
  const seq = ++quotaHistSeq;
  return api("usage/quotas/history?days=45").then((h) => {
    if (seq !== quotaHistSeq || !h || quotaHistV && JSON.stringify(h) === JSON.stringify(quotaHist)) return;
    quotaHist = h; quotaHistV++;
    if (quotas) renderQuotas(true);
  }, () => {});
}

// A whole-page reply can have left the backend before a card's refresh
// completed. Keep each card refreshed since this read began, including a
// card the older reply did not yet contain. A later read may replace it.
function keepRefreshedQuotas(next, began) {
  const kept = new Map((quotas || []).filter(q => quotaRefreshVersions.get(usageAcctKey(q)) > began).map(q => [usageAcctKey(q), q]));
  const out = next.flatMap(q => {
    const key = usageAcctKey(q), newer = kept.get(key);
    kept.delete(key);
    // A protected key with no current card was removed or replaced by a
    // newly named account. An older response cannot bring it back.
    return newer ? [newer] : quotaRefreshVersions.get(key) > began ? [] : [q];
  });
  return out.concat([...kept.values()]);
}

// Picked days, "2026-10-01..2026-10-07T18:00", both in, in this computer's
// zone (usage.RangeOf): periodDays is their days and minutes, or null.
function periodDays(p) {
  const m = /^([\d-]{10})(?:T([\d:]{5}))?\.\.([\d-]{10})(?:T([\d:]{5}))?$/.exec(p || "");
  return m ? { from: m[1], to: m[3], fromAt: m[2] || "", toAt: m[4] || "" } : null;
}
const dayOfKey = (k) => new Date(k + "T12:00:00");
// a count as a short number: 133M, and 1.33 亿, 68.1 万 in Chinese with
// Settings' 万/亿 units (chineseUnits), 億 and 萬 in Traditional — every
// count on the Usage page and in the panel, tokens or requests, says it
// this one way
let chineseUnits = false;
function fmtN(n) {
  if ((locale === "zh" || locale === "zh-TW") && chineseUnits) {
    const tw = locale === "zh-TW";
    if (n >= 1e8) return +(n / 1e8).toFixed(2) + (tw ? " 億" : " 亿");
    if (n >= 1e4) return +(n / 1e4).toFixed(1) + (tw ? " 萬" : " 万");
    return String(n);
  }
  if (n >= 1e9) return (n / 1e9).toFixed(2) + "B";
  if (n >= 1e7) return Math.round(n / 1e6) + "M";
  if (n >= 1e6) return (n / 1e6).toFixed(1) + "M";
  if (n >= 1e5) return Math.round(n / 1e3) + "K";
  if (n >= 1e3) return (n / 1e3).toFixed(1) + "K";
  return String(n);
}
// Costs are stored in USD. The CNY display uses the last positive rate
// from /api/state or /api/settings (see applyPrefs).
let currency = "usd";
let fx = { rate: 0 };
const costInYuan = () => currency === "cny" && fx.rate > 0;
function fmtCost(t) {
  // no cost read (null, or a reply without one) is unknown: nothing shown,
  // not $0 and not a throw that stops the page drawing (#3406)
  if (typeof t.cost !== "number" || (!t.cost && t.unpriced)) return "";
  let c = t.cost, sign = "$";
  if (costInYuan()) { c *= fx.rate; sign = "¥"; }
  // at least two decimals (shangyuan0818 on X), a sub-mill amount to its
  // first two digits rather than $0.000
  const s = c.toFixed(c >= 1 ? 2 : c > 0 && c < 1e-3 ? 1 - Math.floor(Math.log10(c)) : 3);
  return sign + s + (t.unpriced ? "+" : "");
}
const tokensOf = (t) => t.input + t.output;

// magpie's own requests (#1839): the ones it made by itself, not an agent —
// a routing group's classifier, a web search, an image description — which
// go to the same keys and accounts as the agents' and count against them,
// told apart wherever usage is shown: a mark on magpie's rows, and how many
// of a model's, a key's or an account's calls were its own
function ownWhy() {
  return t("Requests magpie made by itself, not an agent: a routing group's classifier, a web search or an image description. They count against the key or account like any other request.");
}
function ownBadge() {
  const b = el("span", "own-badge", t("magpie's own"));
  b.title = ownWhy();
  return b;
}
// ownLine is an account card's line saying how many of the period's
// requests to it magpie made by itself, from the Overview's summary: the
// account's own, or for a card of no account the provider's
function ownLine(sub) {
  const user = (sub.user || "").toLowerCase();
  let n = 0;
  for (const g of usage?.accounts || []) {
    if (g.provider === sub.provider && (!user || (g.account || "").toLowerCase() === user)) n += g.own?.calls || 0;
  }
  if (!n) return null;
  const line = el("div", "quota-own");
  line.append(ownBadge(), el("span", "", t(n === 1 ? "{n} request in this period was magpie's own" : "{n} requests in this period were magpie's own", { n: fmtN(n) })));
  line.title = ownWhy();
  return line;
}

// lazy: drawn only if what the panel shows changed (#3192)
function renderQuotas(lazy) {
  renderPanelQuota(lazy);
  // the tray panel never shows the Usage page: its cards and curves are
  // not drawn there unseen (#3192)
  if (mode === "panel") return;
  const subscriptions = $("#subscriptionUsage");
  const restoreFlash = keepQuotaFlash(subscriptions);
  const restoreRefresh = keepQuotaRefresh(subscriptions);
  const was = [...subscriptions.children];
  subscriptions.replaceChildren();
  // the allowances' heading: used or left, shown with a card that has one
  $("#quotaHead").hidden = !!quotas && !quotas.length;
  const pick = $("#quotaMode");
  pick.hidden = !quotas?.some((q) => !q.error && q.windows?.length);
  if (!pick.hidden) {
    pick.replaceChildren();
    for (const [left, name] of [[false, "Used"], [true, "Left"]]) {
      const b = el("button", "opt" + (left === quotaLeft ? " on" : ""), t(name));
      b.title = t(left ? "Show how much of each window is left" : "Show how much of each window is used");
      b.onclick = () => { if (left !== quotaLeft) setQuotaLeft(left); };
      pick.append(b);
    }
    slide(pick, "quotaMode");
  }
  const views = $("#quotaView");
  views.hidden = !quotas?.length;
  if (!views.hidden) {
    views.replaceChildren(...[["cards", "Cards"], ["table", "Table"]].map(([v, name]) => {
      const b = el("button", "opt" + (v === quotaView ? " on" : ""), t(name));
      b.onclick = () => { if (v !== quotaView) { quotaView = v; keep("quotaView", v); renderQuotas(); } };
      return b;
    }));
    slide(views, "quotaView");
  }
  renderQuotaTrend();
  renderQuotaHid();
  if (!quotas) {
    subscriptions.hidden = false;
    for (let i = 0; i < 2; i++) {
      const card = el("div", "subscription-card skeleton-card");
      card.append(el("span", "skeleton sk-title"), el("span", "skeleton sk-line"), el("span", "skeleton sk-line short"));
      subscriptions.append(card);
    }
    packUsageNow(subscriptions);
    restoreRefresh();
    return;
  }
  if (usageArranging) { usageRenderPending = true; restoreRefresh(); return; }
  // less the ones hidden from it (overviewCards, the Usage page's)
  const shown = overviewCards(quotas);
  subscriptions.hidden = !shown.length;
  // the table: a row an account, in the cards' order
  const rows = quotaView === "table" && shown.length && (magpieCore.quotaTable ? magpieCore.quotaTable(byUsageOrder(keyCards(shown))) : void quotaTableJS());
  subscriptions.classList.toggle("tabled", !!rows);
  if (rows) {
    usagePack.disconnect();
    usagePacked = null;
    subscriptions.classList.remove("packed");
    subscriptions.style.gridTemplateColumns = "";
    subscriptions.append(rows);
    restoreFlash();
    restoreRefresh();
    return;
  }
  // an agent with several accounts is one card, a section per account
  const groups = [];
  keepIcons(...was);
  for (const sub of byUsageOrder(keyCards(shown))) {
    const g = sub.user && groups.find((x) => x[0].user && x[0].provider === sub.provider);
    if (g) g.push(sub); else groups.push([sub]);
  }
  for (const subs of groups) {
    const first = subs[0];
    // several accounts: each in full or in brief, its bars without the
    // rest (whqtian, ARNO)
    const several = subs.length > 1;
    const card = el("div", "subscription-card" + (first.user ? " several" : ""));
    card.dataset.key = first.provider;
    card.dataset.provider = first.provider;
    if (!first.user) card.dataset.card = first.provider;
    if (!first.user && first.balanceCard) card.dataset.balCard = first.balanceCard;
    const head = el("div", "subscription-head");
    head.append(groups.length > 1 ? usageHandle(first, card) : icon(first.icon), el("b", "", quotaName(first)));
    // a card with no account's name (a plugin's ZCode): named in its head
    if (!first.user && first.alias) head.append(...quotaWho(first));
    if (!first.user && (first.plan || first.until)) head.append(planSpan(first));
    card.append(head);
    quotaCardMenus(card, subs); // the card's hide menu (page.js)
    // a provider's keys: past a few, the rest folded behind the foot's
    // button, the sum in its head (361 on Discord: OpenRouter's, very long)
    const keys = several && subs.every((q) => !q.windows?.length && !q.plan) && subs.some((q) => q.balance);
    const sum = keys && keysSum(subs);
    if (sum) {
      const s = el("span", "quota-sum", t("{sum} in all", { sum }));
      s.title = keysSumTip(subs);
      head.append(s);
    }
    const all = !keys && several && quotaAllOf(subs);
    if (all) card.append(all);
    const shut = all && magpieCore.quotaAllFolded(first.provider); // quotaall.js
    // many accounts (Linx on X: twenty-odd): the same, each a row
    const accts = !shut && !keys && several && subs.length > ACCTS_FOLD;
    const folded = shut ? new Set(subs) : keys ? keysFolded(subs) : accts ? acctsFolded(subs) : new Set();
    // one account or key folds from its head, in brief its windows alone;
    // folded cards are packed to one height (PILIHU2023 on X): one account,
    // or several under All N accounts, a row; several in brief, whole rows.
    // One with no figures (a plan alone) has nothing to fold
    const figures = !several && (first.windows?.length || first.balance);
    const lone = figures && !usageAcctOpen(first, subs);
    if (lone || shut || several && !keys && subs.every((q) => !usageAcctOpen(q, subs))) card.dataset.folded = several && !shut ? "n" : 1;
    for (const sub of subs) {
      if (folded.has(sub)) continue;
      // "Every model" by the account, or the card's name: where the click
      // was, whichever way the meters under it grow or shrink
      const brief = !usageAcctOpen(sub, subs);
      const history = !brief && quotaHistoryView(sub);
      const shownSub = history ? quotaHistoryCard(sub, history) : sub;
      const [meters, every] = history ? [quotaWindows(shownSub), null] : familyQuota(sub);
      // of several, each account a card of its own in the provider's
      // (normalcoder_ on X: a hairline between them didn't tell them
      // apart); a provider's keys, a balance a line, stay lines
      const box = several && !keys ? card.appendChild(el("div", "subscription-acct")) : card;
      if (sub.user) {
        const who = el("div", "subscription-account" + (brief ? " brief" : ""));
        who.dataset.card = trayCardID(sub);
        if (sub.balanceCard) who.dataset.balCard = sub.balanceCard;
        who.append(...quotaWho(sub));
        const warm = quotaWarm(sub);
        if (warm) who.append(warm);
        // in brief, its resets and whether it uses them by itself (#719);
        // one card folded shows its figures alone
        const auto = brief && several && autoResetBrief(sub);
        if (auto) who.append(auto);
        if (sub.plan || sub.until) who.append(planSpan(sub));
        if (every) who.append(every);
        if (several) who.append(usageAcctFold(sub, !brief));
        box.append(who);
      } else if (every) head.append(every);
      // in brief: each window's name, figure and bar, when it resets in
      // its tooltip; the curve and the rest only in full
      if (brief) meters.classList.add("brief");
      box.append(meters);
      // a remote magpie's gateway key: what its windows don't say (#1547)
      const keyLine = !brief && !history && keyLimitLine(sub);
      if (keyLine) box.append(keyLine);
      // how many of the period's requests to it magpie made itself (#1839)
      const own = !brief && !history && ownLine(sub);
      if (own) box.append(own);
      // WorkBuddy's, Trae CN's or MiniMax Code's daily check-in, how this account's went,
      // and the switch for it, on the card rather than only in Settings
      // (#694); the switch on the first card of each vendor's
      if (sub.checkins && !history) box.append(checkinRow(sub, sub === subs.find((x) => x.checkins && (x.checkinBy || "") === (sub.checkinBy || "")), subs));
      // what was left over time, against an even burn (#651)
      const curve = !brief && !sub.error && quotaCurve(sub);
      if (curve) box.append(curve);
      // the account's credits, day by day, as magpie counted them (#568):
      // each pool on its own, named when there are several (#3321)
      if (!brief && !history && sub.daily && !sub.error) {
        const pools = [sub.daily, ...(sub.moreDaily || [])];
        for (const d of pools) box.append(creditDays(d, pools.length > 1));
      }
      // what is left besides the windows, under them
      if (!history && sub.balance && sub.windows?.length && !sub.error) box.append(balanceRow(sub, "What is left on the account besides its windows", false));
      // the balance over time, and when it runs out at that pace
      const spend = !brief && !history && !sub.error && balanceCurve(sub);
      if (spend) box.append(spend);
      // when the windows were read: "Updated 3 min ago", or the time of
      // ones standing in for a reading that failed just now (#802; a
      // balance alone says it in its row)
      const read = !brief && sub.windows?.length && !sub.error && readWhen(shownSub, true);
      if (read) box.append(read);
      if (!brief && !history && sub.resets?.count) {
        const r = el("div", "quota-resets");
        r.append(resetsWords(sub.resets, sub));
        // Only Codex resets can be spent here.
        if (codexResetCard(sub)) {
          const use = el("button", "text", t("Use a reset"));
          use.title = resetUseTitle(sub);
          use.onclick = () => askReset(sub);
          r.append(use);
        }
        box.append(r);
      }
      // the account's standing say on its resets, held or not (#719)
      const policy = !brief && !history && autoResetRow(sub, "quota-autoreset");
      if (policy) box.append(policy);
      // and on its credits, when its windows run out
      const credits = !brief && !history && creditsRow(sub, "quota-credits");
      if (credits) box.append(credits);
    }
    // in the head, of the keys in sight (the foot's has the folded)
    if (several) {
      const m = head.appendChild(usageMore(folded.size && !shut ? subs.filter((q) => !folded.has(q)) : subs, "text quota-more"));
      // kept in its room: the strip stays put
      if (shut) { m.inert = true; m.style.visibility = "hidden"; }
    }
    if (figures) head.append(usageAcctFold(first, !lone));
    head.append(quotaCardMore(card, subs)); // its menu, where it is seen (page.js)
    if (keys && (folded.size || usageKeysAll.has(first.provider))) card.append(keysMore(first.provider, folded.size));
    if (accts && (folded.size || usageAcctsAll.has(first.provider))) card.append(acctsMore(first.provider, folded.size));
    subscriptions.append(card);
  }
  keptIcons = null;
  markUpstream();
  packUsageNow(subscriptions);
  restoreFlash();
  restoreRefresh();
  requestAnimationFrame(focusQuotaCard);
}

// A subscription's accounts: one in full (the last to answer), the others
// in brief (whqtian, ARNO); the panel leaves those out. Remembered per
// account (magpie.usageAccounts), and what the card's button opened
// (magpie.usageAcctsOpened) so its fold folds only those.
let usageOpen, usageAccts, usageByMore;
const usageFolds = () => { usageOpen = new Set(kept("usageOpen", [])); usageAccts = kept("usageAccounts", {}); usageByMore = new Set(kept("usageAcctsOpened", [])); };
usageFolds();
addEventListener("storage", (e) => {
  if (["magpie.usageOpen", "magpie.usageAccounts", "magpie.usageAcctsOpened"].includes(e.key)) { usageFolds(); renderQuotas(); }
});
function usageShown(subs) {
  let pick = subs[0];
  for (const q of subs) if (q.lastServedAt && (!pick.lastServedAt || q.lastServedAt > pick.lastServedAt)) pick = q;
  return pick;
}
const usageAcctKey = (q) => q.provider + "\n" + (q.user || "").toLowerCase();
// usageAcctOpen: whether an account of a card with several is in full
function usageAcctOpen(q, subs) {
  const v = usageAccts[usageAcctKey(q)];
  if (typeof v === "boolean") return v;
  return usageOpen.has(q.provider) || q === usageShown(subs);
}
// setUsageAccts: the accounts in list in full (open true) or in brief;
// byMore: true when the card's button opened them, false when it or
// anything else did (an account's own fold, a menu bar cell asking for it)
function setUsageAccts(list, open, byMore = false) {
  for (const q of list) {
    usageAccts[usageAcctKey(q)] = typeof open === "function" ? open(q) : open;
    if (byMore) usageByMore.add(usageAcctKey(q)); else usageByMore.delete(usageAcctKey(q));
  }
  keep("usageAccounts", usageAccts);
  keep("usageAcctsOpened", [...usageByMore]);
  renderQuotas();
}
// A card of a provider's keys shows the first three, and any in full,
// the rest behind "Show N more keys" at its foot, which opens them in
// place; remembered by provider (magpie.usageKeysAll). One more alone
// isn't folded: the button would take the room the key does.
const KEYS_SHOWN = 3;
const usageKeysAll = new Set(kept("usageKeysAll", []));
function keysFolded(subs) {
  if (usageKeysAll.has(subs[0].provider)) return new Set();
  const shown = new Set(subs.filter((q) => usageAcctOpen(q, subs)));
  for (const q of subs) if (shown.size < KEYS_SHOWN) shown.add(q);
  const rest = subs.filter((q) => !shown.has(q));
  return new Set(rest.length > 1 ? rest : []);
}
function keysMore(provider, n) {
  const b = el("button", "text quota-keys-more", n ? t("Show {n} more keys", { n }) : t("Show fewer keys"));
  b.type = "button";
  b.setAttribute("aria-expanded", String(!n));
  b.onclick = () => {
    if (n) usageKeysAll.add(provider); else usageKeysAll.delete(provider);
    keep("usageKeysAll", [...usageKeysAll]);
    renderQuotas();
    backToReader($("#view-usage"));
  };
  return b;
}
// over ACCTS_FOLD accounts: the first ACCTS_SHOWN, the rest behind "Show N
// more accounts" (magpie.usageAcctsAll)
const ACCTS_FOLD = 8, ACCTS_SHOWN = 5;
const usageAcctsAll = new Set(kept("usageAcctsAll", []));
function acctsFolded(subs) {
  if (usageAcctsAll.has(subs[0].provider)) return new Set();
  const shown = new Set(subs.slice(0, ACCTS_SHOWN));
  for (const q of subs) {
    if (usageAcctOpen(q, subs)) shown.add(q);
    // the check-in switch is on the first account of each vendor's (checkinRow)
    if (q.checkins && q === subs.find((x) => x.checkins && (x.checkinBy || "") === (q.checkinBy || ""))) shown.add(q);
  }
  return new Set(subs.filter((q) => !shown.has(q)));
}
function acctsMore(provider, n) {
  const b = el("button", "text quota-keys-more quota-accts-more", n ? t(n === 1 ? "Show 1 more account" : "Show {n} more accounts", { n }) : t("Show fewer accounts"));
  b.type = "button";
  b.setAttribute("aria-expanded", String(!n));
  b.onclick = () => {
    if (n) usageAcctsAll.add(provider); else usageAcctsAll.delete(provider);
    keep("usageAcctsAll", [...usageAcctsAll]);
    renderQuotas();
    backToReader($("#view-usage"));
  };
  return b;
}
// the card's button: the accounts in brief (or, in the panel, left out) in
// full, its count the ones it opens; or, every one in full, the ones it
// opened back in brief (none of them: every one but the one in sight). An
// account's own fold leaves the button's count and fold as they are.
function usageMore(subs, cls) {
  const closed = subs.filter((q) => !usageAcctOpen(q, subs));
  const panel = mode === "panel";
  // the panel draws the one in sight when none is in full
  const n = closed.length - (panel && closed.length === subs.length ? 1 : 0);
  const pick = usageShown(subs);
  const opened = subs.filter((q) => usageByMore.has(usageAcctKey(q)));
  const fold = opened.length ? opened : subs.filter((q) => q !== pick);
  // with none in full, "the other" accounts would be all of them
  const label = n
    ? (panel ? (n === 1 ? "Show 1 more account" : "Show {n} more accounts")
      : n === subs.length ? "Show all {n} accounts in full"
      : (n === 1 ? "Show 1 more account in full" : "Show {n} more accounts in full"))
    : (panel ? "Show fewer accounts" : fold.length === subs.length ? "Show every account in brief" : "Show the other accounts in brief");
  const b = el("button", cls, t(label, { n }));
  b.type = "button";
  b.setAttribute("aria-expanded", String(!n));
  b.onclick = () => {
    if (n) setUsageAccts(closed, true, true); else setUsageAccts(fold, false);
    if (!panel) backToReader($("#view-usage"));
  };
  return b;
}
// an account's own fold, at its row's end: in full or in brief
function usageAcctFold(q, open) {
  const b = el("button", "quota-acct-fold");
  b.type = "button";
  b.append(svg(CHEV, 11, 1.6));
  b.setAttribute("aria-expanded", String(open));
  b.title = t(open ? "Show this account in brief" : "Show this account in full");
  b.onclick = () => {
    setUsageAccts([q], !open);
    backToReader($("#view-usage"));
  };
  return b;
}

// The Usage cards in their dragged order (usageOrder); the rest after, in
// provider.InProviderOrder. The tray's Usage tab follows it too.
function byUsageOrder(list) {
  const order = state.settings?.usageOrder || [];
  const rank = (q) => { const i = order.indexOf(q.provider); return i < 0 ? order.length : i; };
  return list.map((q, i) => [q, i]).sort(([a, i], [b, j]) => rank(a) - rank(b) || i - j).map(([q]) => q);
}

// keyCards puts a key's balance on its plan's card (#1658); a failed one
// keeps its own. balanceCard is its id, for the menu bar.
function keyCards(list) {
  list = sharedBalances(list);
  const plan = (q) => q.windows?.length && !q.balance && !q.error;
  const bal = (q) => q.balance && !q.windows?.length && !q.plan;
  const merged = new Map(), gone = new Set();
  for (const p of list) {
    if (!plan(p)) continue;
    const of = list.filter((b) => b.provider === p.provider && (b.from || "") === (p.from || "") && bal(b));
    const b = of.find((x) => p.user && x.user === p.user)
      || (!p.user && of.length === 1 && list.filter((x) => x.provider === p.provider && plan(x)).length === 1 ? of[0] : null);
    if (!b || b.error || b.asOf || gone.has(b)) continue;
    gone.add(b);
    merged.set(p, { ...p, balance: b.balance, balanceParts: b.balanceParts, balanceSplit: b.balanceSplit, balanceTrend: b.balanceTrend, balanceCard: trayCardID(b) });
  }
  return gone.size ? list.filter((q) => !gone.has(q)).map((q) => merged.get(q) || q) : list;
}

// usageHandle: a card's logo is its handle (drag, or Alt+arrows); a grip
// shows by it on hover.
let usageArranging = false, usageRenderPending = false;
function usageHandle(sub, card) {
  const b = el("button", "ag-handle us-handle");
  b.type = "button";
  b.setAttribute("aria-label", t("Arrange {agent}", { agent: sub.name }));
  b.title = t("Drag to reorder · Alt+arrow keys to move");
  b.append(icon(sub.icon));
  b.onkeydown = (e) => {
    const step = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 }[e.key];
    if (!e.altKey || !step) return;
    e.preventDefault();
    const keys = usageKeys();
    moveUsage(sub.provider, keys.indexOf(sub.provider) + step);
    // the cards were drawn anew: keep the keyboard on this one
    $(`#subscriptionUsage > [data-key="${CSS.escape(sub.provider)}"] .us-handle`)?.focus(NO_SCROLL);
  };
  b.onpointerdown = (e) => {
    if (usageArranging) return;
    const list = $("#subscriptionUsage");
    usageArranging = dragCards(e, b, card, list, [...list.children], (to) => moveUsage(sub.provider, to), () => {
      usageArranging = false;
      if (usageRenderPending) { usageRenderPending = false; renderQuotas(); }
    }, usageLayout);
    if (usageArranging) unpin($("#view-usage"));
  };
  return b;
}

// the subscriptions in the order on the page: the Usage page's cards, or
// in the panel the rows of its Allowances tab's arranging
const usageKeys = () => [...new Set([...(mode === "panel" ? $$("#panelQuota .pq-arow") : $("#subscriptionUsage").children)].map((c) => c.dataset.key))];

// moveUsage puts the card at index `to` among those on the page; what the
// order named that isn't on it now (an account signed out) keeps its place
// after them. Drawn at once, put back if the save fails.
async function moveUsage(key, to) {
  const keys = usageKeys();
  const from = keys.indexOf(key);
  if (from < 0 || to < 0 || to >= keys.length || to === from) return;
  keys.splice(to, 0, ...keys.splice(from, 1));
  const prev = state.settings;
  const order = [...keys, ...(prev.usageOrder || []).filter((k) => !keys.includes(k))];
  state.settings = { ...prev, usageOrder: order };
  unpin($("#view-usage"));
  renderQuotas();
  try {
    const s = await api("usage/arrange", { order });
    state.settings = { ...state.settings, usageOrder: s.usageOrder || [] };
  } catch (e) {
    state.settings = prev;
    renderQuotas();
    statusErr(e);
  }
}

// creditDays: what a window used each day of the period, from magpie's
// readings of the meter (a day before the first is unknown, not nothing).
// named: the window's name by the head, for a card with several.
function creditDays(daily, named) {
  const box = el("div", "credit-days");
  const { since, days, window: pool, unit } = daily;
  const by = new Map(days.map((d) => [d.day, d.used]));
  const key = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  const today = new Date();
  today.setHours(12, 0, 0, 0);
  // the period's days, the first from when counting began for All, a
  // picked range's own (#1492), its last 120 at most
  const range = periodDays(period);
  const last = range ? dayOfKey(range.to) : today;
  let n = range ? Math.round((last - dayOfKey(range.from)) / 864e5) + 1 : { today: 1, "last:24h": 2, "7d": 7, "30d": 30 }[period] || (/^last:(\d+)h$/.test(period) ? Math.ceil(+period.slice(5, -1) / 24) + 1 : 0);
  if (!n) n = Math.round((today - new Date(since + "T12:00:00")) / 864e5) + 1;
  n = Math.min(120, Math.max(1, n));
  const list = [];
  for (let i = n - 1; i >= 0; i--) {
    const d = new Date(last);
    d.setDate(d.getDate() - i);
    list.push({ day: key(d), date: d, used: by.get(key(d)) || 0, known: key(d) >= since });
  }
  const num = (v) => { try { if (unit) return new Intl.NumberFormat(intlLang(), { style: "currency", currency: unit.toUpperCase() }).format(v); } catch {} return (Math.round(v * 100) / 100).toLocaleString(intlLang()); };
  const dayName = (d) => d.toLocaleDateString(intlLang(), { month: "short", day: "numeric" });
  const sum = list.reduce((a, d) => a + d.used, 0);
  const head = el("div", "cd-head");
  const name = el("span", "", t(unit ? "Spent per day" : "Credits used per day") + (named && pool ? " · " + t(pool) : ""));
  name.title = t("Counted from magpie's readings of the vendor's meter, since {date}: what is used while magpie isn't reading it is counted on the day it next does", { date: dayName(new Date(since + "T12:00:00")) });
  head.append(name, el("b", "", n > 1 ? t("{n} in {days} days", { n: num(sum), days: n }) : range && range.to !== key(today) ? t("{n} on {date}", { n: num(sum), date: dayName(last) }) : t("{n} today", { n: num(sum) })));
  box.append(head);
  if (n > 1) {
    const bars = el("div", "cd-bars");
    const peak = Math.max(...list.map((d) => d.used), 0);
    for (const d of list) {
      const b = el("span", "cd-day" + (d.known ? "" : " unknown"));
      const fill = el("i");
      fill.style.height = d.known && peak ? Math.max(d.used ? 6 : 0, 100 * d.used / peak).toFixed(1) + "%" : "0%";
      b.append(fill);
      b.title = d.known ? t(unit ? "{date}: {n} spent" : "{date}: {n} credits", { date: dayName(d.date), n: num(d.used) }) : t("{date}: not counted — magpie began counting on {since}", { date: dayName(d.date), since: dayName(new Date(since + "T12:00:00")) });
      bars.append(b);
    }
    box.append(bars);
  }
  if (since > list[0].day) box.append(el("div", "cd-note", t("Counted since {date}", { date: dayName(new Date(since + "T12:00:00")) })));
  return box;
}

// windows left over time (#651), broken at each restart, dashed even burn;
// "2 days", any last N days ("7d", shangyuan0818 on X), "Cycle" (or an
// earlier one per account), or "Off" (ARNO); one pick turns every card,
// remembered, and the tray follows. N goes as far back as the readings
// are kept (quotaHistKept, 45 days).
const QUOTA_DAYS_MAX = 45;
const quotaDays = (r) => parseInt(r) || 0;
const quotaRangeOk = (r) => /^(off|cycle|[1-9]\d?d)$/.test(r) && quotaDays(r) <= QUOTA_DAYS_MAX;
let quotaRange = "cycle";
try { const v = localStorage.getItem("magpie.quotaRange"); if (quotaRangeOk(v)) quotaRange = v; } catch {}
// a range's name: "Cycle", "2 days", "12 days"
const quotaRangeName = (r, n = quotaDays(r)) => n ? t(n === 1 ? "{n} day" : "{n} days", { n }) : t(r === "off" ? "Off" : "Cycle");
addEventListener("storage", (e) => {
  if (e.key !== "magpie.quotaRange") return;
  const v = quotaRangeOk(e.newValue) ? e.newValue : "cycle";
  if (v !== quotaRange) { quotaRange = v; renderQuotas(); }
});

function quotaHistOf(sub) {
  const user = (sub.user || "").toLowerCase();
  return quotaHist?.find?.((h) => h.provider === sub.provider && h.user === user);
}
// a history line's points as numbers, read once for each read of the
// history (loadQuotaHist puts a new quotaHist): every card's draw asked for
// them three times, and a busy account's 6000 readings parsed again each
// time held the click that opens the Usage page (_hii11 on Discord)
const quotaPointsRead = new WeakMap();
function quotaPoints(l) {
  let points = quotaPointsRead.get(l);
  if (!points) quotaPointsRead.set(l, points = l.points.map((p) => ({
    at: Date.parse(p.at), left: p.left,
    start: p.start ? Date.parse(p.start) : null, reset: p.resetsAt ? Date.parse(p.resetsAt) : null,
  })));
  return points;
}
// the lines of sub's windows, as its card lists them, with points
function quotaLines(sub) {
  const h = quotaHistOf(sub);
  if (!h) return [];
  const out = [];
  for (const w of sub.windows || []) {
    if (w.unlimited || w.family) continue;
    // a pool's window is kept under the pool's name and its own
    const name = w.pool ? w.pool + " · " + w.name : w.name;
    const l = h.lines.find((x) => x.name === name);
    if (!l?.points?.length || out.some((x) => x.name === l.name)) continue;
    out.push({ name, label: w.pool ? w.pool + " · " + t(w.name) : t(w.name), window: w, points: quotaPoints(l) });
  }
  return out;
}
// quotaCycleBreak: whether b, read after a, is of its window started again,
// as magpie's own record of them says (quota_history.go's newCycle)
function quotaCycleBreak(a, b) {
  if (a.reset == null && b.reset == null) return b.left > a.left + 5;
  if (a.reset == null || b.reset == null) return true;
  if (a.reset <= b.at) return true;
  const moved = b.reset - a.reset, slack = 5 * 60e3;
  const rolling = moved > 0 && Math.abs(moved - (b.at - a.at)) <= slack;
  if (!rolling && Math.abs(moved) <= slack && b.left > a.left + 5) return true;
  return moved > b.at - a.at + slack || moved < -slack;
}
// Recorded cycles, never weeks counted back from today's deadline. An
// early reset ends the preceding cycle at the first observed new reading
// unless the vendor's new start fits between those readings. Found once
// for a line's points (quotaPoints), however often its card is drawn.
const quotaCyclesRead = new WeakMap();
function quotaRecordedCycles(l) {
  let cycles = quotaCyclesRead.get(l.points);
  if (cycles) return cycles;
  quotaCyclesRead.set(l.points, cycles = []);
  for (const p of l.points) {
    let c = cycles[cycles.length - 1];
    const prev = c?.points[c.points.length - 1];
    if (!prev || quotaCycleBreak(prev, p)) {
      let start = p.start ?? p.at;
      if (prev && (prev.reset == null || prev.reset > p.at) && !(start > prev.at && start <= p.at)) start = p.at;
      if (prev?.reset != null && prev.reset <= p.at) start = Math.max(start, prev.reset);
      if (c) c.end = Math.min(c.end, start);
      c = { id: String(p.at), start, end: p.reset ?? p.at, points: [] };
      cycles.push(c);
    }
    c.points.push(p);
    c.end = p.reset ?? p.at;
  }
  return cycles;
}
// The longest recorded window owns the cycle picker (usually a week).
// Shorter windows still draw, with their own reset breaks, in that range.
function quotaPastCycles(lines, now) {
  const longest = lines.reduce((a, b) => {
    const span = (l) => Math.max(...l.points.map((p) => p.reset != null && p.start != null ? p.reset - p.start : 0));
    return span(b) > span(a) ? b : a;
  });
  return { line: longest, cycles: quotaRecordedCycles(longest).filter((c, i, all) => i < all.length - 1 || c.end <= now).reverse() };
}
const quotaCyclePicks = new Map(); // account -> recorded cycle's first reading
const quotaCycleHolds = new Map(); // account and completed cycle -> its own estimates
function quotaCycleHoldsOf(sub, picked) {
  if (!sub.user || sub.from) return { windows: [], pending: false };
  const key = usageAcctKey(sub) + "\0" + picked.id + "\0" + picked.end;
  if (!quotaCycleHolds.has(key)) {
    const entry = { windows: [], pending: true };
    quotaCycleHolds.set(key, entry);
    const args = new URLSearchParams({ provider: sub.provider, user: sub.user || "", from: new Date(picked.start).toISOString(), to: new Date(picked.end).toISOString() });
    api("usage/quotas/history/holds?" + args).then((cards) => {
      if (quotaCycleHolds.get(key) !== entry || !Array.isArray(cards)) return;
      entry.windows = cards.flatMap((q) => q.windows || []);
    }).catch(() => {}).finally(() => {
      if (quotaCycleHolds.get(key) !== entry) return;
      entry.pending = false;
      if (quotaCyclePicks.get(usageAcctKey(sub)) === picked.id && quotaRange === "cycle") renderQuotas();
    });
  }
  return quotaCycleHolds.get(key);
}

// One selection drives both the meters and the curve. A snapshot contains
// only the fields history actually kept, never today's counts or holds.
function quotaHistoryView(sub, lines = quotaLines(sub), now = Date.now()) {
  if (quotaRange !== "cycle" || sub.error || !lines.length) return null;
  const past = quotaPastCycles(lines, now);
  const picked = past.cycles.find((c) => c.id === quotaCyclePicks.get(usageAcctKey(sub)));
  if (!picked) return null;
  const shown = lines.map((l) => {
    const points = l === past.line ? picked.points : l.points.filter((p) => p.at >= picked.start && p.at < picked.end);
    const last = points.at(-1);
    return { ...l, points, cycle: l === past.line ? { start: picked.start, reset: picked.end } : last ? { start: last.start ?? points[0].at, reset: last.reset } : {} };
  });
  return { picked, shown };
}
function quotaHistoryCard(sub, { picked, shown }) {
  const estimates = quotaCycleHoldsOf(sub, picked);
  const windows = familyWindows(sub.windows).map((w) => {
    const name = w.pool ? w.pool + " · " + w.name : w.name;
    const last = shown.find((l) => l.name === name)?.points.at(-1);
    const base = { name: w.name, pool: w.pool, historyMissing: !last };
    if (!last) return base;
    // the server reckons a past whole for an account's own windows only
    const est = w.pool || w.family ? null : estimates.windows.find((x) => x.name === w.name);
    return { ...base, used: 100 - last.left, recordedAt: last.at,
      holds: est?.holds, holdsWhy: est?.holdsWhy, holdsPending: estimates.pending,
      resetsAt: new Date(Math.min(last.reset ?? picked.end, picked.end)).toISOString() };
  });
  const at = Math.max(...windows.filter((w) => !w.historyMissing).map((w) => w.recordedAt));
  return { ...sub, windows, history: true, asOf: null, readAt: Number.isFinite(at) ? new Date(at).toISOString() : null };
}
function quotaCycleLength(c) {
  let minutes = Math.max(1, Math.round((c.end - c.start) / 60e3));
  const days = Math.floor(minutes / 1440); minutes %= 1440;
  const hours = Math.floor(minutes / 60); minutes %= 60;
  return [[days, "day"], [hours, "hour"], [minutes, "minute"]].filter(([n]) => n).map(([n, unit]) =>
    new Intl.NumberFormat(intlLang(), { style: "unit", unit, unitDisplay: "short" }).format(n)).join(" ");
}
// the current cycle of a line: its start and its reset, the window's as
// the card has it, else its last reading's
function quotaCycle(l, now) {
  const last = l.points[l.points.length - 1];
  let reset = l.window.resetsAt ? Date.parse(l.window.resetsAt) : last.reset;
  let start = last.start != null && last.reset != null && reset != null ? last.start + (reset - last.reset) : last.start;
  if (start == null) { // its first reading of this cycle
    let i = l.points.length - 1;
    while (i > 0 && !quotaCycleBreak(l.points[i - 1], l.points[i])) i--;
    start = l.points[i].at;
  }
  // minutes apart is one deadline: history keeps whole seconds
  if (reset === last.reset || Math.abs(reset - last.reset) <= 3e5) start = Math.max(start, quotaRecordedCycles(l).at(-1).start);
  if (reset != null && reset <= now) reset = null;
  return { start: Math.min(start, now), reset };
}
// the week a pace is fitted over, as balanceTrend fits a balance's
// (balanceFitSpan): what a window is spending now, not what its whole cycle
// averaged, and never a run long enough to have changed its mind
const quotaEtaSpan = 7 * 86400e3;
// quotaEta: the readings since the last refill (within a week) fitted to a
// line carried to zero: {out} that hour, {lasts} whether it is after the
// reset. null with under three readings, an hour of them, nothing left, a
// line not falling or already past zero (#2079).
function quotaEta(l, now) {
  const c = l.cycle || quotaCycle(l, now);
  // a cycle already over (a past one picked) has no pace left to tell
  if (c.reset != null && c.reset <= now) return null;
  const cycle = l.points.filter((p) => p.at >= c.start && p.at <= now);
  let i = cycle.length - 1;
  while (i > 0 && cycle[i - 1].left >= cycle[i].left && now - cycle[i - 1].at <= quotaEtaSpan) i--;
  const pts = cycle.slice(i), last = pts[pts.length - 1];
  if (pts.length < 3 || !last || !(last.left > 0) || last.at - pts[0].at < 3600e3) return null;
  const t0 = pts[0].at, n = pts.length;
  let sx = 0, sy = 0, sxx = 0, sxy = 0;
  for (const p of pts) { const x = (p.at - t0) / 86400e3; sx += x; sy += p.left; sxx += x * x; sxy += x * p.left; }
  const den = n * sxx - sx * sx;
  if (!(den > 0)) return null;
  const slope = (n * sxy - sx * sy) / den; // what is left a day, falling
  if (!(slope < 0)) return c.reset ? { lasts: true, out: null } : null;
  const out = t0 + (-(sy - slope * sx) / n / slope) * 86400e3;
  if (!(out > now)) return null;
  return { out, lasts: !!c.reset && out >= c.reset };
}
// quotaEtaText: that pace as one phrase — the hour the window empties, in
// the reader's own clock, or the reset it outlasts. A shape in a 52px plot
// cannot be read off; this answers the only question the curve is asked
// (#2079)
function quotaEtaText(l, now) {
  const p = l && quotaEta(l, now);
  if (!p) return "";
  return p.lasts ? t("Lasts past the reset at this pace")
    : t("Runs out {when} at this pace", { when: quotaTimeText(Math.max(p.out, now + 60e3), now) });
}
function quotaSpan(lines, range, now) {
  if (quotaDays(range)) return [now - quotaDays(range) * 864e5, now];
  let x0 = Infinity, x1 = now;
  for (const l of lines) {
    const c = quotaCycle(l, now);
    x0 = Math.min(x0, c.start);
    if (c.reset) x1 = Math.max(x1, c.reset);
  }
  if (!(x0 < now)) x0 = now - 3600e3;
  return [x0, x1];
}
// quotaPaths: a line's points in [x0, x1] as path data on a w×h box, a
// new subpath at each cycle's start; the point before x0 and the one after
// x1 go along, so the line reaches the box's edges
function quotaPaths(points, x0, x1, w, h) {
  const X = (t) => ((t - x0) / (x1 - x0)) * w, Y = (v) => h - (to100(v) / 100) * h;
  let d = "", prev = null;
  for (let i = 0; i < points.length; i++) {
    const p = points[i];
    const next = points[i + 1];
    if (p.at < x0 && (!next || next.at < x0 || quotaCycleBreak(p, next))) continue;
    if (prev && p.at > x1 && prev.at > x1) break;
    const brk = !prev || quotaCycleBreak(prev, p);
    d += (brk ? "M" : "L") + X(p.at).toFixed(1) + " " + Y(p.left).toFixed(1);
    if (brk && (!points[i + 1] || quotaCycleBreak(p, points[i + 1]))) d += "h0.01"; // a lone point is a dot
    prev = p;
  }
  return d;
}
function quotaTimeText(at, now) {
  const d = new Date(at), lang = intlLang();
  if (Math.abs(at - now) < 60e3) return t("Now");
  const sameDay = d.toDateString() === new Date(now).toDateString();
  const time = d.toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit", ...hourClock() });
  return sameDay ? time : d.toLocaleDateString(lang, { month: "short", day: "numeric" }) + " " + time;
}
// A cycle ending today still says both dates.
function quotaCycleDate(at) {
  return new Date(at).toLocaleString(intlLang(), { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", ...hourClock() });
}
// drawQuotaPlot puts lines' curves for [x0, x1] in svg, a w×h box:
// the grid, the even burns, the lines, and now.
function drawQuotaPlot(g, lines, x0, x1, w, h, now, thin) {
  g.replaceChildren();
  if (!thin) for (const v of [0, 50, 100]) g.append(sv("line", { x1: 0, x2: w, y1: h - (v / 100) * h, y2: h - (v / 100) * h, class: "qc-grid" }));
  const X = (t) => ((t - x0) / (x1 - x0)) * w;
  lines.forEach((l, i) => {
    // data-series is the window's colour, and in colorblind mode its dash
    const s = i % 7, color = `var(--c${s + 1})`;
    const c = l.cycle || quotaCycle(l, now);
    // a window far shorter than the span (a 5-hour one over a week) is
    // drawn without its even burn, an all but upright dash
    const short = !thin && c.reset && c.reset - c.start < (x1 - x0) / 12;
    if (c.reset && c.start < c.reset && !short) {
      const e = sv("line", { x1: X(c.start), y1: 0, x2: X(c.reset), y2: h, class: "qc-even", "data-series": s }, { stroke: color });
      g.append(e);
    }
    // and only its current cycle: the cycles before it, each a drop of its
    // own, crawled across the week like a comb of bugs (@xxxxxthhh on X)
    let pts = l.points;
    if (short) { const now1 = pts.filter((p) => p.at >= c.start); pts = now1.length ? now1 : pts.slice(-1); }
    const d = quotaPaths(pts, x0, x1, w, h);
    if (d) g.append(sv("path", { d, class: "qc-line" + (short ? " qc-short" : ""), "data-name": l.name, "data-series": s }, { stroke: color }));
  });
  // a spark ends at now already, and in 16px the dotted now line read as a
  // stray mark under the curve (#1601); the large curve keeps it
  if (!thin && now >= x0 && now <= x1) g.append(sv("line", { x1: X(now), x2: X(now), y1: 0, y2: h, class: "qc-now" }));
}
// what the dashes are isn't plain from the plot (John on Discord asked);
// colorblind mode dashes the windows and dots the even paces. applyPrefs
// sets it again on every drawn curve when the mode changes.
function quotaCurveTitle() {
  return document.documentElement.dataset.colorblind
    ? t("Each window's line has the dash shown beside its name. Dotted: an even pace, full at the cycle's start to empty at its reset; a line above its dots lasts the cycle, one below runs out before the reset.")
    : t("Solid: what was left. Dashed: an even pace, full at the cycle's start to empty at its reset; a line above its dashes lasts the cycle, one below runs out before the reset.");
}

// quotaCurve: an account's windows over time, under its meters, with the
// range turned for every card at once
function quotaCurve(sub) {
  if (quotaRange === "off") return null;
  const lines = quotaLines(sub);
  if (!lines.length) return null;
  const box = el("div", "quota-curve");
  const head = el("div", "qc-head");
  const range = el("button", "text qc-range");
  range.type = "button";
  const key = usageAcctKey(sub);
  const pace = el("span", "qc-pace");
  head.append(el("span", "", t("Left over time")), pace, range);
  const W = 300, H = 60;
  const g = sv("svg", { viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: "none", class: "qc-plot", role: "img" });
  curveZoom(box, g);
  const axis = el("div", "qc-axis");
  const legend = el("div", "qc-legend");
  const drawLegend = (shown, now) => {
    legend.replaceChildren();
    shown.forEach((l, i) => {
      const k = el("span", "qc-key");
      const s = i % 7, color = `var(--c${s + 1})`;
      k.dataset.series = s;
      const sw = el("i");
      sw.style.background = color;
      // colorblind mode shows this for the dot: the window's line in its dash
      const sample = sv("svg", { class: "qc-sample", viewBox: "0 0 22 6", "aria-hidden": "true" });
      sample.append(sv("line", { x1: 1, y1: 3, x2: 21, y2: 3, class: "qc-dash", "data-series": s }, { stroke: color }));
      const last = l.points[l.points.length - 1];
      if (!last) return;
      k.append(sw, sample, el("span", "", l.label), el("b", "", Math.round(last.left) + "%"));
      k.title = [t("{name}: {n} left, read {when}", { name: l.label, n: Math.round(last.left) + "%", when: quotaTimeText(last.at, now) }),
        "", t("Latest readings:"), ...quotaReadings(l, now)].join("\n");
      legend.append(k);
    });
  };
  box.draw = () => {
    const now = Date.now();
    const past = quotaPastCycles(lines, now);
    const history = quotaHistoryView(sub, lines, now);
    const picked = history?.picked;
    const [x0, x1] = picked ? [picked.start, picked.end] : quotaSpan(lines, quotaRange, now);
    // Keep only readings of the selected cycle. In particular, a refill
    // at its end belongs to the next cycle, not this cycle's last figure.
    const shown = history?.shown || lines;
    drawQuotaPlot(g, shown, x0, Math.max(x0 + 1, x1), W, H, now);
    box.hover = { x0, x1: Math.max(x0 + 1, x1), lines: shown.map((l, i) => ({ label: l.label, color: `var(--c${(i % 7) + 1})`, points: l.points, text: (p) => quotaLeftText(p.left) })) };
    box.title = quotaCurveTitle();
    const r = picked ? t("Past cycle") : quotaRangeName(quotaRange);
    range.textContent = r;
    range.disabled = quotaRange !== "cycle" || !past.cycles.length;
    range.title = t("Choose a recorded cycle");
    range.setAttribute("aria-label", t("Choose a recorded cycle"));
    if (!range.disabled) range.append(svg(CHEV, 9, 1.6));
    range.onclick = (e) => {
      e.stopPropagation();
      if (range.classList.contains("open")) return closeProtoMenu();
      openProtoMenu(range, [{ v: "", name: "Cycle", note: "The current cycle, from the window's start to its reset" }, ...past.cycles.map((c) => ({
        v: c.id, name: quotaCycleDate(c.start) + " – " + quotaCycleDate(c.end), literalName: true, note: t("Recorded duration: {duration}", { duration: quotaCycleLength(c) }),
      }))], picked?.id || "", (id) => { if (id) quotaCyclePicks.set(key, id); else quotaCyclePicks.delete(key); renderQuotas(); }, "Choose a recorded cycle", "sess-menu");
    };
    g.setAttribute("aria-label", t("Left over time") + " · " + r);
    axis.replaceChildren(el("span", "", picked ? quotaCycleDate(x0) : quotaTimeText(x0, now)), el("span", "", picked ? quotaCycleDate(x1) : quotaTimeText(x1, now)));
    drawLegend(shown, now);
    // The window whose deadline is furthest off answers for the card: the
    // head has room for the pace a shape in 52px only hints at (#2079). It
    // is the window the legend's last key is, and a window with no readings
    // of the picked cycle carries a cycle of nothing to be asked about. A
    // past cycle picked has no pace to tell: it is over.
    let longest = null, latest = -Infinity;
    if (!picked) shown.forEach((l) => {
      const c = l.cycle || quotaCycle(l, now);
      if (c?.reset != null && c.reset > latest) { latest = c.reset; longest = l; }
    });
    const p = longest ? quotaEta(longest, now) : null;
    pace.textContent = p ? quotaEtaText(longest, now) : "";
    // which window it is, and the instant with its year, behind a line
    // that holds day and minute and is cut short rather than wrapped
    pace.title = p ? tipLines(shown.length > 1 ? longest.label : "", pace.textContent, p.out != null ? new Date(p.out).toLocaleString(intlLang()) : "") : "";
  };
  box.append(head, g, axis, legend);
  box.draw();
  curveHover(box, g, W, H);
  return box;
}
// what a reading left, as exact as it was read: 73.46%, 100%
const quotaLeftText = (v) => +(+v).toFixed(2) + "%";
// curveZoom: a curve made larger on a click, or Enter, and back on the
// next (TJHHHH on Discord); the page stays where it is
function curveZoom(box, g) {
  g.setAttribute("tabindex", "0");
  g.setAttribute("aria-expanded", "false");
  const flip = (e) => {
    e.stopPropagation();
    const big = box.classList.toggle("big");
    g.setAttribute("aria-expanded", String(big));
  };
  g.addEventListener("click", flip);
  g.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); flip(e); } });
}
// balanceAmount: v written as the card's balance writes its amount, "¥"
// or "$" before it, "credits" after
function balanceAmount(sub, v) {
  const n = v.toLocaleString(intlLang(), { minimumFractionDigits: Math.abs(v) < 100 ? 2 : 0, maximumFractionDigits: 2 });
  // a balance in several currencies ("$11.12 · ¥-0.05"): its trend is the
  // first currency's, in that currency's sign alone
  const cur = sub.balanceTrend?.currency;
  if (cur) return cur + n;
  const m = (sub.balance || "").match(/^(.*?)-?\d[\d,]*(?:\.\d+)?(.*)$/);
  return m ? m[1] + n + m[2] : n;
}
// balanceCurve: a key's balance over time (TJHHHH on Discord), its fit
// since the last top-up dashed on to zero when near, and when it runs out
// in the head. The allowances' range; none while off or with one reading.
function balanceCurve(sub) {
  if (quotaRange === "off") return null;
  const tr = sub.balanceTrend;
  if (!tr?.points?.length || tr.points.length < 2) return null;
  const pts = tr.points.map((p) => ({ at: Date.parse(p.at), v: p.amount }));
  const box = el("div", "quota-curve balance-curve");
  const head = el("div", "qc-head");
  const out = tr.runsOut ? Date.parse(tr.runsOut) : null;
  const pace = el("span", "qc-range");
  head.append(el("span", "", t("Balance over time")), pace);
  box.title = t("Solid: the balance as magpie read it. Dashed: a straight line fitted through it since the last top-up, carried on to where it runs out. Click to enlarge.");
  const W = 300, H = 60;
  const g = sv("svg", { viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: "none", class: "qc-plot", role: "img" });
  curveZoom(box, g);
  const axis = el("div", "qc-axis");
  const legend = el("div", "qc-legend");
  const k = el("span", "qc-key");
  const sw = el("i");
  sw.style.background = "var(--c1)";
  const last = pts[pts.length - 1];
  k.append(sw, el("span", "", t("Balance")), el("b", "", balanceAmount(sub, last.v)));
  k.title = [t("Latest readings:"), ...pts.slice(-8).reverse().map((p) => balanceAmount(sub, p.v) + " · " + quotaTimeText(p.at, Date.now()))].join("\n");
  legend.append(k);
  if (tr.perDay > 0) legend.append(el("span", "qc-key bc-pace", t("about {amount} a day", { amount: balanceAmount(sub, tr.perDay) })));
  box.draw = () => {
    const now = Date.now();
    let x0 = quotaDays(quotaRange) ? now - quotaDays(quotaRange) * 864e5 : pts[0].at, x1 = now;
    if (!(x0 < now)) x0 = now - 3600e3;
    // the dashes reach zero when it is no further off than what is shown
    if (out && out > now && out - now <= now - x0) x1 = out;
    const top = Math.max(...pts.filter((p) => p.at >= x0).map((p) => p.v), last.v, tr.fitStart || 0) * 1.08 || 1;
    const X = (at) => ((at - x0) / (x1 - x0)) * W, Y = (v) => H - (Math.max(0, Math.min(top, v)) / top) * H;
    g.replaceChildren();
    for (const f of [0, 0.5, 1]) g.append(sv("line", { x1: 0, x2: W, y1: H - f * H, y2: H - f * H, class: "qc-grid" }));
    if (tr.fitFrom) {
      const from = Date.parse(tr.fitFrom), slope = (tr.fitNow - tr.fitStart) / (now - from || 1);
      const end = out && x1 === out ? out : now;
      g.append(sv("line", { x1: X(from), y1: Y(tr.fitStart), x2: X(end), y2: Y(tr.fitStart + slope * (end - from)), class: "qc-even bc-fit" }, { stroke: "var(--c1)" }));
    }
    let d = "";
    for (let i = 0; i < pts.length; i++) {
      const p = pts[i], next = pts[i + 1];
      if (p.at < x0 && next && next.at < x0) continue;
      d += (d ? "L" : "M") + X(p.at).toFixed(1) + " " + Y(p.v).toFixed(1);
    }
    if (d) g.append(sv("path", { d, class: "qc-line" }, { stroke: "var(--c1)" }));
    if (x1 > now) g.append(sv("line", { x1: X(now), x2: X(now), y1: 0, y2: H, class: "qc-now" }));
    pace.textContent = out ? t("Runs out {in} at this pace", { in: untilText(Math.max(out, now + 60e3)) }) : "";
    pace.title = out ? new Date(out).toLocaleString(intlLang()) : "";
    g.setAttribute("aria-label", t("Balance over time") + (out ? " · " + pace.textContent : ""));
    axis.replaceChildren(el("span", "", quotaTimeText(x0, now)), el("span", "", quotaTimeText(x1, now)));
    box.hover = { x0, x1, lines: [{ label: t("Balance"), color: "var(--c1)", points: pts, text: (p) => balanceAmount(sub, p.v) }] };
  };
  box.append(head, g, axis, legend);
  box.draw();
  curveHover(box, g, W, H);
  return box;
}
// quotaWindowLine: the readings one of a card's own windows is drawn from —
// the line quotaSpark's thin curve is, and the one its pace is read from
function quotaWindowLine(q, w) {
  if (!w) return null;
  return quotaLines({ ...q, windows: [w.window ? { ...w, name: w.window } : w] })[0] || null;
}
// quotaSpark: the tray card's line of a window's cycle over the even burn,
// the gap shaded green above, amber below (#2079); none while curves are off
let sparkClips = 0;
function quotaSpark(q, w) {
  if (quotaRange === "off") return null;
  const line = quotaWindowLine(q, w);
  if (!line) return null;
  const now = Date.now(), c = quotaCycle(line, now);
  const x1 = c.reset || now;
  if (!(c.start < x1)) return null;
  const W = 200, H = 30;
  const g = sv("svg", { viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: "none", class: "pq-spark", role: "img" });
  g.setAttribute("aria-label", t("{name}: this cycle", { name: t(w.name) }));
  drawQuotaPlot(g, [line], c.start, x1, W, H, now, true);
  const gap = c.reset && sparkGap(line.points, c.start, c.reset, now, W, H);
  if (gap) g.prepend(gap);
  const s = el("span", "pq-spark-box");
  s.title = t("{name}: what was left this cycle, against an even burn", { name: t(w.name) });
  const pace = quotaPace(w, now);
  if (pace) s.title += "\n" + t("Pace {n}", { n: paceNumber(pace.n) });
  s.append(g);
  return s;
}
// sparkGap: the shading between a cycle's readings and its even burn (the
// diagonal from full at start to empty at reset) on a w×h box, one band
// clipped to above the diagonal and one to below it; null with fewer than
// two readings of this cycle
function sparkGap(points, start, reset, now, w, h) {
  let pts = [];
  for (const p of points) {
    if (p.at < start || p.at > now) continue;
    if (pts.length && quotaCycleBreak(pts[pts.length - 1], p)) pts = [];
    pts.push(p);
  }
  if (pts.length < 2) return null;
  const X = (at) => ((at - start) / (reset - start)) * w;
  const Y = (v) => h - (to100(v) / 100) * h;
  const E = (at) => ((at - start) / (reset - start)) * h; // the even burn's y
  const a = pts[0].at, b = pts[pts.length - 1].at;
  const poly = pts.map((p) => X(p.at).toFixed(1) + "," + Y(p.left).toFixed(1))
    .concat([X(b).toFixed(1) + "," + E(b).toFixed(1), X(a).toFixed(1) + "," + E(a).toFixed(1)]).join(" ");
  const id = "spark-gap-" + ++sparkClips;
  const box = sv("g", { class: "pq-gap" });
  const defs = sv("defs");
  // above the diagonal, on screen, is more left than an even burn
  const above = sv("clipPath", { id: id + "-a" });
  above.append(sv("polygon", { points: `0,0 ${w},0 ${w},${h}` }));
  const below = sv("clipPath", { id: id + "-b" });
  below.append(sv("polygon", { points: `0,0 0,${h} ${w},${h}` }));
  defs.append(above, below);
  box.append(defs,
    sv("polygon", { points: poly, class: "pq-gap-ahead", "clip-path": `url(#${id}-a)` }),
    sv("polygon", { points: poly, class: "pq-gap-behind", "clip-path": `url(#${id}-b)` }));
  return box;
}

// planTerm says when a plan's paid time ends: renewed then, over, or
// either (the vendor doesn't say which), as short as a panel row needs.
function planTerm(q) {
  if (!q.until) return "";
  const date = new Date(q.until).toLocaleDateString(intlLang(), { month: "short", day: "numeric" });
  return t(q.renew === "auto" ? "Renews {date}" : q.renew === "off" ? "Expires {date}" : "Until {date}", { date });
}
// planName: a plan id as the vendor's own app names it (visamzh on X:
// ChatGPT's self_serve_business_prolite is its Business). ChatGPT's app
// names its Pro plans by price: prolite Pro 100, promax Pro 500
// (shangyuan0818 on X: "Pro Lite" is no plan it sells). Its plain pro
// stays Pro, as Claude's and Grok's pro share the id
const PLAN_NAMES = { self_serve_business_prolite: "Business", self_serve_business_usage_based: "Business", free_workspace: "Free", ent26: "Enterprise", prolite: "Pro 100", promax: "Pro 500", edu_plus: "Edu Plus", edu_pro: "Edu Pro" };
const planName = (p) => p && (PLAN_NAMES[p] || (/^enterprise_cbp_/.test(p) ? "Enterprise" : p));
const planChip = (s) => Object.assign(el("span", "plan", s), { title: s });
function planSpan(q) {
  const s = el("span", "plan", [planName(q.plan), planTerm(q)].filter(Boolean).join(" · "));
  s.title = [planName(q.plan), q.until && t(q.renew === "auto" ? "Renews {date}" : q.renew === "off" ? "Expires {date}" : "Until {date}", { date: new Date(q.until).toLocaleString(intlLang()) })].filter(Boolean).join(" · ");
  return s;
}

// panelArranging: the Allowances tab lists its subscriptions to hide and
// move (panelArrange); panelPeek: the card a menu bar cell asked for, shown
// though the tab hides it, until the panel is put away or the tab left.
let panelArranging = false, panelPeek = "";
// the Allowances tab's cards at 0 (quotaAtZero) in sight, as the reader chose
let panelZeroOpen = kept("panelZeroOpen", false);
// quotaAtZero: a fresh reading with nothing left: each window used up and
// any balance 0 or less (runking on Discord); not a failed or old one, a
// percent, a text or unlimited window, Codex's credits, resets or a check-in
function quotaAtZero(q) {
  if (q.error || q.asOf || q.resets?.count || q.checkins || creditsOn(q)) return false;
  const ns = (q.balanceParts?.length ? q.balanceParts.map((p) => p.text) : q.balance ? [q.balance] : []).map((s) => String(s || "").match(/^(-?)[^\d-]*(-?)(\d[\d,]*(?:\.\d+)?)[^\d%]*$/));
  const ws = q.windows || [];
  return ws.length + ns.length > 0 && ns.every((m) => m && (m[1] || m[2] || !(+m[3].replace(/,/g, "") > 0)))
    && ws.every((w) => w.heldBy || (w.balance != null ? !(w.balance > 0) : !w.unlimited && !quotaNoShare(w) && w.used >= 100));
}
if (mode === "panel") document.addEventListener("visibilitychange", () => {
  if (!document.hidden) return;
  // an account its eye showed is hidden again once the panel is put away
  window.hideAccounts?.closed();
  if (panelPeek || panelArranging) { panelPeek = ""; panelArranging = false; renderPanelQuota(); }
});

// The tray panel's four tabs: agents, allowances ("usage"), totals ("stats")
// and latest requests; Profiles opens at the Agents tab's foot.
const profBtn = $("#profBtn"), profBox = $(".profiles");
function placeProfiles() {
  if (!profBox.classList.contains("open")) return;
  const r = profBtn.getBoundingClientRect(), top = $("#ptabs").getBoundingClientRect().bottom;
  profBox.style.bottom = Math.round(innerHeight - r.top + 6) + "px";
  profBox.style.maxHeight = Math.max(120, Math.round(r.top - 6 - top - 4)) + "px";
}
function openProfiles() {
  profBox.classList.add("open");
  profBtn.setAttribute("aria-expanded", "true");
  placeProfiles();
}
function closeProfiles() {
  if (!profBox.classList.contains("open")) return;
  disarmProfile();
  closeProfileDetail(); // closed as by hand or by Apply, they open on the chips
  profBox.classList.remove("open");
  profBtn.setAttribute("aria-expanded", "false");
  const f = $(".profiles > .chip-input");
  if (f) closeSave(f);
}
if (mode === "panel") {
  profBtn.hidden = false;
  document.body.append(profBox); // over the page, not in the list's scroll
  profBtn.onclick = () => profBox.classList.contains("open") ? closeProfiles() : openProfiles();
  document.addEventListener("mousedown", (e) => {
    if (profBox.classList.contains("open") && !profBox.contains(e.target) && !profBtn.contains(e.target)) closeProfiles();
  }, true);
  // Escape closes them in profileEscape, and the name field's is its own
  addEventListener("resize", placeProfiles);
}
let panelTab = "agents";
try { panelTab = localStorage.getItem("magpie.panelTab") || "agents"; } catch {}
function setPanelTab(tab) {
  const tabs = $("#ptabs");
  // no usage to show, no tab for it (nor for profiles: they open from the
  // foot), nor for a page a built-in plugin switched off (Routing)
  const b = tabs.querySelector(`[data-ptab="${tab}"]`);
  if (!b || b.hidden || featureHides(b)) tab = "agents";
  closeProfiles();
  if (tab !== "usage") panelPeek = "";
  panelTab = tab;
  try { localStorage.setItem("magpie.panelTab", tab); } catch {}
  document.body.dataset.ptab = tab;
  for (const b of tabs.querySelectorAll("button")) {
    b.classList.toggle("on", b.dataset.ptab === tab);
    b.setAttribute("aria-selected", String(b.dataset.ptab === tab));
  }
  // the card under the tab picked glides to it, as on every other pill
  slide(tabs, "ptabs");
  panelAge();
  syncTitle();
  magpieCore.panelRoutingShown?.();
  // the tab remembered is drawn as the page loads, before what the tab is drawn with,
  // further down, is set: a microtask later, when all of it is
  queueMicrotask(panelUseShown);
  fit(0, TAB_GLIDE);
}
// Scroll to a requested card, or resume its highlight after a redraw.
function flashCard(card, target = card, elapsed = 0) {
  if (target) {
    // The native menu-bar click has no DOM event; permit this requested scroll.
    readerScrolls(1000);
    target.scrollIntoView({ block: "nearest", behavior: "instant" });
  }
  card.classList.remove("flash");
  void card.offsetWidth; // restart even if this card is still highlighted
  card.classList.add("flash");
  const animation = card.getAnimations().find((a) => a.animationName === "flash");
  if (animation) animation.currentTime = elapsed;
  card.onanimationend = (e) => {
    if (e.target !== card || e.animationName !== "flash") return;
    card.classList.remove("flash");
    card.onanimationend = null;
  };
}

// A focus refresh rebuilds quota cards. Carry the active animation's time
// to its replacement, preserving scroll position and the remaining duration.
function keepQuotaFlash(box) {
  const view = box.closest(".view"), scroll = view?.scrollTop;
  const flashes = [...box.querySelectorAll(".subscription-card.flash, .pq-card.flash")].flatMap((card) => {
    const animation = card.getAnimations().find((a) => a.animationName === "flash");
    if (!animation) return [];
    const selector = card.matches(".pq-card") ? `.pq-card[data-card="${CSS.escape(card.dataset.card)}"]`
      : `.subscription-card[data-provider="${CSS.escape(card.dataset.provider)}"]`;
    return [{ selector, elapsed: animation.currentTime || 0 }];
  });
  return () => {
    for (const { selector, elapsed } of flashes) {
      const card = box.querySelector(selector);
      if (card) flashCard(card, null, elapsed);
    }
    if (flashes.length && view) {
      view.scrollTop = scroll;
      readerLeaves(view);
    }
  };
}

// Keep the request until quota data has produced the target's DOM node.
function focusQuotaCard() {
  if (!quotaFocus) return;
  if (performance.now() > quotaFocusUntil) { quotaFocus = ""; return; }
  const box = mode === "panel" ? $("#panelQuota") : $("#subscriptionUsage");
  if (mode === "panel") setPanelTab("usage");
  else if (view !== "usage" || magpie.call("usage", "tab") !== "usage") return;
  const id = CSS.escape(quotaFocus);
  // a key's balance shown on its plan's card (keyCards): that card
  const target = box.querySelector(`[data-card="${id}"]`) || box.querySelector(`[data-bal-card="${id}"]`) || box.querySelector(`[data-provider="${id}"]`);
  // The one asked for is unfolded and opened in full.
  const quota = quotas?.find((q) => trayCardID(q) === quotaFocus);
  if (quota?.user && magpieCore.setQuotaAllFolded?.(quota.provider, false)) return;
  if (quota?.user && !usageAcctOpen(quota, quotas.filter((q) => q.user && q.provider === quota.provider))) {
    setUsageAccts([quota], true);
    return; // the redraw queues focus once the account is visible
  }
  if (!target) {
    if (quotas && !quotasLoading) quotaFocus = "";
    return;
  }
  quotaFocus = "";
  flashCard(target.closest(".subscription-card, .pq-card"), target);
}

// Go calls this when a menu-bar quota cell opens the panel.
function panelQuotaFocus(id) {
  if (mode !== "panel") return;
  quotaFocus = id;
  quotaFocusUntil = performance.now() + 5000;
  // a cell for a subscription the tab hides shows its card all the same
  panelPeek = id;
  panelArranging = false;
  setPanelTab("usage");
  quotasOpened(); // the cell clicked opens them (#1588)
  renderPanelQuota();
  requestAnimationFrame(focusQuotaCard);
}

// panelUseFocus is a total in the menu bar clicked: the Usage tab, at its
// period
function panelUseFocus(per) {
  if (mode !== "panel" || !PANEL_USE_PERIODS.some(([id]) => id === per)) return;
  const moved = per !== panelUsePeriod;
  if (moved) {
    panelUsePeriod = per;
    panelUseDay = "";
    try { localStorage.setItem("magpie.panelUsePeriod", per); } catch {}
  }
  setPanelTab("stats"); // which reads it again when what it read is old
  if (moved && panelTab === "stats") loadPanelUse().catch(() => {});
}

if (mode === "panel") {
  const tabs = $("#ptabs");
  tabs.hidden = false;
  tabs.setAttribute("role", "tablist");
  for (const b of tabs.querySelectorAll("button")) {
    b.setAttribute("role", "tab");
    // Allowances picked is the reader opening them (#1588)
    b.onclick = () => { setPanelTab(b.dataset.ptab); if (panelTab === "usage") quotasOpened(); };
  }
  // the bar drawn before the panel has its width: slide's thumbFit puts
  // the card again, still, once it has one
  setPanelTab(panelTab);
}

// The panel's Usage tab: a period's totals, chart and ranking, from the
// window's Requests answer. A provider picked shows its models apart; a
// click in the ranking picks; "Open Usage" opens the window at them.
let panelUse = null; // the answer for the period, and provider, shown
// the window's Usage periods, All among them (#860)
const PANEL_USE_PERIODS = [["today", "Today"], ["7d", "7 days"], ["30d", "30 days"], ["all", "All"]];
// what the ranking tells apart, all providers' calls: their providers or
// their models (OHHHHHH05 on X); one provider picked, its models
let panelUsePeriod = "today", panelUseProvider = "", panelUseMetric = "tokens", panelUseComputer = "", panelUseDay = "", panelUseSplit = "provider";
try {
  const p = localStorage.getItem("magpie.panelUsePeriod"), m = localStorage.getItem("magpie.panelUseMetric");
  if (PANEL_USE_PERIODS.some(([id]) => id === p)) panelUsePeriod = p;
  if (["tokens", "cost", "calls"].includes(m)) panelUseMetric = m;
  if (localStorage.getItem("magpie.panelUseSplit") == "model") panelUseSplit = "model";
} catch {}
let panelUseAt = 0;

// One read at a time; one asked for meanwhile is served after, so a pick is
// never dropped. quiet (the timer or a reopen asked): nothing dims, and it
// is drawn again only when it changed, so the chart doesn't blink.
let panelUseFlight = null, panelUseQueued = false, panelUseQueuedLoud = false;
function loadPanelUse(quiet = false) {
  if (mode !== "panel") return Promise.resolve();
  if (panelUseFlight) { panelUseQueued = true; panelUseQueuedLoud = panelUseQueuedLoud || !quiet; return panelUseFlight; }
  const q = new URLSearchParams({ period: panelUsePeriod, limit: "1" });
  if (panelUseProvider) q.set("provider", panelUseProvider);
  if (panelUseComputer) q.set("computer", panelUseComputer);
  if (panelUseDay) q.set("day", panelUseDay);
  const want = q.toString();
  panelUseAt = performance.now();
  // what is shown stays, dimmed, till the answer comes: the panel doesn't
  // shrink to a skeleton and lose where it was scrolled to
  if (!quiet || !panelUse) $("#panelUsage").classList.add("pu-loading");
  const read = async () => {
    try {
      const l = await api("usage/requests?" + want);
      const now = new URLSearchParams({ period: panelUsePeriod, limit: "1" });
      if (panelUseProvider) now.set("provider", panelUseProvider);
      if (panelUseComputer) now.set("computer", panelUseComputer);
      if (panelUseDay) now.set("day", panelUseDay);
      if (now.toString() !== want) return; // another period or provider was picked meanwhile
      const same = !!panelUse && JSON.stringify(l) === JSON.stringify(panelUse);
      panelUse = l;
      $("#panelUsage").classList.remove("pu-loading");
      if (panelTab === "stats" && !(quiet && same)) renderPanelUse();
    } catch (e) {
      // the read failed: nothing is on its way for it, so the dimming comes off
      $("#panelUsage").classList.remove("pu-loading");
      throw e;
    }
  };
  const flight = read().finally(() => {
    if (panelUseFlight !== flight) return;
    panelUseFlight = null;
    if (!panelUseQueued) return;
    const loud = panelUseQueuedLoud;
    panelUseQueued = panelUseQueuedLoud = false;
    return loadPanelUse(!loud); // include the latest pick or manual refresh in this promise
  });
  panelUseFlight = flight;
  return flight;
}
// the tab is shown: what it has is drawn, and read again if it is old
function panelUseShown() {
  if (mode !== "panel" || panelTab !== "stats") return;
  renderPanelUse();
  if (!panelUse || performance.now() - panelUseAt > 5e3) loadPanelUse().catch(() => {});
}
if (mode === "panel") {
  // requests come while it is looked at
  setInterval(() => { if (panelTab === "stats" && !document.hidden) loadPanelUse(true).catch(() => {}); }, 10e3);
  // and the panel opened again reads them at once, not at the next tick
  const again = () => { if (panelTab === "stats" && !document.hidden && performance.now() - panelUseAt > 2e3) loadPanelUse(true).catch(() => {}); };
  window.addEventListener("focus", again);
  document.addEventListener("visibilitychange", again);
}

function renderPanelUse() {
  const box = $("#panelUsage");
  if (mode !== "panel" || !box) return;
  const v = $("#view-agents"), keep = v.scrollTop;
  const focusDay = box.contains(document.activeElement) ? document.activeElement.dataset.day : "";
  const l = panelUse;
  box.hidden = false;
  const bar = el("div", "pu-bar");
  const per = el("div", "segs");
  for (const [id, name] of PANEL_USE_PERIODS) {
    const b = el("button", "opt" + (id === panelUsePeriod ? " on" : ""), t(name));
    b.onclick = () => {
      if (id === panelUsePeriod) return;
      panelUsePeriod = id;
      panelUseDay = "";
      try { localStorage.setItem("magpie.panelUsePeriod", id); } catch {}
      renderPanelUse();
      loadPanelUse().catch(() => {});
    };
    per.append(b);
  }
  const pick = el("button", "sess-pick");
  pick.type = "button";
  const opts = (l?.providers || []).map((p) => ({ v: p.id, name: t(p.name), note: "" }));
  if (panelUseProvider && l && !opts.some((o) => o.v === panelUseProvider)) panelUseProvider = "";
  sessPick(pick, "All providers", panelUseProvider, opts, "Provider", (id) => { panelUseProvider = id; renderPanelUse(); loadPanelUse().catch(() => {}); });
  // the computers whose usage sync shares (#542): none, and it isn't there
  const comp = el("button", "sess-pick");
  comp.type = "button";
  const copts = computerOpts(l?.computers);
  if (panelUseComputer && l && !copts.some((o) => o.v === panelUseComputer)) panelUseComputer = "";
  sessPick(comp, "All computers", panelUseComputer, copts, "Computer", (id) => { panelUseComputer = id; renderPanelUse(); loadPanelUse().catch(() => {}); });
  const open = el("button", "text", t("Open Usage"));
  open.type = "button";
  open.dataset.feature = "usage"; // it opens on the Usage page
  open.onclick = (e) => {
    api("window/main?" + new URLSearchParams({ view: "usage", tab: "requests", ...(panelUseProvider ? { provider: panelUseProvider } : {}), ...(panelUseComputer ? { computer: panelUseComputer } : {}) }), {});
    e.currentTarget.blur();
  };
  // as the window's Usage has it: what is shown read again now
  const again = el("button", "icon pu-again");
  again.type = "button";
  again.title = t("Refresh now");
  again.setAttribute("aria-label", t("Refresh now"));
  again.append(svg("M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2.5v3h-3", 13));
  again.onclick = (e) => {
    const b = e.currentTarget;
    b.blur();
    b.classList.add("spin");
    loadPanelUse().catch(() => {}).finally(() => setTimeout(() => $("#panelUsage .pu-again")?.classList.remove("spin"), 300));
  };
  bar.append(per, ...(copts.length ? [comp] : []), pick, el("span", "grow"), again, open);
  const out = [bar, el("p", "usage-note", t("Gateway and session-log calls; local rejections excluded from totals."))];
  if (!l) {
    out.push(el("span", "skeleton pu-sk"), el("span", "skeleton pu-sk"));
  } else if (!l.total && !l.day) {
    const none = el("div", "pu-none");
    none.append(el("b", "", t(panelUseProvider || panelUsePeriod !== "today" ? "No requests here" : "No requests today")), t("Every request an agent sends to magpie, and every call the agents' own session files record, is counted here."));
    out.push(none);
  } else {
    const hitRate = cacheHitOf(l);
    const tot = el("div", "pu-tot");
    const blk = (label, value, sub, cls, subCls, full) => {
      const b = el("div", "blk");
      if (full) b.title = full;
      // a value in parts (an array) keeps each whole, wrapping between them
    const v = el("span", "v" + (cls ? " " + cls : "") + (Array.isArray(value) ? " parts" : ""), Array.isArray(value) ? undefined : value);
    if (Array.isArray(value)) value.forEach((x, i) => v.append(...(i && /^\s/.test(x) ? [" "] : []), el("span", "", x.trim())));
    b.append(el("span", "k", t(label)), v);
      if (sub) b.append(el("span", "sub" + (subCls ? " " + subCls : ""), sub));
      tot.append(b);
    };
    const cached = l.cache_read + l.cache_write;
    blk("Tokens", fmtN(allTokens(l)), t("{a} in · {b} out", { a: fmtN(l.input), b: fmtN(l.output) }) + (cached ? " · " + t("{n} cached", { n: fmtN(cached) }) : ""), "", "", ledNum(allTokens(l)));
    blk("Requests", fmtN(l.calls), [l.errors ? t("{n} failed", { n: fmtN(l.errors) }) : t("none failed"), l.retried ? t("{n} answered on a retry", { n: fmtN(l.retried) }) : ""].filter(Boolean).join(" · "), "", l.errors ? "bad" : "", ledNum(l.calls));
    const c = fmtCost(l);
    const u = l.unpriced, one = u === 1;
    blk("Cost", c || "—", u ? t(one ? "{n} call unpriced" : "{n} calls unpriced", { n: u }) : t("effective prices"), c ? "cost" : "", "", u ? t(one ? "{n} call had no known price and is not counted" : "{n} calls had no known price and are not counted", { n: u }) : "");
    blk("Cache hit rate", hitRate === null ? "—" : hitPct(hitRate), cacheLeftOut(l) || t("of the prompt"), "", "", cacheHitTip(l));
    const card = el("div", "pu-card");
    const head = el("div", "led-bar");
    // a switch of the card's, kept for the next time the panel opens
    const seg = (cls, opts, cur, key, set) => {
      const s = el("div", cls);
      for (const [id, name] of opts) {
        const b = el("button", "opt" + (id === cur ? " on" : ""), t(name));
        b.onclick = () => {
          if (id === cur) return;
          set(id);
          try { localStorage.setItem("magpie." + key, id); } catch {}
          renderPanelUse();
        };
        s.append(b);
      }
      return s;
    };
    const met = seg("segs", LED_METRICS, panelUseMetric, "panelUseMetric", (id) => panelUseMetric = id);
    const by = seg("segs pu-split", [["provider", "Provider"], ["model", "Model"]], panelUseSplit, "panelUseSplit", (id) => panelUseSplit = id);
    head.append(met, ...(panelUseProvider ? [] : [el("span", "grow"), by]));
    const split = panelUseProvider ? "model" : panelUseSplit;
    const chart = el("div", "led-chart"), rank = el("div", "led-rank");
    card.append(head, chart, rank);
    // the heatmap is plugins/usage/page.js's, once it has run: a read can come back before
    out.push(tot, card, self.panelHeatCard?.() || "");
    box.replaceChildren(...out);
    slide(per, "puPeriod");
    slide(met, "puMetric");
    if (!panelUseProvider) slide(by, "puSplit");
    drawLedColumns(chart, l, split, panelUseMetric, true, (day) => {
      panelUseDay = panelUseDay === day ? "" : day;
      loadPanelUse().catch(() => {});
    }, focusDay);
    rank.chart = chart;
    drawLedRank(rank, l, split, panelUseMetric, "", (x) => {
      if (split !== "provider") return; // a model is not a way in: the picker has the providers
      panelUseProvider = x.id;
      renderPanelUse();
      loadPanelUse().catch(() => {});
    }, true);
    if (v.scrollTop !== keep) v.scrollTop = keep;
    fit();
    return;
  }
  box.replaceChildren(...out);
  slide(per, "puPeriod");
  if (v.scrollTop !== keep) v.scrollTop = keep;
  fit();
}

// The Usage tab: accounts under their vendor, a ring a window, balances as
// figures in one grid, in the Usage page's order (#1510).
// lazy: kept while nothing it draws from changed (#3192); the minute is in
// it, for the deadlines it words by the clock.
function renderPanelQuota(lazy) {
  const box = $("#panelQuota");
  if (mode !== "panel" || !box) return;
  const drawn = JSON.stringify([quotas, quotaHistV, quotaLeft, quotaRange, [...panelOptsFolded], state?.settings, locale, panelTab, panelPeek, panelArranging, panelZeroOpen, usageArranging, panelAcctsKey(), Math.floor(Date.now() / 60e3)]);
  if (lazy && renderPanelQuota.drawn === drawn) return;
  renderPanelQuota.drawn = drawn;
  const subs = byUsageOrder(keyCards(quotas || []).filter((q) => q.balance || q.error || q.windows?.length));
  const none = !!quotas && !subs.length;
  const usageTab = $('#ptabs [data-ptab="usage"]');
  if (usageTab.hidden !== none) {
    usageTab.hidden = none;
    // the tabs part the row anew: the card goes where its tab is now
    if (!(none && panelTab === "usage")) slide($("#ptabs"), "ptabs");
  }
  if (none && panelTab === "usage") setPanelTab("agents");
  box.hidden = none;
  // a row held in the arranging: drawn when it's let go
  if (usageArranging && box.querySelector(".pq-arow")) { usageRenderPending = true; return; }
  const view = box.closest(".view"), keep = view?.scrollTop;
  // a card's own refresh keeps the keyboard's focus through the redraw
  const focused = document.activeElement?.matches?.("#panelQuota .quota-refresh")
    ? document.activeElement.closest(".pq-card")?.dataset.card : "";
  const restoreFlash = keepQuotaFlash(box);
  box.replaceChildren();
  if (none) { quotaFocus = ""; panelArranging = false; fit(); return; }
  // kept cards wait for a state to say which are hidden
  if (!quotas || (quotasKept && !(load.done || state.last))) {
    for (let i = 0; i < 2; i++) {
      const card = el("div", "pq-card");
      card.append(el("span", "skeleton sk-aq"), el("span", "skeleton sk-ring"));
      box.append(card);
    }
    fit();
    return;
  }
  if (panelArranging && magpieCore.panelArrange) {
    box.append(magpieCore.panelArrange(subs));
    if (view && view.scrollTop !== keep) view.scrollTop = keep;
    fit();
    return;
  }
  // what the arranging hid is left out, and what the Usage page hid, its
  // cards and their rows (onkashiko on X), but for the one a menu bar cell
  // was clicked for
  const hidden = new Set(state.settings?.panelUsageHidden || []);
  const peek = (q) => !!panelPeek && (trayCardID(q) === panelPeek || q.balanceCard === panelPeek || q.provider === panelPeek);
  const { cards, away } = panelPageCut(quotas, peek, hidden);
  // a balance, or a vendor's every account, at 0: behind the foot's button
  const zero = new Set(cards.filter((q) => quotaAtZero(q) && !peek(q)));
  let atZero = 0;
  // the sections in order: a vendor's accounts, or a run of balances
  const parts = [], groups = new Map();
  for (const q of cards) {
    if (away.has(q.provider)) continue;
    // a balance with windows (Command Code's credits beside its 5-hour and
    // weekly windows) is the windows' card; a balance alone, a figure
    if (q.balance && !q.windows?.length) {
      if (zero.has(q) && ++atZero && !panelZeroOpen) continue;
      const last = parts[parts.length - 1];
      if (last?.bals) last.bals.push(q);
      else parts.push({ bals: [q] });
      continue;
    }
    if (!groups.has(q.name)) parts.push({ name: quotaName(q), qs: groups.set(q.name, []).get(q.name) });
    groups.get(q.name).push(q);
  }
  for (const part of parts) {
    if (part.bals) { box.append(panelBalances(part.bals)); continue; }
    const { name, qs } = part;
    if (qs.every((q) => zero.has(q)) && (atZero += qs.length) && !panelZeroOpen) continue;
    const g = el("div", "pq-group");
    g.dataset.provider = qs[0].provider;
    const head = el("div", "pq-gh");
    head.append(icon(qs[0].icon), el("span", "pq-gn", name));
    // several accounts: how many, a quiet count by the name, which puts one
    // first; one: its plan and until when, at the right
    const first = qs.length > 1 && panelFirstOf(qs);
    if (first) head.append(panelFirstMenu(qs, first));
    else if (qs.length > 1) {
      const n = el("span", "pq-count", String(qs.length));
      n.title = t("{n} accounts", { n: qs.length });
      head.append(n);
    } else {
      const note = el("span", "pq-gnote" + (qs[0].renew === "off" ? " ends" : ""), [planName(qs[0].plan), qs[0].until ? planTerm(qs[0]) : ""].filter(Boolean).join(" · "));
      note.title = note.textContent;
      head.append(note);
    }
    // whether the rings say what is used or what is left, once above them,
    // turned here as by a ring (#184)
    if (qs.some((q) => !q.error && q.windows?.length)) {
      const m = el("button", "pq-mode", t(quotaLeft ? "Left" : "Used"));
      m.title = t(quotaLeft ? "Show how much of each window is used" : "Show how much of each window is left");
      m.onclick = () => setQuotaLeft(!quotaLeft);
      head.append(m);
    }
    g.append(head);
    const all = qs.length > 1 && quotaAllOf(qs, "pq-all", 3);
    if (all) g.append(all);
    // the accounts in full; none of them, the one in sight; folded, none
    const shut = all && magpieCore.quotaAllFolded(qs[0].provider);
    const full = qs.length > 1 ? qs.filter((q) => usageAcctOpen(q, qs)) : qs;
    if (!shut) for (const q of full.length ? full : [usageShown(qs)]) g.append(panelQuotaCard(q, first && sameUser(q.user, first.user)));
    if (qs.length > 1 && !shut) g.append(usageMore(qs, "pq-more"));
    box.append(g);
  }
  // the way to hide some and move them, and how many are hidden
  const foot = el("div", "pq-foot");
  const arrange = el("button", "pq-more pq-arrange", t("Arrange"));
  arrange.type = "button";
  arrange.title = t("Choose which subscriptions this tab shows, and their order");
  arrange.onclick = () => loadAsset("panelarrange.js").then(() => { panelArranging = true; panelPeek = ""; renderPanelQuota(); $("#panelQuota .pq-arow .pq-ahandle")?.focus(NO_SCROLL); }, statusErr);
  foot.append(arrange);
  if (atZero) {
    const z = el("button", "pq-more pq-zero", panelZeroOpen ? t("Fold the ones at 0") : t("{n} at 0", { n: atZero }));
    z.type = "button";
    z.title = t("Nothing left here: every window used up, or a balance of 0");
    z.setAttribute("aria-expanded", String(panelZeroOpen));
    z.onclick = () => { panelZeroOpen = !panelZeroOpen; try { localStorage.setItem("magpie.panelZeroOpen", panelZeroOpen); } catch {} renderPanelQuota(); box.querySelector(".pq-zero")?.focus(NO_SCROLL); };
    foot.append(z);
  }
  if (away.size) foot.append(el("span", "pq-hidden", t("{n} hidden", { n: away.size })));
  box.append(foot);
  restoreFlash();
  if (focused) box.querySelector(`.pq-card[data-card="${CSS.escape(focused)}"] .quota-refresh`)?.focus(NO_SCROLL);
  if (view && view.scrollTop !== keep && !box.querySelector(".pq-card.flash")) view.scrollTop = keep;
  panelAge();
  fit();
  requestAnimationFrame(focusQuotaCard);
}

// a vendor's count on the panel's Usage tab puts an account first
// (RealZeroP27 on X); its menu is panelfirst.js
const sameUser = (a, b) => !!a && !!b && String(a).toLowerCase() === String(b).toLowerCase();
function panelAcctsKey() {
  return panelAccts?.providers?.map((p) => p.account?.logins?.length > 1 && [p.id, p.routing, p.keepLogin, p.keepLoginAs, p.account.logins]);
}
function panelFirstOf(qs) {
  const p = panelAccts?.providers?.find((x) => x.id === qs[0].provider && x.account?.logins?.length > 1);
  if (!p) return null;
  const a = p.account, kept = keptLogin(p), user = firstLogin(a, p);
  const can = loginsInOrder(a, p).filter((l) => !l.token && !l.accessOnly && !l.lapsed && (!kept || (!l.paused && (l.active || l.on))));
  return can.length > 1 && can.some((l) => l.user !== user) ? { p, a, user, can } : null;
}
function panelFirstMenu(qs, f) {
  const b = el("button", "pq-count pq-pick");
  b.type = "button";
  b.title = t("{n} accounts", { n: qs.length });
  b.setAttribute("aria-label", b.title);
  menuOf(b);
  b.append(el("span", "", String(qs.length)), svg(CHEV, 9, 1.8));
  b.onclick = (e) => { e.stopPropagation(); if (b.classList.contains("open")) return closeProtoMenu(); loadAsset("panelfirst.js").then(() => magpieCore.panelFirstOpen(b, qs, f), statusErr); };
  return b;
}

// panelBalances is a run of balances on the Allowances tab, under their
// heading, as figures side by side.
function panelBalances(bals) {
  const g = el("div", "pq-group");
  const head = el("div", "pq-gh");
  head.append(el("span", "pq-gn", t("Balances")));
  g.append(head);
  const grid = el("div", "pq-bals");
  for (const q of bals) {
    const card = el("div", "pq-card bal");
    card.dataset.card = trayCardID(q);
    card.title = [q.name, q.user].filter(Boolean).join(" · ");
    // whose balance, at a glance: the provider's logo before its name
    const who = el("span", "pq-sub pq-bn");
    who.append(icon(q.icon || "generic"), el("span", "", q.name), quotaRefresh(q));
    card.append(who);
    // a balance field with several amounts: the first as the figure,
    // the others each a quiet line, a percent a meter (#420); what the
    // vendor says it is made of, those lines too
    const parts = balanceShown(q) || [{ text: q.balance }];
    for (const [i, p] of parts.entries()) {
      let amount;
      if (!i && !p.label) card.append(amount = el("b", "pq-amt", balanceText(p)));
      else if (!i) {
        amount = el("span", "pq-lead");
        amount.append(el("b", "pq-amt", balanceText(p)), el("span", "", p.label));
        card.append(amount);
      } else {
        amount = el("span", "pq-sub pq-bp" + (p.soon ? " soon" : ""));
        amount.append(el("span", "", p.label || ""), el("b", "", balanceText(p)));
        card.append(amount);
      }
      // an amount the reply hadn't, "—": why, on hover (#1993)
      if (p.error) amount.title = p.error;
      if (p.percent != null) card.append(balanceMeter(p.percent));
    }
    // standing in for a reading that failed just now: as of when
    if (q.asOf) {
      card.classList.add("stale");
      card.title += "\n" + asOfText(q);
      card.append(el("span", "pq-sub pq-asof", t("As of {when}", { when: stamp(q.asOf) })));
    }
    grid.append(card);
  }
  g.append(grid);
  return g;
}

// asOfText dates a cached allowance and distinguishes a deliberate skip
// from a failed read (such as the vendor rate limiting its usage endpoint).
function asOfText(q, short = false) {
  const text = short ? t("As of {when}", { when: stamp(q.asOf) })
    : t(q.readDeferred ? "As of {when} — not refreshed this time" : "As of {when} — couldn't be read just now", { when: new Date(q.asOf).toLocaleString(intlLang()) })
      + (!q.readDeferred && q.readError ? " · " + q.readError : "");
  return q.windows?.some((w) => w.resetsAt && new Date(w.resetsAt).getTime() <= Date.now())
    ? text + " · " + t("A cached window has expired; current allowance is unknown") : text;
}

// shortWindow: "5 hours" as 5h, "7 days" as 7d; any other name as it is.
function shortWindow(name) {
  const m = /^(\d+)\s*(minute|hour|day|week|month)s?$/i.exec(name || "");
  return m ? m[1] + { minute: "m", hour: "h", day: "d", week: "w", month: "mo" }[m[2].toLowerCase()] : t(name);
}

function panelQuotaCard(q, first = false) {
  const card = el("div", "pq-card");
  card.dataset.card = trayCardID(q);
  if (q.balanceCard) card.dataset.balCard = q.balanceCard;
  // by the name the user gave the account, or the key plan it stands
  // in for (#1515), before the account itself
  // and its eye while Hide accounts is on, as on the Usage page (yogurt36)
  const who = el("span", "pq-who");
  if (first) {
    const tick = el("span", "pq-first");
    tick.append(svg(CHECK, 10, 2.2));
    tick.title = t("First");
    who.append(tick);
    card.classList.add("first");
  }
  who.append(el("span", "pq-user" + (q.alias && q.named ? " own-name" : ""), q.alias || q.user || q.name));
  if ((q.user || q.alias) && window.hideAccounts) who.append(hideAccounts.eye(q.user || q.alias, q.provider));
  card.append(who);
  card.title = [q.name, q.alias, q.user, q.seat && q.seat !== q.alias && "≡ " + q.seat, planName(q.plan), q.until ? planTerm(q) : "", q.balance && t("Balance") + " " + q.balance].filter(Boolean).join(" · ");
  if (q.error) {
    card.classList.add("err");
    card.append(pqLine(quotaError(q.error, q), q, " err", q.error));
    card.title += "\n" + q.error;
    return card;
  }
  if (q.asOf) {
    card.classList.add("stale");
    card.title += "\n" + asOfText(q);
  }
  const balance = q.balance && balanceRow(q, "What is left on the account besides its windows", false);
  // a pool's 5-hour and weekly rings, every pool's (a third pool once left
  // Claude's out: 01huadalang on Discord), else three
  const fam = familyWindows(q.windows.filter((w) => !w.unlimited && !quotaNoShare(w)));
  const says = (f) => q.windows.filter(f).map((w) => t(w.name) + " " + quotaText(w)).join(" · ");
  const tx = says(quotaNoShare), wallets = says((w) => w.balance != null);
  if (!fam.length && (tx || q.windows.some((w) => w.unlimited))) {
    card.append(pqLine(tx || t("Unlimited"), q));
    if (balance) card.append(balance);
    return card;
  }
  const ws = fam.slice(0, fam.some((w) => w.members) ? Math.max(4, fam.filter((w) => w.members).length) : 3);
  // when the windows begun start again: the first bare, the others by name
  const begun = ws.filter((w) => w.resetsAt && w.used > 0);
  const say = el("span", "pq-say", begun.length
    ? begun.map((w, i) => {
      const at = new Date(w.resetsAt);
      // the first deadline named as one: a bare "↻ 14:26" read as a
      // refresh to click (#840, hhh2210)
      const n = i || w.members ? ringName(w) + " " : "";
      return n + (at <= Date.now() || !n ? resetText(at) : resetClock(at));
    }).join(" · ")
    : ws.some((w) => w.used > 0) ? "" : t("Not used yet"));
  // the first window's own pace too, while its line is drawn and the
  // deadline named is that window's alone (#2079)
  const line = quotaRange !== "off" && begun.length === 1 && begun[0] === ws[0] && !ws[0].tiers ? quotaWindowLine(q, ws[0]) : null;
  const pace = line ? quotaEtaText(line, Date.now()) : "";
  if (pace) say.append(el("span", "pq-pace", " · " + pace));
  card.append(pqLine(say, q));
  const rings = el("span", "pq-rings" + (ws.length > 4 ? " many" : ""));
  for (const w of ws) {
    const used = to100(w.used);
    const r = el("span", "pq-ring" + (used >= 90 ? " full" : ""));
    const dial = el("span", "pq-dial");
    dial.style.setProperty("--p", quotaFill(w));
    dial.append(el("b", "", quotaFill(w) + "%"));
    // a pool's ring: its first word over its span, too long for one line
    const two = ringParts(w), rn = el("span", "pq-rn" + (two ? " pq-rn2" : ""), two ? void 0 : ringName(w));
    two?.forEach((x) => rn.append(el("span", "", x)));
    r.append(dial, rn);
    r.title = t(w.name) + " · " + quotaText(w) + (w.resetsAt ? "\n" + resetText(new Date(w.resetsAt), new Date(w.resetsAt).toLocaleString(intlLang())) + (new Date(w.resetsAt) > Date.now() ? " · " + untilText(new Date(w.resetsAt)) : "") : "")
      + (w.tiers ? "\n\n" + tiersText(w) + "\n" : "")
      + (w.members ? "\n\n" + poolTip(w) + "\n" : "")
      + "\n" + t(quotaLeft ? "Show how much of each window is used" : "Show how much of each window is left");
    // used or left turns here too, as on the Usage page (#124)
    r.onclick = () => setQuotaLeft(!quotaLeft);
    rings.append(r);
  }
  card.append(rings);
  // a wallet beside the rings (Kimi Code's booster, "Extra usage"): what
  // is left on it, not only on the Usage page (apple_test_src on X)
  if (wallets) card.append(el("span", "pq-sub", wallets));
  if (balance) card.append(balance);
  // the first window's cycle, a thin line under the card (#651)
  const spark = ws[0] && !ws[0].tiers ? quotaSpark(q, ws[0]) : null;
  if (spark) card.append(spark);
  if (q.asOf) card.append(el("span", "pq-sub pq-asof", asOfText(q, true)));
  if (q.resets?.count) {
    const r = el("div", "pq-resets");
    r.append(resetsWords(q.resets, q));
    if (codexResetCard(q)) { // as on the Usage page
      const use = el("button", "pq-use", t("Use one…"));
      use.title = resetUseTitle(q);
      use.onclick = () => askReset(q);
      r.append(use);
    }
    card.append(r);
  }
  const policy = autoResetRow(q, "pq-autoreset");
  const credits = creditsRow(q, "pq-credits");
  if (policy || credits) {
    // the options fold to one line saying how each is set (#2356,
    // detail47: Codex占用过多界面空间，导致其他供应商被遮挡); open until
    // the user folds them
    const id = trayCardID(q);
    const folded = panelOptsFolded.has(id);
    const fold = el("button", "pq-opts-fold");
    fold.type = "button";
    fold.append(svg(CHEV, 11, 1.6));
    fold.setAttribute("aria-expanded", String(!folded));
    fold.title = t(folded ? "Unfold" : "Fold");
    fold.onclick = (e) => {
      e.stopPropagation();
      if (folded) panelOptsFolded.delete(id); else panelOptsFolded.add(id);
      keep("panelOptsFolded", [...panelOptsFolded]);
      renderPanelQuota();
      $(`#panelQuota .pq-card[data-card="${CSS.escape(id)}"] .pq-opts-fold`)?.focus(NO_SCROLL);
    };
    if (folded) {
      const row = el("div", "pq-autoreset pq-opts-brief");
      const say = el("span", "ar-say");
      say.append(fold);
      if (policy) {
        const w = autoResetWhen(q);
        const on = AUTO_RESET_CASES.filter((c) => w[c.id]);
        say.append(el("b", "", t("Auto-use resets:")), document.createTextNode(" " + (on.length === 1 ? t(on[0].say) : t(on.length ? "On" : "Off"))));
      }
      if (credits) {
        if (policy) say.append(document.createTextNode(" · "));
        say.append(el("b", "", t("Use credits:")), document.createTextNode(" " + t(creditsLast(q) ? "On, after everything else" : creditsFirst(q) ? "On, before another account" : creditsOn(q) ? "On" : "Off")));
      }
      row.append(say);
      card.append(row);
    } else {
      (policy || credits).querySelector(".ar-say").prepend(fold);
      card.append(...[policy, credits].filter(Boolean));
    }
  }
  return card;
}
// panelOptsFolded: the panel cards, by id, whose options are folded.
const panelOptsFolded = new Set(kept("panelOptsFolded", []));

// resetsWords shows the remaining resets and when they expire.
function resetsWords(r, q) {
  const w = el("span", "resets-words");
  if (r.byWindow) {
    const parts = [];
    if (r.fiveHour) parts.push(t(r.fiveHour === 1 ? "1 five-hour reset" : "{n} five-hour resets", { n: r.fiveHour }));
    if (r.weekly) parts.push(t(r.weekly === 1 ? "1 weekly reset" : "{n} weekly resets", { n: r.weekly }));
    w.append(el("span", "resets-n", "↺ " + parts.join(" · ")));
    w.title = r.team ? t("The team plan's resets, used on the provider's site") : t("The plan's resets, used on the provider's site");
    if (r.until) {
      const at = new Date(r.until);
      w.append(el("span", "resets-until", " · " + t("until {when}", { when: resetClock(at) })));
      if (!r.each?.length) w.title += "\n" + t("The first runs out {when}", { when: at.toLocaleString(intlLang()) });
    }
    if (r.each?.length) w.title += "\n" + resetsEach(r);
    return w;
  }
  w.append(el("span", "resets-n", "↺ " + t(r.count === 1 ? "1 reset" : "{n} resets", { n: r.count })));
  if (r.until) {
    const at = new Date(r.until);
    w.append(el("span", "resets-until", " · " + t("until {when}", { when: resetClock(at) })));
    w.title = r.each?.length ? resetsEach(r) : t("The first runs out {when}", { when: at.toLocaleString(intlLang()) });
    // whether the one that runs out first is kept from going to waste:
    // with Auto-use on it is used shortly before it does (#624, #719)
    // or, the week's alone, when the week runs out (tongzhenbao on X)
    if (q && autoResetKept(q)) {
      const { expiring: x, week } = autoResetWhen(q);
      w.append(el("span", "resets-kept" + (x || week ? " on" : ""), " · " + t(x ? "auto-used before it expires" : week ? "auto-used when the week runs out" : "not auto-used")));
      w.title += "\n" + t(x ? "Auto-use is on: the reset that runs out first is used {lead} before it does, if this account's windows have been used, so what they have left can be used until then and it isn't lost; at once if the account is held up until after then."
        : week ? "Auto-use is on for a used-up week: a reset is used by itself when this account's week is used up, before its credits are spent. One about to run out is otherwise lost unless it's used by hand or the week runs out before then."
        : "Auto-use is off: the reset that runs out first is lost unless it's used by hand before then.", resetLeadVars());
    }
  } else if (r.each?.length) w.title = resetsEach(r);
  return w;
}

// resetsEach: every reset left and when it runs out, soonest first (#960)
function resetsEach(r) {
  return r.each.map((c, i) => {
    const when = c.until ? new Date(c.until).toLocaleString(intlLang()) : "";
    if (c.window === "fiveHour") return when ? t("Five-hour reset runs out {when}", { when }) : t("Five-hour reset never runs out");
    if (c.window === "weekly") return when ? t("Weekly reset runs out {when}", { when }) : t("Weekly reset never runs out");
    return when ? t("Reset {n} runs out {when}", { n: i + 1, when }) : t("Reset {n} never runs out", { n: i + 1 });
  }).join("\n");
}

// codexResetCard: this computer's Codex card, or a remote magpie's (#3850)
function codexResetCard(q) {
  if (!q.resets || q.resets.byWindow) return false;
  return q.provider === "codex" || !!(q.from && q.user && /^[^/]+\/codex$/.test(q.provider || ""));
}

// resetUseTitle: a use spends the one that runs out first
function resetUseTitle(q) {
  const r = q.resets;
  return (r.until
    ? t("Uses the reset that runs out first ({when}), never one that lasts longer.", { when: new Date(r.until).toLocaleString(intlLang()) })
    : t("Uses one of its resets; none of them runs out."))
    + "\n" + t("This account's windows start again at once, as if none had been used. You're asked before anything is spent.");
}

// Whether a Codex account spends a reset by itself (codexAutoReset, the CLI's
// quota auto-reset), off unless turned on; only a named account can have it.
const AUTO_RESET_KEPT = { codex: "codexAutoReset" };
function autoResetKept(q) {
  return !!(q.user && AUTO_RESET_KEPT[q.provider] && !q.resets?.byWindow);
}
function autoResetOn(q) {
  const w = autoResetWhen(q);
  return w.week || w.expiring;
}
// autoResetWhen: the times it uses one by itself, a switch each (#2078);
// one not kept to one (codexAutoResetOnly) uses one at both.
function autoResetWhen(q) {
  if (!autoResetKept(q) || !(state.settings?.[AUTO_RESET_KEPT[q.provider]] || []).includes(q.user.toLowerCase())) return { week: false, expiring: false };
  return autoResetWhenOf(state.settings?.codexAutoResetOnly?.[q.user.toLowerCase()]);
}
function autoResetWhenOf(only) {
  return { week: only !== "expiring", expiring: only !== "week" };
}
// AUTO_RESET_CASES: the two times, in the order they're shown, with their
// words and what each switch's title says on and off.
const AUTO_RESET_CASES = [
  { id: "week", say: "when its week runs out",
    on: "On: a reset is used by itself when this account's week is used up and no other account can answer, one a week at most. The five hours running out never uses one. Click to turn it off.",
    off: "Off: a used-up week is waited out, and the vendor may start it again sooner; requests go to your other accounts, or are refused with why. Click to turn it on." },
  { id: "expiring", say: "before one expires",
    on: "On: the reset that runs out first is used {lead} before it does, if this account's windows have been used, or at once when the account is held up until after then. Click to turn it off.",
    off: "Off: a reset that runs out unused is lost. Click to turn it on." },
];
// autoResetStatus says what the account does now, after a switch.
function autoResetStatus(user, w) {
  if (w.week && w.expiring) return t("{who} uses a reset by itself when its week runs out, or before one expires", { who: user });
  if (w.week) return t("{who} uses a reset by itself only when its week runs out", { who: user });
  if (w.expiring) return t("{who} uses a reset by itself only before one expires", { who: user });
  return t("{who} no longer uses a reset by itself", { who: user });
}

// autoResetRow: that say on an account's card, each time on a line with its switch (#719, #2078).
function autoResetRow(q, cls) {
  if (!autoResetKept(q)) return null;
  const on = autoResetOn(q);
  const row = el("div", cls + " ar-split" + (on ? " on" : ""));
  const say = el("span", "ar-say");
  say.append(el("b", "", t("Auto-use resets:")));
  const used = resetsUsedLine(q);
  if (used) say.append(used);
  const cases = el("div", "ar-cases");
  const w = autoResetWhen(q);
  for (const c of AUTO_RESET_CASES) {
    const line = el("div", "ar-case" + (w[c.id] ? " on" : ""));
    line.dataset.case = c.id;
    const words = el("span", "ar-case-say", t(c.say));
    words.title = t(w[c.id] ? c.on : c.off, resetLeadVars());
    line.append(words, autoResetButton(q, c));
    cases.append(line);
  }
  row.dataset.user = q.user;
  row.append(say, cases);
  return row;
}

// resetsUsedLine: the last reset magpie used, when and why; every one in its
// title (foobra12 on Discord). Nothing when magpie used none.
function resetsUsedLine(q) {
  const used = q.resetsUsed || [];
  if (!used.length) return null;
  const line = el("span", "ar-used");
  const last = used[0];
  line.textContent = t("Last reset used: {when} · {why}", { when: stamp(last.at), why: resetUsedWhy(last.why) });
  line.title = used.map((u) => stamp(u.at) + " · " + resetUsedWhy(u.why)).join("\n");
  return line;
}
function resetUsedWhy(why) {
  if (why === "week") return t("by itself, its week used up");
  if (why === "expiring") return t("by itself, before it expired");
  return t("by hand");
}
function autoResetTitle(on) {
  return t(on ? "On: a reset is used by itself when this account's week is used up and no other account can answer, one a week at most, and the one about to run out is used {lead} before it does, if the account has been used, or at once when the account is held up until after then. Otherwise the five hours running out never uses one. Click to turn it off."
    : "Off: this account's resets are used only by hand. Turned on, one is used by itself when its week is used up and no other account can answer, one a week at most, and the one about to run out {lead} before it does, if the account has been used, or at once when the account is held up until after then. Otherwise the five hours running out never uses one.", resetLeadVars());
}

// How long before a reset runs out it is used (codexResetLead; the owner, 10-30):
// half an hour unless set or out of range, as the gateway reads it. RESET_LEADS in minutes.
const RESET_LEADS = [3, 5, 10, 15, 30, 60, 120, 180, 360, 720, 1440];
function resetLeadMinutes(s = state?.settings) {
  const m = s?.codexResetLead;
  return Number.isInteger(m) && m >= 3 && m <= 1440 ? m : 30;
}
function resetLeadWords(m) {
  return m < 60 || m % 60 ? t("{n} min", { n: m }) : t("{n} h", { n: m / 60 });
}
const resetLeadVars = (s) => ({ lead: resetLeadWords(resetLeadMinutes(s)) });

// autoResetBrief: the say and its switch beside an account's name in brief (#801).
function autoResetBrief(q) {
  if (!autoResetKept(q)) return null;
  const on = autoResetOn(q);
  const s = el("span", "acct-auto" + (on ? " on" : ""));
  if (q.resets?.count) s.append(el("span", "acct-auto-n", "↺ " + q.resets.count + " ·"));
  s.append(el("span", "acct-auto-say", t("Auto-use")), autoResetButton(q));
  const w = autoResetWhen(q);
  s.title = (q.resets?.count ? t(q.resets.count === 1 ? "1 reset" : "{n} resets", { n: q.resets.count }) + "\n" : "")
    + t("Auto-use resets:") + "\n" + AUTO_RESET_CASES.map((c) => "· " + t(c.say) + ": " + t(w[c.id] ? "On" : "Off")).join("\n");
  const used = resetsUsedLine(q);
  if (used) s.title += "\n" + used.textContent;
  return s;
}

// autoResetButton: a switch; with c, that time alone, else both (the brief's).
function autoResetButton(q, c) {
  const on = c ? autoResetWhen(q)[c.id] : autoResetOn(q);
  const b = libSwitch("auto-reset", on, t("Auto-use resets") + (c ? " · " + t(c.say) : ""));
  b.title = c ? t(on ? c.on : c.off, resetLeadVars()) : autoResetTitle(on);
  if (c) b.dataset.case = c.id;
  b.onclick = async (e) => {
    e.stopPropagation();
    if (b.disabled) return;
    b.disabled = true;
    try {
      prefs = await writingPrefs(api("settings/" + q.provider + "-auto-reset", c ? { user: q.user, on: !on, when: c.id } : { user: q.user, on: !on }));
      state.settings = prefs;
      status(autoResetStatus(q.user, autoResetWhen(q)), "ok");
      renderQuotas();
      if ($("#codexAutoResetRow")) renderAutoResetOwn(prefs); // Codex's editor says the same
    } catch (err) {
      b.disabled = false;
      statusErr(err);
    }
  };
  return b;
}

// A Codex account's credits: spent (codexNoCredits, on by default), last
// (codexCreditsLast, gokoshiki) or first (codexCreditsFirst, jojonas_xyz on X).
function creditsKept(q) {
  return !!(q.user && q.provider === "codex");
}
function creditsOn(q) {
  return creditsKept(q) && !(state.settings?.codexNoCredits || []).includes(q.user.toLowerCase());
}
function creditsLast(q) {
  return creditsOn(q) && (state.settings?.codexCreditsLast || []).includes(q.user.toLowerCase());
}
function creditsFirst(q) {
  return creditsOn(q) && !creditsLast(q) && (state.settings?.codexCreditsFirst || []).includes(q.user.toLowerCase());
}

// creditsRow: that say on an account's card, its switches beside it.
function creditsRow(q, cls) {
  if (!creditsKept(q)) return null;
  const on = creditsOn(q);
  const row = el("div", cls + (on ? " on" : ""));
  const say = el("span", "ar-say");
  say.append(el("b", "", t("Use credits:")), document.createTextNode(" " + t(on ? "when its windows run out, so a task goes on" : "no — held when a window runs out")));
  say.title = creditsTitle(on);
  row.dataset.user = q.user;
  row.append(say, creditsButton(q));
  if (on) {
    // one of first and last at most
    const first = creditsFirst(q), last = creditsLast(q);
    const line = (cls, on, say, title, body, said) => {
      const l = el("div", "ar-case " + cls + (on ? " on" : ""));
      const words = el("span", "ar-case-say", t(say));
      words.title = t(title);
      l.append(words, creditsSwitch(q, cls.slice(3), on, words.title, body, t("Use credits") + " · " + words.textContent, on ? "{who} spends its credits when its windows run out" : said));
      row.append(l);
    };
    line("ar-credits-first", first, "Before moving to another account", first ? "On: past its windows, it keeps its place and Codex's sign-in while it holds credits. Click to turn it off."
      : "Off: nearly used up, it gives way to an account with room, Codex's sign-in too. Click to turn it on.", { on: true, first: !first }, "{who} spends its credits before moving to another account");
    line("ar-credits-last", last, "Only after every other account, key and fallback", last ? "On: past its windows, it goes after every other account, key and fallback, so its credits are spent last. Click to turn it off." : "Off: past its windows, it answers on its credits when Routing comes to it.", { on: true, last: !last }, "{who} spends its credits only after everything else");
  }
  return row;
}
function creditsTitle(on) {
  return t(on ? "On: once one of this account's windows is used up, ChatGPT answers on the account's credits, if it holds any, so a task goes on. Click to turn it off."
    : "Off: once one of this account's windows is used up, by magpie's latest reading (refreshed about every minute), magpie holds it till the window renews, and requests go to your other accounts, groups and fallbacks rather than spending its credits. With none of them left, a request is refused with why, unless Auto-use resets is on and its week is used up: then a reset is used first.");
}

function creditsButton(q) {
  const on = creditsOn(q);
  return creditsSwitch(q, "use-credits", on, creditsTitle(on), { on: !on }, t("Use credits"), on ? "{who} no longer spends its credits: held when a window runs out" : "{who} spends its credits when its windows run out");
}
function creditsSwitch(q, cls, on, title, body, label, said) {
  const b = libSwitch(cls, on, label);
  b.title = title;
  b.onclick = async (e) => {
    e.stopPropagation();
    if (b.disabled) return;
    b.disabled = true;
    try {
      prefs = await writingPrefs(api("settings/codex-credits", { user: q.user, ...body }));
      state.settings = prefs;
      status(t(said, { who: q.user }), "ok");
      // under an account's ⋯ on Providers, that list again
      if (b.closest(".acc")) renderProviders();
      renderQuotas();
    } catch (err) {
      b.disabled = false;
      statusErr(err);
    }
  };
  return b;
}

function pluginCheckin(id, name) {
  return {
    plugin: id, api: "plugin-checkin",
    say: t("{name}'s daily check-in, pressed by its plugin", { name }),
    on: t("On: magpie has the {name} plugin check each account in once a day, as its provider's Daily check-in does. Click to turn it off.", { name }),
    off: t("Have the {name} plugin check each account in once a day, as its provider's Daily check-in does", { name }),
  };
}
function pluginCheckinOn(id) {
  const prefs = state.settings;
  return !!(prefs?.pluginCheckins?.[id] ?? prefs?.checkinPlugins?.find((p) => p.id === id)?.on);
}
function checkinRow(q, first, subs) {
  const by = q.checkinBy || "";
  const id = by.startsWith("plugin:") ? by.slice(7) : by;
  const vendor = pluginCheckin(id, q.name || id);
  const on = pluginCheckinOn(vendor.plugin);
  const r = q.checkin;
  const today = checkinToday();
  // a reason an earlier card of the vendor's says is in the tooltip only
  // (leeoswald368: many Qoder accounts, one long reason each)
  const msg = r?.msg && subs.find((x) => (x.checkinBy || "") === by && x.checkin?.day === today && x.checkin.msg === r.msg) === q ? " · " + r.msg : "";
  const row = el("div", "wb-checkin");
  row.dataset.feature = "warmups";
  let kind = "", text;
  const last = r && r.day !== today && (r.outcome === "claimed" || r.outcome === "done") ? t("last checked in {day}", { day: r.day }) : "";
  if (r && r.day === today) {
    switch (r.outcome) {
      case "claimed":
      case "done":
        if (r.again) {
          // "already in" before noon with no claim magpie saw: maybe the
          // vendor's day before, so not shown as today's (#3326)
          kind = "wait";
          text = t("{name} says already checked in; its day may not have turned yet, so magpie asks again later", { name: checkinVendorName(r, q.name) });
          break;
        }
        kind = "ok";
        text = t("Checked in today") + (r.credit ? " +" + r.credit : "") + (r.streak ? " · " + t("{n}-day streak", { n: r.streak }) : "");
        break;
      case "ineligible":
      case "inactive":
        text = t(r.outcome === "inactive" ? "No check-in event now" : "Not eligible for the daily check-in") + msg + (r.again ? " · " + t("magpie asks again later") : "");
        if (r.msg) row.dataset.why = "";
        break;
      case "captcha":
        // the vendor wants a captcha, which magpie never solves
        text = t("Asks for a captcha; check in in its own app") + msg;
        break;
      case "own-app":
        text = t("{name} only gives check-in credits to its own app; check in in the {name} app", { name: checkinVendorName(r, q.name) });
        break;
      default:
        kind = "bad";
        // why, in the row: a reason only in the tooltip read as no reason (#808)
        text = t(on ? "Check-in failed; magpie tries again later" : "Check-in failed") + msg;
    }
  } else if (q.checkinOff) {
    // left out on its own in Settings (#1902)
    text = [t("Auto check-in is off for this account"), last].filter(Boolean).join(" · ");
  } else {
    kind = on ? "wait" : "";
    const at = on && state.settings?.checkinAt ? t("checks in from {at}", { at: state.settings.checkinAt }) : "";
    text = [t(on ? "Not checked in yet today" : "Auto check-in is off"), at, last].filter(Boolean).join(" · ");
  }
  row.dataset.state = kind || "none";
  const say = el("span", "ci-say");
  say.append(el("i", "ci-dot" + (kind ? " " + kind : "")), el("span", "", text));
  say.title = [t(vendor.say), r?.msg].filter(Boolean).join("\n");
  row.append(say);
  if (!first) return row;
  const auto = el("button", "text ci-auto" + (on ? " on" : ""), t("Auto check-in"));
  auto.type = "button";
  auto.setAttribute("aria-pressed", String(on));
  auto.title = t(on ? vendor.on : vendor.off);
  auto.onclick = async (e) => {
    e.stopPropagation();
    auto.disabled = true;
    try {
      prefs = await writingPrefs(api("settings/" + vendor.api, vendor.plugin ? { provider: vendor.plugin, on: !on } : { on: !on }));
      state.settings = prefs;
      status(t(on ? "Daily check-in turned off" : "Daily check-in turned on; magpie checks in within a few minutes"), "ok");
      renderQuotas();
    } catch (err) {
      auto.disabled = false;
      statusErr(err);
    }
  };
  row.append(auto);
  const due = subs.filter((x) => (x.checkinBy || "") === by && checkinDue(x, today));
  if (due.length) {
    const now = el("button", "text ci-now", t("Check in now"));
    now.type = "button";
    now.title = t("Check in now for the accounts not checked in today");
    now.onclick = async (e) => {
      e.stopPropagation();
      now.disabled = true;
      now.classList.add("busy");
      try {
        const rs = await api("usage/" + vendor.api, vendor.plugin ? { provider: vendor.plugin } : {});
        const said = checkinPressSaid(rs);
        status(said.text, said.bad ? "err" : "ok");
      } catch (err) {
        statusErr(err);
      }
      loadQuotas();
    };
    row.append(now);
  }
  return row;
}

function checkinDue(x, today = checkinToday()) {
  if (!x.checkins || x.checkinOff) return false;
  const r = x.checkin;
  return !r || r.day !== today || r.outcome === "failed" || r.again
    || !!(r.until && Date.parse(r.until) <= Date.now());
}

// checkinPressSaid: what a press came to, a count per kind (#3326)
function checkinPressSaid(rs) {
  const n = {};
  let cr = 0;
  for (const r of rs || []) {
    const o = r.outcome, k = r.again || o === "inactive" || o === "ineligible" ? "Not available yet: {n}"
      : o === "claimed" && r.asked ? "Claimed: {n}"
      : o === "claimed" || o === "done" ? "Already checked in today: {n}"
      : o === "captcha" || o === "own-app" ? "Check in in its own app: {n}" : "Check-in failed for {n} account(s)";
    n[k] = (n[k] || 0) + 1;
    if (r.asked && o === "claimed") cr += r.credit || 0;
  }
  const bad = n["Check-in failed for {n} account(s)"] || 0;
  return { bad, text: Object.keys(n).map((k) => t(k === "Claimed: {n}" && cr ? "Claimed: {n} (+{credits} credits)" : k, { n: n[k], credits: Math.round(cr * 100) / 100 })).join(" · ") || t("Check-in status refreshed") };
}

function checkinVendorName(r, fallback) {
  const id = r?.by?.replace(/^plugin:/, "");
  return r?.vendor || fallback || (id && subOf(id)?.name) || id || t("Provider");
}

// checkinToday gives the Beijing day used by plugin check-ins.
function checkinToday() {
  return new Date(Date.now() + 8 * 3600e3).toISOString().slice(0, 10);
}


// panelAge: on the Usage tab, the footer says how old what it shows is.
function panelAge() {
  const a = $("#pqAge");
  if (!a) return;
  a.hidden = mode !== "panel" || panelTab !== "usage" || !quotasAt;
  if (!a.hidden) a.textContent = t("Updated {when}", { when: ago(quotasAt) });
}
if (mode === "panel") setInterval(panelAge, 30000);

// quotaFit stacks every window's count once one's doesn't fit (#90) and
// lines up the bars beside each other (#3955), on the next frame: in the
// observer's call WebKit reports a ResizeObserver loop (account-mask).
const quotaFitting = new Set();
const quotaFit = new ResizeObserver((es) => {
  if (!quotaFitting.size) requestAnimationFrame(fitQuotas);
  for (const { target } of es) quotaFitting.add(target);
});
function fitQuotas() {
  fitQuota([...quotaFitting]);
  quotaFitting.clear();
}
// fitQuota fits the groups of windows given, every one's sizes read before
// any is changed: a read after a change lays the page out again, and a card
// of hundreds of accounts, each group's names reset and then read, was laid
// out once a group, in WebKit seconds a render at 600 (#5310).
function fitQuota(groups) {
  const wide = (e) => [...e.children].reduce((w, c) => w + c.getBoundingClientRect().width, 0) + 4 * (e.children.length - 1);
  const wraps = groups.map((g) => [...g.querySelectorAll(".quota-labels")].some((l) => {
    const [name, n] = l.children;
    return name.getBoundingClientRect().width + 6 + wide(n) > l.clientWidth;
  }));
  const labels = groups.map((g) => [...g.querySelectorAll(":scope > .quota > .quota-labels")]);
  groups.forEach((g, i) => {
    g.classList.toggle("stacked", wraps[i]);
    for (const l of labels[i]) l.style.minHeight = "";
  });
  // each name's row and height, then the tallest of each row's to each
  const read = labels.map((ls) => ls.map((l) => [l.offsetTop, l.getBoundingClientRect().height]));
  labels.forEach((ls, i) => {
    const top = {};
    for (const [y, h] of read[i]) top[y] = Math.max(top[y] || 0, h);
    ls.forEach((l, j) => { const [y, h] = read[i][j]; if (top[y] > h + 0.5) l.style.minHeight = top[y] + "px"; });
  });
}

// balanceRow: what is left, a line per amount, the first the one that
// counts (#420); when it was read under it unless when is false
function balanceRow(sub, why, when = true) {
  const parts = balanceShown(sub);
  const b = el("div", "quota-balance" + (parts?.length ? " parts" : ""));
  b.title = t(why);
  if (!parts?.length) b.append(el("span", "", t("Balance")), el("b", "", sub.balance));
  for (const [i, p] of (parts || []).entries()) {
    const row = el("div", "bal-part" + (i ? "" : " lead") + (p.soon ? " soon" : ""));
    row.append(el("span", "", p.label || (i ? "" : t("Balance"))), el("b", "", balanceText(p)));
    if (p.error) row.title = p.error;
    if (p.percent != null) row.append(balanceMeter(p.percent));
    b.append(row);
  }
  const read = when && readWhen(sub, when === "refresh");
  if (read) b.append(read);
  return b;
}

// balanceShown: a balance's amounts, when it has several (wwcraft_); a
// part that expires says in how many days (tenacious_eagle)
function balanceShown(q) {
  if (q.balanceParts?.length) return q.balanceParts;
  if (!q.balanceSplit?.length) return null;
  return [{ text: q.balance }, ...q.balanceSplit.map((p) => p.expires ? { ...p, ...expiresIn(p.expires) } : { ...p, label: t(p.label) })];
}
// expiresIn: days until ends, soon within a week
function expiresIn(ends) {
  const day = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate()), n = Math.round((day(new Date(new Date(ends) - 1)) - day(new Date())) / 864e5);
  return { days: n, soon: n <= 7, label: n <= 0 ? t("Expires today") : n === 1 ? t("Expires tomorrow") : t("Expires in {n} days", { n }) };
}

// balanceMeter: a balance field's percent, as a meter, filled as Left or
// Used says (#3193)
function balanceMeter(percent) {
  const used = to100(percent);
  const track = el("div", "quota-track" + (used >= 90 ? " full" : ""));
  const fill = el("i");
  fill.style.width = (quotaLeft ? 100 - used : used) + "%";
  track.append(fill);
  return track;
}

// balanceText: a part's figure; a percent one on Left says what is left
function balanceText(p) {
  if (p.percent == null || !quotaLeft) return p.text;
  const n = 100 - to100(p.percent);
  return t("{n} left", { n: (Number.isInteger(n) ? n : n.toFixed(1)) + "%" });
}

// readWhen: when a card's figures were read, quietly under them: "As of
// …" for one standing in for a reading that failed just now, else how
// long ago, kept current. On the Usage page (refresh) the card's own
// refresh is left of it.
function readWhen(q, refresh = false) {
  let s;
  if (q.history && q.readAt) {
    s = el("div", "quota-read", t("Last reading {when}", { when: quotaCycleDate(Date.parse(q.readAt)) }));
  } else if (q.asOf) {
    s = el("div", "quota-read stale", asOfText(q));
    s.title = asOfText(q);
  } else if (q.readAt) {
    s = el("div", "quota-read");
    const when = el("span", "quota-ago", t("Updated {when}", { when: ago(q.readAt) }));
    when.dataset.ago = q.readAt;
    s.append(when);
    s.title = new Date(q.readAt).toLocaleString(intlLang());
  } else return null;
  if (refresh) s.append(quotaRefresh(q));
  return s;
}
setInterval(() => {
  for (const s of document.querySelectorAll(".quota-ago[data-ago]")) s.textContent = t("Updated {when}", { when: ago(s.dataset.ago) });
}, 30000);

// quotaRefresh reads the hovered card's account or key allowance (#840).
const quotaRefreshing = new Map();
let keptQuotaRefresh = null;
// a redraw reuses the controls, so no reading restarts their motion
function keepQuotaRefresh(box) {
  const buttons = [...box.querySelectorAll(".quota-refresh")];
  const focused = buttons.find(b => b === document.activeElement);
  keptQuotaRefresh = new Map(buttons.map(b => [b.dataset.key, b]));
  const shown = buttons.filter(b => b.getBoundingClientRect().width > 0);
  for (const b of shown) b.classList.add("kept");
  return () => {
    keptQuotaRefresh = null;
    if (focused?.isConnected) focused.focus(NO_SCROLL);
    // a frame for the new hover state, so the reading doesn't slide
    requestAnimationFrame(() => { for (const b of shown) b.classList.remove("kept"); });
  };
}
// a tray line, its refresh kept (#3569)
// why: the reason the words give in brief. It is a title of the line's own,
// since the page's hover over cut-short text writes the words themselves
// as a title on any ellipsis element without one, over the card's (FangChangBDG on X).
function pqLine(say, q, c = "", why = "") {
  const l = el("span", "pq-sub pq-line" + c);
  const s = say.nodeType ? say : el("span", "pq-say", say);
  if (why) l.title = s.title = why;
  l.append(s, quotaRefresh(q));
  return l;
}
// then: what else its turn waits for
function quotaRefresh(q, then) {
  const key = usageAcctKey(q);
  // only one its redraw took out: the panel and Usage page each draw it
  const kept = [quotaRefreshing.get(key)?.button, keptQuotaRefresh?.get(key)].find((k) => k && !k.isConnected);
  const b = kept || el("button", "quota-refresh");
  if (quotaRefreshing.has(key) && b !== quotaRefreshing.get(key).button) b.classList.add("busy", "spun");
  b.classList.toggle("reading", quotasKept);
  b.dataset.key = key;
  b.type = "button";
  b.title = t("Read this card again");
  b.setAttribute("aria-label", t("Refresh this card"));
  if (!kept) b.innerHTML = '<svg viewBox="0 0 16 16" width="11" height="11" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2.5v3h-3"/></svg>';
  b.onclick = async (e) => {
    e.stopPropagation();
    if (quotaRefreshing.has(key)) return;
    for (const k of quotaCycleHolds.keys()) if (k.startsWith(key + "\0")) quotaCycleHolds.delete(k);
    b.classList.add("busy");
    const animation = !calm() && b.querySelector("path").animate([
      { transform: "rotate(0deg)" }, { transform: "rotate(360deg)" },
    ], { duration: 800, iterations: Infinity });
    const refreshing = { button: b, animation };
    quotaRefreshing.set(key, refreshing);
    const began = quotaRefreshVersion;
    try {
      const qs = await api("usage/quotas/refresh?provider=" + encodeURIComponent(q.provider) + (q.user ? "&user=" + encodeURIComponent(q.user) : ""), {});
      let fresh = Array.isArray(qs) && qs.find(x => usageAcctKey(x) === key);
      if (fresh) {
        quotaRefreshVersions.set(key, ++quotaRefreshVersion);
        // only this card was read; others may be newer
        const kept = quotas || [];
        quotas = kept.some(x => usageAcctKey(x) === key) ? kept.map(x => usageAcctKey(x) === key ? fresh : x) : [...kept, fresh];
        quotasAt = Date.now();
      } else if (Array.isArray(qs)) {
        // The account was first named by this read. Replace its provider's
        // cards, preserving other providers and newer completed refreshes.
        const belongs = x => x.provider === q.provider || q.from && x.provider.startsWith(q.provider + "/");
        const before = quotas || [], replacement = qs.filter(belongs), next = [];
        let placed = false;
        for (const x of before) {
          if (!belongs(x)) next.push(x);
          else if (!placed) { next.push(...replacement); placed = true; }
        }
        if (!placed) next.push(...replacement);
        quotas = keepRefreshedQuotas(next, began); quotasAt = Date.now();
        fresh = !q.user && replacement.find(x => x.error && quotas.includes(x));
        // Protect the new identities and the old keys they replaced, so a
        // pending GET can neither erase the new cards nor restore the old.
        const version = ++quotaRefreshVersion;
        for (const x of [q, ...before, ...quotas]) if (belongs(x)) quotaRefreshVersions.set(usageAcctKey(x), version);
      }
      if (then) await then();
      if (fresh?.error) status(quotaError(fresh.error, fresh), "err");
    } catch (err) {
      statusErr(err);
    } finally {
      // the reading now; the icon ends its turn (at least one)
      renderQuotas();
      const done = () => {
        if (quotaRefreshing.get(key) !== refreshing) return;
        quotaRefreshing.delete(key);
        b.classList.remove("busy");
        for (const o of document.querySelectorAll(".quota-refresh.spun")) if (o.dataset.key === key) o.classList.remove("busy", "spun");
        if (animation) animation.cancel();
      };
      if (animation && !calm()) {
        const duration = animation.effect.getTiming().duration;
        animation.effect.updateTiming({ iterations: Math.max(1, Math.ceil((animation.currentTime || 0) / duration)) });
        animation.finished.then(done, done);
      } else done();
    }
  };
  return b;
}

// familyQuota: an account's windows one a model family where they name
// one, and "Every model", for above them, turning to each window and back
// in place: the card grows or shrinks below it, the page doesn't move.
const everyModel = new Set(); // provider|user shown window by window
function familyQuota(sub) {
  const fam = sub.error ? sub.windows : familyWindows(sub.windows);
  const models = pooledModels(sub.windows);
  // pools whose models weren't named (agy-cli before agy listed its
  // models): the pools alone, not an "Every model (0)" that shows nothing
  if (fam === sub.windows || !models.length) return [quotaWindows({ ...sub, windows: fam }), null];
  const key = sub.provider + "|" + (sub.user || ""), pooled = models !== sub.windows;
  const shown = () => quotaWindows({ ...sub, windows: everyModel.has(key) ? models : fam });
  let box = shown();
  const b = el("button", "text quota-every");
  const label = () => {
    const all = everyModel.has(key);
    b.textContent = all ? t(pooled ? "By group" : "By family") : t("Every model ({n})", { n: models.length });
    b.title = all ? t(pooled ? "Each group of models' 5-hour and weekly allowance, shared by its models" : "One figure a model family, its most used model's") : t("Each model's allowance, level by level");
    b.setAttribute("aria-expanded", String(all));
  };
  label();
  b.onclick = () => {
    everyModel[everyModel.has(key) ? "delete" : "add"](key);
    const next = shown();
    if (box.classList.contains("brief")) next.classList.add("brief");
    box.replaceWith(box = next);
    label();
  };
  return [box, b];
}

// isKeyCard: the card of a remote magpie's gateway keys (#1547,
// remote_key_limits.go), "<remote>/~keys", one account per key; quotaName
// says so by its name, which is the remote's.
const isKeyCard = (q) => /\/~keys$/.test(q.provider || "");
function quotaName(q) {
  return isKeyCard(q) ? t("Gateway keys · {name}", { name: q.name }) : q.name;
}
// keyLimitLine: what a gateway key's windows don't say: the length of a
// cycle of days or hours, the calls made in it, that it is used up, and calls with
// no known price that leave its spend low.
function keyLimitLine(sub) {
  const g = sub.gatewayKey;
  if (!g?.limited || sub.error) return null;
  const parts = [];
  if (g.period === "days" && g.days) parts.push(t(g.days === 1 ? "1-day cycle" : "{n}-day cycle", { n: g.days }));
  if (g.period === "hours" && g.hours) parts.push(t(g.hours === 1 ? "1-hour cycle" : "{n}-hour cycle", { n: g.hours }));
  if (g.calls) parts.push(t(g.calls === 1 ? "1 call" : "{n} calls", { n: g.calls }));
  if (g.spent) parts.push(t("Used up: that computer refuses this key until it resets"));
  if (g.unpriced && g.costLeft != null) parts.push(t(g.unpriced === 1 ? "{n} call had no known price and is not counted" : "{n} calls had no known price and are not counted", { n: g.unpriced }));
  if (!parts.length) return null;
  return el("div", "quota-keyline" + (g.spent ? " spent" : ""), parts.join(" · "));
}

// quotaWindows: one account's allowance as meters, or why there are none.
function quotaWindows(sub) {
  const failed = () => {
    const e = el("div", "subscription-error", quotaError(sub.error, sub));
    e.title = sub.error;
    if (sub.seeAt) {
      const go = el("button", "quota-fix", t("Open the console ↗"));
      go.type = "button";
      go.onclick = (ev) => { ev.stopPropagation(); api("open", { url: sub.seeAt }).catch(() => {}); };
      e.append(" ", go);
    }
    // read again from here too: a failed reading is the one most wanted
    e.append(quotaRefresh(sub));
    return e;
  };
  if (sub.balance && !sub.windows?.length) {
    const b = balanceRow(sub, "What is left on the account: the vendor tells only this, so Used / Left leaves it as it is", "refresh");
    if (!sub.error) return b;
    // the balance read, and why the rest wasn't: a ClinePass card whose
    // limits failed to read (#79) says so under its balance
    const box = el("div", "quota-balance-error");
    box.append(b, failed());
    return box;
  }
  if (sub.error) return failed();
  const windows = el("div", "quota-windows");
  for (const w of sub.windows) {
    const quota = el("div", "quota");
    const labels = el("div", "quota-labels");
    // the count and its share in parts, so a count too long for its
    // window's width goes to a second line at the · rather than cut short
    const n = el("button", "quota-n");
    const text = w.historyMissing ? t("No readings in this cycle") : quotaText(w);
    const [count, share] = text.split(" · ");
    n.append(el("span", "", share ? count + " ·" : count));
    if (share) n.append(" ", el("span", "", share));
    n.title = w.historyMissing ? text : text + "\n" + t(quotaLeft ? "Show how much of each window is used" : "Show how much of each window is left");
    n.disabled = !!w.historyMissing;
    n.onclick = () => setQuotaLeft(!quotaLeft);
    labels.append(el("span", "quota-name", t(w.name)), n);
    const track = el("div", "quota-track");
    const fill = el("i");
    fill.style.width = w.historyMissing ? "0%" : `${quotaFill(w)}%`;
    if (w.historyMissing) track.style.visibility = "hidden";
    track.append(fill);
    quota.append(labels);
    if (!w.unlimited && !quotaNoShare(w)) quota.append(track);
    // when it starts again, on the clock and how long until then
    let r = null;
    if (w.resetsAt) {
      const at = new Date(w.resetsAt);
      r = el("div", "quota-reset");
      r.append(el("span", "", sub.history ? t("Cycle ended {when}", { when: quotaCycleDate(+at) }) : resetText(at) + (at > Date.now() ? " ·" : "")));
      if (!sub.history && at > Date.now()) r.append(" ", el("span", "", untilText(at)));
      quota.append(r);
      quota.title = sub.history ? t("Last reading {when}", { when: quotaCycleDate(w.recordedAt) }) : resetText(at, at.toLocaleString(intlLang()));
    }
    // how far it is from an even pace through the window, as a number
    // (fflake33 on Discord), on the reset's line
    const pace = !sub.history && r ? paceLine(w) : null;
    if (pace) {
      r.lastChild.textContent += " ·";
      r.append(" ", pace);
    }
    // credits that run out before then, or with no reset at all
    const out = runsOutText(w);
    if (out) {
      if (!r) quota.append(r = el("div", "quota-reset"));
      else r.append(" · ");
      r.append(el("span", "", out + " ·"), " ", el("span", "", untilText(new Date(w.runsOutAt))));
      quota.title = tipLines(quota.title, runsOutText(w, (at) => at.toLocaleString(intlLang())));
    }
    // what the whole window holds, by what magpie routed in it (Chiao), on
    // the reset's line, so the window keeps its three rows
    if (w.holds) {
      if (!r) quota.append(r = el("div", "quota-reset"));
      const line = holdsLine(w.holds);
      // a past cycle's whole is reckoned at its own last reading (#2009)
      // the last window's, kept until this one has data to tell its own
      if (sub.history || w.holds.prevAt) line.title = t("Estimated from the window that began {start}, read {at}", { start: quotaCycleDate(w.holds.since), at: quotaCycleDate(w.recordedAt || w.holds.prevAt) }) + "\n" + line.title;
      r.append(line);
    } else if (w.holdsWhy && holdsWhy[w.holdsWhy]) {
      // and where it can't be told, so, and why in its tooltip (#2045)
      if (!r) quota.append(r = el("div", "quota-reset"));
      r.append(holdsUnknownLine(w.holdsWhy));
    } else if (sub.history && w.holdsPending) {
      if (!r) quota.append(r = el("div", "quota-reset"));
      r.append(el("span", "quota-holds-why", t("Loading…")));
    }
    // a model family's figure: its models, level by level, in its tooltip
    if (w.tiers) quota.title = t("{family}: the most used of its models", { family: w.name }) + "\n" + tiersText(w);
    // a pool's: when it starts again, and the models it counts
    if (w.members) quota.title = tipLines(quota.title, poolTip(w));
    windows.append(quota);
  }
  quotaFit.observe(windows);
  return windows;
}

// computerOpts are the Computer filter's choices: this computer, the others
// together, and each other one, as sync shares their usage (#542); none
// while no other computer's is here.
function computerOpts(cs) {
  if (!cs?.length) return [];
  const others = cs.filter((c) => c.id !== "this");
  return [{ v: "this", name: t("This computer"), note: "" },
    ...(others.length > 1 ? [{ v: "others", name: t("Other computers"), note: "" }] : []),
    ...others.map((c) => ({ v: c.id, name: c.name || c.id, note: "" }))];
}
// one formatter a language: toLocaleString makes one a call (~1 s of 40)
let ledFmt, ledFmtLang;
const ledNum = (n) => { const l = intlLang(); return typeof (n ||= 0) != "number" ? n.toLocaleString(l)
  : (l == ledFmtLang ? ledFmt : (ledFmtLang = l, ledFmt = new Intl.NumberFormat(l))).format(n); };
// x's requests' plan credits, as replies said (#2512)
function ledCredits(x) {
  if (!x?.credited) return null;
  const n = x.credits || 0;
  const s = el("span", "rk-credits", t("{n} credits", { n: n > 0 && n < 0.01 ? "<0.01" : (+n.toFixed(2)).toLocaleString(intlLang()) }));
  s.title = t("What {n} of these requests cost in their plan's credits, as the replies said", { n: ledNum(x.credited) });
  return s;
}
// an average first token is a fraction of a millisecond: whole ones under a
// second, rounded first so 999.6 reads 1.0 s rather than 1000 ms
const ledTook = (ms = 0) => (ms = Math.round(ms) || 0) < 1000 ? t("{n} ms", { n: ms }) : t("{n} s", { n: (ms / 1000).toFixed(ms < 10e3 ? 1 : 0) });

// a cost as an axis says it: the currency Settings picks, no more digits than it takes
function ledMoney(v) {
  let sign = "$";
  if (costInYuan()) { v *= fx.rate; sign = "¥"; }
  return sign + (v >= 10 ? v.toFixed(0) : v >= 1 ? v.toFixed(1) : v.toFixed(2));
}

const LED_METRICS = [["tokens", "Tokens"], ["cost", "Cost"], ["calls", "Requests"]];
const LED_SHOWN = 7; // told apart in a chart; the rest are "Other"
const allTokens = (x) => x.input + x.output + x.cache_read + x.cache_write;
// a total's hit rate without cache_unknown; null for none (#3464)
const cachePrompt = (x) => (x.input || 0) + (x.cache_read || 0) + (x.cache_write || 0) - (x.cache_unknown || 0);
const cacheHitOf = (x) => cachePrompt(x) > 0 ? (x.cache_read || 0) / cachePrompt(x) : null;
// a hit rate, every one to two decimals alike (shangyuan0818 on X: "98%"
// beside "99.6%"), never 100.00% or 0.00% of a prompt not all or none
// cached (ZhangXiaof48473 on X)
const hitPct = (h, s = (100 * h).toFixed(2)) => (h < 1 && +s >= 100 ? "99.99" : h > 0 && +s <= 0 ? "0.01" : s) + "%";
// the exact rate, for a hit rate's tooltip: the tokens read from the cache
// over the prompt, and the share unrounded to two places
const hitTip = (r, p) => p > 0 ? t("{a} of {b} prompt tokens read from the cache: {p}", { a: ledNum(r), b: ledNum(p), p: +(100 * r / p).toFixed(6) + "%" }) : "";
// a total's, as cacheHitOf counts it
const cacheHitTip = (x) => hitTip(x.cache_read || 0, cachePrompt(x));
// what a hit rate leaves out, when it leaves anything out
const cacheLeftOut = (x) => x.cache_unknown_calls
  ? t(x.cache_unknown_calls === 1 ? "{n} request left out: its vendor doesn't count the cache" : "{n} requests left out: their vendor doesn't count the cache", { n: ledNum(x.cache_unknown_calls) })
  : "";
// the median of a histogram of 2% bins (usage.speedHist, as JSON: bin to
// count; bin 400 holds 1), the two middle values' mean for an even count,
// as usage's median is; 0 for none
function ledHistMedian(h) {
  const bins = Object.keys(h || {}).sort((a, b) => a - b), n = bins.reduce((a, b) => a + h[b], 0);
  let seen = 0, sum = 0;
  for (const b of bins) {
    for (const i of [(n - 1) >> 1, n >> 1]) if (i >= seen && i < seen + h[b]) sum += 1.02 ** (b - 399.5);
    seen += h[b];
  }
  return sum / 2;
}
// a sum's histograms of its replies' own speeds and floors (usage.Rates)
// with another's counted in, for a row that adds rows up
function ledRatesPlus(a = {}, b) {
  const out = { s: { ...a.s }, f: { ...a.f } };
  for (const k in out) for (const bin in b[k]) out[k][bin] = (out[k][bin] || 0) + b[k][bin];
  return out;
}
// timed replies' tokens a second after their first (usage.Totals.Speed):
// the median of their own speeds, so a few replies held for minutes before
// their first token don't pull a sum of hundreds that streamed down
// (FallMonkey on X). One reply's is its own, not its bin's middle; a
// chart's part has its median as tps; a sum with no rates (a magpie before
// them) its tokens over its time.
const ledSpeed = (x) => x?.rates && x.decode_n !== 1 ? ledHistMedian(x.rates.s) : x?.tps > 0 ? x.tps : x?.decode_ms > 0 ? (1000 * x.decode_out) / x.decode_ms : 0;
// the least untimed replies wrote at (usage.Totals.Floor): the median of
// their own floors, as ledSpeed is
const ledFloor = (x) => x?.rates && x.floor_n !== 1 ? ledHistMedian(x.rates.f) : x?.floor_ms > 0 ? (1000 * x.floor_out) / x.floor_ms : 0;
// a group's speed by one rule (Fallmonkey): timed replies "125 tok/s · 1
// timed reply", session-file floors "≥100 tok/s · 30 replies", both with
// the larger count first; v orders and bars, main/other the two parts
function ledGroupSpeed(x) {
  const v = ledSpeed(x), f = ledFloor(x), kv = x?.decode_n || 0, kf = x?.floor_n || 0;
  if (!v && !f) return null;
  const tok = (s) => t("{n} tok/s", { n: ledNum(Math.round(s)) });
  const count = (k, timed) => !k ? "" : t(timed ? (k === 1 ? "{k} timed reply" : "{k} timed replies") : (k === 1 ? "{k} reply" : "{k} replies"), { k: ledNum(k) });
  const vTitle = !v || !kv ? "" : f ? t(kv === 1 ? "Measured on {k} reply, from its first token to its end" : "The median of {k} replies, each measured from its first token to its end", { k: ledNum(kv) })
    : t(kv === 1 ? "Measured on {k} reply, from its first token to its end; the others tell no speed" : "The median of {k} replies, each measured from its first token to its end; the others tell no speed", { k: ledNum(kv) });
  const fTitle = !f || !kf ? "" : t(kf === 1 ? "At least: {k} reply read from a session file, which doesn't say when its answer began, so time before that is counted too" : "At least: the median of {k} replies read from session files, which don't say when their answers began, so time before that is counted too", { k: ledNum(kf) });
  // speed and count kept apart for a narrow card (#1623)
  const measured = v ? { s: v, head: tok(v), count: count(kv, true), title: vTitle } : null;
  const floor = f ? { s: f, head: "≥" + tok(f), count: count(kf, false), title: fTitle } : null;
  // the larger sample first; a tie keeps the measured one first
  const [a, b] = measured && floor && kf > kv ? [floor, measured] : [measured || floor, measured && floor];
  const say = (p) => p.count ? p.head + " · " + p.count : p.head;
  const main = say(a), other = b ? say(b) : "";
  return { v: a.s, text: other ? t("{a}; {b}", { a: main, b: other }) : main, main, mainParts: a.count ? [a.head, " " + a.count] : [a.head], other, title: tipLines(a.title, b?.title) };
}
// their mean wait for the first token, 0 for none
const ledTTFT = (x) => x?.timed > 0 ? x.ttft_ms / x.timed : 0;
// the bytes a point, a share or a part sent up and read back
const ledBytes = (x) => (+x?.up_bytes || 0) + (+x?.down_bytes || 0);
// a metric's value of a point or a share, as the chart counts it
const ledValue = (m, x) => m === "speed" ? ledSpeed(x) : m === "traffic" ? ledBytes(x) : m === "cost" ? +x.cost || 0 : m === "calls" ? +x.calls || 0 : allTokens(x);
// of a share in the ranking: a speed is what its row says first, the one of
// more replies (ledGroupSpeed)
const ledRankValue = (m, x) => m === "speed" ? ledGroupSpeed(x)?.v || 0 : ledValue(m, x);
// of a point's part, which has its calls, tokens, cost and speed
const ledPart = (m, x) => m === "speed" ? ledSpeed(x) : m === "traffic" ? ledBytes(x) : m === "cost" ? +x.cost || 0 : m === "calls" ? +x.calls || 0 : +x.tokens || 0;
// a metric as its axis and its values say it: bytes as "2.5 MB", an
// axis's round "4 MB" without its ".0"
const ledFormat = (m, v) => m === "cost" ? ledMoney(v) : m === "traffic" ? fmtBytes(Math.round(v)).replace(/\.0 /, " ") : (m === "speed" ? ledNum : fmtN)(Math.round(v));
const ledFormatLong = (m, v) => m === "speed" ? (v > 0 ? t("{n} tok/s", { n: ledNum(Math.round(v)) }) : "—") : m === "cost" ? (fmtCost({ cost: v, unpriced: 0 }) || "—") : m === "traffic" ? fmtBytes(Math.round(v)) : ledNum(Math.round(v));

// an axis's top with four steps under it: round numbers, the top at least the largest value
function ledAxis(max) {
  if (!(max > 0)) return 4;
  const e = 10 ** Math.floor(Math.log10(max / 4));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * e * 4 >= max) return m * e * 4;
  return 10 * e * 4;
}

// what a chart tells apart, most first, and the colour of each: those of the
// ranking's top, the rest as "Other"; a speed chart's, the most timed
// (zzzkl3994 on Discord)
function ledCategories(l, split, metric, chart) {
  const v = chart && metric === "speed" ? (x) => ledSpeed(x) > 0 ? x.decode_n || x.timed || 1 : 0 : (x) => ledRankValue(metric, x);
  const list = (l.by?.[split] || []).slice().sort((a, b) => v(b) - v(a) || allTokens(b) - allTokens(a));
  const top = list.slice(0, LED_SHOWN).map((x, i) => ({ ...x, color: `var(--c${i + 1})` }));
  return { top, rest: list.slice(LED_SHOWN), list };
}
// a speed point's timed ones past the colours, faint
const ledOthers = (by, top, list) => Object.keys(by).filter((k) => ledSpeed(by[k]) > 0 && !top.some((c) => c.id === k))
  .map((id) => ({ id, name: list.find((x) => x.id === id)?.name, color: "var(--faint)" }));

// when a point is: the hour, the day or the week it stands for
function ledWhen(p, bucket) {
  const d = new Date(p.time), lang = intlLang();
  if (bucket === "hour") return d.toLocaleString(lang, { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", ...hourClock() });
  const day = d.toLocaleDateString(lang, { year: "numeric", month: "2-digit", day: "2-digit" });
  return bucket === "week" ? t("week of {label}", { label: day }) : day;
}
function ledTick(p, bucket) {
  const d = new Date(p.time);
  if (bucket === "hour") return d.toLocaleTimeString(intlLang(), { hour: "2-digit", minute: "2-digit", ...hourClock() });
  return d.toLocaleDateString(intlLang(), { month: "numeric", day: "numeric" });
}

const SVGNS = "http://www.w3.org/2000/svg";
function sv(tag, attrs, style) {
  const e = document.createElementNS(SVGNS, tag);
  for (const k in attrs) e.setAttribute(k, attrs[k]);
  if (style) Object.assign(e.style, style);
  return e;
}

// the columns: one per point of the answer's series, its part of each thing
// told apart stacked in the colours of the ranking. box is where it goes, its
// size the plot's; compact is for the tray panel, which has little room.
function drawLedColumns(box, l, split, metric, compact, chooseDay, focusDay) {
  focusDay ??= box.contains(document.activeElement) ? document.activeElement.dataset.day : "";
  if (chooseDay) box.chooseDay = chooseDay;
  box.replaceChildren();
  const plot = el("div", "plot");
  box.append(plot);
  const W = plot.clientWidth, H = plot.clientHeight, pts = l.series || [], n = pts.length;
  if (W < 100 || !n) return;
  const { top, list } = ledCategories(l.chartBy ? { by: l.chartBy } : l, split, metric, true);
  const totals = pts.map((p) => ledValue(metric, p));
  // speeds don't add up: a point's column is how fast all its replies
  // wrote, and each one told apart is a mark at its own speed on it (#860)
  const speed = metric === "speed";
  const max = Math.max(0, ...totals, ...(speed ? pts.flatMap((p) => Object.values(p.by?.[split] || {}).map(ledSpeed)) : []));
  if (!(max > 0)) {
    plot.append(el("div", "none", t(metric === "cost" ? "No known price for these requests" : speed ? "No streamed replies timed in this period" : metric === "traffic" ? "No traffic counted in this period" : "Nothing in this period")));
    return;
  }
  const topV = ledAxis(max);
  const selectable = l.bucket === "day" && !!box.chooseDay;
  const g = sv("svg", { viewBox: `0 0 ${W} ${H}`, role: selectable ? "group" : "img", "aria-label": t("Usage trend") });
  // the side's labels, measured: the plot starts where the widest ends
  plot.append(g);
  const labs = [0, 1, 2, 3, 4].map((i) => {
    const lab = sv("text", { "text-anchor": "end", class: "axis" });
    lab.textContent = ledFormat(metric, topV * (1 - i / 4));
    g.append(lab);
    return lab;
  });
  const widest = Math.max(0, ...labs.map((lab) => { try { return lab.getComputedTextLength(); } catch { return 0; } }));
  const M = { l: widest > 0 ? Math.ceil(widest) + 6 : compact ? 34 : 44, r: 6, t: 8, b: 22 };
  const pw = W - M.l - M.r, ph = H - M.t - M.b, slot = pw / n, bw = Math.max(2, Math.min(compact ? 14 : 30, slot * 0.68));
  const Y = (v) => M.t + ph - (ph * v) / topV;
  labs.forEach((lab, i) => {
    const y = M.t + (ph * i) / 4;
    lab.setAttribute("x", M.l - 6);
    lab.setAttribute("y", y + 3.5);
    g.insertBefore(sv("line", { x1: M.l, x2: W - M.r, y1: y, y2: y, class: "grid" }), lab);
  });
  const room = Math.max(2, Math.floor(pw / (compact ? 46 : 62))), every = Math.ceil(n / room);
  pts.forEach((p, i) => {
    if (i % every) return;
    const x = sv("text", { x: M.l + slot * (i + 0.5), y: H - 6, "text-anchor": "middle", class: "axis" });
    x.textContent = ledTick(p, l.bucket);
    g.append(x);
  });
  const hot = sv("rect", { class: "hot", y: M.t, height: ph, rx: 3, width: slot }, { display: "none" });
  g.append(hot);
  const selected = pts.findIndex((p) => p.time.slice(0, 10) === l.day);
  if (selectable && selected >= 0) g.append(sv("rect", { class: "hot", x: M.l + slot * selected, y: M.t, height: ph, rx: 3, width: slot }));
  // each column: what the top of the ranking had of it, from the bottom up,
  // and what is left of its total as "Other"
  const segs = [];
  pts.forEach((p, i) => {
    const x = M.l + slot * (i + 0.5) - bw / 2;
    let y0 = 0;
    const draw = (key, color, v) => {
      if (!(v > 0)) return;
      segs.push(g.appendChild(sv("rect", { x, width: bw, y: Y(y0 + v), height: Math.max(0.5, Y(y0) - Y(y0 + v)), rx: 1, class: "col", "data-k": key, "data-day": p.time.slice(0, 10), "data-color": color }, { fill: color })));
      y0 += v;
    };
    const by = p.by?.[split] || {};
    if (speed) {
      // the point's own speed, a track the models' marks sit on
      if (totals[i] > 0) { draw("\0all", "var(--pill)", totals[i]); segs.at(-1).classList.add("all"); }
      for (const c of [...top, ...ledOthers(by, top, list)]) {
        const v = ledSpeed(by[c.id]);
        if (!(v > 0)) continue;
        // a mark above the column gets a leader line to it (#860); colour
        // through style, where var() works
        if (v > totals[i]) {
          const top = Y(totals[i]);
          segs.push(g.appendChild(sv("line", {
            x1: x + bw / 2, x2: x + bw / 2, y1: top, y2: Math.min(Y(v) + 1.5, top),
            class: "col stem", "data-k": c.id, "data-day": p.time.slice(0, 10), "data-color": c.color,
          }, { stroke: c.color, strokeWidth: 1, strokeOpacity: ".45" })));
        }
        segs.push(g.appendChild(sv("rect", { x, width: bw, y: Y(v) - 1.5, height: 3, rx: 1.5, class: "col mark", "data-k": c.id, "data-day": p.time.slice(0, 10), "data-color": c.color }, { fill: c.color })));
      }
      return;
    }
    let stacked = 0;
    for (const c of top) { const v = ledPart(metric, by[c.id] || {}); stacked += v; draw(c.id, c.color, v); }
    draw("\0other", "var(--faint)", Math.max(0, totals[i] - stacked));
  });
  // the Usage page's lines take the columns' place (ledLines)
  box.drawn?.(g, Y, M.l + slot / 2, slot, segs);
  if (selectable) pts.forEach((p, i) => {
    const day = p.time.slice(0, 10);
    const hit = sv("rect", { class: "led-day", x: M.l + slot * i, y: M.t, width: slot, height: ph, fill: "transparent", role: "button", tabindex: 0, "aria-label": ledWhen(p, l.bucket), "aria-pressed": day === l.day, "data-day": day });
    const pick = () => box.chooseDay(day);
    hit.onclick = pick;
    hit.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); pick(); } };
    g.append(hit);
  });

  const tip = el("div", "tip");
  tip.hidden = true;
  plot.append(g, tip);
  const name = (c) => t(c.name || c.id || "—");
  // counts short, as the axis says them (skyhuang1994)
  const val = (v) => speed || metric === "cost" || metric === "traffic" ? ledFormatLong(metric, v) : ledFormat(metric, v);
  const at = (e) => {
    const r = g.getBoundingClientRect();
    const i = Math.max(0, Math.min(n - 1, Math.floor(((e.clientX - r.left) / r.width * W - M.l) / slot)));
    const p = pts[i];
    hot.setAttribute("x", M.l + slot * i);
    hot.style.display = "";
    tip.replaceChildren(el("b", "", ledWhen(p, l.bucket)));
    // speeds are read across: a model's name in full, its speed and its
    // first token each in a column of their own (#2343)
    tip.classList.toggle("speed", speed);
    const by = p.by?.[split] || {};
    const rows = [...top, ...(speed ? ledOthers(by, top, list) : [])].map((c) => [name(c), c.color, ledPart(metric, by[c.id] || {}), by[c.id]]);
    if (!speed) rows.push([t("Other"), "var(--faint)", Math.max(0, totals[i] - rows.reduce((a, x) => a + x[2], 0))]);
    for (const [nm, color, v, part] of rows.filter((x) => x[2] > 0).sort((a, b) => b[2] - a[2])) {
      const row = el("div");
      const sw = el("i");
      sw.style.background = color;
      row.append(sw, el("span", "", nm), el("em", "", val(v)));
      if (speed) row.append(el("em", "ttft", ledTTFT(part) ? t("TTFT {ms}", { ms: ledTook(ledTTFT(part)) }) : ""));
      tip.append(row);
    }
    const sum = el("div", "sum");
    const calls = metric !== "calls" && p.calls ? t(p.calls === 1 ? "{n} request" : "{n} requests", { n: fmtN(p.calls) }) : "";
    if (speed) {
      sum.append(el("span", "", t("All") + (calls ? " · " + calls : "")), el("em", "", val(totals[i])),
        el("em", "ttft", ledTTFT(p) ? t("TTFT {ms}", { ms: ledTook(ledTTFT(p)) }) : ""));
    } else {
      sum.append(el("span", "", t("Total")), el("em", "", val(totals[i]) + (calls ? " · " + calls : "")));
    }
    tip.append(sum);
    // traffic: of it, what went up and what came back
    if (metric === "traffic" && totals[i] > 0) {
      const io = el("div", "io");
      io.append(el("span", ""), el("em", "", "↑ " + fmtBytes(p.up_bytes || 0) + " · ↓ " + fmtBytes(p.down_bytes || 0)));
      tip.append(io);
    }
    tip.hidden = false;
    const x = M.l + slot * (i + 0.5), w = tip.offsetWidth;
    tip.style.left = Math.max(0, x + 14 + w > W ? x - w - 14 : x + 14) + "px";
  };
  g.onpointermove = at;
  g.onpointerdown = at;
  g.onpointerleave = () => { hot.style.display = "none"; tip.hidden = true; };
  // the ranking asks for one thing to stand out
  box.emphasize = (key) => {
    for (const r of segs) {
      const dimDay = l.day && r.dataset.day !== l.day;
      const color = dimDay ? "var(--faint)" : r.dataset.color;
      r.style.opacity = dimDay || key != null && r.dataset.k !== key ? ".22" : "";
      // a leader line or a line chart's series is stroked, not filled
      r.style[r.tagName == "rect" ? "fill" : "stroke"] = color;
    }
  };
  box.emphasize(null);
  if (focusDay) box.querySelector(`.led-day[data-day="${CSS.escape(focusDay)}"]`)?.focus(NO_SCROLL);
}

// the ranking: who the requests were of, by the metric, the most first —
// each with its share, its other figures, and a click that lists only its
// requests (a provider or an agent), or those of its model. picked is the
// one the filter has picked, if any; the ones past the chart's colours are
// left out of it and said in a line.
function drawLedRank(box, l, split, metric, picked, choose, compact) {
  // a redraw (a pick, a refresh) leaves the ranking scrolled where it was
  const kept = box.scrollTop;
  box.replaceChildren();
  const { top, rest, list } = ledCategories(l, split, metric);
  if (l.chartBy || metric === "speed") {
    const colors = ledCategories(l.chartBy ? { by: l.chartBy } : l, split, metric, true).top;
    for (const x of top) x.color = colors.find((c) => c.id === x.id)?.color || "var(--faint)";
  }
  if (!list.length) return;
  const sum = list.reduce((a, x) => a + ledValue(metric, x), 0) || 1;
  const leader = Math.max(1, ledRankValue(metric, top[0]));
  const one = (x, color, plain) => {
    const b = el("button", "rk" + (plain ? " plain" : "") + (picked && picked === x.id ? " on" : ""));
    b.type = "button";
    const v = ledRankValue(metric, x), gs = ledGroupSpeed(x);
    const l1 = el("div", "rk-a");
    const sw = el("i", "rk-sw");
    sw.style.background = color;
    l1.append(sw);
    if (x.icon && split !== "model") l1.append(icon(x.icon));
    const nm = el("span", "rk-nm", t(x.name || x.id || "—"));
    nm.title = t(x.name || x.id || "");
    const long = ledFormatLong(metric, v);
    const val = el("span", "rk-val", metric == "speed" ? gs?.text || "—" : metric == "cost" || metric == "traffic" ? long : ledFormat(metric, v));
    val.title = metric == "speed" ? gs?.title || "" : long;
    l1.append(nm, val);
    const bar = el("div", "rk-bar"), fill = el("i");
    fill.style.width = Math.max(1.5, (100 * v) / leader).toFixed(1) + "%";
    fill.style.background = color;
    bar.append(fill);
    const more = [];
    if (metric === "traffic") more.push("↑ " + fmtBytes(x.up_bytes || 0) + " · ↓ " + fmtBytes(x.down_bytes || 0));
    if (metric !== "calls") more.push(t(x.calls === 1 ? "{n} request" : "{n} requests", { n: fmtN(x.calls) }));
    if (metric !== "tokens") more.push(t("{n} tokens", { n: fmtN(allTokens(x)) }));
    if (metric !== "cost" && x.cost) more.push(fmtCost(x));
    if (x.credited) more.push(ledCredits(x));
    // how fast its replies came, beside what they cost (#860)
    if (metric !== "speed" && gs) more.push(Object.assign(el("span", "rk-speed", gs.text), { title: gs.title }));
    if (ledTTFT(x)) more.push(t("TTFT {ms}", { ms: ledTook(ledTTFT(x)) }));
    const hit = cacheHitOf(x);
    if (hit !== null && !compact) more.push(Object.assign(el("span", "rk-hit", t("hit rate {p}", { p: hitPct(hit) })), { title: cacheHitTip(x) }));
    // a speed is no one's share of all
    if (metric !== "speed") more.push(Math.round((100 * v) / sum) + "%");
    const l2 = el("div", "rk-b");
    more.forEach((m, i) => l2.append(...(i ? [" · ", m] : [m])));
    if (x.errors) l2.append(" · ", Object.assign(el("span", "rk-bad"), { textContent: t("{n} failed", { n: x.errors }) }));
    // of those, the replies magpie ended stuck in a loop (#1858)
    if (x.loops) l2.append(" · ", Object.assign(el("span", "rk-bad rk-loop"), { textContent: t("{n} looped", { n: ledNum(x.loops) }), title: t("Replies magpie ended because the model kept repeating itself") }));
    b.append(l1, bar, l2);
    if (!plain) b.onclick = () => choose(x);
    b.onpointerenter = () => box.chart?.emphasize?.(x.id);
    b.onpointerleave = () => box.chart?.emphasize?.(null);
    return b;
  };
  for (const x of top) box.append(one(x, x.color));
  if (rest.length) {
    const tot = rest.reduce((acc, x) => {
      for (const k of ["calls", "errors", "loops", "input", "output", "cache_read", "cache_write", "cache_unknown", "cache_unknown_calls", "cost", "credits", "credited", "timed", "ttft_ms", "decode_ms", "decode_out", "decode_n", "floor_out", "floor_ms", "floor_n", "up_bytes", "down_bytes"]) acc[k] = (acc[k] || 0) + (x[k] || 0);
      // "Other"'s speed is the median of all their replies, not of their medians
      if (x.rates) acc.rates = ledRatesPlus(acc.rates, x.rates);
      return acc;
    }, { id: "\0other", name: t("Other ({n})", { n: rest.length }) });
    box.append(one(tot, "var(--faint)", true));
  }
  box.scrollTop = kept;
  box.onscroll = () => ledRankEdges(box);
  ledRankEdges(box);
}

// a ranking that scrolls fades out at the edge with more beyond it, and its
// rail (the window's) shows how much there is and where it is scrolled to
function ledRankEdges(box) {
  const end = box.scrollHeight - box.clientHeight;
  box.classList.toggle("more-above", end > 1 && box.scrollTop > 1);
  box.classList.toggle("more-below", end > 1 && box.scrollTop < end - 1);
  const rail = box.rail;
  if (!rail) return;
  rail.hidden = !(end > 1) || !box.offsetParent;
  if (rail.hidden) return;
  const h = box.clientHeight, thumb = Math.max(24, (h * h) / box.scrollHeight);
  rail.style.top = box.offsetTop + "px";
  rail.style.height = h + "px";
  rail.firstChild.style.height = thumb + "px";
  rail.firstChild.style.transform = `translateY(${((h - thumb) * box.scrollTop) / end}px)`;
}

let quotaFocus = ""; // pending provider/account card requested by the menu bar
let quotaFocusUntil = 0; // expire before a late quota response can move the reader
let sessions = null; // { sessions, terminal, dirs }
function fmtBytes(n) {
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1000 && i < u.length - 1) { n /= 1000; i++; }
  return (i && n < 10 ? n.toFixed(1) : Math.round(n)) + " " + u[i];
}

function ago(when) {
  const sec = (new Date(when) - Date.now()) / 1000;
  const rtf = new Intl.RelativeTimeFormat(intlLang(), { numeric: "auto" });
  for (const [unit, n] of [["year", 31536000], ["month", 2592000], ["week", 604800], ["day", 86400], ["hour", 3600], ["minute", 60]]) {
    if (Math.abs(sec) >= n) return rtf.format(Math.round(sec / n), unit);
  }
  return t("just now");
}
function stamp(when) {
  return new Date(when).toLocaleString(intlLang(), { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}
const baseName = (p) => (p || "").replace(/[\\/]+$/, "").split(/[\\/]/).pop() || p;

// sessPick is a filter button that drops a menu of what there is to pick
function sessPick(btn, all, value, opts, head, choose) {
  btn.hidden = opts.length < 2 && !value;
  const cur = opts.find((o) => o.v === value);
  btn.classList.toggle("set", !!value);
  btn.replaceChildren(el("span", "", value ? (cur?.name || value) : t(all)), svg(CHEV, 11, 1.6));
  btn.title = value || "";
  btn.onclick = (e) => {
    e.stopPropagation();
    if (btn.classList.contains("open")) return closeProtoMenu();
    // the button says the pick at once, not when what it reads comes
    // back: over a long history that is seconds (#1990)
    openSessCombo(btn, all, opts, value, (v) => {
      btn.classList.toggle("set", !!v);
      btn.firstChild.textContent = v ? (opts.find((o) => o.v === v)?.name || v) : t(all);
      btn.title = v || "";
      choose(v);
    }, head);
  };
}


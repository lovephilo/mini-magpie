// Settings › Usage › Currency and Advanced's Menu bar currency.
// Loaded when Settings draws its usage prefs (renderTrayUsage).

magpieCore.currencyPrefs = function currencyPrefs(s, keep) {
  const currencies = CURRENCIES.map(([id, name]) => [id, t(name)]);
  $("#currencySegs").replaceChildren(segs(currencies, s.currency || "usd", (v) => savePrefs({ ...keep, currency: v })));
  // the menu bar's and its tooltip's totals in a currency of their own, or
  // as the totals are (onkashiko on X): seldom changed, so under Advanced,
  // open when it is set
  $("#trayCurrencySegs").replaceChildren(segs([["", t("Same as totals")], ...currencies], s.trayCurrency || "", (v) => savePrefs({ ...keep, trayCurrency: v })));
  if (s.trayCurrency) $("#usageMore").open = true;
  const rate = s.fx?.rate, sub = $("#currencySub");
  sub.textContent = t("What a cost — the Usage page's, the tray panel's, the TUI's and the CLI's — is shown as; a vendor's own balance, already in its own currency, is never converted");
  sub.title = rate ? t("1 USD = {rate} CNY{when}", { rate: rate.toFixed(2), when: s.fx.at ? " · " + (s.fx.stale ? t("last fetched {when}", { when: syncWhen(s.fx.at) }) : t("fetched {when}", { when: syncWhen(s.fx.at) })) : "" }) : "";
};

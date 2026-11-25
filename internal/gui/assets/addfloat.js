// addToolsFloat: the add sheet's search and Custom provider button
// scrolled out of sight show in the title bar's empty right, as Library's,
// Plugins' and Settings' tools do beside the sidebar (app.css
// .add-tools.afloat); scrolled back they are in their row again. The group
// itself is pinned, never a copy, so there is one search, its words and
// focus kept. A narrow window has no room in its bar: the sheet's head is
// held at the top of the page while the sheet is under it, as Settings'
// is (app.css). Each change fades in; a fade only, so reduced motion keeps it.
// app.js renderAdd imports this as the sheet first opens.
magpieCore.addToolsFloat = function (drawn) {
  const v = $("#view-providers"), g = v.querySelector("#addSheet:not([hidden]) .add-tools");
  if (!g) return;
  const head = g.parentElement, sheet = head.parentElement, top = v.getBoundingClientRect().top;
  const side = document.body.classList.contains("side-nav");
  const h = head.getBoundingClientRect();
  const up = side && !v.hidden && h.bottom <= top + 2;
  head.classList.toggle("stuck", !side && h.top - sheet.getBoundingClientRect().top > 6.5);
  if (up === g.classList.contains("afloat")) return;
  g.classList.toggle("afloat", up);
  magpieCore.sideTools?.();
  if (!drawn) g.animate([{ opacity: 0 }, { opacity: 1 }], { duration: up ? 180 : 140, easing: "cubic-bezier(.23, 1, .32, 1)" });
};
$("#view-providers").addEventListener("scroll", () => magpieCore.addToolsFloat(), { passive: true });
addEventListener("resize", () => magpieCore.addToolsFloat());

// Size the search for its placeholder when the layout or font changes.
// Update on the next frame to avoid a ResizeObserver loop in WebKit.
magpieCore.wholeHint = function (q) {
  let due = 0;
  const fit = new ResizeObserver(() => {
    if (!q.isConnected) return fit.disconnect();
    due ||= requestAnimationFrame(() => {
      due = 0;
      if (!q.isConnected) return fit.disconnect();
      const cs = getComputedStyle(q), label = document.createElement("span");
      label.textContent = q.placeholder;
      label.style.cssText = `position:absolute;visibility:hidden;white-space:pre;font:${cs.font};letter-spacing:${cs.letterSpacing}`;
      document.body.append(label);
      const textWidth = label.getBoundingClientRect().width;
      label.remove();
      const pad = parseFloat(cs.paddingLeft) + parseFloat(cs.paddingRight);
      const border = parseFloat(cs.borderLeftWidth) + parseFloat(cs.borderRightWidth);
      const width = Math.ceil(textWidth + pad + border) + 2;
      q.style.setProperty("--hint-w", width + "px");
    });
  });
  fit.observe(q);
};

// The window's words in each language, as the page has them: i18n.js's,
// each core page shard's (assets/pages/<name>.i18n.js), and each plugin's
// (assets/plugins/<id>/i18n.js, added by the kernel's magpie.strings).
// files says which file said which; a key two files say is in twice.
const fs = require("node:fs");
const path = require("node:path");

const assets = path.resolve(__dirname, "../assets");

function strings() {
  const src = fs.readFileSync(path.join(assets, "i18n.js"), "utf8");
  const I18N = new Function(src.slice(0, src.indexOf("\n};") + 3) + "; return I18N;")();
  const files = [{ file: "i18n.js", src, dict: structuredClone(I18N) }];
  const twice = [];
  const loadShard = (file) => {
    const src = fs.readFileSync(file, "utf8");
    let dict;
    new Function("magpie", src)({ strings: (d) => { dict = d; } });
    const rel = path.relative(assets, file).split(path.sep).join("/");
    files.push({ file: rel, src, dict });
    for (const [lang, words] of Object.entries(dict)) {
      const to = (I18N[lang] ||= {});
      for (const [k, v] of Object.entries(words)) {
        if (k in to) twice.push(`${lang} ${JSON.stringify(k)} in ${rel}`);
        else to[k] = v;
      }
    }
  };
  const pagesDir = path.join(assets, "pages");
  if (fs.existsSync(pagesDir)) {
    for (const name of fs.readdirSync(pagesDir).filter((f) => f.endsWith(".i18n.js")).sort()) {
      loadShard(path.join(pagesDir, name));
    }
  }
  const dir = path.join(assets, "plugins");
  for (const id of fs.readdirSync(dir).sort()) {
    const file = path.join(dir, id, "i18n.js");
    if (fs.existsSync(file)) loadShard(file);
  }
  return { I18N, files, twice };
}

module.exports = { strings };

#!/usr/bin/env node
// Writes the plain-text twin of the map, one page per language:
// text/<lang>.html, plus sitemap.xml. Search engines and readers without
// JavaScript get every layer, node and scenario as ordinary HTML. The publish
// job runs it; the output is not committed.
//
//   node docs-lx/arch-map/tools/text.js
"use strict";
const fs = require("fs"), path = require("path"), vm = require("vm");
const HERE = path.resolve(__dirname, "..");
const SITE = "https://leadaxe.github.io/sing-box-lx/";
const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

function load(lang) {
  const box = { window: {} };
  box.window = box;
  vm.createContext(box);
  const run = (f) => vm.runInContext(fs.readFileSync(path.join(HERE, f), "utf8"), box, { filename: f });
  run("data/meta.js");
  box.ARCHMAP.files.forEach((f) => run("data/" + lang + "/" + f));
  return box.ARCHMAP;
}

function page(lang, A) {
  const U = A.ui, map = lang === A.langs[0] ? "../" : "../?lang=" + lang;
  const out = [];
  const p = (list) => (list || []).forEach((t) => out.push("<p>" + esc(t) + "</p>"));
  out.push("<!DOCTYPE html>", '<html lang="' + lang + '">', "<head>", '<meta charset="utf-8">',
    '<meta name="viewport" content="width=device-width, initial-scale=1">',
    "<title>" + esc(U.textTitle) + "</title>",
    '<meta name="description" content="' + esc(U.docDesc) + '">',
    '<link rel="canonical" href="' + SITE + "text/" + lang + '.html">');
  A.langs.forEach((l) => out.push('<link rel="alternate" hreflang="' + l + '" href="' + SITE + "text/" + l + '.html">'));
  out.push("<style>body{max-width:760px;margin:0 auto;padding:24px 16px 60px;font:17px/1.6 system-ui,sans-serif;color:#14202a}" +
    "h1{font-size:34px;line-height:1.15}h2{margin-top:2.2em;border-top:1px solid #c2ccd2;padding-top:1em}h3{margin-top:1.6em}" +
    "a{color:#0b6c76}.b{font-weight:600}nav{font-size:15px}li{margin:.3em 0}@media(prefers-color-scheme:dark){body{background:#0e1418;color:#e2e9ed}a{color:#4cb6c0}}</style>",
    "</head>", "<body>");
  out.push("<nav>" + A.langs.map((l) => l === lang ? "<b>" + l.toUpperCase() + "</b>" : '<a href="' + l + '.html">' + l.toUpperCase() + "</a>").join(" · ") +
    ' · <a href="' + map + '">' + esc(U.textToMap) + "</a></nav>");
  out.push("<h1>" + esc(U.h1) + "</h1>", "<p>" + esc(U.lede) + "</p>", "<p>" + esc(U.textIntro) + "</p>");

  out.push("<h2>" + esc(U.textContents) + "</h2>", "<ul>");
  A.layers.forEach((l) => out.push('<li><a href="#l-' + l.id + '">' + esc(l.title) + "</a> — " + esc(l.lead) + "</li>"));
  A.scenarios.forEach((s) => out.push('<li><a href="#s-' + s.id + '">' + esc(U.textScenario.replace("{title}", s.title)) + "</a></li>"));
  out.push("</ul>");

  A.layers.forEach((l) => {
    out.push('<h2 id="l-' + l.id + '">' + esc(l.title) + "</h2>", "<p>" + esc(l.lead) + "</p>");
    l.nodes.forEach((n) => {
      out.push('<h3 id="n-' + n.id + '"><a href="' + map + "#n=" + n.id + '">' + esc(n.title) + "</a></h3>", '<p class="b">' + esc(n.brief) + "</p>");
      p(n.what);
      if (n.inside) {
        out.push("<ol>");
        n.inside.forEach((s) => out.push("<li><b>" + esc(s.t) + ".</b> " + esc(s.d) + "</li>"));
        out.push("</ol>");
      }
    });
  });
  A.scenarios.forEach((s) => {
    out.push('<h2 id="s-' + s.id + '"><a href="' + map + "#s=" + s.id + ':1">' + esc(U.textScenario.replace("{title}", s.title)) + "</a></h2>", "<p>" + esc(s.lead) + "</p>", "<ol>");
    s.steps.forEach((st) => {
      out.push("<li><b>" + esc(st.title) + ".</b> " + st.text.map(esc).join(" ") + "</li>");
    });
    out.push("</ol>");
  });
  out.push("</body>", "</html>", "");
  return out.join("\n");
}

const meta = load("en");
fs.mkdirSync(path.join(HERE, "text"), { recursive: true });
const urls = [];
meta.langs.forEach((lang, i) => {
  const html = page(lang, load(lang));
  fs.writeFileSync(path.join(HERE, "text", lang + ".html"), html);
  urls.push(SITE + (i ? "?lang=" + lang : ""), SITE + "text/" + lang + ".html");
  console.log("text/" + lang + ".html", html.length, "bytes");
});
fs.writeFileSync(path.join(HERE, "sitemap.xml"),
  '<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n' +
  urls.map((u) => "  <url><loc>" + esc(u) + "</loc><lastmod>" + meta.meta.date + "</lastmod></url>").join("\n") + "\n</urlset>\n");
console.log("sitemap.xml", urls.length, "urls");

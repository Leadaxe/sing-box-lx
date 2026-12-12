// Renderer for the architecture map. All content lives in data/*.js;
// this file holds no facts about the code it draws. No build step, no dependencies,
// works from file:// as well as from a web server.
(function () {
  "use strict";
  var A = window.ARCHMAP, U = A.ui;
  function t(key, vars) { // interface string with {name} placeholders
    return U[key].replace(/\{(\w+)\}/g, function (_, k) { return vars[k]; });
  }
  var $ = function (id) { return document.getElementById(id); };
  var nodes = {};      // id -> {node, layer, index}
  var state = { scen: -1, step: 0, sel: null, selLayer: null, timer: null };
  var STEP_MS = 4200;

  A.layers.forEach(function (layer, li) {
    layer.nodes.forEach(function (node) { nodes[node.id] = { node: node, layer: layer, index: li }; });
  });

  // ---------- helpers ----------
  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }
  function add(parent) {
    for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]);
    return parent;
  }
  function button(cls, text, fn) {
    var b = el("button", cls, text);
    b.type = "button";
    b.addEventListener("click", fn);
    return b;
  }
  function badge(lx) {
    if (!lx) return null;
    var b = el("span", "badge" + (lx === "part" ? " part" : ""), lx === "part" ? "+lx" : "lx");
    b.title = lx === "part" ? U.badgePartTitle : U.badgeLxTitle;
    return b;
  }
  // "core:route/route.go#matchRule" -> link to the pinned commit
  function srcLink(ref) {
    var m = /^(\w+):([^#]+)(?:#(.+))?$/.exec(ref);
    if (!m) return el("span", null, ref);
    var repo = A.meta.repos[m[1]], path = m[2], sym = m[3];
    var isFile = /\.[a-z0-9]+$/i.test(path);
    var line = A.refs[ref];
    var a = el("a");
    a.href = repo.url + (isFile ? "/blob/" : "/tree/") + repo.sha + "/" + (repo.base || "") + path + (line ? "#L" + line : "");
    a.target = "_blank";
    a.rel = "noopener";
    a.textContent = (repo.label || "") + path;
    if (sym) add(a, el("span", "sym", " · " + sym));
    return a;
  }
  function srcList(refs) {
    var ul = el("ul", "src");
    (refs || []).forEach(function (r) { add(ul, add(el("li"), srcLink(r))); });
    return ul;
  }
  function paras(parent, list) {
    (list || []).forEach(function (t) { add(parent, el("p", null, t)); });
  }
  function isNarrow() { return window.matchMedia("(max-width:980px)").matches; }

  // ---------- header ----------
  function renderMeta() {
    document.title = U.docTitle;
    document.querySelector('meta[name="description"]').content = U.docDesc;
    $("t-eyebrow").textContent = t("eyebrow", { line: A.meta.line });
    $("t-h1").textContent = U.h1;
    $("t-lede").textContent = U.lede;
    $("t-foot").textContent = U.foot;
    $("t-lx").textContent = U.lxOnly;
    $("t-switch").title = U.lxOnlyTitle;
    $("theme").title = U.themeTitle; $("theme").setAttribute("aria-label", U.themeTitle);
    $("map").setAttribute("aria-label", U.mapLabel);
    $("rail").setAttribute("aria-label", U.railLabel);
    $("grip").setAttribute("aria-label", U.gripLabel);
    var other = A.langs.filter(function (l) { return l !== A.lang; })[0], lb = $("lang");
    lb.textContent = other.toUpperCase();
    lb.title = U.langTitle; lb.setAttribute("aria-label", U.langTitle);
    lb.addEventListener("click", function () {
      try { localStorage.setItem("archmap-lang", other); } catch (e) {}
      location.href = location.pathname + "?lang=" + other + location.hash;
    });
    var meta = $("meta");
    var core = A.meta.repos.core;
    var a = el("a", null, t("snapshot", { sha: core.sha.slice(0, 9) }));
    a.href = core.url + "/tree/" + core.sha;
    add(meta, add(el("span"), a), el("span", null, t("snapshotDate", { date: A.meta.date })),
      el("span", null, t("counts", { layers: A.layers.length, nodes: Object.keys(nodes).length })));
  }

  function renderTabs() {
    var tabs = $("tabs");
    tabs.textContent = "";
    var over = button("tab", U.overview, function () { stopScenario(); select(null); });
    over.setAttribute("aria-selected", state.scen < 0);
    add(tabs, over);
    A.scenarios.forEach(function (s, i) {
      var b = button("tab", null, function () { startScenario(i, 0); });
      add(b, el("span", "play", "▶"), document.createTextNode(s.title));
      b.setAttribute("aria-selected", state.scen === i);
      add(tabs, b);
    });
  }

  // ---------- map ----------
  function renderLayers() {
    var root = $("layers"), zone = null, zoneName = null;
    A.layers.forEach(function (layer, li) {
      var z = layer.zone || "core";
      if (z !== zoneName) {
        zoneName = z;
        zone = el("div", "zone zone-" + z);
        if (layer.zoneTitle) add(zone, el("div", "zone-tag", layer.zoneTitle));
        add(root, zone);
      }
      var box = el("div", "layer");
      box.dataset.layer = layer.id;
      var h = button("layer-h", null, function () { stopScenario(); selectLayer(layer.id); });
      add(h, el("div", "layer-n", String(li).padStart(2, "0")), el("div", "layer-t", layer.title), el("div", "layer-l", layer.lead));
      var wrap = el("div", "nodes");
      layer.nodes.forEach(function (n) {
        var b = button("node" + (n.lx === true ? " lx" : n.lx === "part" ? " lxpart" : ""), null, function () {
          if (state.scen >= 0) pause();
          select(n.id);
        });
        b.dataset.node = n.id;
        b.title = n.brief;
        add(b, n.lang ? el("span", "lang lang-" + n.lang.toLowerCase(), n.lang) : null, el("span", null, n.title), badge(n.lx));
        add(wrap, b);
      });
      add(zone, add(box, h, wrap));
    });
  }
  function nodeEl(id) { return document.querySelector('.node[data-node="' + id + '"]'); }

  function markMap() {
    var sc = state.scen >= 0 ? A.scenarios[state.scen] : null;
    document.querySelectorAll(".node").forEach(function (b) { b.classList.remove("sel", "seen", "now"); });
    document.querySelectorAll(".layer").forEach(function (b) { b.classList.remove("on"); });
    if (sc) {
      sc.steps.forEach(function (st, i) {
        var e = nodeEl(st.node);
        if (!e) return;
        if (i < state.step) e.classList.add("seen");
      });
      var cur = nodeEl(sc.steps[state.step].node);
      if (cur) { cur.classList.remove("seen"); cur.classList.add("now"); }
    }
    if (state.sel && nodeEl(state.sel)) nodeEl(state.sel).classList.add("sel");
    var lay = state.selLayer || (state.sel && nodes[state.sel].layer.id);
    if (lay && state.scen < 0) document.querySelector('.layer[data-layer="' + lay + '"]').classList.add("on");
    document.body.classList.toggle("playing", !!sc);
    markRail(sc ? nodes[sc.steps[state.step].node].index : -1);
  }

  // ---------- rail: the path of traffic, down the left edge of the map ----------
  var stations = [];
  function renderRail() {
    var rail = $("rail");
    A.layers.forEach(function (layer, li) {
      var b = button("station", null, function () {
        var box = document.querySelector('.layer[data-layer="' + layer.id + '"]');
        window.scrollBy({ top: box.getBoundingClientRect().top - $("bar").offsetHeight - 14, behavior: "smooth" });
      });
      b.title = layer.title;
      b.setAttribute("aria-label", layer.title);
      stations.push({ el: b, index: li, id: layer.id });
      add(rail, b);
    });
    add(rail, el("b", "pkt"));
    placeRail();
  }
  function placeRail() { // a station sits at the height of its layer's title
    var top = $("map").getBoundingClientRect().top;
    stations.forEach(function (s) {
      var box = document.querySelector('.layer[data-layer="' + s.id + '"]');
      s.el.style.top = (box.getBoundingClientRect().top - top + 22) + "px";
    });
  }
  function markRail(layerIndex) {
    stations.forEach(function (s) {
      s.el.classList.toggle("on", s.index === layerIndex);
      s.el.classList.toggle("past", layerIndex >= 0 && s.index < layerIndex);
    });
    $("rail").classList.toggle("live", layerIndex >= 0);
  }

  // ---------- wire (packet path) ----------
  var SVG = "http://www.w3.org/2000/svg";
  var raf = 0;
  function center(id) {
    var e = nodeEl(id), m = $("map");
    if (!e) return null;
    var r = e.getBoundingClientRect(), mr = m.getBoundingClientRect();
    return { x: r.left - mr.left + r.width / 2, y: r.top - mr.top + r.height / 2 };
  }
  function curve(a, b) {
    var dy = b.y - a.y, dx = b.x - a.x;
    if (Math.abs(dy) < 12) { // same row: arc above
      var lift = Math.min(46, 18 + Math.abs(dx) * 0.12);
      return "M" + a.x + "," + a.y + " C" + a.x + "," + (a.y - lift) + " " + b.x + "," + (b.y - lift) + " " + b.x + "," + b.y;
    }
    var k = dy * 0.5;
    return "M" + a.x + "," + a.y + " C" + a.x + "," + (a.y + k) + " " + b.x + "," + (b.y - k) + " " + b.x + "," + b.y;
  }
  function svg(tag, cls, attrs) {
    var e = document.createElementNS(SVG, tag);
    if (cls) e.setAttribute("class", cls);
    for (var k in attrs) e.setAttribute(k, attrs[k]);
    return e;
  }
  function drawWire(animate) {
    var wire = $("wire");
    cancelAnimationFrame(raf);
    wire.textContent = "";
    if (state.scen < 0) return;
    var steps = A.scenarios[state.scen].steps;
    for (var i = 1; i < state.step; i++) {
      var a = center(steps[i - 1].node), b = center(steps[i].node);
      if (a && b && steps[i - 1].node !== steps[i].node) wire.appendChild(svg("path", "trail", { d: curve(a, b) }));
    }
    var to = center(steps[state.step].node);
    if (!to) return;
    var from = state.step > 0 ? center(steps[state.step - 1].node) : null;
    var halo = svg("circle", "halo", { r: 13 }), dot = svg("circle", "dot", { r: 6 });
    if (!from || steps[state.step - 1].node === steps[state.step].node || !animate) {
      if (from && steps[state.step - 1].node !== steps[state.step].node) wire.appendChild(svg("path", "trail", { d: curve(from, to) }));
      return;
    }
    var hop = svg("path", "hop", { d: curve(from, to) });
    wire.appendChild(hop);
    wire.appendChild(halo);
    wire.appendChild(dot);
    var len = hop.getTotalLength(), t0 = performance.now(), dur = Math.max(450, Math.min(1100, len * 2.2));
    hop.setAttribute("stroke-dasharray", len);
    (function tick(now) {
      var t = Math.min(1, (now - t0) / dur);
      var e = t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2;
      var p = hop.getPointAtLength(len * e);
      hop.setAttribute("stroke-dashoffset", len * (1 - e));
      dot.setAttribute("cx", p.x); dot.setAttribute("cy", p.y);
      halo.setAttribute("cx", p.x); halo.setAttribute("cy", p.y);
      if (t < 1) raf = requestAnimationFrame(tick);
      else { hop.setAttribute("class", "trail"); hop.removeAttribute("stroke-dasharray"); dot.remove(); halo.remove(); }
    })(t0);
  }

  function reveal(id) { setTimeout(function () { revealNow(id); }, 60); }
  function revealNow(id) {
    var e = nodeEl(id);
    if (!e) return;
    var r = e.getBoundingClientRect();
    var top = $("bar").offsetHeight + 12; // the bar is sticky: after the scroll it sits at the top
    var bottom = isNarrow() ? $("panel").getBoundingClientRect().top - 12 : window.innerHeight - 12;
    if (r.top < top || r.bottom > bottom) {
      window.scrollBy({ top: r.top + r.height / 2 - (top + bottom) / 2, behavior: "smooth" });
    }
  }

  // ---------- panel: explore ----------
  function panel() { var p = $("panel-in"); p.textContent = ""; p.scrollTop = 0; return p; }

  function renderIntro() {
    var p = panel();
    add(p, el("div", "crumb", U.overview), el("h2", null, A.intro.title));
    var start = el("div", "start");
    A.intro.cards.forEach(function (c, i) {
      var b = button(null, null, function () {
        if (c.go === "lx") { $("lx-only").click(); return; }
        location.hash = c.go;
        if (/^s=/.test(c.go)) setTimeout(function () { // after hashchange has opened the scenario
          if (state.scen >= 0 && !state.timer && !window.matchMedia("(prefers-reduced-motion:reduce)").matches) playFrom();
        }, 80);
      });
      add(b, el("span", "sn", String(i + 1)), add(el("span"), el("div", "st", c.t), el("div", "sd", c.d)));
      add(start, b);
    });
    add(p, start);
    add(p, el("h3", null, U.allScenarios));
    var all = el("ul", "list");
    A.scenarios.forEach(function (s, i) {
      var b = button(null, null, function () { startScenario(i, 0); });
      add(b, add(el("div", "lt"), el("span", null, "▶ " + s.title), el("span", "cnt", t("nSteps", { n: s.steps.length }))), el("div", "lb", s.lead));
      add(all, add(el("li"), b));
    });
    add(p, all);
    add(p, el("h3", null, U.howToRead));
    paras(p, A.intro.how);
    var lg = el("div", "legend");
    function row(cls, text, lx, desc) {
      var n = el("span", "node " + cls);
      add(n, el("span", null, text), badge(lx));
      return add(el("div"), n, el("span", null, desc));
    }
    add(lg,
      row("", U.legendNode, null, U.legendUpstream),
      row("lxpart", U.legendNode, "part", U.legendPart),
      row("lx", U.legendNode, true, U.legendLx));
    var langs = {};
    A.layers.forEach(function (l) { l.nodes.forEach(function (n) { if (n.lang) langs[n.lang] = 1; }); });
    Object.keys(langs).forEach(function (k) {
      var n = el("span", "node");
      add(n, el("span", "lang lang-" + k.toLowerCase(), k), el("span", null, U.legendNode));
      add(lg, add(el("div"), n, el("span", null, t("legendLang", { lang: k }))));
    });
    add(p, lg);
  }

  function scenarioUses(id) {
    var out = [];
    A.scenarios.forEach(function (s, si) {
      s.steps.forEach(function (st, i) { if (st.node === id) out.push({ si: si, i: i, s: s, st: st }); });
    });
    return out;
  }

  function renderNode(id) {
    var rec = nodes[id], n = rec.node, p = panel();
    var crumb = el("div", "crumb");
    add(crumb, button(null, rec.layer.title, function () { selectLayer(rec.layer.id); }), badge(n.lx));
    add(p, crumb, el("h2", null, n.title), el("p", "brief", n.brief));
    paras(p, n.what);
    if (n.inside) {
      add(p, el("h3", null, U.inside));
      var ol = el("ol", "inside");
      n.inside.forEach(function (s) {
        var li = el("li", s.lx ? "lx" : null);
        add(li, el("div", "it", s.t), el("div", "id", s.d));
        if (s.src) add(li, add(el("div", "is"), srcLink(s.src)));
        add(ol, li);
      });
      add(p, ol);
    }
    if (n.iface) add(p, el("h3", null, U.iface), el("div", "iface", n.iface));
    if (n.src && n.src.length) add(p, el("h3", null, U.sources), srcList(n.src));
    var uses = scenarioUses(id);
    if (uses.length) {
      add(p, el("h3", null, U.inScenarios));
      var ul = el("ul", "list");
      uses.forEach(function (u) {
        var b = button(null, null, function () { startScenario(u.si, u.i, true); });
        add(b, el("div", "lt", t("stepN", { title: u.s.title, n: u.i + 1 })), el("div", "lb", u.st.title));
        add(ul, add(el("li"), b));
      });
      add(p, ul);
    }
  }

  function renderLayer(id) {
    var layer = A.layers.filter(function (l) { return l.id === id; })[0], p = panel();
    add(p, el("div", "crumb", U.layer), el("h2", null, layer.title), el("p", "brief", layer.lead));
    var ul = el("ul", "list");
    layer.nodes.forEach(function (n) {
      var b = button(null, null, function () { select(n.id); });
      add(b, add(el("div", "lt"), el("span", null, n.title), badge(n.lx)), el("div", "lb", n.brief));
      add(ul, add(el("li"), b));
    });
    add(p, ul);
  }

  // ---------- panel: scenario ----------
  function passport(sc, upto) {
    var val = {}, chg = {};
    sc.steps.forEach(function (st, i) {
      if (i > upto || !st.set) return;
      for (var k in st.set) { val[k] = st.set[k]; if (i === upto) chg[k] = true; }
    });
    var t = el("table", "pass");
    sc.fields.forEach(function (f) {
      var tr = el("tr", chg[f] ? "chg" : val[f] == null ? "empty" : null);
      add(tr, el("td", null, f), el("td", null, val[f] == null ? "—" : val[f]));
      add(t, tr);
    });
    return t;
  }

  // nested boxes: the outer header first, each next one inside the previous
  function onWire(sc, upto) {
    var at = -1;
    for (var i = upto; i >= 0; i--) if (sc.steps[i].wire) { at = i; break; }
    if (at < 0) return null;
    var root = el("div", "enc-root" + (at === upto ? " fresh" : "")), host = root;
    sc.steps[at].wire.forEach(function (pair, depth) {
      var box = el("div", "enc d" + Math.min(depth, 5));
      add(box, add(el("div", "enc-h"), el("b", null, pair[0]), el("span", null, pair[1])));
      add(host, box);
      host = box;
    });
    return root;
  }

  function renderScenario() {
    var sc = A.scenarios[state.scen], st = sc.steps[state.step], p = panel();
    var rec = nodes[st.node];
    add(p, el("div", "crumb", t("scenario", { title: sc.title })));

    var pl = el("div", "player");
    var prev = button(null, "◀", function () { pause(); go(state.step - 1); });
    prev.disabled = state.step === 0; prev.title = U.prevTitle;
    var play = button("go", state.timer ? U.pause : U.play, function () { state.timer ? pause() : playFrom(); });
    var next = button(null, "▶", function () { pause(); go(state.step + 1); });
    next.disabled = state.step === sc.steps.length - 1; next.title = U.nextTitle;
    add(pl, prev, play, next, el("span", "count", (state.step + 1) + " / " + sc.steps.length));
    add(p, pl);

    var prog = el("div", "prog");
    sc.steps.forEach(function (_, i) {
      var d = el("i", i < state.step ? "done" : i === state.step ? "cur" : null);
      d.title = (i + 1) + ". " + sc.steps[i].title;
      d.addEventListener("click", function () { pause(); go(i); });
      add(prog, d);
    });
    add(p, prog);

    var where = el("div", "step-where");
    add(where, el("span", null, rec.layer.title + " →"), button(null, rec.node.title, function () { pause(); select(st.node); }), badge(st.lx));
    add(p, where, el("div", "step-t", st.title));
    paras(p, st.text);
    if (st.src) add(p, srcList(st.src));

    var w = onWire(sc, state.step);
    if (w) add(p, el("h3", null, U.onWire), w);
    add(p, el("h3", null, sc.passTitle || U.passport), passport(sc, state.step));

    if (state.step === 0) {
      add(p, el("h3", null, U.conditions), el("p", "muted", sc.lead));
      var det = el("details", "cfg");
      det.open = true;
      add(det, el("summary", null, U.configSummary), el("pre", null, sc.config.join("\n")));
      add(p, det);
    }

    add(p, el("h3", null, U.allSteps));
    var ol = el("ol", "steps");
    sc.steps.forEach(function (s, i) {
      var li = el("li", i < state.step ? "done" : i === state.step ? "cur" : null);
      var b = button(null, null, function () { pause(); go(i); });
      var t = el("span", null, s.title);
      if (s.lx) add(t, el("i", "lxdot"));
      add(b, t);
      add(ol, add(li, b));
    });
    add(p, ol);
  }

  // ---------- state transitions ----------
  function writeHash() {
    var h = state.scen >= 0 ? "s=" + A.scenarios[state.scen].id + ":" + (state.step + 1)
      : state.sel ? "n=" + state.sel : state.selLayer ? "l=" + state.selLayer : "";
    history.replaceState(null, "", location.pathname + location.search + (h ? "#" + h : ""));
  }
  function refresh(animate) {
    renderTabs();
    markMap();
    if (state.scen >= 0 && !state.sel) renderScenario();
    else if (state.sel) renderNode(state.sel);
    else if (state.selLayer) renderLayer(state.selLayer);
    else renderIntro();
    drawWire(animate);
    $("panel").classList.remove("min");
    writeHash();
  }
  function select(id) {
    if (state.scen >= 0 && id) { // peek at a node while a scenario is open
      state.sel = id; state.selLayer = null;
      refresh(false);
      var p = $("panel-in"), back = button("cta", U.backToScenario, function () { state.sel = null; refresh(false); });
      p.insertBefore(add(el("p"), back), p.firstChild);
      return;
    }
    state.sel = id; state.selLayer = null;
    refresh(false);
    if (id) reveal(id);
  }
  function selectLayer(id) { state.sel = null; state.selLayer = id; refresh(false); }
  function startScenario(i, step, quiet) {
    pause();
    state.scen = i; state.step = step || 0; state.sel = null; state.selLayer = null;
    refresh(false);
    reveal(A.scenarios[i].steps[state.step].node);
    if (!quiet && state.step === 0 && !window.matchMedia("(prefers-reduced-motion:reduce)").matches) playFrom();
  }
  function stopScenario() { pause(); state.scen = -1; state.step = 0; }
  function go(i) {
    var sc = A.scenarios[state.scen];
    if (!sc || i < 0 || i >= sc.steps.length) return;
    var forward = i === state.step + 1;
    state.step = i; state.sel = null;
    refresh(forward);
    reveal(sc.steps[i].node);
  }
  function playFrom() {
    var sc = A.scenarios[state.scen];
    if (state.step >= sc.steps.length - 1) state.step = 0;
    state.sel = null;
    state.timer = setInterval(function () {
      if (state.step >= sc.steps.length - 1) { pause(); refresh(false); return; }
      go(state.step + 1);
    }, STEP_MS);
    refresh(false);
  }
  function pause() {
    if (!state.timer) return;
    clearInterval(state.timer); state.timer = null;
    if (state.scen >= 0 && !state.sel) renderScenario();
  }

  function readHash() {
    var h = location.hash.slice(1), m;
    if ((m = /^s=([\w-]+):(\d+)$/.exec(h))) {
      for (var i = 0; i < A.scenarios.length; i++) if (A.scenarios[i].id === m[1]) {
        var n = Math.min(A.scenarios[i].steps.length, Math.max(1, +m[2])) - 1;
        return startScenario(i, n, true);
      }
    }
    if ((m = /^n=([\w.-]+)$/.exec(h)) && nodes[m[1]]) return select(m[1]);
    if ((m = /^l=([\w-]+)$/.exec(h))) return selectLayer(m[1]);
    refresh(false);
  }

  // ---------- wiring ----------
  $("lx-only").addEventListener("change", function () { document.body.classList.toggle("lx-only", this.checked); });
  $("theme").addEventListener("click", function () {
    var root = document.documentElement;
    var dark = root.dataset.theme ? root.dataset.theme === "dark" : window.matchMedia("(prefers-color-scheme: dark)").matches;
    root.dataset.theme = dark ? "light" : "dark";
  });
  $("grip").addEventListener("click", function () { $("panel").classList.toggle("min"); });
  document.addEventListener("keydown", function (e) {
    if (e.target.tagName === "INPUT" || e.metaKey || e.ctrlKey || e.altKey) return;
    if (state.scen >= 0) {
      if (e.key === "ArrowRight") { pause(); go(state.step + 1); e.preventDefault(); }
      else if (e.key === "ArrowLeft") { pause(); go(state.step - 1); e.preventDefault(); }
      else if (e.key === " " && e.target.tagName !== "BUTTON") { state.timer ? pause() : playFrom(); e.preventDefault(); }
    }
    if (e.key === "Escape") { stopScenario(); select(null); }
  });
  var rz = 0;
  window.addEventListener("resize", function () { clearTimeout(rz); rz = setTimeout(function () { placeRail(); drawWire(false); }, 120); });

  window.addEventListener("hashchange", readHash);

  renderMeta();
  renderLayers();
  renderRail();
  readHash();
})();

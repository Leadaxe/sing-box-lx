// Interface strings and the first screen, English. Keep in step with data/ru/ui.js.
ARCHMAP.ui = {
  docTitle: "sing-box-lx core map",
  docDesc: "Interactive architecture map of sing-box-lx: layers, the path of a packet, routing, DNS, internal NAT.",
  eyebrow: "sing-box-lx · line {line}",
  h1: "How the core works",
  lede: "A map of the layers traffic passes through: from an app's packet to a socket on the network. Click a node to read what it does, or run a scenario and follow one connection step by step.",
  foot: "The map describes the code snapshot named at the top of the page. Source links point at that snapshot.",
  lxOnly: "lx only",
  lxOnlyTitle: "Show only our additions to upstream",
  themeTitle: "Light or dark theme",
  langTitle: "Переключить на русский",
  mapLabel: "Layer map",
  railLabel: "The path of traffic through the layers",
  gripLabel: "Collapse or expand the panel",
  snapshot: "snapshot {sha}",
  snapshotDate: "of {date}",
  counts: "{layers} layers · {nodes} nodes",
  overview: "Overview",
  allScenarios: "All scenarios",
  nSteps: "{n} steps",
  howToRead: "How to read the map",
  legendNode: "node",
  legendUpstream: "upstream sing-box code",
  legendPart: "upstream code with our inserts",
  legendLx: "our addition",
  legendLang: "{lang} code",
  badgePartTitle: "Upstream code with our inserts",
  badgeLxTitle: "Our addition to upstream",
  inside: "Inside, in order",
  iface: "Interface",
  sources: "Sources",
  inScenarios: "In scenarios",
  stepN: "{title} · step {n}",
  layer: "Layer",
  scenario: "Scenario · {title}",
  prevTitle: "Previous step (←)",
  nextTitle: "Next step (→)",
  play: "▶ Play",
  pause: "❚❚ Pause",
  onWire: "On the wire now",
  passport: "What the core knows about the connection",
  conditions: "Scenario setup",
  configSummary: "the config the scenario runs on",
  allSteps: "All steps",
  backToScenario: "← Back to the scenario"
};
// First screen of the panel. go: a location hash to open, or "lx" for the lx-only switch.
ARCHMAP.intro = {
  title: "Where to start",
  cards: [
    { t: "Follow one connection", d: "Scenario “TCP through TUN”: from a browser's packet to the site's reply.", go: "s=tcp-tun:1" },
    { t: "See how the core lives inside Android", d: "Scenario “Start on Android”: from a button on the screen through Dart and Kotlin into Go and back.", go: "s=android:1" },
    { t: "Take address rewriting apart", d: "Scenario “Packets into a tunnel”: how the stack forwards packets without building a connection.", go: "s=flow:1" },
    { t: "See what we added", d: "The “lx only” switch leaves our additions to upstream sing-box on the map.", go: "lx" }
  ],
  how: [
    "Layers run top to bottom in the order traffic passes them: app, inbound, network stack, routing, outbound, network. The “core” frame separates our code from what is outside. The Framework layer handles no traffic: it builds and starts the others.",
    "Click a node to read what it does and where its code is. Click a layer title to see the whole layer. In a scenario the arrow keys move between steps, and space starts and stops playback."
  ]
};

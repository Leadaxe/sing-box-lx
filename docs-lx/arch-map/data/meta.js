// Snapshot the map describes. After every upstream sync: bump the SHAs,
// run tools/refs.py, fix whatever it reports. See README.md.
window.ARCHMAP = {
  meta: {
    line: "1.15",
    date: "2026-12-22",
    repos: {
      core: { url: "https://github.com/Leadaxe/sing-box-lx", sha: "e0e2d26c2e81840f771241c9d2e2c24ab25f9e2b" },
      tun: { url: "https://github.com/Leadaxe/sing-tun-lx", sha: "eec8477147e7a4e630b407a1e82dd20010ef691a", label: "sing-tun/" },
      // The Android app, two views into one repository (its develop branch).
      kt: { url: "https://github.com/Leadaxe/LxBox", sha: "94d34b4b357cc8af610dcf8c957171a288088894", base: "app/android/app/src/main/kotlin/com/leadaxe/lxbox/vpn/", label: "LxBox · " },
      dart: { url: "https://github.com/Leadaxe/LxBox", sha: "94d34b4b357cc8af610dcf8c957171a288088894", base: "app/lib/", label: "LxBox · lib/" }
    }
  },
  // Languages of the texts; the first one is the default. Every file below
  // exists in data/<lang>/ for every language (tools/refs.py checks that the
  // versions have the same structure).
  langs: ["en", "ru"],
  files: [
    "ui.js",
    "layers-0-platform.js", "layers-1-entry.js", "layers-2-route.js", "layers-3-exit.js", "layers-4-net.js",
    "scenario-tcp-tun.js", "scenario-udp.js", "scenario-dns.js", "scenario-flow.js",
    "scenario-peer.js", "scenario-life.js", "scenario-android.js"
  ],
  layers: [],
  scenarios: [],
  refs: {}
};

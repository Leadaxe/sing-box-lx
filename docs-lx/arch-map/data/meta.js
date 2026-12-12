// Snapshot the map describes. After every upstream sync: bump the SHAs,
// run tools/refs.py, fix whatever it reports. See README.md.
window.ARCHMAP = {
  meta: {
    line: "1.15",
    date: "2026-12-12",
    repos: {
      core: { url: "https://github.com/Leadaxe/sing-box-lx", sha: "7db089c504462bca72798e26fec120b3000c0c36" },
      tun: { url: "https://github.com/Leadaxe/sing-tun-lx", sha: "79342845891af8745ddac8f2ae400079671afcb3", label: "sing-tun/" },
      // The Android app, two views into one repository. Its develop branch
      // still builds against the 1.14 core line.
      kt: { url: "https://github.com/Leadaxe/LxBox", sha: "d8bf9d0aed45953602422cdd7499227dd9696acc", base: "app/android/app/src/main/kotlin/com/leadaxe/lxbox/vpn/", label: "LxBox · " },
      dart: { url: "https://github.com/Leadaxe/LxBox", sha: "d8bf9d0aed45953602422cdd7499227dd9696acc", base: "app/lib/", label: "LxBox · lib/" }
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

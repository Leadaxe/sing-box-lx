// Snapshot the map describes. After every upstream sync: bump the SHAs,
// run tools/refs.py, fix whatever it reports. See README.md.
window.ARCHMAP = {
  meta: {
    line: "1.15",
    date: "2026-12-12",
    repos: {
      core: { url: "https://github.com/Leadaxe/sing-box-lx", sha: "7db089c504462bca72798e26fec120b3000c0c36" },
      tun: { url: "https://github.com/Leadaxe/sing-tun-lx", sha: "79342845891af8745ddac8f2ae400079671afcb3" }
    }
  },
  layers: [],
  scenarios: [],
  refs: {}
};

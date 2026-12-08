//go:build with_lxd

package lxd

// serviceNofile is the open-descriptor ceiling of the daemon (SPEC 057): the
// value the service recipes write and the one the daemon raises itself to at
// start on linux. It is the figure of upstream's own OpenWrt init script.
const serviceNofile = 1000000

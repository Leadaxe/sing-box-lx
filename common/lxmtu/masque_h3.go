package lxmtu

import (
	"strconv"

	"github.com/sagernet/sing-box/option"
)

// MASQUEHTTP3MTU is the largest inner packet a masque-client tunnel carries
// over HTTP/3 (SPEC 196); transport/masque takes its limit from here.
const MASQUEHTTP3MTU = 1412

// limitMASQUE lowers the capacity of a masque-client that may run over HTTP/3
// (version unset or 3) to MASQUEHTTP3MTU (SPEC 196 R7). The endpoint can move
// between HTTP/3 and HTTP/2 without the nodes above being recreated, so the
// smaller value applies all the time. The endpoint's own mtu stays as
// configured: over HTTP/2 the tunnel uses all of it.
func limitMASQUE(n *node, below capacity) capacity {
	options, isMASQUE := n.options.(*option.MASQUEClientEndpointOptions)
	if !isMASQUE || options.ResolvedVersion() != 3 || below.value <= MASQUEHTTP3MTU {
		return below
	}
	below.value = MASQUEHTTP3MTU
	below.reason += ", HTTP/3 limit " + strconv.Itoa(MASQUEHTTP3MTU)
	return below
}

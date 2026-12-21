package lxmtu

import (
	"strconv"

	"github.com/sagernet/sing-box/option"
)

// MASQUEHTTP3MTU is the largest inner packet a masque-client tunnel always
// carries over HTTP/3 (SPEC 196); transport/masque takes its limit from here.
// One inner packet travels as one QUIC datagram, and quic-go sends no packet
// above 1452 bytes. The rest is taken by, at most:
//
//	 1  QUIC short header
//	20  connection ID of the server
//	 3  packet number: 4 bytes need 2^23 packets above the last acknowledged
//	    one, and quic-go stops at 50000 it still tracks
//	16  AEAD tag
//	 1  type of the DATAGRAM frame, the last one in the packet, without a length
//	 2  quarter stream ID: the HTTP client opens no request numbered 16384 or
//	    more on a connection
//	 1  context ID
//
// quic-go checks a datagram without the packet number and drops one that does
// not fit later, without an error, so nothing above this may reach it.
const MASQUEHTTP3MTU = 1408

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

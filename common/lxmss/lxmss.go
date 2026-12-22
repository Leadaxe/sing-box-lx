// Package lxmss lowers the MSS a TCP SYN over IPv6 announces, for tunnels
// through Cloudflare WARP over HTTP/3. lx: SPEC 197.
//
// WARP puts a TCP segment into the tunnel only when the segment and 53 bytes
// fit the UDP payload it has measured on the path to the client. Over IPv4 it
// lowers the segments of the server to fit; over IPv6 not below 1280 bytes, so
// on a narrower path the full-size segments vanish and the connection hangs.
// The size the server sends is the MSS of the client's SYN.
package lxmss

import (
	"encoding/binary"

	"github.com/sagernet/sing-tun/gtcpip/checksum"
	"github.com/sagernet/sing-tun/gtcpip/header"
)

const (
	// warpOverhead is the room WARP keeps in a UDP payload next to a segment.
	warpOverhead = 53
	// warpInitialPayload is the UDP payload WARP starts its measurement with.
	warpInitialPayload = 1200
	// NarrowMSS passes on every path WARP opens a tunnel on: 1087.
	NarrowMSS = warpInitialPayload - warpOverhead - header.IPv6MinimumSize - header.TCPMinimumSize
	// WideDatagram is the UDP payload that carries a full-size segment over
	// IPv6: 1333. A path that has delivered it needs no smaller MSS.
	WideDatagram = header.IPv6MinimumMTU + warpOverhead
)

// LowerIPv6 replaces an MSS above limit in a TCP SYN or SYN-ACK over IPv6, in
// place, and reports whether it did. Every other packet stays as it is: not
// IPv6, extension headers before TCP, a broken length of the packet or of an
// option, a SYN without an MSS.
func LowerIPv6(packet []byte, limit uint16) bool {
	if header.IPVersion(packet) != header.IPv6Version || len(packet) < header.IPv6MinimumSize+header.TCPMinimumSize {
		return false
	}
	ipHdr := header.IPv6(packet)
	if ipHdr.NextHeader() != uint8(header.TCPProtocolNumber) {
		return false
	}
	// The checksum covers the segment and not what may follow it in the buffer.
	segmentEnd := header.IPv6MinimumSize + int(ipHdr.PayloadLength())
	if segmentEnd < header.IPv6MinimumSize+header.TCPMinimumSize || segmentEnd > len(packet) {
		return false
	}
	tcpHdr := header.TCP(packet[header.IPv6MinimumSize:segmentEnd])
	if !tcpHdr.Flags().Contains(header.TCPFlagSyn) {
		return false
	}
	headerLength := int(tcpHdr.DataOffset())
	if headerLength < header.TCPMinimumSize || headerLength > len(tcpHdr) {
		return false
	}
	options := tcpHdr.Options()
	if !lowerOptions(options, limit, false) {
		return false
	}
	lowerOptions(options, limit, true)
	// Computed anew and not updated: a SYN from a device with checksum offload
	// may not have a full one yet.
	tcpHdr.SetChecksum(0)
	sum := header.PseudoHeaderChecksum(header.TCPProtocolNumber, packet[8:24], packet[24:40], uint16(len(tcpHdr)))
	tcpHdr.SetChecksum(^checksum.Checksum(tcpHdr, sum))
	return true
}

// lowerOptions walks the options and reports whether an MSS is above limit;
// false when a length is broken anywhere. It writes only with write set.
func lowerOptions(options []byte, limit uint16, write bool) (found bool) {
	for i := 0; i < len(options); {
		switch options[i] {
		case header.TCPOptionEOL:
			return found
		case header.TCPOptionNOP:
			i++
			continue
		}
		if i+1 >= len(options) {
			return false
		}
		length := int(options[i+1])
		if length < 2 || i+length > len(options) {
			return false
		}
		if options[i] == header.TCPOptionMSS {
			if length != header.TCPOptionMSSLength {
				return false
			}
			if binary.BigEndian.Uint16(options[i+2:]) > limit {
				found = true
				if write {
					binary.BigEndian.PutUint16(options[i+2:], limit)
				}
			}
		}
		i += length
	}
	return found
}

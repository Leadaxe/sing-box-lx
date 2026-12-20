package group

// lx:begin SPEC 019 round_robin: the base domain of a host name (sticky_hash base_domain)

import (
	"net/netip"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// stickyIDNA maps a name with non-ASCII letters to its ASCII form as a lookup does.
// The rules for the characters and the hyphens of a label are off: stickyHostName
// checks the result.
var stickyIDNA = idna.New(idna.MapForLookup(), idna.StrictDomainName(false), idna.CheckHyphens(false))

const (
	stickyNameMax  = 253
	stickyLabelMax = 63
)

// stickyBaseDomain returns the base domain of name: the longest ending found in the
// built-in Public Suffix List, its private section included, plus one label. A name
// of one label and a public suffix itself are their own base domain, a name that is
// no valid host name is returned as it came, and an IP address has none ("").
func stickyBaseDomain(name string) string {
	host := name
	// The bound keeps the conversion short on metadata that holds no host name.
	if !stickyASCII(host) && len(host) <= (stickyNameMax+1)*utf8.UTFMax {
		if !utf8.ValidString(host) {
			return name // the conversion would put U+FFFD for the bytes
		}
		ascii, err := stickyIDNA.ToASCII(host)
		if err != nil {
			return name
		}
		host = ascii
	}
	host = strings.TrimSuffix(host, ".")
	if stickyIPLiteral(host) {
		return ""
	}
	if !stickyHostName(host) {
		return name
	}
	host = strings.ToLower(host) // no copy of a lower-case name
	if base, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return base
	}
	return host
}

func stickyASCII(name string) bool {
	for i := 0; i < len(name); i++ {
		if name[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// stickyHostName reports whether host, without its trailing dot, is a host name:
// labels of 1 to 63 letters, digits, hyphens and underscores. A hyphen may stand
// anywhere: r3---sn-4g5e6nsk.googlevideo.com is a name in use.
func stickyHostName(host string) bool {
	if len(host) > stickyNameMax {
		return false
	}
	var label int
	for i := 0; i < len(host); i++ {
		c := host[i]
		switch {
		case c == '.':
			if label == 0 {
				return false
			}
			label = 0
			continue
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '-', c == '_':
		default:
			return false
		}
		if label++; label > stickyLabelMax {
			return false
		}
	}
	return label > 0
}

// stickyIPLiteral reports whether host is an IP address, in brackets or not.
func stickyIPLiteral(host string) bool {
	if len(host) > 1 && host[0] == '[' && host[len(host)-1] == ']' {
		host = host[1 : len(host)-1]
	}
	// An IPv4 address ends with a digit, which no top-level domain does.
	if host == "" || (host[len(host)-1] < '0' || host[len(host)-1] > '9') && !strings.Contains(host, ":") {
		return false
	}
	_, err := netip.ParseAddr(host)
	return err == nil
}

// lx:end SPEC 019

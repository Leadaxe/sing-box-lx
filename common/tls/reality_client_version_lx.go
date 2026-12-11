//go:build with_utls

package tls

import (
	"strconv"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

// realityDefaultClientVersion is what the REALITY ClientHello declares when
// `reality.client_version` is unset: the minClientVer that Xray v26.7.11+
// applies by default (XTLS/Xray-core@af7eb68). lx: SPEC 053.
var realityDefaultClientVersion = [3]byte{26, 3, 27}

// parseRealityClientVersion reads `reality.client_version`: nil = the default,
// otherwise exactly three dot-separated decimal numbers 0-255, digits only,
// no leading zeros. The value is checked at load time so a typo never reaches
// the handshake, where the server would answer it with a silent fallback to
// its dest site. lx: SPEC 053.
func parseRealityClientVersion(value *string) ([3]byte, error) {
	if value == nil {
		return realityDefaultClientVersion, nil
	}
	var version [3]byte
	parts := strings.Split(*value, ".")
	if len(parts) != 3 {
		return version, realityClientVersionError(*value)
	}
	for i, part := range parts {
		if part == "" || len(part) > 3 || (len(part) > 1 && part[0] == '0') {
			return version, realityClientVersionError(*value)
		}
		for _, c := range []byte(part) {
			if c < '0' || c > '9' {
				return version, realityClientVersionError(*value)
			}
		}
		number, err := strconv.ParseUint(part, 10, 8)
		if err != nil {
			return version, realityClientVersionError(*value)
		}
		version[i] = byte(number)
	}
	return version, nil
}

func realityClientVersionError(value string) error {
	return E.New("invalid reality client_version: ", strconv.Quote(value), " (expected three numbers from 0 to 255 separated by dots, without leading zeros, e.g. \"26.3.27\")")
}

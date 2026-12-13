package openvpn

import "strings"

// joinInlineMaterial joins inline material lines with "\n" and turns every
// "\r\n" and bare "\r" into "\n". encoding/pem drops a "\r" only in front of a
// "\n", so lines split from a CRLF file leave the END line as "-----END …-----\r"
// and the block is not found (SPEC 185). A text without "\r" is unchanged.
func joinInlineMaterial(inlineValues []string) []byte {
	joined := strings.Join(inlineValues, "\n")
	if strings.IndexByte(joined, '\r') < 0 {
		return []byte(joined)
	}
	joined = strings.ReplaceAll(joined, "\r\n", "\n")
	return []byte(strings.ReplaceAll(joined, "\r", "\n"))
}

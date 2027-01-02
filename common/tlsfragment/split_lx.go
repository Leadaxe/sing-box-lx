package tf

import (
	"math/rand"
	"strings"
)

// splitOffsetLx is where the server name of a ClientHello is cut: a random
// place inside the first label that has one. Upstream takes the place from the
// start of the first label on, and a cut at the start leaves the whole name in
// the second chunk: one time in len(label), and always for a label of one
// letter. Such a label is passed over, and the next one is cut. A name of
// one-letter labels is cut after its first letter; a name of a single letter
// has no place for a cut. lx: SPEC 230.
func splitOffsetLx(serverName string) int {
	offset := 0
	for _, label := range strings.Split(serverName, ".") {
		if len(label) > 1 {
			return offset + 1 + rand.Intn(len(label)-1)
		}
		offset += len(label) + 1
	}
	return min(1, max(0, len(serverName)-1))
}

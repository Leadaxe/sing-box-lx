//go:build with_tailscale

package tailscale

import (
	"sync"

	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/taildrop"
)

// lx: SPEC 149 — disable_taildrop and the stable node ID of the sender of a
// received file. The ID comes with the event of a finished receive and is kept
// next to the inbox, which stores the sender's name only: empty for files
// received before the core started, like the name.

type taildropLx struct {
	disabled     bool // set before the endpoint starts
	senderAccess sync.Mutex
	senderIDs    map[string]string // saved file name → stable node ID
}

func (m *taildropLx) noteSender(event taildrop.Event) {
	if event.Err != nil || event.SavedName == "" {
		return
	}
	m.senderAccess.Lock()
	defer m.senderAccess.Unlock()
	if m.senderIDs == nil {
		m.senderIDs = make(map[string]string)
	}
	m.senderIDs[event.SavedName] = event.SenderID
}

// senderID answers for a listed file. The inbox forgets the name of the sender
// with the file; a file of the same name put there by somebody else has none.
func (m *taildropLx) senderID(file taildrop.ReceivedFile) string {
	m.senderAccess.Lock()
	defer m.senderAccess.Unlock()
	if file.SenderName == "" {
		delete(m.senderIDs, file.Name)
	}
	return m.senderIDs[file.Name]
}

func (t *Endpoint) taildropTargetsLx(snapshot *tailscale.Snapshot) (canShareFiles bool, targets map[string]bool) {
	if t.taildrop.disabled {
		return false, nil
	}
	return taildropTargets(snapshot)
}

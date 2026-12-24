//go:build with_tailscale

package tailscale

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/taildrop"
)

// lx: SPEC 149, 181 — disable_taildrop refuses uploads, local sends and the
// share flag and leaves the folder alone; received files carry the sender's
// stable node ID. The owner of a received file is tested where the file is
// created: OnCreate in sing-tailscale.

func newTestTaildropManager(directory string) *taildropManager {
	return newTaildropManager(context.Background(), log.NewNOPFactory().NewLogger("taildrop"), "ts", directory, nil)
}

func TestTaildropDisabledRefusesSend_LX(t *testing.T) {
	// client is nil: reaching it would panic.
	for _, started := range []bool{false, true} {
		endpoint := &Endpoint{taildrop: newTestTaildropManager(t.TempDir())}
		endpoint.taildrop.disabled = true
		endpoint.started.Store(started)
		err := endpoint.SendTaildropFile(context.Background(), "peer", "file.txt", 1, bytes.NewReader([]byte{0}), nil)
		if !errors.Is(err, adapter.ErrTaildropDisabled) {
			t.Fatalf("started=%v: %v", started, err)
		}
		canShareFiles, targets := endpoint.taildropTargetsLx(&tailscale.Snapshot{})
		if canShareFiles || targets != nil {
			t.Fatalf("started=%v: canShareFiles=%v targets=%v", started, canShareFiles, targets)
		}
		err = endpoint.SubscribeTaildropInbox(context.Background(), func(*adapter.TaildropInbox) {})
		if !errors.Is(err, adapter.ErrTaildropDisabled) {
			t.Fatalf("inbox: %v", err)
		}
	}
}

// No inbox is made, so no handler of the peer API either: uploads are refused by
// the client, and the folder is neither created nor walked.
func TestTaildropDisabledDoesNotTouchFolder_LX(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "inbox")
	manager := newTestTaildropManager(directory)
	manager.disabled = true
	manager.start(nil) // a nil client: registering a handler would panic
	if manager.inbox.Load() != nil {
		t.Fatal("an inbox with disable_taildrop")
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("folder created: %v", err)
	}
	if err := manager.close(); err != nil {
		t.Fatal(err)
	}
}

func TestTaildropSenderID_LX(t *testing.T) {
	manager := newTestTaildropManager(t.TempDir())
	manager.handleEvent(taildrop.Event{Type: taildrop.EventReceiveStarted, SenderID: "nSENDER1CNTRL", SenderName: "phone", Name: "note.txt"})
	listed := taildrop.ReceivedFile{Name: "note (1).txt", SenderName: "phone"}
	if id := manager.senderID(listed); id != "" {
		t.Fatalf("before the end: %q", id)
	}
	manager.handleEvent(taildrop.Event{Type: taildrop.EventReceiveFinished, SenderID: "nSENDER1CNTRL", SenderName: "phone", Name: "note.txt", SavedName: "note (1).txt"})
	if id := manager.senderID(listed); id != "nSENDER1CNTRL" {
		t.Fatalf("sender %q", id)
	}
	// Deleted, and a file of the same name put there by somebody else.
	if id := manager.senderID(taildrop.ReceivedFile{Name: "note (1).txt"}); id != "" {
		t.Fatalf("the ID outlived its file: %q", id)
	}
	manager.handleEvent(taildrop.Event{Type: taildrop.EventReceiveFinished, SenderID: "nSENDER1CNTRL", Name: "bad.txt", Err: errors.New("failed")})
	if len(manager.senderIDs) != 0 {
		t.Fatalf("a failed receive left %v", manager.senderIDs)
	}
}

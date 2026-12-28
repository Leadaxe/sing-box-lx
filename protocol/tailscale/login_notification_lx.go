//go:build with_tailscale

package tailscale

// lx: SPEC 149 — the notification about a node that waits for a login. Upstream
// removed it in 1914b7044e together with OnBrowseURL of the client, so the login
// URL is read from the snapshots of the client, the source of the status stream.
//
// One notification per URL: a new URL replaces the text under the same
// identifier, and the notification is canceled once the node stops waiting (it
// has logged in, fell asleep, was switched off) or the endpoint closes.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
	F "github.com/sagernet/sing/common/format"
)

const loginNotificationTypeIDLx = 10

func (t *Endpoint) startLoginNotificationLx(scope *adapter.Scope, snapshot func() *tailscale.Snapshot) {
	if t.platformInterface == nil || !t.platformInterface.UsePlatformNotification() {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		t.watchLoginLx(scope.Context(), snapshot)
	}()
	// Close cancels the context of the scope before it runs the cleanups.
	scope.Add(func() error {
		<-done
		return nil
	})
}

func (t *Endpoint) watchLoginLx(ctx context.Context, snapshot func() *tailscale.Snapshot) {
	var shown string
	defer func() {
		if shown != "" {
			t.cancelLoginNotificationLx()
		}
	}()
	for {
		current := snapshot()
		loginURL := current.AuthURL
		if t.suspended.Load() { // asleep or switched off; the client publishes a snapshot after either change
			loginURL = ""
		}
		if loginURL != shown {
			if loginURL != "" {
				t.sendLoginNotificationLx(loginURL)
			} else {
				t.cancelLoginNotificationLx()
			}
			shown = loginURL
		}
		select {
		case <-ctx.Done():
			return
		case <-current.Changed:
		}
	}
}

func (t *Endpoint) loginNotificationIDLx() string {
	return "tailscale-authentication/" + t.Tag()
}

func (t *Endpoint) sendLoginNotificationLx(loginURL string) {
	err := t.platformInterface.SendNotification(&adapter.Notification{
		Identifier: t.loginNotificationIDLx(),
		TypeName:   "Tailscale Authentication Notifications",
		TypeID:     loginNotificationTypeIDLx,
		Title:      "Tailscale Authentication",
		Body:       F.ToString("Tailscale outbound[", t.Tag(), "] is waiting for authentication."),
		OpenURL:    loginURL,
	})
	if err != nil {
		t.logger.Error("send authentication notification: ", err)
	}
}

func (t *Endpoint) cancelLoginNotificationLx() {
	err := t.platformInterface.CancelNotification(t.loginNotificationIDLx(), loginNotificationTypeIDLx)
	if err != nil {
		t.logger.Error("cancel authentication notification: ", err)
	}
}

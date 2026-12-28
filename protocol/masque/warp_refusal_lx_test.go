//go:build with_quic

package masque

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/lx-test/warprefusal"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15, G13 — a refusal of WARP as the endpoint shows it.

const warpRefusalTextLx = "WARP refused the registration: it is deleted, or the key is not its own: "

func answerStale(_ http.ResponseWriter, conn *quic.Conn) {
	conn.CloseWithError(0x57525003, "registration-stale")
}

func answerForbidden(writer http.ResponseWriter, _ *quic.Conn) {
	writer.WriteHeader(http.StatusForbidden)
}

type refusalStand struct {
	endpoint *ClientEndpoint
	server   *detourServer
	journal  *detourJournal
}

// newRefusalStand is a node with `profile: cloudflare`, expanded as at load.
func newRefusalStand(t *testing.T, answer func(http.ResponseWriter, *quic.Conn), isWARP bool) *refusalStand {
	t.Helper()
	stand := &refusalStand{server: startDetourServer(t, false), journal: &detourJournal{ContextLogger: log.NewNOPFactory().Logger()}}
	stand.server.answer.Store(&answer)
	key := stand.server.certificate.PrivateKey.(*ecdsa.PrivateKey)
	privateKey, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	var options option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"server": "127.0.0.1", "server_port": `+strconv.Itoa(int(stand.server.address.Port))+`,
		"address": ["172.16.0.2/32"], "profile": "cloudflare", "private_key": "`+base64.StdEncoding.EncodeToString(privateKey)+`",
		"public_key": "`+base64.StdEncoding.EncodeToString(publicKey)+`"}`), &options))
	expanded, _, err := options.ExpandLXProfile()
	require.NoError(t, err)
	if !isWARP { // the same keys written in full
		expanded.WARP = false
	}
	created, err := NewClientEndpoint(ctx, nil, stand.journal, "warp", *expanded)
	require.NoError(t, err)
	stand.endpoint = created.(*ClientEndpoint)
	scope := adapter.NewScope(ctx, stand.journal)
	t.Cleanup(func() { scope.Close() })
	require.NoError(t, stand.endpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, stand.endpoint.Start(adapter.StartStatePostStart, scope))
	return stand
}

func (s *refusalStand) requireUp(t *testing.T, version string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	require.NoError(t, s.endpoint.client.WaitSessionLx(ctx, false), "%s", s.journal.all())
	require.Equal(t, version, s.endpoint.MASQUEStatus().Transport)
}

func (s *refusalStand) requireLastError(t *testing.T) string {
	t.Helper()
	require.Eventually(t, func() bool { return s.endpoint.MASQUEStatus().LastError != "" }, time.Minute, time.Millisecond, "%s", s.journal.all())
	return s.endpoint.MASQUEStatus().LastError
}

// The refusal in the journal, in the status and to a connection; the attempts go
// on, and the tunnel opens once WARP lets it. An open tunnel WARP closes for the
// same reason names it too.
func TestWARPRefusedRegistration(t *testing.T) {
	t.Parallel()
	stand := newRefusalStand(t, answerStale, true)
	require.Contains(t, stand.requireLastError(t), warpRefusalTextLx)
	err := stand.endpoint.waitReadyTracedLx(t.Context())
	require.ErrorContains(t, err, "endpoint is not ready yet: "+warpRefusalTextLx)
	require.ErrorContains(t, err, "registration-stale")
	require.Contains(t, stand.journal.all(), "ERROR connection closed: "+warpRefusalTextLx)
	require.ErrorContains(t, stand.endpoint.WaitEndpointUp(t.Context()), warpRefusalTextLx) // SPEC 015: no measurement waits it out
	require.Empty(t, stand.endpoint.MASQUEStatus().HTTP3Error, "HTTP/3 has not given way to HTTP/2")
	require.Zero(t, stand.server.accepts.Load(), "HTTP/2 is not tried")

	stand.server.answer.Store(nil)
	stand.requireUp(t, "h3")
	refusals := stand.journal.count(warpRefusalTextLx)
	_, conn, _ := stand.server.lastConn()
	answerStale(nil, conn)
	require.Eventually(t, func() bool { return stand.journal.count(warpRefusalTextLx) > refusals }, time.Minute, time.Millisecond, "%s", stand.journal.all())
	stand.requireUp(t, "h3")
	require.Zero(t, stand.server.accepts.Load())
}

func TestWARPAnswerOverHTTP3(t *testing.T) {
	t.Parallel()
	t.Run("WARP", func(t *testing.T) {
		t.Parallel()
		stand := newRefusalStand(t, answerForbidden, true)
		stand.requireUp(t, "h2")
		status := stand.endpoint.MASQUEStatus()
		require.Equal(t, "unexpected status: 403 Forbidden", status.HTTP3Error)
		require.Empty(t, status.LastError)
		require.Contains(t, stand.journal.all(), "INFO tunnel established over h2 (h3 failed: unexpected status: 403 Forbidden)")
	})
	t.Run("another server", func(t *testing.T) {
		t.Parallel()
		stand := newRefusalStand(t, answerForbidden, false)
		require.Equal(t, "unexpected status: 403 Forbidden", stand.requireLastError(t))
		require.Zero(t, stand.server.accepts.Load())
	})
}

// SPEC 204, F4: with handshake_detour no answer of WARP leads to HTTP/2 or past
// the jump server.
func TestWARPAnswerWithHandshakeDetour(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		answer  func(http.ResponseWriter, *quic.Conn)
		carrier bool
		want    string // the beginning of the error
		cause   string // its end; what is between them is the library's
	}{
		{"the registration, main tunnel", answerStale, false, "handshake through helper: " + warpRefusalTextLx, "(0x57525003): registration-stale"},
		{"the registration, temporary tunnel", nil, true, "handshake detour helper: " + warpRefusalTextLx, "remote error: tls: unknown certificate"},
		{"403", answerForbidden, false, "handshake through helper: ", "unexpected status: 403 Forbidden"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			stand := newDetourStand(t, detourOptions{warp: true, prepare: func(stand *detourStand) {
				if test.answer != nil {
					stand.server.answer.Store(&test.answer)
				}
				if test.carrier {
					listener, err := warprefusal.ListenAlert(stand.server.certificate, warprefusal.CertificateUnknown, nil)
					require.NoError(t, err)
					t.Cleanup(func() { listener.Close() })
					stand.helper.redirect = func(int, string) string { return listener.Addr().String() }
				}
			}})
			message := stand.requireFailed(t)
			require.True(t, strings.HasPrefix(message, test.want) && strings.HasSuffix(message, test.cause), message)
			require.Eventually(t, func() bool { return stand.journal.count("ERROR connection closed: ") >= 2 }, time.Minute, time.Millisecond)
			require.Zero(t, stand.direct.count(), "nothing leaves the direct line")
			require.LessOrEqual(t, stand.server.accepts.Load(), stand.helper.dials.Load(), "HTTP/2 goes through the jump server alone")
			stand.server.access.Lock()
			defer stand.server.access.Unlock()
			for _, opener := range stand.server.openers {
				require.True(t, stand.server.exits[opener], "opened from %s", opener)
			}
			require.Equal(t, test.carrier, len(stand.server.openers) == 0)
		})
	}
}

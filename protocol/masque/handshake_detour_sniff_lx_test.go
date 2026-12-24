//go:build with_quic

package masque

import (
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/lx-test/warprefusal"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204, O15 — a jump server that reads the server name of the first TLS
// record and goes to the host of that name instead of the address it was given.

const (
	wholeName = "example.com" // the name of the ClientHello, seen by the jump server
	cutName   = ""
)

func carrierGuard(label string) *lxsniffguard.Guard {
	return lxsniffguard.New(lxsniffguard.Config{
		Policy: option.LXSniffGuardResolved{TLS: option.LXSniffGuardSectionResolved{
			Method:      option.LXSniffGuardTLSRecordFragment,
			DetourTypes: map[string]string{"socks": label, option.LXSniffGuardWildcard: option.LXSniffGuardNever},
		}},
		Nodes:    map[string]lxsniffguard.NodeInfo{"warp": {Type: "masque-client", SNIMismatch: true}},
		Carriers: map[string]lxsniffguard.CarrierInfo{detourHelperTag: {Type: "socks"}},
		Logger:   log.NewNOPFactory().Logger(),
	})
}

// toForeign goes to a server that is not WARP.
func toForeign(t *testing.T) func(string) string {
	foreign := startDetourServer(t, false)
	return func(string) string { return foreign.address.String() }
}

func toNowhere(*testing.T) func(string) string {
	return func(string) string { return "" }
}

func followAddress(*testing.T) func(string) string {
	return func(to string) string { return to }
}

func newSniffStand(t *testing.T, guard *lxsniffguard.Guard, tls string, sniff func(*testing.T) func(string) string) *detourStand {
	t.Helper()
	return newDetourStand(t, detourOptions{probe: true, guard: guard, moreTLS: tls, prepare: func(stand *detourStand) {
		stand.helper.sniff = sniff(t)
	}})
}

func (s *detourStand) reopen(t *testing.T) {
	t.Helper()
	conns := s.server.connCount()
	s.endpoint.InterfaceUpdated(t.Context())
	require.Eventually(t, func() bool { return s.server.connCount() > conns }, time.Minute, time.Millisecond, "%s", s.journal.all())
	s.requireUp(t)
}

// The first two are what a person met: the opening goes on with a cut
// ClientHello at once, and the next one begins with it.
func TestHandshakeDetourSniffingJumpServer(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		label string
		sniff func(*testing.T) func(string) string
		want  []string // of the first opening and of the next one
	}{
		{"another server answers", option.LXSniffGuardClean, toForeign, []string{wholeName, cutName, cutName}},
		{"the connection is closed", option.LXSniffGuardClean, toNowhere, []string{wholeName, cutName, cutName}},
		{"the path is suspect from the start", option.LXSniffGuardSuspect, toForeign, []string{cutName, cutName}},
		{"an ordinary jump server", option.LXSniffGuardClean, followAddress, []string{wholeName, wholeName}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			stand := newSniffStand(t, carrierGuard(test.label), "", test.sniff)
			stand.requireUp(t)
			stand.reopen(t)
			require.Equal(t, test.want, stand.helper.sniffed())
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

// Without the guard, or with a split the node has chosen itself, nothing is
// changed: the error is the one it was.
func TestHandshakeDetourSniffGuardOff(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		guard *lxsniffguard.Guard
		tls   string
	}{
		{"off", nil, ""},
		{"record_fragment of the node", carrierGuard(option.LXSniffGuardClean), `, "record_fragment": false`},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			stand := newSniffStand(t, test.guard, test.tls, toForeign)
			message := stand.requireFailed(t)
			require.True(t, strings.HasPrefix(message, "handshake detour helper: the server that answered is not WARP, 6 tries: "), message)
			require.Equal(t, slices.Repeat([]string{wholeName}, 6), stand.helper.sniffed()[:6])
			require.Zero(t, stand.direct.count())
		})
	}
	t.Run("record_fragment on", func(t *testing.T) {
		t.Parallel()
		stand := newSniffStand(t, nil, `, "record_fragment": true`, toForeign)
		stand.requireUp(t)
		require.Equal(t, []string{cutName}, stand.helper.sniffed())
	})
}

// The jump server of the stand: every handshake but the ones in passes lands on
// a server that is not WARP, whatever its ClientHello says.
func newChanceStand(t *testing.T, label string, passes ...int) *detourStand {
	t.Helper()
	foreign := startDetourServer(t, false)
	return newDetourStand(t, detourOptions{probe: true, guard: carrierGuard(label), prepare: func(stand *detourStand) {
		stand.helper.redirect = func(dial int, to string) string {
			if slices.Contains(passes, dial) {
				return to
			}
			return foreign.address.String()
		}
		stand.helper.sniff = followAddress(t)
	}})
}

// All the tries but one are cut. The next opening tells the label.
func TestHandshakeDetourSniffGuardSeries(t *testing.T) {
	t.Parallel()
	const clean, suspect = option.LXSniffGuardClean, option.LXSniffGuardSuspect
	for _, test := range []struct {
		name   string
		label  string
		passes []int
		want   []string
	}{
		{"clean, the second cut one passes", clean, []int{3, 4}, []string{wholeName, cutName, cutName, cutName}},
		{"suspect, another server by chance", suspect, []int{2, 3}, []string{cutName, cutName, cutName}},
		{"clean, the last cut one passes", clean, []int{6, 7}, []string{wholeName, cutName, cutName, cutName, cutName, cutName, cutName}},
		{"suspect, a cut one after the whole", suspect, []int{4, 5}, []string{cutName, cutName, wholeName, cutName, cutName}},
		{"suspect, only the whole one passes", suspect, []int{3, 4}, []string{cutName, cutName, wholeName, wholeName}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			stand := newChanceStand(t, test.label, test.passes...)
			stand.requireUp(t)
			stand.reopen(t)
			require.Equal(t, test.want, stand.helper.sniffed())
			require.NotContains(t, stand.journal.all(), "ERROR")
		})
	}
}

// The jump server swallows a whole ClientHello and says nothing: the opening runs
// out of time, and the next one begins with a cut one.
func TestHandshakeDetourSwallowedClientHello(t *testing.T) {
	t.Parallel()
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer silent.Close()
	stand := newSniffStand(t, carrierGuard(option.LXSniffGuardClean), "", func(*testing.T) func(string) string {
		return func(string) string { return silent.Addr().String() }
	})
	require.Contains(t, stand.requireFailed(t), "did not open in time")
	stand.requireUp(t)
	require.Equal(t, []string{wholeName, cutName}, stand.helper.sniffed())
}

// The guard makes the six tries of the opening, not six for each.
func TestHandshakeDetourSniffGuardTries(t *testing.T) {
	t.Parallel()
	for label, want := range map[string][]string{
		option.LXSniffGuardClean:   {wholeName, cutName, cutName, cutName, cutName, cutName, wholeName},
		option.LXSniffGuardSuspect: {cutName, cutName, wholeName, cutName, cutName, cutName, cutName},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			stand := newChanceStand(t, label)
			require.Contains(t, stand.requireFailed(t), "not WARP, 6 tries: ")
			// The seventh is the first one of the next opening: the label stays.
			require.Eventually(t, func() bool { return len(stand.helper.sniffed()) >= 7 }, time.Minute, time.Millisecond)
			require.Equal(t, want, stand.helper.sniffed()[:7])
			require.Zero(t, stand.direct.count())
		})
	}
}

// A connection that breaks gets three tries, the ones another server has
// answered among them.
func TestHandshakeDetourSniffGuardBreaks(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		foreign int // the tries another server answers before the breaks
		tries   int
	}{{"from the start", 0, 3}, {"at the third", 2, 3}, {"at the fifth", 4, 5}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			foreign := startDetourServer(t, false)
			stand := newDetourStand(t, detourOptions{probe: true, guard: carrierGuard(option.LXSniffGuardClean), prepare: func(stand *detourStand) {
				stand.helper.sniff = followAddress(t)
				stand.helper.redirect = func(dial int, _ string) string {
					if dial <= test.foreign {
						return foreign.address.String()
					}
					return "127.0.0.1:1" // refused: the helper closes the connection
				}
			}})
			require.NotContains(t, stand.requireFailed(t), "not WARP")
			require.Len(t, stand.helper.sniffed(), test.tries)
			require.Zero(t, stand.direct.count())
		})
	}
}

// SPEC 110, G13: a refused registration says nothing about the path.
func TestHandshakeDetourSniffGuardRefusal(t *testing.T) {
	t.Parallel()
	stand := newDetourStand(t, detourOptions{warp: true, guard: carrierGuard(option.LXSniffGuardClean), prepare: func(stand *detourStand) {
		listener, err := warprefusal.ListenAlert(stand.server.certificate, warprefusal.CertificateUnknown, nil)
		require.NoError(t, err)
		t.Cleanup(func() { listener.Close() })
		stand.helper.redirect = func(int, string) string { return listener.Addr().String() }
		stand.helper.sniff = followAddress(t)
	}})
	require.Contains(t, stand.requireFailed(t), warpRefusalTextLx)
	require.Eventually(t, func() bool { return len(stand.helper.sniffed()) >= 2 }, time.Minute, time.Millisecond)
	require.Equal(t, []string{wholeName, wholeName}, stand.helper.sniffed()[:2])
	require.Eventually(t, func() bool { return stand.journal.count("ERROR connection closed: ") >= 2 }, time.Minute, time.Millisecond)
}

// An opening that a network change has cut is no outcome of the path either.
func TestHandshakeDetourSniffGuardCut(t *testing.T) {
	t.Parallel()
	silent, err := net.Listen("tcp", "127.0.0.1:0") // takes the ClientHello and says nothing
	require.NoError(t, err)
	defer silent.Close()
	stand := newDetourStand(t, detourOptions{probe: true, guard: carrierGuard(option.LXSniffGuardClean), prepare: func(stand *detourStand) {
		stand.helper.redirect = func(dial int, to string) string {
			if dial == 1 {
				return silent.Addr().String()
			}
			return to
		}
		stand.helper.sniff = followAddress(t)
	}})
	require.Eventually(t, func() bool { return len(stand.helper.sniffed()) == 1 }, time.Minute, time.Millisecond)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireUp(t)
	require.Equal(t, []string{wholeName, wholeName}, stand.helper.sniffed())
	require.Equal(t, adapter.EndpointStateUp, stand.endpoint.MASQUEStatus().State)
}

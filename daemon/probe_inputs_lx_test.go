//go:build with_lx_command

package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// SPEC 015 §3.8 — the other calls through one named node.

// newInputsService puts node into both managers, as the real outbound manager does.
func newInputsService(holder adapter.EndpointHolder, node *waitedEndpoint) *StartedService {
	started := newWaitService(holder, node)
	started.instance.outboundManager = &probeOutboundManager{byTag: map[string]adapter.Outbound{node.tag: node}}
	return started
}

// A node that does not come up ends the quality test and the STUN test with its reason,
// and neither dials it.
func TestProbeInputs_refusal(t *testing.T) {
	holder := &countingHolder{}
	node := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "node"}, wait: func(context.Context) error { return errors.New("key rejected") }}
	started := newInputsService(holder, node)

	quality := newRecordingNQStream(t.Context())
	require.NoError(t, started.StartNetworkQualityTest(&NetworkQualityTestRequest{OutboundTag: "node", ConfigURL: "http://127.0.0.1:1/"}, quality))
	require.Equal(t, "key rejected", quality.final().Error)
	stunStream := newRecordingSTUNStream(t.Context())
	require.NoError(t, started.StartSTUNTest(&STUNTestRequest{OutboundTag: "node", Server: "127.0.0.1:1"}, stunStream))
	require.Equal(t, "key rejected", stunStream.final().Error)
	require.EqualValues(t, 2, node.waits.Load())
	require.Zero(t, node.dialer.dials)
	require.Zero(t, holder.active)
}

// The unary URLTest of one node waits in the background and gives the node back; a
// failure still erases the record.
func TestProbeInputs_urlTest(t *testing.T) {
	holder := &countingHolder{}
	node := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "node"}, wait: func(context.Context) error { return errors.New("key rejected") }}
	started := newInputsService(holder, node)
	history := started.instance.urlTestHistoryStorage
	history.StoreURLTestHistory("node", &adapter.URLTestHistory{Time: time.Now(), Delay: 1})
	_, err := started.URLTest(t.Context(), &URLTestRequest{OutboundTag: "node"})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return history.LoadURLTestHistory("node") == nil }, 5*time.Second, time.Millisecond)
	require.EqualValues(t, 1, node.waits.Load())
	require.Eventually(t, func() bool {
		holder.access.Lock()
		defer holder.access.Unlock()
		return holder.active == 0
	}, 5*time.Second, time.Millisecond)
}

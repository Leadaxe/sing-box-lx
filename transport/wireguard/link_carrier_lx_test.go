//go:build with_awg

package wireguard

import (
	"context"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func (p *linkPeer) holds() bool {
	p.queued.access.Lock()
	defer p.queued.access.Unlock()
	return p.queued.held != nil
}

// A stop of the link drops the repetition that waits for the tunnel below, and
// nothing is held after it. synctest fails on a goroutine left behind.
func TestHeldInitiationEndsWithLink(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]func(*Link){
		"suspend": (*Link).Suspend,
		"close":   func(l *Link) { l.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				lower := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
					server: M.ParseSocksaddr("192.0.2.1:51820"), detour: new(deadServer),
				})
				server := new(deadServer)
				upper := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
					server: M.SocksaddrFrom(testRemoteIP, 51820), detour: server,
					carrier: func() *Link { return lower.link },
				})
				lower.write(t, ip6Packet(testLocalIP, testRemoteIP, 1)) // its handshake runs
				upper.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
				time.Sleep(time.Second)
				require.Len(t, server.sent(), 1)

				require.NoError(t, upper.link.Rebind())
				time.Sleep(time.Second)
				peer := upper.link.peers[0]
				require.True(t, peer.holds())
				require.Len(t, server.sent(), 1)

				stop(upper.link)
				require.False(t, peer.holds())
				// a tick that was under way
				require.True(t, peer.holdForCarrier(buf.As(make([]byte, initiationSize))))
				require.False(t, peer.holds())
				lower.link.peers[0].sessionUp.notify()
				time.Sleep(time.Second)
				require.Len(t, server.sent(), 1)
			})
		})
	}
}

// A stop waits for the send under way, so the tunnel below is found without DNS.
func TestCarrierAsksNoDNS(t *testing.T) {
	t.Parallel()
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
		server: M.ParseSocksaddr("server.test:51820"), detour: new(deadServer),
		carrier: func() *Link { t.Error("asked with no address"); return nil },
		lookup: func(context.Context, string) ([]netip.Addr, error) {
			t.Error("a lookup")
			return nil, nil
		},
	})
	require.Nil(t, node.link.peers[0].carrierPeer())
}

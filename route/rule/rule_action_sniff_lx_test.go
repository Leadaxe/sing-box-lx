package rule

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 222 — the explicit sniffer name `bittorrent` runs the Mainline DHT
// sniffer next to upstream's uTP and UDP tracker ones, and `dht` is not a
// sniffer name.
func TestSniffActionBitTorrentRunsDHT(t *testing.T) {
	t.Parallel()
	action := &RuleActionSniff{SnifferNames: []string{C.ProtocolBitTorrent}}
	require.NoError(t, action.build())
	var metadata adapter.InboundContext
	ping := []byte("d1:ad2:id20:aaaaaaaaaaaaaaaaaaaae1:q4:ping1:t2:aa1:y1:qe")
	require.NoError(t, sniff.PeekPacket(context.Background(), &metadata, ping, action.PacketSniffers...))
	require.Equal(t, C.ProtocolBitTorrent, metadata.Protocol)

	require.Error(t, (&RuleActionSniff{SnifferNames: []string{"dht"}}).build())
}

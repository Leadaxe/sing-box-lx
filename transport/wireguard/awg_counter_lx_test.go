//go:build with_awg

package wireguard

import (
	"encoding/binary"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// SPEC 209: one <c> in every packet, several in the second one, other tags
// around; I3 is unset and does not count.
var counterProfile = option.AmneziaWGOptions{
	I1: "<b 0xc0ff><c><r 3>", I2: "<c><t><c><rd 2><c>", I4: "<rc 5><c>", I5: "<c>",
	Jc: 2, Jmin: 30, Jmax: 30,
}

// requireCounterBurst checks the packets of counterProfile and returns the
// first value of the counter.
func requireCounterBurst(t require.TestingT, packets [][]byte) uint32 {
	require.GreaterOrEqual(t, len(packets), 6)
	for i, size := range []int{9, 18, 9, 4, 30, 30} {
		require.Len(t, packets[i], size, "packet %d", i)
	}
	require.Equal(t, []byte{0xc0, 0xff}, packets[0][:2])
	first := binary.BigEndian.Uint32(packets[0][2:])
	for _, at := range []struct{ packet, offset int }{{1, 0}, {1, 8}, {1, 14}, {2, 5}, {3, 0}} {
		require.Equal(t, first+uint32(at.packet), binary.BigEndian.Uint32(packets[at.packet][at.offset:]), "packet %d offset %d", at.packet, at.offset)
	}
	return first
}

// On the wire of one handshake the counter grows by one with every packet. The
// server knows nothing of the templates and answers.
func TestAWGCounterOnTheWire(t *testing.T) {
	t.Parallel()
	own, other := newKeyPair(t), newKeyPair(t)
	reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
	relay := newUDPRelay(t, reference.port)
	node := newLinkNode(t, own, other.public, nodeOptions{awg: counterProfile, server: relay.address()})
	packet := ip6Packet(testLocalIP, testRemoteIP, 5)
	node.write(t, packet)
	requirePacket(t, reference.received, packet, 5*time.Second)
	up, _ := relay.sent()
	requireCounterBurst(t, up)
	require.Len(t, up[6], initiationSize)
}

// Every handshake starts from its own random value, also when many run at once
// (run with -race).
func TestAWGCounterConcurrent(t *testing.T) {
	t.Parallel()
	layer, err := newAWGLayer(counterProfile, nil)
	require.NoError(t, err)
	const workers, bursts = 8, 50
	firsts := make(chan uint32, workers*bursts)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range bursts {
				packets := layer.burst()
				if len(packets) != 6 {
					t.Errorf("%d packets", len(packets))
					return
				}
				first := binary.BigEndian.Uint32(packets[0][2:])
				if last := binary.BigEndian.Uint32(packets[3]); last != first+3 {
					t.Errorf("the counter goes from %d to %d", first, last)
				}
				firsts <- first
			}
		})
	}
	wg.Wait()
	close(firsts)
	starts := make(map[uint32]bool)
	for first := range firsts {
		starts[first] = true
	}
	require.GreaterOrEqual(t, len(starts), workers*bursts-2)
	requireCounterBurst(t, layer.burst())
}

func TestAWGCounterTemplate(t *testing.T) {
	t.Parallel()
	template, err := parsePacketTemplate("<c><b 0x01><c>")
	require.NoError(t, err)
	counter := uint32(math.MaxUint32)
	require.Equal(t, []byte{255, 255, 255, 255, 1, 255, 255, 255, 255}, template.build(counter))
	require.Equal(t, []byte{0, 0, 0, 0, 1, 0, 0, 0, 0}, template.build(counter+1))
	_, err = newAWGLayer(option.AmneziaWGOptions{I4: "<c 8>"}, nil)
	require.ErrorContains(t, err, "amneziawg: parse i4: tag <c>: unexpected argument")
}

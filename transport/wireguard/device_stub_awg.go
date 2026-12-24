//go:build !with_awg

package wireguard

import (
	"math"
	mrand "math/rand/v2"
	"strconv"
	"sync"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

// awgLayer without `with_awg`: newAWGLayer never returns one, and no method of
// it runs.
type awgLayer struct{}

// newAWGLayer is the no-`with_awg` stub. AmneziaWG obfuscation is not compiled
// in, so any endpoint that configures AWG fields is rejected with an explicit
// error instead of silently falling back to plain WireGuard — a silent
// downgrade would strip the obfuscation the user asked for. When no AWG field
// is set the endpoint behaves exactly like upstream WireGuard.
func newAWGLayer(o option.AmneziaWGOptions, _ log.ContextLogger) (*awgLayer, error) {
	if o.IsSet() {
		return nil, E.New("AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg")
	}
	return nil, nil
}

func (l *awgLayer) longestRekeyTimeout() time.Duration { return 0 }
func (l *awgLayer) apply(*wg.Options[struct{}])        {}
func (l *awgLayer) padsContent() bool                  { return false }
func (l *awgLayer) receiveSize(mtu int) int            { return mtu }
func (l *awgLayer) padContent(*buf.Buffer, int)        {}
func (l *awgLayer) burst() [][]byte                    { return nil }
func (l *awgLayer) stampsReserved(uint32) bool         { return false }
func (l *awgLayer) decode(*buf.Buffer, bool, func(uint32) bool) (uint32, bool) {
	return 0, false
}

func (l *awgLayer) encode(_ uint32, message *buf.Buffer, _ int, _ *mrand.ChaCha8) *buf.Buffer {
	return message
}

var paddingSources = sync.Pool{New: func() any { return (*mrand.ChaCha8)(nil) }}

// awgKeepalive is the no-`with_awg` stub for the per-peer
// persistent_keepalive_interval: the plain number WireGuard has always
// accepted passes through, the AWG 3.x "min-max" range is rejected like every
// other AWG field.
func awgKeepalive(keepalive option.AWGRange) (shortest, longest time.Duration, err error) {
	spec, err := keepalive.SpecMax(math.MaxUint16)
	if err != nil || spec == "" {
		return
	}
	if keepalive.IsRange() {
		err = E.New("AmneziaWG (awg) support is not included in this build (persistent_keepalive_interval range), rebuild with -tags with_awg")
		return
	}
	seconds, err := strconv.Atoi(spec)
	shortest = time.Duration(seconds) * time.Second
	return shortest, shortest, err
}

// warnAWGSizes (no-AWG build): newAWGLayer already rejected any AWG field.
func warnAWGSizes(option.AmneziaWGOptions, log.ContextLogger) {}

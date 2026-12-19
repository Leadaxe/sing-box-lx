// lx: SPEC 062 — masque predates the shared config conventions: its TLS
// settings were flat fields instead of the standard `tls` block. This file folds
// the legacy ones into the standard block before anything else looks at the
// options, so the rest of the outbound only ever sees `TLS`.
//
// The legacy `network` key (HTTP version, the opposite of what `network` means
// in every other outbound) was removed in v1.14.3-lx.18; the HTTP version is
// `vhttp` only, and a config still carrying `network` fails to decode.
package masque

import (
	"context"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
)

// resolveLegacyOptions rewrites deprecated fields onto their replacements.
//
// The rule for every pair: an explicit new value wins; a legacy value alone is
// honoured and reported; the two disagreeing is a hard error, because silently
// picking one would leave the user unaware that the other was ignored.
//
// Reporting happens once per outbound, not once per field — a node carrying
// four legacy fields should produce one line, not four.
func resolveLegacyOptions(ctx context.Context, options *option.MASQUEOutboundOptions) error {
	usedLegacy := false

	if options.TLS == nil {
		options.TLS = &option.OutboundTLSOptions{}
	}
	tlsOptions := options.TLS

	//nolint:staticcheck // reading the deprecated fields is this function's job
	if legacy := options.SNI; legacy != "" {
		if tlsOptions.ServerName != "" && tlsOptions.ServerName != legacy {
			return E.New("masque: `tls.server_name` is ", tlsOptions.ServerName,
				" but deprecated `sni` is ", legacy, " — remove `sni`")
		}
		if tlsOptions.ServerName == "" {
			tlsOptions.ServerName = legacy
		}
		usedLegacy = true
	}

	// The bool fields below cannot tell "absent" from an explicit false, so a
	// legacy true is carried over and a legacy false says nothing. There is no
	// conflict to detect: with no way to read an explicit `tls.insecure: false`,
	// rejecting the pair would also reject the ordinary config that spells the
	// default out. A legacy true simply wins, which is the safe direction — it
	// preserves what the old config asked for.
	//nolint:staticcheck
	if options.SkipCertVerify {
		tlsOptions.Insecure = true
		usedLegacy = true
	}

	// The split is one method since upstream folded `record_fragment` into
	// `fragment`: the legacy pair maps onto it as tls does, and both at once
	// are mutually exclusive there as well.
	//nolint:staticcheck
	if options.Fragment || options.RecordFragment {
		method := option.TLSFragment(C.TLSFragmentSegment)
		if options.RecordFragment {
			method = C.TLSFragmentRecord
		}
		if options.Fragment && options.RecordFragment {
			return E.New("masque: deprecated `fragment` and `record_fragment` are mutually exclusive — use `tls.fragment`")
		}
		if tlsOptions.Fragment != "" && tlsOptions.Fragment != method {
			return E.New("masque: `tls.fragment` and deprecated `fragment`/`record_fragment` disagree — remove the latter")
		}
		tlsOptions.Fragment = method
		usedLegacy = true
	}
	//nolint:staticcheck
	if legacy := options.FragmentFallbackDelay; legacy != badoption.Duration(0) {
		if tlsOptions.FragmentFallbackDelay != badoption.Duration(0) &&
			tlsOptions.FragmentFallbackDelay != legacy {
			return E.New("masque: `tls.fragment_fallback_delay` and deprecated " +
				"`fragment_fallback_delay` disagree — remove the latter")
		}
		if tlsOptions.FragmentFallbackDelay == badoption.Duration(0) {
			tlsOptions.FragmentFallbackDelay = legacy
		}
		usedLegacy = true
	}

	if usedLegacy {
		deprecated.Report(ctx, deprecated.OptionMASQUELegacyFields)
	}
	return nil
}

// warnUnsupportedTLSOptions reports settings that the shared TLS block carries
// but masque cannot act on, so a user who sets them is not left believing they
// took effect. These are warnings, not errors: the config stays valid and the
// behaviour stays predictable. Everything ignored goes into one line.
func warnUnsupportedTLSOptions(ctx context.Context, logger interface {
	WarnContext(ctx context.Context, args ...any)
}, transport string, tlsOptions *option.OutboundTLSOptions,
) {
	if tlsOptions == nil {
		return
	}
	var ignored []string
	if len(tlsOptions.ALPN) > 0 {
		// ALPN follows from the HTTP version (h3 → "h3", h2 → "h2"); an override
		// would break the very negotiation that picks the tunnel protocol.
		ignored = append(ignored, "`alpn` (ALPN follows `vhttp`)")
	}
	var unsupported []string
	if tlsOptions.Engine != "" && tlsOptions.Engine != C.TLSEngineGo {
		unsupported = append(unsupported, "`engine`")
	}
	if tlsOptions.ECH != nil && tlsOptions.ECH.Enabled {
		unsupported = append(unsupported, "`ech`")
	}
	if tlsOptions.UTLS != nil && tlsOptions.UTLS.Enabled {
		unsupported = append(unsupported, "`utls`")
	}
	if tlsOptions.Reality != nil && tlsOptions.Reality.Enabled {
		unsupported = append(unsupported, "`reality`")
	}
	if tlsOptions.KernelTx {
		unsupported = append(unsupported, "`kernel_tx`")
	}
	if tlsOptions.KernelRx {
		unsupported = append(unsupported, "`kernel_rx`")
	}
	if len(unsupported) > 0 {
		ignored = append(ignored, strings.Join(unsupported, ", ")+" (not supported for masque)")
	}
	if transport == "h3" && tlsOptions.Fragment != "" {
		// h3 carries TLS inside QUIC, not over TCP: there is no TLS record
		// stream to split. See SPEC 060.
		ignored = append(ignored, "fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP)")
	}
	if len(ignored) > 0 {
		logger.WarnContext(ctx, "masque: ignored in `tls`: "+strings.Join(ignored, "; "))
	}
}

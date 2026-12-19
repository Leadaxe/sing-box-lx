// lx: SPEC 062 — folding the deprecated flat options onto `vhttp` + `tls`.
//
// Decoding is covered where the registry lives; these tests exercise the
// reconciliation itself, including the asymmetry forced by bool fields that
// cannot tell "absent" from "false".
package masque

import (
	"context"
	"strings"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

func TestResolveLegacySNI(t *testing.T) {
	t.Parallel()
	t.Run("legacy fills empty", func(t *testing.T) {
		opts := &option.MASQUEOutboundOptions{}
		//nolint:staticcheck
		opts.SNI = "legacy.example"
		if err := resolveLegacyOptions(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
		if opts.TLS.ServerName != "legacy.example" {
			t.Errorf("server_name = %q", opts.TLS.ServerName)
		}
	})

	t.Run("conflict rejected", func(t *testing.T) {
		opts := &option.MASQUEOutboundOptions{}
		opts.TLS = &option.OutboundTLSOptions{ServerName: "new.example"}
		//nolint:staticcheck
		opts.SNI = "legacy.example"
		err := resolveLegacyOptions(context.Background(), opts)
		if err == nil {
			t.Fatal("disagreeing sni/server_name must be rejected")
		}
		// The message has to name both, or the user cannot tell what to remove.
		if !strings.Contains(err.Error(), "legacy.example") || !strings.Contains(err.Error(), "new.example") {
			t.Errorf("error should quote both values, got %q", err)
		}
	})

	t.Run("agreeing is fine", func(t *testing.T) {
		opts := &option.MASQUEOutboundOptions{}
		opts.TLS = &option.OutboundTLSOptions{ServerName: "same.example"}
		//nolint:staticcheck
		opts.SNI = "same.example"
		if err := resolveLegacyOptions(context.Background(), opts); err != nil {
			t.Fatalf("identical values must not conflict: %v", err)
		}
	})
}

// TestResolveLegacyBools: an unset bool and an explicit false are the same
// value here, so only a legacy true can carry over — and a legacy false must
// never be mistaken for a conflict against a new false.
func TestResolveLegacyBools(t *testing.T) {
	t.Parallel()

	t.Run("legacy true wins", func(t *testing.T) {
		opts := &option.MASQUEOutboundOptions{}
		//nolint:staticcheck
		opts.SkipCertVerify = true
		//nolint:staticcheck
		opts.RecordFragment = true
		if err := resolveLegacyOptions(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
		if !opts.TLS.Insecure || opts.TLS.Fragment != C.TLSFragmentRecord {
			t.Errorf("legacy true must carry over: %+v", opts.TLS)
		}
	})

	// One split method since upstream folded record_fragment into fragment.
	t.Run("legacy fragment and record_fragment are exclusive", func(t *testing.T) {
		opts := &option.MASQUEOutboundOptions{}
		//nolint:staticcheck
		opts.RecordFragment = true
		//nolint:staticcheck
		opts.Fragment = true
		if err := resolveLegacyOptions(context.Background(), opts); err == nil {
			t.Fatal("both legacy split flags must be rejected")
		}
	})

	t.Run("legacy false is not a conflict", func(t *testing.T) {
		opts := &option.MASQUEOutboundOptions{}
		opts.TLS = &option.OutboundTLSOptions{Insecure: true}
		//nolint:staticcheck
		opts.SkipCertVerify = false
		if err := resolveLegacyOptions(context.Background(), opts); err != nil {
			t.Fatalf("an unset legacy bool must not conflict: %v", err)
		}
		if !opts.TLS.Insecure {
			t.Error("explicit tls.insecure must survive")
		}
	})
}

func TestResolveLegacyFallbackDelay(t *testing.T) {
	t.Parallel()
	opts := &option.MASQUEOutboundOptions{}
	//nolint:staticcheck
	opts.FragmentFallbackDelay = badoption.Duration(1234)
	if err := resolveLegacyOptions(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if opts.TLS.FragmentFallbackDelay != badoption.Duration(1234) {
		t.Errorf("fallback delay = %v", opts.TLS.FragmentFallbackDelay)
	}
}

// TestResolveLegacyAllocatesTLS: downstream code reads options.TLS
// unconditionally, so resolution must leave a non-nil block behind even when
// the config carried none.
func TestResolveLegacyAllocatesTLS(t *testing.T) {
	t.Parallel()
	opts := &option.MASQUEOutboundOptions{}
	if err := resolveLegacyOptions(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if opts.TLS == nil {
		t.Fatal("TLS block must be allocated so later code can read it")
	}
}

// TestResolveLegacyNoReportWithoutLegacy: a config already on the new shape
// must not be told it is deprecated.
func TestResolveLegacyNoReportWithoutLegacy(t *testing.T) {
	t.Parallel()
	opts := &option.MASQUEOutboundOptions{VHTTP: "h2"}
	opts.TLS = &option.OutboundTLSOptions{ServerName: "new.example"}
	// No deprecation manager in this context, so Report is a no-op either way;
	// what matters is that resolution succeeds and changes nothing.
	if err := resolveLegacyOptions(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if opts.VHTTP != "h2" || opts.TLS.ServerName != "new.example" {
		t.Errorf("new-shape config must pass through untouched: %+v", opts)
	}
}

type tlsWarnRecorder struct{ lines []string }

func (r *tlsWarnRecorder) WarnContext(_ context.Context, args ...any) {
	for _, arg := range args {
		if line, ok := arg.(string); ok {
			r.lines = append(r.lines, line)
		}
	}
}

// TestWarnUnsupportedTLSOptions: every `tls` key masque does not apply is
// named, all of them in one line; a disabled block stays silent.
func TestWarnUnsupportedTLSOptions(t *testing.T) {
	t.Parallel()
	enabledUTLS := &option.OutboundUTLSOptions{Enabled: true}
	for _, test := range []struct {
		name      string
		transport string
		options   *option.OutboundTLSOptions
		want      string
	}{
		{"nil block", "h2", nil, ""},
		{"alpn", "h2", &option.OutboundTLSOptions{ALPN: badoption.Listable[string]{"h2"}}, "masque: ignored in `tls`: `alpn` (ALPN follows `vhttp`)"},
		{"utls", "h2", &option.OutboundTLSOptions{UTLS: enabledUTLS}, "masque: ignored in `tls`: `utls` (not supported for masque)"},
		{"utls on h3", "h3", &option.OutboundTLSOptions{UTLS: enabledUTLS}, "masque: ignored in `tls`: `utls` (not supported for masque)"},
		{"utls disabled", "h2", &option.OutboundTLSOptions{UTLS: &option.OutboundUTLSOptions{Fingerprint: "chrome"}}, ""},
		{"reality", "auto", &option.OutboundTLSOptions{Reality: &option.OutboundRealityOptions{Enabled: true}}, "masque: ignored in `tls`: `reality` (not supported for masque)"},
		{"ech", "h2", &option.OutboundTLSOptions{ECH: &option.OutboundECHOptions{Enabled: true}}, "masque: ignored in `tls`: `ech` (not supported for masque)"},
		{"engine", "h2", &option.OutboundTLSOptions{Engine: "apple"}, "masque: ignored in `tls`: `engine` (not supported for masque)"},
		{"go engine", "h2", &option.OutboundTLSOptions{Engine: "go"}, ""},
		{"ktls", "h2", &option.OutboundTLSOptions{KernelRx: true}, "masque: ignored in `tls`: `kernel_rx` (not supported for masque)"},
		{"fragment on h3", "h3", &option.OutboundTLSOptions{Fragment: C.TLSFragmentSegment}, "masque: ignored in `tls`: fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP)"},
		{"fragment on h2", "h2", &option.OutboundTLSOptions{Fragment: C.TLSFragmentSegment}, ""},
		{
			"everything at once", "h3",
			&option.OutboundTLSOptions{
				ALPN:     badoption.Listable[string]{"h2"},
				Engine:   "windows",
				ECH:      &option.OutboundECHOptions{Enabled: true},
				UTLS:     enabledUTLS,
				Reality:  &option.OutboundRealityOptions{Enabled: true},
				KernelTx: true,
				KernelRx: true,
				Fragment: C.TLSFragmentSegment,
			},
			"masque: ignored in `tls`: `alpn` (ALPN follows `vhttp`); `engine`, `ech`, `utls`, `reality`, `kernel_tx`, `kernel_rx` (not supported for masque); fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP)",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var recorder tlsWarnRecorder
			warnUnsupportedTLSOptions(context.Background(), &recorder, test.transport, test.options)
			if test.want == "" {
				if len(recorder.lines) != 0 {
					t.Fatalf("unexpected warnings: %q", recorder.lines)
				}
				return
			}
			if len(recorder.lines) != 1 || recorder.lines[0] != test.want {
				t.Fatalf("want one line %q, got %q", test.want, recorder.lines)
			}
		})
	}
}

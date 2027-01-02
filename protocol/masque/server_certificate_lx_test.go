package masque

// lx: SPEC 230 — a node of the `standard` profile against an HTTP/3 server of
// its own on loopback: which certificates it takes, and with what SNI.

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

// certificateTestServer accepts CONNECT-IP with a certificate no system store
// knows; its names are example.com and 127.0.0.1.
type certificateTestServer struct {
	port        uint16
	certificate string
	names       chan string // the SNI of every ClientHello
}

func startCertificateTestServer(t *testing.T) *certificateTestServer {
	t.Helper()
	certificates := testServerCertificates(t)
	s := &certificateTestServer{
		certificate: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificates[0].Certificate[0]})),
		names:       make(chan string, 16),
	}
	packetConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.port = uint16(packetConn.LocalAddr().(*net.UDPAddr).Port)
	server := &http3.Server{
		TLSConfig: http3.ConfigureTLSConfig(&tls.Config{
			Certificates: certificates,
			GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
				s.names <- hello.ServerName
				return nil, nil
			},
		}),
		EnableDatagrams: true,
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set(http3.CapsuleProtocolHeader, "?1")
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			<-request.Context().Done()
		}),
	}
	go server.Serve(packetConn)
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return s
}

// warnRecordLogger keeps the warnings of the constructor.
type warnRecordLogger struct {
	log.ContextLogger
	tlsWarnRecorder
}

func (l *warnRecordLogger) WarnContext(ctx context.Context, args ...any) {
	l.tlsWarnRecorder.WarnContext(ctx, args...)
}

func newCertificateTestOutbound(t *testing.T, options option.MASQUEOutboundOptions) (*Outbound, *warnRecordLogger) {
	t.Helper()
	logger := &warnRecordLogger{ContextLogger: discardLogger{}}
	created, err := NewOutbound(context.Background(), nil, logger, "masque-test", options)
	if err != nil {
		t.Fatal("the config must load: ", err)
	}
	return created.(*Outbound), logger
}

// connect opens one tunnel and returns the SNI the server saw.
func (s *certificateTestServer) connect(t *testing.T, tlsOptions *option.OutboundTLSOptions) (string, error) {
	t.Helper()
	options := standardOptions("h3", connectBoundTestURI)
	options.ServerPort = s.port
	options.TLS = tlsOptions
	o, _ := newCertificateTestOutbound(t, options)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	closer, ipConn, err := o.connectH3Once(ctx, 0)
	if err == nil {
		_ = ipConn.Close()
		_ = closer.Close()
	}
	select {
	case name := <-s.names:
		return name, err
	default:
		return "no ClientHello", err
	}
}

func TestLxStandardServerCertificate(t *testing.T) {
	t.Parallel()
	server := startCertificateTestServer(t)
	path := filepath.Join(t.TempDir(), "server.pem")
	if err := os.WriteFile(path, []byte(server.certificate), 0o600); err != nil {
		t.Fatal(err)
	}
	certificate := badoption.Listable[string](strings.Split(strings.TrimSpace(server.certificate), "\n"))
	for _, test := range []struct {
		name    string
		options option.OutboundTLSOptions
		refused bool
	}{
		{"certificate", option.OutboundTLSOptions{ServerName: "example.com", Certificate: certificate}, false},
		{"certificate_path", option.OutboundTLSOptions{ServerName: "example.com", CertificatePath: path}, false},
		{"certificate of another name", option.OutboundTLSOptions{ServerName: "other.test", Certificate: certificate}, true},
		{"unknown certificate", option.OutboundTLSOptions{ServerName: "example.com"}, true},
		{"insecure", option.OutboundTLSOptions{ServerName: "example.com", Insecure: true}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			name, err := server.connect(t, &test.options)
			if (err != nil) != test.refused {
				t.Fatalf("refused: %v, want %v", err, test.refused)
			}
			if name != test.options.ServerName {
				t.Fatalf("SNI %q, want %q", name, test.options.ServerName)
			}
		})
	}
}

// Without SNI the certificate is still checked: its chain, and the name from
// `server_name` or else `server`.
func TestLxStandardDisableSNI(t *testing.T) {
	t.Parallel()
	server := startCertificateTestServer(t)
	certificate := badoption.Listable[string]{server.certificate}
	for _, test := range []struct {
		name    string
		options option.OutboundTLSOptions
		refusal string
	}{
		{"name from server_name", option.OutboundTLSOptions{ServerName: "example.com", Certificate: certificate}, ""},
		{"name from server", option.OutboundTLSOptions{Certificate: certificate}, ""},
		{"another name", option.OutboundTLSOptions{ServerName: "other.test", Certificate: certificate}, "other.test"},
		{"unknown certificate", option.OutboundTLSOptions{ServerName: "example.com"}, "x509"},
		{"insecure", option.OutboundTLSOptions{Insecure: true}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.options.DisableSNI = true
			name, err := server.connect(t, &test.options)
			if test.refusal == "" && err != nil {
				t.Fatal(err)
			}
			if test.refusal != "" && (err == nil || !strings.Contains(err.Error(), test.refusal)) {
				t.Fatalf("want a refusal with %q, got %v", test.refusal, err)
			}
			if name != "" {
				t.Fatalf("the ClientHello carries SNI %q", name)
			}
		})
	}
}

// A certificate that cannot be used never stopped the config from loading, and
// it does not now: the node says what it checks the server against.
func TestLxServerCertificateNotApplied(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		options option.OutboundTLSOptions
		want    string
	}{
		{"not a certificate", option.OutboundTLSOptions{Certificate: badoption.Listable[string]{"garbage"}}, "system store"},
		{"no file", option.OutboundTLSOptions{CertificatePath: filepath.Join(t.TempDir(), "none.pem")}, "system store"},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := standardOptions("h3", connectBoundTestURI)
			options.TLS = &test.options
			_, logger := newCertificateTestOutbound(t, options)
			if len(logger.lines) == 0 || !strings.Contains(logger.lines[0], test.want) {
				t.Fatalf("want a warning with %q, got %q", test.want, logger.lines)
			}
		})
	}
	t.Run("cloudflare", func(t *testing.T) {
		var recorder tlsWarnRecorder
		config := &tls.Config{}
		applyServerRootsLx(context.Background(), &recorder, config, true, &option.OutboundTLSOptions{CertificatePath: "any"})
		if len(recorder.lines) != 1 || !strings.Contains(recorder.lines[0], "`public_key`") || config.RootCAs != nil {
			t.Fatalf("got %q", recorder.lines)
		}
	})
}

// Every other key masque does not apply is named in the one warning line, and
// the config loads. On HTTP/2 the shared TLS client applies most of them.
func TestLxIgnoredTLSKeysNamed(t *testing.T) {
	t.Parallel()
	tlsOptions := option.OutboundTLSOptions{
		UTLS:                       &option.OutboundUTLSOptions{Enabled: true},
		ClientCertificate:          badoption.Listable[string]{"certificate"},
		ClientCertificatePath:      "client.pem",
		ClientKey:                  badoption.Listable[string]{"key"},
		ClientKeyPath:              "client.key",
		CertificatePublicKeySHA256: badoption.Listable[[]byte]{make([]byte, 32)},
		MinVersion:                 "1.2",
		MaxVersion:                 "1.3",
		CipherSuites:               badoption.Listable[string]{"TLS_AES_128_GCM_SHA256"},
		CurvePreferences:           badoption.Listable[option.CurvePreference]{option.X25519},
		HandshakeTimeout:           badoption.Duration(time.Second),
		Spoof:                      "example.org",
	}
	everywhere := "masque: ignored in `tls`: `utls`, `client_certificate`, `client_certificate_path`, `client_key`, `client_key_path` (not supported for masque)"
	h3Only := "; `certificate_public_key_sha256`, `min_version`, `max_version`, `cipher_suites`, `curve_preferences`, `handshake_timeout`, `spoof` (not applied on `vhttp: h3`)"

	// `auto` is h3 on the standard profile.
	for _, vhttp := range []string{"h3", "auto", ""} {
		options := standardOptions(vhttp, connectBoundTestURI)
		options.TLS = &tlsOptions
		_, logger := newCertificateTestOutbound(t, options)
		if len(logger.lines) != 1 || logger.lines[0] != everywhere+h3Only {
			t.Fatalf("vhttp %q: got %q", vhttp, logger.lines)
		}
	}
	for _, transport := range []string{"h2", "auto"} {
		var recorder tlsWarnRecorder
		warnUnsupportedTLSOptions(context.Background(), &recorder, transport, &tlsOptions)
		if len(recorder.lines) != 1 || recorder.lines[0] != everywhere {
			t.Fatalf("%s: got %q", transport, recorder.lines)
		}
	}
}

package v2rayxhttp

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2/hpack"
)

// SPECS/TASKS/213-XHTTP_PADDING_X — the default padding is a run of 'X', as Xray's
// GeneratePadding makes it, in a URL with the base path. An Xray server checks the
// length only, but there are servers that answer 400 to any other byte.

// newPaddingClient builds a Client through NewClient with 250 bytes of padding.
func newPaddingClient(t *testing.T, options option.V2RayXHTTPOptions) *Client {
	t.Helper()
	options.Host = "example.com"
	options.XPaddingBytes = "250"
	transport, err := NewClient(context.Background(), N.SystemDialer, M.ParseSocksaddr("127.0.0.1:80"), options, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { transport.Close() })
	return transport.(*Client)
}

const (
	paddingTestSession = "5e551011-aaaa"
	paddingTestSeq     = "7391"
)

// TestDefaultPaddingWireForm compares the padding read back from the bytes of an
// HTTP/1.1 request and from an HTTP/2 HEADERS frame with the whole value Xray sends:
// scheme, host, the normalized base path and the padding as the only query.
func TestDefaultPaddingWireForm(t *testing.T) {
	wantQuery := "?x_padding=" + strings.Repeat("X", 250)
	for _, testCase := range []struct {
		name, method, sessionID, seqStr string
		options                         option.V2RayXHTTPOptions
		header, want                    string
	}{
		{"stream-one", http.MethodPost, "", "", option.V2RayXHTTPOptions{Mode: modeStreamOne, Path: "/xhttp"}, "referer", "http://example.com/xhttp/"},
		{"stream-up upload", http.MethodPost, paddingTestSession, "", option.V2RayXHTTPOptions{Mode: modeStreamUp, Path: "/xhttp"}, "referer", "http://example.com/xhttp/"},
		{"packet-up upload", http.MethodPost, paddingTestSession, paddingTestSeq, option.V2RayXHTTPOptions{Mode: modePacketUp, Path: "/xhttp/"}, "referer", "http://example.com/xhttp/"},
		{"download", http.MethodGet, paddingTestSession, "", option.V2RayXHTTPOptions{Mode: modePacketUp, Path: "/xhttp"}, "referer", "http://example.com/xhttp/"},
		{"root path with a query", http.MethodPost, paddingTestSession, paddingTestSeq, option.V2RayXHTTPOptions{Mode: modePacketUp, Path: "/?proxyip=1.2.3.4"}, "referer", "http://example.com/"},
		{"nothing in the path", http.MethodPost, paddingTestSession, paddingTestSeq, option.V2RayXHTTPOptions{
			Mode: modePacketUp, Path: "/xhttp", SessionPlacement: placementHeader, SeqPlacement: placementQuery,
		}, "referer", "http://example.com/xhttp"},
		// Without the obfs mode the other x_padding_* keys have no effect.
		{"obfs keys without the obfs mode", http.MethodPost, paddingTestSession, "", option.V2RayXHTTPOptions{
			Mode: modeStreamUp, Path: "/xhttp", XPaddingMethod: methodTokenish,
			XPaddingPlacement: placementHeader, XPaddingKey: "other", XPaddingHeader: "X-Other",
		}, "referer", "http://example.com/xhttp/"},
		{"obfs, queryInHeader", http.MethodPost, paddingTestSession, paddingTestSeq, option.V2RayXHTTPOptions{
			Mode: modePacketUp, Path: "/xhttp", XPaddingObfsMode: true,
		}, "x-padding", "http://example.com/xhttp/"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			client := newPaddingClient(t, testCase.options)
			for version, wireHeaders := range map[string]func(*testing.T, *http.Request) map[string][]string{
				"HTTP/1.1": http1WireHeaders, "HTTP/2": http2WireHeaders,
			} {
				request := client.newRequest(context.Background(), testCase.method, testCase.sessionID, testCase.seqStr, nil)
				if request.URL.Query().Has("x_padding") {
					t.Errorf("%s: padding in the request query: %q", version, request.URL.RawQuery)
				}
				seen := wireHeaders(t, request)
				if values := seen[testCase.header]; len(values) != 1 || values[0] != testCase.want+wantQuery {
					t.Errorf("%s: %s = %q, want %q", version, testCase.header, values, testCase.want+wantQuery)
				}
				for _, name := range []string{"referer", "x-padding", "x-other", "cookie"} {
					if name != testCase.header && len(seen[name]) != 0 {
						t.Errorf("%s: unexpected header %s: %q", version, name, seen[name])
					}
				}
			}
		})
	}
	// HPACK and QPACK share the Huffman table; a filler that compresses would
	// arrive shorter than x_padding_bytes asks for.
	if got := hpack.HuffmanEncodeLength(strings.Repeat("X", 250)); got != 250 {
		t.Fatalf("Huffman length of the padding = %d, want 250", got)
	}
}

// TestPaddingURLWithoutSession: the session id and the seq stay in the request path
// and do not get into the URL that carries the padding, as in Xray.
func TestPaddingURLWithoutSession(t *testing.T) {
	for _, obfs := range []bool{false, true} {
		client := newPaddingClient(t, option.V2RayXHTTPOptions{Mode: modePacketUp, Path: "/xhttp", XPaddingObfsMode: obfs})
		header := "Referer"
		if obfs {
			header = "X-Padding"
		}
		for _, seqStr := range []string{"", paddingTestSeq} {
			request := client.newRequest(context.Background(), http.MethodPost, paddingTestSession, seqStr, nil)
			wantPath := "/xhttp/" + paddingTestSession
			if seqStr != "" {
				wantPath += "/" + seqStr
			}
			if request.URL.Path != wantPath {
				t.Errorf("request path = %q, want %q", request.URL.Path, wantPath)
			}
			value := request.Header.Get(header)
			if value == "" || strings.Contains(value, paddingTestSession) || strings.Contains(value, paddingTestSeq) {
				t.Errorf("%s = %q, want a URL without the session id and the seq", header, value)
			}
		}
	}
}

// TestPaddingBesideSessionPlacement: the padding and the session metadata share the
// query or the cookies, next to the query of the configured path.
func TestPaddingBesideSessionPlacement(t *testing.T) {
	for _, padding := range []string{placementQuery, placementCookie} {
		for _, session := range []string{placementQuery, placementCookie, placementPath} {
			t.Run("padding "+padding+", session "+session, func(t *testing.T) {
				client := newPaddingClient(t, option.V2RayXHTTPOptions{
					Mode: modePacketUp, Path: "/xhttp?x=1", XPaddingObfsMode: true, XPaddingPlacement: padding,
					SessionPlacement: session, SeqPlacement: session,
				})
				request := client.newRequest(context.Background(), http.MethodPost, paddingTestSession, paddingTestSeq, nil)
				read := func(placement, key string) string {
					if placement == placementQuery {
						return request.URL.Query().Get(key)
					}
					cookie, err := request.Cookie(key)
					if err != nil {
						return ""
					}
					return cookie.Value
				}
				if got := read(padding, "x_padding"); got != strings.Repeat("X", 250) {
					t.Errorf("padding = %q", got)
				}
				wantPath := "/xhttp"
				if session == placementPath {
					wantPath = "/xhttp/" + paddingTestSession + "/" + paddingTestSeq
				} else {
					if got := read(session, "x_session"); got != paddingTestSession {
						t.Errorf("session = %q", got)
					}
					if got := read(session, "x_seq"); got != paddingTestSeq {
						t.Errorf("seq = %q", got)
					}
				}
				if request.URL.Path != wantPath {
					t.Errorf("path = %q, want %q", request.URL.Path, wantPath)
				}
				if got := request.URL.Query().Get("x"); got != "1" {
					t.Errorf("configured query lost: %q", request.URL.RawQuery)
				}
			})
		}
	}
}

// strictPaddingHandler is an XHTTP server stand-in that answers 400 to any request
// whose Referer padding is not 100–1000 bytes of 'X', and echoes the uplink into
// the downlink in every mode.
type strictPaddingHandler struct {
	access   sync.Mutex
	sessions map[string]chan []byte
	accepted int
	refused  int
}

func (h *strictPaddingHandler) session(id string) chan []byte {
	h.access.Lock()
	defer h.access.Unlock()
	if h.sessions == nil {
		h.sessions = make(map[string]chan []byte)
	}
	if h.sessions[id] == nil {
		h.sessions[id] = make(chan []byte, 16)
	}
	return h.sessions[id]
}

func (h *strictPaddingHandler) counts() (accepted int, refused int) {
	h.access.Lock()
	defer h.access.Unlock()
	return h.accepted, h.refused
}

func (h *strictPaddingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var pad string
	if referer, err := url.Parse(r.Header.Get("Referer")); err == nil {
		pad = referer.Query().Get("x_padding")
	}
	valid := len(pad) >= 100 && len(pad) <= 1000 && strings.Trim(pad, "X") == ""
	h.access.Lock()
	if valid {
		h.accepted++
	} else {
		h.refused++
	}
	h.access.Unlock()
	if !valid {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id, seq, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/xhttp/"), "/")
	switch {
	case r.Method == http.MethodGet:
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for {
			select {
			case data := <-h.session(id):
				w.Write(data)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	case seq != "": // packet-up
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		h.session(id) <- data
		w.WriteHeader(http.StatusOK)
	default: // stream-one without an id, stream-up with one
		http.NewResponseController(w).EnableFullDuplex() // HTTP/1.1 only
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		buffer := make([]byte, 1024)
		for {
			n, err := r.Body.Read(buffer)
			if n > 0 && id == "" {
				w.Write(buffer[:n])
				w.(http.Flusher).Flush()
			} else if n > 0 {
				h.session(id) <- append([]byte(nil), buffer[:n]...)
			}
			if err != nil {
				return
			}
		}
	}
}

// checkStrictPadding exchanges data in every mode with a server that runs handler.
func checkStrictPadding(t *testing.T, handler *strictPaddingHandler, address net.Addr, version httpVersion, tlsConfig func() tls.Config) {
	t.Helper()
	for _, mode := range []string{modeAuto, modePacketUp, modeStreamUp, modeStreamOne} {
		t.Run(mode, func(t *testing.T) {
			acceptedBefore, refusedBefore := handler.counts()
			transport, err := NewClient(context.Background(), N.SystemDialer, M.SocksaddrFromNet(address), option.V2RayXHTTPOptions{
				Mode: mode, Path: "/xhttp",
			}, tlsConfig())
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			if got := transport.(*Client).httpVersion; got != version {
				t.Fatalf("HTTP version = %s, want %s", got, version)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			conn, err := transport.DialContext(ctx)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer conn.Close()
			if _, err := conn.Write([]byte("ping")); err != nil {
				t.Fatalf("write: %v", err)
			}
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			answer := make([]byte, 4)
			if _, err := io.ReadFull(conn, answer); err != nil || string(answer) != "ping" {
				t.Fatalf("answer = %q, %v", answer, err)
			}
			accepted, refused := handler.counts()
			if accepted == acceptedBefore || refused != refusedBefore {
				t.Fatalf("server accepted %d and refused %d requests", accepted-acceptedBefore, refused-refusedBefore)
			}
		})
	}
}

func strictPaddingTLS(t *testing.T, alpn string) tls.Config {
	t.Helper()
	config, err := tls.NewClient(context.Background(), log.NewNOPFactory().Logger(), "example.com", option.OutboundTLSOptions{
		Enabled: true, ServerName: "example.com", Insecure: true, ALPN: []string{alpn},
	})
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func TestStrictPaddingServerHTTP1(t *testing.T) {
	handler := new(strictPaddingHandler)
	server := httptest.NewServer(handler)
	defer server.Close()
	checkStrictPadding(t, handler, server.Listener.Addr(), httpVersion11, func() tls.Config { return nil })
}

func TestStrictPaddingServerHTTP2(t *testing.T) {
	handler := new(strictPaddingHandler)
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	checkStrictPadding(t, handler, server.Listener.Addr(), httpVersion2, func() tls.Config { return strictPaddingTLS(t, "h2") })
}

// TestStrictPaddingServerRefusesOthers keeps the stand-in itself strict: the fillers
// that were refused in the field, and a run of 'X' of a wrong length.
func TestStrictPaddingServerRefusesOthers(t *testing.T) {
	for pad, want := range map[string]int{
		strings.Repeat("0", 250):       http.StatusBadRequest,
		strings.Repeat("1", 250):       http.StatusBadRequest,
		strings.Repeat("a", 250):       http.StatusBadRequest,
		strings.Repeat("X", 99):        http.StatusBadRequest,
		"":                             http.StatusBadRequest,
		strings.Repeat("X", 250):       http.StatusOK,
		strings.Repeat("X", 249) + "0": http.StatusBadRequest,
	} {
		request := httptest.NewRequest(http.MethodPost, "/xhttp/sid/0", strings.NewReader("x"))
		request.Header.Set("Referer", "http://example.com/xhttp/?x_padding="+pad)
		recorder := httptest.NewRecorder()
		new(strictPaddingHandler).ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Errorf("padding %q: status %d, want %d", pad, recorder.Code, want)
		}
	}
}

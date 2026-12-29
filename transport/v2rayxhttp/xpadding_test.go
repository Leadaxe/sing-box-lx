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
// GeneratePadding makes it. An Xray server checks the length only, but there are
// servers that answer 400 to any other byte.

// TestDefaultPaddingWireForm reads the padding back from the bytes of an HTTP/1.1
// request and from an HTTP/2 HEADERS frame. The stream-one Referer equals Xray's as a
// whole; with a session the path in it carries the session id, which Xray leaves
// out, so there only the query is compared.
func TestDefaultPaddingWireForm(t *testing.T) {
	const length = 250
	wantQuery := "x_padding=" + strings.Repeat("X", length)
	for _, testCase := range []struct {
		name, mode, method, sessionID, seqStr string
		wantReferer                           string
	}{
		{"stream-one", modeStreamOne, http.MethodPost, "", "", "http://example.com/xhttp/?" + wantQuery},
		{"stream-up upload", modeStreamUp, http.MethodPost, "sid", "", ""},
		{"packet-up upload", modePacketUp, http.MethodPost, "sid", "3", ""},
		{"download", modePacketUp, http.MethodGet, "sid", "", ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			transport, err := NewClient(context.Background(), N.SystemDialer, M.ParseSocksaddr("127.0.0.1:80"), option.V2RayXHTTPOptions{
				Mode: testCase.mode, Path: "/xhttp", Host: "example.com", XPaddingBytes: "250",
				// Without the obfs mode these have no effect.
				XPaddingMethod: methodTokenish, XPaddingPlacement: placementHeader,
				XPaddingKey: "other", XPaddingHeader: "X-Other",
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			client := transport.(*Client)
			for version, wireHeaders := range map[string]func(*testing.T, *http.Request) map[string][]string{
				"HTTP/1.1": http1WireHeaders, "HTTP/2": http2WireHeaders,
			} {
				request := client.newRequest(context.Background(), testCase.method, testCase.sessionID, testCase.seqStr, nil)
				if request.URL.RawQuery != "" {
					t.Errorf("%s: padding in the request query: %q", version, request.URL.RawQuery)
				}
				seen := wireHeaders(t, request)
				if len(seen["referer"]) != 1 {
					t.Fatalf("%s: Referer = %q", version, seen["referer"])
				}
				referer := seen["referer"][0]
				if testCase.wantReferer != "" && referer != testCase.wantReferer {
					t.Errorf("%s: Referer = %q, want %q", version, referer, testCase.wantReferer)
				}
				parsed, err := url.Parse(referer)
				if err != nil {
					t.Fatal(err)
				}
				if parsed.RawQuery != wantQuery {
					t.Errorf("%s: Referer query = %q, want %q", version, parsed.RawQuery, wantQuery)
				}
				for _, name := range []string{"x-padding", "x-other", "cookie"} {
					if len(seen[name]) != 0 {
						t.Errorf("%s: unexpected header %s: %q", version, name, seen[name])
					}
				}
			}
		})
	}
	// HPACK and QPACK share the Huffman table; a filler that compresses would
	// arrive shorter than x_padding_bytes asks for.
	if got := hpack.HuffmanEncodeLength(strings.Repeat("X", length)); got != length {
		t.Fatalf("Huffman length of the padding = %d, want %d", got, length)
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

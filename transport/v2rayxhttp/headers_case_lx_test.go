package v2rayxhttp

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

func headerCaseRequest(t *testing.T, host string, headers badoption.HTTPHeader) *http.Request {
	t.Helper()
	transport, err := NewClient(context.Background(), N.SystemDialer, M.ParseSocksaddr("127.0.0.1:80"), option.V2RayXHTTPOptions{
		Mode: modeStreamOne, Path: "/xhttp", Host: host, Headers: headers,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { transport.Close() })
	client := transport.(*Client)
	request, err := client.newRequest(context.Background(), http.MethodPost, "", "", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	client.applyGRPCHeader(request)
	return request
}

// http1WireHeaders returns every header line of the HTTP/1.1 request, by
// lowercased name.
func http1WireHeaders(t *testing.T, request *http.Request) map[string][]string {
	t.Helper()
	var buffer bytes.Buffer
	if err := request.Write(&buffer); err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(buffer.String(), "\r\n\r\n")
	seen := make(map[string][]string)
	for _, line := range strings.Split(head, "\r\n")[1:] {
		name, value, _ := strings.Cut(line, ": ")
		seen[strings.ToLower(name)] = append(seen[strings.ToLower(name)], value)
	}
	return seen
}

// http2WireHeaders returns every header field of the HTTP/2 HEADERS frame, with
// :authority under "host".
func http2WireHeaders(t *testing.T, request *http.Request) map[string][]string {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	go func() {
		conn, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(clientConn)
		if err == nil {
			conn.RoundTrip(request)
		}
	}()
	if _, err := io.ReadFull(serverConn, make([]byte, len(http2.ClientPreface))); err != nil {
		t.Fatal(err)
	}
	framer := http2.NewFramer(io.Discard, serverConn)
	framer.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	for {
		frame, err := framer.ReadFrame()
		if err != nil {
			t.Fatal(err)
		}
		meta, loaded := frame.(*http2.MetaHeadersFrame)
		if !loaded {
			continue
		}
		seen := make(map[string][]string)
		for _, field := range meta.Fields {
			name := field.Name
			if name == ":authority" {
				name = "host"
			}
			seen[name] = append(seen[name], field.Value)
		}
		return seen
	}
}

// SPEC 142 §5 — names in `headers` are matched without regard to case: a
// configured value replaces the substituted one, and every name the client
// writes itself goes out once.
func TestHeaderNamesCaseInsensitive(t *testing.T) {
	const address = "127.0.0.1:80"
	for _, testCase := range []struct {
		name    string
		host    string
		headers badoption.HTTPHeader
		want    map[string]string
	}{
		{"lowercase user-agent", "", badoption.HTTPHeader{"user-agent": {"Happ/1.0"}},
			map[string]string{"user-agent": "Happ/1.0", "sec-fetch-mode": "", "host": address}},
		{"mixed-case user-agent", "", badoption.HTTPHeader{"USER-agent": {"Happ/1.0"}},
			map[string]string{"user-agent": "Happ/1.0"}},
		{"lowercase chrome", "", badoption.HTTPHeader{"user-agent": {"chrome"}, "accept": {"text/html"}, "sec-ch-ua": {"mine"}, "dnt": {"0"}, "cache-control": {"max-age=0"}},
			map[string]string{"accept": "text/html", "sec-ch-ua": "mine", "dnt": "0", "cache-control": "max-age=0", "pragma": "no-cache"}},
		{"defaults kept without user-agent", "", badoption.HTTPHeader{"accept-language": {"de"}, "x-foo": {"bar"}},
			map[string]string{"accept-language": "de", "x-foo": "bar", "sec-fetch-mode": "cors"}},
		{"written by the client", "", badoption.HTTPHeader{"content-type": {"text/plain"}, "referer": {"https://example.org/"}},
			map[string]string{"content-type": "application/grpc"}},
		{"host in headers", "", badoption.HTTPHeader{"host": {"cdn.example.com"}},
			map[string]string{"host": "cdn.example.com"}},
		{"canonical host in headers", "", badoption.HTTPHeader{"Host": {"cdn.example.com"}},
			map[string]string{"host": "cdn.example.com"}},
		{"host field wins", "option.example.com", badoption.HTTPHeader{"host": {"cdn.example.com"}},
			map[string]string{"host": "option.example.com"}},
		{"no headers", "", nil,
			map[string]string{"host": address, "sec-fetch-mode": "cors", "accept": "*/*"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			for version, wireHeaders := range map[string]func(*testing.T, *http.Request) map[string][]string{
				"HTTP/1.1": http1WireHeaders, "HTTP/2": http2WireHeaders,
			} {
				seen := wireHeaders(t, headerCaseRequest(t, testCase.host, testCase.headers))
				for name, values := range seen {
					if len(values) != 1 {
						t.Errorf("%s: %s sent %d times: %q", version, name, len(values), values)
					}
				}
				for name, want := range testCase.want {
					if got := strings.Join(seen[name], "|"); got != want {
						t.Errorf("%s: %s = %q, want %q", version, name, got, want)
					}
				}
			}
		})
	}
}

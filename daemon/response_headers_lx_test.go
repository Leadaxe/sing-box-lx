//go:build with_lx_command

package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func pairsString(pairs []*HttpHeaderPair) string {
	var builder strings.Builder
	for _, pair := range pairs {
		builder.WriteString(pair.Key)
		builder.WriteString("=")
		builder.WriteString(pair.Value)
		builder.WriteString(";")
	}
	return builder.String()
}

func headerValue(pairs []*HttpHeaderPair, key string) string {
	for _, pair := range pairs {
		if strings.EqualFold(pair.Key, key) {
			return pair.Value
		}
	}
	return ""
}

// SPEC 058 §2.4: names sorted, repeats of one name as separate pairs in arrival order.
func TestResponseHeaderPairs_OrderAndRepeats_LX(t *testing.T) {
	header := http.Header{}
	header.Add("X-Zeta", "z")
	header.Add("Set-Cookie", "b=2")
	header.Add("Set-Cookie", "a=1")
	header.Add("Cf-Ray", "r")
	got := pairsString(responseHeaderPairs(header))
	want := "Cf-Ray=r;Set-Cookie=b=2;Set-Cookie=a=1;X-Zeta=z;"
	if got != want {
		t.Fatalf("pairs = %q, want %q", got, want)
	}
}

// Pairs are kept whole: the first one that does not fit ends the list, and once the
// budget is spent nothing smaller sneaks in after it.
func TestHeaderBudget_DropsWholePairs_LX(t *testing.T) {
	big := strings.Repeat("v", responseHeadersBudget-10)
	budget := newHeaderBudget()
	first := budget.take([]*HttpHeaderPair{{Key: "A", Value: big}, {Key: "B", Value: strings.Repeat("w", 20)}, {Key: "C", Value: "c"}})
	if len(first) != 1 || first[0].Key != "A" {
		t.Fatalf("kept = %q, want only A", pairsString(first))
	}
	if !budget.truncated {
		t.Fatal("truncated must be set")
	}
	if rest := budget.take([]*HttpHeaderPair{{Key: "D", Value: "d"}}); len(rest) != 0 {
		t.Fatalf("after the cut nothing may be added, got %q", pairsString(rest))
	}

	exact := newHeaderBudget()
	exact.take([]*HttpHeaderPair{{Key: "A", Value: strings.Repeat("v", responseHeadersBudget-1)}})
	if exact.truncated {
		t.Fatal("headers exactly at the budget are not truncated")
	}
}

func TestGetURLViaOutbound_ResponseHeaders_LX(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Add("Set-Cookie", "first=1")
		writer.Header().Add("Set-Cookie", "second=2")
		writer.Header().Set("Server", "probe")
		writer.Write([]byte("ok"))
	}))
	defer server.Close()

	response, err := newProbeService(&probeDialer{}).GetURLViaOutbound(context.Background(), &GetURLViaOutboundRequest{OutboundTag: "node", Link: server.URL})
	if err != nil || response.Error != "" {
		t.Fatalf("err = %v, response.error = %q", err, response.Error)
	}
	if headerValue(response.ResponseHeaders, "server") != "probe" {
		t.Fatalf("Server missing: %q", pairsString(response.ResponseHeaders))
	}
	if !strings.Contains(pairsString(response.ResponseHeaders), "Set-Cookie=first=1;Set-Cookie=second=2;") {
		t.Fatalf("repeats must be separate pairs in arrival order: %q", pairsString(response.ResponseHeaders))
	}
	if response.HeadersTruncated || len(response.Redirects) != 0 {
		t.Fatalf("truncated = %v, redirects = %d", response.HeadersTruncated, len(response.Redirects))
	}
}

// Redirects are followed as before and every hop is reported in order with its
// status, Location, address and headers; the final response is the last hop's target.
func TestGetURLViaOutbound_RedirectChain_LX(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/a":
			writer.Header().Set("Server", "hop-a")
			http.Redirect(writer, request, "/b", http.StatusMovedPermanently)
		case "/b":
			writer.Header().Set("Server", "hop-b")
			http.Redirect(writer, request, "/final", http.StatusFound)
		default:
			writer.Header().Set("Server", "final")
			writer.Write([]byte("done"))
		}
	}))
	defer server.Close()

	response, err := newProbeService(&probeDialer{}).GetURLViaOutbound(context.Background(), &GetURLViaOutboundRequest{OutboundTag: "node", Link: server.URL + "/a"})
	if err != nil || response.Error != "" {
		t.Fatalf("err = %v, response.error = %q", err, response.Error)
	}
	if response.HttpStatus != http.StatusOK || string(response.Body) != "done" {
		t.Fatalf("final = %d %q", response.HttpStatus, response.Body)
	}
	if headerValue(response.ResponseHeaders, "Server") != "final" {
		t.Fatalf("final headers = %q", pairsString(response.ResponseHeaders))
	}
	if len(response.Redirects) != 2 {
		t.Fatalf("redirects = %d, want 2", len(response.Redirects))
	}
	for i, want := range []struct {
		link, location, server string
		status                 uint32
	}{
		{server.URL + "/a", "/b", "hop-a", http.StatusMovedPermanently},
		{server.URL + "/b", "/final", "hop-b", http.StatusFound},
	} {
		hop := response.Redirects[i]
		if hop.Link != want.link || hop.Location != want.location || hop.HttpStatus != want.status {
			t.Fatalf("hop %d = %s %d -> %s, want %s %d -> %s", i, hop.Link, hop.HttpStatus, hop.Location, want.link, want.status, want.location)
		}
		if headerValue(hop.ResponseHeaders, "Server") != want.server {
			t.Fatalf("hop %d headers = %q", i, pairsString(hop.ResponseHeaders))
		}
		if hop.RemoteAddr == "" {
			t.Fatalf("hop %d has no remote address", i)
		}
	}
}

// The final response takes the budget first: hop headers are dropped, hops stay.
func TestGetURLViaOutbound_RedirectBudgetDropsHopHeadersFirst_LX(t *testing.T) {
	big := strings.Repeat("f", responseHeadersBudget-1024)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/a" {
			writer.Header().Set("X-Hop", strings.Repeat("h", 4096))
			http.Redirect(writer, request, "/final", http.StatusFound)
			return
		}
		writer.Header().Set("X-Final", big)
	}))
	defer server.Close()

	response, err := newProbeService(&probeDialer{}).GetURLViaOutbound(context.Background(), &GetURLViaOutboundRequest{OutboundTag: "node", Link: server.URL + "/a"})
	if err != nil || response.Error != "" {
		t.Fatalf("err = %v, response.error = %q", err, response.Error)
	}
	if headerValue(response.ResponseHeaders, "X-Final") != big {
		t.Fatal("the final response must keep its headers")
	}
	if !response.HeadersTruncated {
		t.Fatal("headersTruncated must be set")
	}
	if len(response.Redirects) != 1 {
		t.Fatalf("redirects = %d, want 1", len(response.Redirects))
	}
	hop := response.Redirects[0]
	if hop.HttpStatus != http.StatusFound || hop.Location != "/final" {
		t.Fatalf("hop status and Location must stay: %d %q", hop.HttpStatus, hop.Location)
	}
	if headerValue(hop.ResponseHeaders, "X-Hop") != "" {
		t.Fatal("hop headers must be dropped first")
	}
}

// The connection test does not follow redirects: the 3xx is the answer, with its
// Location among the headers of the result; nothing goes to stage attrs.
func TestStartConnectionTest_ResponseHeaders_LX(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Server", "probe")
		writer.Header().Set("Set-Cookie", "secret=1")
		http.Redirect(writer, request, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()

	stream := newRecordingStream(context.Background())
	err := newProbeService(&probeDialer{}).StartConnectionTest(&ConnectionTestRequest{Link: server.URL, OutboundTag: "node"}, stream)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	result := stream.result()
	if result == nil || result.Error != "" {
		t.Fatalf("result = %+v", result)
	}
	if result.HttpStatus != http.StatusFound {
		t.Fatalf("status = %d, want 302 (not followed)", result.HttpStatus)
	}
	if headerValue(result.ResponseHeaders, "Location") != "/elsewhere" || headerValue(result.ResponseHeaders, "Server") != "probe" {
		t.Fatalf("headers = %q", pairsString(result.ResponseHeaders))
	}
	for _, stage := range stream.stages() {
		for _, attr := range stage.Attrs {
			if strings.Contains(attr.Value, "secret=1") {
				t.Fatalf("header leaked into stage %s attr %s", stage.Kind, attr.Key)
			}
		}
	}
}

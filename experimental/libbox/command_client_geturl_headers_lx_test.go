package libbox

import (
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/daemon"
)

// lx: SPEC 058 §2.4 — response headers and the redirect chain cross the bridge
// as the same pairs, in the same order, the core produced.

func TestGetURLResultFromGRPC_Headers_LX(t *testing.T) {
	t.Parallel()
	result := getURLResultFromGRPC(&daemon.GetURLViaOutboundResponse{
		HttpStatus: 200,
		ResponseHeaders: []*daemon.HttpHeaderPair{
			{Key: "Cf-Ray", Value: "abc"},
			{Key: "Set-Cookie", Value: "b=2"},
			{Key: "Set-Cookie", Value: "a=1"},
		},
		HeadersTruncated: true,
		Redirects: []*daemon.GetURLRedirect{{
			Link:            "http://example.org/",
			HttpStatus:      301,
			Location:        "https://www.example.org/",
			RemoteAddr:      "93.184.215.14:80",
			ResponseHeaders: []*daemon.HttpHeaderPair{{Key: "Server", Value: "hop"}},
		}},
	})
	headers := result.Headers()
	var got []string
	for headers.HasNext() {
		header := headers.Next()
		got = append(got, header.Key()+"="+header.Value())
	}
	if want := []string{"Cf-Ray=abc", "Set-Cookie=b=2", "Set-Cookie=a=1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("headers = %v, want %v", got, want)
	}
	if !result.HeadersTruncated() {
		t.Fatal("headersTruncated lost")
	}
	redirects := result.Redirects()
	if redirects.Len() != 1 {
		t.Fatalf("redirects len %d", redirects.Len())
	}
	hop := redirects.Next()
	if hop.Link() != "http://example.org/" || hop.Status() != 301 || hop.Location() != "https://www.example.org/" || hop.RemoteAddr() != "93.184.215.14:80" {
		t.Fatalf("hop: %+v", hop)
	}
	if header := hop.Headers().Next(); header.Key() != "Server" || header.Value() != "hop" {
		t.Fatalf("hop header: %+v", header)
	}

	empty := getURLResultFromGRPC(&daemon.GetURLViaOutboundResponse{HttpStatus: 204})
	if empty.Headers().HasNext() || empty.Redirects().HasNext() || empty.HeadersTruncated() {
		t.Fatal("an answer without headers must yield empty iterators")
	}
}

func TestConnectionTestResultFromGRPC_Headers_LX(t *testing.T) {
	t.Parallel()
	result := connectionTestResultFromGRPC(&daemon.ConnectionTestResult{
		HttpStatus:       302,
		ResponseHeaders:  []*daemon.HttpHeaderPair{{Key: "Location", Value: "/next"}},
		HeadersTruncated: true,
	})
	if header := result.Headers().Next(); header.Key() != "Location" || header.Value() != "/next" || !result.HeadersTruncated() {
		t.Fatalf("result headers: %+v", header)
	}
}

// The new objects stay within what gomobile binds.
func TestGetURLHeadersGomobileSignatures_LX(t *testing.T) {
	t.Parallel()
	allowed := func(kind reflect.Type) bool {
		switch kind.Kind() {
		case reflect.Int32, reflect.Int64, reflect.Bool, reflect.String, reflect.Interface:
			return true
		case reflect.Slice:
			return kind.Elem().Kind() == reflect.Uint8
		case reflect.Pointer:
			return kind.Elem().Kind() == reflect.Struct
		}
		return false
	}
	for _, value := range []any{&GetURLResult{}, &GetURLRedirect{}, &HTTPHeader{}} {
		valueType := reflect.TypeOf(value)
		for i := 0; i < valueType.NumMethod(); i++ {
			method := valueType.Method(i)
			for j := 1; j < method.Type.NumIn(); j++ {
				if !allowed(method.Type.In(j)) {
					t.Errorf("%s.%s takes %s", valueType, method.Name, method.Type.In(j))
				}
			}
			for j := 0; j < method.Type.NumOut(); j++ {
				if !allowed(method.Type.Out(j)) {
					t.Errorf("%s.%s returns %s", valueType, method.Name, method.Type.Out(j))
				}
			}
		}
	}
}

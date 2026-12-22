package trusttunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sagernet/sing/common/auth"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"
)

func TestBasicAuthorization(t *testing.T) {
	for _, testCase := range []struct {
		username, password, expected string
	}{
		{"user", "pass", "Basic dXNlcjpwYXNz"},
		{"ab", "c", "Basic YWI6Yw=="},
		{"abc", "de", "Basic YWJjOmRl"},
		{"u", "pässwörd:x", "Basic dTpww6Rzc3fDtnJkOng="},
	} {
		if got := BasicAuthorization(testCase.username, testCase.password); got != testCase.expected {
			t.Errorf("%s:%s: got %s, want %s", testCase.username, testCase.password, got, testCase.expected)
		}
	}
}

func TestUserTable(t *testing.T) {
	var table userTable
	if _, ok := table.verify(BasicAuthorization("user", "pass")); ok {
		t.Fatal("empty table accepted credentials")
	}
	table.update([]auth.User{{Username: "user", Password: "pass"}, {Username: "other", Password: "x:y"}, {Username: "other", Password: "second"}})
	if user, ok := table.verify(BasicAuthorization("user", "pass")); !ok || user != "user" {
		t.Fatal("valid credentials refused")
	}
	if user, ok := table.verify(BasicAuthorization("other", "x:y")); !ok || user != "other" {
		t.Fatal("password with a colon refused")
	}
	if user, ok := table.verify(BasicAuthorization("other", "second")); !ok || user != "other" {
		t.Fatal("second password of a user refused")
	}
	for _, value := range []string{
		"",
		BasicAuthorization("user", "wrong"),
		BasicAuthorization("user", ""),
		BasicAuthorization("nobody", "pass"),
		"Bearer dXNlcjpwYXNz",
		"Basic !!!",
	} {
		if _, ok := table.verify(value); ok {
			t.Errorf("accepted %q", value)
		}
	}
	table.update(nil)
	if _, ok := table.verify(BasicAuthorization("user", "pass")); ok {
		t.Fatal("cleared table accepted credentials")
	}
}

type recordingLogger struct {
	logger.ContextLogger
	errors []string
}

func (l *recordingLogger) ErrorContext(ctx context.Context, args ...any) {
	l.errors = append(l.errors, F.ToString(args...))
}

// A refusal is logged as an error, as by the http and socks inbounds, and names
// the source, not the credentials.
func TestAuthenticationFailureLog(t *testing.T) {
	recorder := &recordingLogger{ContextLogger: logger.NOP()}
	service, err := NewService(ServiceOptions{
		Logger:  recorder,
		Handler: &testHandler{},
		Users:   []auth.User{{Username: testUsername, Password: testPassword}},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodConnect, "//example.com:443", nil)
	request.RemoteAddr = "192.0.2.7:1234"
	request.Header.Set(headerProxyAuthorization, BasicAuthorization(testUsername, "guess"))
	response := httptest.NewRecorder()
	service.ServeHTTP(response, request)
	if response.Code != http.StatusProxyAuthRequired {
		t.Fatalf("answered %d", response.Code)
	}
	if len(recorder.errors) != 1 {
		t.Fatalf("logged errors %q", recorder.errors)
	}
	if line := recorder.errors[0]; !strings.Contains(line, "192.0.2.7:1234") || strings.Contains(line, "guess") {
		t.Fatalf("logged %q", line)
	}
}

//go:build with_lxd

package lxd

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newTLSLocalClient serves a daemon's operator routes under the identity of
// serverDir and returns a client of the daemon whose state directory is
// clientDir, with the number of requests that reached the server.
func newTLSLocalClient(t *testing.T, serverDir, clientDir string) (*LocalClient, *atomic.Int32) {
	t.Helper()
	serverIdentity, err := loadOrCreateServerIdentity(serverDir, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	control := newTestController(t, &fakeReloader{}, nil)
	control.clients = newTestRegistry(t)
	handler := control.adminHandler("s")
	requests := new(atomic.Int32)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		handler.ServeHTTP(writer, request)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{serverIdentity.tlsCert}, ClientAuth: tls.RequestClientCert}
	server.StartTLS()
	t.Cleanup(server.Close)
	return NewLocalClient(strings.TrimPrefix(server.URL, "https://"), "s", true, clientDir), requests
}

func TestLocalClientKnowsItsDaemon(t *testing.T) {
	stateDir := t.TempDir()
	client, requests := newTLSLocalClient(t, stateDir, stateDir)
	if _, err := client.MintClientCode("label"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Status(); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("%d requests, want 2", requests.Load())
	}
}

// Every command of the client stops before its request when the certificate is
// not the one of the state directory.
func TestLocalClientOtherCertificate(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := loadOrCreateServerIdentity(stateDir, time.Now()); err != nil {
		t.Fatal(err)
	}
	client, requests := newTLSLocalClient(t, t.TempDir(), stateDir)
	for name, call := range map[string]func() error{
		"add":    func() error { _, err := client.MintClientCode("label"); return err },
		"list":   func() error { _, err := client.ListClients(); return err },
		"remove": func() error { return client.RemoveClient("label") },
		"status": func() error { _, err := client.Status(); return err },
	} {
		err := call()
		if err == nil || !strings.Contains(err.Error(), "check which one holds the port") || !strings.Contains(err.Error(), stateDir) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("%d requests were sent", requests.Load())
	}
}

// A caller that waits for the first start gets its answer once the daemon has
// made the certificate.
func TestLocalClientWaitsForCertificate(t *testing.T) {
	serverDir, stateDir := t.TempDir(), t.TempDir()
	client, requests := newTLSLocalClient(t, serverDir, stateDir)
	certPath := filepath.Join(stateDir, serverCertFile)
	if _, err := client.Status(); err == nil || !strings.Contains(err.Error(), "no daemon certificate "+certPath) {
		t.Fatal(err)
	}
	if err := os.WriteFile(certPath, []byte("half a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Status(); err == nil || !strings.Contains(err.Error(), "is damaged") {
		t.Fatal(err)
	}
	if requests.Load() != 0 {
		t.Fatalf("%d requests were sent", requests.Load())
	}
	content, err := os.ReadFile(filepath.Join(serverDir, serverCertFile))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(certPath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Status(); err != nil {
		t.Fatal(err)
	}
}

func TestLocalClientUnreadableCertificate(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a user whom file modes bind")
	}
	stateDir := t.TempDir()
	client, requests := newTLSLocalClient(t, stateDir, stateDir)
	if err := os.Chmod(filepath.Join(stateDir, serverCertFile), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Status(); err == nil || !strings.Contains(err.Error(), "no permission to read") || !strings.Contains(err.Error(), "sudo") {
		t.Fatal(err)
	}
	if requests.Load() != 0 {
		t.Fatalf("%d requests were sent", requests.Load())
	}
}

// `lxd update` asks the daemon it has restarted with the secret that daemon.json
// has by then.
func TestCoreProbeReadsNewSecret(t *testing.T) {
	stateDir := t.TempDir()
	client, _ := newTLSLocalClient(t, stateDir, stateDir)
	config := DaemonConfig{Listen: ListenAddress(strings.TrimPrefix(client.base, "https://")), TLS: true}
	if err := SaveDaemonConfig(stateDir, config); err != nil {
		t.Fatal(err)
	}
	probe, skip := coreProbe(stateDir)
	if probe == nil {
		t.Fatal(skip)
	}
	if _, err := probe(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatal(err)
	}
	config.Secret = "s"
	if err := SaveDaemonConfig(stateDir, config); err != nil {
		t.Fatal(err)
	}
	if _, err := probe(); err != nil {
		t.Fatal(err)
	}
}

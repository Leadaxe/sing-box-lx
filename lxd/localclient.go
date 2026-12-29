//go:build with_lxd

package lxd

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

// LocalClient talks to a running daemon's admin plane over loopback for the
// host's own commands: `client add/list/remove`, install's summary and
// `lxd update`. It presents no client certificate and uses the operator routes,
// which take the Bearer secret from daemon.json.
//
// With TLS the client knows its daemon by server_cert.pem in the state
// directory, the one daemon.json was read from (SPEC 218 §1): a request is
// sent only over a connection whose other end has proved that certificate.
type LocalClient struct {
	base   string
	secret string
	// certPath is the daemon's server_cert.pem; empty without TLS.
	certPath string
	http     *http.Client
}

func NewLocalClient(listen, secret string, useTLS bool, stateDir string) *LocalClient {
	client := &LocalClient{base: "http://" + listen, secret: secret, http: &http.Client{Timeout: 10 * time.Second}}
	if useTLS {
		client.base = "https://" + listen
		client.certPath = filepath.Join(stateDir, serverCertFile)
		client.http.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{
				// The certificate is self-signed and carries no address:
				// verifyDaemon compares it with the file instead of a chain.
				InsecureSkipVerify: true, //nolint:gosec
				VerifyConnection:   client.verifyDaemon,
			},
		}
	}
	return client
}

// daemonCertError: the daemon cannot be recognised by its certificate, and
// the request was not sent.
type daemonCertError struct{ text string }

func (e *daemonCertError) Error() string { return e.text }

// daemonCertificate reads the certificate of this state directory's daemon.
// It is read for every connection: a daemon that starts for the first time
// makes the file while its caller is already waiting for it.
func (c *LocalClient) daemonCertificate() ([]byte, error) {
	content, _, err := readOptional(c.certPath)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return nil, &daemonCertError{"no permission to read the daemon's certificate " + c.certPath + "; run the command as an administrator (sudo) or as the user the daemon runs as"}
	case err != nil:
		return nil, &daemonCertError{"read the daemon's certificate: " + err.Error()}
	case content == "":
		return nil, &daemonCertError{"no daemon certificate " + c.certPath + ": the daemon makes it when it starts; start the service, or pass the --state-dir it runs with"}
	}
	certificate, err := decodeCertPEM([]byte(content))
	if err != nil {
		return nil, &daemonCertError{"the daemon's certificate " + c.certPath + " is damaged; restart the service and see its log"}
	}
	return certificate, nil
}

// verifyDaemon runs inside the TLS handshake, before any request. The
// handshake itself proves that the other end holds the certificate's key.
func (c *LocalClient) verifyDaemon(state tls.ConnectionState) error {
	expected, err := c.daemonCertificate()
	if err != nil {
		return err
	}
	if len(state.PeerCertificates) == 0 || !bytes.Equal(state.PeerCertificates[0].Raw, expected) {
		return &daemonCertError{"the certificate at " + strings.TrimPrefix(c.base, "https://") + " is not " + c.certPath + ": another program or another daemon answers there; check which one holds the port and that --state-dir is the running daemon's (if the certificate file was replaced, restart the service)"}
	}
	return nil
}

// LocalAddress is the address the host's own commands dial: a loopback one
// when the daemon listens on it, because the operator routes answer a loopback
// peer only (requireLoopback). A daemon bound only to LAN addresses is dialed
// at the first of them, and its refusal is the answer.
func LocalAddress(listen ListenConfig) string {
	if address := loopbackAdminAddress(listen); address != "" {
		return address
	}
	return listen.Advertise()
}

func (c *LocalClient) do(method, path string, body any) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(encoded)
	}
	if c.certPath != "" {
		if _, err := c.daemonCertificate(); err != nil {
			return nil, 0, err
		}
	}
	request, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return nil, 0, err
	}
	if c.secret != "" {
		request.Header.Set("Authorization", "Bearer "+c.secret)
	}
	response, err := c.http.Do(request)
	if err != nil {
		var certErr *daemonCertError
		if errors.As(err, &certErr) {
			return nil, 0, certErr
		}
		return nil, 0, E.Cause(err, "reach daemon (is it running?)")
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return data, response.StatusCode, nil
}

func (c *LocalClient) MintClientCode(name string) (string, error) {
	data, status, err := c.do(http.MethodPost, "/admin/client-code", map[string]string{"name": name})
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", E.New("daemon returned ", status, ": ", string(data))
	}
	var out struct {
		Invite string `json:"invite"`
	}
	if err = json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	return out.Invite, nil
}

func (c *LocalClient) ListClients() (string, error) {
	data, status, err := c.do(http.MethodGet, "/admin/clients", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", E.New("daemon returned ", status, ": ", string(data))
	}
	var out struct {
		Clients []trustedClient `json:"clients"`
	}
	if err = json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	if len(out.Clients) == 0 {
		return "no clients registered", nil
	}
	result := fmt.Sprintf("%-20s %-18s %s\n", "NAME", "FINGERPRINT", "ADDED")
	for _, client := range out.Clients {
		fp := client.Fingerprint
		if len(fp) > 16 {
			fp = fp[:16]
		}
		result += fmt.Sprintf("%-20s %-18s %s\n", client.Name, fp, client.AddedAt)
	}
	return result, nil
}

func (c *LocalClient) RemoveClient(nameOrFingerprint string) error {
	data, status, err := c.do(http.MethodPost, "/admin/client-remove", map[string]string{"target": nameOrFingerprint})
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return E.New("no such client")
	}
	if status != http.StatusOK {
		return E.New("daemon returned ", status, ": ", string(data))
	}
	return nil
}

// CoreStatus is /admin/status as `lxd update` reads it: whether the core is
// up inside the daemon, and the last error when it is not.
type CoreStatus struct {
	Status    string `json:"status"` // started | idle | fatal
	LastError string `json:"last_error"`
}

// Status reads /admin/status over the operator path (loopback + secret). A
// non-200 answer is an error carrying the daemon's text, so a wrong secret
// (401) is distinguishable from an unreachable daemon.
func (c *LocalClient) Status() (CoreStatus, error) {
	data, status, err := c.do(http.MethodGet, "/admin/status", nil)
	if err != nil {
		return CoreStatus{}, err
	}
	if status != http.StatusOK {
		return CoreStatus{}, E.New("daemon returned ", status, ": ", strings.TrimSpace(string(data)))
	}
	var out CoreStatus
	if err := json.Unmarshal(data, &out); err != nil {
		return CoreStatus{}, E.Cause(err, "decode /admin/status")
	}
	return out, nil
}

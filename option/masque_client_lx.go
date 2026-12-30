package option

// lx: SPEC 110 — the short form of a Cloudflare WARP node on the masque-client
// endpoint: `profile: cloudflare` with the keys of the WARP registration. It is
// expanded into the upstream keys before the box creates anything
// (applyLXOptions), so nothing below the pre-pass knows about the profile.

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"strings"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
)

// MASQUEProfileCloudflare is the only value of `profile` of masque-client.
const MASQUEProfileCloudflare = "cloudflare"

// MASQUEClientLXOptions is the fork's part of the masque-client endpoint,
// embedded into its upstream options.
type MASQUEClientLXOptions struct {
	// Profile fills in what Cloudflare WARP needs and the config leaves unset.
	// Empty means no profile: upstream behaviour.
	Profile string `json:"profile,omitempty" enum:"cloudflare"`
	// PrivateKey is the WARP registration key (base64 of the DER EC private
	// key): the self-signed client certificate is issued from it at load.
	PrivateKey string `json:"private_key,omitempty"`
	// PublicKey is the key of the WARP server (base64 of the DER PKIX public
	// key): the server is authenticated by it.
	PublicKey string `json:"public_key,omitempty"`
	// HandshakeDetour is the tag of the node the tunnel's connection is opened
	// through before it moves to the direct line (SPEC 204). It needs the
	// profile and, unlike the keys above, stays in the expanded options.
	HandshakeDetour string `json:"handshake_detour,omitempty" reference:"outbound"`
	// HandshakeDetourWarmup is the handshake on the direct line before that move
	// (SPEC 204, O17): by turns, always or never. Without handshake_detour it
	// means nothing. It stays in the expanded options too.
	HandshakeDetourWarmup *HandshakeDetourWarmup `json:"handshake_detour_warmup,omitempty"`
	// MTUByProfile marks an mtu filled in by the profile (SPEC 196): the
	// alignment (SPEC 120) treats it as a default, not as a written value.
	MTUByProfile bool `json:"-"`
	// WARP marks a node expanded from `profile: cloudflare`: its server is WARP,
	// and its refusals are read as such (SPEC 110 §15, G13). The same keys
	// written in full do not set it.
	WARP bool `json:"-"`
}

// What the profile fills in.
const (
	warpProtocol         = "cf-connect-ip"
	warpHTTP2ConnectMode = "plain"
	// The server is authenticated by its key and serves the tunnel under any
	// name; its own name is what DPI matches on (SPEC 021).
	warpServerName = "www.cloudflare.com"
	// The certificate is issued once, at load, and the process lives for
	// months; WARP accepts a long-lived one.
	warpClientCertificateLifetime = 10 * 365 * 24 * time.Hour
	// The period of the masque outbound of the 1.14 line, proven on the
	// clients in the field; the default of the endpoint is 10 s.
	warpKeepAlivePeriod = 30 * time.Second
	// WARP loses fragmented IPv6, so the first QUIC packet of a browser (1298
	// bytes over IPv6 in Chrome) has to fit whole (SPEC 196).
	warpMTU = 1300
)

var warpHeaders = []struct{ name, value string }{
	{"Host", "cloudflareaccess.com"},
	{"Cf-Connect-Proto", warpProtocol},
	{"Pq-Enabled", "false"},
}

const (
	masqueProfileReason        = "filled in by profile cloudflare"
	masqueProfileIssuedReason  = "issued from private_key by profile cloudflare"
	masqueProfileRemovedReason = "replaced by the upstream keys of profile cloudflare"
)

// ExpandLXProfile returns a copy of the options in which the profile is
// replaced by the upstream keys it stands for, and the changes it made. A key
// written in the config wins over the profile. Without a profile it returns
// nil: the options stay as they are. The receiver is never written through.
//
// The changes carry every value as it is, the keys included, and so give the
// expanded node in full; they must not be logged.
func (o *MASQUEClientEndpointOptions) ExpandLXProfile() (*MASQUEClientEndpointOptions, []LXConfigChange, error) {
	switch o.Profile {
	case "":
		if o.PrivateKey != "" || o.PublicKey != "" {
			return nil, nil, E.New("private_key and public_key require profile: ", MASQUEProfileCloudflare)
		}
		if o.HandshakeDetour != "" {
			return nil, nil, E.New("handshake_detour requires profile: ", MASQUEProfileCloudflare)
		}
		return nil, nil, nil
	case MASQUEProfileCloudflare:
	default:
		return nil, nil, E.New("unknown profile: ", o.Profile, ", expected ", MASQUEProfileCloudflare)
	}
	if o.PrivateKey == "" {
		return nil, nil, E.New("profile cloudflare requires private_key")
	}
	if o.PublicKey == "" {
		return nil, nil, E.New("profile cloudflare requires public_key")
	}
	if err := o.checkHandshakeDetour(); err != nil {
		return nil, nil, err
	}
	// WARP has no tunnel over HTTP/1.1 (SPEC 110 §12).
	if o.Version == 1 {
		return nil, nil, E.New("masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2")
	}
	if len(o.Address) == 0 {
		return nil, nil, E.New("profile cloudflare requires address: WARP assigns the addresses at registration and does not send them")
	}
	var tlsOptions OutboundTLSOptions
	if o.TLS != nil {
		tlsOptions = *o.TLS
	}
	if len(tlsOptions.ClientCertificate) > 0 || tlsOptions.ClientCertificatePath != "" ||
		len(tlsOptions.ClientKey) > 0 || tlsOptions.ClientKeyPath != "" {
		return nil, nil, E.New("private_key conflicts with tls.client_certificate and tls.client_key: the client certificate is issued from private_key")
	}
	if len(tlsOptions.CertificatePublicKeySHA256) > 0 {
		return nil, nil, E.New("public_key conflicts with tls.certificate_public_key_sha256: the fingerprint is computed from public_key")
	}
	privateKey, err := ParseMASQUEPrivateKey(o.PrivateKey)
	if err != nil {
		return nil, nil, E.Cause(err, "parse private_key")
	}
	publicKey, err := ParseMASQUEPublicKey(o.PublicKey)
	if err != nil {
		return nil, nil, E.Cause(err, "parse public_key")
	}
	certificatePEM, keyPEM, err := issueWARPClientCertificate(privateKey)
	if err != nil {
		return nil, nil, E.Cause(err, "issue client certificate")
	}
	publicKeyDER, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return nil, nil, E.Cause(err, "marshal public_key")
	}
	fingerprint := sha256.Sum256(publicKeyDER)

	expanded := *o
	var changes []LXConfigChange
	record := func(field string, from any, to any, reason string) {
		changes = append(changes, LXConfigChange{
			Field: field, From: from, To: to,
			By: LXConfigChangeBy{Type: LXChangeByMASQUEProfile, Reason: reason},
		})
	}

	expanded.MASQUEClientLXOptions = MASQUEClientLXOptions{HandshakeDetour: o.HandshakeDetour, HandshakeDetourWarmup: o.HandshakeDetourWarmup, WARP: true}
	record("profile", o.Profile, nil, masqueProfileRemovedReason)
	record("private_key", o.PrivateKey, nil, masqueProfileRemovedReason)
	record("public_key", o.PublicKey, nil, masqueProfileRemovedReason)

	if expanded.Protocol == "" {
		expanded.Protocol = warpProtocol
		record("protocol", nil, expanded.Protocol, masqueProfileReason)
	}
	if !expanded.DisableCapsuleContextID {
		expanded.DisableCapsuleContextID = true
		record("disable_capsule_context_id", nil, true, masqueProfileReason)
	}
	if expanded.HTTP2ConnectMode == "" {
		expanded.HTTP2ConnectMode = warpHTTP2ConnectMode
		record("http2_connect_mode", nil, expanded.HTTP2ConnectMode, masqueProfileReason)
	}

	if expanded.MTU == 0 {
		expanded.MTU = warpMTU
		expanded.MTUByProfile = true
		record("mtu", nil, expanded.MTU, masqueProfileReason)
	}

	// The options of the resolved version carry the period to the client: the
	// h2 fallback of version 3 takes it from the HTTP/3 options as well.
	http2Options := &expanded.HTTP2Options
	if expanded.ResolvedVersion() == 3 {
		http2Options = &expanded.HTTP3Options.HTTP2Options
	}
	if http2Options.KeepAlivePeriod == 0 {
		http2Options.KeepAlivePeriod = badoption.Duration(warpKeepAlivePeriod)
		record("keep_alive_period", nil, http2Options.KeepAlivePeriod, masqueProfileReason)
	}

	expanded.Headers = make(badoption.HTTPHeader, len(o.Headers)+len(warpHeaders))
	written := make(map[string]bool, len(o.Headers))
	for name, values := range o.Headers {
		expanded.Headers[name] = values
		written[strings.ToLower(name)] = true
	}
	for _, header := range warpHeaders {
		if written[strings.ToLower(header.name)] {
			continue
		}
		expanded.Headers[header.name] = badoption.Listable[string]{header.value}
		record("headers."+header.name, nil, header.value, masqueProfileReason)
	}

	if !tlsOptions.Enabled {
		tlsOptions.Enabled = true
		record("tls.enabled", nil, true, masqueProfileReason)
	}
	if tlsOptions.ServerName == "" {
		tlsOptions.ServerName = warpServerName
		record("tls.server_name", nil, tlsOptions.ServerName, masqueProfileReason)
	}
	tlsOptions.ClientCertificate = badoption.Listable[string]{certificatePEM}
	record("tls.client_certificate", nil, certificatePEM, masqueProfileIssuedReason)
	tlsOptions.ClientKey = badoption.Listable[string]{keyPEM}
	record("tls.client_key", nil, keyPEM, masqueProfileIssuedReason)
	tlsOptions.CertificatePublicKeySHA256 = badoption.Listable[[]byte]{fingerprint[:]}
	record("tls.certificate_public_key_sha256", nil, base64.StdEncoding.EncodeToString(fingerprint[:]), masqueProfileReason)
	expanded.TLS = &tlsOptions
	return &expanded, changes, nil
}

// issueWARPClientCertificate wraps the registration key into the self-signed
// certificate WARP expects from its clients, both as PEM.
func issueWARPClientCertificate(privateKey *ecdsa.PrivateKey) (certificatePEM string, keyPEM string, err error) {
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    now,
		NotAfter:     now.Add(warpClientCertificateLifetime),
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return "", "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		return "", "", err
	}
	certificatePEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	return certificatePEM, keyPEM, nil
}

// ParseMASQUEPrivateKey parses `private_key` of a WARP node: base64 of the DER
// EC private key.
func ParseMASQUEPrivateKey(content string) (*ecdsa.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, err
	}
	return x509.ParseECPrivateKey(der)
}

// ParseMASQUEPublicKey parses `public_key` of a WARP node: base64 of the DER
// PKIX public key.
func ParseMASQUEPublicKey(content string) (*ecdsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return nil, err
	}
	publicKey, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	ecPublicKey, isEC := publicKey.(*ecdsa.PublicKey)
	if !isEC {
		return nil, E.New("public_key is not an ECDSA key")
	}
	return ecPublicKey, nil
}

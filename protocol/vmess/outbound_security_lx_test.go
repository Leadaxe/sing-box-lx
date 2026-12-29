//go:build with_utls

package vmess

import (
	"context"
	"encoding/base64"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	vmess "github.com/sagernet/sing-vmess"
)

// lx: SPEC 215 — the cipher does not depend on TLS: auto is the one sing-vmess
// takes for the machine, and what the config names is used as it is.
func TestOutboundSecurityLx(t *testing.T) {
	tlsOptions := map[string]*option.OutboundTLSOptions{
		"no TLS": nil,
		"TLS":    {Enabled: true, ServerName: "example.com"},
		"REALITY": {
			Enabled:    true,
			ServerName: "example.com",
			UTLS:       &option.OutboundUTLSOptions{Enabled: true, Fingerprint: "chrome"},
			Reality:    &option.OutboundRealityOptions{Enabled: true, PublicKey: base64.RawURLEncoding.EncodeToString(make([]byte, 32))},
		},
	}
	for security, want := range map[string]byte{
		"":                  vmess.AutoSecurityType(),
		"auto":              vmess.AutoSecurityType(),
		"zero":              vmess.SecurityTypeNone,
		"none":              vmess.SecurityTypeNone,
		"aes-128-gcm":       vmess.SecurityTypeAes128Gcm,
		"chacha20-poly1305": vmess.SecurityTypeChacha20Poly1305,
	} {
		for name, options := range tlsOptions {
			t.Run(security+" "+name, func(t *testing.T) {
				created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().Logger(), "vmess", option.VMessOutboundOptions{
					ServerOptions:               option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
					UUID:                        "00000000-0000-0000-0000-000000000000",
					Security:                    security,
					OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: options},
				})
				if err != nil {
					t.Fatal(err)
				}
				got := reflect.ValueOf(created.(*Outbound).client).Elem().FieldByName("security").Uint()
				if byte(got) != want {
					t.Fatalf("cipher %d, want %d", got, want)
				}
			})
		}
	}
}

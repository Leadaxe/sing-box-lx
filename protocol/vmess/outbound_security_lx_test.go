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

	"golang.org/x/sys/cpu"
)

func securityOfLx(t *testing.T, security string, tlsOptions *option.OutboundTLSOptions) byte {
	t.Helper()
	created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().Logger(), "vmess", option.VMessOutboundOptions{
		ServerOptions:               option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
		UUID:                        "00000000-0000-0000-0000-000000000000",
		Security:                    security,
		OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions},
	})
	if err != nil {
		t.Fatal(err)
	}
	return byte(reflect.ValueOf(created.(*Outbound).client).Elem().FieldByName("security").Uint())
}

// lx: SPEC 215 — auto is a real cipher with TLS and without it, and what the
// config names is used as it is.
func TestOutboundSecurityLx(t *testing.T) {
	underTLS := map[string]byte{
		"auto":              vmess.AutoSecurityType(),
		"aes-128-gcm":       vmess.SecurityTypeAes128Gcm,
		"chacha20-poly1305": vmess.SecurityTypeChacha20Poly1305,
	}[autoSecurityLx()]
	t.Log("auto under TLS: ", autoSecurityLx())
	for name, tlsOptions := range map[string]*option.OutboundTLSOptions{
		"no TLS": nil,
		"TLS":    {Enabled: true, ServerName: "example.com"},
		"REALITY": {
			Enabled:    true,
			ServerName: "example.com",
			UTLS:       &option.OutboundUTLSOptions{Enabled: true, Fingerprint: "chrome"},
			Reality:    &option.OutboundRealityOptions{Enabled: true, PublicKey: base64.RawURLEncoding.EncodeToString(make([]byte, 32))},
		},
	} {
		auto := underTLS
		if tlsOptions == nil {
			auto = vmess.AutoSecurityType()
		}
		for security, want := range map[string]byte{
			"":                  auto,
			"auto":              auto,
			"zero":              vmess.SecurityTypeNone,
			"none":              vmess.SecurityTypeNone,
			"aes-128-gcm":       vmess.SecurityTypeAes128Gcm,
			"chacha20-poly1305": vmess.SecurityTypeChacha20Poly1305,
		} {
			t.Run(security+" "+name, func(t *testing.T) {
				if got := securityOfLx(t, security, tlsOptions); got != want {
					t.Fatalf("cipher %d, want %d", got, want)
				}
			})
		}
	}
}

// The features are set by hand, so every platform is checked on any machine.
func TestAutoSecurityLx(t *testing.T) {
	savedX86, savedARM64 := cpu.X86, cpu.ARM64
	defer func() { cpu.X86, cpu.ARM64 = savedX86, savedARM64 }()
	x86 := map[string]*bool{"aes": &cpu.X86.HasAES, "pclmulqdq": &cpu.X86.HasPCLMULQDQ, "sse41": &cpu.X86.HasSSE41, "ssse3": &cpu.X86.HasSSSE3}
	arm64 := map[string]*bool{"aes": &cpu.ARM64.HasAES, "pmull": &cpu.ARM64.HasPMULL}
	for _, features := range []map[string]*bool{x86, arm64} {
		for _, feature := range features {
			*feature = true
		}
	}
	check := func(goos string, goarch string, want string) {
		t.Helper()
		if got := autoSecurityOnLx(goos, goarch, true); got != want {
			t.Errorf("%s/%s: %s, want %s", goos, goarch, got, want)
		}
	}
	readable := []string{"android", "darwin", "ios", "linux", "windows"}
	for _, goos := range readable {
		check(goos, "amd64", "aes-128-gcm")
		check(goos, "arm64", "aes-128-gcm")
	}
	for goarch, features := range map[string]map[string]*bool{"amd64": x86, "arm64": arm64} {
		for name, feature := range features {
			*feature = false
			t.Log(goarch, " without ", name)
			for _, goos := range readable {
				check(goos, goarch, "chacha20-poly1305")
			}
			*feature = true
		}
	}
	if got := autoSecurityOnLx("android", "arm64", false); got != "chacha20-poly1305" {
		t.Error("AES in software: ", got)
	}
	check("plan9", "arm64", "auto")
	for _, goarch := range []string{"386", "arm", "mips", "mipsle", "riscv64", "s390x"} {
		check("linux", goarch, "auto")
	}
}

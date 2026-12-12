package masque

import (
	"context"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

func TestApplyLXProfile(t *testing.T) {
	t.Parallel()
	address := badoption.Listable[netip.Prefix]{
		netip.MustParsePrefix("172.16.0.2/32"),
		netip.MustParsePrefix("2606:4700:110:8a36::1/128"),
	}
	cloudflareHTTP := transportHTTP.TunnelLXOptions{
		PlainConnectHTTP2: true,
		PlainConnectHeaders: http.Header{
			"Cf-Connect-Proto": []string{"cf-connect-ip"},
			"Pq-Enabled":       []string{"false"},
		},
		HTTP3ConnectBudget:      3 * time.Second,
		HTTP3AdditionalSettings: map[uint64]uint64{0x276: 1},
		NoHTTP1:                 true,
	}
	for _, testCase := range []struct {
		name           string
		profile        string
		address        []netip.Prefix
		protocol       string
		includeContext *bool
		expectedHTTP   transportHTTP.TunnelLXOptions
		expectedClient masque.ClientOptions
	}{
		{name: "empty", expectedClient: masque.ClientOptions{Path: "/"}},
		{name: "standard", profile: option.MASQUEProfileStandard, expectedClient: masque.ClientOptions{Path: "/"}},
		{
			name:           "standard with address",
			profile:        option.MASQUEProfileStandard,
			address:        address,
			expectedClient: masque.ClientOptions{Path: "/", Address: address},
		},
		{
			name:           "cloudflare",
			profile:        option.MASQUEProfileCloudflare,
			expectedHTTP:   cloudflareHTTP,
			expectedClient: masque.ClientOptions{Path: "/", Protocol: "cf-connect-ip", OmitCapsuleContextID: true},
		},
		{
			name:           "cloudflare with address",
			profile:        option.MASQUEProfileCloudflare,
			address:        address,
			expectedHTTP:   cloudflareHTTP,
			expectedClient: masque.ClientOptions{Path: "/", Protocol: "cf-connect-ip", Address: address, OmitCapsuleContextID: true},
		},
		{
			name:           "cloudflare keeps explicit upstream keys",
			profile:        option.MASQUEProfileCloudflare,
			protocol:       "connect-ip",
			includeContext: common.Ptr(true),
			expectedHTTP:   cloudflareHTTP,
			expectedClient: masque.ClientOptions{Path: "/", Protocol: "connect-ip"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var options option.MASQUEClientEndpointOptions
			options.Profile = testCase.profile
			options.Address = testCase.address
			options.Protocol = testCase.protocol
			options.CapsuleIncludeContextID = testCase.includeContext
			httpOptions, err := applyLXProfile(options, transportHTTP.ClientOptions{Version: 3})
			require.NoError(t, err)
			require.Equal(t, testCase.expectedHTTP, httpOptions.TunnelLX)
			// The endpoint hands the upstream keys over as they are; the
			// profile only fills what the config left unset.
			clientOptions := applyLXClientProfile(context.Background(), "test", options, masque.ClientOptions{
				Path:                 "/",
				Protocol:             options.Protocol,
				Address:              options.Address,
				OmitCapsuleContextID: options.CapsuleIncludeContextID != nil && !*options.CapsuleIncludeContextID,
			})
			require.Equal(t, testCase.expectedClient, clientOptions)
			require.Equal(t, 3, httpOptions.Version)
		})
	}
}

func TestApplyLXProfileUnknown(t *testing.T) {
	t.Parallel()
	var options option.MASQUEClientEndpointOptions
	options.Profile = "warp"
	_, err := applyLXProfile(options, transportHTTP.ClientOptions{})
	require.ErrorContains(t, err, "unknown masque profile: warp")
}

func TestApplyLXProfileCloudflareRejectsHTTP1(t *testing.T) {
	t.Parallel()
	var options option.MASQUEClientEndpointOptions
	options.Profile = option.MASQUEProfileCloudflare
	_, err := applyLXProfile(options, transportHTTP.ClientOptions{Version: 1})
	require.ErrorContains(t, err, "no HTTP/1.1 tunnel")
	_, err = applyLXProfile(options, transportHTTP.ClientOptions{Version: 2})
	require.NoError(t, err)
}

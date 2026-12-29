package chain

import "github.com/sagernet/sing-box/option"

// nodeOptionsOfLine are the types this line has and the other does not.
func nodeOptionsOfLine() map[string][]any {
	return map[string][]any{
		"ikev2-client":  {option.IKEv2ClientEndpointOptions{}},
		"masque-client": {option.MASQUEClientEndpointOptions{}},
		"netbird":       {option.NetBirdEndpointOptions{}},
		"sstp-client":   {option.SSTPClientEndpointOptions{}},
		"tailcat":       {option.TailcatOutboundOptions{}},
	}
}

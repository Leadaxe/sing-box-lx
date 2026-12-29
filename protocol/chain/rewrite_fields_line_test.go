package chain

import "github.com/sagernet/sing-box/option"

// nodeOptionsOfLine are the types this line has and the other does not.
func nodeOptionsOfLine() map[string][]any {
	return map[string][]any{
		"masque": {option.MASQUEOutboundOptions{}},
	}
}

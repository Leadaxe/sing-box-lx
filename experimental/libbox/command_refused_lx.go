package libbox

import "github.com/sagernet/sing-box/daemon"

// SPEC 189 — a connection or a DNS query that a reject rule ended. With
// CommandClientOptions.IncludeRefused set they come in the CommandConnections
// stream: ConnectionEventRefused carries a new or updated one,
// ConnectionEventRefusedRemoved the ID of one the core has replaced with a newer.

const (
	ConnectionEventRefused        = 100
	ConnectionEventRefusedRemoved = 101
)

// ConnectionStateRefused selects the refusals; they are in ConnectionStateAll
// too, but neither active nor closed.
const ConnectionStateRefused = 100

// ConnectionRefusal tells how many identical attempts the rule ended. RuleIndex
// is the position in route.rules, for the network "dns" in dns.rules, where
// QueryType is the RR type. Method is reject (an answer of refusal) or drop
// (silence). Times are unix milliseconds.
type ConnectionRefusal struct {
	RuleIndex int32
	Method    string
	Count     int64
	FirstAt   int64
	LastAt    int64
	QueryType int32
}

func connectionRefusalFromGRPC(refused *daemon.ConnectionRefusal) *ConnectionRefusal {
	if refused == nil {
		return nil
	}
	return &ConnectionRefusal{
		RuleIndex: int32(refused.RuleIndex),
		Method:    refused.Method,
		Count:     refused.Count,
		FirstAt:   refused.FirstAt,
		LastAt:    refused.LastAt,
		QueryType: int32(refused.QueryType),
	}
}

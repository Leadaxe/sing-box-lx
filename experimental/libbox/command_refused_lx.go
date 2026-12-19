package libbox

import "github.com/sagernet/sing-box/daemon"

// SPEC 189 — a connection or a DNS query that a reject rule ended. With
// CommandClientOptions.IncludeRefused set they come in the CommandConnections
// stream, and Connections keeps them until the core replaces them with newer ones.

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

func connectionRefusalFromGRPC(refused *daemon.ConnectionRefusal) (bool, ConnectionRefusal) {
	if refused == nil {
		return false, ConnectionRefusal{}
	}
	return true, ConnectionRefusal{
		RuleIndex: int32(refused.RuleIndex),
		Method:    refused.Method,
		Count:     refused.Count,
		FirstAt:   refused.FirstAt,
		LastAt:    refused.LastAt,
		QueryType: int32(refused.QueryType),
	}
}

// RefusedIncluded tells, on the first events of a stream, whether the core
// reports refusals: an older one ignores IncludeRefused.
func (e *ConnectionEvents) RefusedIncluded() bool {
	return e.batch != nil && e.batch.RefusedIncluded
}

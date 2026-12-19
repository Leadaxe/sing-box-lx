package libbox

const (
	CommandLog int32 = iota
	CommandStatus
	CommandGroup
	CommandClashMode
	CommandConnections
	CommandOutbounds
	// lx:begin dns
	CommandDNS // SPEC 018 — DNS query stream as a multiplexed command (like CommandConnections)
	// lx:end dns
	// lx:begin refused
	CommandRefused // SPEC 189 — connections ended by a reject rule; see SetRefusedHandler
	// lx:end refused
)
